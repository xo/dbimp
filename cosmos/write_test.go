package cosmos_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/cosmos"
	"github.com/xo/dbimp/dbimptest"
)

// The write tests replay the exchanges that D242 recorded on the emulator
// cosmos-EN20261123, in testdata/cosmos-write/. The script, requests.json,
// makes the database dbimp_wr with the containers w (the partition key /pk),
// nest (/a/b) and hier (two paths). Each test sends a statement through the
// real driver to a fake server that answers with the recorded exchange that
// matches the method, the path, the body and the headers of the request, and
// fails for a request that nothing matches, so the driver must send what the
// recording holds. The first exchange that matches answers, so a request that
// the script sent twice has one answer here.

const (
	writeData    = "../testdata/cosmos-write"
	writeRelease = "cosmos-EN20261123"
)

// writeHeaders are the headers of a request that a recorded exchange and a
// request of the driver must agree on.
var writeHeaders = []string{"X-Ms-Documentdb-Partitionkey", "If-Match", "Content-Type"}

// matchWrite matches a request of the driver with a recorded one by the
// method, the path, the body and the headers of a write.
func matchWrite(r *http.Request, body []byte, ex *dbimptest.Exchange) bool {
	for _, h := range writeHeaders {
		if r.Header.Get(h) != strings.Join(ex.Request.Header[h], ",") {
			return false
		}
	}
	return dbimptest.DefaultMatch(r, body, ex)
}

// writeCounted is a database on a fake server, with the number of requests
// that it sent.
type writeCounted struct {
	*counted
}

// openWrite returns a database on the container of the recorded database
// dbimp_wr, for the fake server at rawURL.
func openWrite(t *testing.T, rawURL, container, query string) *writeCounted {
	t.Helper()
	cfg, err := cosmos.ParseDSN(dsnFor(rawURL, "/dbimp_wr/"+container, query))
	if err != nil {
		t.Fatal(err)
	}
	c := &counted{}
	conn := cosmos.NewConnector(*cfg)
	conn.WrapTransport(func(rt http.RoundTripper) http.RoundTripper { return countTransport{next: rt, n: &c.n} })
	c.db = sql.OpenDB(conn)
	t.Cleanup(func() { c.db.Close() })
	return &writeCounted{c}
}

// exec runs the statement and returns the number of rows that it affected.
func (w *writeCounted) exec(t *testing.T, statement string, args ...any) (int64, error) {
	t.Helper()
	res, err := w.db.ExecContext(t.Context(), statement, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatal(err)
	}
	return n, nil
}

// isStatus reports whether err holds an *Error with the HTTP status and the
// substatus.
func isStatus(err error, status, sub int) bool {
	e, ok := errors.AsType[*cosmos.Error](err)
	return ok && e.HTTPStatus == status && e.SubStatus == sub
}

// writeCase is one statement, and what it must do.
type writeCase struct {
	name      string
	container string
	query     string
	stmt      string
	args      []any
	rows      int64
	// err is the error that the statement must wrap, and status is the HTTP
	// status of the *Error that it must hold. Neither is set for a statement
	// that works.
	err    error
	status int
	sub    int
	// requests is the number of requests that the driver must send, or 0 to
	// skip the check.
	requests int64
}

func runWriteCases(t *testing.T, cases []writeCase) {
	t.Helper()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			container := tt.container
			if container == "" {
				container = "w"
			}
			db := openWrite(t, srv.URL, container, tt.query)
			n, err := db.exec(t, tt.stmt, tt.args...)
			switch {
			case tt.err != nil:
				if !errors.Is(err, tt.err) {
					t.Fatalf("Exec(%q) = %d, %v, want an error that wraps %v", tt.stmt, n, err, tt.err)
				}
			case tt.status != 0:
				if !isStatus(err, tt.status, tt.sub) {
					t.Fatalf("Exec(%q) = %d, %v, want an *Error of HTTP %d.%d", tt.stmt, n, err, tt.status, tt.sub)
				}
			case err != nil:
				t.Fatalf("Exec(%q): %v", tt.stmt, err)
			case n != tt.rows:
				t.Errorf("Exec(%q) affected %d rows, want %d", tt.stmt, n, tt.rows)
			}
			if tt.requests != 0 && db.n.Load() != tt.requests {
				t.Errorf("Exec(%q) sent %d requests, want %d", tt.stmt, db.n.Load(), tt.requests)
			}
		})
	}
}

