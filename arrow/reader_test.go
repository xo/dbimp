package arrow

import (
	"bytes"
	"errors"
	"io"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

// readAll reads a whole stream, and returns its schema and its batches.
func readAll(t *testing.T, data []byte) (*Schema, []*Batch) {
	t.Helper()
	rd, err := NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	var out []*Batch
	for {
		b, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return rd.Schema(), out
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		out = append(out, b)
	}
}

// ints returns the values of an integer array, with nil for NULL.
func ints(a *Array) []any {
	var out []any
	for i := range a.Len {
		switch {
		case a.IsNull(i):
			out = append(out, nil)
		case a.Field.Type.Kind >= Uint8 && a.Field.Type.Kind <= Uint64:
			out = append(out, a.Uint(i))
		default:
			out = append(out, a.Int(i))
		}
	}
	return out
}

func TestReadIntegers(t *testing.T) {
	t.Parallel()
	fields := []fld{
		fInt("a", 32, true, true),
		fInt("b", 8, false, false),
		fInt("c", 64, true, false),
		fInt("d", 16, true, false),
		fInt("e", 64, false, false),
		fOf("f", tDate, false),
	}
	fields[5].body = tbl{0: fi16(0)}
	data := stream(
		schemaMessage(fields, nil),
		recordBatch(batchSpec{
			length: 3,
			nodes:  [][2]int64{{3, 1}, {3, 0}, {3, 0}, {3, 0}, {3, 0}, {3, 0}},
			buffers: [][]byte{
				bits(true, false, true), le32(-5, 0, 2147483647),
				nil, {1, 2, 255},
				nil, le64(-1, 0, 9223372036854775807),
				nil, {0xFE, 0xFF, 0x02, 0x00, 0x00, 0x80},
				nil, le64(0, 1, -1),
				nil, le32(-1, 0, 20000),
			},
		}),
	)
	s, bs := readAll(t, data)
	if len(s.Fields) != 6 || len(bs) != 1 || bs[0].Len != 3 {
		t.Fatalf("read %d fields and %d batches", len(s.Fields), len(bs))
	}
	want := [][]any{
		{int64(-5), nil, int64(2147483647)},
		{uint64(1), uint64(2), uint64(255)},
		{int64(-1), int64(0), int64(9223372036854775807)},
		{int64(-2), int64(2), int64(-32768)},
		{uint64(0), uint64(1), uint64(18446744073709551615)},
		{int64(-1), int64(0), int64(20000)},
	}
	for i, col := range bs[0].Columns {
		if got := ints(col); !reflect.DeepEqual(got, want[i]) {
			t.Errorf("column %s = %v, want %v", col.Field.Name, got, want[i])
		}
	}
	if k := s.Fields[5].Type.Kind; k != Date32 {
		t.Errorf("the date is a %s", k)
	}
}

func TestReadFloatsBoolsStrings(t *testing.T) {
	t.Parallel()
	fields := []fld{
		{name: "f", typ: tFloat, body: tbl{0: fi16(1)}},
		{name: "d", typ: tFloat, body: tbl{0: fi16(2)}},
		fOf("b", tBool, true),
		fOf("s", tUtf8, true),
		fOf("l", tLargeUtf8, false),
		fOf("bin", tLargeBinary, false),
		{name: "fb", typ: tFixedSizeBinary, body: tbl{0: fi32(2)}},
	}
	data := stream(
		schemaMessage(fields, map[string]string{"k": "v"}),
		recordBatch(batchSpec{
			length: 3,
			nodes:  [][2]int64{{3, 0}, {3, 0}, {3, 1}, {3, 1}, {3, 0}, {3, 0}, {3, 0}},
			buffers: [][]byte{
				nil, {0, 0, 0xC0, 0x3F, 0, 0, 0x80, 0xFF, 0, 0, 0, 0},
				nil, le64(0x3FF8000000000000, 0, 0x7FF0000000000000),
				bits(true, false, true), bits(true, false, false),
				bits(true, true, false), le32(0, 1, 3, 3), []byte("abc"),
				nil, le64(0, 0, 2, 7), []byte("xyhello"),
				nil, le64(0, 0, 1, 1), {0xAB},
				nil, {1, 2, 3, 4, 5, 6},
			},
		}),
	)
	s, bs := readAll(t, data)
	if s.Metadata["k"] != "v" {
		t.Errorf("the metadata is %v", s.Metadata)
	}
	c := bs[0].Columns
	if c[0].Float32(0) != 1.5 || !(c[0].Float32(1) < 0) || c[0].Float32(2) != 0 {
		t.Errorf("the Float32 values are wrong")
	}
	if c[1].Float64(0) != 1.5 || c[1].Float64(2) < 1e300 {
		t.Errorf("the Float64 values are wrong")
	}
	if !c[2].Bool(0) || !c[2].IsNull(1) || c[2].Bool(2) {
		t.Errorf("the Boolean values are wrong")
	}
	if c[3].String(0) != "a" || c[3].String(1) != "bc" || !c[3].IsNull(2) {
		t.Errorf("the String values are wrong: %q %q", c[3].String(0), c[3].String(1))
	}
	if c[4].String(0) != "" || c[4].String(1) != "xy" || c[4].String(2) != "hello" {
		t.Errorf("the LargeString values are wrong")
	}
	if !bytes.Equal(c[5].Bytes(1), []byte{0xAB}) || len(c[5].Bytes(0)) != 0 {
		t.Errorf("the LargeBinary values are wrong")
	}
	if !bytes.Equal(c[6].Bytes(2), []byte{5, 6}) {
		t.Errorf("the FixedSizeBinary values are wrong")
	}
}

func TestReadDecimalAndTimestamp(t *testing.T) {
	t.Parallel()
	minus := make([]byte, 16)
	for i := range minus {
		minus[i] = 0xFF
	}
	one := make([]byte, 16)
	one[0] = 1
	fields := []fld{
		{name: "d", typ: tDecimal, nullable: true, body: tbl{0: fi32(38), 1: fi32(2), 2: fi32(128)}},
		{name: "d64", typ: tDecimal, body: tbl{0: fi32(10), 1: fi32(2), 2: fi32(64)}},
		{name: "t", typ: tTimestamp, body: tbl{0: fi16(2), 1: fref(str("UTC"))}},
	}
	data := stream(
		schemaMessage(fields, nil),
		recordBatch(batchSpec{
			length: 2,
			nodes:  [][2]int64{{2, 0}, {2, 0}, {2, 0}},
			buffers: [][]byte{
				nil, append(append([]byte{}, minus...), one...),
				nil, le64(250, -250),
				nil, le64(1790665496123456, -1),
			},
		}),
	)
	s, bs := readAll(t, data)
	if ty := s.Fields[0].Type; ty.Precision != 38 || ty.Scale != 2 || ty.Bits != 128 {
		t.Errorf("the decimal type is %+v", ty)
	}
	if ty := s.Fields[2].Type; ty.Unit != Microsecond || ty.TimeZone != "UTC" {
		t.Errorf("the timestamp type is %+v", ty)
	}
	c := bs[0].Columns
	if c[0].Decimal(0).Cmp(big.NewInt(-1)) != 0 || c[0].Decimal(1).Cmp(big.NewInt(1)) != 0 {
		t.Errorf("the Decimal128 values are %v and %v", c[0].Decimal(0), c[0].Decimal(1))
	}
	if c[1].Decimal(0).Int64() != 250 || c[1].Decimal(1).Int64() != -250 {
		t.Errorf("the Decimal64 values are wrong")
	}
	if c[2].Int(0) != 1790665496123456 || c[2].Int(1) != -1 {
		t.Errorf("the Timestamp values are wrong")
	}
}

func TestReadNested(t *testing.T) {
	t.Parallel()
	list := fld{name: "l", typ: tLargeList, nullable: true, children: []fld{fInt("item", 32, true, true)}}
	strct := fld{name: "s", typ: tStruct, children: []fld{fInt("1", 32, true, false), fOf("2", tUtf8, true)}}
	mp := fld{name: "m", typ: tMap, children: []fld{{name: "entries", typ: tStruct, children: []fld{fOf("key", tUtf8, false), fInt("value", 32, true, true)}}}}
	fsl := fld{name: "v", typ: tFixedSizeList, body: tbl{0: fi32(2)}, children: []fld{{name: "item", typ: tFloat, body: tbl{0: fi16(1)}}}}
	data := stream(
		schemaMessage([]fld{list, strct, mp, fsl}, nil),
		recordBatch(batchSpec{
			length: 2,
			nodes: [][2]int64{
				{2, 1}, {3, 1}, // list, its items
				{2, 0}, {2, 0}, {2, 1}, // struct, 1, 2
				{2, 0}, {3, 0}, {3, 0}, {3, 0}, // map, entries, keys, values
				{2, 0}, {4, 0}, // vector, floats
			},
			buffers: [][]byte{
				bits(true, false), le64(0, 3, 3), bits(true, false, true), le32(7, 0, 9),
				nil, nil, le32(1, 2), bits(true, false), le32(0, 1, 1), []byte("a"),
				nil, le32(0, 2, 3), nil, nil, le32(0, 1, 2, 3), []byte("abc"), nil, le32(1, 2, 3),
				nil, nil, {0, 0, 0x80, 0x3F, 0, 0, 0, 0x40, 0, 0, 0x40, 0x40, 0, 0, 0x80, 0x40},
			},
		}),
	)
	// The map entries struct has a validity buffer, and the struct has none
	// of data, so the buffers above hold: struct validity, key validity, key
	// offsets, key data, value validity, value data.
	_, bs := readAll(t, data)
	c := bs[0].Columns
	l := c[0]
	if !l.IsNull(1) || l.IsNull(0) {
		t.Errorf("the list NULL is wrong")
	}
	lo, hi := l.Range(0)
	if lo != 0 || hi != 3 || l.Child(0).Int(lo) != 7 || !l.Child(0).IsNull(1) || l.Child(0).Int(2) != 9 {
		t.Errorf("the list holds %d to %d", lo, hi)
	}
	if c[1].Child(0).Int(1) != 2 || c[1].Child(1).String(0) != "a" || !c[1].Child(1).IsNull(1) {
		t.Errorf("the struct is wrong")
	}
	lo, hi = c[2].Range(1)
	if lo != 2 || hi != 3 || c[2].Child(0).Child(0).String(2) != "c" || c[2].Child(0).Child(1).Int(0) != 1 {
		t.Errorf("the map holds %d to %d", lo, hi)
	}
	lo, hi = c[3].Range(1)
	if lo != 2 || hi != 4 || c[3].Child(0).Float32(2) != 3 || c[3].Child(0).Float32(3) != 4 {
		t.Errorf("the vector holds %d to %d", lo, hi)
	}
}

func TestReadViews(t *testing.T) {
	t.Parallel()
	long := "a string longer than twelve bytes"
	view := func(s string, idx, off int32) []byte {
		b := le32(int32(len(s)))
		if len(s) <= 12 {
			b = append(b, s...)
			return append(b, make([]byte, 12-len(s))...)
		}
		b = append(b, s[:4]...)
		return append(b, append(le32(idx), le32(off)...)...)
	}
	views := append(view("short", 0, 0), view(long, 0, 0)...)
	views = append(views, view("", 0, 0)...)
	data := stream(
		schemaMessage([]fld{fOf("s", tUtf8View, true), fOf("b", tBinaryView, false)}, nil),
		recordBatch(batchSpec{
			length:   3,
			nodes:    [][2]int64{{3, 1}, {3, 0}},
			variadic: []int64{1, 1},
			buffers:  [][]byte{bits(true, true, false), views, []byte(long), nil, views, []byte(long)},
		}),
	)
	_, bs := readAll(t, data)
	s := bs[0].Columns[0]
	if s.String(0) != "short" || s.String(1) != long || !s.IsNull(2) {
		t.Errorf("the string views are %q, %q", s.String(0), s.String(1))
	}
	if string(bs[0].Columns[1].Bytes(0)) != "short" {
		t.Errorf("the binary view is wrong")
	}
}

func TestReadCompressed(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{lz4Frame, lz4Stored} {
		long := bytes.Repeat([]byte{7, 0, 0, 0}, 300)
		data := stream(
			schemaMessage([]fld{fInt("a", 32, true, false)}, nil),
			recordBatch(batchSpec{
				length:  300,
				lz4:     mode,
				nodes:   [][2]int64{{300, 0}},
				buffers: [][]byte{nil, long},
			}),
		)
		_, bs := readAll(t, data)
		if bs[0].Columns[0].Int(299) != 7 {
			t.Errorf("mode %d: the compressed column is wrong", mode)
		}
	}
}

func TestReadStreamEnds(t *testing.T) {
	t.Parallel()
	schema := schemaMessage([]fld{fInt("a", 32, true, false)}, nil)
	batch := recordBatch(batchSpec{length: 1, nodes: [][2]int64{{1, 0}}, buffers: [][]byte{nil, le32(5)}})
	for name, data := range map[string][]byte{
		"with the end marker":    stream(schema, batch),
		"without the end marker": append(append([]byte{}, schema...), batch...),
		"no batch":               stream(schema),
	} {
		_, bs := readAll(t, data)
		want := 1
		if name == "no batch" {
			want = 0
		}
		if len(bs) != want {
			t.Errorf("%s: read %d batches, want %d", name, len(bs), want)
		}
	}
}

func TestReadFromSlowReader(t *testing.T) {
	t.Parallel()
	data := stream(
		schemaMessage([]fld{fInt("a", 32, true, false)}, nil),
		recordBatch(batchSpec{length: 1, nodes: [][2]int64{{1, 0}}, buffers: [][]byte{nil, le32(5)}}),
		recordBatch(batchSpec{length: 1, nodes: [][2]int64{{1, 0}}, buffers: [][]byte{nil, le32(6)}}),
	)
	rd, err := NewReader(iotest.OneByteReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []int64{5, 6} {
		b, err := rd.Next()
		if err != nil || b.Columns[0].Int(0) != want {
			t.Fatalf("Next = %v, %v, want %d", b, err, want)
		}
	}
	if _, err := rd.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("Next at the end = %v, want io.EOF", err)
	}
	if _, err := rd.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("Next again = %v, want io.EOF", err)
	}
}

