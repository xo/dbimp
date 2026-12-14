package databend_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/databend"
)

// These tests replay the Arrow answers that step 6 recorded from a real
// server (D241). The recordings of the two releases hold the same requests.
// Release 1.2.881 sends a Variant as JSONB, which the driver does not decode,
// and release 1.2.976 sends it as JSON text with version 2.

// arrowReleases are the releases that hold Arrow recordings.
var arrowReleases = []string{"databend-1.2.881", "databend-1.2.976"}

// openArrow opens the driver against the Arrow recordings of release.
func openArrow(t *testing.T, release string) func(string, ...any) ([]string, [][]any, error) {
	t.Helper()
	db := replayWith(t, release, "&encoding=arrow")
	return func(query string, args ...any) ([]string, [][]any, error) {
		return readAll(t, db, query, args...)
	}
}

// TestReplayArrowTypes reads every type of the recorded table, which holds a
// Variant.
func TestReplayArrowTypes(t *testing.T) {
	t.Parallel()
	for _, release := range arrowReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			read := openArrow(t, release)
			cols, rows, err := read("SELECT * FROM dbmeta.arrow_types ORDER BY id")
			if release == "databend-1.2.881" {
				if !errors.Is(err, dbimp.ErrNotSupported) || len(rows) != 0 {
					t.Fatalf("reading a Variant that is JSONB gave %d rows and %v, want dbimp.ErrNotSupported", len(rows), err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(cols) != 31 || len(rows) != 3 {
				t.Fatalf("read %d columns and %d rows, want 31 and 3", len(cols), len(rows))
			}
			first := rows[0]
			if first[1] != true || first[2] != int64(-128) || first[5] != int64(-9223372036854775808) || first[9] != uint64(0) || first[10] != 1.5 {
				t.Errorf("the first integers and floats are %v", first[:11])
			}
			if as[*apd.Decimal](t, first[12]).String() != "1234567890123456789012345678.0123456789" {
				t.Errorf("the Decimal(38, 10) is %v", first[12])
			}
			if as[*apd.Decimal](t, first[13]).String() != "12345678901234567890123456789012345678901234567890123456.12345678901234567890" {
				t.Errorf("the Decimal(76, 20) is %v", first[13])
			}
			if first[15] != (dbimp.Date{Year: 1000, Month: 1, Day: 1}) {
				t.Errorf("the Date is %v", first[15])
			}
			if want := time.Date(1000, 1, 1, 0, 0, 0, 0, time.UTC); !as[time.Time](t, first[16]).Equal(want) {
				t.Errorf("the Timestamp is %v, want %v", first[16], want)
			}
			if _, off := as[time.Time](t, first[17]).Zone(); off != 5*3600+1800 {
				t.Errorf("the Timestamp_Tz is %v, want the offset +05:30", first[17])
			}
			if want := (dbimp.Interval{Days: 1, Nanoseconds: 7200000003000}); first[18] != want {
				t.Errorf("the Interval is %v, want %v", first[18], want)
			}
			if first[19] != "é'\"\\ x" || !reflect.DeepEqual(first[20], []byte{0, 0xff}) {
				t.Errorf("the String and the Binary are %#v and %#v", first[19], first[20])
			}
			if !reflect.DeepEqual(first[21], []any{int64(1), nil, int64(3)}) || !reflect.DeepEqual(first[22], []any{[]any{"a", nil}, []any{}}) {
				t.Errorf("the arrays are %v and %v", first[21], first[22])
			}
			if !reflect.DeepEqual(first[23], map[string]any{"a": int64(1), "b": nil}) || !reflect.DeepEqual(first[24], map[any]any{int64(1): "x", int64(2): nil}) {
				t.Errorf("the maps are %v and %v", first[23], first[24])
			}
			if !reflect.DeepEqual(first[25], []any{int64(1), "x"}) || !reflect.DeepEqual(first[26], map[string]any{"k": []any{int64(1), nil, "s"}, "n": 1.5}) {
				t.Errorf("the Tuple and the Variant are %v and %v", first[25], first[26])
			}
			if bm, _ := first[27].([]byte); len(bm) != 29 || string(bm[:2]) != "HB" {
				t.Errorf("the Bitmap is %v, want 29 bytes that start with HB (D241)", first[27])
			}
			if !reflect.DeepEqual(first[28], dbimp.Vector[float32]{1.5, -2, 3}) {
				t.Errorf("the Vector is %v", first[28])
			}
			if first[29] != `{"type": "Point", "coordinates": [1,2]}` {
				t.Errorf("the Geometry is %#v", first[29])
			}
			if want := (dbimp.Interval{Months: -1}); rows[1][18] != want {
				t.Errorf("the Interval of the second row is %v, want %v", rows[1][18], want)
			}
			if rows[1][9] != uint64(18446744073709551615) || rows[1][15] != (dbimp.Date{Year: 9999, Month: 12, Day: 31}) {
				t.Errorf("the extremes of the second row are %v and %v", rows[1][9], rows[1][15])
			}
			for i := 1; i < len(cols); i++ {
				if rows[2][i] != nil && cols[i] != "v" {
					t.Errorf("column %s of the NULL row is %#v, want nil", cols[i], rows[2][i])
				}
			}
		})
	}
}

