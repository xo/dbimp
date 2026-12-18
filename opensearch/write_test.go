package opensearch_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/dbimptest"
	"github.com/xo/dbimp/opensearch"
)

// The write tests replay the exchanges that D243 recorded, in
// testdata/opensearch-write/. The script, requests.json, makes the index
// dbimp_wr with a mapping for the fields n, s, d, big and bin, and sends the
// requests that the driver sends for each statement. Each test sends a
// statement through the real driver to a fake server that answers with the
// recorded exchange that matches the method, the path, the query and the body
// of the request, and fails for a request that nothing matches, so the driver
// must send what the recording holds. The first exchange that matches answers,
// so a request that the script sent twice has one answer here.

const writeData = "../testdata/opensearch-write"

// writeReleases are the releases that D243 recorded.
var writeReleases = []string{"opensearch-3.9.0", "opensearch-3.10.1"}

// counted is a database on a server that counts the requests that it gets.
type counted struct {
	db *sql.DB
	n  atomic.Int64
}

// openCounted starts a counting proxy in front of the server at target, and
// returns a database on the proxy. query is the query of the DSN, with its ?,
// or empty.
func openCounted(t *testing.T, target, query string) *counted {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	c := &counted{}
	rp := httputil.NewSingleHostReverseProxy(u)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.n.Add(1)
		rp.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	db, err := sql.Open(opensearch.Name, "opensearch://"+strings.TrimPrefix(srv.URL, "http://")+query)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	c.db = db
	return c
}

// exec runs the statement and returns the number of rows that it affected.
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
	if _, err := res.LastInsertId(); !errors.Is(err, dbimp.ErrNotSupported) {
		t.Errorf("LastInsertId of %q gave %v, want dbimp.ErrNotSupported", statement, err)
	}
	return n, nil
}

// hasStatus holds that err is an *opensearch.Error with the HTTP status and
// the type.
func hasStatus(err error, status int, typ string) bool {
	e, ok := errors.AsType[*opensearch.Error](err)
	return ok && e.HTTPStatus == status && e.Type == typ
}

// writeCase is one statement, and what it must do.
type writeCase struct {
	name  string
	query string
	stmt  string
	args  []any
	rows  int64
	// err is the error that the statement must wrap. status and typ are the
	// HTTP status and the type of the *opensearch.Error that it must hold.
	// None is set for a statement that works.
	err    error
	status int
	typ    string
	// requests is the number of requests that the driver must send. Each case
	// sets it, because a refusal sends none.
	requests int64
}

func runWriteCases(t *testing.T, cases []writeCase) {
	t.Helper()
	for _, release := range writeReleases {
		srv := dbimptest.ReplayRelease(t, writeData, release, nil)
		for _, tt := range cases {
			t.Run(release+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				db := openCounted(t, srv.URL, tt.query)
				n, err := db.exec(t, tt.stmt, tt.args...)
				switch {
				case tt.err != nil:
					if !errors.Is(err, tt.err) {
						t.Fatalf("Exec(%q) = %d, %v, want an error that wraps %v", tt.stmt, n, err, tt.err)
					}
				case tt.status != 0:
					if !hasStatus(err, tt.status, tt.typ) {
						t.Fatalf("Exec(%q) = %d, %v, want an *Error of HTTP %d and %s", tt.stmt, n, err, tt.status, tt.typ)
					}
				case err != nil:
					t.Fatalf("Exec(%q): %v", tt.stmt, err)
				case n != tt.rows:
					t.Errorf("Exec(%q) affected %d rows, want %d", tt.stmt, n, tt.rows)
				}
				if got := db.n.Load(); got != tt.requests {
					t.Errorf("Exec(%q) sent %d requests, want %d", tt.stmt, got, tt.requests)
				}
			})
		}
	}
}

