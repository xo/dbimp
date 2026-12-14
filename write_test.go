package dbimp_test

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
)

// arg returns an argument, which is positional when its name is empty.
func arg(name string, v any) driver.NamedValue {
	return driver.NamedValue{Name: name, Value: v}
}

// args returns the arguments, numbered from 1 as database/sql numbers them.
func args(vals ...driver.NamedValue) []driver.NamedValue {
	for i := range vals {
		vals[i].Ordinal = i + 1
	}
	return vals
}

func TestParseWrite(t *testing.T) {
	t.Parallel()
	big, _, err := apd.NewFromString("123456789012345678901234567890")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		stmt string
		args []driver.NamedValue
		want dbimp.Write
	}{
		{
			name: "insert with literals",
			stmt: `INSERT INTO items (id, pk, n, f, s, b, z) VALUES ('a', 'x', 7, 1.5, 'it''s', true, null)`,
			want: dbimp.Write{
				Kind: dbimp.WriteInsert, Table: "items",
				Columns: []string{"id", "pk", "n", "f", "s", "b", "z"},
				Values:  [][]any{{"a", "x", int64(7), 1.5, "it's", true, nil}},
			},
		},
		{
			name: "insert in lower case with a schema, a semicolon and a comment",
			stmt: "  -- a comment\n insert into db.items (id) /* c */ values ('a') ;\n-- end",
			want: dbimp.Write{Kind: dbimp.WriteInsert, Schema: "db", Table: "items", Columns: []string{"id"}, Values: [][]any{{"a"}}},
		},
		{
			name: "insert of several rows",
			stmt: `INSERT INTO items (id, n) VALUES ('a', 1), ('b', -2), ('c', +3)`,
			want: dbimp.Write{Kind: dbimp.WriteInsert, Table: "items", Columns: []string{"id", "n"},
				Values: [][]any{{"a", int64(1)}, {"b", int64(-2)}, {"c", int64(3)}}},
		},
		{
			name: "insert with quoted names",
			stmt: "INSERT INTO \"my \"\"items\"\"\" (`id`, \"a b\") VALUES ('a', 1)",
			want: dbimp.Write{Kind: dbimp.WriteInsert, Table: `my "items"`, Columns: []string{"id", "a b"}, Values: [][]any{{"a", int64(1)}}},
		},
		{
			name: "insert with json",
			stmt: `INSERT INTO items (id, o, a) VALUES ('a', { "x" : [1, 2.50, {"y": null}], "n": 12345678901234567890 }, [1, "b"])`,
			want: dbimp.Write{Kind: dbimp.WriteInsert, Table: "items", Columns: []string{"id", "o", "a"},
				Values: [][]any{{"a", jsontext.Value(`{"x":[1,2.50,{"y":null}],"n":12345678901234567890}`), jsontext.Value(`[1,"b"]`)}}},
		},
		{
			name: "numbers",
			stmt: `INSERT INTO t (a, b, c, d, e) VALUES (9223372036854775807, 123456789012345678901234567890, 1e3, -2.5E-2, 0)`,
			want: dbimp.Write{Kind: dbimp.WriteInsert, Table: "t", Columns: []string{"a", "b", "c", "d", "e"},
				Values: [][]any{{int64(9223372036854775807), big, 1000.0, -0.025, int64(0)}}},
		},
		{
			name: "placeholders",
			stmt: `INSERT INTO items (id, n, s) VALUES (?, @n, ?)`,
			args: args(arg("", "a"), arg("n", int64(1)), arg("", "z")),
			want: dbimp.Write{Kind: dbimp.WriteInsert, Table: "items", Columns: []string{"id", "n", "s"}, Values: [][]any{{"a", int64(1), "z"}}},
		},
		{
			name: "a named argument with an at sign",
			stmt: `DELETE FROM items WHERE id = @id`,
			args: args(arg("@id", "a")),
			want: dbimp.Write{Kind: dbimp.WriteDelete, Table: "items", Where: []dbimp.Condition{{Column: "id", Value: "a"}}},
		},
		{
			name: "update",
			stmt: `UPDATE items SET n = 5, s = ?, o = {"a": 1} WHERE id = 'a' AND pk = ?`,
			args: args(arg("", "q"), arg("", "x")),
			want: dbimp.Write{Kind: dbimp.WriteUpdate, Table: "items", Columns: []string{"n", "s", "o"},
				Values: [][]any{{int64(5), "q", jsontext.Value(`{"a":1}`)}},
				Where:  []dbimp.Condition{{Column: "id", Value: "a"}, {Column: "pk", Value: "x"}}},
		},
		{
			name: "delete",
			stmt: "DELETE\nFROM items\nWHERE id = 'a' and pk = 3;",
			want: dbimp.Write{Kind: dbimp.WriteDelete, Table: "items", Where: []dbimp.Condition{{Column: "id", Value: "a"}, {Column: "pk", Value: int64(3)}}},
		},
		{
			name: "a string that looks like a statement",
			stmt: `INSERT INTO t (id, s) VALUES ('a', '); DROP TABLE t; --')`,
			want: dbimp.Write{Kind: dbimp.WriteInsert, Table: "t", Columns: []string{"id", "s"}, Values: [][]any{{"a", "); DROP TABLE t; --"}}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := dbimp.ParseWrite(tt.stmt, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("ParseWrite = %#v, want %#v", *got, tt.want)
			}
		})
	}
}

