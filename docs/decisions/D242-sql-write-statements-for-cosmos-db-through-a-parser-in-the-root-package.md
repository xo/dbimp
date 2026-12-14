# D242. SQL write statements for Cosmos DB, through a parser in the root package

Status: Proposed. Amends D190.

W40 asked for a small parser for `INSERT`, `UPDATE` and `DELETE`, so that `usql` and `dbtpl` can write through the
Cosmos DB driver. A maintainer decided the language on 2026-12-14: the statements are SQL. The grammar, the mapping to
requests and the other rules below are a design of the driver session. A maintainer must confirm them. If a maintainer
accepts this decision, items 2 and 14 of D190 no longer hold, because `Exec` then runs these three statements. The
other items of D190 stand.

The SQL of Cosmos DB has no statement that writes. A write is a request on one document. The emulator
`cosmos-EN20261123` answered every request below, and `testdata/cosmos-write/` holds the exchanges. The hosted account
was not measured for this decision. Its answers to a create, a replace and a delete are in `testdata/cosmos/`.

## The parser is in the root package

`dbimp.ParseWrite` is in `write.go` of the root package, and it knows nothing about Cosmos DB. It returns a `dbimp.Write`
with a `Kind`, a `Schema`, a `Table`, `Columns`, `Values` and `Where`. `dbimp.IsWrite` says whether a statement starts
with one of the three words. The driver chooses a path with it and lets `ParseWrite` report every fault.

Two drivers can use it, as D4 asks. Cosmos DB is the first. Any later driver for a database that takes a request on one
document in place of a statement, such as DynamoDB, can use the same parser.

## The grammar

```
statement = ( insert | update | delete ) [ ";" ]
insert    = "INSERT" "INTO" table "(" name { "," name } ")" "VALUES" row { "," row }
row       = "(" value { "," value } ")"
update    = "UPDATE" table "SET" name "=" value { "," name "=" value } "WHERE" test { "AND" test }
delete    = "DELETE" "FROM" table "WHERE" test { "AND" test }
test      = name "=" value
table     = name [ "." name ]
name      = bare | '"' text '"' | "`" text "`"
value     = number | string | "TRUE" | "FALSE" | "NULL" | json | "?" | "@" bare
```

- A keyword has any case. A bare name is letters, digits and underscores, and it does not start with a digit. A quoted
  name writes its quote twice for one quote.
- A string is in single quotes, and it writes a quote twice for one quote. A double quote starts a name, so a string in
  double quotes is an error that says so.
- A number has an optional sign, digits, an optional fraction and an optional exponent. An integer that fits is an
  `int64`. An integer that is too large is an `*apd.Decimal`, and a number with a fraction or an exponent is a
  `float64`. The driver writes the decimal as a JSON number with all its digits (D190 item 7).
- A JSON literal is an object or an array, and it ends at its closing bracket. The value is a `jsontext.Value`, so it keeps
  its numbers as written.
- White space and the comments `-- ...` and `/* ... */` can stand between two tokens. One final semicolon is allowed.
- A table with a dot is `schema.table`. The driver reads the part before the dot as the database.

Everything else is refused before the driver sends a request. An error wraps `dbimp.ErrNotSupported` when the text is
valid SQL that the grammar leaves out. These are `OR`, an operator other than `=`, `RETURNING`, `ON CONFLICT`, an
`INSERT` with no column list, an `INSERT ... SELECT`, an expression such as `n + 1` or `now()`, a name in brackets, a
name of three parts, and a statement with no `WHERE`. An error wraps `dbimp.ErrInvalidValue` when the text is no such
statement, `dbimp.ErrUnterminated` for a string, a name, a JSON literal or a comment with no end, `dbimp.ErrColumnCount`
for a row with the wrong number of values, and `dbimp.ErrArguments` for arguments that do not match the placeholders.
Each error names the offset of the fault, and none holds the value of an argument.

## Placeholders only bind values

A `?` takes the next argument that has no name, in order. An `@name` takes the argument with that name, and the name of
the argument can have an `@` or not. `ParseWrite` binds the value, and the value never becomes text of the statement.
The only text that reaches a path is a table or an id, and the driver escapes each with `url.PathEscape`. A test holds that
a value with SQL in it reaches the server as a JSON string and changes no path and no header.
`ExecContext` removes the `Option` arguments first, as it does for a query.

## The partition key

A request for a document needs the partition key in the header `X-Ms-Documentdb-Partitionkey`. The key comes from one
of these places, in this order:

1. A key that an option names, `WithPartitionKey`, or that the DSN names with `partitionkey`. The driver then sends no
   request to learn the path of the key, and a write costs one request.
2. The value in the statement. For an `INSERT` it is the column that has the name of the key path, and for an `UPDATE`
   or a `DELETE` it is the `AND` condition on that column. The driver reads the container once for each statement, with
   `GET /dbs/<db>/colls/<c>`, to learn the path (recorded: "the container w").

A statement that has neither fails with `dbimp.ErrInvalidValue`, and the error names the path. If both exist and differ,
the statement fails with `dbimp.ErrInvalidValue` before it sends the write. A container whose key has two paths, or a path
that is not one top level attribute such as `/a/b`, fails with `dbimp.ErrNotSupported`. A caller names the key of such a
container with an option, which works for a nested path and not for a hierarchical key (D190 item 11).

