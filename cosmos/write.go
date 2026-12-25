package cosmos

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
	"strings"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
)

// maxPatchOperations is the most operations that one request of PATCH holds
// (recorded, emulator: "a patch of 11 operations", HTTP 400 with the text
// "The number of patch operations cannot exceed '10'."). An UPDATE that sets
// more columns reads the document and replaces it (D242).
const maxPatchOperations = 10

// systemAttributes are the attributes that the server adds to a document, and
// that a replace leaves out, because the server sets them again.
var systemAttributes = []string{"_rid", "_self", "_etag", "_attachments", "_ts"}

// result is the result of a statement that writes.
type result int64

// LastInsertId satisfies driver.Result. The id of a document is text that the
// statement names, so no integer is the id of the last insert (D242).
func (result) LastInsertId() (int64, error) {
	return 0, fmt.Errorf("reading the id of the last insert: the id of a document is text: %w", dbimp.ErrNotSupported)
}

// RowsAffected satisfies driver.Result. It counts the documents that the
// statement created, replaced or deleted. An UPDATE or a DELETE of a document
// that does not exist counts none, and is no error.
func (r result) RowsAffected() (int64, error) {
	return int64(r), nil
}

// ExecContext satisfies driver.ExecerContext. It runs an INSERT, an UPDATE
// or a DELETE, which dbimp.ParseWrite reads, as the requests on a document
// that D242 lists. Any other statement fails with dbimp.ErrNotSupported,
// because the SQL of Cosmos DB has no statement that writes, and a SELECT
// goes through QueryContext (D190).
func (c *conn) ExecContext(ctx context.Context, statement string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("sending the statement: %w", err)
	}
	if !dbimp.IsWrite(statement) {
		return nil, errReadOnly()
	}
	o, args := c.c.resolve(ctx, args)
	w, err := dbimp.ParseWrite(statement, args)
	if err != nil {
		return nil, fmt.Errorf("running the statement: %w", err)
	}
	for _, row := range w.Values {
		for i, v := range row {
			row[i] = literal(v)
		}
	}
	for i, c := range w.Where {
		w.Where[i].Value = literal(c.Value)
	}
	// The table of the statement is the container, and the name before its
	// dot is the database (D242).
	o.container = w.Table
	if w.Schema != "" {
		o.database = w.Schema
	}
	if o.readonly {
		return nil, fmt.Errorf("running %s: the option WithReadonly asks that the statement write nothing: %w", w.Kind, dbimp.ErrInvalidValue)
	}
	if err := o.check(); err != nil {
		return nil, err
	}
	n, err := c.c.write(ctx, w, o)
	if err != nil {
		return nil, err
	}
	return result(n), nil
}

// literal returns the value of a literal of the statement as a value that
// json encodes as a number. A decimal that the parser read from a number that
// is too large for int64 is a JSON number with all its digits (D190 item 7),
// where its own encoding is text.
func literal(v any) any {
	switch d := v.(type) {
	case *apd.Decimal:
		return jsontext.Value(d.String())
	case apd.Decimal:
		return jsontext.Value(d.String())
	}
	return v
}

// errReadOnly returns the error of a statement that Exec cannot run.
func errReadOnly() error {
	return fmt.Errorf("running a statement with Exec: the driver writes only INSERT, UPDATE and DELETE, and Cosmos DB has no other SQL that writes (D190 and D242): %w", dbimp.ErrNotSupported)
}

// writer is one statement that writes, with what its requests share.
type writer struct {
	c *Connector
	o options
	// attr is the attribute that holds the partition key, such as pk for the
	// path /pk, and has is true once the driver read it from the container.
	attr string
	has  bool
}

// write sends the requests of w to the container that o names, and returns
// the number of documents that it wrote.
func (c *Connector) write(ctx context.Context, w *dbimp.Write, o options) (int64, error) {
	wr := &writer{c: c, o: o}
	switch w.Kind {
	case dbimp.WriteInsert:
		return wr.insert(ctx, w)
	case dbimp.WriteUpdate:
		return wr.update(ctx, w)
	case dbimp.WriteDelete:
		return wr.delete(ctx, w)
	}
	return 0, fmt.Errorf("running the statement: it has the kind %d: %w", int(w.Kind), dbimp.ErrNotSupported)
}

