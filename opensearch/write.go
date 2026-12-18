package opensearch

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

// idColumn is the column that names the id of a document, in the columns of an
// INSERT and in the WHERE of an UPDATE and of a DELETE. The id is not a field
// of the document, so the driver never stores it in the source (D243).
const idColumn = "_id"

// maxWriteAnswer is the most of the answer to a write that the driver reads.
// The answer is one small object (measured).
const maxWriteAnswer = 1 << 20

// badIndexChars are the characters that an index name cannot hold. The server
// refuses each of them when it creates an index, and a request that holds * or
// a comma would name more than one index (measured).
const badIndexChars = " \"*\\<|,>/?#"

// rowsResult is the result of a statement that writes.
type rowsResult int64

// LastInsertId satisfies driver.Result. The id of a document is text, and the
// server makes it when the statement names none, so no integer is the id of
// the last insert (D243).
func (rowsResult) LastInsertId() (int64, error) {
	return 0, fmt.Errorf("reading the id of the last insert: the id of a document is text: %w", dbimp.ErrNotSupported)
}

// RowsAffected satisfies driver.Result. It counts the documents that the
// statement created, updated or deleted. An UPDATE of a document that an
// earlier request set to the same values counts it. An UPDATE or a DELETE of a
// document that does not exist counts none, and is no error.
func (r rowsResult) RowsAffected() (int64, error) {
	return int64(r), nil
}

// write runs a statement that dbimp.IsWrite accepted, as the requests on a
// document that D243 lists. dbimp.ParseWrite reads the statement and binds its
// arguments.
func (c *conn) write(ctx context.Context, statement string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("sending the statement: %w", err)
	}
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
	if w.Schema != "" {
		return nil, fmt.Errorf("running %s: the name %s.%s has a database, and OpenSearch has none: %w", w.Kind, w.Schema, w.Table, dbimp.ErrNotSupported)
	}
	if err := checkIndex(w.Table); err != nil {
		return nil, fmt.Errorf("running %s: %w", w.Kind, err)
	}
	wr := &writer{c: c.c, index: url.PathEscape(w.Table), first: true}
	var n int64
	switch w.Kind {
	case dbimp.WriteInsert:
		n, err = wr.insert(ctx, w)
	case dbimp.WriteUpdate:
		n, err = wr.update(ctx, w)
	case dbimp.WriteDelete:
		n, err = wr.delete(ctx, w)
	default:
		return nil, fmt.Errorf("running the statement: it has the kind %d: %w", int(w.Kind), dbimp.ErrNotSupported)
	}
	if err != nil {
		return nil, err
	}
	return rowsResult(n), nil
}

// checkIndex returns an error for a table that is no name of an index. The
// server refuses it too, but it refuses some of them only after a request that
// can name more than one index.
func checkIndex(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return fmt.Errorf("reading the table %q: it is no name of an index: %w", name, dbimp.ErrInvalidValue)
	case strings.ContainsAny(name, badIndexChars):
		return fmt.Errorf("reading the table %q: an index name holds none of %q: %w", name, badIndexChars, dbimp.ErrInvalidValue)
	}
	return nil
}

// checkID returns the text of the id that a statement names. It is a string
// that is not empty, or an integer, which the driver writes in decimal. The
// server refuses an id of more than 512 bytes, and a path of . or .. is
// not an id.
func checkID(v any) (string, error) {
	var id string
	switch v := v.(type) {
	case string:
		id = v
	case int64:
		id = strconv.FormatInt(v, 10)
	default:
		return "", fmt.Errorf("reading the id: it is %T, and the id of a document is a string or an integer: %w", v, dbimp.ErrInvalidValue)
	}
	if id == "" || id == "." || id == ".." {
		return "", fmt.Errorf("reading the id %q: it is no id of a document: %w", id, dbimp.ErrInvalidValue)
	}
	return id, nil
}

// writer is one statement that writes, with what its requests share.
type writer struct {
	c *Connector
	// index is the name of the index, escaped for a path.
	index string
	// first is true until the driver sent the first request of the statement.
	// That request can fail before it has a connection, and then it wraps
	// driver.ErrBadConn, so that database/sql tries another connection. A later
	// request never does (D8).
	first bool
}

