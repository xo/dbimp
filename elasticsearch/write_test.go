package elasticsearch_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/dbimptest"
	"github.com/xo/dbimp/elasticsearch"
)

// The write tests replay the exchanges that D243 recorded on
// elasticsearch-9.5.7, in testdata/elasticsearch-write/. The script,
// requests.json, makes the index dbimp_wr, with the long n and the keyword s.
// Each test sends a statement through the real driver to a fake server that
// answers with the recorded exchange that matches the method, the escaped
// path, the query and the body of the request, and fails for a request that
// nothing matches, so the driver must send what the recording holds. The first
// exchange that matches answers, so a request that the script sent twice has
// one answer here.

const (
	writeData    = "../testdata/elasticsearch-write"
	writeRelease = "elasticsearch-9.5.7"
)

// matchWrite matches a request of the driver with a recorded one. The
// recording keeps the escaped path, so an id with a slash is told from a
// longer path.
func matchWrite(r *http.Request, body []byte, ex *dbimptest.Exchange) bool {
	r = r.Clone(r.Context())
	r.URL.Path, r.URL.RawPath = r.URL.EscapedPath(), ""
	return dbimptest.DefaultMatch(r, body, ex)
}

type countTransport struct {
	next http.RoundTripper
	n    *atomic.Int64
}

func (c countTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return c.next.RoundTrip(r)
}

// counted is a database on a fake server, with the number of requests that it
// sent.
type counted struct {
	db *sql.DB
	n  atomic.Int64
}

// openWrite returns a database on the fake server at rawURL, with the query of
// a DSN.
func openWrite(t *testing.T, rawURL, query string) *counted {
	t.Helper()
	cfg, err := elasticsearch.ParseDSN(strings.Replace(rawURL, "http://", "elasticsearch://elastic:secret@", 1) + query)
	if err != nil {
		t.Fatal(err)
	}
	c := &counted{}
	conn := elasticsearch.NewConnector(*cfg)
	conn.WrapTransport(func(rt http.RoundTripper) http.RoundTripper { return countTransport{next: rt, n: &c.n} })
	c.db = sql.OpenDB(conn)
	t.Cleanup(func() { c.db.Close() })
	return c
}

// exec runs the statement and returns the number of documents that it
// affected.
func (c *counted) exec(t *testing.T, statement string, args ...any) (int64, error) {
	t.Helper()
	res, err := c.db.ExecContext(t.Context(), statement, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatal(err)
	}
	return n, nil
}

// writeCase is one statement, and what it must do.
type writeCase struct {
	name  string
	query string
	stmt  string
	args  []any
	rows  int64
	// err is the error that the statement must wrap, status is the HTTP
	// status and typ the type of the *elasticsearch.Error that it must hold.
	// None is set for a statement that works.
	err    error
	status int
	typ    string
	// requests is the number of requests that the driver must send. A case
	// that must send none sets none, and sets noRequests.
	requests   int64
	noRequests bool
}

func runWriteCases(t *testing.T, cases []writeCase) {
	t.Helper()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := openWrite(t, srv.URL, tt.query)
			n, err := db.exec(t, tt.stmt, tt.args...)
			switch {
			case tt.err != nil:
				if !errors.Is(err, tt.err) {
					t.Fatalf("Exec(%q) = %d, %v, want an error that wraps %v", tt.stmt, n, err, tt.err)
				}
			case tt.status != 0:
				e, ok := errors.AsType[*elasticsearch.Error](err)
				if !ok || e.HTTPStatus != tt.status || (tt.typ != "" && e.Type != tt.typ) {
					t.Fatalf("Exec(%q) = %d, %v, want an *Error of HTTP %d and the type %q", tt.stmt, n, err, tt.status, tt.typ)
				}
			case err != nil:
				t.Fatalf("Exec(%q): %v", tt.stmt, err)
			case n != tt.rows:
				t.Errorf("Exec(%q) affected %d documents, want %d", tt.stmt, n, tt.rows)
			}
			if got := db.n.Load(); (tt.requests != 0 && got != tt.requests) || (tt.noRequests && got != 0) {
				t.Errorf("Exec(%q) sent %d requests, want %d", tt.stmt, got, tt.requests)
			}
		})
	}
}