// TestInsert holds D242: an INSERT is a create of a document, POST .../docs,
// with the partition key in the header (recorded: "an insert of a document").
// The driver reads the container once for the path of its key (recorded: "the
// container w"), unless an option or the DSN names the key.
func TestInsert(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "one document", stmt: `INSERT INTO w (id, pk, n, s) VALUES ('d1', 'a', 1, 'q')`, rows: 1, requests: 2},
		{name: "keywords in lower case and a comment", stmt: "-- c\ninsert into w (id, pk, n, s) values ('d1', 'a', 1, 'q');", rows: 1},
		{name: "a number as the key", stmt: `INSERT INTO w (id, pk) VALUES ('k5', 5)`, rows: 1},
		{name: "a bool as the key", stmt: `INSERT INTO w (id, pk) VALUES ('kt', true)`, rows: 1},
		{name: "NULL as the key", stmt: `INSERT INTO w (id, pk) VALUES ('kn', NULL)`, rows: 1},
		{
			name: "numbers as they are written, and a JSON object",
			stmt: `INSERT INTO w (id, pk, n, f, o) VALUES ('big', 'a', 12345678901234567890, 1.50, {"w": [1, {"y": null}]})`,
			rows: 1,
		},
		{name: "ids with a space and a letter outside ASCII", stmt: `INSERT INTO w (id, pk, n) VALUES ('a b', 'a', 1), ('été', 'a', 1)`, rows: 2},
		{name: "two rows", stmt: `INSERT INTO w (id, pk, n) VALUES ('m1', 'a', 1), ('m2', 'a', 2)`, rows: 2, requests: 3},
		{name: "arguments", stmt: `INSERT INTO w (id, pk) VALUES (?, @pk)`, args: []any{"k5", sql.Named("pk", 5)}, rows: 1},
		{name: "the key of the DSN", query: "partitionkey=a", stmt: `INSERT INTO w (id, pk, n, s) VALUES ('d1', 'a', 1, 'q')`, rows: 1, requests: 1},
		{
			name: "the key of an option reads no container", container: "nest",
			stmt: `INSERT INTO nest (id, a) VALUES ('n1', {"b": "k"})`, args: []any{cosmos.WithPartitionKey("k")}, rows: 1, requests: 1,
		},
		{name: "a nested key path needs an option", container: "nest", stmt: `INSERT INTO nest (id, a) VALUES ('n1', {"b": "k"})`, err: dbimp.ErrNotSupported},
		{name: "a hierarchical key", container: "hier", stmt: `INSERT INTO hier (id) VALUES ('h1')`, err: dbimp.ErrNotSupported},
		{name: "an id that exists", stmt: `INSERT INTO w (id, pk, n) VALUES ('d1', 'a', 2)`, status: http.StatusConflict},
		{
			name: "a key that the document does not hold", stmt: `INSERT INTO w (id, pk) VALUES ('d2', 'a')`,
			args: []any{cosmos.WithPartitionKey("zzz")}, status: http.StatusBadRequest, sub: 1001,
		},
		{name: "a container that does not exist", stmt: `INSERT INTO nope (id, pk) VALUES ('z', 'a')`, status: http.StatusNotFound},
		{
			name: "a container that does not exist and a key", stmt: `INSERT INTO nope (id, pk) VALUES ('z', 'a')`,
			args: []any{cosmos.WithPartitionKey("a")}, status: http.StatusNotFound, sub: 1003,
		},
		{name: "a statement with no id", stmt: `INSERT INTO w (pk, n) VALUES ('a', 1)`, err: dbimp.ErrInvalidValue},
		{name: "an id that is a number", stmt: `INSERT INTO w (id, pk) VALUES (5, 'a')`, err: dbimp.ErrInvalidValue},
		{name: "an empty id", stmt: `INSERT INTO w (id, pk) VALUES ('', 'a')`, err: dbimp.ErrInvalidValue},
		{name: "an id with a slash", stmt: `INSERT INTO w (id, pk) VALUES ('a/b', 'a')`, err: dbimp.ErrInvalidValue},
		{name: "a statement with no key", stmt: `INSERT INTO w (id, n) VALUES ('d3', 1)`, err: dbimp.ErrInvalidValue},
		{name: "a key that is an object", stmt: `INSERT INTO w (id, pk) VALUES ('d3', {"a": 1})`, err: dbimp.ErrInvalidValue},
		{name: "no column list", stmt: `INSERT INTO w VALUES ('d1', 'a')`, err: dbimp.ErrNotSupported},
		{name: "a statement that returns", stmt: `INSERT INTO w (id, pk) VALUES ('d1', 'a') RETURNING id`, err: dbimp.ErrNotSupported},
		{name: "an argument that is missing", stmt: `INSERT INTO w (id, pk) VALUES (?, 'a')`, err: dbimp.ErrArguments},
		{name: "an option that asks for no write", stmt: `INSERT INTO w (id, pk) VALUES ('d1', 'a')`, args: []any{cosmos.WithReadonly(true)}, err: dbimp.ErrInvalidValue},
	})
}