// TestReplayArrowValues reads values of many kinds.
func TestReplayArrowValues(t *testing.T) {
	t.Parallel()
	for _, release := range arrowReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			read := openArrow(t, release)
			_, rows, err := read("SELECT [] AS a, {} AS m")
			if err != nil || !reflect.DeepEqual(rows, [][]any{{[]any{}, map[string]any{}}}) {
				t.Errorf("the empty array and map are %v, %v", rows, err)
			}
			_, rows, err = read("SELECT NULL AS n")
			if err != nil || !reflect.DeepEqual(rows, [][]any{{nil}}) {
				t.Errorf("NULL is %v, %v", rows, err)
			}
			_, rows, err = read("SELECT to_bitmap('1,3,5') AS bm, NULL::BITMAP AS n")
			if bm, _ := rows[0][0].([]byte); err != nil || len(bm) != 29 || rows[0][1] != nil {
				t.Errorf("the Bitmap is %v, %v, want 29 bytes and NULL", rows, err)
			}
			_, rows, err = read("SELECT 0.1::FLOAT AS f, 'inf'::FLOAT AS i, '-inf'::DOUBLE AS j, 'nan'::DOUBLE AS n")
			if err != nil || len(rows) != 1 || rows[0][0] != 0.1 {
				t.Errorf("the floats are %v, %v, want 0.1 for the Float32", rows, err)
			}
			_, rows, err = read("SELECT 1.5::DECIMAL(9, 1) AS a, 1.5::DECIMAL(18, 2) AS b, 1.5::DECIMAL(38, 3) AS c, 1.5::DECIMAL(76, 4) AS d")
			want := []string{"1.5", "1.50", "1.500", "1.5000"}
			if err != nil || len(rows) != 1 {
				t.Fatalf("the decimals are %v, %v", rows, err)
			}
			for i, w := range want {
				if g := as[*apd.Decimal](t, rows[0][i]).String(); g != w {
					t.Errorf("decimal %d is %s, want %s, which keeps the scale", i, g, w)
				}
			}
			_, rows, err = read("SELECT repeat('x', 100000) AS big, 'short' AS small")
			if s, _ := rows[0][0].(string); err != nil || len(s) != 100000 || rows[0][1] != "short" {
				t.Errorf("the long string has %d bytes, %v", len(s), err)
			}
			_, rows, err = read("SELECT ? AS a, ? AS b", int64(1), "x")
			if err != nil || !reflect.DeepEqual(rows, [][]any{{int64(1), "x"}}) {
				t.Errorf("the parameters gave %v, %v", rows, err)
			}
			_, rows, err = read("SELECT CAST((1, 'x') AS TUPLE(a INT, b STRING)) AS t")
			if err != nil || !reflect.DeepEqual(rows, [][]any{{[]any{int64(1), "x"}}}) {
				t.Errorf("the named Tuple is %v, %v", rows, err)
			}
			_, rows, err = read("SELECT [[1, NULL], []] AS a, {1: [1, 2]} AS m, ([1], {'a': (1, 2)}) AS t")
			if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0][0], []any{[]any{int64(1), nil}, []any{}}) {
				t.Errorf("the nested values are %v, %v", rows, err)
			}
		})
	}
}

// TestReplayArrowEmpty reads results that the server sends as JSON when the
// driver asks for Arrow: no rows, and a statement that changes rows.
func TestReplayArrowEmpty(t *testing.T) {
	t.Parallel()
	for _, release := range arrowReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			db := replayWith(t, release, "&encoding=arrow")
			cols, rows, err := readAll(t, db, "SELECT * FROM dbmeta.arrow_crud WHERE k = 0")
			if err != nil || len(rows) != 0 {
				t.Errorf("a query with no rows gave %d rows, %v (%v)", len(rows), err, cols)
			}
			res, err := db.ExecContext(t.Context(), "INSERT INTO dbmeta.arrow_crud VALUES (1, 'a'), (2, 'b')")
			if err != nil {
				t.Fatal(err)
			}
			if n, err := res.RowsAffected(); err != nil || n != 2 {
				t.Errorf("the insert affected %d, %v, want 2", n, err)
			}
			if _, err := db.ExecContext(t.Context(), "CREATE OR REPLACE TABLE dbmeta.arrow_ddl (k INT)"); err != nil {
				t.Errorf("the DDL statement gave %v", err)
			}
		})
	}
}

