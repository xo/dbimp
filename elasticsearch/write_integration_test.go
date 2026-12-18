package elasticsearch_test

import (
	"database/sql"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/elasticsearch"
)

// mustWrite runs a statement that writes, and fails the test for an error and
// for a number of documents that is not want.
func mustWrite(t *testing.T, db *sql.DB, want int64, statement string, args ...any) {
	t.Helper()
	res, err := db.ExecContext(t.Context(), statement, args...)
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
	if n != want {
		t.Fatalf("%s affected %d documents, want %d", statement, n, want)
	}
}

// source returns the source of the document id of the index, through the
// document API, and nil when the document does not exist.
func source(t *testing.T, s *api, index, id string) map[string]any {
	t.Helper()
	status, b, err := s.do(t.Context(), http.MethodGet, "/"+url.PathEscape(index)+"/_doc/"+url.PathEscape(id), nil)
	if err != nil {
		t.Fatal(err)
	}
	if status == http.StatusNotFound {
		return nil
	}
	var doc struct {
		Source map[string]any `json:"_source"`
	}
	if status != http.StatusOK || json.Unmarshal(b, &doc) != nil {
		t.Fatalf("GET %s/_doc/%s gave HTTP %d: %s", index, id, status, b)
	}
	return doc.Source
}

// TestIntegrationWrite holds D243 on a real server: each statement does what
// the document API does, and a SELECT that follows sees the write at once.
func TestIntegrationWrite(t *testing.T) {
	s := newAdminAPI(t)
	index := prefix + "wr"
	s.index(t, index, map[string]any{"mappings": map[string]any{"properties": map[string]any{
		"n": map[string]any{"type": "long"},
		"s": map[string]any{"type": "keyword"},
	}}})
	db := openAs(t, admin, "")

	t.Run("insert", func(t *testing.T) {
		mustWrite(t, db, 1, `INSERT INTO `+index+` (_id, n, s) VALUES ('d1', 1, 'q')`)
		if got, want := source(t, s, index, "d1"), map[string]any{"n": 1.0, "s": "q"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("source = %v, want %v", got, want)
		}
		// The server makes the id for a row that has none.
		mustWrite(t, db, 1, `INSERT INTO `+index+` (n) VALUES (2)`)
		mustWrite(t, db, 2, `INSERT INTO `+index+` (_id, n) VALUES ('a b/c', 3), ('été', 4)`)
		if got := source(t, s, index, "a b/c"); got == nil {
			t.Fatal("the document a b/c does not exist")
		}
		mustWrite(t, db, 1, `INSERT INTO `+index+` (_id, n) VALUES (?, @n)`, 77, sql.Named("n", 7))
		if got := source(t, s, index, "77"); got == nil {
			t.Fatal("the document 77 does not exist")
		}
		if _, err := db.ExecContext(t.Context(), `INSERT INTO `+index+` (_id, n) VALUES ('d1', 5)`); !hasStatus(err, http.StatusConflict) {
			t.Fatalf("an insert of an id that exists = %v, want HTTP 409", err)
		}
	})

	t.Run("a select sees each write", func(t *testing.T) {
		var n int
		if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM `+index).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 5 {
			t.Fatalf("the index holds %d documents, want 5", n)
		}
	})

	t.Run("update", func(t *testing.T) {
		mustWrite(t, db, 1, `UPDATE `+index+` SET n = 10, o = {"a": 1, "b": 2} WHERE _id = 'd1'`)
		// An object is merged with the object that the document holds.
		mustWrite(t, db, 1, `UPDATE `+index+` SET o = {"a": 9} WHERE _id = 'd1'`)
		got := source(t, s, index, "d1")
		if want := map[string]any{"n": 10.0, "s": "q", "o": map[string]any{"a": 9.0, "b": 2.0}}; !reflect.DeepEqual(got, want) {
			t.Fatalf("source = %v, want %v", got, want)
		}
		// The same values count the document, as the server answers noop.
		mustWrite(t, db, 1, `UPDATE `+index+` SET n = 10 WHERE _id = 'd1'`)
		var n int64
		if err := db.QueryRowContext(t.Context(), `SELECT n FROM `+index+` WHERE s = 'q'`).Scan(&n); err != nil || n != 10 {
			t.Fatalf("SELECT n = %d, %v, want 10", n, err)
		}
		mustWrite(t, db, 0, `UPDATE `+index+` SET n = 1 WHERE _id = 'nope'`)
	})

	t.Run("an update of a missing index makes no index", func(t *testing.T) {
		name := prefix + "never"
		mustWrite(t, db, 0, `DELETE FROM `+index+` WHERE _id = 'nope'`)
		if _, err := db.ExecContext(t.Context(), `UPDATE `+name+` SET n = 1 WHERE _id = 'x'`); !hasType(err, "index_not_found_exception") {
			t.Fatalf("an update of a missing index = %v, want index_not_found_exception", err)
		}
		if status, _, err := s.do(t.Context(), http.MethodHead, "/"+name, nil); err != nil || status != http.StatusNotFound {
			t.Fatalf("HEAD /%s = %d, %v, want HTTP 404", name, status, err)
		}
		if _, err := db.ExecContext(t.Context(), `DELETE FROM `+name+` WHERE _id = 'x'`); !hasType(err, "index_not_found_exception") {
			t.Fatalf("a delete of a missing index = %v, want index_not_found_exception", err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		mustWrite(t, db, 1, `DELETE FROM `+index+` WHERE _id = 'd1'`)
		if got := source(t, s, index, "d1"); got != nil {
			t.Fatalf("the document d1 still exists: %v", got)
		}
		mustWrite(t, db, 0, `DELETE FROM `+index+` WHERE _id = 'd1'`)
		var n int
		if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM `+index).Scan(&n); err != nil || n != 4 {
			t.Fatalf("COUNT = %d, %v, want 4", n, err)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		for _, tt := range []struct {
			stmt string
			args []any
			want error
		}{
			{`UPDATE ` + index + ` SET n = 1 WHERE n = 2`, nil, dbimp.ErrNotSupported},
			{`DELETE FROM ` + index + ` WHERE _id = 'a' AND n = 1`, nil, dbimp.ErrNotSupported},
			{`UPDATE ` + index + ` SET _id = 'x' WHERE _id = 'a'`, nil, dbimp.ErrInvalidValue},
			{`INSERT INTO ` + index + ` (_id, n) VALUES ('x', 1)`, []any{elasticsearch.WithReadonly(true)}, dbimp.ErrInvalidValue},
		} {
			if _, err := db.ExecContext(t.Context(), tt.stmt, tt.args...); !errors.Is(err, tt.want) {
				t.Errorf("Exec(%q) = %v, want an error that wraps %v", tt.stmt, err, tt.want)
			}
		}
	})

	t.Run("the ordinary user", func(t *testing.T) {
		odb := openAs(t, ordinary, "")
		_, err := odb.ExecContext(t.Context(), `INSERT INTO `+index+` (_id, n) VALUES ('o1', 1)`)
		if !hasStatus(err, http.StatusForbidden) {
			t.Fatalf("an insert as the ordinary user = %v, want HTTP 403", err)
		}
		if got := source(t, s, index, "o1"); got != nil {
			t.Fatalf("the document o1 exists: %v", got)
		}
	})
}

// hasStatus reports whether err holds an *elasticsearch.Error with status.
func hasStatus(err error, status int) bool {
	e, ok := errors.AsType[*elasticsearch.Error](err)
	return ok && e.HTTPStatus == status
}

// hasType reports whether err holds an *elasticsearch.Error of the type.
func hasType(err error, typ string) bool {
	e, ok := errors.AsType[*elasticsearch.Error](err)
	return ok && e.Type == typ
}