// TestReplayInsert holds D243 against the recorded requests of an INSERT: the
// guard of the index, a create for a row with an _id and a post for a row with
// none, the refresh on the last row only, and each refusal of the server.
func TestReplayInsert(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "an id", stmt: "INSERT INTO dbimp_wr (_id, n, s) VALUES ('1', 1, 'one')", rows: 1, requests: 2},
		{name: "an id that is taken", stmt: "INSERT INTO dbimp_wr (_id, n, s) VALUES ('1', 1, 'dup')", status: 409, typ: "version_conflict_engine_exception", requests: 2},
		{name: "an id with a space", stmt: "INSERT INTO dbimp_wr (_id, n) VALUES ('a b', 2)", rows: 1, requests: 2},
		{name: "an integer id", stmt: "INSERT INTO dbimp_wr (_id, n) VALUES (42, 42)", rows: 1, requests: 2},
		{name: "no id", stmt: "INSERT INTO dbimp_wr (n, s) VALUES (5, 'auto')", rows: 1, requests: 2},
		{name: "arguments", stmt: "INSERT INTO dbimp_wr (_id, n, s) VALUES (?, ?, ?)", args: []any{"1", int64(1), "one"}, rows: 1, requests: 2},
		{name: "named arguments", stmt: "INSERT INTO dbimp_wr (_id, n, s) VALUES (@id, @n, @s)", args: []any{sql.Named("id", "1"), sql.Named("n", 1), sql.Named("s", "one")}, rows: 1, requests: 2},
		{name: "three rows", stmt: "INSERT INTO dbimp_wr (_id, n) VALUES ('m1', 11), ('m2', 12), ('m3', 13)", rows: 3, requests: 4},
		{name: "a second row that fails", stmt: "INSERT INTO dbimp_wr (_id, n) VALUES ('p1', 21), ('1', 22), ('p3', 23)", status: 409, typ: "version_conflict_engine_exception", requests: 3},
		{name: "a document with no field", stmt: "INSERT INTO dbimp_wr (_id) VALUES ('empty')", rows: 1, requests: 2},
		{name: "a text in a long field", stmt: "INSERT INTO dbimp_wr (_id, n) VALUES ('bad', 'text')", status: 400, typ: "mapper_parsing_exception", requests: 2},
		{name: "an index that does not exist", stmt: "INSERT INTO nosuch (_id, n) VALUES ('1', 1)", status: 404, typ: "index_not_found_exception", requests: 1},
		{
			name: "every type",
			stmt: "INSERT INTO dbimp_wr (_id, s, b, f, o, l, d, big, dt, bin, tm, ts) VALUES ('t1', NULL, TRUE, 1.5, {\"a\": 1}, [1, 2], ?, 12345678901234567890, ?, ?, ?, ?)",
			args: []any{
				dbimp.Date{Year: 2026, Month: time.December, Day: 18},
				dbimp.LocalDateTime{Date: dbimp.Date{Year: 2026, Month: time.December, Day: 18}, Time: dbimp.LocalTime{Hour: 10, Minute: 30, Nanosecond: 250_000_000}},
				[]byte{0, 1, 2},
				dbimp.LocalTime{Hour: 10, Minute: 30},
				time.Date(2026, time.December, 18, 10, 30, 0, 250_000_000, time.UTC),
			},
			rows: 1, requests: 2,
		},
	})
}

