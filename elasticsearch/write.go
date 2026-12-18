package elasticsearch

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
)

// idColumn is the column that holds the id of a document. The server keeps
// the id apart from the source of the document, and refuses a field with this
// name in the source, so the driver never stores it there (D243).
const idColumn = "_id"

// maxIDBytes is the most bytes that the server takes in the id of a document
// (measured: a longer id is action_request_validation_exception).
const maxIDBytes = 512

// writeResult is the result of a statement that writes. It is the number of
// documents that the statement created, updated or deleted.
type writeResult int64

// LastInsertId satisfies driver.Result. The id of a document is text, so no
// integer is the id of the last insert (D243).
func (writeResult) LastInsertId() (int64, error) {
	return 0, fmt.Errorf("reading the id of the last insert: the id of a document is text: %w", dbimp.ErrNotSupported)
}

// RowsAffected satisfies driver.Result. It counts the documents that the
// statement created, updated or deleted. An UPDATE that sets the values that
// the document holds already counts the document, as the server answers noop.
// An UPDATE or a DELETE of a document that does not exist counts none, and is
// no error.
func (r writeResult) RowsAffected() (int64, error) {
	return int64(r), nil
}

// write runs an INSERT, an UPDATE or a DELETE, which dbimp.ParseWrite reads,
// as the requests on a document that D243 lists. The SQL of Elasticsearch has
// no statement that writes (D163), so each one goes to the document API.
func (c *conn) write(ctx context.Context, statement string, args []driver.NamedValue) (driver.Result, error) {
	o, args := resolve(ctx, &c.c.cfg, args)
	w, err := dbimp.ParseWrite(statement, args)
	if err != nil {
		return nil, fmt.Errorf("running the statement: %w", err)
	}
	if o.readonly {
		return nil, fmt.Errorf("running %s: the option WithReadonly asks that the statement write nothing: %w", w.Kind, dbimp.ErrInvalidValue)
	}
	if err := o.check(); err != nil {
		return nil, err
	}
	switch {
	case o.timeout != 0:
		return nil, fmt.Errorf("running %s: the option WithTimeout applies to a query, so end the context at the time that you want: %w", w.Kind, dbimp.ErrNotSupported)
	case o.catalog != "":
		return nil, fmt.Errorf("running %s: a write goes to the cluster of the connection, so the key catalog does not apply: %w", w.Kind, dbimp.ErrNotSupported)
	case len(o.params) != 0:
		return nil, fmt.Errorf("running %s: the option WithParameter sets a key of a query, and a write has none: %w", w.Kind, dbimp.ErrNotSupported)
	case w.Schema != "":
		return nil, fmt.Errorf("running %s: the table %s.%s has a schema, and Elasticsearch has none: %w", w.Kind, w.Schema, w.Table, dbimp.ErrNotSupported)
	}
	for _, row := range w.Values {
		for i, v := range row {
			row[i] = literal(v)
		}
	}
	for i, cond := range w.Where {
		w.Where[i].Value = literal(cond.Value)
	}
	wr := &writer{c: c.c, index: w.Table}
	var n int64
	switch w.Kind {
	case dbimp.WriteInsert:
		n, err = wr.insert(ctx, w)
	case dbimp.WriteUpdate:
		n, err = wr.update(ctx, w)
	case dbimp.WriteDelete:
		n, err = wr.delete(ctx, w)
	default:
		err = fmt.Errorf("running the statement: it has the kind %d: %w", int(w.Kind), dbimp.ErrNotSupported)
	}
	if err != nil {
		return nil, err
	}
	return writeResult(n), nil
}

// literal returns the value of a literal of the statement as a value that
// json encodes as a number. A decimal that the parser read from a number that
// is too large for int64 is a JSON number with all its digits, where its own
// encoding is text.
func literal(v any) any {
	switch d := v.(type) {
	case *apd.Decimal:
		return jsontext.Value(d.String())
	case apd.Decimal:
		return jsontext.Value(d.String())
	}
	return v
}

// writer is one statement that writes, with what its requests share.
type writer struct {
	c     *Connector
	index string
	// sent is true once the first request of the statement was sent. Only the
	// first request can wrap driver.ErrBadConn (D8).
	sent bool
}

// path returns the path of a request on the index, with the escaped names.
func (wr *writer) path(parts ...string) string {
	var b strings.Builder
	b.WriteString("/" + url.PathEscape(wr.index))
	for _, s := range parts {
		b.WriteString("/" + url.PathEscape(s))
	}
	return b.String()
}

// send sends one request of the statement, and returns its response with the
// status unchecked.
func (wr *writer) send(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	res, err := wr.c.request(ctx, method, path, body, !wr.sent)
	wr.sent = true
	return res, err
}

