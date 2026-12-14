package databend_test

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/databend"
)

// These tests need a server, and compare the rows that the encoding Arrow reads
// with the rows that JSON reads (D241). A value must have the same Go type and
// the same content in both.

// openEncoding opens the server as p with the encoding enc.
func openEncoding(t *testing.T, p principal, enc string) *sql.DB {
	t.Helper()
	u, err := url.Parse(dsn(t, p))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("encoding", enc)
	u.RawQuery = q.Encode()
	db, err := sql.Open(databend.Name, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// bothEncodings runs f as a subtest for each principal, with a database for each
// encoding.
func bothEncodings(t *testing.T, f func(t *testing.T, p principal, js, ar *sql.DB)) {
	t.Helper()
	for _, p := range principals {
		t.Run(p.name, func(t *testing.T) {
			f(t, p, openEncoding(t, p, databend.EncodingJSON), openEncoding(t, p, databend.EncodingArrow))
		})
	}
}

// patch returns the patch number of a release such as 1.2.881.
func patch(t *testing.T, db *sql.DB) int {
	t.Helper()
	parts := strings.Split(release(t, db), ".")
	n, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatalf("the release %q has no patch number", release(t, db))
	}
	return n
}

// norm returns a text of v that holds its Go type and its content, for a
// comparison that treats two decimals of one value as equal.
func norm(v any) string {
	switch v := v.(type) {
	case nil:
		return "nil"
	case *apd.Decimal:
		return "decimal:" + v.Text('f')
	case time.Time:
		_, off := v.Zone()
		return fmt.Sprintf("time:%s:%d", v.UTC().Format(time.RFC3339Nano), off)
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = norm(e)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		parts := make([]string, 0, len(v))
		for k, e := range v {
			parts = append(parts, strconv.Quote(k)+":"+norm(e))
		}
		sort.Strings(parts)
		return "map[string]{" + strings.Join(parts, ",") + "}"
	case map[any]any:
		parts := make([]string, 0, len(v))
		for k, e := range v {
			parts = append(parts, norm(k)+":"+norm(e))
		}
		sort.Strings(parts)
		return "map[any]{" + strings.Join(parts, ",") + "}"
	}
	return fmt.Sprintf("%T:%v", v, v)
}

// result is the columns, the types of the columns and the rows of a query.
type result struct {
	cols  []string
	types []string
	rows  [][]string
}

// read runs query on db and returns what it read, or the error of the first
// failure.
func read(t *testing.T, db *sql.DB, query string, opts ...databend.Option) (result, error) {
	t.Helper()
	args := make([]any, len(opts))
	for i, o := range opts {
		args[i] = o
	}
	rows, err := db.QueryContext(t.Context(), query, args...)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	var r result
	if r.cols, err = rows.Columns(); err != nil {
		return result{}, err
	}
	cts, err := rows.ColumnTypes()
	if err != nil {
		return result{}, err
	}
	for _, ct := range cts {
		nullable, _ := ct.Nullable()
		p, s, ok := ct.DecimalSize()
		r.types = append(r.types, fmt.Sprintf("%s %v nullable=%v decimal=%d,%d,%v", ct.DatabaseTypeName(), ct.ScanType(), nullable, p, s, ok))
	}
	for rows.Next() {
		vals := make([]any, len(r.cols))
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return result{}, err
		}
		row := make([]string, len(vals))
		for i, v := range vals {
			row[i] = norm(v)
		}
		r.rows = append(r.rows, row)
	}
	return r, rows.Err()
}

// compare fails the test unless the two encodings read the same query alike.
func compare(t *testing.T, js, ar *sql.DB, query string, opts ...databend.Option) {
	t.Helper()
	want, err := read(t, js, query, opts...)
	if err != nil {
		t.Fatalf("%s as JSON: %v", query, err)
	}
	got, err := read(t, ar, query, opts...)
	if err != nil {
		t.Fatalf("%s as Arrow: %v", query, err)
	}
	if !reflect.DeepEqual(got.cols, want.cols) {
		t.Errorf("%s: the columns are %v as Arrow and %v as JSON", query, got.cols, want.cols)
	}
	if !reflect.DeepEqual(got.types, want.types) {
		t.Errorf("%s: the types are\n%v as Arrow and\n%v as JSON", query, got.types, want.types)
	}
	if len(got.rows) != len(want.rows) {
		t.Fatalf("%s: %d rows as Arrow and %d as JSON", query, len(got.rows), len(want.rows))
	}
	for i := range want.rows {
		for c := range want.rows[i] {
			if got.rows[i][c] != want.rows[i][c] {
				t.Errorf("%s: row %d, column %s is\n%s as Arrow and\n%s as JSON", query, i, want.cols[c], got.rows[i][c], want.rows[i][c])
			}
		}
	}
}

