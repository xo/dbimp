package solr

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/cockroachdb/apd/v3"

	"github.com/xo/dbimp"
)

// versionField is the field that holds the version of a document. A write
// that names it makes the server check the document first (D243, measured).
const versionField = "_version_"

// The values of the field _version_ that a write sends. The server reads a
// version of -1 as "the document must not exist", and a version of 1 as "the
// document must exist, with any version" (measured on 9.9.0 to 10.1.0). Each
// one answers HTTP 409 when the check fails, so a statement learns from one
// request whether it changed a document.
const (
	versionAbsent  = -1
	versionPresent = 1
)

// result is the result of a statement that the driver ran as a write, or of
// one that the SQL handler ran. The SQL handler reports no rows.
type result struct {
	rows  int64
	known bool
}

// LastInsertId satisfies driver.Result. The id of a document is the text of
// its unique key, so no integer is the id of the last insert (D243).
func (result) LastInsertId() (int64, error) {
	return 0, fmt.Errorf("reading the id of the last insert: the id of a document is text: %w", dbimp.ErrNotSupported)
}

// RowsAffected satisfies driver.Result. It counts the documents that the
// statement added, changed or deleted. An UPDATE or a DELETE of a document that
// does not exist counts none, and is no error. A statement that the SQL
// handler ran reports no count.
func (r result) RowsAffected() (int64, error) {
	if !r.known {
		return 0, fmt.Errorf("reading the rows affected: the SQL handler of Solr reports no rows: %w", dbimp.ErrNotSupported)
	}
	return r.rows, nil
}

// write runs an INSERT, an UPDATE or a DELETE, which dbimp.ParseWrite reads, as
// the requests of the update handler that D243 lists. The table of the
// statement is the collection.
func (c *conn) write(ctx context.Context, statement string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("sending the statement: %w", err)
	}
	o, args := resolve(ctx, &c.c.cfg, args)
	if o.readonly {
		return nil, fmt.Errorf("running the statement: the option WithReadonly asks that the statement write nothing: %w", dbimp.ErrInvalidValue)
	}
	if err := o.checkTimeout(); err != nil {
		return nil, err
	}
	w, err := dbimp.ParseWrite(statement, args)
	if err != nil {
		return nil, fmt.Errorf("running the statement: %w", err)
	}
	if w.Schema != "" {
		return nil, fmt.Errorf("running %s %s.%s: Solr has no schema before the table, and the table is the collection: %w", w.Kind, w.Schema, w.Table, dbimp.ErrNotSupported)
	}
	var n int64
	switch w.Kind {
	case dbimp.WriteInsert:
		n, err = c.insert(ctx, w)
	case dbimp.WriteUpdate:
		n, err = c.update(ctx, w)
	case dbimp.WriteDelete:
		n, err = c.delete(ctx, w)
	default:
		return nil, fmt.Errorf("running the statement: it has the kind %d: %w", int(w.Kind), dbimp.ErrNotSupported)
	}
	if err != nil {
		return nil, err
	}
	return result{rows: n, known: true}, nil
}

// insert adds one document for each row, in the order of the statement. The
// rows are not one transaction. A request that holds several documents leaves
// the documents before the failing one in the index, and the server reports
// no count (measured), so the driver sends one request for each row, and the
// first row that fails stops the statement. The rows before it stay added, and
// the error says how many (D243). The last request commits, so that a SELECT
// after the statement sees every row.
func (c *conn) insert(ctx context.Context, w *dbimp.Write) (int64, error) {
	if slices.Contains(w.Columns, versionField) {
		return 0, fmt.Errorf("running INSERT INTO %s: the column %s belongs to the driver, which sets it to refuse a document that exists: %w", w.Table, versionField, dbimp.ErrInvalidValue)
	}
	var n int64
	for i, row := range w.Values {
		if err := ctx.Err(); err != nil {
			return n, c.stopped(ctx, w, i, n, fmt.Errorf("sending row %d of %d: %w", i+1, len(w.Values), err))
		}
		body, err := document(w.Columns, row, versionAbsent)
		if err != nil {
			return n, c.stopped(ctx, w, i, n, err)
		}
		if err := c.c.update(ctx, w.Table, i == len(w.Values)-1, body); err != nil {
			return n, c.stopped(ctx, w, i, n, err)
		}
		n++
	}
	return n, nil
}