func TestReadUnsupported(t *testing.T) {
	t.Parallel()
	good := recordBatch(batchSpec{length: 1, nodes: [][2]int64{{1, 0}}, buffers: [][]byte{nil, le32(5)}})
	for name, data := range map[string][]byte{
		"a union":           stream(schemaMessage([]fld{fOf("u", 14, false)}, nil)),
		"a time":            stream(schemaMessage([]fld{fOf("u", 9, false)}, nil)),
		"a dictionary":      stream(schemaMessage([]fld{{name: "d", typ: tInt, body: tbl{0: fi32(32), 1: fbool(true)}}}, nil), mkMessage(headerDictionary, tbl{}, nil)),
		"a 128-bit integer": stream(schemaMessage([]fld{fInt("a", 128, true, false)}, nil)),
		"a half float":      stream(schemaMessage([]fld{{name: "a", typ: tFloat, body: tbl{0: fi16(0)}}}, nil)),
		"zstd": stream(schemaMessage([]fld{fInt("a", 32, true, false)}, nil),
			mkMessage(headerRecordBatch, tbl{0: fi64(1), 1: fref(structs{1, le64(1, 0)}), 2: fref(structs{2, le64(0, 0, 0, 4)}), 3: fref(tbl{0: fi8(1)})}, good[:0])),
	} {
		rd, err := NewReader(bytes.NewReader(data))
		if err == nil {
			_, err = rd.Next()
		}
		if !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: got %v, want ErrUnsupported", name, err)
		}
	}
}

