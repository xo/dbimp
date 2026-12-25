package cosmos_test

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/cosmos"
)

// execWrite runs a statement that writes through the driver, as the master key,
// and returns the number of rows that it affected. It runs the statement again
// after HTTP 429, because a container with a small throughput refuses a request
// that arrives too soon after a burst, and the request did not run.
func execWrite(t *testing.T, db *sql.DB, statement string, args ...any) (int64, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	for {
		res, err := db.ExecContext(ctx, statement, args...)
		if cerr, ok := errors.AsType[*cosmos.Error](err); ok && cerr.HTTPStatus == http.StatusTooManyRequests {
			select {
			case <-ctx.Done():
				return 0, err
			case <-time.After(max(cerr.RetryAfter, 100*time.Millisecond)):
				continue
			}
		}
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
		return n, nil
	}
}

// mustExec is execWrite that fails the test for an error, and for a number of
// rows that is not want.
func mustExec(t *testing.T, db *sql.DB, want int64, statement string, args ...any) {
	t.Helper()
	n, err := execWrite(t, db, statement, args...)
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
	if n != want {
		t.Fatalf("%s affected %d rows, want %d", statement, n, want)
	}
}

// stored reads one document of the container through the REST API, with its
// partition key, and returns it as a map. It returns nil when the document does
// not exist.
func stored(t *testing.T, a *account, coll, id string, key any) map[string]any {
	t.Helper()
	status, _, body := a.rest(t, http.MethodGet, collPath(coll)+"/docs/"+id, pk(key), nil)
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil
	default:
		t.Fatalf("reading %s of %s: HTTP %d %s", id, coll, status, body)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("reading %s of %s: %v", id, coll, err)
	}
	for _, k := range []string{"_rid", "_self", "_etag", "_attachments", "_ts"} {
		delete(doc, k)
	}
	return doc
}