// send sends one request, and returns its response, whatever its status. It
// closes the body when it returns an error.
func (wr *writer) send(ctx context.Context, method, target string, body []byte) (*http.Response, error) {
	req, err := wr.c.newMethodRequest(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	var res *http.Response
	if wr.first {
		wr.first = false
		res, err = dbimp.Send(wr.c.client, req)
	} else {
		res, err = wr.c.client.Do(req)
		if err != nil {
			err = fmt.Errorf("sending the request: %w", err)
		}
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// answer is the part of the answer to a request on a document that the driver
// reads. An answer to a missing document has no result and holds found, or
// holds the result not_found. An error has an error object, whose text the
// driver keeps for the *Error.
type answer struct {
	Result string         `json:"result"`
	Found  *bool          `json:"found"`
	Error  jsontext.Value `json:"error"`
}

// run sends one request and reads its answer, one token at a time (D25). A
// response with a 2xx status gives the answer. A response with HTTP 404 gives
// the answer too when it says that the document is not there, and a 404 that
// holds an error, such as index_not_found_exception, is an error like every
// other status. The text of an error is kept for the *Error, which reads it.
func (wr *writer) run(ctx context.Context, method, target string, body []byte) (answer, error) {
	res, err := wr.send(ctx, method, target, body)
	if err != nil {
		return answer{}, err
	}
	defer res.Body.Close()
	var text bytes.Buffer
	r := io.TeeReader(io.LimitReader(res.Body, maxWriteAnswer), &text)
	var a answer
	// A body that is no JSON object leaves a empty, and an error follows.
	decodeErr := json.UnmarshalDecode(jsontext.NewDecoder(r), &a)
	ok := res.StatusCode >= 200 && res.StatusCode < 300
	switch {
	case ok && decodeErr != nil:
		return answer{}, fmt.Errorf("reading the answer: %w", decodeErr)
	case ok:
		return a, nil
	case res.StatusCode == http.StatusNotFound && decodeErr == nil && len(a.Error) == 0 && (a.Result == "not_found" || a.Found != nil && !*a.Found):
		return a, nil
	}
	// The error holds the whole text of the answer, also when it is no JSON.
	if _, err := io.Copy(io.Discard, r); err != nil {
		return answer{}, fmt.Errorf("reading the answer to status %d: %w", res.StatusCode, err)
	}
	return answer{}, newError(res.StatusCode, text.String(), &dbimp.StatusError{Code: res.StatusCode, Body: text.String()})
}

// docPath returns the path of the document with id, escaped.
func (wr *writer) docPath(id string) string {
	return "/" + wr.index + "/_doc/" + url.PathEscape(id)
}

// refresh is the query that makes the write visible to a SELECT. The SQL
// plugin searches, and a search sees only what a refresh made visible, which
// happens every second by default. A SELECT that follows a statement then
// returns no row of it (measured). refresh=true makes it visible when the
// request returns. refresh=wait_for waits for the next refresh instead, and
// never returns for an index whose refresh_interval is -1 (measured), so the
// driver does not send it (D243).
const refresh = "?refresh=true"

// guard checks that the index exists, before an INSERT writes to it. The
// document API of the server creates an index that does not exist, with a
// mapping that it guesses, and OpenSearch SQL has no CREATE TABLE, so a table
// that does not exist is a mistake of the caller (D163 and D243). The request
// is a search that stops at the first document, and it needs only the
// permission to read, where HEAD /{index} needs a permission for the
// administration of the index (measured). A missing index is the HTTP 404
// index_not_found_exception of the server.
func (wr *writer) guard(ctx context.Context) error {
	_, err := wr.run(ctx, http.MethodGet, "/"+wr.index+"/_count?terminate_after=1", nil)
	return err
}

// exists reads the document with id without its source, and reports whether it
// is there. An UPDATE sends this request first, because POST /{index}/_update
// creates an index that does not exist, with no mapping and no document, and
// then answers that the document is missing (measured). A DELETE and a GET do
// not create it. The read answers HTTP 404 with found false for a document
// that is not there, and with index_not_found_exception for an index that is
// not there, which is an error.
func (wr *writer) exists(ctx context.Context, id string) (bool, error) {
	a, err := wr.run(ctx, http.MethodGet, wr.docPath(id)+"?_source=false", nil)
	if err != nil {
		return false, err
	}
	return a.Found != nil && *a.Found, nil
}

// document returns the JSON text of the document with the fields of columns,
// in their order. It leaves out the column _id, whose index is skip, or none
// for a skip below zero.
func document(columns []string, row []any, skip int) ([]byte, error) {
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	for i, col := range columns {
		if i == skip {
			continue
		}
		if err := enc.WriteToken(jsontext.String(col)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w", col, err)
		}
		if err := json.MarshalEncode(enc, field(row[i]), json.Deterministic(true)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w: %w", col, err, dbimp.ErrInvalidValue)
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	return bytes.TrimSpace(out.Bytes()), nil
}

// field returns the value of a column as a value that json writes as the JSON
// value that the server maps. A decimal is a JSON number with every digit. A
// date, a time of day and a local timestamp are text in ISO 8601, and the type
// of the field decides how the server reads them: a field of type date reads
// the date and the timestamp, and a text field keeps any of them. A time.Time
// is its RFC 3339 text and a []byte is its base64 text, as json writes them,
// which the types date and binary read (D243).
func field(v any) any {
	switch d := v.(type) {
	case *apd.Decimal:
		return jsontext.Value(d.String())
	case apd.Decimal:
		return jsontext.Value(d.String())
	case dbimp.Date:
		return d.String()
	case dbimp.LocalTime:
		return d.String()
	case dbimp.LocalDateTime:
		return d.Date.String() + "T" + d.Time.String()
	}
	return v
}

// insert creates one document for each row, in the order of the statement. A
// row with an _id is PUT /{index}/_create/{id}, which fails with HTTP 409 for
// an id that is taken, and a row with none is POST /{index}/_doc, for which
// the server makes the id. The rows are not one transaction: the first row
// that fails stops the statement, and the rows before it stay written (D243).
// The last request carries refresh=true.
func (wr *writer) insert(ctx context.Context, w *dbimp.Write) (int64, error) {
	idCol := slices.Index(w.Columns, idColumn)
	// The driver reads every row before it sends a request, so that a row that
	// cannot be a document stops the statement before it writes a row.
	ids := make([]string, len(w.Values))
	bodies := make([][]byte, len(w.Values))
	for i, row := range w.Values {
		if idCol >= 0 {
			id, err := checkID(row[idCol])
			if err != nil {
				return 0, rowError(i, w, 0, err)
			}
			ids[i] = id
		}
		body, err := document(w.Columns, row, idCol)
		if err != nil {
			return 0, rowError(i, w, 0, err)
		}
		bodies[i] = body
	}
	if err := wr.guard(ctx); err != nil {
		return 0, err
	}
	var n int64
	for i := range w.Values {
		if err := ctx.Err(); err != nil {
			return n, fmt.Errorf("sending row %d of %d: %w", i+1, len(w.Values), err)
		}
		method, target := http.MethodPost, "/"+wr.index+"/_doc"
		if idCol >= 0 {
			method, target = http.MethodPut, "/"+wr.index+"/_create/"+url.PathEscape(ids[i])
		}
		if i == len(w.Values)-1 {
			target += refresh
		}
		a, err := wr.run(ctx, method, target, bodies[i])
		if err != nil {
			return n, rowError(i, w, n, err)
		}
		if a.Result != "created" {
			return n, rowError(i, w, n, fmt.Errorf("writing the document: the result is %q, and the server must say created: %w", a.Result, dbimp.ErrInvalidValue))
		}
		n++
	}
	return n, nil
}

// rowError wraps err with the row that failed, when the statement has more
// than one.
func rowError(i int, w *dbimp.Write, written int64, err error) error {
	if len(w.Values) == 1 {
		return err
	}
	return fmt.Errorf("writing row %d of %d, after %d rows that stay written: %w", i+1, len(w.Values), written, err)
}

// target reads the id of the document that the WHERE of w names. The WHERE
// must be _id = value and nothing else, because a request on a document
// names it by its id only (D243).
func target(w *dbimp.Write) (string, error) {
	if len(w.Where) != 1 || w.Where[0].Column != idColumn {
		return "", fmt.Errorf("running %s %s: the WHERE must be %s = value, and nothing else, because the server changes a document by its id: %w", w.Kind, w.Table, idColumn, dbimp.ErrNotSupported)
	}
	return checkID(w.Where[0].Value)
}

// delete deletes the document that the WHERE names, with
// DELETE /{index}/_doc/{id}. A document that is not there is no error, and no
// row: the server answers HTTP 404 with the result not_found. An index that is
// not there is the HTTP 404 index_not_found_exception, and the request does
// not create it (measured). So a DELETE needs no read first, where an UPDATE
// does.
func (wr *writer) delete(ctx context.Context, w *dbimp.Write) (int64, error) {
	id, err := target(w)
	if err != nil {
		return 0, err
	}
	a, err := wr.run(ctx, http.MethodDelete, wr.docPath(id)+refresh, nil)
	if err != nil {
		return 0, err
	}
	if a.Result == "deleted" {
		return 1, nil
	}
	return 0, nil
}

// update sets the columns of the document that the WHERE names, with
// POST /{index}/_update/{id} and the body {"doc": {...}}. The server merges
// the fields into the source in one step: a JSON object in a column is merged
// with the object that the field holds, and any other value replaces the
// value of the field, an array included (measured). An UPDATE of a document
// that is not there is no error, and no row. The document counts when its
// fields do not change, as the server then answers noop.
func (wr *writer) update(ctx context.Context, w *dbimp.Write) (int64, error) {
	id, err := target(w)
	if err != nil {
		return 0, err
	}
	if slices.Contains(w.Columns, idColumn) {
		return 0, fmt.Errorf("running UPDATE %s: the id of a document cannot change, so delete it and insert it again: %w", w.Table, dbimp.ErrNotSupported)
	}
	doc, err := document(w.Columns, w.Values[0], -1)
	if err != nil {
		return 0, err
	}
	ok, err := wr.exists(ctx, id)
	if err != nil || !ok {
		return 0, err
	}
	body := slices.Concat([]byte(`{"doc":`), doc, []byte("}"))
	a, err := wr.run(ctx, http.MethodPost, "/"+wr.index+"/_update/"+url.PathEscape(id)+refresh, body)
	if err != nil {
		if e, ok := errors.AsType[*Error](err); ok && e.Type == "document_missing_exception" {
			// Another request deleted the document after the read.
			return 0, nil
		}
		return 0, err
	}
	if a.Result != "updated" && a.Result != "noop" {
		return 0, fmt.Errorf("writing the document: the result is %q, and the server must say updated or noop: %w", a.Result, dbimp.ErrInvalidValue)
	}
	return 1, nil
}
