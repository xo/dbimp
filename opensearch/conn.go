package opensearch

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"

	"github.com/xo/dbimp"
)

// conn is one connection. It holds nothing on the server, because the SQL
// plugin has no sessions and no transactions.
type conn struct {
	c *Connector
	// release is the release of the server, from the header
	// X-OpenSearch-Version of an answer, and "" until one carried it.
	release string
}

// ensure the interfaces.
var (
	_ driver.QueryerContext     = (*conn)(nil)
	_ driver.ExecerContext      = (*conn)(nil)
	_ driver.ConnPrepareContext = (*conn)(nil)
	_ driver.ConnBeginTx        = (*conn)(nil)
	_ driver.NamedValueChecker  = (*conn)(nil)
	_ driver.Pinger             = (*conn)(nil)
)

// CheckNamedValue satisfies driver.NamedValueChecker. It keeps an Option,
// which the statement takes out (D109), a uint64, which the driver refuses
// above the range of int64 itself (D168), where database/sql refuses
// every uint64 with its high bit set, and a date, a time of day and a local
// timestamp of the root package, which the driver writes as literals of their
// own types (D138). A nil pointer that implements
// driver.Valuer becomes nil. It hands every other value to the default
// converter of database/sql.
func (c *conn) CheckNamedValue(nv *driver.NamedValue) error {
	if dbimp.IsOption[options](nv.Value) {
		return nil
	}
	if v, ok := nv.Value.(uint64); ok {
		if v > math.MaxInt64 {
			return fmt.Errorf("binding the argument %d: %d is above the range of a long: %w", nv.Ordinal, v, dbimp.ErrNotSupported)
		}
		nv.Value = int64(v)
		return nil
	}
	switch nv.Value.(type) {
	case dbimp.Date, dbimp.LocalTime, dbimp.LocalDateTime:
		// The driver writes each as a literal of its own type, and database/sql
		// turns it into text through Value.
		return nil
	}
	if v, ok := nv.Value.(driver.Valuer); ok {
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && rv.IsNil() {
			nv.Value = nil
			return nil
		}
	}
	return driver.ErrSkip
}

// QueryContext satisfies driver.QueryerContext. It answers SELECT version()
// itself (D181).
func (c *conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if dbimp.IsVersionQuery(query) {
		// An option does not apply to this statement, and an argument that
		// is left over goes to the normal path, which refuses it.
		if _, rest := resolve(ctx, &c.c.cfg, args); len(rest) == 0 {
			return c.version(ctx)
		}
	}
	r, err := c.query(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// ExecContext satisfies driver.ExecerContext. An INSERT, an UPDATE or a DELETE
// runs as the requests on a document that D243 lists, because SQL in
// OpenSearch takes no write (D163). Any other statement goes to the SQL plugin,
// and ExecContext reads its result to its end, so a statement that the plugin
// refuses fails with the error of the server.
func (c *conn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if dbimp.IsWrite(query) {
		return c.write(ctx, query, args)
	}
	r, err := c.query(ctx, query, args)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for {
		if err := r.NextRow(); err != nil {
			if errors.Is(err, io.EOF) {
				return result{}, nil
			}
			return nil, err
		}
	}
}

// PrepareContext satisfies driver.ConnPrepareContext. The statement is sent
// when it runs, with its arguments.
func (c *conn) PrepareContext(_ context.Context, query string) (driver.Stmt, error) {
	return &stmt{c: c, query: query}, nil
}

// Prepare satisfies driver.Conn.
func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return &stmt{c: c, query: query}, nil
}

// Begin satisfies driver.Conn. database/sql calls BeginTx.
func (c *conn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("beginning a transaction without a context: %w", dbimp.ErrNotSupported)
}

// BeginTx satisfies driver.ConnBeginTx. OpenSearch has no transactions (D20
// and D168).
func (c *conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return nil, fmt.Errorf("beginning a transaction: OpenSearch has none: %w", dbimp.ErrNotSupported)
}

// Close satisfies driver.Conn. A connection holds nothing to close on the
// server.
func (c *conn) Close() error {
	return nil
}

// Ping satisfies driver.Pinger. It runs SELECT 1, which checks the
// credentials, as each principal. GET / needs the cluster privilege
// cluster:monitor/main, so the ordinary user cannot ping with it (measured).
func (c *conn) Ping(ctx context.Context) error {
	_, err := c.ExecContext(ctx, "SELECT 1", nil)
	return err
}

// query sends the statement with its arguments written into it, and reads its
// answer up to its first row. A plain SELECT carries the page size (D168).
func (c *conn) query(ctx context.Context, query string, args []driver.NamedValue) (*rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("sending the query: %w", err)
	}
	o, args := resolve(ctx, &c.c.cfg, args)
	if err := o.check(); err != nil {
		return nil, err
	}
	text, err := bind(query, args)
	if err != nil {
		return nil, err
	}
	req := request{Query: text}
	if plainSelect(text) {
		req.FetchSize = o.fetchSize
	}
	body, err := dbimp.MarshalParams(req, o.params)
	if err != nil {
		return nil, fmt.Errorf("writing the request: %w", err)
	}
	res, err := c.c.post(ctx, sqlPath, body, true)
	if err != nil {
		return nil, err
	}
	if release := releaseOf(res.Header); release != "" {
		c.release = release
	}
	r := newRows(ctx, c.c, res.Body)
	r.describe = describe(text)
	// An error in the first page comes before any row, so it does not wrap
	// dbimp.ErrIncomplete (D107).
	if err := r.beginPage(); err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

// stmt is a prepared statement, which runs as its text each time.
type stmt struct {
	c     *conn
	query string
}

// ensure the interfaces.
var (
	_ driver.StmtQueryContext = (*stmt)(nil)
	_ driver.StmtExecContext  = (*stmt)(nil)
)

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }

func (s *stmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, fmt.Errorf("running a statement without a context: %w", dbimp.ErrNotSupported)
}

func (s *stmt) Query([]driver.Value) (driver.Rows, error) {
	return nil, fmt.Errorf("running a statement without a context: %w", dbimp.ErrNotSupported)
}

func (s *stmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return s.c.ExecContext(ctx, s.query, args)
}

func (s *stmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return s.c.QueryContext(ctx, s.query, args)
}

// result is the result of a statement that runs with Exec in the SQL plugin.
// SQL in OpenSearch changes no rows, and has no id of an insert. A statement
// of INSERT, UPDATE or DELETE has a rowsResult instead (D243).
type result struct{}

// LastInsertId satisfies driver.Result.
func (result) LastInsertId() (int64, error) {
	return 0, fmt.Errorf("reading the id of the last insert: SQL in OpenSearch takes no insert: %w", dbimp.ErrNotSupported)
}

// RowsAffected satisfies driver.Result.
func (result) RowsAffected() (int64, error) {
	return 0, fmt.Errorf("reading the rows affected: SQL in OpenSearch changes no rows: %w", dbimp.ErrNotSupported)
}