## The mapping

The table of the statement is the container, in place of the container of the DSN, and the name before its dot is the
database. A `SELECT` still takes both from the DSN.

- `INSERT` is one `POST .../docs` for each row, with the document in the order of the columns, and it answers
  HTTP 201 (recorded: "an insert of a document"). A document needs the column `id`, which must be a string that is not
  empty and holds none of `/ \ ? #`, because Cosmos DB refuses those. The rows are not one transaction. The first row that
  fails stops the statement, the earlier rows stay written, and the error says which row failed and how many were written.
  An id that exists is HTTP 409, and the error is the `*cosmos.Error` of the driver (recorded: "an insert of the same id again").
- `UPDATE` is one `PATCH .../docs/<id>` with one `set` operation for each column. The server runs a patch in one step,
  so no other write is lost. A `set` adds a column that the document lacks. The `WHERE` must have `id = value` and can have
  a condition on the key column. Any other column in the `WHERE` fails with `dbimp.ErrNotSupported`, because a request
  names a document by its id and its key only.
- `UPDATE` of a document does the same as a replace when a patch cannot hold it. A patch has at most 10 operations
  (recorded: "a patch of 11 operations"). The emulator also reads a name that has a `/` or a `~` as it is, where a JSON
  pointer escapes it (recorded: "a patch with a name that holds a slash and a tilde"). The driver then reads the document,
  sets the columns, leaves out the system attributes and sends `PUT .../docs/<id>` with `If-Match` set to the etag that it
  read. A write between the read and the replace fails the statement with HTTP 412 (recorded: "a replace of r3"), and the
  driver does not send it again.
- `UPDATE` cannot set `id` or the partition key column. The server refuses a change of the key with HTTP 400 "The partition
  key value of an item is immutable." (recorded: "a patch of the partition key attribute"). The driver refuses it first when it
  knows the path, with `dbimp.ErrNotSupported`, and a caller deletes the document and inserts it again.
- `DELETE` is `DELETE .../docs/<id>` and answers HTTP 204 (recorded: "a delete of a document").

`RowsAffected` is the number of documents that the statement wrote. An `UPDATE` or a `DELETE` of a document that does not
exist is HTTP 404, and it counts zero and is no error (recorded: "a patch of a document that does not exist", "a delete of the
same document again"). A 404 can also mean that the container does not exist, and the hosted service answers both with the same
status. When the driver sees a 404 it reads the container, and it returns the error if the container is not there.
The emulator marks a missing container with the substatus 1003, and the driver treats that as a missing container with no
second request (recorded: "a delete in a container that does not exist").

`LastInsertId` returns an error that wraps `dbimp.ErrNotSupported`, because the id of a document is text (D8).

## Transactions, options and the other statements

`BeginTx` still returns `dbimp.ErrNotSupported`. A batch of Cosmos DB is atomic only inside one request, and a
transaction spans many statements, so a write never runs inside a transaction and each statement runs alone. A caller that
needs several rows to be one unit can use a batch through the REST API, which this driver does not send.

`WithReadonly(true)` fails a statement that writes with `dbimp.ErrInvalidValue`, and it still lets a query run. `Exec` of any
other statement fails with `dbimp.ErrNotSupported`, as before, and a `SELECT` goes through `QueryContext`. `Query` of an
`INSERT` still goes to the server as a query and gets its HTTP 400.

## What the driver session chose, for a maintainer to confirm

1. The grammar above, and that the parser is in the root package with the names `ParseWrite`, `IsWrite`, `Write`,
   `WriteKind` and `Condition`.
2. `Schema` in `Write`, which the task did not list, so that `db.container` names the database.
3. Binding the arguments inside `ParseWrite`, so that `Write` holds values and no placeholder.
4. `INSERT` rows are separate requests and not one batch. A batch is atomic, but all its documents need one partition
   key, it holds at most 100 operations, and it needs a second code path.
5. `UPDATE` is a patch, with a replace for the two cases above. The task also named a read and a replace for every
   update. That form costs a read and a write, and it is safe against another write only when it sends the etag.
6. An option or the DSN wins over a key in the statement, so that a statement costs one request.
7. A 404 on an `UPDATE` or a `DELETE` is zero rows and no error, when the container exists. An `UPDATE` or `DELETE` of a
   missing document is not an error in SQL, so this follows SQL.
8. `UPSERT` is not in the grammar. It is a plain `POST` with `X-Ms-Documentdb-Is-Upsert: True` and can be added.
9. `WithReadonly(true)` fails a write with `dbimp.ErrInvalidValue`.
10. The recordings are in `testdata/cosmos-write/`, with a script of its own, because the script of `testdata/cosmos/`
    records the emulator `cosmos-EN20260907` and the hosted account, and a new run will replace those files. The
    emulator now is `cosmos-EN20261123`.

## Not measured

The hosted account for any of these requests, a patch of a name with `~` and `/` on the hosted service, which can read
the escapes as a JSON pointer, an id that the hosted service refuses (the emulator took `5`, an empty id and `a/b`, and the
driver refuses all three first), a write that fires a trigger, and the signature of a path that has an id with a space or a
letter outside ASCII. The emulator checks no signature.