// TestReplayUpdate holds D243 against the recorded requests of an UPDATE: a read
// first, and then a partial update, and no write for a document that is not
// there.
func TestReplayUpdate(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "a field", stmt: "UPDATE dbimp_wr SET s = 'b' WHERE _id = '1'", rows: 1, requests: 2},
		{name: "an argument", stmt: "UPDATE dbimp_wr SET s = ? WHERE _id = ?", args: []any{"b", "1"}, rows: 1, requests: 2},
		{name: "two fields and a NULL", stmt: "UPDATE dbimp_wr SET n = 10, s = NULL WHERE _id = '1'", rows: 1, requests: 2},
		{name: "a value that changes nothing", stmt: "UPDATE dbimp_wr SET s = 'same' WHERE _id = 'nm'", rows: 1, requests: 2},
		{name: "an object and an array", stmt: "UPDATE dbimp_wr SET o = {\"b\": 3, \"c\": 4}, l = [9] WHERE _id = 'mg'", rows: 1, requests: 2},
		{name: "a document that does not exist", stmt: "UPDATE dbimp_wr SET s = 'b' WHERE _id = 'nope'", rows: 0, requests: 1},
		{name: "an index that does not exist", stmt: "UPDATE nosuch SET s = 'b' WHERE _id = '1'", status: 404, typ: "index_not_found_exception", requests: 1},
		{name: "a text in a long field", stmt: "UPDATE dbimp_wr SET n = 'text' WHERE _id = '1'", status: 400, typ: "mapper_parsing_exception", requests: 2},
	})
}

// TestReplayDelete holds D243 against the recorded requests of a DELETE: one
// request, whose result says whether the document was there.
func TestReplayDelete(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "a document", stmt: "DELETE FROM dbimp_wr WHERE _id = 'del1'", rows: 1, requests: 1},
		{name: "an argument", stmt: "DELETE FROM dbimp_wr WHERE _id = ?", args: []any{"del1"}, rows: 1, requests: 1},
		{name: "a document that does not exist", stmt: "DELETE FROM dbimp_wr WHERE _id = 'nope'", rows: 0, requests: 1},
		{name: "an index that does not exist", stmt: "DELETE FROM nosuch2 WHERE _id = '1'", status: 404, typ: "index_not_found_exception", requests: 1},
	})
}

// TestReplayWriteRefusals holds D243 against each statement that the driver refuses
// before it sends a request.
func TestReplayWriteRefusals(t *testing.T) {
	t.Parallel()
	nan := dbimp.ErrInvalidValue
	runWriteCases(t, []writeCase{
		{name: "a WHERE on another column", stmt: "UPDATE dbimp_wr SET s = 'b' WHERE n = 1", err: dbimp.ErrNotSupported},
		{name: "a WHERE on the id and another column", stmt: "DELETE FROM dbimp_wr WHERE _id = '1' AND n = 1", err: dbimp.ErrNotSupported},
		{name: "a DELETE of a column named id", stmt: "DELETE FROM dbimp_wr WHERE id = '1'", err: dbimp.ErrNotSupported},
		{name: "an UPDATE of the id", stmt: "UPDATE dbimp_wr SET _id = 'x' WHERE _id = '1'", err: dbimp.ErrNotSupported},
		{name: "a name with a database", stmt: "INSERT INTO db.dbimp_wr (_id) VALUES ('1')", err: dbimp.ErrNotSupported},
		{name: "a table with a slash", stmt: "INSERT INTO \"a/b\" (_id) VALUES ('1')", err: dbimp.ErrInvalidValue},
		{name: "a table with a star", stmt: "DELETE FROM \"dbimp*\" WHERE _id = '1'", err: dbimp.ErrInvalidValue},
		{name: "a table with a comma", stmt: "DELETE FROM \"a,b\" WHERE _id = '1'", err: dbimp.ErrInvalidValue},
		{name: "a table of two dots", stmt: "DELETE FROM \"..\" WHERE _id = '1'", err: dbimp.ErrInvalidValue},
		{name: "an id that is a number with a fraction", stmt: "DELETE FROM dbimp_wr WHERE _id = 1.5", err: dbimp.ErrInvalidValue},
		{name: "an id that is NULL", stmt: "DELETE FROM dbimp_wr WHERE _id = NULL", err: dbimp.ErrInvalidValue},
		{name: "an empty id", stmt: "INSERT INTO dbimp_wr (_id) VALUES ('')", err: dbimp.ErrInvalidValue},
		{name: "an id of two dots", stmt: "UPDATE dbimp_wr SET s = 'b' WHERE _id = '..'", err: dbimp.ErrInvalidValue},
		{name: "a NaN", stmt: "INSERT INTO dbimp_wr (_id, f) VALUES ('1', ?)", args: []any{nanValue()}, err: nan},
		{name: "a second row that is no document", stmt: "INSERT INTO dbimp_wr (_id, f) VALUES ('1', 1), ('2', ?)", args: []any{nanValue()}, err: nan},
		{name: "no WHERE", stmt: "DELETE FROM dbimp_wr", err: dbimp.ErrNotSupported},
		{name: "an INSERT of a SELECT", stmt: "INSERT INTO dbimp_wr (_id) SELECT _id FROM dbimp_wr", err: dbimp.ErrNotSupported},
		{name: "WithReadonly", stmt: "DELETE FROM dbimp_wr WHERE _id = '1'", args: []any{opensearch.WithReadonly(true)}, err: dbimp.ErrInvalidValue},
		{name: "WithTimeout", stmt: "DELETE FROM dbimp_wr WHERE _id = '1'", args: []any{opensearch.WithTimeout(time.Second)}, err: dbimp.ErrNotSupported},
		{name: "WithDatabase", stmt: "DELETE FROM dbimp_wr WHERE _id = '1'", args: []any{opensearch.WithDatabase("x")}, err: dbimp.ErrNotSupported},
	})
}