// TestIntegrationWrite holds D242 on the emulator: INSERT, UPDATE and DELETE
// reach the server as the requests of a document, and the documents that the
// server holds afterwards are what the statements said. It reads each document
// back with the REST API, as the server stored it, and through a SELECT of the
// driver.
func TestIntegrationWrite(t *testing.T) {
	a := getAccount(t, envEmulator)
	a.container(t, "writes", nil)
	// A container whose key is not /pk, so that the driver must learn the path.
	a.container(t, "tenants", map[string]any{"partitionKey": map[string]any{"paths": []string{"/tenant"}, "kind": "Hash"}})
	db := a.open(t, "writes")
	tenants := a.open(t, "tenants")

	t.Run("insert", func(t *testing.T) {
		mustExec(t, db, 1, `INSERT INTO writes (id, pk, n, f, s, b, z) VALUES ('d1', 'a', 7, 1.5, 'it''s', true, NULL)`)
		want := map[string]any{"id": "d1", "pk": "a", "n": float64(7), "f": 1.5, "s": "it's", "b": true, "z": nil}
		if got := stored(t, a, "writes", "d1", "a"); !reflect.DeepEqual(got, want) {
			t.Errorf("d1 is %v, want %v", got, want)
		}
		// The driver reads the values back as D190 types them.
		cols, rows := query(t, db, "SELECT c.n, c.f, c.s, c.b, c.z FROM c WHERE c.id = 'd1'", cosmos.WithPartitionKey("a"))
		got := byName(t, cols, rows, "n", "f", "s", "b", "z")
		if w := [][]any{{int64(7), 1.5, "it's", true, nil}}; !reflect.DeepEqual(got, w) {
			t.Errorf("the row is %v, want %v", got, w)
		}
		// A document that exists is a conflict, and nothing changes.
		_, err := execWrite(t, db, `INSERT INTO writes (id, pk, n) VALUES ('d1', 'a', 99)`)
		if cerr, ok := errors.AsType[*cosmos.Error](err); !ok || cerr.HTTPStatus != http.StatusConflict {
			t.Errorf("a second insert gave %v, want an *Error of HTTP 409", err)
		}
		if got := stored(t, a, "writes", "d1", "a"); got["n"] != float64(7) {
			t.Errorf("d1 is %v after the conflict, want n 7", got)
		}
	})

	t.Run("insert of values of every type", func(t *testing.T) {
		mustExec(t, db, 1, `INSERT INTO writes (id, pk, big, o, a) VALUES ('d2', 'a', 12345678901234567890, {"k": {"j": [1, 2.50, null]}}, [1, "x", {"y": true}])`)
		// The number that is too large for int64 keeps all its digits in the
		// stored document. The emulator answers a query with a double
		// (1.2345678901234567e+19), so the check reads the document itself.
		if _, _, body := a.rest(t, http.MethodGet, collPath("writes")+"/docs/d2", pk("a"), nil); !strings.Contains(string(body), "12345678901234567890") {
			t.Errorf("the stored d2 is %s, want big to keep all its digits", body)
		}
		got := stored(t, a, "writes", "d2", "a")
		if want := map[string]any{"k": map[string]any{"j": []any{float64(1), 2.5, nil}}}; !reflect.DeepEqual(got["o"], want) {
			t.Errorf("o is %v, want %v", got["o"], want)
		}
		if want := []any{float64(1), "x", map[string]any{"y": true}}; !reflect.DeepEqual(got["a"], want) {
			t.Errorf("a is %v, want %v", got["a"], want)
		}
	})

	t.Run("insert with arguments", func(t *testing.T) {
		const hostile = "q'); DELETE FROM writes WHERE id = 'd1' --"
		mustExec(t, db, 2, `INSERT INTO writes (id, pk, s, n) VALUES (?, @key, ?, 1), ('d4', @key, @s, 2)`,
			"d3", sql.Named("key", "a"), hostile, sql.Named("s", hostile))
		for _, id := range []string{"d3", "d4"} {
			if got := stored(t, a, "writes", id, "a"); got["s"] != hostile {
				t.Errorf("%s is %v, want s to be the text of the argument", id, got)
			}
		}
		// The statement that the text spells out did not run.
		if got := stored(t, a, "writes", "d1", "a"); got == nil {
			t.Error("d1 is gone, so the text of an argument ran as a statement")
		}
	})

	t.Run("insert with keys of each type", func(t *testing.T) {
		mustExec(t, db, 3, `INSERT INTO writes (id, pk) VALUES ('k5', 5), ('kt', true), ('kn', NULL)`)
		for id, key := range map[string]any{"k5": float64(5), "kt": true, "kn": nil} {
			if got := stored(t, a, "writes", id, key); got == nil || got["pk"] != key {
				t.Errorf("%s is %v, want the key %v", id, got, key)
			}
		}
	})

	t.Run("insert with an id that has odd characters", func(t *testing.T) {
		mustExec(t, db, 2, `INSERT INTO writes (id, pk, n) VALUES ('a b', 'a', 1), ('été', 'a', 1)`)
		mustExec(t, db, 1, `UPDATE writes SET n = 2 WHERE id = 'a b' AND pk = 'a'`)
		mustExec(t, db, 1, `DELETE FROM writes WHERE id = 'été' AND pk = 'a'`)
		if got := stored(t, a, "writes", "a%20b", "a"); got["n"] != float64(2) {
			t.Errorf("'a b' is %v, want n 2", got)
		}
		if got := stored(t, a, "writes", "%C3%A9t%C3%A9", "a"); got != nil {
			t.Errorf("'été' is %v, want it deleted", got)
		}
	})

	t.Run("insert of rows that are not one transaction", func(t *testing.T) {
		_, err := execWrite(t, db, `INSERT INTO writes (id, pk) VALUES ('m1', 'a'), ('d1', 'a'), ('m2', 'a')`)
		if cerr, ok := errors.AsType[*cosmos.Error](err); !ok || cerr.HTTPStatus != http.StatusConflict {
			t.Fatalf("Exec = %v, want an *Error of HTTP 409", err)
		}
		if stored(t, a, "writes", "m1", "a") == nil {
			t.Error("m1 is not written, want the row before the failure to stay")
		}
		if stored(t, a, "writes", "m2", "a") != nil {
			t.Error("m2 is written, want the statement to stop at the failure")
		}
	})

	t.Run("update", func(t *testing.T) {
		mustExec(t, db, 1, `UPDATE writes SET n = 8, s = NULL, o = {"q": [1, 2]}, added = 'v' WHERE id = 'd1' AND pk = 'a'`)
		want := map[string]any{"id": "d1", "pk": "a", "n": float64(8), "f": 1.5, "s": nil, "b": true, "z": nil, "o": map[string]any{"q": []any{float64(1), float64(2)}}, "added": "v"}
		if got := stored(t, a, "writes", "d1", "a"); !reflect.DeepEqual(got, want) {
			t.Errorf("d1 is %v, want %v", got, want)
		}
		// A key from an option, and a statement that matches no document.
		mustExec(t, db, 1, `UPDATE writes SET n = 9 WHERE id = 'd1'`, cosmos.WithPartitionKey("a"))
		mustExec(t, db, 0, `UPDATE writes SET n = 1 WHERE id = 'nope' AND pk = 'a'`)
		mustExec(t, db, 0, `UPDATE writes SET n = 1 WHERE id = 'd1' AND pk = 'other'`)
		if got := stored(t, a, "writes", "d1", "a"); got["n"] != float64(9) {
			t.Errorf("d1 is %v, want n 9", got)
		}
		// The key and the id cannot change.
		for _, s := range []string{
			`UPDATE writes SET pk = 'b' WHERE id = 'd1' AND pk = 'a'`,
			`UPDATE writes SET id = 'd9' WHERE id = 'd1' AND pk = 'a'`,
		} {
			if _, err := execWrite(t, db, s); !errors.Is(err, dbimp.ErrNotSupported) {
				t.Errorf("Exec(%q) = %v, want %v", s, err, dbimp.ErrNotSupported)
			}
		}
		// With an option, the server refuses the change of the key (recorded:
		// "a patch of the partition key attribute"). The emulator release
		// EN20260907 takes the patch, so the test uses a document of its own,
		// and it accepts either answer. A refusal must be an HTTP 400.
		mustExec(t, db, 1, `INSERT INTO writes (id, pk, n) VALUES ('k1', 'a', 1)`)
		if _, err := execWrite(t, db, `UPDATE writes SET pk = 'b' WHERE id = 'k1'`, cosmos.WithPartitionKey("a")); err != nil && status(err) != http.StatusBadRequest {
			t.Errorf("a change of the key with an option gave %v, want no error or an *Error of HTTP 400", err)
		}
	})

	t.Run("update that replaces the document", func(t *testing.T) {
		// More than 10 columns do not fit in a patch (recorded: "a patch of 11
		// operations"), so the driver reads the document and replaces it.
		mustExec(t, db, 1, `INSERT INTO writes (id, pk, keep, n) VALUES ('r1', 'a', {"deep": [1, 2]}, 1)`)
		mustExec(t, db, 1, `UPDATE writes SET n = 100, c1 = 1, c2 = 2, c3 = 3, c4 = 4, c5 = 5, c6 = 6, c7 = 7, c8 = 8, c9 = 9, c10 = 10 WHERE id = 'r1' AND pk = 'a'`)
		got := stored(t, a, "writes", "r1", "a")
		if got["n"] != float64(100) || got["c10"] != float64(10) || !reflect.DeepEqual(got["keep"], map[string]any{"deep": []any{float64(1), float64(2)}}) || len(got) != 14 {
			t.Errorf("r1 is %v, want 14 attributes, n 100, c10 10 and keep unchanged", got)
		}
		// A name with a slash is not a name for a patch.
		mustExec(t, db, 1, `UPDATE writes SET "p/q" = 1, "t~u" = 2 WHERE id = 'r1' AND pk = 'a'`)
		if got := stored(t, a, "writes", "r1", "a"); got["p/q"] != float64(1) || got["t~u"] != float64(2) {
			t.Errorf("r1 is %v, want the names p/q and t~u", got)
		}
		mustExec(t, db, 0, `UPDATE writes SET "p/q" = 1 WHERE id = 'nope' AND pk = 'a'`)
	})

	t.Run("delete", func(t *testing.T) {
		mustExec(t, db, 1, `DELETE FROM writes WHERE id = 'd3' AND pk = 'a'`)
		mustExec(t, db, 0, `DELETE FROM writes WHERE id = 'd3' AND pk = 'a'`)
		mustExec(t, db, 0, `DELETE FROM writes WHERE id = 'd4' AND pk = 'other'`)
		mustExec(t, db, 1, `DELETE FROM writes WHERE id = 'd4'`, cosmos.WithPartitionKey("a"))
		mustExec(t, db, 1, `DELETE FROM writes WHERE id = ? AND pk = ?`, "kn", nil)
		mustExec(t, db, 1, `DELETE FROM writes WHERE id = 'k5' AND pk = 5`)
		if stored(t, a, "writes", "d3", "a") != nil || stored(t, a, "writes", "d4", "a") != nil {
			t.Error("d3 or d4 is still there")
		}
		if got := scalar(t, db, "SELECT VALUE COUNT(1) FROM c WHERE c.id IN ('d3', 'd4', 'kn', 'k5')"); got != int64(0) {
			t.Errorf("the count of the documents that were deleted is %v, want 0", got)
		}
	})

	t.Run("a key that is not pk", func(t *testing.T) {
		mustExec(t, tenants, 2, `INSERT INTO tenants (id, tenant, n) VALUES ('t1', 'acme', 1), ('t2', 'zeta', 2)`)
		mustExec(t, tenants, 1, `UPDATE tenants SET n = 5 WHERE id = 't1' AND tenant = 'acme'`)
		if got := stored(t, a, "tenants", "t1", "acme"); got["n"] != float64(5) {
			t.Errorf("t1 is %v, want n 5", got)
		}
		// pk is not the key of this container, so a condition on it is refused,
		// and so is a statement with no value for the key.
		if _, err := execWrite(t, tenants, `DELETE FROM tenants WHERE id = 't1' AND pk = 'acme'`); !errors.Is(err, dbimp.ErrNotSupported) {
			t.Errorf("a condition on pk gave %v, want %v", err, dbimp.ErrNotSupported)
		}
		if _, err := execWrite(t, tenants, `INSERT INTO tenants (id, pk) VALUES ('t3', 'acme')`); !errors.Is(err, dbimp.ErrInvalidValue) {
			t.Errorf("an insert with no value for the key gave %v, want %v", err, dbimp.ErrInvalidValue)
		}
		mustExec(t, tenants, 1, `DELETE FROM tenants WHERE id = 't1' AND tenant = 'acme'`)
		mustExec(t, tenants, 0, `DELETE FROM tenants WHERE id = 't1' AND tenant = 'acme'`)
	})

	t.Run("a container that does not exist", func(t *testing.T) {
		for _, s := range []string{
			`INSERT INTO nope (id, pk) VALUES ('a', 'a')`,
			`UPDATE nope SET n = 1 WHERE id = 'a' AND pk = 'a'`,
			`DELETE FROM nope WHERE id = 'a' AND pk = 'a'`,
		} {
			if _, err := execWrite(t, db, s); status(err) != http.StatusNotFound {
				t.Errorf("Exec(%q) = %v, want an *Error of HTTP 404", s, err)
			}
		}
		// With a key, the statement reaches the document request, and the server
		// says that the container does not exist, so no row is a silent zero.
		if _, err := execWrite(t, db, `DELETE FROM nope WHERE id = 'a'`, cosmos.WithPartitionKey("a")); status(err) != http.StatusNotFound {
			t.Errorf("a delete in a container that does not exist gave %v, want HTTP 404", err)
		}
	})

	t.Run("a table and a database in the statement", func(t *testing.T) {
		mustExec(t, db, 1, `INSERT INTO `+databaseName+`.tenants (id, tenant) VALUES ('t9', 'acme')`)
		mustExec(t, db, 1, `DELETE FROM `+databaseName+`.tenants WHERE id = 't9' AND tenant = 'acme'`)
	})
}