// TestReadBadInput feeds the reader streams that are cut and streams that are
// changed, and checks that it returns an error or a value, and never panics.
func TestReadBadInput(t *testing.T) {
	t.Parallel()
	data := stream(
		schemaMessage([]fld{fInt("a", 32, true, true), fOf("s", tUtf8, true), {name: "l", typ: tList, children: []fld{fInt("item", 32, true, false)}}}, map[string]string{"k": "v"}),
		recordBatch(batchSpec{
			length: 2,
			nodes:  [][2]int64{{2, 1}, {2, 0}, {2, 0}, {3, 0}},
			buffers: [][]byte{
				bits(true, false), le32(1, 2),
				nil, le32(0, 1, 3), []byte("abc"),
				nil, le32(0, 1, 3), nil, le32(1, 2, 3),
			},
		}),
	)
	drain := func(b []byte) error {
		rd, err := NewReader(bytes.NewReader(b))
		if err != nil {
			return err
		}
		for {
			batch, err := rd.Next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			for _, c := range batch.Columns {
				touch(c)
			}
		}
	}
	if err := drain(data); err != nil {
		t.Fatalf("the good stream: %v", err)
	}
	for n := range len(data) - 8 {
		err := drain(data[:n])
		if n < 8 && err == nil {
			t.Errorf("a stream of %d bytes read with no error", n)
		}
		if err != nil && !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrUnsupported) {
			t.Errorf("a stream cut at %d gave %v, which wraps neither sentinel", n, err)
		}
	}
	for i := range data {
		for _, v := range []byte{0, 0xFF, data[i] ^ 0x55} {
			mutated := bytes.Clone(data)
			mutated[i] = v
			_ = drain(mutated)
		}
	}
}

