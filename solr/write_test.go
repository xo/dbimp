package solr_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/dbimptest"
	"github.com/xo/dbimp/solr"
)

// The write tests replay the exchanges that D243 recorded on four releases, in
// testdata/solr-write/. The script, requests.json, makes the collections
// dbimp_wr and dbimp_lossy. Each test sends a statement through the real
// driver to a fake server that answers with the recorded exchange that matches
// the method, the path, the query and the body of the request, and fails for a
// request that nothing matches, so the driver must send what the recording
// holds. The first exchange that matches answers, so a request that the script
// sent twice has one answer here.

const writeData = "../testdata/solr-write"

// writeReleases are the releases that D243 recorded.
var writeReleases = []string{"solr-9.9.0", "solr-9.10.1", "solr-10.0.0", "solr-10.1.0"}

// sent is the list of the requests that the fake server matched, each as the
// method, the target and the body.
type sent struct {
	mu   sync.Mutex
	reqs []string
}

// match matches a request as dbimptest.DefaultMatch does, except that the
// order of the fields of the query does not count, and keeps it. The script
// writes the query of the luke handler in one order, and the driver writes it
// sorted.
func (s *sent) match(r *http.Request, body []byte, ex *dbimptest.Exchange) bool {
	got, gerr := url.ParseQuery(r.URL.RawQuery)
	want, werr := url.ParseQuery(ex.Request.Query)
	if gerr != nil || werr != nil || !maps.EqualFunc(got, want, slices.Equal) {
		return false
	}
	same := r.Clone(r.Context())
	same.URL.RawQuery = ex.Request.Query
	if !dbimptest.DefaultMatch(same, body, ex) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, r.Method+" "+r.URL.RequestURI()+" "+string(body))
	return true
}

// list returns the requests.
func (s *sent) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.reqs)
}

// reset forgets the requests.
func (s *sent) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = nil
}

// writeEnv is what a test of a write runs on: a database on the recordings of
// one release, and the requests that its fake server matched.
type writeEnv struct {
	t       *testing.T
	release string
	db      *sql.DB
	s       *sent
}

// forEachWrite runs f as a subtest for each release that D243 recorded. The
// database has one connection, so that the layout that the driver reads stays.
func forEachWrite(t *testing.T, f func(e *writeEnv)) {
	t.Helper()
	for _, release := range writeReleases {
		t.Run(release, func(t *testing.T) {
			t.Parallel()
			s := &sent{}
			srv := dbimptest.ReplayRelease(t, writeData, release, s.match)
			db, err := sql.Open(solr.Name, strings.Replace(srv.URL, "http://", "solr://admin:secret@", 1)+"/dbimp_wr")
			if err != nil {
				t.Fatal(err)
			}
			db.SetMaxOpenConns(1)
			t.Cleanup(func() { db.Close() })
			f(&writeEnv{t: t, release: release, db: db, s: s})
		})
	}
}

// exec runs the statement and returns the rows that it affected.
func exec(t *testing.T, db *sql.DB, statement string, args ...any) (int64, error) {
	t.Helper()
	res, err := db.ExecContext(t.Context(), statement, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatalf("reading the rows affected by %q: %v", statement, err)
	}
	return n, nil
}

// affects runs the statement and fails the test unless it affects want rows.
func affects(t *testing.T, db *sql.DB, want int64, statement string, args ...any) {
	t.Helper()
	n, err := exec(t, db, statement, args...)
	if err != nil {
		t.Fatalf("running %q: %v", statement, err)
	}
	if n != want {
		t.Errorf("%q affected %d rows, want %d", statement, n, want)
	}
}

// refused fails the test unless err is a *solr.Error with the status and a
// message that holds mention.
func refused(t *testing.T, err error, status int, mention string) {
	t.Helper()
	serr, ok := errors.AsType[*solr.Error](err)
	if !ok || serr.HTTPStatus != status || !strings.Contains(serr.Message, mention) {
		t.Errorf("the error is %v, want a *solr.Error with HTTP %d that holds %q", err, status, mention)
	}
}

// wantRequests fails the test unless the fake server matched exactly want.
func wantRequests(t *testing.T, s *sent, want ...string) {
	t.Helper()
	if got := s.list(); !slices.Equal(got, want) {
		t.Errorf("the requests are %q, want %q", got, want)
	}
}

// lukeRequest is the request that reads the layout of dbimp_wr.
const lukeRequest = "GET /solr/dbimp_wr/admin/luke?numTerms=0&show=schema "

