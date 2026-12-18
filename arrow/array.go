package arrow

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
)

// Array is one column of a record batch, or one child of a nested column. A
// method of it takes the index of a row, and panics for an index outside
// 0 to Len-1, as a slice does. The reader checks every offset and every size
// when it builds the Array, so no method fails on a value.
type Array struct {
	// Field is the field that the array holds the values of.
	Field *Field
	// Len is the number of values.
	Len int
	// NullCount is the number of NULL values.
	NullCount int

	valid    []byte
	values   []byte
	offsets  []byte
	children []*Array
	// views holds the data buffers that the 16-byte views of a BinaryView or a
	// StringView name, and values holds the views.
	views [][]byte
}

// IsNull reports whether the value at row i is NULL. A Null array holds only
// NULL.
func (a *Array) IsNull(i int) bool {
	if a.Field.Type.Kind == Null {
		return true
	}
	if a.valid == nil {
		return false
	}
	return a.valid[i>>3]&(1<<(i&7)) == 0
}

// Child returns the child array k. A List, a LargeList and a FixedSizeList
// have the one array of their elements. A Struct has one for each field. A Map
// has one, a Struct array of its keys and its values.
func (a *Array) Child(k int) *Array { return a.children[k] }

// Bool returns the value of a Boolean.
func (a *Array) Bool(i int) bool { return a.values[i>>3]&(1<<(i&7)) != 0 }

// Int returns the value of an Int8, Int16, Int32, Int64 or Date32, which is
// the days since 1970. It also returns a Timestamp in its unit.
func (a *Array) Int(i int) int64 {
	switch a.Field.Type.Kind {
	case Int8:
		return int64(int8(a.values[i]))
	case Int16:
		return int64(int16(binary.LittleEndian.Uint16(a.values[2*i:])))
	case Int32, Date32:
		return int64(int32(binary.LittleEndian.Uint32(a.values[4*i:])))
	}
	return int64(binary.LittleEndian.Uint64(a.values[8*i:]))
}

// Uint returns the value of a Uint8, Uint16, Uint32 or Uint64.
func (a *Array) Uint(i int) uint64 {
	switch a.Field.Type.Kind {
	case Uint8:
		return uint64(a.values[i])
	case Uint16:
		return uint64(binary.LittleEndian.Uint16(a.values[2*i:]))
	case Uint32:
		return uint64(binary.LittleEndian.Uint32(a.values[4*i:]))
	}
	return binary.LittleEndian.Uint64(a.values[8*i:])
}

// Float32 returns the value of a Float32.
func (a *Array) Float32(i int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(a.values[4*i:]))
}

// Float64 returns the value of a Float64.
func (a *Array) Float64(i int) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(a.values[8*i:]))
}

// Bytes returns the value of a Binary, LargeBinary or FixedSizeBinary. The
// slice holds the memory of the batch, so a caller that keeps it past the
// batch, or changes it, copies it first.
func (a *Array) Bytes(i int) []byte {
	switch a.Field.Type.Kind {
	case FixedSizeBinary:
		w := int(a.Field.Type.Size)
		return a.values[i*w : (i+1)*w : (i+1)*w]
	case BinaryView, StringView:
		return a.view(i)
	}
	lo, hi := a.bounds(i)
	return a.values[lo:hi:hi]
}

// String returns the value of a String or LargeString, as a copy.
func (a *Array) String(i int) string {
	if a.Field.Type.Kind == StringView {
		return string(a.view(i))
	}
	lo, hi := a.bounds(i)
	return string(a.values[lo:hi])
}

// Raw returns the bytes of a value of a type of fixed width: a Decimal, a
// FixedSizeBinary, or an integer. The slice holds the memory of the batch.
func (a *Array) Raw(i int) []byte {
	w := a.width()
	return a.values[i*w : (i+1)*w : (i+1)*w]
}

// Decimal returns the unscaled value of a Decimal, which is the number times
// ten to the Scale of its type.
func (a *Array) Decimal(i int) *big.Int {
	return littleInt(a.Raw(i))
}

// littleInt reads b as an integer of two's complement, in little-endian order.
func littleInt(b []byte) *big.Int {
	be := make([]byte, len(b))
	for j, c := range b {
		be[len(b)-1-j] = c
	}
	n := new(big.Int).SetBytes(be)
	if len(b) > 0 && b[len(b)-1]&0x80 != 0 {
		n.Sub(n, new(big.Int).Lsh(big.NewInt(1), uint(8*len(b))))
	}
	return n
}

// Range returns the elements of the value at row i of a List, a LargeList or a
// Map as the half-open range lo to hi of its child array. A FixedSizeList has
// the range i*Size to (i+1)*Size.
func (a *Array) Range(i int) (int, int) {
	if a.Field.Type.Kind == FixedSizeList {
		w := int(a.Field.Type.Size)
		return i * w, (i + 1) * w
	}
	return a.bounds(i)
}