// TestInsertStopsAtTheFirstFailure holds D242: the rows of an INSERT are not
// one transaction, so the first row that fails stops the statement, the error
// says which row failed, and the rows before it stay written.
func TestInsertStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	db := openWrite(t, srv.URL, "w", "")
	_, err := db.exec(t, `INSERT INTO w (id, pk, n) VALUES ('m1', 'a', 1), ('d1', 'a', 2), ('m2', 'a', 2)`)
	if !isStatus(err, http.StatusConflict, 0) {
		t.Fatalf("Exec = %v, want an *Error of HTTP 409", err)
	}
	for _, want := range []string{"row 2 of 3", "1 rows that stay written"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error is %q, want it to name %q", err, want)
		}
	}
	// The container, the first row and the second row. The third row is not sent.
	if n := db.n.Load(); n != 3 {
		t.Errorf("the driver sent %d requests, want 3", n)
	}
}

// TestUpdate holds D242: an UPDATE is a PATCH of the document, with one set
// operation for each column, and the partition key in the header (recorded:
// "a patch of a document"). An UPDATE of a document that does not exist
// affects no row, and is no error.
func TestUpdate(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{
			name: "a key in the WHERE",
			stmt: `UPDATE w SET n = 7, s = NULL, obj = {"q": [1, 2]}, new = 'v' WHERE id = 'd1' AND pk = 'a'`, rows: 1, requests: 2,
		},
		{
			name: "the key in front of the id", stmt: `UPDATE w SET n = 7, s = NULL, obj = {"q": [1, 2]}, new = 'v' WHERE pk = 'a' AND id = 'd1'`, rows: 1,
		},
		{
			name: "a key of an option reads no container", stmt: `UPDATE w SET n = 7, s = NULL, obj = {"q": [1, 2]}, new = 'v' WHERE id = 'd1'`,
			args: []any{cosmos.WithPartitionKey("a")}, rows: 1, requests: 1,
		},
		{
			name: "a key of an option and the same key in the WHERE", stmt: `UPDATE w SET n = 7, s = NULL, obj = {"q": [1, 2]}, new = 'v' WHERE id = 'd1' AND pk = 'a'`,
			args: []any{cosmos.WithPartitionKey("a")}, rows: 1,
		},
		{
			name: "a key of an option and another key in the WHERE", stmt: `UPDATE w SET n = 7 WHERE id = 'd1' AND pk = 'a'`,
			args: []any{cosmos.WithPartitionKey("b")}, err: dbimp.ErrInvalidValue,
		},
		{name: "the key of the DSN", query: "partitionkey=a", stmt: `UPDATE w SET n = 1 WHERE id = 'nope' AND pk = 'a'`, rows: 0, requests: 3},
		{name: "a document that does not exist", stmt: `UPDATE w SET n = 1 WHERE id = 'nope' AND pk = 'a'`, rows: 0, requests: 3},
		{name: "a key that the document does not have", stmt: `UPDATE w SET n = 1 WHERE id = 'd1' AND pk = 'zzz'`, rows: 0},
		{name: "an id with a space", stmt: `UPDATE w SET n = 2 WHERE id = 'a b' AND pk = 'a'`, rows: 1},
		{name: "a number as the key", stmt: `UPDATE w SET v = 'five' WHERE id = 'k5' AND pk = 5`, rows: 1},
		{
			name: "a nested key path and an option", container: "nest", stmt: `UPDATE nest SET v = 1 WHERE id = 'n1'`,
			args: []any{cosmos.WithPartitionKey("k")}, rows: 1,
		},
		{name: "a name with a space", stmt: `UPDATE w SET "a b" = 1 WHERE id = 'd1' AND pk = 'a'`, rows: 1},
		{
			name: "a container that does not exist", container: "nope", stmt: `UPDATE nope SET n = 1 WHERE id = 'z'`,
			args: []any{cosmos.WithPartitionKey("a")}, status: http.StatusNotFound, sub: 1003,
		},
		{name: "the partition key as a column", stmt: `UPDATE w SET pk = 'c' WHERE id = 'd1' AND pk = 'a'`, err: dbimp.ErrNotSupported},
		{
			name: "the partition key as a column, with an option", stmt: `UPDATE w SET pk = 'c' WHERE id = 'd1'`,
			args: []any{cosmos.WithPartitionKey("a")}, status: http.StatusBadRequest,
		},
		{name: "the id as a column", stmt: `UPDATE w SET id = 'd9' WHERE id = 'd1' AND pk = 'a'`, err: dbimp.ErrNotSupported},
		{name: "a WHERE with no id", stmt: `UPDATE w SET n = 1 WHERE pk = 'a'`, err: dbimp.ErrNotSupported},
		{name: "a WHERE with another column", stmt: `UPDATE w SET n = 1 WHERE id = 'd1' AND n = 1`, err: dbimp.ErrNotSupported},
		{name: "an id that is a number", stmt: `UPDATE w SET n = 1 WHERE id = 5 AND pk = 'a'`, err: dbimp.ErrInvalidValue},
		{name: "no WHERE", stmt: `UPDATE w SET n = 1`, err: dbimp.ErrNotSupported},
		{name: "an expression", stmt: `UPDATE w SET n = n + 1 WHERE id = 'd1' AND pk = 'a'`, err: dbimp.ErrNotSupported},
		{name: "a hierarchical key", container: "hier", stmt: `UPDATE hier SET n = 1 WHERE id = 'h1' AND tenant = 'a'`, err: dbimp.ErrNotSupported},
	})
}

