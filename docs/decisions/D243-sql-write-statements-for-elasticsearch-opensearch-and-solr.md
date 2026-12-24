# D243. SQL write statements for Elasticsearch, OpenSearch and Solr

Status: Decided on 2026-12-25. Amends D163 and D242.

A maintainer asked on 2026-12-18 for the parser of D242 in every driver that needs it. The survey found three. The
SQL of Elasticsearch, OpenSearch and Solr takes no write (D163), and each has a document API that takes one request
for one document. The other drivers do not need the parser:

- `influxdb` writes with line protocol (D85).
- `dynamodb`, `arangodb`, `couchbase`, `surrealdb`, `libsql`, `rqlite`, `exasol` and the SQL warehouses take write
  statements in their own language.
- `druid`, `drill` and `pinot` have no request that writes one row. Druid runs `INSERT` as a task that ends later, and
  Drill writes only with `CREATE TABLE AS`. They stay read only (D163).

The drivers `elasticsearch`, `opensearch` and `solr` now call `dbimp.IsWrite` and `dbimp.ParseWrite` from `Exec`. The
grammar is the one of D242. A `Query` of a write statement still goes to the SQL API, and the server refuses it.

## Rules that the three drivers share

- The table is the index, or the collection. A name before the dot fails with `dbimp.ErrNotSupported`.
- The `WHERE` of an `UPDATE` and of a `DELETE` is one condition on the id: `_id` for Elasticsearch and OpenSearch,
  and the unique key of the schema for Solr. Any other `WHERE` fails with `dbimp.ErrNotSupported`. There is no write
  of many documents.
- `INSERT` sends one request for each row. The first row that fails stops the statement, and the error names the row
  and says that the earlier rows stay written.
- A missing document gives 0 rows and no error. `RowsAffected` counts documents, and `LastInsertId` fails with
  `dbimp.ErrNotSupported`.
- `WithReadonly(true)` refuses a write with `dbimp.ErrInvalidValue`.
- The ordinary user of `dbrun` cannot write on any of the three, so the integration tests use the administrator.

## What each driver does

- Elasticsearch and OpenSearch: `PUT _create/<id>` or `POST _doc`, `GET` then `POST _update` with `{"doc":...}`, and
  `DELETE _doc/<id>`. Both send `refresh=true` on the last request of a statement, because `wait_for` never returns
  for an index with `refresh_interval` of -1 (measured on OpenSearch). A `GET _count` before an `INSERT` makes a
  missing index fail with HTTP 404, and no write creates an index. Elasticsearch had `wait_for` and index-on-write
  at first, and a maintainer chose the OpenSearch rules on 2026-12-18.
- Solr: `POST /update` with `_version_` -1 for an `INSERT`, so that an id that exists fails with HTTP 409. An `UPDATE`
  is an atomic update with `_version_` 1, and a `DELETE` has `_version_` 1, so that a missing document gives 409 and 0
  rows. Each statement ends with `commit=true`. The driver reads the schema from the luke handler, and it refuses an
  `UPDATE` on a collection that has a field that an atomic update drops without a sign.

## What a maintainer confirmed on 2026-12-25

1. The grammar and the one-document rule above, on all three.
2. `INSERT` fails on an id that exists, on all three.
3. `refresh=true` and the guard of a missing index, on Elasticsearch and OpenSearch. A maintainer chose them on
   2026-12-18.
4. That an `UPDATE` of Elasticsearch and OpenSearch merges an object into the field and cannot remove a field.
5. That Solr refuses an `UPDATE` on a collection with a field that the update would drop, and does not send it.
6. That a noop update counts 1 row.
7. That only `elasticsearch-9.5.7`, `opensearch-3.9.0` and `3.10.1`, and the four Solr releases were measured, because
   `dbrun` lists no others now.