// typesTable makes the table of every type, with the three rows of step 6, in
// the database dbmeta, and returns its name.
func typesTable(t *testing.T, db *sql.DB, name string) string {
	t.Helper()
	tb := table(name)
	exec(t, db, "CREATE OR REPLACE TABLE "+tb+" (id INT, b BOOLEAN, i8 TINYINT, i16 SMALLINT, i32 INT, i64 BIGINT, u8 UINT8, u16 UINT16, u32 UINT32, u64 UINT64, f FLOAT, d DOUBLE, d38 DECIMAL(38, 10), d76 DECIMAL(76, 20), d9 DECIMAL(9, 3), dt DATE, ts TIMESTAMP, tz TIMESTAMP_TZ, iv INTERVAL, s STRING, bin BINARY, arr ARRAY(INT), arr2 ARRAY(ARRAY(STRING)), m MAP(STRING, INT), mi MAP(INT, STRING), tup TUPLE(INT, STRING), v VARIANT, vec VECTOR(3), g GEOMETRY, geo GEOGRAPHY)")
	exec(t, db, `INSERT INTO `+tb+` VALUES
(1, true, -128, -32768, -2147483648, -9223372036854775808, 0, 0, 0, 0, 1.5, 0.1, 1234567890123456789012345678.0123456789, 12345678901234567890123456789012345678901234567890123456.12345678901234567890, 123456.789, '1000-01-01', '1000-01-01 00:00:00.000000', '2026-09-29 12:34:56.123456 +05:30', to_interval('1 day 2 hours 3 microseconds'), 'é''"\\ x', from_hex('00ff'), [1, NULL, 3], [['a', NULL], []], {'a': 1, 'b': NULL}, {1: 'x', 2: NULL}, (1, 'x'), parse_json('{"k": [1, null, "s"], "n": 1.5}'), [1.5, -2, 3], 'POINT(1 2)', 'POINT(3 4)'),
(2, false, 127, 32767, 2147483647, 9223372036854775807, 255, 65535, 4294967295, 18446744073709551615, -3.4e38, 1.7976931348623157e308, -9999999999999999999999999999.9999999999, -99999999999999999999999999999999999999999999999999999999.99999999999999999999, -0.001, '9999-12-31', '9999-12-30 21:59:59.999999', '1970-01-01 00:00:00 +00:00', to_interval('-1 month'), '', from_hex(''), [], [], {}, {}, (0, ''), parse_json('[]'), [0, 0, 0], 'LINESTRING(0 0, 1 1)', 'POINT(0 0)'),
(3, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, parse_json('null'), NULL, NULL, NULL)`)
	return tb
}

func TestIntegrationArrowTypes(t *testing.T) {
	bothEncodings(t, func(t *testing.T, p principal, js, ar *sql.DB) {
		tb := typesTable(t, js, "arrow_types_"+p.name)
		all := "id, b, i8, i16, i32, i64, u8, u16, u32, u64, f, d, d38, d76, d9, dt, ts, tz, iv, s, bin, arr, arr2, m, mi, tup, vec, g, geo"
		compare(t, js, ar, "SELECT "+all+" FROM "+tb+" ORDER BY id")
		if patch(t, js) >= 899 {
			compare(t, js, ar, "SELECT id, v FROM "+tb+" ORDER BY id")
			compare(t, js, ar, "SELECT [v], (v, 1), {'k': v} FROM "+tb+" ORDER BY id")
		} else {
			// A release before 1.2.899 sends a Variant as JSONB (measured).
			_, err := read(t, ar, "SELECT v FROM "+tb)
			if !errors.Is(err, dbimp.ErrNotSupported) {
				t.Errorf("reading a Variant on %s as Arrow gave %v, want an error that wraps dbimp.ErrNotSupported", release(t, js), err)
			}
		}
		for _, q := range []string{
			"SELECT 1 AS a, 2.5::DECIMAL(10, 2) AS b, NULL::INT AS c",
			"SELECT NULL",
			"SELECT []",
			"SELECT {}",
			"SELECT [1, NULL]",
			"SELECT 1 WHERE false",
			"SELECT 'x' AS s, ['a', 'b'] AS a, to_date('2026-01-02') AS d, to_timestamp('2026-01-02 03:04:05.123456') AS t",
			"SELECT 0.1::FLOAT AS f, 1e38::FLOAT AS g, 'inf'::FLOAT AS i, '-inf'::DOUBLE AS j, 'nan'::DOUBLE AS n",
			"SELECT (1, 'a') AS t, ('x', (2, [3])) AS u",
		} {
			compare(t, js, ar, q)
		}
	})
}

func TestIntegrationArrowTimezone(t *testing.T) {
	bothEncodings(t, func(t *testing.T, _ principal, js, ar *sql.DB) {
		for _, tz := range []string{"UTC", "Asia/Tokyo", "America/New_York"} {
			compare(t, js, ar, "SELECT to_timestamp('2026-01-02 03:04:05.123456') AS t, '2026-01-02 03:04:05 +0900'::TIMESTAMP_TZ AS z, [to_timestamp('2026-07-02 03:04:05')] AS a", databend.WithTimezone(tz))
		}
	})
}