// TestIntegrationWriteWithTheKeyOnTheID writes to a container whose partition
// key is /id, with no key besides the id (W62).
func TestIntegrationWriteWithTheKeyOnTheID(t *testing.T) {
	a := getAccount(t, envEmulator)
	a.container(t, "wr_id", map[string]any{"partitionKey": map[string]any{"paths": []string{"/id"}, "kind": "Hash"}})
	db := a.open(t, "wr_id")
	mustExec(t, db, 2, `INSERT INTO wr_id (id, n) VALUES ('d1', 1), ('d2', 1)`)
	mustExec(t, db, 1, `UPDATE wr_id SET n = 2 WHERE id = 'd1'`)
	if doc := stored(t, a, "wr_id", "d1", "d1"); doc["n"] != float64(2) {
		t.Errorf("the document d1 is %v, want n = 2", doc)
	}
	mustExec(t, db, 1, `UPDATE wr_id SET "a/b" = 3 WHERE id = 'd1'`)
	if doc := stored(t, a, "wr_id", "d1", "d1"); doc["a/b"] != float64(3) || doc["n"] != float64(2) {
		t.Errorf("the document d1 is %v, want a/b = 3 and n = 2", doc)
	}
	mustExec(t, db, 1, `DELETE FROM wr_id WHERE id = 'd1'`)
	mustExec(t, db, 0, `DELETE FROM wr_id WHERE id = 'd1'`)
	if doc := stored(t, a, "wr_id", "d2", "d2"); doc["n"] != float64(1) {
		t.Errorf("the document d2 is %v, want n = 1", doc)
	}
}

// status returns the HTTP status of an *Error in err, and 0 for any other.
func status(err error) int {
	if cerr, ok := errors.AsType[*cosmos.Error](err); ok {
		return cerr.HTTPStatus
	}
	return 0
}