// view returns the bytes of the value at row i of a BinaryView or a
// StringView. A value of 12 bytes or fewer is in its view, and a longer one is
// in a data buffer, which the view names by its index and its offset.
func (a *Array) view(i int) []byte {
	v := a.values[16*i : 16*i+16]
	n := int(binary.LittleEndian.Uint32(v))
	if n <= 12 {
		return v[4 : 4+n : 4+n]
	}
	buf := a.views[binary.LittleEndian.Uint32(v[8:])]
	off := int(binary.LittleEndian.Uint32(v[12:]))
	return buf[off : off+n : off+n]
}

// bounds returns the offsets of the value at row i. The reader checked them.
func (a *Array) bounds(i int) (int, int) {
	if a.wideOffsets() {
		return int(binary.LittleEndian.Uint64(a.offsets[8*i:])), int(binary.LittleEndian.Uint64(a.offsets[8*i+8:]))
	}
	return int(binary.LittleEndian.Uint32(a.offsets[4*i:])), int(binary.LittleEndian.Uint32(a.offsets[4*i+4:]))
}

// wideOffsets reports whether the offsets of the array are 64 bits wide.
func (a *Array) wideOffsets() bool {
	switch a.Field.Type.Kind {
	case LargeBinary, LargeString, LargeList:
		return true
	}
	return false
}

// width returns the width in bytes of a value of a type of fixed width.
func (a *Array) width() int {
	t := a.Field.Type
	switch t.Kind {
	case Int8, Uint8:
		return 1
	case Int16, Uint16:
		return 2
	case Int32, Uint32, Float32, Date32:
		return 4
	case Int64, Uint64, Float64, Timestamp:
		return 8
	case Decimal:
		return int(t.Bits / 8)
	case FixedSizeBinary:
		return int(t.Size)
	}
	return 0
}

// batch is the state of the walk through the nodes and the buffers of a record
// batch, in the order of the fields (Message.fbs of Arrow).
type batch struct {
	body []byte
	// lz4 is true when each buffer is a frame of LZ4 behind the length that it
	// has when decoded.
	lz4     bool
	nodes   []node
	buffers []span
	// variadic holds the number of data buffers of each BinaryView and
	// StringView, in the order of the fields.
	variadic      []int64
	next, nextBuf int
	nextVar       int
}

// node is the length and the number of NULL values of one array.
type node struct{ length, nulls int64 }

// span is the place of one buffer in the body of the message.
type span struct{ off, length int64 }

// buffer returns the bytes of the next buffer.
func (b *batch) buffer() ([]byte, error) {
	if b.nextBuf >= len(b.buffers) {
		return nil, fmt.Errorf("reading a record batch: fewer buffers than its fields need: %w", ErrInvalid)
	}
	s := b.buffers[b.nextBuf]
	b.nextBuf++
	if s.off < 0 || s.length < 0 || s.off > int64(len(b.body)) || s.length > int64(len(b.body))-s.off {
		return nil, fmt.Errorf("reading a record batch: the buffer at %d of %d bytes is outside the body of %d bytes: %w", s.off, s.length, len(b.body), ErrInvalid)
	}
	raw := b.body[s.off : s.off+s.length]
	if !b.lz4 || len(raw) == 0 {
		return raw, nil
	}
	if len(raw) < 8 {
		return nil, fmt.Errorf("reading a record batch: a compressed buffer of %d bytes: %w", len(raw), ErrInvalid)
	}
	// The first 8 bytes are the length of the data when decoded, or -1 for data
	// that the writer left as it was.
	size := int64(binary.LittleEndian.Uint64(raw))
	if size == -1 {
		return raw[8:], nil
	}
	return lz4Inflate(raw[8:], size)
}

// array reads the array of field f, and the arrays of its children.
func (b *batch) array(f *Field) (*Array, error) {
	if b.next >= len(b.nodes) {
		return nil, fmt.Errorf("reading the field %q: fewer nodes than fields: %w", f.Name, ErrInvalid)
	}
	n := b.nodes[b.next]
	b.next++
	if n.length < 0 || n.length > math.MaxInt32 || n.nulls < 0 || n.nulls > n.length {
		return nil, fmt.Errorf("reading the field %q: a node of %d values and %d NULL: %w", f.Name, n.length, n.nulls, ErrInvalid)
	}
	a := &Array{Field: f, Len: int(n.length), NullCount: int(n.nulls)}
	if f.Type.Kind == Null {
		a.NullCount = a.Len
		return a, nil
	}
	var err error
	if a.valid, err = b.validity(a); err != nil {
		return nil, fmt.Errorf("reading the field %q: %w", f.Name, err)
	}
	switch k := f.Type.Kind; k {
	case Boolean:
		a.values, err = b.sized((a.Len + 7) / 8)
	case Int8, Int16, Int32, Int64, Uint8, Uint16, Uint32, Uint64, Float32, Float64, Date32, Timestamp, Decimal, FixedSizeBinary:
		a.values, err = b.sized(a.Len * a.width())
	case BinaryView, StringView:
		err = b.viewBuffers(a)
	case Binary, String, LargeBinary, LargeString:
		if err = b.offsetBuffer(a); err == nil {
			a.values, err = b.buffer()
		}
		if err == nil && a.Len > 0 {
			_, last := a.bounds(a.Len - 1)
			if last > len(a.values) {
				err = fmt.Errorf("the last offset %d is outside the %d bytes of data: %w", last, len(a.values), ErrInvalid)
			}
		}
	case List, LargeList, Map:
		if err = b.offsetBuffer(a); err != nil {
			break
		}
		err = b.children(a, f.Children)
		if err == nil && a.Len > 0 {
			_, last := a.bounds(a.Len - 1)
			if last > a.children[0].Len {
				err = fmt.Errorf("the last offset %d is outside the %d elements: %w", last, a.children[0].Len, ErrInvalid)
			}
		}
	case FixedSizeList:
		err = b.children(a, f.Children)
		if err == nil && int64(a.children[0].Len) < int64(a.Len)*int64(f.Type.Size) {
			err = fmt.Errorf("%d elements for %d lists of %d: %w", a.children[0].Len, a.Len, f.Type.Size, ErrInvalid)
		}
	case Struct:
		err = b.children(a, f.Children)
		for _, c := range a.children {
			if err == nil && c.Len < a.Len {
				err = fmt.Errorf("a field of %d values in a struct of %d: %w", c.Len, a.Len, ErrInvalid)
			}
		}
	default:
		err = fmt.Errorf("the kind %s: %w", k, ErrUnsupported)
	}
	if err != nil {
		return nil, fmt.Errorf("reading the field %q: %w", f.Name, err)
	}
	return a, nil
}