// stopped returns the error of the row i of an INSERT that failed, after n rows
// that the statement added. The rows wait for a commit, so the driver commits
// them, and then they are as visible as the count in the error says. A statement
// of one row adds nothing when it fails, and the error stays as it is.
func (c *conn) stopped(ctx context.Context, w *dbimp.Write, i int, n int64, err error) error {
	if len(w.Values) == 1 {
		return err
	}
	err = fmt.Errorf("writing row %d of %d, after %d rows that stay written: %w", i+1, len(w.Values), n, err)
	if n == 0 {
		return err
	}
	if cerr := c.c.commit(ctx, w.Table); cerr != nil {
		return errors.Join(err, fmt.Errorf("committing the %d rows that stay written, which a later commit shows: %w", n, cerr))
	}
	return err
}

// update sets the columns of the document that the WHERE names. It sends one
// request with an atomic update, which the server runs on the document in one
// step, so no other write is lost. The version 1 makes the server refuse a
// document that does not exist, and the answer HTTP 409 then means that the
// statement changed no row (D243).
func (c *conn) update(ctx context.Context, w *dbimp.Write) (int64, error) {
	key, id, err := c.target(ctx, w)
	if err != nil {
		return 0, err
	}
	for _, col := range w.Columns {
		switch {
		case strings.EqualFold(col, key.name):
			return 0, fmt.Errorf("running UPDATE %s: the id of a document cannot change, so delete it and add it again: %w", w.Table, dbimp.ErrNotSupported)
		case col == versionField:
			return 0, fmt.Errorf("running UPDATE %s: the column %s belongs to the driver, which sets it to refuse a document that does not exist: %w", w.Table, versionField, dbimp.ErrInvalidValue)
		}
	}
	if len(key.lossy) > 0 {
		return 0, fmt.Errorf("running UPDATE %s: an atomic update drops the value of a field that is indexed and neither stored nor in docValues, and the collection has %s: %w", w.Table, strings.Join(key.lossy, ", "), dbimp.ErrNotSupported)
	}
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	err = errors.Join(
		enc.WriteToken(jsontext.BeginArray),
		enc.WriteToken(jsontext.BeginObject),
		enc.WriteToken(jsontext.String(key.name)),
		enc.WriteToken(jsontext.String(id)),
		enc.WriteToken(jsontext.String(versionField)),
		enc.WriteToken(jsontext.Int(versionPresent)),
	)
	if err != nil {
		return 0, fmt.Errorf("writing the update: %w", err)
	}
	for i, col := range w.Columns {
		v, err := fieldValue(w.Values[0][i])
		if err != nil {
			return 0, fmt.Errorf("writing the column %s: %w", col, err)
		}
		err = errors.Join(
			enc.WriteToken(jsontext.String(col)),
			enc.WriteToken(jsontext.BeginObject),
			enc.WriteToken(jsontext.String("set")),
			json.MarshalEncode(enc, v, json.Deterministic(true)),
			enc.WriteToken(jsontext.EndObject),
		)
		if err != nil {
			return 0, fmt.Errorf("writing the column %s: %w: %w", col, err, dbimp.ErrInvalidValue)
		}
	}
	err = errors.Join(enc.WriteToken(jsontext.EndObject), enc.WriteToken(jsontext.EndArray))
	if err != nil {
		return 0, fmt.Errorf("writing the update: %w", err)
	}
	return c.changed(c.c.update(ctx, w.Table, true, bytes.TrimSpace(out.Bytes())))
}

// delete deletes the document that the WHERE names. The version 1 makes the
// server refuse a document that does not exist, as for UPDATE.
func (c *conn) delete(ctx context.Context, w *dbimp.Write) (int64, error) {
	_, id, err := c.target(ctx, w)
	if err != nil {
		return 0, err
	}
	body, err := json.Marshal(map[string]any{"delete": map[string]any{"id": id, versionField: versionPresent}}, json.Deterministic(true))
	if err != nil {
		return 0, fmt.Errorf("writing the delete: %w", err)
	}
	return c.changed(c.c.update(ctx, w.Table, true, body))
}

