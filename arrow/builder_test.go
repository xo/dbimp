package arrow

import (
	"encoding/binary"
	"math"
)

// This file builds streams of Arrow by hand, for the tests. It writes
// Flatbuffers front to back: a table is written first, and the objects that it
// names come after it, so that every offset points forward.

// fbWriter is the buffer that the objects are written into.
type fbWriter struct{ b []byte }

// obj is a Flatbuffers object that can write itself and return its position.
type obj interface{ write(w *fbWriter) int }

// field is one field of a table: a scalar that is written in it, or a reference
// to another object.
type field struct {
	scalar []byte
	ref    obj
}

func fi8(v int8) field   { return field{scalar: []byte{byte(v)}} }
func fu8(v uint8) field  { return field{scalar: []byte{v}} }
func fi16(v int16) field { return field{scalar: binary.LittleEndian.AppendUint16(nil, uint16(v))} }
func fi32(v int32) field { return field{scalar: binary.LittleEndian.AppendUint32(nil, uint32(v))} }
func fi64(v int64) field { return field{scalar: binary.LittleEndian.AppendUint64(nil, uint64(v))} }
func fref(o obj) field   { return field{ref: o} }
func fbool(v bool) field {
	if v {
		return fu8(1)
	}
	return fu8(0)
}

// tbl is a table by the number of its slots.
type tbl map[int]field

func (t tbl) write(w *fbWriter) int {
	n := 0
	for slot := range t {
		n = max(n, slot+1)
	}
	vt := len(w.b)
	vsize := 4 + 2*n
	w.b = append(w.b, make([]byte, vsize)...)
	tp := len(w.b)
	w.b = binary.LittleEndian.AppendUint32(w.b, uint32(tp-vt))
	offsets := make([]uint16, n)
	type patch struct {
		at  int
		ref obj
	}
	var patches []patch
	for slot := range n {
		f, ok := t[slot]
		if !ok {
			continue
		}
		offsets[slot] = uint16(len(w.b) - tp)
		if f.ref != nil {
			patches = append(patches, patch{len(w.b), f.ref})
			w.b = append(w.b, 0, 0, 0, 0)
		} else {
			w.b = append(w.b, f.scalar...)
		}
	}
	binary.LittleEndian.PutUint16(w.b[vt:], uint16(vsize))
	binary.LittleEndian.PutUint16(w.b[vt+2:], uint16(len(w.b)-tp))
	for slot, o := range offsets {
		binary.LittleEndian.PutUint16(w.b[vt+4+2*slot:], o)
	}
	for _, p := range patches {
		pos := p.ref.write(w)
		binary.LittleEndian.PutUint32(w.b[p.at:], uint32(pos-p.at))
	}
	return tp
}

// str is a string.
type str string

func (s str) write(w *fbWriter) int {
	pos := len(w.b)
	w.b = binary.LittleEndian.AppendUint32(w.b, uint32(len(s)))
	w.b = append(w.b, s...)
	w.b = append(w.b, 0)
	return pos
}

// vec is a vector of references to tables or strings.
type vec []obj

func (v vec) write(w *fbWriter) int {
	pos := len(w.b)
	w.b = binary.LittleEndian.AppendUint32(w.b, uint32(len(v)))
	at := len(w.b)
	w.b = append(w.b, make([]byte, 4*len(v))...)
	for i, o := range v {
		p := o.write(w)
		binary.LittleEndian.PutUint32(w.b[at+4*i:], uint32(p-(at+4*i)))
	}
	return pos
}

// structs is a vector of structs of size bytes each, written inline.
type structs struct {
	n    int
	data []byte
}

func (s structs) write(w *fbWriter) int {
	pos := len(w.b)
	w.b = binary.LittleEndian.AppendUint32(w.b, uint32(s.n))
	w.b = append(w.b, s.data...)
	return pos
}

// root writes o as the root of a buffer.
func root(o obj) []byte {
	w := &fbWriter{b: make([]byte, 4)}
	pos := o.write(w)
	binary.LittleEndian.PutUint32(w.b, uint32(pos))
	return w.b
}

// The numbers of the types of Schema.fbs.
const (
	tNull            = 1
	tInt             = 2
	tFloat           = 3
	tBinary          = 4
	tUtf8            = 5
	tBool            = 6
	tDecimal         = 7
	tDate            = 8
	tTimestamp       = 10
	tList            = 12
	tStruct          = 13
	tFixedSizeBinary = 15
	tFixedSizeList   = 16
	tMap             = 17
	tLargeBinary     = 19
	tLargeUtf8       = 20
	tLargeList       = 21
	tBinaryView      = 23
	tUtf8View        = 24
)

// fld describes a field to write.
type fld struct {
	name     string
	nullable bool
	typ      int
	body     tbl
	children []fld
	meta     map[string]string
}

func (f fld) obj() obj {
	t := tbl{0: fref(str(f.name)), 1: fbool(f.nullable), 2: fu8(uint8(f.typ)), 3: fref(f.body)}
	if f.body == nil {
		t[3] = fref(tbl{})
	}
	if len(f.children) > 0 {
		var kids vec
		for _, c := range f.children {
			kids = append(kids, c.obj())
		}
		t[5] = fref(kids)
	}
	if len(f.meta) > 0 {
		t[6] = fref(metaObj(f.meta))
	}
	return t
}

