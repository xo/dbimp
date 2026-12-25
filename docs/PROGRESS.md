# Progress

This file says where the work in progress stands, so that a session that
crashed can start again from it. Update it at each checkpoint. A finished
item leaves this file, and its record stays in [BACKLOG.md](BACKLOG.md).

## How to resume

While the working tree of `../dbmeta` holds changes that do not compile,
`go run ./cmd/dbrun` fails. Build `dbrun` from `git archive HEAD` of dbmeta
into a scratch folder, and run that copy.

1. Read this file, then run `git status` and `git log --oneline -3`.
2. Work in low-resource mode. Run at most one agent, and keep at most one
   server of `dbrun` running at a time.
3. Before you start a server, run `dbrun status` from `../dbmeta/test`, and
   remove each server of ours that no step needs.
4. Read the result of each job in CI, and not only the result of the run. A failed
   integration job does not fail the workflow since `v0.28.0`.
5. At each checkpoint, update this file, and stage the finished part in
   the index. Do not commit and do not push. A maintainer decides when a change is
   committed and when `main` is pushed (AGENTS.md, standing rule 1).

## The drivers after Avatica

A maintainer named six targets after Avatica on 2026-10-01 (D162). Each one goes
through step 8a of [DRIVER.md](DRIVER.md), and then all six go through step
9 together. A maintainer added Trino and Presto (D173) and ClickHouse (D174) on
2026-10-07. A maintainer added Snowflake (D182), and then BigQuery, Cosmos DB and Athena
(D184), Spanner (D185 and D187) and Databricks (D188), and the table below holds
them all. The scratch notes of each target are outside the repository, in the
scratch folder of the session. They can be lost, so the files below are
the record.