func TestWriteInsert(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		res, err := e.db.ExecContext(e.t.Context(), "INSERT INTO dbimp_wr (id, name, n) VALUES ('i1', 'one', 1)")
		if err != nil {
			e.t.Fatal(err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			e.t.Errorf("RowsAffected is %d, %v, want 1", n, err)
		}
		if _, err := res.LastInsertId(); !errors.Is(err, dbimp.ErrNotSupported) {
			e.t.Errorf("LastInsertId is %v, want dbimp.ErrNotSupported", err)
		}
		wantRequests(e.t, e.s, `POST /solr/dbimp_wr/update?commit=true [{"id":"i1","name":"one","n":1,"_version_":-1}]`)
	})
}

func TestWriteInsertAnExistingDocument(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		_, err := exec(e.t, e.db, "INSERT INTO dbimp_wr (id, name, n) VALUES ('i1', 'two', 2)")
		refused(e.t, err, http.StatusConflict, "version conflict")
		if errors.Is(err, driver.ErrBadConn) {
			e.t.Errorf("the error is %v, want no bad connection, because the statement reached the server", err)
		}
	})
}

func TestWriteInsertSeveralRows(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		// The last row commits, and a row before it does not.
		affects(e.t, e.db, 2, "INSERT INTO dbimp_wr (id, name) VALUES ('m1', 'a'), ('m2', 'b')")
		wantRequests(e.t, e.s,
			`POST /solr/dbimp_wr/update [{"id":"m1","name":"a","_version_":-1}]`,
			`POST /solr/dbimp_wr/update?commit=true [{"id":"m2","name":"b","_version_":-1}]`,
		)
	})
}

func TestWriteInsertStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		_, err := exec(e.t, e.db, "INSERT INTO dbimp_wr (id, name) VALUES ('s1', 'a'), ('i1', 'b'), ('s3', 'c')")
		refused(e.t, err, http.StatusConflict, "version conflict")
		if !strings.Contains(err.Error(), "writing row 2 of 3, after 1 rows that stay written") {
			e.t.Errorf("the error is %v, want the row and the count", err)
		}
		// Row 3 is never sent, and the driver commits row 1, so the count of
		// the error is what a SELECT sees.
		wantRequests(e.t, e.s,
			`POST /solr/dbimp_wr/update [{"id":"s1","name":"a","_version_":-1}]`,
			`POST /solr/dbimp_wr/update [{"id":"i1","name":"b","_version_":-1}]`,
			`POST /solr/dbimp_wr/update {"commit":{}}`,
		)
	})
}

func TestWriteInsertAValueThatTheFieldRefuses(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		_, err := exec(e.t, e.db, "INSERT INTO dbimp_wr (id, n) VALUES ('bad', 'abc')")
		refused(e.t, err, http.StatusBadRequest, "doc=bad")
	})
}

func TestWriteUpdate(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		affects(e.t, e.db, 1, "UPDATE dbimp_wr SET name = 'after', n = 2 WHERE id = 'i1'")
		wantRequests(e.t, e.s,
			lukeRequest,
			`POST /solr/dbimp_wr/update?commit=true [{"id":"i1","_version_":1,"name":{"set":"after"},"n":{"set":2}}]`,
		)
		// The layout stays for the connection, so the next statements send no
		// GET.
		e.s.reset()
		affects(e.t, e.db, 1, "UPDATE dbimp_wr SET n = NULL WHERE id = 'i1'")
		affects(e.t, e.db, 1, `UPDATE dbimp_wr SET tags = ["p", "q", "r"] WHERE id = 'i1'`)
		wantRequests(e.t, e.s,
			`POST /solr/dbimp_wr/update?commit=true [{"id":"i1","_version_":1,"n":{"set":null}}]`,
			`POST /solr/dbimp_wr/update?commit=true [{"id":"i1","_version_":1,"tags":{"set":["p","q","r"]}}]`,
		)
	})
}

func TestWriteUpdateADocumentThatDoesNotExist(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		// HTTP 409 for the version 1 is a document that does not exist, so
		// the statement affected no row, and it is no error.
		affects(e.t, e.db, 0, "UPDATE dbimp_wr SET name = 'ghost' WHERE id = 'nothere'")
	})
}

func TestWriteDelete(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		// The script deleted m1 twice, and the second answer was HTTP 409.
		// The first exchange that matches answers, so this test sends the
		// second delete as the document that never existed, which answered
		// HTTP 409 too.
		affects(e.t, e.db, 1, "DELETE FROM dbimp_wr WHERE id = 'm1'")
		affects(e.t, e.db, 0, "DELETE FROM dbimp_wr WHERE id = 'never'")
		wantRequests(e.t, e.s,
			lukeRequest,
			`POST /solr/dbimp_wr/update?commit=true {"delete":{"_version_":1,"id":"m1"}}`,
			`POST /solr/dbimp_wr/update?commit=true {"delete":{"_version_":1,"id":"never"}}`,
		)
	})
}