func TestParseWriteErrors(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		stmt string
		args []driver.NamedValue
		want error
	}{
		{"not a write", `SELECT 1`, nil, dbimp.ErrNotSupported},
		{"empty", ``, nil, dbimp.ErrNotSupported},
		{"only a comment", `-- INSERT`, nil, dbimp.ErrNotSupported},
		{"no column list", `INSERT INTO t VALUES (1)`, nil, dbimp.ErrNotSupported},
		{"insert select", `INSERT INTO t (a) SELECT 1`, nil, dbimp.ErrNotSupported},
		{"insert with no into", `INSERT t (a) VALUES (1)`, nil, dbimp.ErrInvalidValue},
		{"returning", `INSERT INTO t (a) VALUES (1) RETURNING a`, nil, dbimp.ErrNotSupported},
		{"on conflict", `INSERT INTO t (a) VALUES (1) ON CONFLICT DO NOTHING`, nil, dbimp.ErrNotSupported},
		{"wrong count", `INSERT INTO t (a, b) VALUES (1)`, nil, dbimp.ErrColumnCount},
		{"wrong count in the second row", `INSERT INTO t (a) VALUES (1), (2, 3)`, nil, dbimp.ErrColumnCount},
		{"repeated column", `INSERT INTO t (a, a) VALUES (1, 2)`, nil, dbimp.ErrInvalidValue},
		{"empty list", `INSERT INTO t () VALUES ()`, nil, dbimp.ErrInvalidValue},
		{"expression", `UPDATE t SET n = n + 1 WHERE id = 'a'`, nil, dbimp.ErrNotSupported},
		{"expression with a number", `UPDATE t SET n = 1 + 1 WHERE id = 'a'`, nil, dbimp.ErrNotSupported},
		{"a function", `INSERT INTO t (a) VALUES (now())`, nil, dbimp.ErrNotSupported},
		{"a double quoted string", `INSERT INTO t (a) VALUES ("x")`, nil, dbimp.ErrNotSupported},
		{"update with no where", `UPDATE t SET a = 1`, nil, dbimp.ErrNotSupported},
		{"delete with no where", `DELETE FROM t`, nil, dbimp.ErrNotSupported},
		{"or", `DELETE FROM t WHERE id = 'a' OR id = 'b'`, nil, dbimp.ErrNotSupported},
		{"an operator", `DELETE FROM t WHERE n > 1`, nil, dbimp.ErrNotSupported},
		{"in", `DELETE FROM t WHERE id IN ('a')`, nil, dbimp.ErrNotSupported},
		{"limit", `DELETE FROM t WHERE id = 'a' LIMIT 1`, nil, dbimp.ErrNotSupported},
		{"a repeated test", `DELETE FROM t WHERE id = 'a' AND id = 'b'`, nil, dbimp.ErrInvalidValue},
		{"two statements", `DELETE FROM t WHERE id = 'a'; DELETE FROM t WHERE id = 'b'`, nil, dbimp.ErrInvalidValue},
		{"three part name", `DELETE FROM a.b.c WHERE id = 'a'`, nil, dbimp.ErrNotSupported},
		{"a name in brackets", `DELETE FROM [t] WHERE id = 'a'`, nil, dbimp.ErrNotSupported},
		{"a name with a digit first", `DELETE FROM 1t WHERE id = 'a'`, nil, dbimp.ErrInvalidValue},
		{"an empty quoted name", `DELETE FROM "" WHERE id = 'a'`, nil, dbimp.ErrInvalidValue},
		{"an unterminated string", `INSERT INTO t (a) VALUES ('x)`, nil, dbimp.ErrUnterminated},
		{"an unterminated name", `INSERT INTO "t (a) VALUES (1)`, nil, dbimp.ErrUnterminated},
		{"an unterminated comment", `INSERT INTO t (a) VALUES (1) /* x`, nil, dbimp.ErrUnterminated},
		{"an unterminated comment in the middle", `INSERT INTO t /* x (a) VALUES (1)`, nil, dbimp.ErrUnterminated},
		{"an unterminated json", `INSERT INTO t (a) VALUES ({"x": [1, 2`, nil, dbimp.ErrUnterminated},
		{"a bad json", `INSERT INTO t (a) VALUES ({x: 1})`, nil, dbimp.ErrInvalidValue},
		{"a json with a repeated name", `INSERT INTO t (a) VALUES ({"x": 1, "x": 2})`, nil, dbimp.ErrInvalidValue},
		{"a bad number", `INSERT INTO t (a) VALUES (1.)`, nil, dbimp.ErrInvalidValue},
		{"a number and a word", `INSERT INTO t (a) VALUES (12abc)`, nil, dbimp.ErrInvalidValue},
		{"an exponent with no digit", `INSERT INTO t (a) VALUES (1e)`, nil, dbimp.ErrInvalidValue},
		{"a number that is too large", `INSERT INTO t (a) VALUES (1e999)`, nil, dbimp.ErrInvalidValue},
		{"a sign with no digit", `INSERT INTO t (a) VALUES (-)`, nil, dbimp.ErrInvalidValue},
		{"a value that is missing", `INSERT INTO t (a) VALUES (`, nil, dbimp.ErrInvalidValue},
		{"the end in a name", `INSERT INTO`, nil, dbimp.ErrInvalidValue},
		{"an at sign with no name", `INSERT INTO t (a) VALUES (@)`, nil, dbimp.ErrInvalidValue},
		{"invalid UTF-8", "INSERT INTO t (a) VALUES ('\xff')", nil, dbimp.ErrInvalidValue},
		{"a ? with no argument", `INSERT INTO t (a) VALUES (?)`, nil, dbimp.ErrArguments},
		{"an @name with no argument", `INSERT INTO t (a) VALUES (@a)`, nil, dbimp.ErrArguments},
		{"an argument with no placeholder", `INSERT INTO t (a) VALUES (1)`, args(arg("", 1)), dbimp.ErrArguments},
		{"a named argument with no placeholder", `INSERT INTO t (a) VALUES (?)`, args(arg("", 1), arg("x", 2)), dbimp.ErrArguments},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w, err := dbimp.ParseWrite(tt.stmt, tt.args)
			if !errors.Is(err, tt.want) {
				t.Fatalf("ParseWrite(%q) = %v, %v, want an error that wraps %v", tt.stmt, w, err, tt.want)
			}
			if w != nil {
				t.Errorf("ParseWrite returned %v with an error", w)
			}
		})
	}
}