| Target | Work item | Step reached | On disk | Next |
| --- | --- | --- | --- | --- |
| Apache Druid | W25 | Released in `v0.11.0` | The driver, its tests and DRUID.md. Its integration jobs in CI had not finished when it was tagged | Watch the nightly run, which runs every type of the round trip |
| Apache Drill | W26 | Released in `v0.14.0` | `drill/`, its tests, the type table, the interface table, the sections Integration tests and Compared with Couchbase of DRILL.md. The integration tests passed on 1.21.2 and 1.22.0 as both principals | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.14.0` |
| Apache Solr | W27 | Released in `v0.14.0` | `solr/`, its tests, the type table, the interface table, the sections Integration tests and Compared with Couchbase of SOLR.md. The integration tests passed on 9.9.0, 9.10.1 and 10.0.0 as both principals | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.14.0` |
| Elasticsearch | W28 | Released in `v0.14.0` | `elasticsearch/`, its tests, the type table, the interface table, the sections Faults, Integration tests and Compared with Couchbase of ELASTICSEARCH.md. The integration tests passed on 8.19.22, 9.4.6 and 9.5.3 as both principals | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.14.0` |
| OpenSearch | W29 | Released in `v0.14.0` | `opensearch/`, its tests, the type table, the interface table, the sections Faults, Integration tests and Compared with Couchbase of OPENSEARCH.md. The integration tests passed on 2.19.6 and 3.9.0 as both principals. `dbrun` no longer starts 3.8.0, so step 6 was recorded again on 3.9.0 | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.14.0` |
| DynamoDB | W30 | Released in `v0.14.0` | `dynamodb/`, its tests, the type table, the interface table, the sections Integration tests and Compared with Couchbase of DYNAMODB.md, and the removal of Alternator from the recordings and from the workflow, which a maintainer decided on 2026-10-07. The integration tests passed on 3.2.0 and 3.3.1 as the administrator, which is the one principal | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.14.0` |
| Trino and Presto | W31 | Released in `v0.12.0` | `trino/`, its tests, TRINO.md and D175. CI passed 30 of 30 jobs on the tagged commit | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.12.0` |
| Snowflake | W34 | Released in `v0.16.0` | `snowflake/`, its tests, SNOWFLAKE.md, D182 and D183, and the change of the workflow that leaves a hosted driver out. CI passed 42 of 42 jobs on the tagged commit. The integration tests ran by hand on the live trial account on 2026-10-10 and passed | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.16.0`: `dburl` writes the key as the password of the URL |
| Databricks | W39 | Released in `v0.17.0` | `databricks/`, its tests, DATABRICKS.md and D188 to D193. The integration tests passed live on a free workspace | Step 20: the requests to the consumers |
| BigQuery | W35 | Released in `v0.17.0` | `bigquery/`, its tests, BIGQUERY.md and D184, D189, D195. The integration tests passed on the emulator `bigquery-0.8.1` and on the hosted service | Step 20 |
| Athena | W37 | Released in `v0.17.0` | `athena/`, its tests, ATHENA.md and D192. The integration tests passed on a hosted account | Step 20 |
| Cosmos DB | W36 and W41 | Released in `v0.17.0` | `cosmos/`, its tests, COSMOS.md, D190 and the catalog statements for `dbmeta`. The integration tests passed on the emulator and on a hosted account | Step 20, and tell `dbmeta` the statements |
| Spanner | W38 | Released in `v0.17.0` | `spanner/`, its tests, SPANNER.md, D187, D191 and D195. The integration tests passed on a hosted instance | Step 20, and the emulator entry of `dbmeta` |
| Exasol | W44 | Released in `v0.20.0` | `exasol/`, its tests, EXASOL.md, D203 to D215, `Contract.WebSocket` and the scripted server in `dbimptest`. The integration tests passed on `exasol-2026.2.0` as both principals | The `dburl` and `dbmeta` sessions use the tag. `v0.20.1` holds the fixes of the WebSocket client (D217) |
| MaxCompute | W47 | Released in `v0.21.0` | `maxcompute/`, its tests, MAXCOMPUTE.md, D218 to D221. The integration tests passed live on the project `dbimp` | Watch the `usql` and `dbmeta` sessions. The hosted project is deleted, so its integration tests need a new account |
| Tablestore | W48 to W50 | Released in `v0.21.0`, the table helpers in `v0.22.0`, and the search indexes in `v0.23.0` | `tablestore/`, its tests, TABLESTORE.md, D222 to D226. The integration tests passed live on the instance `dbmeta` | Watch the `usql` and `dbmeta` sessions. `SHOW INDEX` lists an index only with `WithBaseData(false)` and a mapping made after the index (TABLESTORE.md, measured 2026-11-02). `dbmeta` has the answer |
| Hive and Impala | W56 | Released in `v0.26.0`, and `v0.26.1` fixes the names of columns (D237) | `hive/`, its tests, HIVE.md and D232 to D237. CI leaves Hive out of the releases that it tests | The `dburl`, `dbmeta` and `usql` sessions check their side against `v0.26.1` |
| Writes for Cosmos DB, Elasticsearch, OpenSearch and Solr | W40 and W60 | Cosmos DB is released in `v0.27.2`, and the other three in `v0.28.0` | `write.go` in the root package and in each driver, their tests, D242 and D243 | `dbtpl` must move from `v0.26.2` to `v0.28.0` |
| ClickHouse | W32 | Released in `v0.13.0` | `clickhouse/`, its tests, CLICKHOUSE.md, D176 and D177. CI passed 32 of 32 jobs on the tagged commit, with the integration jobs of 25.8 and 26.9 | Step 20: the requests to `dburl` and `usql` (the request to `dbmeta` is done by its `v0.3.0`) |

## Next

The order of D162 is done as far as step 17a, and every driver in it is released.
The drivers for Databricks, BigQuery, Athena, Cosmos DB and Spanner (D184, D185,
D187 and D188) are released in `v0.17.0`. `v0.17.1` makes the Spanner driver read
the emulator of `dbmeta`. `v0.18.0` adds `dbimp.ErrAuthentication` (D197), and
`v0.19.0` adds the database role and the DDL batches of Spanner (D198).
`v0.20.0` adds the Exasol driver (W44), the five Cosmos DB statements (W45) and
the NULL fix of BigQuery (W46), and `v0.20.1` fixes the WebSocket client
(D217). `v0.21.0` adds the MaxCompute and Tablestore drivers (W47 and W48), `v0.21.1` fixes three integration tests of the Drill driver, and `v0.22.0` adds the table helpers of the Tablestore connector (W49 and D225), and `v0.23.0` adds the search indexes and the list of tables (W50 and D226).
`v0.24.0` adds the method `AuthenticationRefused` to the errors of the drivers
(W51), `v0.24.2` gives a decimal the scale of its column (W52), and `v0.24.3`
stores a decimal in a destination that has Compose (W53). `v0.25.0` adds the
method `ErrVerbose` (W54), and `v0.25.1` and `v0.25.2` write it in the layout of
`psql` (W55). `v0.26.0` adds the Hive and Impala driver (W56), and `v0.26.1` and
`v0.26.2` fix the names of its columns and inline three wrappers. The sessions `dburl`, `usql` and `dbmeta` have their requests, and they move to the
new drivers when `dburl` names them.

`v0.27.0` adds the keys `tls_ca`, `tls_server_name` and `tls_skip_verify` to four
drivers (D238), and `v0.27.1` fixes a lint error. `v0.27.2` adds the package
`arrow` and the key `encoding` of Databend (W17 and D241), and the writes of
Cosmos DB (W40 and D242). It also makes 3 the default of the key `protocol` of
Exasol (D240). `v0.28.0` adds the writes of Elasticsearch, OpenSearch and Solr
(W60 and D243), and fixes the build for 32-bit targets. `v0.29.0` adds the statement
`"$document_key_paths"` of Cosmos DB (W61 and D244), and fixes its writes for a
partition key on `/id` (W62). The workflow `release.yml` published it from the push
of the tag. No work is in progress. The open item is W57, which the site
`dbimp-site` asked for.

## Waiting for a maintainer

- The next target. The usql drivers that this repository does not cover have a
  binary wire protocol (Thrift, gRPC or their own), or are embedded.
- A MaxCompute account. The hosted project is deleted, so the integration tests
  of `maxcompute` skip until a person supplies a new one.
- The rqlite rule for a refused credential: it matches every HTTP 401, because
  the server sends the same 401 for a missing permission (RQLITE.md).