// changed returns the count of a statement that checks the version of a
// document. HTTP 409 is the answer for a document that does not exist, and the
// statement then affected no row.
func (c *conn) changed(err error) (int64, error) {
	if serr, ok := errors.AsType[*Error](err); ok && serr.HTTPStatus == http.StatusConflict {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return 1, nil
}

// target returns the layout of the collection that the statement names and the
// id of its document. The WHERE must be one condition, on the unique key of
// the schema, which the SQL layer matches without regard to case, so the driver
// does too.
func (c *conn) target(ctx context.Context, w *dbimp.Write) (*layout, string, error) {
	l, err := c.layout(ctx, w.Table)
	if err != nil {
		return nil, "", err
	}
	if len(w.Where) != 1 || !strings.EqualFold(w.Where[0].Column, l.name) {
		return nil, "", fmt.Errorf("running %s %s: the WHERE must be one condition, %s = value, on the unique key of the collection, because a document is named by its id only: %w", w.Kind, w.Table, l.name, dbimp.ErrNotSupported)
	}
	id, err := keyText(w.Where[0].Value)
	if err != nil {
		return nil, "", err
	}
	return l, id, nil
}

// keyText returns the text of an id. An id is a string, an integer or a UUID,
// and it is not empty.
func keyText(v any) (string, error) {
	var id string
	switch v := v.(type) {
	case string:
		id = v
	case int64:
		id = strconv.FormatInt(v, 10)
	case uuid.UUID:
		id = v.String()
	default:
		return "", fmt.Errorf("reading the id: it is %T, and the id of a document is a string or an integer: %w", v, dbimp.ErrInvalidValue)
	}
	if id == "" {
		return "", fmt.Errorf("reading the id: it is empty: %w", dbimp.ErrInvalidValue)
	}
	return id, nil
}

// document returns the JSON text of an array with one document, which holds
// the fields of columns in their order, and the version.
func document(columns []string, row []any, version int) ([]byte, error) {
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	if err := errors.Join(enc.WriteToken(jsontext.BeginArray), enc.WriteToken(jsontext.BeginObject)); err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	for i, col := range columns {
		v, err := fieldValue(row[i])
		if err != nil {
			return nil, fmt.Errorf("writing the column %s: %w", col, err)
		}
		if err := enc.WriteToken(jsontext.String(col)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w", col, err)
		}
		if err := json.MarshalEncode(enc, v, json.Deterministic(true)); err != nil {
			return nil, fmt.Errorf("writing the column %s: %w: %w", col, err, dbimp.ErrInvalidValue)
		}
	}
	err := errors.Join(
		enc.WriteToken(jsontext.String(versionField)),
		enc.WriteToken(jsontext.Int(int64(version))),
		enc.WriteToken(jsontext.EndObject),
		enc.WriteToken(jsontext.EndArray),
	)
	if err != nil {
		return nil, fmt.Errorf("writing the document: %w", err)
	}
	return bytes.TrimSpace(out.Bytes()), nil
}

// fieldValue returns v as a value that json writes as the JSON value that Solr
// reads for a field. A value of the statement is one of the types that
// dbimp.Write names, or an argument.
//
// Solr reads an object as a child document or as an atomic update, so the
// driver refuses a JSON literal that holds one. It reads the text NaN and
// Infinity as the numbers of a float field, as the tests of D166 add them.
func fieldValue(v any) (any, error) {
	switch v := v.(type) {
	case nil, string, bool, int64:
		return v, nil
	case float64:
		switch {
		case math.IsNaN(v):
			return "NaN", nil
		case math.IsInf(v, 1):
			return "Infinity", nil
		case math.IsInf(v, -1):
			return "-Infinity", nil
		}
		return v, nil
	case *apd.Decimal:
		if v == nil {
			return nil, nil
		}
		return decimal(v)
	case apd.Decimal:
		return decimal(&v)
	case []byte:
		return base64.StdEncoding.EncodeToString(v), nil
	case time.Time:
		return v.UTC().Format(time.RFC3339Nano), nil
	case dbimp.Date:
		return v.In(time.UTC).Format(time.RFC3339Nano), nil
	case dbimp.LocalDateTime:
		return v.In(time.UTC).Format(time.RFC3339Nano), nil
	case uuid.UUID:
		return v.String(), nil
	case jsontext.Value:
		return v, noObject(v)
	}
	return nil, fmt.Errorf("writing a %T as a field: %w", v, dbimp.ErrNotSupported)
}

// decimal returns d as a JSON number with all its digits.
func decimal(d *apd.Decimal) (any, error) {
	if d.Form != apd.Finite {
		return nil, fmt.Errorf("writing %s as a field: JSON has no such number: %w", d.String(), dbimp.ErrNotSupported)
	}
	return jsontext.Value(d.String()), nil
}

// noObject returns an error if v is, or holds, a JSON object.
func noObject(v jsontext.Value) error {
	dec := jsontext.NewDecoder(bytes.NewReader(v))
	for {
		tok, err := dec.ReadToken()
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return fmt.Errorf("reading the JSON value: %w: %w", err, dbimp.ErrInvalidValue)
		case tok.Kind() == '{':
			return fmt.Errorf("writing a JSON object as a field: Solr reads it as a child document or as an atomic update: %w", dbimp.ErrNotSupported)
		}
	}
}