func TestWriteTypes(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		at := time.Date(2026, 12, 16, 1, 2, 3, 123456789, time.UTC)
		u := uuid.MustParse("8a3f1c2e-0b7d-4f6e-9a1b-2c3d4e5f6a7b")
		affects(e.t, e.db, 1, "INSERT INTO dbimp_wr (id, big, d, dt, bin, b, u, note) VALUES ('t1', ?, ?, ?, ?, TRUE, ?, NULL)",
			int64(math.MaxInt64), 1.5e300, at, []byte{0, 1, 2, 0xff}, u)
		affects(e.t, e.db, 3, "INSERT INTO dbimp_wr (id, d) VALUES ('t2', ?), ('t3', ?), ('t4', ?)", math.NaN(), math.Inf(1), math.Inf(-1))
		got := e.s.list()
		if len(got) != 4 || !strings.Contains(got[0], `"dt":"2026-12-16T01:02:03.123456789Z","bin":"AAEC/w=="`) {
			e.t.Errorf("the requests are %q, want the date as ISO 8601 and the bytes as base64", got)
		}
	})
}

func TestWriteAnIDOfAnyKind(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		// An id with the characters of a URL travels in the body, and never
		// in a path.
		const odd = "a b/c?d&e=f%#g"
		affects(e.t, e.db, 1, "INSERT INTO dbimp_wr (id, name) VALUES (?, 'odd')", odd)
		affects(e.t, e.db, 1, "UPDATE dbimp_wr SET name = 'odder' WHERE id = ?", odd)
		affects(e.t, e.db, 1, "DELETE FROM dbimp_wr WHERE id = ?", odd)
		// An integer is the text of the id in a WHERE.
		affects(e.t, e.db, 1, "INSERT INTO dbimp_wr (id, name) VALUES (77, 'num')")
		affects(e.t, e.db, 1, "UPDATE dbimp_wr SET name = 'num2' WHERE id = 77")
		affects(e.t, e.db, 1, "DELETE FROM dbimp_wr WHERE id = '77'")
	})
}

func TestWriteNamedArgumentsAndPrepare(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		affects(e.t, e.db, 1, "UPDATE dbimp_wr SET name = @name, n = @n WHERE id = @id", sql.Named("name", "after"), sql.Named("n", 2), sql.Named("id", "i1"))
		stmt, err := e.db.PrepareContext(e.t.Context(), "DELETE FROM dbimp_wr WHERE id = ?")
		if err != nil {
			e.t.Fatal(err)
		}
		defer stmt.Close()
		res, err := stmt.ExecContext(e.t.Context(), "m1")
		if err != nil {
			e.t.Fatal(err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			e.t.Errorf("RowsAffected is %d, %v, want 1", n, err)
		}
	})
}

func TestWriteACollectionWithAFieldThatAnUpdateDrops(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		affects(e.t, e.db, 1, "INSERT INTO dbimp_lossy (id, name, hidden) VALUES ('l1', 'n', 'secret')")
		_, err := exec(e.t, e.db, "UPDATE dbimp_lossy SET name = 'changed' WHERE id = 'l1'")
		if !errors.Is(err, dbimp.ErrNotSupported) || !strings.Contains(err.Error(), "hidden") {
			e.t.Errorf("the error is %v, want dbimp.ErrNotSupported that names the field hidden", err)
		}
		// The other two statements lose nothing.
		affects(e.t, e.db, 1, "DELETE FROM dbimp_lossy WHERE id = 'l1'")
		for _, req := range e.s.list() {
			if strings.Contains(req, `"set"`) {
				e.t.Errorf("the driver sent the atomic update %q, which drops the field", req)
			}
		}
	})
}

func TestWriteACollectionThatDoesNotExist(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		// POST to a collection that does not exist is HTTP 405 on 10.0.0, and
		// HTTP 404 on the other releases (recorded).
		status := http.StatusNotFound
		if e.release == "solr-10.0.0" {
			status = http.StatusMethodNotAllowed
		}
		_, err := exec(e.t, e.db, "INSERT INTO dbimp_wr_nope (id) VALUES ('x')")
		if serr, ok := errors.AsType[*solr.Error](err); !ok || serr.HTTPStatus != status {
			e.t.Errorf("the error is %v, want HTTP %d", err, status)
		} else if e.release == "solr-10.0.0" && !strings.Contains(serr.Message, "HTTP method POST is not supported") {
			// Jetty answers with JSON that has the member message, and the
			// driver reads it as it reads the member msg of a refusal.
			e.t.Errorf("the message is %q, want the member message of the body", serr.Message)
		}
		_, err = exec(e.t, e.db, "DELETE FROM dbimp_wr_nope WHERE id = 'x'")
		refused(e.t, err, http.StatusNotFound, "")
	})
}