// TestParseWriteNeverHoldsAnArgument holds that an error never writes the
// value of an argument, and that a value with SQL in it stays a value.
func TestParseWriteNeverHoldsAnArgument(t *testing.T) {
	t.Parallel()
	const hostile = "s3cr3t'); DROP TABLE t; --"
	w, err := dbimp.ParseWrite(`INSERT INTO t (a) VALUES (?)`, args(arg("", hostile)))
	if err != nil {
		t.Fatal(err)
	}
	if got := w.Values[0][0]; got != hostile {
		t.Errorf("the value = %v, want the argument as it is", got)
	}
	_, err = dbimp.ParseWrite(`INSERT INTO t (a, b) VALUES (?)`, args(arg("", hostile)))
	if err == nil || strings.Contains(err.Error(), "s3cr3t") {
		t.Errorf("the error %v must exist and must not hold the argument", err)
	}
}

func TestIsWrite(t *testing.T) {
	t.Parallel()
	for stmt, want := range map[string]bool{
		"INSERT INTO t (a) VALUES (1)": true,
		"  update t set a = 1":         true,
		"-- c\n/* d */ DELETE FROM t":  true,
		"INSERTED":                     false,
		"SELECT * FROM c":              false,
		"":                             false,
		"/* INSERT":                    false,
	} {
		if got := dbimp.IsWrite(stmt); got != want {
			t.Errorf("IsWrite(%q) = %t, want %t", stmt, got, want)
		}
	}
}