// collPath returns the path of the container of the statement.
func (wr *writer) collPath() string {
	return "/dbs/" + url.PathEscape(wr.o.database) + "/colls/" + url.PathEscape(wr.o.container)
}

// docPath returns the path of the document with the id.
func (wr *writer) docPath(id string) string {
	return wr.collPath() + "/docs/" + url.PathEscape(id)
}

// send signs and sends one request, and returns the response if its status is
// 2xx. Any other status is an *Error, and the body is closed.
func (wr *writer) send(ctx context.Context, method, path string, header map[string]string, body []byte) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, wr.c.base+path, rd)
	if err != nil {
		return nil, fmt.Errorf("making the request: %w", err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return wr.c.do(req)
}

// finish reads what is left of the body of res, to a limit, and closes it, so
// that the connection can serve another request.
func finish(res *http.Response) error {
	defer res.Body.Close()
	if _, err := io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20)); err != nil {
		return fmt.Errorf("reading the answer: %w", err)
	}
	return nil
}

// status returns the HTTP status of err, or 0 when err is no *Error.
func status(err error) int {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.HTTPStatus
	}
	return 0
}

// keyAttribute returns the attribute that holds the partition key of the
// container. It reads the container once for the statement, and it refuses a
// container whose key has two paths (a hierarchical key, D190 item 11) or a
// path that is not one attribute of the document, because a statement can name
// only that (D242).
func (wr *writer) keyAttribute(ctx context.Context) (string, error) {
	if wr.has {
		return wr.attr, nil
	}
	res, err := wr.send(ctx, http.MethodGet, wr.collPath(), nil, nil)
	if err != nil {
		return "", fmt.Errorf("reading the partition key of the container %s: %w", wr.o.container, err)
	}
	defer res.Body.Close()
	var info struct {
		PartitionKey struct {
			Paths []string `json:"paths"`
		} `json:"partitionKey"`
	}
	if err := json.UnmarshalRead(io.LimitReader(res.Body, 4<<20), &info); err != nil {
		return "", fmt.Errorf("reading the partition key of the container %s: %w", wr.o.container, err)
	}
	paths := info.PartitionKey.Paths
	switch {
	case len(paths) != 1:
		return "", fmt.Errorf("writing to the container %s: its partition key has %d paths, and the driver reads one: %w", wr.o.container, len(paths), dbimp.ErrNotSupported)
	case strings.Count(paths[0], "/") != 1 || !strings.HasPrefix(paths[0], "/") || len(paths[0]) < 2:
		return "", fmt.Errorf("writing to the container %s: its partition key path %s is nested, so name the key with WithPartitionKey: %w", wr.o.container, paths[0], dbimp.ErrNotSupported)
	}
	wr.attr, wr.has = paths[0][1:], true
	return wr.attr, nil
}

// keyHeader returns the value of the header X-Ms-Documentdb-Partitionkey for
// the value v of the partition key. A key is a string, a number, a bool or
// NULL.
func keyHeader(v any) (string, error) {
	buf, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return "", fmt.Errorf("writing the partition key: %w: %w", err, dbimp.ErrInvalidValue)
	}
	if k := jsontext.Value(buf).Kind(); k == '{' || k == '[' {
		return "", fmt.Errorf("writing the partition key: an object or an array is no key: %w", dbimp.ErrInvalidValue)
	}
	return "[" + string(buf) + "]", nil
}

// checkID returns an error for a value that is no id of a document. An id is
// text that is not empty and holds none of / \ ? #, which the service refuses
// (not measured, source: Microsoft, "Resource ids").
func checkID(v any) (string, error) {
	id, ok := v.(string)
	switch {
	case !ok:
		return "", fmt.Errorf("reading the id: it is %T, and the id of a document is a string: %w", v, dbimp.ErrInvalidValue)
	case id == "":
		return "", fmt.Errorf("reading the id: it is empty: %w", dbimp.ErrInvalidValue)
	case strings.ContainsAny(id, "/\\?#"):
		return "", fmt.Errorf("reading the id %q: it holds one of / \\ ? #, which Cosmos DB refuses: %w", id, dbimp.ErrInvalidValue)
	}
	return id, nil
}

