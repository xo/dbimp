package solr_test

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/solr"
)

// These tests run the writes of D243 on a server, as the administrator. They
// skip when SOLR_DSN is empty. The collection collWrite has the fields of the
// tests, and collLossy has a field that an atomic update drops.

// execRows runs a statement with Exec and returns the rows that it affected.
func execRows(t *testing.T, db *sql.DB, stmt string, args ...any) (int64, error) {
	t.Helper()
	res, err := db.ExecContext(t.Context(), stmt, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatalf("reading the rows affected by %q: %v", stmt, err)
	}
	return n, nil
}

// mustExec runs a statement and fails the test unless it affects want rows.
func mustExec(t *testing.T, db *sql.DB, want int64, stmt string, args ...any) {
	t.Helper()
	n, err := execRows(t, db, stmt, args...)
	if err != nil {
		t.Fatalf("running %q: %v", stmt, err)
	}
	if n != want {
		t.Fatalf("%q affected %d rows, want %d", stmt, n, want)
	}
}

// count returns the number of documents of the collection that have the id.
func count(t *testing.T, db *sql.DB, table, id string) int {
	t.Helper()
	_, rows := query(t, db, "SELECT id FROM "+table+" WHERE id = ?", id)
	return len(rows)
}

func TestIntegrationWrite(t *testing.T) {
	db := openAs(t, admin, collWrite)
	w := collWrite

	t.Run("insert", func(t *testing.T) {
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name, n) VALUES ('i1', 'one', 1)")
		// The statement commits, so the next one sees the row.
		cols, rows := query(t, db, "SELECT id, name, n FROM "+w+" WHERE id = 'i1'")
		if len(rows) != 1 || rows[0][1] != "one" || rows[0][2] != int64(1) || len(cols) != 3 {
			t.Errorf("the row is %v with the columns %v, want i1, one, 1", rows, cols)
		}
		res, err := db.ExecContext(t.Context(), "INSERT INTO "+w+" (id, name) VALUES ('i2', 'two')")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := res.LastInsertId(); !errors.Is(err, dbimp.ErrNotSupported) {
			t.Errorf("LastInsertId is %v, want dbimp.ErrNotSupported", err)
		}
	})

	t.Run("insert several rows", func(t *testing.T) {
		mustExec(t, db, 3, "INSERT INTO "+w+" (id, name) VALUES ('m1', 'a'), ('m2', 'b'), ('m3', 'c')")
		for _, id := range []string{"m1", "m2", "m3"} {
			if n := count(t, db, w, id); n != 1 {
				t.Errorf("%s has %d rows, want 1", id, n)
			}
		}
	})

	t.Run("insert a document that exists", func(t *testing.T) {
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name) VALUES ('d1', 'first')")
		_, err := execRows(t, db, "INSERT INTO "+w+" (id, name) VALUES ('d1', 'second')")
		if serr := refusal(t, err); serr.HTTPStatus != http.StatusConflict || !strings.Contains(serr.Message, "version conflict") {
			t.Errorf("the error is %v, want HTTP 409 with a version conflict", err)
		}
		_, rows := query(t, db, "SELECT name FROM "+w+" WHERE id = 'd1'")
		if len(rows) != 1 || rows[0][0] != "first" {
			t.Errorf("the row is %v, want the first one to stay", rows)
		}
	})

	t.Run("a row that fails stops the statement", func(t *testing.T) {
		_, err := execRows(t, db, "INSERT INTO "+w+" (id, name) VALUES ('s1', 'a'), ('d1', 'b'), ('s3', 'c')")
		if refusal(t, err).HTTPStatus != http.StatusConflict || !strings.Contains(err.Error(), "row 2 of 3, after 1 rows that stay written") {
			t.Errorf("the error is %v, want HTTP 409 at row 2 after 1 row", err)
		}
		// The row before it is visible, and the row after it is not there.
		if n := count(t, db, w, "s1"); n != 1 {
			t.Errorf("s1 has %d rows, want 1", n)
		}
		if n := count(t, db, w, "s3"); n != 0 {
			t.Errorf("s3 has %d rows, want 0", n)
		}
	})

	t.Run("a value that the field refuses adds nothing", func(t *testing.T) {
		_, err := execRows(t, db, "INSERT INTO "+w+" (id, n) VALUES ('bad', 'abc')")
		if serr := refusal(t, err); serr.HTTPStatus != http.StatusBadRequest || !strings.Contains(serr.Message, "bad") {
			t.Errorf("the error is %v, want HTTP 400 for the document bad", err)
		}
		if n := count(t, db, w, "bad"); n != 0 {
			t.Errorf("bad has %d rows, want 0", n)
		}
	})

	t.Run("update", func(t *testing.T) {
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name, n, tags) VALUES ('u1', 'before', 1, [\"x\", \"y\"])")
		mustExec(t, db, 1, "UPDATE "+w+" SET name = 'after', n = 2 WHERE id = 'u1'")
		_, rows := query(t, db, "SELECT name, n FROM "+w+" WHERE id = 'u1'")
		if len(rows) != 1 || rows[0][0] != "after" || rows[0][1] != int64(2) {
			t.Errorf("the row is %v, want after and 2", rows)
		}
		// The columns that the statement did not name stay.
		_, rows = query(t, db, "SELECT tags FROM "+w+" WHERE id = 'u1'")
		if len(rows) != 1 || !reflect.DeepEqual(rows[0][0], []any{"x", "y"}) {
			t.Errorf("tags is %#v, want x and y to stay", rows)
		}
		mustExec(t, db, 1, "UPDATE "+w+" SET tags = [\"p\", \"q\", \"r\"] WHERE id = 'u1'")
		_, rows = query(t, db, "SELECT tags FROM "+w+" WHERE id = 'u1'")
		if len(rows) != 1 || !reflect.DeepEqual(rows[0][0], []any{"p", "q", "r"}) {
			t.Errorf("tags is %#v, want p, q and r", rows)
		}
	})

	t.Run("update to NULL", func(t *testing.T) {
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name, n) VALUES ('u2', 'x', 5)")
		mustExec(t, db, 1, "UPDATE "+w+" SET n = NULL WHERE id = 'u2'")
		_, rows := query(t, db, "SELECT name, n FROM "+w+" WHERE id = 'u2'")
		if len(rows) != 1 || rows[0][0] != "x" || rows[0][1] != nil {
			t.Errorf("the row is %v, want x and NULL", rows)
		}
	})

	t.Run("update a document that does not exist", func(t *testing.T) {
		mustExec(t, db, 0, "UPDATE "+w+" SET name = 'ghost' WHERE id = 'nothere'")
		if n := count(t, db, w, "nothere"); n != 0 {
			t.Errorf("nothere has %d rows, want 0: an UPDATE must not add a document", n)
		}
	})

	t.Run("delete", func(t *testing.T) {
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name) VALUES ('x1', 'gone')")
		mustExec(t, db, 1, "DELETE FROM "+w+" WHERE id = 'x1'")
		if n := count(t, db, w, "x1"); n != 0 {
			t.Errorf("x1 has %d rows, want 0", n)
		}
		mustExec(t, db, 0, "DELETE FROM "+w+" WHERE id = 'x1'")
		mustExec(t, db, 0, "DELETE FROM "+w+" WHERE id = 'never'")
	})

	t.Run("arguments", func(t *testing.T) {
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name, n) VALUES (?, ?, ?)", "a1", "it's", 7)
		mustExec(t, db, 1, "UPDATE "+w+" SET name = @name WHERE id = @id", sql.Named("name", "named"), sql.Named("id", "a1"))
		_, rows := query(t, db, "SELECT name, n FROM "+w+" WHERE id = ?", "a1")
		if len(rows) != 1 || rows[0][0] != "named" || rows[0][1] != int64(7) {
			t.Errorf("the row is %v, want named and 7", rows)
		}
		mustExec(t, db, 1, "DELETE FROM "+w+" WHERE id = ?", "a1")
		// An integer is the text of the id.
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name) VALUES (77, 'num')")
		mustExec(t, db, 1, "UPDATE "+w+" SET name = 'num2' WHERE id = 77")
		mustExec(t, db, 1, "DELETE FROM "+w+" WHERE id = '77'")
	})

	t.Run("an id with characters of a URL", func(t *testing.T) {
		const id = "a b/c?d&e=f%#g"
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, name) VALUES (?, 'odd')", id)
		mustExec(t, db, 1, "UPDATE "+w+" SET name = 'odder' WHERE id = ?", id)
		mustExec(t, db, 1, "DELETE FROM "+w+" WHERE id = ?", id)
	})

	t.Run("types", func(t *testing.T) {
		at := time.Date(2026, 12, 16, 1, 2, 3, 123456789, time.UTC)
		u := uuid.MustParse("8a3f1c2e-0b7d-4f6e-9a1b-2c3d4e5f6a7b")
		mustExec(t, db, 1, "INSERT INTO "+w+" (id, big, d, dt, bin, b, u, note) VALUES ('t1', ?, ?, ?, ?, TRUE, ?, NULL)",
			int64(math.MaxInt64), 1.5e300, at, []byte{0, 1, 2, 0xff}, u)
		mustExec(t, db, 3, "INSERT INTO "+w+" (id, d) VALUES ('t2', ?), ('t3', ?), ('t4', ?)", math.NaN(), math.Inf(1), math.Inf(-1))
		_, rows := query(t, db, "SELECT big, d, dt, b, u FROM "+w+" WHERE id = 't1'")
		if len(rows) != 1 {
			t.Fatalf("t1 has %d rows, want 1", len(rows))
		}
		got := rows[0]
		gotAt, _ := got[2].(time.Time)
		if got[0] != int64(math.MaxInt64) || got[1] != 1.5e300 || !gotAt.Equal(at.Truncate(time.Millisecond)) ||
			got[3] != true || got[4] != u.String() {
			t.Errorf("the row is %v, want the values that the statement wrote", got)
		}
		// The SQL layer cannot read a field of the type binary, or an infinity
		// or a NaN, so the real-time get reads them as the server stores them.
		for _, tt := range []struct{ id, field, want string }{
			{"t1", "bin", `"bin":"AAEC/w=="`},
			{"t2", "d", `"d":"NaN"`},
			{"t3", "d", `"d":"Infinity"`},
			{"t4", "d", `"d":"-Infinity"`},
		} {
			status, body, err := apiAs(t, admin).do(t.Context(), http.MethodGet, "/solr/"+w+"/get?id="+tt.id+"&fl="+tt.field, nil)
			if err != nil || status != http.StatusOK || !strings.Contains(string(body), tt.want) {
				t.Errorf("the real-time get of %s is HTTP %d %s %v, want %s", tt.id, status, body, err, tt.want)
			}
		}
	})

	t.Run("a statement that the driver refuses", func(t *testing.T) {
		tests := []struct {
			name string
			stmt string
			args []any
			want error
		}{
			{"a WHERE on another column", "UPDATE " + w + " SET n = 1 WHERE name = 'x'", nil, dbimp.ErrNotSupported},
			{"a WHERE with two conditions", "DELETE FROM " + w + " WHERE id = 'x' AND name = 'y'", nil, dbimp.ErrNotSupported},
			{"the id in the SET", "UPDATE " + w + " SET id = 'z' WHERE id = 'x'", nil, dbimp.ErrNotSupported},
			{"the column _version_", "INSERT INTO " + w + " (id, _version_) VALUES ('x', 5)", nil, dbimp.ErrInvalidValue},
			{"a JSON object", "INSERT INTO " + w + ` (id, note) VALUES ('x', {"a": 1})`, nil, dbimp.ErrNotSupported},
			{"an object in an array", "INSERT INTO " + w + ` (id, tags) VALUES ('x', [{"a": 1}])`, nil, dbimp.ErrNotSupported},
			{"an object in a SET", "UPDATE " + w + ` SET note = {"a": 1} WHERE id = 'x'`, nil, dbimp.ErrNotSupported},
			{"a schema", "INSERT INTO db." + w + " (id) VALUES ('x')", nil, dbimp.ErrNotSupported},
			{"an empty id", "DELETE FROM " + w + " WHERE id = ''", nil, dbimp.ErrInvalidValue},
			{"a missing WHERE", "DELETE FROM " + w, nil, dbimp.ErrNotSupported},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := execRows(t, db, tt.stmt, tt.args...)
				if !errors.Is(err, tt.want) {
					t.Errorf("the error is %v, want %v", err, tt.want)
				}
			})
		}
		if n := count(t, db, w, "x"); n != 0 {
			t.Errorf("x has %d rows, want 0: a refused statement adds nothing", n)
		}
	})

	t.Run("WithReadonly", func(t *testing.T) {
		ctx := solr.WithOptions(t.Context(), solr.WithReadonly(true))
		_, err := db.ExecContext(ctx, "INSERT INTO "+w+" (id) VALUES ('ro')")
		if !errors.Is(err, dbimp.ErrInvalidValue) {
			t.Errorf("the error is %v, want dbimp.ErrInvalidValue", err)
		}
		if n := count(t, db, w, "ro"); n != 0 {
			t.Errorf("ro has %d rows, want 0", n)
		}
	})

	t.Run("a collection that does not exist", func(t *testing.T) {
		// POST to the update handler of a collection that does not exist is HTTP
		// 404 on 9.9.0 and 9.10.1, and HTTP 405 on 10.0.0 and later (measured).
		// The luke handler of an UPDATE and a DELETE answers HTTP 404 on each.
		_, err := execRows(t, db, "INSERT INTO "+collWrite+"_nope (id) VALUES ('x')")
		if serr := refusal(t, err); serr.HTTPStatus != http.StatusNotFound && serr.HTTPStatus != http.StatusMethodNotAllowed {
			t.Errorf("the error is %v, want HTTP 404 or 405", err)
		}
		_, err = execRows(t, db, "DELETE FROM "+collWrite+"_nope WHERE id = 'x'")
		if serr := refusal(t, err); serr.HTTPStatus != http.StatusNotFound {
			t.Errorf("the error is %v, want HTTP 404", err)
		}
	})

	t.Run("an UPDATE that drops a value", func(t *testing.T) {
		l := collLossy
		mustExec(t, db, 1, "INSERT INTO "+l+" (id, name, hidden) VALUES ('l1', 'n', 'secret')")
		_, err := execRows(t, db, "UPDATE "+l+" SET name = 'changed' WHERE id = 'l1'")
		if !errors.Is(err, dbimp.ErrNotSupported) || !strings.Contains(err.Error(), "hidden") {
			t.Errorf("the error is %v, want dbimp.ErrNotSupported that names the field hidden", err)
		}
		_, rows := query(t, db, "SELECT name FROM "+l+" WHERE id = 'l1'")
		if len(rows) != 1 || rows[0][0] != "n" {
			t.Errorf("the row is %v, want the name to stay n", rows)
		}
		// The other two statements lose nothing.
		mustExec(t, db, 1, "DELETE FROM "+l+" WHERE id = 'l1'")
	})

	t.Run("the ordinary user", func(t *testing.T) {
		ord := openAs(t, ordinary, collWrite)
		_, err := execRows(t, ord, "INSERT INTO "+w+" (id) VALUES ('o1')")
		if serr := refusal(t, err); serr.HTTPStatus != http.StatusForbidden {
			t.Errorf("the error is %v, want HTTP 403, because the role search cannot write", err)
		}
		// The ordinary user cannot write, and the driver does not send the
		// statement to the SQL handler either.
		_, err = execRows(t, ord, "DELETE FROM "+w+" WHERE id = 'o1'")
		if serr := refusal(t, err); serr.HTTPStatus != http.StatusForbidden {
			t.Errorf("the error is %v, want HTTP 403", err)
		}
	})
}