func TestWriteKindString(t *testing.T) {
	t.Parallel()
	for k, want := range map[dbimp.WriteKind]string{
		dbimp.WriteInsert: "INSERT", dbimp.WriteUpdate: "UPDATE", dbimp.WriteDelete: "DELETE", 0: "WriteKind(0)",
	} {
		if got := k.String(); got != want {
			t.Errorf("WriteKind(%d).String() = %q, want %q", int(k), got, want)
		}
	}
}

// FuzzParseWrite holds that no statement makes ParseWrite panic, that an
// error wraps one of the errors of the grammar, and that a result has the
// shape that its kind needs.
func FuzzParseWrite(f *testing.F) {
	for _, s := range []string{
		`INSERT INTO items (id, n) VALUES ('a', 1), ('b', 2)`,
		`UPDATE items SET n = 1, s = ? WHERE id = @id`,
		`DELETE FROM db.items WHERE id = 'a' AND pk = 1;`,
		`INSERT INTO t (a) VALUES ({"x": [1, {"y": null}]})`,
		"INSERT INTO \"a\"\"b\" (`c`) VALUES (-1.5e3) -- x",
		`/* c */ delete from t where id = ''`,
		"",
		"'",
		"{",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, stmt string) {
		argv := []driver.NamedValue{{Ordinal: 1, Value: int64(1)}, {Ordinal: 2, Name: "id", Value: "a"}}
		w, err := dbimp.ParseWrite(stmt, argv)
		if err != nil {
			if w != nil {
				t.Fatalf("ParseWrite(%q) returned %v and %v", stmt, w, err)
			}
			for _, kind := range []error{dbimp.ErrNotSupported, dbimp.ErrInvalidValue, dbimp.ErrUnterminated, dbimp.ErrColumnCount, dbimp.ErrArguments} {
				if errors.Is(err, kind) {
					return
				}
			}
			t.Fatalf("ParseWrite(%q) = %v, which wraps no error of the grammar", stmt, err)
		}
		if !dbimp.IsWrite(stmt) {
			t.Fatalf("ParseWrite(%q) succeeded, and IsWrite says no", stmt)
		}
		switch w.Kind {
		case dbimp.WriteInsert:
			if len(w.Columns) == 0 || len(w.Values) == 0 || len(w.Where) != 0 {
				t.Fatalf("ParseWrite(%q) = %#v, want columns and rows and no condition", stmt, w)
			}
			for _, row := range w.Values {
				if len(row) != len(w.Columns) {
					t.Fatalf("ParseWrite(%q) = %#v, want a value for each column", stmt, w)
				}
			}
		case dbimp.WriteUpdate:
			if len(w.Columns) == 0 || len(w.Values) != 1 || len(w.Where) == 0 {
				t.Fatalf("ParseWrite(%q) = %#v, want columns, one row and a condition", stmt, w)
			}
		case dbimp.WriteDelete:
			if len(w.Columns) != 0 || len(w.Values) != 0 || len(w.Where) == 0 {
				t.Fatalf("ParseWrite(%q) = %#v, want a condition and nothing else", stmt, w)
			}
		default:
			t.Fatalf("ParseWrite(%q) gave the kind %d", stmt, int(w.Kind))
		}
		if w.Table == "" {
			t.Fatalf("ParseWrite(%q) gave no table", stmt)
		}
	})
}