// key returns the header of the partition key of one document. lookup gives
// the value that the statement holds for an attribute, if it holds one. A key
// that an option or the DSN names wins, and then the driver reads no
// container. Otherwise the key is the value of the attribute of the key path.
func (wr *writer) key(ctx context.Context, lookup func(attr string) (any, bool)) (string, error) {
	if wr.o.hasKey {
		return wr.o.key, nil
	}
	attr, err := wr.keyAttribute(ctx)
	if err != nil {
		return "", err
	}
	v, ok := lookup(attr)
	if !ok {
		return "", fmt.Errorf("finding the partition key: the statement has no value for %s, the path of the key of %s, so name it, or use WithPartitionKey: %w", attr, wr.o.container, dbimp.ErrInvalidValue)
	}
	return keyHeader(v)
}

// document returns the JSON text of a document with the attributes of columns,
// in their order.
func document(columns []string, row []any) ([]byte, error) {
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	for i, col := range columns {
		if err := enc.WriteToken(jsontext.String(col)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w", col, err)
		}
		if err := json.MarshalEncode(enc, row[i], json.Deterministic(true)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w: %w", col, err, dbimp.ErrInvalidValue)
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	return bytes.TrimSpace(out.Bytes()), nil
}

// insert creates one document for each row, in the order of the statement.
// The rows are not one transaction: the first row that fails stops the
// statement, and the rows before it stay written (D242).
func (wr *writer) insert(ctx context.Context, w *dbimp.Write) (int64, error) {
	idCol := slices.Index(w.Columns, "id")
	if idCol < 0 {
		return 0, fmt.Errorf("running INSERT INTO %s: a document needs the column id: %w", w.Table, dbimp.ErrInvalidValue)
	}
	var n int64
	for i, row := range w.Values {
		if err := ctx.Err(); err != nil {
			return n, fmt.Errorf("sending row %d of %d: %w", i+1, len(w.Values), err)
		}
		if _, err := checkID(row[idCol]); err != nil {
			return n, rowError(i, w, n, err)
		}
		key, err := wr.key(ctx, func(attr string) (any, bool) {
			j := slices.Index(w.Columns, attr)
			if j < 0 {
				return nil, false
			}
			return row[j], true
		})
		if err != nil {
			return n, rowError(i, w, n, err)
		}
		body, err := document(w.Columns, row)
		if err != nil {
			return n, rowError(i, w, n, err)
		}
		res, err := wr.send(ctx, http.MethodPost, wr.collPath()+"/docs", map[string]string{
			"Content-Type":                 "application/json",
			"X-Ms-Documentdb-Partitionkey": key,
		}, body)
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

// rowError wraps err with the row that failed, when the statement has more
// than one.
func rowError(i int, w *dbimp.Write, written int64, err error) error {
	if len(w.Values) == 1 {
		return err
	}
	return fmt.Errorf("writing row %d of %d, after %d rows that stay written: %w", i+1, len(w.Values), written, err)
}

// target reads the id and the partition key of the document that the WHERE of
// w names. The id is the condition on id, and it is also the key if the
// partition key is on /id. Another condition must be on the attribute of the
// partition key, and it gives the key. A key that an option
// names wins, and the driver then reads the container only to check a
// condition on another attribute.
func (wr *writer) target(ctx context.Context, w *dbimp.Write) (string, string, error) {
	var idv any
	var hasID bool
	others := map[string]any{}
	for _, c := range w.Where {
		if c.Column == "id" {
			idv, hasID = c.Value, true
			continue
		}
		others[c.Column] = c.Value
	}
	if !hasID {
		return "", "", fmt.Errorf("running %s %s: the WHERE must name the document with id = value: %w", w.Kind, w.Table, dbimp.ErrNotSupported)
	}
	id, err := checkID(idv)
	if err != nil {
		return "", "", err
	}
	if len(others) > 0 {
		attr, err := wr.keyAttribute(ctx)
		if err != nil {
			return "", "", err
		}
		for col := range others {
			if col != attr {
				return "", "", fmt.Errorf("running %s %s: the WHERE names the column %s, and a document is named by id and by the partition key %s only: %w", w.Kind, w.Table, col, attr, dbimp.ErrNotSupported)
			}
		}
	}
	key, err := wr.key(ctx, func(attr string) (any, bool) {
		if attr == "id" {
			return id, true
		}
		v, ok := others[attr]
		return v, ok
	})
	if err != nil {
		return "", "", err
	}
	if len(others) > 0 && wr.o.hasKey {
		// The option names a key and the WHERE names one too, so they
		// must be the same.
		want, err := keyHeader(others[wr.attr])
		if err != nil {
			return "", "", err
		}
		if want != key {
			return "", "", fmt.Errorf("running %s %s: the WHERE names the partition key %s, and the option names %s: %w", w.Kind, w.Table, want, key, dbimp.ErrInvalidValue)
		}
	}
	return id, key, nil
}

// notFound reports whether err is the HTTP 404 of a document that does not
// exist, and not of a container or a database that does not exist. The
// service answers both with HTTP 404, and the emulator tells them apart by the
// substatus 1003 where the service does not, so the driver reads the
// container when it sees a 404 (recorded: "a delete in a container that does
// not exist", and the hosted exchange "a document that does not exist").
func (wr *writer) notFound(ctx context.Context, err error) (bool, error) {
	if status(err) != http.StatusNotFound {
		return false, nil
	}
	if e, ok := errors.AsType[*Error](err); ok && e.SubStatus == 1003 {
		return false, nil
	}
	res, cerr := wr.send(ctx, http.MethodGet, wr.collPath(), nil, nil)
	switch {
	case cerr == nil:
		return true, finish(res)
	case status(cerr) == http.StatusNotFound:
		return false, nil
	}
	return false, cerr
}

// delete deletes the document that the WHERE names.
func (wr *writer) delete(ctx context.Context, w *dbimp.Write) (int64, error) {
	id, key, err := wr.target(ctx, w)
	if err != nil {
		return 0, err
	}
	res, err := wr.send(ctx, http.MethodDelete, wr.docPath(id), map[string]string{"X-Ms-Documentdb-Partitionkey": key}, nil)
	if err != nil {
		if ok, nerr := wr.notFound(ctx, err); nerr != nil {
			return 0, nerr
		} else if ok {
			return 0, nil
		}
		return 0, err
	}
	return 1, finish(res)
}

// update sets the columns of the document that the WHERE names. It sends one
// PATCH, which the server runs in one step, so that no other write is lost.
// An UPDATE of more columns than a PATCH holds, or of a column whose name has
// a / or a ~, reads the document and replaces it, with the etag that it read,
// so that a write between the two requests fails the statement with HTTP 412
// (D242).
func (wr *writer) update(ctx context.Context, w *dbimp.Write) (int64, error) {
	id, key, err := wr.target(ctx, w)
	if err != nil {
		return 0, err
	}
	if slices.Contains(w.Columns, "id") {
		return 0, fmt.Errorf("running UPDATE %s: the id of a document cannot change, so delete it and insert it again: %w", w.Table, dbimp.ErrNotSupported)
	}
	if wr.has {
		if slices.Contains(w.Columns, wr.attr) {
			return 0, fmt.Errorf("running UPDATE %s: the partition key %s of a document cannot change, so delete it and insert it again: %w", w.Table, wr.attr, dbimp.ErrNotSupported)
		}
	}
	var ok bool
	if len(w.Columns) > maxPatchOperations || slices.ContainsFunc(w.Columns, func(c string) bool { return strings.ContainsAny(c, "/~") }) {
		ok, err = wr.replace(ctx, w, id, key)
	} else {
		ok, err = wr.patch(ctx, w, id, key)
	}
	if err != nil || !ok {
		return 0, err
	}
	return 1, nil
}

// patchOperation is one operation of a PATCH (recorded: "a patch of a
// document").
type patchOperation struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// patch sends one PATCH that sets each column of w. It reports whether the
// document exists.
func (wr *writer) patch(ctx context.Context, w *dbimp.Write, id, key string) (bool, error) {
	ops := make([]patchOperation, len(w.Columns))
	for i, col := range w.Columns {
		ops[i] = patchOperation{Op: "set", Path: "/" + col, Value: w.Values[0][i]}
	}
	body, err := json.Marshal(struct {
		Operations []patchOperation `json:"operations"`
	}{ops}, json.Deterministic(true))
	if err != nil {
		return false, fmt.Errorf("writing the patch: %w: %w", err, dbimp.ErrInvalidValue)
	}
	res, err := wr.send(ctx, http.MethodPatch, wr.docPath(id), map[string]string{
		"Content-Type":                 "application/json",
		"X-Ms-Documentdb-Partitionkey": key,
	}, body)
	if err != nil {
		return wr.missing(ctx, err)
	}
	return true, finish(res)
}

// missing reports whether err means that the document does not exist, which
// is no error of an UPDATE or of a DELETE, and returns err for any other
// cause.
func (wr *writer) missing(ctx context.Context, err error) (bool, error) {
	gone, nerr := wr.notFound(ctx, err)
	switch {
	case nerr != nil:
		return false, nerr
	case gone:
		return false, nil
	}
	return false, err
}

// replace reads the document, sets the columns of w, and replaces the
// document if its etag has not changed. It reports whether the document
// exists.
func (wr *writer) replace(ctx context.Context, w *dbimp.Write, id, key string) (bool, error) {
	header := map[string]string{"X-Ms-Documentdb-Partitionkey": key}
	res, err := wr.send(ctx, http.MethodGet, wr.docPath(id), header, nil)
	if err != nil {
		return wr.missing(ctx, err)
	}
	etag := res.Header.Get("ETag")
	body, err := merge(res.Body, w.Columns, w.Values[0])
	if cerr := res.Body.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("reading the document: %w", cerr)
	}
	if err != nil {
		return false, err
	}
	put := map[string]string{
		"Content-Type":                 "application/json",
		"X-Ms-Documentdb-Partitionkey": key,
	}
	if etag != "" {
		put["If-Match"] = etag
	}
	res, err = wr.send(ctx, http.MethodPut, wr.docPath(id), put, body)
	if err != nil {
		return wr.missing(ctx, err)
	}
	return true, finish(res)
}

// merge reads a document from r and returns it with the columns set to the
// values. It keeps the order of the attributes, adds a column that the
// document lacks at the end, and leaves out the system attributes.
func merge(r io.Reader, columns []string, values []any) ([]byte, error) {
	dec := jsontext.NewDecoder(r)
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '{' {
		return nil, fmt.Errorf("reading the document: it is not an object: %w", dbimp.ErrInvalidValue)
	}
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	done := make([]bool, len(columns))
	write := func(name string, v any) error {
		if err := enc.WriteToken(jsontext.String(name)); err != nil {
			return fmt.Errorf("writing the attribute %s: %w", name, err)
		}
		if err := json.MarshalEncode(enc, v, json.Deterministic(true)); err != nil {
			return fmt.Errorf("writing the attribute %s: %w: %w", name, err, dbimp.ErrInvalidValue)
		}
		return nil
	}
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil, fmt.Errorf("reading the document: %w", err)
		}
		name := tok.String()
		val, err := dec.ReadValue()
		if err != nil {
			return nil, fmt.Errorf("reading the attribute %s: %w", name, err)
		}
		switch i := slices.Index(columns, name); {
		case i >= 0:
			done[i] = true
			if err := write(name, values[i]); err != nil {
				return nil, err
			}
		case slices.Contains(systemAttributes, name):
		default:
			if err := enc.WriteToken(jsontext.String(name)); err != nil {
				return nil, fmt.Errorf("writing the attribute %s: %w", name, err)
			}
			if err := enc.WriteValue(val); err != nil {
				return nil, fmt.Errorf("writing the attribute %s: %w", name, err)
			}
		}
	}
	for i, col := range columns {
		if done[i] {
			continue
		}
		if err := write(col, values[i]); err != nil {
			return nil, err
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	return bytes.TrimSpace(out.Bytes()), nil
}
