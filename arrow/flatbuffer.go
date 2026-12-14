package arrow

import (
	"encoding/binary"
	"fmt"
)

// The code in this file reads the part of Flatbuffers that the messages of
// Arrow use: a table with a vtable, a string, a vector, and a union. It checks
// every position against the buffer, so a buffer of bad bytes sets an error and
// never panics. An error is sticky. After the first one, each read returns
// zero, and the caller checks fb.err once, after it reads a whole message.

// fb is a buffer of Flatbuffers and the first error that a read found.
type fb struct {
	b   []byte
	err error
}

// failf sets the error of the buffer, if it holds none yet.
func (f *fb) failf(format string, args ...any) {
	if f.err == nil {
		f.err = fmt.Errorf("reading a message: "+format+": %w", append(args, ErrInvalid)...)
	}
}

// has reports whether n bytes at pos are inside the buffer.
func (f *fb) has(pos, n int) bool {
	if f.err != nil {
		return false
	}
	if pos < 0 || n < 0 || pos > len(f.b) || n > len(f.b)-pos {
		f.failf("position %d with %d bytes is outside %d bytes", pos, n, len(f.b))
		return false
	}
	return true
}

func (f *fb) u16(pos int) uint16 {
	if !f.has(pos, 2) {
		return 0
	}
	return binary.LittleEndian.Uint16(f.b[pos:])
}

func (f *fb) u32(pos int) uint32 {
	if !f.has(pos, 4) {
		return 0
	}
	return binary.LittleEndian.Uint32(f.b[pos:])
}

func (f *fb) i32(pos int) int32 { return int32(f.u32(pos)) }

func (f *fb) i64(pos int) int64 {
	if !f.has(pos, 8) {
		return 0
	}
	return int64(binary.LittleEndian.Uint64(f.b[pos:]))
}

// root returns the table at the start of the buffer.
func (f *fb) root() table {
	return f.table(int(f.u32(0)))
}

// table returns the table at pos, with its vtable.
func (f *fb) table(pos int) table {
	t := table{f: f, pos: pos}
	if !f.has(pos, 4) {
		return t
	}
	vt := pos - int(f.i32(pos))
	size := int(f.u16(vt))
	if f.err != nil || size < 4 || size%2 != 0 || !f.has(vt, size) {
		f.failf("the vtable at %d is not valid", vt)
		return t
	}
	t.vt, t.vsize = vt, size
	return t
}

// table is a table of Flatbuffers.
type table struct {
	f     *fb
	pos   int
	vt    int
	vsize int
}

// slot returns the position of field i, or -1 when the table does not hold it.
func (t table) slot(i int) int {
	if t.f.err != nil || t.vsize == 0 || 4+2*i+2 > t.vsize {
		return -1
	}
	off := int(t.f.u16(t.vt + 4 + 2*i))
	if off == 0 {
		return -1
	}
	return t.pos + off
}

func (t table) u8(i int, def uint8) uint8 {
	p := t.slot(i)
	if p < 0 || !t.f.has(p, 1) {
		return def
	}
	return t.f.b[p]
}

func (t table) bool(i int) bool { return t.u8(i, 0) != 0 }

func (t table) i16(i int, def int16) int16 {
	p := t.slot(i)
	if p < 0 {
		return def
	}
	return int16(t.f.u16(p))
}

func (t table) i32(i int, def int32) int32 {
	p := t.slot(i)
	if p < 0 {
		return def
	}
	return t.f.i32(p)
}

func (t table) i64(i int, def int64) int64 {
	p := t.slot(i)
	if p < 0 {
		return def
	}
	return t.f.i64(p)
}

// ref returns the position that the offset in field i names, or -1.
func (t table) ref(i int) int {
	p := t.slot(i)
	if p < 0 {
		return -1
	}
	return t.f.ref(p)
}

// ref returns the position that the offset at pos names.
func (f *fb) ref(pos int) int {
	off := f.u32(pos)
	if f.err != nil {
		return -1
	}
	target := pos + int(off)
	if off == 0 || target < pos || !f.has(target, 4) {
		f.failf("the offset at %d is not valid", pos)
		return -1
	}
	return target
}

// str returns the string in field i, or "".
func (t table) str(i int) string {
	p := t.ref(i)
	if p < 0 {
		return ""
	}
	return t.f.str(p)
}

// str returns the string at pos.
func (f *fb) str(pos int) string {
	n := int(f.u32(pos))
	if !f.has(pos+4, n) {
		return ""
	}
	return string(f.b[pos+4 : pos+4+n])
}

// table returns the table in field i, and whether it exists.
func (t table) table(i int) (table, bool) {
	p := t.ref(i)
	if p < 0 {
		return table{f: t.f}, false
	}
	return t.f.table(p), true
}

// vec returns the position of the first element of the vector in field i, and
// its length. The vector of an absent field has length 0. size is the size of
// one element, for the check that the vector fits the buffer.
func (t table) vec(i, size int) (int, int) {
	p := t.ref(i)
	if p < 0 {
		return 0, 0
	}
	n := int(t.f.u32(p))
	if t.f.err != nil {
		return 0, 0
	}
	if n < 0 || n > (len(t.f.b)-p-4)/size || !t.f.has(p+4, n*size) {
		t.f.failf("the vector at %d of %d elements does not fit", p, n)
		return 0, 0
	}
	return p + 4, n
}

// tableAt returns the table that the offset at pos names, for an element of a
// vector of tables.
func (f *fb) tableAt(pos int) table {
	p := f.ref(pos)
	if p < 0 {
		return table{f: f}
	}
	return f.table(p)
}