// TestReplayArrowTimezone reads a timestamp with a session timezone.
func TestReplayArrowTimezone(t *testing.T) {
	t.Parallel()
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Skip(err)
	}
	for _, release := range arrowReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			read := openArrow(t, release)
			_, rows, err := read("SELECT to_timestamp('2026-01-02 03:04:05.123456') AS t, to_date('2026-01-02') AS d, '2026-01-02 03:04:05 +0900'::TIMESTAMP_TZ AS z, [to_timestamp('2026-07-02 03:04:05')] AS a", databend.WithParameter("session", map[string]any{"settings": map[string]string{"timezone": "Asia/Tokyo"}}))
			if err != nil || len(rows) != 1 {
				t.Fatalf("the timestamps are %v, %v", rows, err)
			}
			want := time.Date(2026, 1, 2, 3, 4, 5, 123456000, tokyo)
			if got, _ := rows[0][0].(time.Time); !got.Equal(want) || got.Location().String() != "Asia/Tokyo" {
				t.Errorf("the Timestamp is %v, want %v in Asia/Tokyo", got, want)
			}
			if got, _ := rows[0][2].(time.Time); !got.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, tokyo)) {
				t.Errorf("the Timestamp_Tz is %v", got)
			}
		})
	}
}

// TestReplayArrowGeometry reads a geometry in each output format.
func TestReplayArrowGeometry(t *testing.T) {
	t.Parallel()
	for _, release := range arrowReleases {
		for _, format := range []string{"WKT", "EWKT", "WKB", "EWKB", "GEOJSON"} {
			t.Run(release+"/"+format, func(t *testing.T) {
				t.Parallel()
				read := openArrow(t, release)
				_, rows, err := read("SELECT g, geo, [g] AS ag, (g, 1) AS tg FROM dbmeta.arrow_types WHERE id = 1", databend.WithParameter("session", map[string]any{"settings": map[string]string{"geometry_output_format": format}}))
				if err != nil || len(rows) != 1 {
					if release == "databend-1.2.881" && errors.Is(err, dbimp.ErrNotSupported) {
						return
					}
					t.Fatalf("the geometries are %v, %v", rows, err)
				}
				switch format {
				case "WKT":
					if rows[0][0] != "POINT(1 2)" || rows[0][1] != "POINT(3 4)" {
						t.Errorf("the WKT is %v", rows[0][:2])
					}
				case "WKB", "EWKB":
					if _, ok := rows[0][0].([]byte); !ok {
						t.Errorf("the %s is %T, want []byte", format, rows[0][0])
					}
				case "GEOJSON":
					if _, ok := rows[0][0].(map[string]any); !ok {
						t.Errorf("the GEOJSON is %T, want the decoded JSON object", rows[0][0])
					}
				default:
					if _, ok := rows[0][0].(string); !ok {
						t.Errorf("the %s is %T, want string", format, rows[0][0])
					}
				}
			})
		}
	}
}

// TestReplayArrowPages reads a result of three pages, which are three
// streams, and then a result with the default pages.
func TestReplayArrowPages(t *testing.T) {
	t.Parallel()
	for _, release := range arrowReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			read := openArrow(t, release)
			_, rows, err := read("SELECT number, to_string(number) AS s FROM numbers(25000)", databend.WithParameter("pagination", map[string]any{"max_rows_per_page": 10000, "wait_time_secs": 1}))
			if err != nil || len(rows) != 25000 {
				t.Fatalf("read %d rows, %v, want 25000", len(rows), err)
			}
			for i, r := range rows {
				if r[0] != uint64(i) || r[1] != strconv.Itoa(i) {
					t.Fatalf("row %d is %v", i, r)
				}
			}
			_, rows, err = read("SELECT number FROM numbers(30000)")
			if err != nil || len(rows) != 30000 {
				t.Errorf("read %d rows with the default pages, %v, want 30000", len(rows), err)
			}
		})
	}
}

// TestReplayArrowErrors reads the errors that the server sends as JSON, and
// an error after two pages of Arrow.
func TestReplayArrowErrors(t *testing.T) {
	t.Parallel()
	for _, release := range arrowReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			read := openArrow(t, release)
			for _, tt := range []struct {
				query string
				code  int
			}{
				{"SELEC 1", 1005},
				{"SELECT * FROM dbmeta.nosuch", 1025},
			} {
				_, _, err := read(tt.query)
				var e *databend.Error
				if !errors.As(err, &e) || e.Code != tt.code || errors.Is(err, dbimp.ErrIncomplete) {
					t.Errorf("%s gave %v, want the code %d before any row", tt.query, err, tt.code)
				}
			}
			_, rows, err := read("SELECT number AS n FROM numbers(20000) UNION ALL SELECT to_uint8(300 + sleep(2)) AS n", databend.WithParameter("pagination", map[string]any{"max_rows_per_page": 10000, "wait_time_secs": 1}))
			var e *databend.Error
			if !errors.Is(err, dbimp.ErrIncomplete) || !errors.As(err, &e) || e.Code != 1006 {
				t.Errorf("the error after rows is %v, want the code 1006, which wraps dbimp.ErrIncomplete", err)
			}
			if len(rows) != 20000 {
				t.Errorf("read %d rows before the error, want 20000", len(rows))
			}
		})
	}
}

// as returns v as a T, and fails the test when v has another type.
func as[T any](t *testing.T, v any) T {
	t.Helper()
	x, ok := v.(T)
	if !ok {
		t.Fatalf("%v is %T, want %T", v, v, x)
	}
	return x
}
