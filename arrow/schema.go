package arrow

import (
	"fmt"
)

// Kind is the kind of the type of a column.
type Kind uint8

// The kinds that the package reads. The zero Kind is no type.
const (
	Null Kind = iota + 1
	Boolean
	Int8
	Int16
	Int32
	Int64
	Uint8
	Uint16
	Uint32
	Uint64
	Float32
	Float64
	Binary
	LargeBinary
	BinaryView
	String
	LargeString
	StringView
	FixedSizeBinary
	Date32
	Timestamp
	Decimal
	List
	LargeList
	FixedSizeList
	Struct
	Map
)

var kindNames = [...]string{
	Null: "Null", Boolean: "Boolean",
	Int8: "Int8", Int16: "Int16", Int32: "Int32", Int64: "Int64",
	Uint8: "UInt8", Uint16: "UInt16", Uint32: "UInt32", Uint64: "UInt64",
	Float32: "Float32", Float64: "Float64",
	Binary: "Binary", LargeBinary: "LargeBinary", BinaryView: "BinaryView", String: "String", LargeString: "LargeString", StringView: "StringView",
	FixedSizeBinary: "FixedSizeBinary", Date32: "Date32", Timestamp: "Timestamp", Decimal: "Decimal",
	List: "List", LargeList: "LargeList", FixedSizeList: "FixedSizeList", Struct: "Struct", Map: "Map",
}

