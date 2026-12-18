package opensearch_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/opensearch"
)

// TestIntegrationWrite holds D243 on a server: each statement that writes goes
// to the server as the requests on a document, and the driver reads what it
// wrote at once, because every write refreshes the index. The administrator
// writes. The ordinary user of the dbmeta entry can search the index and
// cannot read a document or write one (measured), so its statements fail with
// HTTP 403.
func TestIntegrationWrite(t *testing.T) {
	s := newAdminAPI(t)
	index := prefix + "write"
	// The refresh interval is -1, which is the setting that makes
	// refresh=wait_for wait for ever, so a statement that returns shows that
	// the driver sends refresh=true.
	st := settings()
	st["refresh_interval"] = "-1"
	s.index(t, index, map[string]any{"settings": st, "mappings": map[string]any{"properties": map[string]any{
		"n": m("long"), "s": m("keyword"), "d": m("date"), "bin": m("binary"), "big": m("unsigned_long"), "f": m("double"), "b": m("boolean"),
	}}})
	db := openAs(t, admin, "")
	ctx := t.Context()
	exec := func(t *testing.T, q string, args ...any) int64 {
		t.Helper()
		res, err := db.ExecContext(ctx, q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	read := func(t *testing.T, q string, args ...any) [][]any {
		t.Helper()
		_, got, err := readAllContext(t, ctx, db, q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return got
	}
	failsWith := func(t *testing.T, q string, status int, typ string) {
		t.Helper()
		_, err := db.ExecContext(ctx, q)
		if !hasStatus(err, status, typ) {
			t.Errorf("%s gave %v, want HTTP %d and %s", q, err, status, typ)
		}
	}
	gone := func(t *testing.T, name string) {
		t.Helper()
		status, _, err := s.do(ctx, http.MethodGet, "/"+name, nil)
		if err != nil || status != http.StatusNotFound {
			t.Errorf("GET /%s gave HTTP %d, %v, want 404, because no statement creates an index", name, status, err)
		}
	}

	t.Run("insert", func(t *testing.T) {
		if n := exec(t, "INSERT INTO "+index+" (_id, n, s) VALUES ('1', 1, 'one')"); n != 1 {
			t.Errorf("an INSERT affected %d rows, want 1", n)
		}
		// The index never refreshes by itself, so the row is visible only
		// because the statement refreshed it.
		if got := read(t, "SELECT _id, n, s FROM "+index+" WHERE _id = '1'"); !reflect.DeepEqual(got, [][]any{{"1", int64(1), "one"}}) {
			t.Errorf("the row is %v, want [[1 1 one]]", got)
		}
		failsWith(t, "INSERT INTO "+index+" (_id, n) VALUES ('1', 2)", http.StatusConflict, "version_conflict_engine_exception")
		if n := exec(t, "INSERT INTO "+index+" (_id, n) VALUES (?, ?), (?, ?), (?, ?)", "m1", 11, "m2", 12, "m3", 13); n != 3 {
			t.Errorf("an INSERT of three rows affected %d, want 3", n)
		}
		if n := exec(t, "INSERT INTO "+index+" (n, s) VALUES (5, 'auto')"); n != 1 {
			t.Errorf("an INSERT with no id affected %d rows, want 1", n)
		}
		if got := read(t, "SELECT COUNT(*) FROM "+index); !reflect.DeepEqual(got, [][]any{{int64(5)}}) {
			t.Errorf("the index holds %v documents, want 5", got)
		}
		exec(t, "INSERT INTO "+index+" (_id, n) VALUES ('a/b?c#d%e f', 6)")
		if got := read(t, "SELECT _id FROM "+index+" WHERE n = 6"); !reflect.DeepEqual(got, [][]any{{"a/b?c#d%e f"}}) {
			t.Errorf("the id with the special characters is %v, want a/b?c#d%%e f", got)
		}
		failsWith(t, "INSERT INTO "+index+" (_id, n) VALUES ('bad', 'text')", http.StatusBadRequest, "mapper_parsing_exception")
		failsWith(t, "INSERT INTO "+index+"_none (_id, n) VALUES ('1', 1)", http.StatusNotFound, "index_not_found_exception")
		gone(t, index+"_none")
	})

	t.Run("types", func(t *testing.T) {
		exec(t, "INSERT INTO "+index+" (_id, s, b, f, o, l, d, big, bin) VALUES ('t1', NULL, TRUE, 1.5, {\"a\": 1}, [1, 2], ?, 12345678901234567890, ?)",
			dbimp.Date{Year: 2026, Month: time.December, Day: 18}, []byte{0, 1, 2})
		got := read(t, "SELECT b, f, d FROM "+index+" WHERE _id = 't1'")
		if len(got) != 1 || got[0][0] != true || got[0][1] != 1.5 {
			t.Errorf("the typed row is %v, want true and 1.5 first", got)
		}
		var doc struct {
			Source map[string]any `json:"_source"`
		}
		if err := s.getJSON(ctx, "/"+index+"/_doc/t1", &doc); err != nil {
			t.Fatal(err)
		}
		if _, has := doc.Source["_id"]; has || doc.Source["bin"] != "AAEC" || doc.Source["d"] != "2026-12-18" || doc.Source["big"] != 12345678901234567890.0 {
			t.Errorf("the source is %v, want no _id, bin AAEC, d 2026-12-18 and the big number", doc.Source)
		}
	})

	t.Run("update", func(t *testing.T) {
		if n := exec(t, "UPDATE "+index+" SET s = 'b', n = 10 WHERE _id = '1'"); n != 1 {
			t.Errorf("an UPDATE affected %d rows, want 1", n)
		}
		if got := read(t, "SELECT n, s FROM "+index+" WHERE _id = '1'"); !reflect.DeepEqual(got, [][]any{{int64(10), "b"}}) {
			t.Errorf("the row is %v, want [[10 b]]", got)
		}
		if n := exec(t, "UPDATE "+index+" SET s = 'b' WHERE _id = '1'"); n != 1 {
			t.Errorf("an UPDATE that changes nothing affected %d rows, want 1", n)
		}
		if n := exec(t, "UPDATE "+index+" SET s = NULL WHERE _id = '1'"); n != 1 {
			t.Errorf("an UPDATE to NULL affected %d rows, want 1", n)
		}
		exec(t, "INSERT INTO "+index+" (_id, o, l) VALUES ('mg', {\"a\": 1, \"b\": 2}, [1, 2])")
		exec(t, "UPDATE "+index+" SET o = {\"b\": 3, \"c\": 4}, l = [9] WHERE _id = 'mg'")
		var doc struct {
			Source map[string]any `json:"_source"`
		}
		if err := s.getJSON(ctx, "/"+index+"/_doc/mg", &doc); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"o": map[string]any{"a": float64(1), "b": float64(3), "c": float64(4)}, "l": []any{float64(9)}}
		if !reflect.DeepEqual(doc.Source, want) {
			t.Errorf("the source after the merge is %v, want %v: an object merges, and an array replaces", doc.Source, want)
		}
		if n := exec(t, "UPDATE "+index+" SET s = 'b' WHERE _id = 'nope'"); n != 0 {
			t.Errorf("an UPDATE of a document that is not there affected %d rows, want 0", n)
		}
		failsWith(t, "UPDATE "+index+" SET n = 'text' WHERE _id = '1'", http.StatusBadRequest, "mapper_parsing_exception")
		failsWith(t, "UPDATE "+index+"_none SET n = 1 WHERE _id = '1'", http.StatusNotFound, "index_not_found_exception")
		gone(t, index+"_none")
	})

	t.Run("delete", func(t *testing.T) {
		exec(t, "INSERT INTO "+index+" (_id, n) VALUES ('del1', 99)")
		if n := exec(t, "DELETE FROM "+index+" WHERE _id = 'del1'"); n != 1 {
			t.Errorf("a DELETE affected %d rows, want 1", n)
		}
		if got := read(t, "SELECT n FROM "+index+" WHERE _id = 'del1'"); len(got) != 0 {
			t.Errorf("the deleted row is %v, want none", got)
		}
		if n := exec(t, "DELETE FROM "+index+" WHERE _id = 'del1'"); n != 0 {
			t.Errorf("a DELETE of a document that is not there affected %d rows, want 0", n)
		}
		failsWith(t, "DELETE FROM "+index+"_none WHERE _id = '1'", http.StatusNotFound, "index_not_found_exception")
		gone(t, index+"_none")
	})

	t.Run("a context that ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := db.ExecContext(ctx, "DELETE FROM "+index+" WHERE _id = '1'"); !errors.Is(err, context.Canceled) {
			t.Errorf("a DELETE with a context that ended gave %v, want context.Canceled", err)
		}
	})

	t.Run("the ordinary user", func(t *testing.T) {
		user := openAs(t, ordinary, "")
		_, err := user.ExecContext(ctx, "INSERT INTO "+index+" (_id, n) VALUES ('o1', 1)")
		e, ok := errors.AsType[*opensearch.Error](err)
		if !ok || e.HTTPStatus != http.StatusForbidden || e.Type != "security_exception" {
			t.Errorf("an INSERT as the ordinary user gave %v, want HTTP 403 with security_exception", err)
		}
		_, err = user.ExecContext(ctx, "DELETE FROM "+index+" WHERE _id = '1'")
		if e, ok := errors.AsType[*opensearch.Error](err); !ok || e.HTTPStatus != http.StatusForbidden {
			t.Errorf("a DELETE as the ordinary user gave %v, want HTTP 403", err)
		}
		var n sql.NullInt64
		if err := user.QueryRowContext(ctx, "SELECT n FROM "+index+" WHERE _id = '1'").Scan(&n); err != nil || n.Int64 != 10 {
			t.Errorf("the ordinary user reads %v, %v, want the row 1 with n of 10", n, err)
		}
	})
}