// TestUpdateReplaces holds D242: an UPDATE of more columns than a PATCH holds,
// which is 10 (recorded: "a patch of 11 operations"), and an UPDATE of a name
// with a slash or a tilde, which the emulator reads as it is where a JSON
// pointer escapes it (recorded: "a patch with a name that holds a slash and a
// tilde"), read the document and replace it with the etag that they read
// (recorded: "a replace of r1"). A write between the two requests fails the
// statement with HTTP 412 (recorded: "a replace of r3").
func TestUpdateReplaces(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{
			name: "11 columns",
			stmt: `UPDATE w SET n = 100, c1 = 1, c2 = 2, c3 = 3, c4 = 4, c5 = 5, c6 = 6, c7 = 7, c8 = 8, c9 = 9, c10 = 10 WHERE id = 'r1' AND pk = 'a'`,
			rows: 1, requests: 3,
		},
		{name: "a name with a slash", stmt: `UPDATE w SET "k/v" = 1 WHERE id = 'r2' AND pk = 'a'`, rows: 1},
		{name: "a document that was written to in between", stmt: `UPDATE w SET n = 5, "k/v" = 1 WHERE id = 'r3' AND pk = 'a'`, status: http.StatusPreconditionFailed},
		{name: "a document that does not exist", stmt: `UPDATE w SET "k/v" = 1 WHERE id = 'nope' AND pk = 'a'`, rows: 0},
	})
}