// String returns the name of the kind.
func (k Kind) String() string {
	if int(k) < len(kindNames) && kindNames[k] != "" {
		return kindNames[k]
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// Unit is the unit of a Timestamp.
type Unit uint8

// The units of a Timestamp.
const (
	Second Unit = iota
	Millisecond
	Microsecond
	Nanosecond
)

// Type is the type of a column. A field of it holds a meaning for some kinds
// only, and zero for the others.
type Type struct {
	Kind Kind
	// Precision and Scale are those of a Decimal, and Bits is its width in
	// bits: 32, 64, 128 or 256.
	Precision int32
	Scale     int32
	Bits      int32
	// Unit and TimeZone are those of a Timestamp. TimeZone is "" for a
	// timestamp with no zone.
	Unit     Unit
	TimeZone string
	// Size is the width in bytes of a FixedSizeBinary, and the number of
	// elements of a FixedSizeList.
	Size int32
}

// Field is a column, or a child of a nested column.
type Field struct {
	Name     string
	Nullable bool
	Type     Type
	// Metadata is the custom metadata of the field, such as the key
	// Extension that Databend writes for a Variant.
	Metadata map[string]string
	// Children are the fields of a Struct, and the one element field of a
	// List, a LargeList and a FixedSizeList. A Map has one child, a Struct
	// of its key and its value.
	Children []*Field
}

// Schema is the schema of a stream.
type Schema struct {
	Fields []*Field
	// Metadata is the custom metadata of the schema, such as the key
	// response_header that Databend writes.
	Metadata map[string]string
}

// The union of the types of a field, and the units, in Schema.fbs of Arrow.
const (
	typeNull            = 1
	typeInt             = 2
	typeFloatingPoint   = 3
	typeBinary          = 4
	typeUtf8            = 5
	typeBool            = 6
	typeDecimal         = 7
	typeDate            = 8
	typeTimestamp       = 10
	typeList            = 12
	typeStruct          = 13
	typeFixedSizeBinary = 15
	typeFixedSizeList   = 16
	typeMap             = 17
	typeLargeBinary     = 19
	typeLargeUtf8       = 20
	typeLargeList       = 21
	typeBinaryView      = 23
	typeUtf8View        = 24
)

// maxDepth is the deepest nesting of types that the reader takes. A real type
// is a few levels deep, and the limit keeps a bad stream from filling the
// stack.
const maxDepth = 64

// maxFields is the most fields that a schema or a type holds.
const maxFields = 1 << 16

// readSchema reads a Schema table.
func readSchema(f *fb, t table) (*Schema, error) {
	s := &Schema{}
	if e := t.i16(0, 0); e != 0 {
		return nil, fmt.Errorf("reading the schema: a big-endian stream: %w", ErrUnsupported)
	}
	start, n := t.vec(1, 4)
	if f.err != nil {
		return nil, f.err
	}
	if n > maxFields {
		return nil, fmt.Errorf("reading the schema: %d fields: %w", n, ErrInvalid)
	}
	for i := range n {
		fld, err := readField(f, f.tableAt(start+4*i), 0)
		if err != nil {
			return nil, err
		}
		s.Fields = append(s.Fields, fld)
	}
	var err error
	if s.Metadata, err = readMetadata(f, t, 2); err != nil {
		return nil, err
	}
	return s, f.err
}

// readMetadata reads the vector of KeyValue in field i of t.
func readMetadata(f *fb, t table, i int) (map[string]string, error) {
	start, n := t.vec(i, 4)
	if f.err != nil {
		return nil, f.err
	}
	if n == 0 {
		return nil, nil
	}
	m := make(map[string]string, n)
	for k := range n {
		kv := f.tableAt(start + 4*k)
		m[kv.str(0)] = kv.str(1)
	}
	return m, f.err
}

// readField reads a Field table.
func readField(f *fb, t table, depth int) (*Field, error) {
	if f.err != nil {
		return nil, f.err
	}
	if depth > maxDepth {
		return nil, fmt.Errorf("reading a field: nested more than %d levels: %w", maxDepth, ErrInvalid)
	}
	fld := &Field{Name: t.str(0), Nullable: t.bool(1)}
	if t.slot(4) >= 0 {
		return nil, fmt.Errorf("reading the field %q: a dictionary: %w", fld.Name, ErrUnsupported)
	}
	typ, ok := t.table(3)
	tt := int(t.u8(2, 0))
	if f.err != nil {
		return nil, f.err
	}
	if !ok && tt != typeNull {
		return nil, fmt.Errorf("reading the field %q: no type: %w", fld.Name, ErrInvalid)
	}
	switch tt {
	case typeNull:
		fld.Type.Kind = Null
	case typeBool:
		fld.Type.Kind = Boolean
	case typeInt:
		bits, signed := typ.i32(0, 0), typ.bool(1)
		kinds := map[int32][2]Kind{8: {Uint8, Int8}, 16: {Uint16, Int16}, 32: {Uint32, Int32}, 64: {Uint64, Int64}}
		k, found := kinds[bits]
		if !found {
			return nil, fmt.Errorf("reading the field %q: an integer of %d bits: %w", fld.Name, bits, ErrUnsupported)
		}
		fld.Type.Kind = k[0]
		if signed {
			fld.Type.Kind = k[1]
		}
	case typeFloatingPoint:
		switch p := typ.i16(0, 0); p {
		case 1:
			fld.Type.Kind = Float32
		case 2:
			fld.Type.Kind = Float64
		default:
			return nil, fmt.Errorf("reading the field %q: a float of precision %d: %w", fld.Name, p, ErrUnsupported)
		}
	case typeBinary:
		fld.Type.Kind = Binary
	case typeLargeBinary:
		fld.Type.Kind = LargeBinary
	case typeUtf8:
		fld.Type.Kind = String
	case typeLargeUtf8:
		fld.Type.Kind = LargeString
	case typeBinaryView:
		fld.Type.Kind = BinaryView
	case typeUtf8View:
		fld.Type.Kind = StringView
	case typeFixedSizeBinary:
		fld.Type.Kind, fld.Type.Size = FixedSizeBinary, typ.i32(0, 0)
		if fld.Type.Size < 0 {
			return nil, fmt.Errorf("reading the field %q: a width of %d bytes: %w", fld.Name, fld.Type.Size, ErrInvalid)
		}
	case typeDecimal:
		fld.Type.Kind = Decimal
		fld.Type.Precision, fld.Type.Scale, fld.Type.Bits = typ.i32(0, 0), typ.i32(1, 0), typ.i32(2, 128)
		switch fld.Type.Bits {
		case 32, 64, 128, 256:
		default:
			return nil, fmt.Errorf("reading the field %q: a decimal of %d bits: %w", fld.Name, fld.Type.Bits, ErrUnsupported)
		}
	case typeDate:
		if u := typ.i16(0, 1); u != 0 {
			return nil, fmt.Errorf("reading the field %q: a date in milliseconds: %w", fld.Name, ErrUnsupported)
		}
		fld.Type.Kind = Date32
	case typeTimestamp:
		u := typ.i16(0, 0)
		if u < 0 || u > int16(Nanosecond) {
			return nil, fmt.Errorf("reading the field %q: a timestamp of unit %d: %w", fld.Name, u, ErrInvalid)
		}
		fld.Type.Kind, fld.Type.Unit, fld.Type.TimeZone = Timestamp, Unit(u), typ.str(1)
	case typeList:
		fld.Type.Kind = List
	case typeLargeList:
		fld.Type.Kind = LargeList
	case typeFixedSizeList:
		fld.Type.Kind, fld.Type.Size = FixedSizeList, typ.i32(0, 0)
		if fld.Type.Size < 0 {
			return nil, fmt.Errorf("reading the field %q: a list of %d elements: %w", fld.Name, fld.Type.Size, ErrInvalid)
		}
	case typeStruct:
		fld.Type.Kind = Struct
	case typeMap:
		fld.Type.Kind = Map
	default:
		return nil, fmt.Errorf("reading the field %q: the type %d: %w", fld.Name, tt, ErrUnsupported)
	}
	if f.err != nil {
		return nil, f.err
	}
	start, n := t.vec(5, 4)
	if f.err != nil {
		return nil, f.err
	}
	if n > maxFields {
		return nil, fmt.Errorf("reading the field %q: %d children: %w", fld.Name, n, ErrInvalid)
	}
	for i := range n {
		c, err := readField(f, f.tableAt(start+4*i), depth+1)
		if err != nil {
			return nil, err
		}
		fld.Children = append(fld.Children, c)
	}
	if err := checkChildren(fld); err != nil {
		return nil, err
	}
	var err error
	if fld.Metadata, err = readMetadata(f, t, 6); err != nil {
		return nil, err
	}
	return fld, f.err
}

// checkChildren checks that a field has the children that its kind needs.
func checkChildren(f *Field) error {
	want := -1
	switch f.Type.Kind {
	case List, LargeList, FixedSizeList, Map:
		want = 1
	case Struct:
	default:
		want = 0
	}
	if want >= 0 && len(f.Children) != want {
		return fmt.Errorf("reading the field %q: a %s with %d children: %w", f.Name, f.Type.Kind, len(f.Children), ErrInvalid)
	}
	if f.Type.Kind == Map {
		if c := f.Children[0]; c.Type.Kind != Struct || len(c.Children) != 2 {
			return fmt.Errorf("reading the field %q: the entries of a Map are not a Struct of two fields: %w", f.Name, ErrInvalid)
		}
	}
	return nil
}