// viewBuffers reads the buffer of views of a, and its data buffers, and checks
// that each view that is not NULL names a place inside them.
func (b *batch) viewBuffers(a *Array) error {
	var err error
	if a.values, err = b.sized(a.Len * 16); err != nil {
		return err
	}
	if b.nextVar >= len(b.variadic) {
		return fmt.Errorf("no count of data buffers: %w", ErrInvalid)
	}
	n := b.variadic[b.nextVar]
	b.nextVar++
	if n < 0 || n > int64(len(b.buffers)-b.nextBuf) {
		return fmt.Errorf("%d data buffers: %w", n, ErrInvalid)
	}
	for range n {
		d, err := b.buffer()
		if err != nil {
			return err
		}
		a.views = append(a.views, d)
	}
	for i := range a.Len {
		if a.IsNull(i) {
			continue
		}
		v := a.values[16*i : 16*i+16]
		size := int64(binary.LittleEndian.Uint32(v))
		if size <= 12 {
			continue
		}
		idx, off := int64(binary.LittleEndian.Uint32(v[8:])), int64(binary.LittleEndian.Uint32(v[12:]))
		if idx >= int64(len(a.views)) || off+size > int64(len(a.views[idx])) {
			return fmt.Errorf("the view at %d is outside the data buffers: %w", i, ErrInvalid)
		}
	}
	return nil
}

// validity reads the buffer of validity. It returns nil when no value is NULL.
func (b *batch) validity(a *Array) ([]byte, error) {
	v, err := b.buffer()
	if err != nil {
		return nil, err
	}
	if a.NullCount == 0 {
		return nil, nil
	}
	if len(v) < (a.Len+7)/8 {
		return nil, fmt.Errorf("%d bytes of validity for %d values: %w", len(v), a.Len, ErrInvalid)
	}
	return v, nil
}

// sized reads the next buffer, and checks that it holds at least n bytes.
func (b *batch) sized(n int) ([]byte, error) {
	v, err := b.buffer()
	if err != nil {
		return nil, err
	}
	if len(v) < n {
		return nil, fmt.Errorf("%d bytes where %d are needed: %w", len(v), n, ErrInvalid)
	}
	return v, nil
}

// offsetBuffer reads the buffer of offsets of a, and checks that the offsets
// do not fall.
func (b *batch) offsetBuffer(a *Array) error {
	w := 4
	if a.wideOffsets() {
		w = 8
	}
	v, err := b.buffer()
	if err != nil {
		return err
	}
	if a.Len == 0 && len(v) == 0 {
		a.offsets = make([]byte, w)
		return nil
	}
	if len(v) < (a.Len+1)*w {
		return fmt.Errorf("%d bytes of offsets for %d values: %w", len(v), a.Len, ErrInvalid)
	}
	a.offsets = v
	var prev uint64
	for i := 0; i <= a.Len; i++ {
		var o uint64
		if w == 8 {
			o = binary.LittleEndian.Uint64(v[8*i:])
		} else {
			o = uint64(binary.LittleEndian.Uint32(v[4*i:]))
		}
		if o < prev || o > math.MaxInt32*2 || o > math.MaxInt {
			return fmt.Errorf("the offset %d at %d is not in order or too large: %w", o, i, ErrInvalid)
		}
		prev = o
	}
	return nil
}

// children reads the arrays of the fields, in order.
func (b *batch) children(a *Array, fields []*Field) error {
	for _, f := range fields {
		c, err := b.array(f)
		if err != nil {
			return err
		}
		a.children = append(a.children, c)
	}
	return nil
}