// TestDelete holds D242: a DELETE is DELETE .../docs/<id>, with the partition
// key in the header, which answers HTTP 204 (recorded: "a delete of a
// document"). A document that does not exist affects no row, and is no error.
func TestDelete(t *testing.T) {
	t.Parallel()
	runWriteCases(t, []writeCase{
		{name: "a key in the WHERE", stmt: `DELETE FROM w WHERE id = 'm1' AND pk = 'a'`, rows: 1, requests: 2},
		{name: "keywords in lower case", stmt: "delete\nfrom w\nwhere pk = 'a' and id = 'm1';", rows: 1},
		{name: "a key of an option reads no container", stmt: `DELETE FROM w WHERE id = 'm1'`, args: []any{cosmos.WithPartitionKey("a")}, rows: 1, requests: 1},
		{name: "a key of an option and the same key in the WHERE", stmt: `DELETE FROM w WHERE id = 'm1' AND pk = 'a'`, args: []any{cosmos.WithPartitionKey("a")}, rows: 1},
		{name: "a key of an option and another key in the WHERE", stmt: `DELETE FROM w WHERE id = 'm1' AND pk = 'a'`, args: []any{cosmos.WithPartitionKey("b")}, err: dbimp.ErrInvalidValue},
		{name: "a document that does not exist", stmt: `DELETE FROM w WHERE id = 'm2' AND pk = 'zzz'`, rows: 0, requests: 3},
		{name: "an id with a space", stmt: `DELETE FROM w WHERE id = 'a b' AND pk = 'a'`, rows: 1},
		{name: "an id with a letter outside ASCII", stmt: `DELETE FROM w WHERE id = 'été' AND pk = 'a'`, rows: 1},
		{name: "NULL as the key", stmt: `DELETE FROM w WHERE id = 'kn' AND pk = NULL`, rows: 1},
		{name: "a nested key path and an option", container: "nest", stmt: `DELETE FROM nest WHERE id = 'n1'`, args: []any{cosmos.WithPartitionKey("k")}, rows: 1},
		{name: "arguments", stmt: `DELETE FROM w WHERE id = ? AND pk = @pk`, args: []any{"m1", sql.Named("pk", "a")}, rows: 1},
		{
			name: "a container that does not exist", container: "nope", stmt: `DELETE FROM nope WHERE id = 'z'`,
			args: []any{cosmos.WithPartitionKey("a")}, status: http.StatusNotFound, sub: 1003,
		},
		{name: "a container that does not exist and no key", container: "nope", stmt: `DELETE FROM nope WHERE id = 'z' AND pk = 'a'`, status: http.StatusNotFound},
		{name: "a WHERE with no id", stmt: `DELETE FROM w WHERE pk = 'a'`, err: dbimp.ErrNotSupported},
		{name: "a WHERE with another column", stmt: `DELETE FROM w WHERE id = 'd1' AND n = 1`, err: dbimp.ErrNotSupported},
		{name: "an id that is a number", stmt: `DELETE FROM w WHERE id = 5`, err: dbimp.ErrInvalidValue},
		{name: "no WHERE", stmt: `DELETE FROM w`, err: dbimp.ErrNotSupported},
		{name: "OR", stmt: `DELETE FROM w WHERE id = 'a' OR id = 'b'`, err: dbimp.ErrNotSupported},
		{name: "a range", stmt: `DELETE FROM w WHERE id > 'a'`, err: dbimp.ErrNotSupported},
	})
}

// TestTheTableNamesTheContainer holds D242: the table of the statement is the
// container, in place of the container of the DSN, and the name before its dot
// is the database.
func TestTheTableNamesTheContainer(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	for _, tt := range []struct {
		name, dsnContainer, stmt string
	}{
		{"the container of the statement", "other", `DELETE FROM w WHERE id = 'm1' AND pk = 'a'`},
		{"a database and a container", "other", `DELETE FROM dbimp_wr.w WHERE id = 'm1' AND pk = 'a'`},
		{"names in quotes", "other", "DELETE FROM `dbimp_wr`.\"w\" WHERE id = 'm1' AND pk = 'a'"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := openWrite(t, srv.URL, tt.dsnContainer, "")
			if n, err := db.exec(t, tt.stmt); err != nil || n != 1 {
				t.Errorf("Exec(%q) = %d, %v, want 1 row", tt.stmt, n, err)
			}
		})
	}
}

// TestExecWritesOnlyThree holds D190 and D242: Exec runs INSERT, UPDATE and
// DELETE, and every other statement fails with dbimp.ErrNotSupported and
// sends nothing. A statement of the three that is outside the grammar fails
// with dbimp.ErrNotSupported or dbimp.ErrInvalidValue, and sends nothing.
func TestExecWritesOnlyThree(t *testing.T) {
	t.Parallel()
	// The server is not started, so a request will fail with another error.
	db, err := sql.Open(cosmos.Name, "cosmos://x:"+escapedKey+"@127.0.0.1:1/db/c?tls=false&partitionkey=a")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tt := range []struct {
		stmt string
		want error
	}{
		{"SELECT 1", dbimp.ErrNotSupported},
		{"SELECT * FROM c", dbimp.ErrNotSupported},
		{"UPSERT INTO c (id) VALUES ('a')", dbimp.ErrNotSupported},
		{"CREATE TABLE c (id TEXT)", dbimp.ErrNotSupported},
		{"DROP TABLE c", dbimp.ErrNotSupported},
		{"", dbimp.ErrNotSupported},
		{"INSERT INTO c VALUES (1)", dbimp.ErrNotSupported},
		{"UPDATE c SET c.n = 1", dbimp.ErrInvalidValue},
		{"UPDATE c SET n = 1", dbimp.ErrNotSupported},
		{"DELETE FROM c", dbimp.ErrNotSupported},
		{"DELETE FROM c WHERE id = 'a'; DELETE FROM c WHERE id = 'b'", dbimp.ErrInvalidValue},
		{"INSERT INTO c (id) VALUES ('a", dbimp.ErrUnterminated},
		{"INSERT INTO c (id, n) VALUES ('a')", dbimp.ErrColumnCount},
	} {
		if _, err := db.ExecContext(t.Context(), tt.stmt); !errors.Is(err, tt.want) {
			t.Errorf("Exec(%q) = %v, want %v", tt.stmt, err, tt.want)
		}
		func() {
			stmt, err := db.PrepareContext(t.Context(), tt.stmt)
			if err != nil {
				t.Fatal(err)
			}
			defer stmt.Close()
			if _, err := stmt.ExecContext(t.Context()); !errors.Is(err, tt.want) {
				t.Errorf("Exec of the prepared %q = %v, want %v", tt.stmt, err, tt.want)
			}
		}()
	}
}