func TestWriteAsTheOrdinaryUser(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		// The role search can read the layout, and cannot write.
		_, err := exec(e.t, e.db, "INSERT INTO dbimp_wr (id) VALUES ('o1')")
		refused(e.t, err, http.StatusForbidden, "Unauthorized request")
		_, err = exec(e.t, e.db, "DELETE FROM dbimp_wr WHERE id = 'o1'")
		refused(e.t, err, http.StatusForbidden, "Unauthorized request")
	})
}

func TestWriteRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		statement string
		options   []solr.Option
		want      error
		// luke is true for a statement that reads the layout first.
		luke bool
	}{
		{"a WHERE on another column", "UPDATE dbimp_wr SET n = 1 WHERE name = 'x'", nil, dbimp.ErrNotSupported, true},
		{"a WHERE with two conditions", "DELETE FROM dbimp_wr WHERE id = 'x' AND name = 'y'", nil, dbimp.ErrNotSupported, true},
		{"the id in the SET", "UPDATE dbimp_wr SET id = 'z' WHERE id = 'x'", nil, dbimp.ErrNotSupported, true},
		{"the version in the SET", "UPDATE dbimp_wr SET _version_ = 5 WHERE id = 'x'", nil, dbimp.ErrInvalidValue, true},
		{"the version in an INSERT", "INSERT INTO dbimp_wr (id, _version_) VALUES ('x', 5)", nil, dbimp.ErrInvalidValue, false},
		{"an object", `INSERT INTO dbimp_wr (id, note) VALUES ('x', {"a": 1})`, nil, dbimp.ErrNotSupported, false},
		{"an object in an array", `INSERT INTO dbimp_wr (id, tags) VALUES ('x', [{"a": 1}])`, nil, dbimp.ErrNotSupported, false},
		{"an object in a SET", `UPDATE dbimp_wr SET note = {"a": 1} WHERE id = 'x'`, nil, dbimp.ErrNotSupported, true},
		{"a schema", "INSERT INTO db.dbimp_wr (id) VALUES ('x')", nil, dbimp.ErrNotSupported, false},
		{"an empty id", "DELETE FROM dbimp_wr WHERE id = ''", nil, dbimp.ErrInvalidValue, true},
		{"a boolean id", "DELETE FROM dbimp_wr WHERE id = TRUE", nil, dbimp.ErrInvalidValue, true},
		{"no WHERE", "DELETE FROM dbimp_wr", nil, dbimp.ErrNotSupported, false},
		{"OR in a WHERE", "DELETE FROM dbimp_wr WHERE id = 'x' OR id = 'y'", nil, dbimp.ErrNotSupported, false},
		{"RETURNING", "DELETE FROM dbimp_wr WHERE id = 'x' RETURNING id", nil, dbimp.ErrNotSupported, false},
		{"WithReadonly", "INSERT INTO dbimp_wr (id) VALUES ('x')", []solr.Option{solr.WithReadonly(true)}, dbimp.ErrInvalidValue, false},
		{"WithTimeout", "INSERT INTO dbimp_wr (id) VALUES ('x')", []solr.Option{solr.WithTimeout(time.Second)}, dbimp.ErrNotSupported, false},
	}
	forEachWrite(t, func(e *writeEnv) {
		for _, tt := range tests {
			e.s.reset()
			ctx := solr.WithOptions(e.t.Context(), tt.options...)
			_, err := e.db.ExecContext(ctx, tt.statement)
			if !errors.Is(err, tt.want) {
				e.t.Errorf("%s: the error is %v, want %v", tt.name, err, tt.want)
			}
			got := e.s.list()
			for _, req := range got {
				if strings.HasPrefix(req, "POST") {
					e.t.Errorf("%s: the driver sent %q, and a refused statement writes nothing", tt.name, req)
				}
			}
			if !tt.luke && len(got) != 0 {
				e.t.Errorf("%s: the driver sent %d requests, want 0", tt.name, len(got))
			}
		}
	})
}

func TestWriteStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	forEachWrite(t, func(e *writeEnv) {
		ctx, cancel := context.WithCancel(e.t.Context())
		cancel()
		_, err := e.db.ExecContext(ctx, "INSERT INTO dbimp_wr (id, name, n) VALUES ('i1', 'one', 1)")
		if !errors.Is(err, context.Canceled) {
			e.t.Errorf("the error is %v, want context.Canceled", err)
		}
		wantRequests(e.t, e.s)
	})
}

// A statement that is not a write still goes to the SQL handler, and its
// result has no count.
func TestWriteResultOfAStatementOfTheSQLHandler(t *testing.T) {
	t.Parallel()
	o := &optionServer{}
	db := o.open(t, "/c")
	res, err := db.ExecContext(t.Context(), "SELECT a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := res.RowsAffected(); !errors.Is(err, dbimp.ErrNotSupported) {
		t.Errorf("RowsAffected is %v, want dbimp.ErrNotSupported", err)
	}
}