// nanValue returns a float that JSON cannot write.
func nanValue() float64 {
	zero := 0.0
	return zero / zero
}

// TestWriteWithReadonlyFalseRuns holds that WithReadonly(false) does not stop a
// write.
func TestWriteWithReadonlyFalseRuns(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeReleases[0], nil)
	db := openCounted(t, srv.URL, "")
	if n, err := db.exec(t, "DELETE FROM dbimp_wr WHERE _id = 'del1'", opensearch.WithReadonly(false)); err != nil || n != 1 {
		t.Errorf("a DELETE with WithReadonly(false) gave %d, %v, want 1 row", n, err)
	}
}

// TestWriteContextEnded holds that a write sends no request with a context that
// ended.
func TestWriteContextEnded(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeReleases[0], nil)
	db := openCounted(t, srv.URL, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := db.db.ExecContext(ctx, "DELETE FROM dbimp_wr WHERE _id = 'del1'")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a DELETE with a context that ended gave %v, want context.Canceled", err)
	}
	if got := db.n.Load(); got != 0 {
		t.Errorf("a DELETE with a context that ended sent %d requests, want none", got)
	}
}

// TestWritePrepared holds that a prepared statement writes, with its arguments.
func TestWritePrepared(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeReleases[0], nil)
	db := openCounted(t, srv.URL, "")
	st, err := db.db.PrepareContext(t.Context(), "DELETE FROM dbimp_wr WHERE _id = ?")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	res, err := st.ExecContext(t.Context(), "del1")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		t.Errorf("RowsAffected = %d, %v, want 1", n, err)
	}
}

// TestWriteQueryOfAWrite holds that a statement of INSERT that goes through
// Query reaches the SQL plugin, which refuses it, as it did before D243. Only
// Exec writes.
func TestWriteQueryOfAWrite(t *testing.T) {
	t.Parallel()
	f := &fake{handle: func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		reply(w, http.StatusBadRequest, `{"error":{"reason":"Invalid SQL query","details":"Query must start with SELECT, DELETE, SHOW or DESCRIBE","type":"SQLFeatureNotSupportedException"},"status":400}`)
	}}
	db := f.open(t, "", "")
	rows, err := db.QueryContext(t.Context(), "INSERT INTO t (a) VALUES (1)")
	if err == nil {
		defer rows.Close()
		t.Errorf("Query of an INSERT gave rows, want the refusal of the server (%v)", rows.Err())
	}
	if !hasStatus(err, http.StatusBadRequest, "SQLFeatureNotSupportedException") {
		t.Errorf("Query of an INSERT gave %v, want the refusal of the server", err)
	}
	if got := len(f.requests()); got != 1 {
		t.Errorf("Query of an INSERT sent %d requests to the SQL plugin, want 1", got)
	}
}