// TestLastInsertId holds D8 and D242: the id of a document is text, so
// LastInsertId fails with dbimp.ErrNotSupported, and RowsAffected counts the
// documents.
func TestLastInsertId(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	db := openWrite(t, srv.URL, "w", "")
	res, err := db.db.ExecContext(t.Context(), `INSERT INTO w (id, pk, n) VALUES ('m1', 'a', 1), ('m2', 'a', 2)`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := res.LastInsertId(); !errors.Is(err, dbimp.ErrNotSupported) {
		t.Errorf("LastInsertId = %v, want %v", err, dbimp.ErrNotSupported)
	}
	if n, err := res.RowsAffected(); err != nil || n != 2 {
		t.Errorf("RowsAffected = %d, %v, want 2", n, err)
	}
}

// TestWriteInAPreparedStatement holds that a prepared statement writes, with
// its arguments, each time that it runs.
func TestWriteInAPreparedStatement(t *testing.T) {
	t.Parallel()
	srv := dbimptest.ReplayRelease(t, writeData, writeRelease, matchWrite)
	db := openWrite(t, srv.URL, "w", "")
	stmt, err := db.db.PrepareContext(t.Context(), `DELETE FROM w WHERE id = ? AND pk = ?`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	for range 2 {
		res, err := stmt.ExecContext(t.Context(), "m1", "a")
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			t.Errorf("RowsAffected = %d, want 1", n)
		}
	}
}

// TestNoTransactionForAWrite holds D20 and D242: a transaction is an error,
// so a write never runs inside one.
func TestNoTransactionForAWrite(t *testing.T) {
	t.Parallel()
	db, err := sql.Open(cosmos.Name, "cosmos://x:"+escapedKey+"@127.0.0.1:1/db/c?tls=false")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.BeginTx(t.Context(), nil); !errors.Is(err, dbimp.ErrNotSupported) {
		t.Errorf("BeginTx = %v, want %v", err, dbimp.ErrNotSupported)
	}
}

// seen is one request that a fake server got.
type seen struct {
	method, path string
	header       http.Header
	body         string
}

// writeFake is a fake server that records its requests and answers each by the
// function that the test gives.
type writeFake struct {
	mu   sync.Mutex
	got  []seen
	send func(n int, s seen) (int, string)
}

func (f *writeFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	s := seen{method: r.Method, path: r.URL.EscapedPath(), header: r.Header.Clone(), body: string(b)}
	f.got = append(f.got, s)
	n := len(f.got)
	f.mu.Unlock()
	status, body := f.send(n, s)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (f *writeFake) requests() []seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seen(nil), f.got...)
}