func metaObj(m map[string]string) obj {
	var v vec
	for k, val := range m {
		v = append(v, tbl{0: fref(str(k)), 1: fref(str(val))})
	}
	return v
}

// Field constructors.
func fInt(name string, bits int32, signed, nullable bool) fld {
	return fld{name: name, nullable: nullable, typ: tInt, body: tbl{0: fi32(bits), 1: fbool(signed)}}
}

func fOf(name string, typ int, nullable bool) fld {
	return fld{name: name, nullable: nullable, typ: typ}
}

// message wraps a header table into a message of the stream, with its body.
func mkMessage(headerType int, header tbl, body []byte) []byte {
	m := tbl{0: fi16(4), 1: fu8(uint8(headerType)), 2: fref(header), 3: fi64(int64(len(body)))}
	meta := root(m)
	for len(meta)%8 != 0 {
		meta = append(meta, 0)
	}
	out := binary.LittleEndian.AppendUint32(nil, continuation)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(meta)))
	out = append(out, meta...)
	return append(out, body...)
}

// schemaMessage writes the schema message.
func schemaMessage(fields []fld, meta map[string]string) []byte {
	var fs vec
	for _, f := range fields {
		fs = append(fs, f.obj())
	}
	t := tbl{0: fi16(0), 1: fref(fs)}
	if len(meta) > 0 {
		t[2] = fref(metaObj(meta))
	}
	return mkMessage(headerSchema, t, nil)
}

// eos is the end of a stream.
func eos() []byte { return []byte{0xFF, 0xFF, 0xFF, 0xFF, 0, 0, 0, 0} }

// batchSpec describes the arrays of a record batch, in the order of the walk of
// the reader.
type batchSpec struct {
	length   int64
	nodes    [][2]int64
	buffers  [][]byte
	variadic []int64
	lz4      int
}

// The compression of the buffers of a batch.
const (
	lz4None = iota
	lz4Frame
	lz4Stored
)

// recordBatch writes a record batch message.
func recordBatch(s batchSpec) []byte {
	var body []byte
	var spans []byte
	for _, buf := range s.buffers {
		data := buf
		switch {
		case s.lz4 == lz4Frame && len(buf) > 0:
			data = binary.LittleEndian.AppendUint64(nil, uint64(len(buf)))
			data = append(data, lz4Literals(buf)...)
		case s.lz4 == lz4Stored && len(buf) > 0:
			data = binary.LittleEndian.AppendUint64(nil, math.MaxUint64)
			data = append(data, buf...)
		}
		spans = binary.LittleEndian.AppendUint64(spans, uint64(len(body)))
		spans = binary.LittleEndian.AppendUint64(spans, uint64(len(data)))
		body = append(body, data...)
		for len(body)%8 != 0 {
			body = append(body, 0)
		}
	}
	var nodes []byte
	for _, n := range s.nodes {
		nodes = binary.LittleEndian.AppendUint64(nodes, uint64(n[0]))
		nodes = binary.LittleEndian.AppendUint64(nodes, uint64(n[1]))
	}
	t := tbl{
		0: fi64(s.length),
		1: fref(structs{len(s.nodes), nodes}),
		2: fref(structs{len(s.buffers), spans}),
	}
	if s.lz4 != lz4None {
		t[3] = fref(tbl{})
	}
	if s.variadic != nil {
		var v []byte
		for _, n := range s.variadic {
			v = binary.LittleEndian.AppendUint64(v, uint64(n))
		}
		t[4] = fref(structs{len(s.variadic), v})
	}
	return mkMessage(headerRecordBatch, t, body)
}

// lz4Literals returns the LZ4 frame of data, as one block of literals.
func lz4Literals(data []byte) []byte {
	block := []byte{}
	n := len(data)
	if n < 15 {
		block = append(block, byte(n<<4))
	} else {
		block = append(block, 15<<4)
		for r := n - 15; ; r -= 255 {
			if r < 255 {
				block = append(block, byte(r))
				break
			}
			block = append(block, 255)
		}
	}
	block = append(block, data...)
	out := binary.LittleEndian.AppendUint32(nil, lz4Magic)
	out = append(out, 0x60, 0x40, 0x82)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(block)))
	out = append(out, block...)
	return binary.LittleEndian.AppendUint32(out, 0)
}

// Helpers for the buffers.

func le32(vs ...int32) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return b
}

func le64(vs ...int64) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint64(b, uint64(v))
	}
	return b
}

// bits packs the bits, first value in the lowest bit.
func bits(vs ...bool) []byte {
	b := make([]byte, (len(vs)+7)/8)
	for i, v := range vs {
		if v {
			b[i/8] |= 1 << (i % 8)
		}
	}
	return b
}

// stream joins messages and ends the stream.
func stream(msgs ...[]byte) []byte {
	var out []byte
	for _, m := range msgs {
		out = append(out, m...)
	}
	return append(out, eos()...)
}
