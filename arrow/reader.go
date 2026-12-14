package arrow

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// The types of the header of a message, in Message.fbs of Arrow.
const (
	headerSchema      = 1
	headerDictionary  = 2
	headerRecordBatch = 3
)

// continuation starts each message of a stream since version 0.15 of Arrow. A
// reader also takes the older form, which starts with the length.
const continuation = 0xFFFFFFFF

// Reader reads the messages of a stream, one at a time: the schema, and then
// each record batch.
type Reader struct {
	r      *bufio.Reader
	schema *Schema
	err    error
}

// NewReader returns a Reader of the stream in r, and reads its schema. Like
// the decoders of D108, it wraps r in a bufio.Reader unless it is one.
func NewReader(r io.Reader) (*Reader, error) {
	br, ok := r.(*bufio.Reader)
	if !ok {
		br = bufio.NewReader(r)
	}
	rd := &Reader{r: br}
	hdr, _, err := rd.message()
	if err != nil {
		if errors.Is(err, io.EOF) {
			err = fmt.Errorf("reading the schema: no message: %w", ErrInvalid)
		}
		return nil, err
	}
	if hdr.typ != headerSchema {
		return nil, fmt.Errorf("reading the schema: the first message has the type %d: %w", hdr.typ, ErrInvalid)
	}
	if rd.schema, err = readSchema(hdr.f, hdr.header); err != nil {
		return nil, err
	}
	return rd, nil
}

// Schema returns the schema of the stream.
func (rd *Reader) Schema() *Schema { return rd.schema }

// Batch is one record batch.
type Batch struct {
	// Len is the number of rows.
	Len int
	// Columns holds one array for each field of the schema.
	Columns []*Array
}

// Next reads the next record batch. It returns io.EOF after the end of the
// stream. After any other error, it returns that error again.
func (rd *Reader) Next() (*Batch, error) {
	if rd.err != nil {
		return nil, rd.err
	}
	b, err := rd.next()
	if err != nil {
		rd.err = err
		return nil, err
	}
	return b, nil
}

func (rd *Reader) next() (*Batch, error) {
	hdr, body, err := rd.message()
	if err != nil {
		return nil, err
	}
	switch hdr.typ {
	case headerRecordBatch:
	case headerDictionary:
		return nil, fmt.Errorf("reading a record batch: a dictionary: %w", ErrUnsupported)
	default:
		return nil, fmt.Errorf("reading a record batch: a message of type %d: %w", hdr.typ, ErrInvalid)
	}
	f, t := hdr.f, hdr.header
	compressed := false
	if c, ok := t.table(3); ok {
		// The codec 0 is LZ4_FRAME and 1 is ZSTD. The method 0 compresses each
		// buffer, and is the only one that the format has.
		if codec := c.u8(0, 0); codec != 0 || c.u8(1, 0) != 0 {
			return nil, fmt.Errorf("reading a record batch: the compression codec %d: %w", codec, ErrUnsupported)
		}
		compressed = true
	}
	length := t.i64(0, 0)
	ns, nn := t.vec(1, 16)
	bs, nb := t.vec(2, 16)
	if f.err != nil {
		return nil, f.err
	}
	vs, nv := t.vec(4, 8)
	if f.err != nil {
		return nil, f.err
	}
	if length < 0 || length > math.MaxInt32 {
		return nil, fmt.Errorf("reading a record batch: %d rows: %w", length, ErrInvalid)
	}
	bt := &batch{body: body, lz4: compressed, nodes: make([]node, nn), buffers: make([]span, nb)}
	for i := range nn {
		bt.nodes[i] = node{f.i64(ns + 16*i), f.i64(ns + 16*i + 8)}
	}
	bt.variadic = make([]int64, nv)
	for i := range nv {
		bt.variadic[i] = f.i64(vs + 8*i)
	}
	for i := range nb {
		bt.buffers[i] = span{f.i64(bs + 16*i), f.i64(bs + 16*i + 8)}
	}
	if f.err != nil {
		return nil, f.err
	}
	out := &Batch{Len: int(length), Columns: make([]*Array, 0, len(rd.schema.Fields))}
	for _, fld := range rd.schema.Fields {
		a, err := bt.array(fld)
		if err != nil {
			return nil, err
		}
		if a.Len != out.Len {
			return nil, fmt.Errorf("reading the field %q: %d values in a batch of %d rows: %w", fld.Name, a.Len, out.Len, ErrInvalid)
		}
		out.Columns = append(out.Columns, a)
	}
	return out, nil
}

// message is a message that the reader has read: its type, and the table of its
// header, in the buffer f.
type message struct {
	typ    int
	f      *fb
	header table
}

// message reads the next message and its body. It returns io.EOF at the end of
// the stream.
func (rd *Reader) message() (message, []byte, error) {
	var head [4]byte
	if _, err := io.ReadFull(rd.r, head[:]); err != nil {
		if errors.Is(err, io.EOF) {
			// A stream that ends with no end marker, which a writer can leave
			// out after its last batch, ends here.
			return message{}, nil, io.EOF
		}
		return message{}, nil, fmt.Errorf("reading a message: %w", cut(err))
	}
	n := binary.LittleEndian.Uint32(head[:])
	if n == continuation {
		if _, err := io.ReadFull(rd.r, head[:]); err != nil {
			return message{}, nil, fmt.Errorf("reading the length of a message: %w", cut(err))
		}
		n = binary.LittleEndian.Uint32(head[:])
	}
	if n == 0 {
		return message{}, nil, io.EOF
	}
	if n > math.MaxInt32 {
		return message{}, nil, fmt.Errorf("reading a message: the length %d: %w", n, ErrInvalid)
	}
	meta, err := readN(rd.r, int64(n))
	if err != nil {
		return message{}, nil, fmt.Errorf("reading the header of a message: %w", cut(err))
	}
	f := &fb{b: meta}
	root := f.root()
	if v := root.i16(0, 0); v < 3 && f.err == nil {
		// Versions V1 to V3 of the format are 0 to 2, and are not read. V4 and
		// V5 are the same for the messages that the package reads.
		return message{}, nil, fmt.Errorf("reading a message: the version %d: %w", v, ErrUnsupported)
	}
	m := message{typ: int(root.u8(1, 0)), f: f}
	var ok bool
	if m.header, ok = root.table(2); !ok && f.err == nil {
		f.failf("the message has no header")
	}
	size := root.i64(3, 0)
	if f.err != nil {
		return message{}, nil, f.err
	}
	if size < 0 {
		return message{}, nil, fmt.Errorf("reading a message: a body of %d bytes: %w", size, ErrInvalid)
	}
	body, err := readN(rd.r, size)
	if err != nil {
		return message{}, nil, fmt.Errorf("reading the body of a message: %w", cut(err))
	}
	return m, body, nil
}

// cut returns err for an error of the stream that is the end of the data, which
// is a stream that is cut short, and wraps ErrInvalid. It returns any other
// error, such as the end of a context, as it is.
func cut(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %w", io.ErrUnexpectedEOF, ErrInvalid)
	}
	return err
}

// readN reads n bytes. It grows its buffer as the bytes arrive, so a length
// that is false cannot make it reserve memory that the stream does not fill.
func readN(r io.Reader, n int64) ([]byte, error) {
	if n == 0 {
		return nil, nil
	}
	var buf bytes.Buffer
	if n <= 1<<20 {
		buf.Grow(int(n))
	}
	if _, err := io.CopyN(&buf, r, n); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return buf.Bytes(), nil
}