// touch reads every value of a, as a caller does.
func touch(a *Array) {
	for i := range a.Len {
		touchAt(a, i)
	}
}

// touchAt reads the value at row i of a, and its elements.
func touchAt(a *Array, i int) {
	if a.IsNull(i) {
		return
	}
	switch k := a.Field.Type.Kind; k {
	case Boolean:
		a.Bool(i)
	case Int8, Int16, Int32, Int64, Date32, Timestamp:
		a.Int(i)
	case Uint8, Uint16, Uint32, Uint64:
		a.Uint(i)
	case Float32:
		a.Float32(i)
	case Float64:
		a.Float64(i)
	case Decimal:
		a.Decimal(i)
		a.Raw(i)
	case FixedSizeBinary, Binary, LargeBinary, BinaryView:
		a.Bytes(i)
	case String, LargeString, StringView:
		a.String(i)
	case List, LargeList, Map, FixedSizeList:
		lo, hi := a.Range(i)
		for r := lo; r < hi; r++ {
			touchAt(a.Child(0), r)
		}
	case Struct:
		for c := range a.Field.Children {
			touchAt(a.Child(c), i)
		}
	}
}

func TestReadFalseLengths(t *testing.T) {
	t.Parallel()
	schema := schemaMessage([]fld{fInt("a", 32, true, false)}, nil)
	for name, data := range map[string][]byte{
		"a huge message length": {0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F},
		"a negative length":     {0xFF, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00, 0x80},
		"no message":            {},
		"the end marker first":  eos(),
		"a few bytes":           {1, 2, 3},
	} {
		if _, err := NewReader(bytes.NewReader(data)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
	// A batch with no nodes and no buffers is not valid for its schema.
	rd, err := NewReader(bytes.NewReader(append(bytes.Clone(schema), mkMessage(headerRecordBatch, tbl{0: fi64(1)}, nil)...)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rd.Next(); !errors.Is(err, ErrInvalid) {
		t.Errorf("a batch with no buffers gave %v, want ErrInvalid", err)
	}
}

func TestReadBadBatches(t *testing.T) {
	t.Parallel()
	schema := schemaMessage([]fld{fInt("a", 32, true, false), fOf("s", tUtf8, false)}, nil)
	for name, b := range map[string]batchSpec{
		"too few buffers":   {length: 1, nodes: [][2]int64{{1, 0}, {1, 0}}, buffers: [][]byte{nil, le32(1)}},
		"too few nodes":     {length: 1, nodes: [][2]int64{{1, 0}}, buffers: [][]byte{nil, le32(1), nil, le32(0, 0), nil}},
		"short data":        {length: 3, nodes: [][2]int64{{3, 0}, {3, 0}}, buffers: [][]byte{nil, le32(1), nil, le32(0, 0, 0, 0), nil}},
		"offsets that fall": {length: 1, nodes: [][2]int64{{1, 0}, {1, 0}}, buffers: [][]byte{nil, le32(1), nil, le32(2, 1), []byte("abc")}},
		"offset too large":  {length: 1, nodes: [][2]int64{{1, 0}, {1, 0}}, buffers: [][]byte{nil, le32(1), nil, le32(0, 9), []byte("abc")}},
		"more nulls":        {length: 1, nodes: [][2]int64{{1, 5}, {1, 0}}, buffers: [][]byte{nil, le32(1), nil, le32(0, 0), nil}},
		"a short validity":  {length: 9, nodes: [][2]int64{{9, 1}, {9, 0}}, buffers: [][]byte{{1}, le32(1, 2, 3, 4, 5, 6, 7, 8, 9), nil, le32(0, 0, 0, 0, 0, 0, 0, 0, 0, 0), nil}},
		"a wrong length":    {length: 2, nodes: [][2]int64{{1, 0}, {2, 0}}, buffers: [][]byte{nil, le32(1), nil, le32(0, 0, 0), nil}},
	} {
		rd, err := NewReader(bytes.NewReader(stream(schema, recordBatch(b))))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rd.Next(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
		if _, err := rd.Next(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: the second Next gave %v, want the same error", name, err)
		}
	}
}

func TestSentinels(t *testing.T) {
	t.Parallel()
	if !strings.Contains(ErrInvalid.Error(), "invalid") || !strings.Contains(ErrUnsupported.Error(), "unsupported") {
		t.Error("a sentinel has the wrong text")
	}
}

func FuzzReader(f *testing.F) {
	f.Add(stream(
		schemaMessage([]fld{fInt("a", 32, true, true), fOf("s", tUtf8, true)}, map[string]string{"k": "v"}),
		recordBatch(batchSpec{
			length:  2,
			nodes:   [][2]int64{{2, 1}, {2, 0}},
			buffers: [][]byte{bits(true, false), le32(1, 2), nil, le32(0, 1, 3), []byte("abc")},
		}),
	))
	f.Add(stream(
		schemaMessage([]fld{fOf("s", tUtf8View, true)}, nil),
		recordBatch(batchSpec{length: 1, nodes: [][2]int64{{1, 0}}, variadic: []int64{0}, buffers: [][]byte{nil, bytes.Repeat([]byte{1}, 16)}, lz4: lz4Frame}),
	))
	f.Fuzz(func(t *testing.T, data []byte) {
		rd, err := NewReader(bytes.NewReader(data))
		if err != nil {
			return
		}
		for range 64 {
			b, err := rd.Next()
			if err != nil {
				return
			}
			for _, c := range b.Columns {
				touch(c)
			}
		}
	})
}
