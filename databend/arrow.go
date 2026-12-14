package databend

import (
	"database/sql/driver"
	"encoding/binary"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/arrow"
)

// The Arrow reader of the driver (D241). A response of Arrow is a stream whose
// schema holds the JSON of the response, apart from its rows, in the metadata
// key response_header, and whose record batches hold the rows (measured,
// docs/DATABEND.md). The head of the response is the same object as in JSON,
// so p.member reads it, and the columns come from the fields of Arrow.

const (
	// arrowType is the media type of a response of Arrow, which the request
	// asks for in Accept.
	arrowType = "application/vnd.apache.arrow.stream"
	// arrowVersion is the value of arrow_result_version_max that the driver
	// sends. Version 2 sends a Variant as text of JSON, where version 1 sends
	// it as JSONB (measured on 1.2.976).
	arrowVersion = 2
)

// The names of the extensions that Databend writes in the metadata of a field,
// under the key Extension (measured).
const (
	extensionKey         = "Extension"
	extensionEmptyArray  = "EmptyArray"
	extensionEmptyMap    = "EmptyMap"
	extensionVariant     = "Variant"
	extensionBitmap      = "Bitmap"
	extensionGeometry    = "Geometry"
	extensionGeography   = "Geography"
	extensionInterval    = "Interval"
	extensionVector      = "Vector"
	extensionTimestampTZ = "TimestampTz"
)

// isArrow reports whether the response res is a stream of Arrow.
func isArrow(res *http.Response) bool {
	return strings.HasPrefix(res.Header.Get("Content-Type"), arrowType)
}

// arrowPage reads a response of Arrow, one record batch at a time (D25).
type arrowPage struct {
	body io.ReadCloser
	rd   *arrow.Reader
	p    *page
	cur  *arrow.Batch
	at   int
	done bool
}

// ensure the interface.
var _ pageReader = (*arrowPage)(nil)

// newArrowPage returns a reader of the body of res.
func newArrowPage(res *http.Response) *arrowPage {
	return &arrowPage{body: res.Body}
}

// head reads the schema, which holds the head of the response and the names and
// the types of the columns.
func (r *arrowPage) head(p *page) error {
	r.p = p
	rd, err := arrow.NewReader(r.body)
	if err != nil {
		return r.fail(arrowError("reading the schema of the response", err))
	}
	r.rd = rd
	schema := rd.Schema()
	header, ok := schema.Metadata["response_header"]
	if !ok {
		return r.fail(fmt.Errorf("reading the schema of the response: no response_header: %w", dbimp.ErrInvalidValue))
	}
	if err := readHeader(p, header); err != nil {
		return r.fail(err)
	}
	p.cols, p.types = make([]string, len(schema.Fields)), make([]*colType, len(schema.Fields))
	for i, f := range schema.Fields {
		name, err := arrowTypeName(f, true)
		if err != nil {
			return r.fail(err)
		}
		t, err := parseType(name)
		if err != nil {
			return r.fail(err)
		}
		p.cols[i], p.types[i] = f.Name, t
	}
	return nil
}