// recorder is a fake server that keeps the requests that it gets, and answers
// each with handle.
type recorder struct {
	mu     sync.Mutex
	uris   []string
	bodies []string
	handle func(w http.ResponseWriter, r *http.Request)
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	rc.mu.Lock()
	rc.uris = append(rc.uris, r.Method+" "+r.RequestURI)
	rc.bodies = append(rc.bodies, string(b))
	rc.mu.Unlock()
	rc.handle(w, r)
}

func (rc *recorder) open(t *testing.T) *sql.DB {
	t.Helper()
	srv := httptest.NewServer(rc)
	t.Cleanup(srv.Close)
	db, err := sql.Open(opensearch.Name, "opensearch://"+strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// TestWriteEscapesTheNames holds that the driver escapes the id of a document
// and the name of an index in the path, so that an id with a slash, a question
// mark, a hash or a percent sign names one document (measured: the server
// reads %2F as a slash inside the id).
func TestWriteEscapesTheNames(t *testing.T) {
	t.Parallel()
	rc := &recorder{handle: func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			reply(w, http.StatusOK, `{"count":0}`)
		default:
			reply(w, http.StatusCreated, `{"result":"created"}`)
		}
	}}
	db := rc.open(t)
	if _, err := db.ExecContext(t.Context(), "INSERT INTO t (_id, n) VALUES ('a/b?c#d%e f', 1)"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /t/_count?terminate_after=1",
		"PUT /t/_create/a%2Fb%3Fc%23d%25e%20f?refresh=true",
	}
	if strings.Join(rc.uris, "\n") != strings.Join(want, "\n") {
		t.Errorf("the requests are\n%s\nwant\n%s", strings.Join(rc.uris, "\n"), strings.Join(want, "\n"))
	}
	if rc.bodies[1] != `{"n":1}` {
		t.Errorf("the body of the document is %s, want {\"n\":1} with no _id", rc.bodies[1])
	}
}

// TestWriteRaces holds that a document that another request deletes between
// the read of an UPDATE and its write is no error and no row, and that a
// DELETE that finds the document gone is no row either.
func TestWriteRaces(t *testing.T) {
	t.Parallel()
	rc := &recorder{handle: func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			reply(w, http.StatusOK, `{"found":true}`)
		case strings.Contains(r.URL.Path, "/_update/"):
			reply(w, http.StatusNotFound, `{"error":{"type":"document_missing_exception","reason":"[1]: document missing"},"status":404}`)
		default:
			reply(w, http.StatusNotFound, `{"result":"not_found"}`)
		}
	}}
	db := rc.open(t)
	for _, q := range []string{"UPDATE t SET a = 1 WHERE _id = '1'", "DELETE FROM t WHERE _id = '1'"} {
		res, err := db.ExecContext(t.Context(), q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 0 {
			t.Errorf("%s affected %d rows, %v, want none", q, n, err)
		}
	}
}

// TestWriteUnexpectedResult holds that an answer with a result that the driver
// does not know is an error, and not a row that it counted by mistake.
func TestWriteUnexpectedResult(t *testing.T) {
	t.Parallel()
	rc := &recorder{handle: func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			reply(w, http.StatusOK, `{"count":0}`)
			return
		}
		reply(w, http.StatusOK, `{"result":"updated"}`)
	}}
	db := rc.open(t)
	_, err := db.ExecContext(t.Context(), "INSERT INTO t (_id) VALUES ('1')")
	if !errors.Is(err, dbimp.ErrInvalidValue) {
		t.Errorf("an INSERT whose answer says updated gave %v, want dbimp.ErrInvalidValue", err)
	}
}