// TestAnArgumentIsOnlyAValue holds that a value that holds SQL stays a value:
// it reaches the server as a JSON string inside the document, and it changes
// no path, no header and no other part of the request. The same holds for a
// value inside a string literal of the statement.
func TestAnArgumentIsOnlyAValue(t *testing.T) {
	t.Parallel()
	const hostile = "q'); DELETE FROM w WHERE id = 'd1' --\"\\/{}"
	f := &writeFake{send: func(int, seen) (int, string) { return http.StatusCreated, "{}" }}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	db := openWrite(t, srv.URL, "w", "partitionkey=a")
	if _, err := db.exec(t, `INSERT INTO w (id, pk, s, t) VALUES (?, 'a', ?, '); DROP --')`, "d1", hostile); err != nil {
		t.Fatal(err)
	}
	if _, err := db.exec(t, `UPDATE w SET s = @s WHERE id = @id`, sql.Named("s", hostile), sql.Named("id", "d1")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.exec(t, `DELETE FROM w WHERE id = ?`, hostile); err == nil {
		t.Error("a delete of an id with a slash worked, want an error")
	}
	got := f.requests()
	if len(got) != 2 {
		t.Fatalf("the server got %d requests, want 2: %v", len(got), got)
	}
	wantInsert := `{"id":"d1","pk":"a","s":"q'); DELETE FROM w WHERE id = 'd1' --\"\\/{}","t":"); DROP --"}`
	if got[0].method != http.MethodPost || got[0].path != "/dbs/dbimp_wr/colls/w/docs" || got[0].body != wantInsert {
		t.Errorf("the insert is %s %s %s, want POST of %s", got[0].method, got[0].path, got[0].body, wantInsert)
	}
	wantPatch := `{"operations":[{"op":"set","path":"/s","value":"q'); DELETE FROM w WHERE id = 'd1' --\"\\/{}"}]}`
	if got[1].method != http.MethodPatch || got[1].path != "/dbs/dbimp_wr/colls/w/docs/d1" || got[1].body != wantPatch {
		t.Errorf("the update is %s %s %s, want PATCH of %s", got[1].method, got[1].path, got[1].body, wantPatch)
	}
}

// TestThePartitionKeyIsTheID holds that each statement finds the key of a
// container whose partition key is /id in the id that it names, so a caller
// gives no key besides (W62).
func TestThePartitionKeyIsTheID(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		stmt, method, path string
		err                error
	}{
		{`INSERT INTO w (id, n) VALUES ('d1', 1)`, http.MethodPost, "/dbs/dbimp_wr/colls/w/docs", nil},
		{`UPDATE w SET n = 2 WHERE id = 'd1'`, http.MethodPatch, "/dbs/dbimp_wr/colls/w/docs/d1", nil},
		{`UPDATE w SET "a/b" = 2 WHERE id = 'd1'`, http.MethodPut, "/dbs/dbimp_wr/colls/w/docs/d1", nil},
		{`DELETE FROM w WHERE id = 'd1'`, http.MethodDelete, "/dbs/dbimp_wr/colls/w/docs/d1", nil},
		{`UPDATE w SET id = 'd2' WHERE id = 'd1'`, "", "", dbimp.ErrNotSupported},
		{`DELETE FROM w WHERE id = 'd1' AND n = 1`, "", "", dbimp.ErrNotSupported},
	} {
		t.Run(tt.stmt, func(t *testing.T) {
			t.Parallel()
			f := &writeFake{send: func(int, seen) (int, string) {
				return http.StatusOK, `{"id":"w","partitionKey":{"paths":["/id"],"kind":"Hash"}}`
			}}
			srv := httptest.NewServer(f)
			t.Cleanup(srv.Close)
			n, err := openWrite(t, srv.URL, "w", "").exec(t, tt.stmt)
			got := f.requests()
			if tt.err != nil {
				if !errors.Is(err, tt.err) || len(got) != 1 {
					t.Fatalf("the statement gives %v after %d requests, want %v after the read of the container", err, len(got), tt.err)
				}
				return
			}
			if err != nil || n != 1 {
				t.Fatalf("the statement gives %d rows and %v, want 1 row", n, err)
			}
			last := got[len(got)-1]
			if last.method != tt.method || last.path != tt.path || last.header.Get("X-Ms-Documentdb-Partitionkey") != `["d1"]` {
				t.Errorf("the write is %s %s with the key %s, want %s %s with the key [\"d1\"]", last.method, last.path, last.header.Get("X-Ms-Documentdb-Partitionkey"), tt.method, tt.path)
			}
		})
	}
}