func TestIntegrationArrowPages(t *testing.T) {
	bothEncodings(t, func(t *testing.T, _ principal, js, ar *sql.DB) {
		compare(t, js, ar, "SELECT number, to_string(number) AS s, number % 7 AS k FROM numbers(25000) ORDER BY number")
	})
}

func TestIntegrationArrowBitmap(t *testing.T) {
	bothEncodings(t, func(t *testing.T, _ principal, js, ar *sql.DB) {
		// JSON carries no bytes of a Bitmap (D119), and Arrow does.
		_, err := read(t, js, "SELECT to_bitmap('1,3,5') AS bm")
		if !errors.Is(err, dbimp.ErrNotSupported) {
			t.Errorf("reading a Bitmap as JSON gave %v, want an error that wraps dbimp.ErrNotSupported", err)
		}
		var b []byte
		if err := ar.QueryRowContext(t.Context(), "SELECT to_bitmap('1,3,5')").Scan(&b); err != nil {
			t.Fatal(err)
		}
		if len(b) == 0 {
			t.Fatal("a Bitmap as Arrow has no bytes")
		}
		// The bytes are the form that the server reads back.
		var n any
		if err := ar.QueryRowContext(t.Context(), "SELECT bitmap_count(bitmap_or(to_bitmap('1,3,5'), to_bitmap('7')))").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != int64(4) {
			t.Errorf("bitmap_count gave %#v, want 4", n)
		}
		var nul any = []byte("x")
		if err := ar.QueryRowContext(t.Context(), "SELECT NULL::BITMAP").Scan(&nul); err != nil || nul != nil {
			t.Errorf("a NULL Bitmap as Arrow gave %#v, %v, want nil", nul, err)
		}
	})
}

func TestIntegrationArrowGeometry(t *testing.T) {
	bothEncodings(t, func(t *testing.T, _ principal, js, ar *sql.DB) {
		for _, format := range []string{"WKT", "EWKT", "WKB", "EWKB", "GEOJSON"} {
			jc, err := js.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			ac, err := ar.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range []*sql.Conn{jc, ac} {
				if _, err := c.ExecContext(t.Context(), "SET geometry_output_format = '"+format+"'"); err != nil {
					t.Fatal(err)
				}
			}
			q := "SELECT ST_GEOMFROMTEXT('POINT(1 2)') AS g, ST_GEOGFROMWKT('POINT(3 4)') AS geo, [ST_GEOMFROMTEXT('POINT(1 2)')] AS ag, (ST_GEOMFROMTEXT('POINT(1 2)'), 1) AS tg"
			want, err := connRead(t, jc, q)
			if err != nil {
				t.Fatalf("%s as JSON: %v", format, err)
			}
			got, err := connRead(t, ac, q)
			if err != nil {
				t.Fatalf("%s as Arrow: %v", format, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("geometry_output_format %s: Arrow gives %v, JSON gives %v", format, got, want)
			}
			jc.Close()
			ac.Close()
		}
	})
}

// connRead returns the normal form of the first row of query on c.
func connRead(t *testing.T, c *sql.Conn, query string) ([]string, error) {
	t.Helper()
	rows, err := c.QueryContext(t.Context(), query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !rows.Next() {
		return nil, errors.Join(rows.Err(), errors.New("no row"))
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = norm(v)
	}
	return out, nil
}

func TestIntegrationArrowErrors(t *testing.T) {
	bothEncodings(t, func(t *testing.T, _ principal, js, ar *sql.DB) {
		for _, stmt := range []string{"SELEC 1", "SELECT * FROM dbmeta.nosuch", "SELECT to_uint8(number) FROM numbers(1000)"} {
			_, jerr := read(t, js, stmt)
			_, aerr := read(t, ar, stmt)
			if code(aerr) == 0 || code(aerr) != code(jerr) {
				t.Errorf("%s: the code is %d as Arrow (%v) and %d as JSON (%v)", stmt, code(aerr), aerr, code(jerr), jerr)
			}
		}
	})
}

func TestIntegrationArrowExec(t *testing.T) {
	bothEncodings(t, func(t *testing.T, p principal, _, ar *sql.DB) {
		tb := table("arrow_exec_" + p.name)
		exec(t, ar, "CREATE OR REPLACE TABLE "+tb+" (k INT, v STRING)")
		res := exec(t, ar, "INSERT INTO "+tb+" VALUES (1, 'a'), (2, 'b')")
		if n, err := res.RowsAffected(); err != nil || n != 2 {
			t.Errorf("RowsAffected = %d, %v, want 2", n, err)
		}
		tx, err := ar.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, tx, "INSERT INTO "+tb+" VALUES (3, 'c')")
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		same(t, "the rows", column(t, ar, "SELECT count(*) FROM "+tb), uint64(2))
	})
}