// readHeader reads the JSON of the response_header of an Arrow response into
// p. Its schema and data are empty, and the fields of Arrow replace them.
func readHeader(p *page, header string) error {
	dec := jsontext.NewDecoder(strings.NewReader(header))
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '{' {
		return fmt.Errorf("reading the response_header: no object: %w", errors.Join(err, dbimp.ErrInvalidValue))
	}
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return fmt.Errorf("reading the response_header: %w", err)
		}
		name := tok.String()
		v, err := dec.ReadValue()
		if err != nil {
			return fmt.Errorf("reading the member %s of the response_header: %w", name, err)
		}
		if name != "schema" && name != "data" {
			if err := p.member(name, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// arrowTypeName returns the name of the type of f in the form of schema, such
// as Nullable(Array(Int32 NULL)), so that the type is the one that JSON gives
// (D118). top is true for a column, which writes Nullable(T), and false for an
// element, which writes T NULL.
func arrowTypeName(f *arrow.Field, top bool) (string, error) {
	base, err := arrowBase(f)
	if err != nil {
		return "", err
	}
	if !f.Nullable || f.Type.Kind == arrow.Null {
		return base, nil
	}
	if top {
		return "Nullable(" + base + ")", nil
	}
	return base + " NULL", nil
}

// arrowBase returns the name of the type of f without its nullability.
func arrowBase(f *arrow.Field) (string, error) {
	t := f.Type
	ext := f.Metadata[extensionKey]
	switch ext {
	case "":
	case extensionEmptyArray:
		return "Array(Nothing)", nil
	case extensionEmptyMap:
		return "Map(Nothing)", nil
	case extensionVariant:
		if t.Kind == arrow.Binary || t.Kind == arrow.LargeBinary {
			// Version 1 of the result, and a release before 1.2.899, send the
			// JSONB of Databend, which the driver does not read.
			return "", fmt.Errorf("reading the column %s: the server sends a Variant as JSONB, which only encoding=json reads, and from 1.2.899 the server sends it as JSON text: %w", f.Name, dbimp.ErrNotSupported)
		}
		return "Variant", nil
	case extensionBitmap:
		return "Bitmap", nil
	case extensionGeometry:
		return "Geometry", nil
	case extensionGeography:
		return "Geography", nil
	case extensionInterval:
		return "Interval", nil
	case extensionTimestampTZ:
		return "Timestamp_Tz", nil
	case extensionVector:
		return "Vector(" + strconv.Itoa(int(t.Size)) + ")", nil
	default:
		return "", fmt.Errorf("reading the column %s: the extension %q: %w", f.Name, ext, dbimp.ErrNotSupported)
	}
	switch t.Kind {
	case arrow.Null:
		return "Null", nil
	case arrow.Boolean:
		return "Boolean", nil
	case arrow.Int8, arrow.Int16, arrow.Int32, arrow.Int64, arrow.Uint8, arrow.Uint16, arrow.Uint32, arrow.Uint64, arrow.Float32, arrow.Float64:
		return t.Kind.String(), nil
	case arrow.Binary, arrow.LargeBinary, arrow.BinaryView, arrow.FixedSizeBinary:
		return "Binary", nil
	case arrow.String, arrow.LargeString, arrow.StringView:
		return "String", nil
	case arrow.Date32:
		return "Date", nil
	case arrow.Timestamp:
		return "Timestamp", nil
	case arrow.Decimal:
		return fmt.Sprintf("Decimal(%d, %d)", t.Precision, t.Scale), nil
	case arrow.List, arrow.LargeList:
		inner, err := arrowTypeName(f.Children[0], false)
		return "Array(" + inner + ")", err
	case arrow.Map:
		entry := f.Children[0]
		key, err := arrowTypeName(entry.Children[0], false)
		if err != nil {
			return "", err
		}
		val, err := arrowTypeName(entry.Children[1], false)
		return "Map(" + key + ", " + val + ")", err
	case arrow.Struct:
		parts := make([]string, len(f.Children))
		for i, c := range f.Children {
			inner, err := arrowTypeName(c, false)
			if err != nil {
				return "", err
			}
			// Databend names the fields of an unnamed tuple 1, 2 and so on.
			if c.Name != strconv.Itoa(i+1) {
				inner = c.Name + " " + inner
			}
			parts[i] = inner
		}
		return "Tuple(" + strings.Join(parts, ", ") + ")", nil
	}
	return "", fmt.Errorf("reading the column %s: the Arrow type %s: %w", f.Name, t.Kind, dbimp.ErrNotSupported)
}

// row decodes the next row of the current batch, and reads the next batch when
// the current one ends.
func (r *arrowPage) row(dest []driver.Value) error {
	for r.cur == nil || r.at >= r.cur.Len {
		if r.done {
			return io.EOF
		}
		b, err := r.rd.Next()
		if errors.Is(err, io.EOF) {
			r.done = true
			return io.EOF
		}
		if err != nil {
			return arrowError("reading a record batch", err)
		}
		if len(b.Columns) != len(r.p.types) {
			return fmt.Errorf("reading a record batch: %d columns where the schema has %d: %w", len(b.Columns), len(r.p.types), dbimp.ErrInvalidValue)
		}
		r.cur, r.at = b, 0
	}
	for i, col := range r.cur.Columns {
		v, err := r.p.fmt.arrowValue(r.p.types[i], col, r.at)
		if err != nil {
			return fmt.Errorf("reading the column %s: %w", r.p.cols[i], err)
		}
		dest[i] = v
	}
	r.at++
	return nil
}

// tail reads to the end of the body, which holds nothing after the stream, and
// closes it.
func (r *arrowPage) tail(*page) error {
	n, err := io.Copy(io.Discard, r.body)
	if err == nil && n > 0 {
		err = fmt.Errorf("reading the end of the response: %d bytes after the stream: %w", n, dbimp.ErrInvalidValue)
	}
	return errors.Join(err, r.body.Close())
}

// fail closes the body, and returns err.
func (r *arrowPage) fail(err error) error {
	return errors.Join(err, r.body.Close())
}

// arrowError wraps an error of the package arrow, so that it also matches the
// sentinel of the module.
func arrowError(what string, err error) error {
	switch {
	case errors.Is(err, arrow.ErrUnsupported):
		return fmt.Errorf("%s: %w: %w", what, dbimp.ErrNotSupported, err)
	case errors.Is(err, arrow.ErrInvalid):
		return fmt.Errorf("%s: %w: %w", what, dbimp.ErrInvalidValue, err)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// arrowValue returns the Go value at row i of the array a, which holds a value
// of the type t. It returns the value that decode returns for the text of the
// same value in JSON, so that a caller cannot tell the two encodings apart
// (D118, D119 and D136).
func (f *format) arrowValue(t *colType, a *arrow.Array, i int) (any, error) {
	if a.IsNull(i) {
		return nil, nil
	}
	ext := a.Field.Metadata[extensionKey]
	switch t.kind {
	case kindArray:
		if ext == extensionEmptyArray {
			return []any{}, nil
		}
		elem := &colType{name: "Nothing", kind: kindNothing}
		if len(t.elems) == 1 {
			elem = t.elems[0]
		}
		lo, hi := a.Range(i)
		out := make([]any, 0, hi-lo)
		for k := lo; k < hi; k++ {
			v, err := f.arrowValue(elem, a.Child(0), k)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case kindTuple:
		out := make([]any, 0, len(t.elems))
		for k, e := range t.elems {
			v, err := f.arrowValue(e, a.Child(k), i)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case kindMap:
		return f.arrowMap(t, a, i, ext)
	case kindVector:
		lo, hi := a.Range(i)
		vec := make(dbimp.Vector[float32], 0, hi-lo)
		for k := lo; k < hi; k++ {
			vec = append(vec, a.Child(0).Float32(k))
		}
		return vec, nil
	}
	return f.arrowScalar(t, a, i)
}

// arrowMap returns the value of a Map: a map[string]any for a key of String,
// and a map[any]any for any other key (D119).
func (f *format) arrowMap(t *colType, a *arrow.Array, i int, ext string) (any, error) {
	if ext == extensionEmptyMap || len(t.elems) < 2 {
		return map[string]any{}, nil
	}
	entries := a.Child(0)
	keys, vals := entries.Child(0), entries.Child(1)
	lo, hi := a.Range(i)
	strKeys := t.elems[0].kind == kindString
	ms := map[string]any{}
	ma := map[any]any{}
	for k := lo; k < hi; k++ {
		key, err := f.arrowValue(t.elems[0], keys, k)
		if err != nil {
			return nil, err
		}
		v, err := f.arrowValue(t.elems[1], vals, k)
		if err != nil {
			return nil, err
		}
		if strKeys {
			ks, _ := key.(string)
			ms[ks] = v
		} else {
			ma[key] = v
		}
	}
	if strKeys {
		return ms, nil
	}
	return ma, nil
}

// arrowScalar returns the value at row i of an array that holds a type with no
// elements.
func (f *format) arrowScalar(t *colType, a *arrow.Array, i int) (any, error) {
	switch t.kind {
	case "int8", "int16", "int32", "int64":
		return a.Int(i), nil
	case "uint8", "uint16", "uint32":
		return int64(a.Uint(i)), nil
	case "uint64":
		// A UInt64 is a uint64, whatever its value (D138).
		return a.Uint(i), nil
	case kindFloat32:
		// The server writes the shortest text of a Float32 in JSON, and the
		// driver reads it as a float64, so a Float32 reads as the caller wrote
		// it. The same text gives the same float64 here.
		v := a.Float32(i)
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return float64(v), nil
		}
		return strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
	case kindFloat64:
		return a.Float64(i), nil
	case kindBoolean:
		return a.Bool(i), nil
	case kindString:
		return a.String(i), nil
	case kindBinary, kindBitmap:
		// A Bitmap arrives as its bytes, which JSON never carries (D119).
		return append([]byte{}, a.Bytes(i)...), nil
	case kindDecimal:
		return arrowDecimal(a.Decimal(i), a.Field.Type.Scale), nil
	case kindDate:
		days := a.Int(i)
		return dbimp.DateOf(time.Unix(0, 0).UTC().AddDate(0, 0, int(days))), nil
	case kindTimestamp:
		loc := f.loc
		if loc == nil {
			loc = time.UTC
		}
		return time.UnixMicro(a.Int(i)).In(loc), nil
	case kindTimeTZ:
		raw := a.Raw(i)
		us := int64(binary.LittleEndian.Uint64(raw))
		off := int32(binary.LittleEndian.Uint32(raw[8:]))
		return time.UnixMicro(us).In(time.FixedZone("", int(off))), nil
	case kindInterval:
		raw := a.Raw(i)
		micros := int64(binary.LittleEndian.Uint64(raw))
		if micros > math.MaxInt64/1000 || micros < math.MinInt64/1000 {
			return nil, fmt.Errorf("reading an Interval of %d microseconds: more than an Interval holds: %w", micros, dbimp.ErrInvalidValue)
		}
		return dbimp.Interval{
			Days:        int32(binary.LittleEndian.Uint32(raw[8:])),
			Months:      int32(binary.LittleEndian.Uint32(raw[12:])),
			Nanoseconds: micros * 1000,
		}, nil
	case kindVariant:
		return dbimp.Any(jsontext.Value(a.Bytes(i)))
	case kindGeometry, kindGeography:
		return f.arrowGeo(t, a.Bytes(i))
	case kindNull, kindNothing:
		return nil, nil
	}
	return nil, fmt.Errorf("reading a %s: %w", t.name, dbimp.ErrNotSupported)
}

// arrowGeo returns a Geometry or a Geography by geometry_output_format, as geo
// does for JSON: WKT and EWKT as text, WKB and EWKB as bytes, and GeoJSON as the
// decoded JSON value (D136). Arrow carries the bytes of WKB where JSON carries
// their hex.
func (f *format) arrowGeo(t *colType, b []byte) (any, error) {
	switch f.geometry {
	case "geojson":
		v, err := dbimp.Any(jsontext.Value(b))
		if err != nil {
			return nil, valueError(t, string(b))
		}
		return v, nil
	case "wkb", "ewkb":
		return append([]byte{}, b...), nil
	}
	return string(b), nil
}

// arrowDecimal returns the decimal of the unscaled integer n with scale
// digits after the point.
func arrowDecimal(n *big.Int, scale int32) *apd.Decimal {
	return apd.NewWithBigInt(new(apd.BigInt).SetMathBigInt(n), -scale)
}