// layout is what a connection knows of the fields of one collection that a
// write needs. It comes from the luke handler, which both principals can read
// (measured), and a connection keeps it as it keeps the schemas of its
// tables (D166).
type layout struct {
	// name is the name of the unique key field.
	name string
	// lossy names the fields that an atomic update drops: those that are
	// indexed and neither stored nor in docValues, and that no copy field
	// fills. The server keeps no value of such a field, so it cannot copy the
	// value into the document that the update writes (measured).
	lossy []string
}

// fieldFlags is the part of a field in the answer of the luke handler that the
// driver reads for a write. flags is one letter for each flag that is set, and
// a dash for each that is not: I indexed, S stored and D docValues.
type fieldFlags struct {
	Flags       string   `json:"flags"`
	CopySources []string `json:"copySources"`
}

// lukeLayout is the part of the answer of the luke handler that a write reads.
type lukeLayout struct {
	Schema struct {
		UniqueKeyField string                `json:"uniqueKeyField"`
		Fields         map[string]fieldFlags `json:"fields"`
		DynamicFields  map[string]fieldFlags `json:"dynamicFields"`
	} `json:"schema"`
}

// lossyField reports whether an atomic update drops the values of a field. A
// field of the server, which starts with an underscore, has no value that a
// statement wrote.
func lossyField(name string, f fieldFlags) bool {
	return !strings.HasPrefix(name, "_") &&
		strings.Contains(f.Flags, "I") &&
		!strings.Contains(f.Flags, "S") &&
		!strings.Contains(f.Flags, "D") &&
		len(f.CopySources) == 0
}

// layout returns the layout of the collection, which it reads once for each
// connection.
func (c *conn) layout(ctx context.Context, collection string) (*layout, error) {
	if l, ok := c.layouts[collection]; ok {
		return l, nil
	}
	res, err := c.c.luke(ctx, collection)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var l lukeLayout
	if err := json.UnmarshalRead(res.Body, &l, jsontext.AllowDuplicateNames(true)); err != nil {
		return nil, fmt.Errorf("reading the unique key of %s: %w", collection, err)
	}
	out := &layout{name: l.Schema.UniqueKeyField}
	if out.name == "" {
		return nil, fmt.Errorf("reading the unique key of %s: the schema names none, and a document is named by its unique key: %w", collection, dbimp.ErrNotSupported)
	}
	for _, fields := range []map[string]fieldFlags{l.Schema.Fields, l.Schema.DynamicFields} {
		for name, f := range fields {
			if lossyField(name, f) {
				out.lossy = append(out.lossy, name)
			}
		}
	}
	slices.Sort(out.lossy)
	if c.layouts == nil {
		c.layouts = map[string]*layout{}
	}
	c.layouts[collection] = out
	return out, nil
}

// update sends the body to the update handler of the collection, and commits if
// commit is true, so that a SELECT after it sees the change. It reads the answer
// to its end. An answer with a status that is not 2xx is an *Error, and HTTP 409
// is the answer of a version check that failed.
func (c *Connector) update(ctx context.Context, collection string, commit bool, body []byte) error {
	var q url.Values
	if commit {
		q = url.Values{"commit": {"true"}}
	}
	res, err := c.send(ctx, http.MethodPost, "/solr/"+url.PathEscape(collection)+"/update", q, bytes.NewReader(body), "application/json")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		return fmt.Errorf("reading the answer of the update: %w", err)
	}
	return nil
}

// commit sends a commit to the update handler of the collection.
func (c *Connector) commit(ctx context.Context, collection string) error {
	return c.update(ctx, collection, false, []byte(`{"commit":{}}`))
}