// TestInsert holds D243: an INSERT with the column _id is PUT /<index>/_create/<id>,
// and one without it is POST /<index>/_doc (recorded: "an insert of a document
// with an id" and "with no id"). The column _id is never a field of the
// document.
func TestInsert(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "one document", stmt: `INSERT INTO dbimp_wr (_id, n, s) VALUES ('d1', 1, 'q')`, rows: 1, requests: 2},
		{name: "keywords in lower case and a comment", stmt: "-- c\ninsert into dbimp_wr (_id, n, s) values ('d1', 1, 'q');", rows: 1},
		{name: "no id", stmt: `INSERT INTO dbimp_wr (n) VALUES (3)`, rows: 1, requests: 2},
		{name: "two rows", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('m1', 1), ('m2', 2)`, rows: 2, requests: 3},
		{name: "an id with a space and a slash", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('a b/c', 9)`, rows: 1},
		{name: "an id with a letter outside ASCII", stmt: `INSERT INTO dbimp_wr (_id, s) VALUES ('été', 'é')`, rows: 1},
		{name: "an id that is an integer", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES (77, 7)`, rows: 1},
		{name: "arguments", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES (?, @n)`, args: []any{77, sql.Named("n", 7)}, rows: 1},
		{name: "numbers as they are written, and a JSON object", stmt: `INSERT INTO dbimp_wr (_id, n, o) VALUES ('big', 1, {"w": [1, 2], "y": null})`, rows: 1},
		{name: "an index that does not exist", stmt: `INSERT INTO dbimp_wr_auto (_id, n) VALUES ('x', 1)`, status: http.StatusNotFound, typ: "index_not_found_exception"},
		{name: "an id that exists", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('d1', 2)`, status: http.StatusConflict, typ: "version_conflict_engine_exception"},
		{name: "a value that the mapping refuses", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('bad', 'abc')`, status: http.StatusBadRequest, typ: "document_parsing_exception"},
		{name: "an index name that the server refuses", stmt: `INSERT INTO BadIndex (_id, n) VALUES ('x', 1)`, status: http.StatusNotFound, typ: "index_not_found_exception"},
		{name: "an id that is empty", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('', 1)`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "an id that is a dot", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('..', 1)`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "an id that is a number with a fraction", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES (1.5, 1)`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "an id that is NULL", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES (NULL, 1)`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "an id that is too long", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('` + strings.Repeat("x", 513) + `', 1)`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "no column list", stmt: `INSERT INTO dbimp_wr VALUES ('d1', 1)`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "a statement that returns", stmt: `INSERT INTO dbimp_wr (_id) VALUES ('d1') RETURNING _id`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "an argument that is missing", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES (?, 1)`, err: dbimp.ErrArguments, noRequests: true},
		{name: "a table with a schema", stmt: `INSERT INTO a.dbimp_wr (_id, n) VALUES ('d1', 1)`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "an option that asks for no write", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('d1', 1)`, args: []any{elasticsearch.WithReadonly(true)}, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "an option of a query", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('d1', 1)`, args: []any{elasticsearch.WithTimeout(1000000)}, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "a parameter of a query", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('d1', 1)`, args: []any{elasticsearch.WithParameter("filter", 1)}, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "the catalog", query: "?catalog=other", stmt: `INSERT INTO dbimp_wr (_id, n) VALUES ('d1', 1)`, err: dbimp.ErrNotSupported, noRequests: true},
	})
}

// TestInsertStopsAtTheFirstFailure holds D243: the rows of an INSERT are not
// one transaction, so the first row that fails stops the statement, the error
// says which row failed, and the rows before it stay written. Only the last row
// waits for the refresh (recorded: "the first row of an insert of two rows").
func TestInsertStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	db := openWrite(t, srv.URL, "")
	_, err := db.exec(t, `INSERT INTO dbimp_wr (_id, n) VALUES ('m1', 1), ('d1', 2)`)
	if e, ok := errors.AsType[*elasticsearch.Error](err); !ok || e.HTTPStatus != http.StatusConflict {
		t.Fatalf("Exec = %v, want an *Error of HTTP 409", err)
	}
	for _, want := range []string{"row 2 of 2", "1 rows that stay written"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error is %q, want it to name %q", err, want)
		}
	}
	if n := db.n.Load(); n != 3 {
		t.Errorf("the driver sent %d requests, want 3", n)
	}
}

// TestUpdate holds D243: an UPDATE reads the document, and then posts the
// partial document to POST /<index>/_update/<id> (recorded: "an update: the
// document exists" and "the partial document"). An UPDATE of a document that
// does not exist affects none, and is no error.
func TestUpdate(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "two columns", stmt: `UPDATE dbimp_wr SET n = 10, o = {"a": 1, "b": 2} WHERE _id = 'd1'`, rows: 1, requests: 2},
		{name: "an object that merges", stmt: `UPDATE dbimp_wr SET o = {"a": 9} WHERE _id = 'd1'`, rows: 1},
		{name: "the same values", stmt: `UPDATE dbimp_wr SET n = 10 WHERE _id = 'd1'`, rows: 1},
		{name: "keywords in lower case", stmt: "update dbimp_wr\nset n = 10\nwhere _id = 'd1';", rows: 1},
		{name: "an id with a space and a slash", stmt: `UPDATE dbimp_wr SET n = 8 WHERE _id = 'a b/c'`, rows: 1},
		{name: "arguments", stmt: `UPDATE dbimp_wr SET n = ? WHERE _id = @id`, args: []any{10, sql.Named("id", "d1")}, rows: 1},
		{name: "a document that does not exist", stmt: `UPDATE dbimp_wr SET n = 1 WHERE _id = 'nope'`, rows: 0, requests: 1},
		{name: "a document that another request deleted", stmt: `UPDATE dbimp_wr SET n = 2 WHERE _id = 'gone'`, rows: 0, requests: 2},
		{name: "an index that does not exist", stmt: `UPDATE dbimp_wr_none SET n = 1 WHERE _id = 'x'`, status: http.StatusNotFound, typ: "index_not_found_exception", requests: 1},
		{name: "a value that the mapping refuses", stmt: `UPDATE dbimp_wr SET n = 'abc' WHERE _id = 'm1'`, status: http.StatusBadRequest, typ: "document_parsing_exception", requests: 2},
		{name: "the id as a column", stmt: `UPDATE dbimp_wr SET _id = 'x' WHERE _id = 'd1'`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "a WHERE on another column", stmt: `UPDATE dbimp_wr SET n = 1 WHERE n = 2`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "a WHERE with the id and another column", stmt: `UPDATE dbimp_wr SET n = 1 WHERE _id = 'd1' AND n = 2`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "an id that is a number with a fraction", stmt: `UPDATE dbimp_wr SET n = 1 WHERE _id = 1.5`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "no WHERE", stmt: `UPDATE dbimp_wr SET n = 1`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "an expression", stmt: `UPDATE dbimp_wr SET n = n + 1 WHERE _id = 'd1'`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "an option that asks for no write", stmt: `UPDATE dbimp_wr SET n = 1 WHERE _id = 'd1'`, args: []any{elasticsearch.WithReadonly(true)}, err: dbimp.ErrInvalidValue, noRequests: true},
	})
}

// TestDelete holds D243: a DELETE is DELETE /<index>/_doc/<id>, which answers
// HTTP 404 with the result not_found for a document that does not exist
// (recorded: "a delete of a document that does not exist"). That affects none,
// and is no error. An index that does not exist is an error.
func TestDelete(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "one document", stmt: `DELETE FROM dbimp_wr WHERE _id = 'm2'`, rows: 1, requests: 1},
		{name: "keywords in lower case", stmt: "delete\nfrom dbimp_wr\nwhere _id = 'm2';", rows: 1},
		{name: "an id with a space and a slash", stmt: `DELETE FROM dbimp_wr WHERE _id = 'a b/c'`, rows: 1},
		{name: "arguments", stmt: `DELETE FROM dbimp_wr WHERE _id = ?`, args: []any{"m2"}, rows: 1},
		{name: "a document that does not exist", stmt: `DELETE FROM dbimp_wr WHERE _id = 'nope'`, rows: 0, requests: 1},
		{name: "an index that does not exist", stmt: `DELETE FROM dbimp_wr_none WHERE _id = 'x'`, status: http.StatusNotFound, typ: "index_not_found_exception", requests: 1},
		{name: "a WHERE on another column", stmt: `DELETE FROM dbimp_wr WHERE n = 1`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "a WHERE with the id and another column", stmt: `DELETE FROM dbimp_wr WHERE _id = 'a' AND n = 1`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "no WHERE", stmt: `DELETE FROM dbimp_wr`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "OR", stmt: `DELETE FROM dbimp_wr WHERE _id = 'a' OR _id = 'b'`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "a range", stmt: `DELETE FROM dbimp_wr WHERE _id > 'a'`, err: dbimp.ErrNotSupported, noRequests: true},
		{name: "an id that is empty", stmt: `DELETE FROM dbimp_wr WHERE _id = ''`, err: dbimp.ErrInvalidValue, noRequests: true},
		{name: "an option that asks for no write", stmt: `DELETE FROM dbimp_wr WHERE _id = 'd1'`, args: []any{elasticsearch.WithReadonly(true)}, err: dbimp.ErrInvalidValue, noRequests: true},
	})
}

// TestWriteResult holds D243: the result counts documents, and the id of the
// last insert is text, so it is no integer.
func TestWriteResult(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	db := openWrite(t, srv.URL, "")
	res, err := db.db.ExecContext(t.Context(), `INSERT INTO dbimp_wr (_id, n, s) VALUES ('d1', 1, 'q')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := res.LastInsertId(); !errors.Is(err, dbimp.ErrNotSupported) {
		t.Errorf("LastInsertId() = %v, want an error that wraps dbimp.ErrNotSupported", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		t.Errorf("RowsAffected() = %d, %v, want 1", n, err)
	}
}

// TestAnEndedContextSendsNoWrite holds hard rule 4: a statement with a context
// that ended sends no request, and its error wraps the error of the context.
func TestAnEndedContextSendsNoWrite(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	db := openWrite(t, srv.URL, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := db.db.ExecContext(ctx, `DELETE FROM dbimp_wr WHERE _id = 'm2'`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Exec = %v, want an error that wraps context.Canceled", err)
	}
	if n := db.n.Load(); n != 0 {
		t.Errorf("the driver sent %d requests, want 0", n)
	}
}