// TestADocumentIsWrittenInTheOrderOfTheStatement holds that the keys of a
// document keep the order of the columns, and that a value of each type has the
// JSON form that D190 gives it.
func TestADocumentIsWrittenInTheOrderOfTheStatement(t *testing.T) {
	t.Parallel()
	f := &writeFake{send: func(int, seen) (int, string) { return http.StatusCreated, "{}" }}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	db := openWrite(t, srv.URL, "w", "partitionkey=a")
	if _, err := db.exec(t, `INSERT INTO w (zeta, id, alpha, pk, b, f, d, o, a) VALUES (1, 'd1', 'two', 'a', true, 1.5, 12345678901234567890123, {"k": 1.50}, [1, "x"])`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.exec(t, `INSERT INTO w (id, pk, bin, n) VALUES ('d2', 'a', ?, ?)`, []byte("hi"), nil); err != nil {
		t.Fatal(err)
	}
	got := f.requests()
	if len(got) != 2 {
		t.Fatalf("the server got %d requests, want 2", len(got))
	}
	want := []string{
		`{"zeta":1,"id":"d1","alpha":"two","pk":"a","b":true,"f":1.5,"d":12345678901234567890123,"o":{"k":1.50},"a":[1,"x"]}`,
		`{"id":"d2","pk":"a","bin":"aGk=","n":null}`,
	}
	for i := range want {
		if got[i].body != want[i] {
			t.Errorf("the body %d is %s, want %s", i, got[i].body, want[i])
		}
	}
}

// TestTheETagOfAReplace holds that a replace sends the etag that the read
// gave, drops the system attributes, keeps the order of the others and puts
// a new column at the end.
func TestTheETagOfAReplace(t *testing.T) {
	t.Parallel()
	f := &writeFake{send: func(_ int, s seen) (int, string) {
		if s.method == http.MethodGet && strings.HasSuffix(s.path, "/colls/w") {
			return http.StatusOK, `{"partitionKey":{"paths":["/pk"],"kind":"Hash"}}`
		}
		if s.method == http.MethodGet {
			return http.StatusOK, `{"id":"d1","pk":"a","z":1,"keep":{"a":[1,2]},"_rid":"r","_self":"s","_etag":"e","_attachments":"a/","_ts":1,"n":1}`
		}
		return http.StatusOK, "{}"
	}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/docs/") {
			w.Header().Set("ETag", `"tag-1"`)
		}
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	db := openWrite(t, srv.URL, "w", "")
	if n, err := db.exec(t, `UPDATE w SET n = 2, "a/b" = 3, new = NULL WHERE id = 'd1' AND pk = 'a'`); err != nil || n != 1 {
		t.Fatalf("Exec = %d, %v, want 1 row", n, err)
	}
	got := f.requests()
	put := got[len(got)-1]
	if put.method != http.MethodPut || put.header.Get("If-Match") != `"tag-1"` || put.header.Get("X-Ms-Documentdb-Partitionkey") != `["a"]` {
		t.Errorf("the last request is %s with the headers %v, want PUT with the etag and the key", put.method, put.header)
	}
	if want := `{"id":"d1","pk":"a","z":1,"keep":{"a":[1,2]},"n":2,"a/b":3,"new":null}`; put.body != want {
		t.Errorf("the body is %s, want %s", put.body, want)
	}
}

// TestAWriteStopsWhenTheContextEnds holds hard rule 4: a write that has no
// request to send fails with the error of the context, and a write that sent
// part of its rows stops at the next row.
func TestAWriteStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	f := &writeFake{send: func(int, seen) (int, string) {
		cancel()
		return http.StatusCreated, "{}"
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	db := openWrite(t, srv.URL, "w", "partitionkey=a")
	_, err := db.db.ExecContext(ctx, `INSERT INTO w (id, pk) VALUES ('a', 'a'), ('b', 'a'), ('c', 'a')`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Exec = %v, want %v", err, context.Canceled)
	}
	if got := len(f.requests()); got != 1 {
		t.Errorf("the server got %d requests, want 1", got)
	}
	if _, err := db.db.ExecContext(ctx, `DELETE FROM w WHERE id = 'a'`); !errors.Is(err, context.Canceled) {
		t.Errorf("Exec with a context that ended = %v, want %v", err, context.Canceled)
	}
}

// TestTheRequestsOfAWriteAreSigned holds that each request of a
// write carries the headers that the master key signs, and goes to the host of
// the DSN only.
func TestTheRequestsOfAWriteAreSigned(t *testing.T) {
	t.Parallel()
	f := &writeFake{send: func(int, seen) (int, string) { return http.StatusNoContent, "" }}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	db := openWrite(t, srv.URL, "w", "partitionkey=a")
	if _, err := db.exec(t, `DELETE FROM w WHERE id = 'd 1'`); err != nil {
		t.Fatal(err)
	}
	got := f.requests()
	if len(got) != 1 {
		t.Fatalf("the server got %d requests, want 1", len(got))
	}
	h := got[0].header
	if got[0].path != "/dbs/dbimp_wr/colls/w/docs/d%201" {
		t.Errorf("the path is %s, want the id escaped", got[0].path)
	}
	for _, name := range []string{"Authorization", "X-Ms-Date", "X-Ms-Version"} {
		if h.Get(name) == "" {
			t.Errorf("the request has no header %s", name)
		}
	}
	if v := h.Get("X-Ms-Version"); v != "2018-12-31" {
		t.Errorf("X-Ms-Version is %q, want 2018-12-31", v)
	}
}