// checkID returns the text of the id that a statement names. It is a string,
// or an integer, which the driver writes in decimal.
func checkID(v any) (string, error) {
	var id string
	switch x := v.(type) {
	case string:
		id = x
	case int64:
		id = strconv.FormatInt(x, 10)
	default:
		return "", fmt.Errorf("reading the column %s: the id is text or an integer, and not a %T: %w", idColumn, v, dbimp.ErrInvalidValue)
	}
	switch {
	case id == "":
		return "", fmt.Errorf("reading the column %s: the id is empty: %w", idColumn, dbimp.ErrInvalidValue)
	case id == "." || id == "..":
		return "", fmt.Errorf("reading the column %s: %q is not an id: %w", idColumn, id, dbimp.ErrInvalidValue)
	case len(id) > maxIDBytes:
		return "", fmt.Errorf("reading the column %s: the id is %d bytes, and the server takes %d at most: %w", idColumn, len(id), maxIDBytes, dbimp.ErrInvalidValue)
	}
	return id, nil
}

// document returns the JSON text of a document with the fields of columns, in
// their order. It leaves out the column _id, which is the id of the document,
// and never a field. The text is wrapped by wrap, which is empty to send the
// document as it is, or the name of the key of an update.
func document(columns []string, row []any, wrap string) ([]byte, error) {
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	if wrap != "" {
		if err := enc.WriteToken(jsontext.String(wrap)); err != nil {
			return nil, fmt.Errorf("writing the document: %w", err)
		}
		if err := enc.WriteToken(jsontext.BeginObject); err != nil {
			return nil, fmt.Errorf("writing the document: %w", err)
		}
	}
	for i, col := range columns {
		if col == idColumn {
			continue
		}
		if err := enc.WriteToken(jsontext.String(col)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w", col, err)
		}
		if err := json.MarshalEncode(enc, row[i], json.Deterministic(true)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w: %w", col, err, dbimp.ErrInvalidValue)
		}
	}
	if wrap != "" {
		if err := enc.WriteToken(jsontext.EndObject); err != nil {
			return nil, fmt.Errorf("writing the document: %w", err)
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	return bytes.TrimSpace(out.Bytes()), nil
}

// insert creates one document for each row, in the order of the statement. A
// row with the column _id is a create of that id, which fails with HTTP 409
// when the id exists. A row without it lets the server make the id. The rows
// are not one transaction: the first row that fails stops the statement, and
// the rows before it stay written (D243).
func (wr *writer) insert(ctx context.Context, w *dbimp.Write) (int64, error) {
	idCol := slices.Index(w.Columns, idColumn)
	// The driver checks every row before it sends a request, so that a
	// row that cannot be a document stops the statement with nothing written.
	type request struct {
		method, path string
		body         []byte
	}
	reqs := make([]request, len(w.Values))
	for i, row := range w.Values {
		method, path := http.MethodPost, wr.path("_doc")
		if idCol >= 0 {
			id, err := checkID(row[idCol])
			if err != nil {
				return 0, rowError(i, w, 0, err)
			}
			method, path = http.MethodPut, wr.path("_create", id)
		}
		body, err := document(w.Columns, row, "")
		if err != nil {
			return 0, rowError(i, w, 0, err)
		}
		// The last row makes every row visible (measured).
		if i == len(w.Values)-1 {
			path += refresh
		}
		reqs[i] = request{method, path, body}
	}
	if err := wr.guard(ctx); err != nil {
		return 0, err
	}
	var n int64
	for i, rq := range reqs {
		if err := ctx.Err(); err != nil {
			return n, fmt.Errorf("sending row %d of %d: %w", i+1, len(w.Values), err)
		}
		res, err := wr.send(ctx, rq.method, rq.path, rq.body)
		if err != nil {
			return n, rowError(i, w, n, err)
		}
		if err := finish(res); err != nil {
			return n, rowError(i, w, n, err)
		}
		n++
	}
	return n, nil
}

// refresh is the query of a request that changes a document, and of the last
// row of an INSERT. The SQL API searches, and a search sees only what a
// refresh made visible, which happens once a second by default. A SELECT that
// follows a write then returns no row of it (measured). refresh=true makes the
// change visible when the request returns. refresh=wait_for waits for the next
// refresh instead, and never returns for an index whose refresh_interval is -1
// (measured on OpenSearch), so the driver does not send it (D243).
const refresh = "?refresh=true"

// guard checks that the index exists, before an INSERT writes to it. The
// document API of the server creates an index that does not exist, with a
// mapping that it guesses, and the SQL of Elasticsearch has no CREATE TABLE,
// so a table that does not exist is a mistake of the caller (D163 and D243).
// The request is a search that stops at the first document, and it needs only
// the permission to read. A missing index is the HTTP 404
// index_not_found_exception of the server.
func (wr *writer) guard(ctx context.Context) error {
	res, err := wr.send(ctx, http.MethodGet, wr.path("_count")+"?terminate_after=1", nil)
	if err != nil {
		return err
	}
	return finish(res)
}

// rowError wraps err with the row that failed, when the statement has more
// than one.
func rowError(i int, w *dbimp.Write, written int64, err error) error {
	if len(w.Values) == 1 {
		return err
	}
	return fmt.Errorf("writing row %d of %d, after %d rows that stay written: %w", i+1, len(w.Values), written, err)
}

// target returns the id that the WHERE of w names. It is one condition on the
// column _id, and the driver refuses any other, because the document API acts
// on one id.
func target(w *dbimp.Write) (string, error) {
	if len(w.Where) != 1 || w.Where[0].Column != idColumn {
		return "", fmt.Errorf("running %s %s: the WHERE must be one condition on %s, because the document API acts on one id: %w", w.Kind, w.Table, idColumn, dbimp.ErrNotSupported)
	}
	return checkID(w.Where[0].Value)
}

// delete deletes the document of the id. A document that does not exist
// counts none, and is no error. An index that does not exist is an error.
func (wr *writer) delete(ctx context.Context, w *dbimp.Write) (int64, error) {
	id, err := target(w)
	if err != nil {
		return 0, err
	}
	res, err := wr.send(ctx, http.MethodDelete, wr.path("_doc", id)+refresh, nil)
	if err != nil {
		return 0, err
	}
	if res.StatusCode == http.StatusNotFound {
		missing, err := resultIs(res, "result", "not_found")
		if err != nil {
			return 0, err
		}
		if missing {
			return 0, nil
		}
	}
	if err := finish(res); err != nil {
		return 0, err
	}
	return 1, nil
}

// update sets the fields of the columns on the document of the id, as a
// partial document that the server merges into the source: a field that the
// statement names is replaced, an object that it names is merged with the
// object that the document holds, and a field that it leaves out stays. The
// driver first asks if the document exists, because an update of an id that is
// missing from an index that is missing makes the index, and the answer of a
// missing document is the same (measured). A document that does not exist
// counts none, and is no error.
func (wr *writer) update(ctx context.Context, w *dbimp.Write) (int64, error) {
	id, err := target(w)
	if err != nil {
		return 0, err
	}
	if slices.Contains(w.Columns, idColumn) {
		return 0, fmt.Errorf("running UPDATE %s: the column %s is the id, and an UPDATE cannot change it: %w", w.Table, idColumn, dbimp.ErrInvalidValue)
	}
	body, err := document(w.Columns, w.Values[0], "doc")
	if err != nil {
		return 0, err
	}
	res, err := wr.send(ctx, http.MethodGet, wr.path("_doc", id)+"?_source=false", nil)
	if err != nil {
		return 0, err
	}
	if res.StatusCode == http.StatusNotFound {
		missing, err := resultIs(res, "found", false)
		if err != nil {
			return 0, err
		}
		if missing {
			return 0, nil
		}
	}
	if err := finish(res); err != nil {
		return 0, err
	}
	res, err = wr.send(ctx, http.MethodPost, wr.path("_update", id)+refresh, body)
	if err != nil {
		return 0, err
	}
	err = finish(res)
	if e, ok := errors.AsType[*Error](err); ok && e.Type == "document_missing_exception" {
		// Another request deleted the document after the first one.
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return 1, nil
}

// resultIs reads the body of a response with the status 404, and reports
// whether its object has the member name with the value want. The answer of a
// document that is missing says so in a member, and the answer of an index
// that is missing is an error object, which the function returns as an
// *Error (measured).
func resultIs(res *http.Response, name string, want any) (bool, error) {
	var seen bytes.Buffer
	dec := jsontext.NewDecoder(io.TeeReader(io.LimitReader(res.Body, maxStopAnswer), &seen))
	var m map[string]any
	err := json.UnmarshalDecode(dec, &m)
	_ = res.Body.Close()
	if err == nil && m[name] == want {
		return true, nil
	}
	res.Body = io.NopCloser(bytes.NewReader(seen.Bytes()))
	return false, checkStatus(res)
}

// finish returns nil for a response with a 2xx status, and reads the rest of
// its body, up to a limit, so that the connection serves the next request. It
// returns an *Error for any other status.
func finish(res *http.Response) error {
	if err := checkStatus(res); err != nil {
		return err
	}
	defer res.Body.Close()
	if _, err := io.Copy(io.Discard, io.LimitReader(res.Body, maxStopAnswer)); err != nil {
		return fmt.Errorf("reading the answer: %w", err)
	}
	return nil
}
