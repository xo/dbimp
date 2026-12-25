# dbimp backlog

This file records planned work for `dbimp`. Each item names the files,
decisions and repositories it touches, so that the work can start without
rediscovering the context.

## How to refer to an item

Every item has an identifier of the form `W` followed by a number. Three rules
govern it:

1. Identifiers are append only. A new item takes the next unused number.
2. An identifier is never reused. When W1 is finished, no later item becomes
   W1.
3. An identifier is never renumbered. Removing W2 does not turn W3 into W2.

An item that is finished or abandoned keeps its heading and gains a status in
that heading. It does not disappear. A heading with no status is open. The
statuses in use are `Done`, `Dropped` and `Superseded by Wn`.

Decisions are a separate series, `D1`, `D2` and so on, in
[decisions/](decisions/README.md). Do not mix the two series in one commit message.

## Where the items came from

W1 to W3 came from setting up the repository on 2026-09-27, from the
conventions that `dbmeta` described for the `xo` repositories. W4 came from
the review of the targets on the same day, from what the `cql` session
learned when it rewrote `xo/cql`. W5 came from D23, and from what the `n1ql`
session measured on the Couchbase query service. W6 came from the advice of
the `dbmeta` session on `docs/DRIVER.md`. W7 came from a maintainer on 2026-09-27,
who asked that every driver test CRUD, the features of its database and
every native type, after it asks two models what they are. W8 came from a maintainer
on 2026-09-27, who named SurrealDB as the second target, and W9 from a maintainer the
same day, who named Neo4j as the third. W10 came from the `dbmeta` session on
2026-09-27, which found two faults of the SurrealDB driver through `usql`. W11
came from a maintainer on 2026-09-27, who set the order of the drivers after Neo4j
in D73. W12 came from that order, and D88 dropped it. W13 came from a maintainer on
2026-09-29, who asked for the ArangoDB driver, W14 from D94 and D110, and W15
from D109. W16 came from a maintainer on 2026-09-29, who named Databend as the next
target at step 1, W17 from D119, and W18 from a maintainer on 2026-09-29, who
named TDengine as the next target at step 1. W19 came from a maintainer on
2026-09-30, who named Apache Pinot as the next target at step 1. W20 came
from a maintainer on 2026-09-30, who asked for one table of every type of every
driver after D135, and W21 from D138. W22 came from a maintainer on 2026-09-30,
who named rqlite as the next target at step 1. W23 came from a maintainer on 2026-10-01,
who named libSQL and Turso as the next target at step 1. W24 came from a maintainer on
2026-10-01, who named Avatica as the next driver at step 1. W25 to W30 came
from a maintainer on 2026-10-01, who named Druid, Drill, Solr, Elasticsearch,
OpenSearch and DynamoDB as the next six at step 1 (D162). W31 came from a maintainer
on 2026-10-07, who added Trino and Presto (D173), and W32 from a maintainer the same
day, who added ClickHouse (D174). W33 came from a maintainer on 2026-10-08,
who named VoltDB as the next target at step 1 (D179). W34 came from a maintainer on
2026-10-08 (D182). W35 to W37 and W39 came from a maintainer on 2026-10-10, who named
BigQuery, Cosmos DB, Athena and Databricks (D184 and D188). W38 came from a maintainer
on 2026-10-10 (D185). W40 came from a maintainer on 2026-10-10, with D190. W41, W43 and
W45 came from `dbmeta` on 2026-10-11, and a maintainer decided each the same day
(D190, D198 and D201). W42 and W46 came from `usql` on 2026-10-11. W44 came
from a maintainer on 2026-10-11 (D200). W47 and W48 came from a maintainer on 2026-10-29. W49
and W50 came from a maintainer and `dbmeta` on 2026-10-30. W51 came from `usql` on
2026-11-02, W52 from `tblfmt` on 2026-11-04, W53 from `cassandra` on
2026-11-04, and W54 and W55 from `usql` on 2026-11-08. W56 came from a maintainer on
2026-11-09. W57 to W59 came from the site `dbimp-site` on 2026-12-14.

## W1. Set up the repository in the xo layout. Done.

Write the three root documents, `docs/PLAN.md` and this file, the lint
configuration, the CI workflow, the tests for the documents and the skills,
and the copies of the two agent skills. See D3, D10, D11 and D12.

A maintainer reviewed it and it went into the first commit on 2026-09-27.

## W2. Add the first driver. Done.

The first driver is Couchbase, and it replaces `xo/n1ql` (D23). W5 is that
work. Do W4 and W6 first. [DRIVER.md](DRIVER.md) holds every step to add a
driver, in order, and this item does not repeat them.

W5 wrote the Couchbase driver, and `v0.1.0` released it on 2026-09-27.

## W3. Run the integration tests in CI. Done.

The jobs `releases` and `integration` went into `.github/workflows/test.yml`
on 2026-09-27, staged for a maintainer to review, with the pin `ec91128` and the
owner `dbimp-ci`. The products come from the folders of `testdata/`, because
a driver has the name of its product (D30). A maintainer committed them on
2026-09-27, and the first run passed on couchbase-7.2.9 and couchbase-8.0.3
as both principals:
https://github.com/xo/dbimp/actions/runs/36309539254.

`dbmeta` committed dbmeta D101 and dbmeta D102 on 2026-09-27, as `eb35c7c`.
The pin moved to that commit, staged for a maintainer to review. From dbmeta D102,
`dbrun list --json` and `dbrun dsn --json` have a field `principals`, with
the administrator first and then the ordinary user, each with its own `url`. The workflow reads the
`url` of the principal with the role `user`, and no longer builds that DSN
itself. A product that has no such principal gets an empty DSN, so its tests
for the ordinary user skip. From dbmeta D101, the `dsn` field of Couchbase is
the same `couchbase://` URL as the `url` field.

When the first driver exists, add the jobs that `cql/.github/workflows/test.yml`
has: a job that reads the releases from `dbrun list --json --names`, and a
matrix job that starts each release with `dbrun` and runs `go test -run
Integration` with the DSN set. Pin the `dbmeta` commit in the workflow, as in
`cql` D20. The pin is `ec91128` or later. `2b93710` holds the ordinary
Couchbase user (dbmeta D96), and `ec91128` gives each server an owner
(dbmeta D98). The workflow sets `DBMETA_OWNER` to name itself, such as
`dbimp-ci`. Do not write the list of releases in the workflow.

## W4. Design the root package before the first driver. Done.

Write `docs/DESIGN.md`, and add it to the tables in `AGENTS.md` and
`README.md`. It holds the design of the code that every driver shares in the
root package (D4). It follows D33 for decimals, D34 for placeholders and
D36 for reading and closing a result. Cover each of these points, which the
`cql` session reported on 2026-09-27:

1. Implement `driver.RowsColumnScanner` from Go 1.27, so that
   `database/sql` hands the destination of the caller to the driver.
2. Keep one canonical Go type for each wire type. Use it for a scan into
   `*any`, for `Next`, and for `ColumnTypeScanType`, and pin each row of that
   table with a test.
3. Keep the raw JSON of each column and decode it when it is scanned. Read
   the keys of an object in order with `jsontext.Decoder.ReadToken` (D18 and
   D25), and convert a number from the raw text of its token (D19).
4. Return `ColumnTypeDatabaseTypeName` in upper case.
5. Keep a NULL apart from an empty value. A NULL scanned into a `*string` is
   the error that `database/sql` gives for it. A NULL scanned into a slice or
   a map is nil.
6. The `Connector` owns the `http.Client` and its transport, and implements
   `io.Closer`. Never change `http.DefaultTransport` or another global.
   `go_n1ql` turned off TLS verification for the whole process.
7. Once a driver implements `driver.NamedValueChecker`, `database/sql` stops
   calling `driver.Valuer`. Return `driver.ErrSkip` for a `Valuer`, or
   `sql.Null[T]` breaks. Use the standard `uuid.UUID` from Go 1.27 (cql D25).
8. Take options from the DSN, then the context, then an argument, as cql D23
   does. Many targets bind by name, so support `sql.Named`.
9. Return the error of the server from `QueryContext`, before any rows.
   Read the status and the body of every response, because ClickHouse and
   Trino can report an error after a first part that looked good. Never retry
   a POST.
10. The DSN is a standard URL, parsed with `net/url`, and no form of DSN
    from an earlier driver is kept (D27). Refuse an unknown key and a
    repeated key. Write a round trip test and a fuzz test
    for the DSN on the first day. They found real faults in `cql`.
11. Fake the server with `httptest.Server` and responses recorded in
    `testdata/`. Each integration test makes its own namespace.
12. Give the shared test helpers a recording mode that writes the files and
    the manifest of step 6 of `docs/DRIVER.md` from a real server.
13. Build the shared HTTP layer to the rules in step 12 of
    `docs/DRIVER.md`: no `http.Client.Timeout`, a proxy from the
    environment, gzip left to the transport, no retry of a request that can
    have reached the server, a body read only as `Rows.Next` asks, and no
    credential in an error. Gemini and DeepSeek proposed these rules in
    their review of `docs/DRIVER.md`.

`cql/docs/DESIGN.md` is the nearest example.

[DESIGN.md](DESIGN.md) holds the design, and the last section maps each
point above to the code. The code is in the root package and in `dbimptest`
(D37). A maintainer committed it on 2026-09-27 as `f1dfe6d`.

## W5. Write the Couchbase driver. Done.

Write the first driver, for the Couchbase query service and SQL++, to D23.
It replaces `xo/n1ql`. Do W4 and W6 first, then follow
[DRIVER.md](DRIVER.md). [COUCHBASE.md](COUCHBASE.md) holds every measured
fact about the query service and every fault of `go_n1ql` that the driver
must not repeat.

A maintainer decided the questions of step 9 in D38 to D42. The driver has
transactions from its first release (D41), so step 6 also records
`COMMIT WORK`, a `txid` that expired, and a `txid` sent after the end.

The survey of step 5a is done, on 2026-09-27, in
`testdata/couchbase/features.json`, and each of its entries is settled
against 8.0.3 and recorded on the three releases. `COMMIT WORK` works only
with `durability_level: "none"` on a node alone, so the driver takes the key
`durability_level` (D43).

The package is `github.com/xo/dbimp/couchbase` (D26). It registers the one
name `couchbase` (D30), and it takes a `couchbase://` URL (D35). Its
integration tests read `COUCHBASE_DSN` (D9).

The `dbmeta` session added the ordinary user on 2026-09-27 (D31, and
dbmeta D96). Two questions about the output of `dbrun dsn --json` remain,
and each is a change to `dbrun`, so it goes to a maintainer through the `dbmeta`
session once step 9 settles the URL. The first asks how `dbrun` prints the
`couchbase://` URL: as a second field, or in a form for each consumer. The
second asks whether it also prints a DSN for the ordinary user. `dbrun` now
prints the `couchbase://` URL in the field `url`, so the first question is
answered. A maintainer answered the second on 2026-09-27: `dbrun` prints every
principal (dbmeta D102).

Steps 8 to 15 went in on 2026-09-27, staged for a maintainer to review. The package
`couchbase` holds the driver, with its DSN, contract, replay and table tests.
`couchbase/integration_test.go` names a test for each entry of the survey,
and every one passed on 7.2.9, 7.6.12 and 8.0.3 as both principals on
2026-09-27. The integration tests found four faults of the first version,
which each have a test now:

1. The rows of a null signature, such as those of `CREATE INDEX`, failed.
2. `BEGIN WORK` found no `txid`, because its signature is `"json"`.
3. `dbimptest.RoundTrip` sent its teardown with the context of the test,
   which ends before the cleanup runs, so the teardown never ran.
4. A large float that is a whole number arrives as its digits, and is a
   `*apd.Decimal`, which D39 said never arrives.

A maintainer committed steps 8 to 17 on 2026-09-27 as `373a7d6`. The workflow passed
on it: https://github.com/xo/dbimp/actions/runs/36309539254. A maintainer approved
the tag, and the release `v0.1.0` is public:
https://github.com/xo/dbimp/releases/tag/v0.1.0.

The requests of step 16 went to the sessions of `dburl`, `usql` and
`dbmeta` on 2026-09-27, each naming `v0.1.0`:

1. `dburl`: rename the scheme to `couchbase` with `n1ql` as an alias, set
   `GoPackage` to `github.com/xo/dbimp/couchbase` and `RequiresCGO` to
   false, and make the generator write the URL of D35. Whether the
   `Dialect` becomes `couchbase` now is a question for a maintainer.
2. `usql`: import the driver, drop the `strconv.Unquote` in `Version`,
   change the prefix of its errors, and add a long `txtimeout` default
   (D46).
3. `dbmeta`: measure its model on the driver, and ask a maintainer whether
   `dbrun dsn --json` prints a DSN for the ordinary user.

The `dburl` session reported on 2026-09-27 that its change is staged for
a maintainer. The `Driver` of the scheme is `couchbase`, with the aliases `n1ql` and
`n1`, and the `Dialect` is `couchbase`. Its generator writes no default
port, because the driver picks 8093 or 18093 from `tls`. It checked the
output of the generator against `couchbase.ParseDSN` at `v0.1.0`. A maintainer
then ruled that the generator writes the default port, as rule 7 of `dburl`
says: 8093, or 18093 when `tls` is true by `strconv.ParseBool`, which is how
the driver reads it. `dburl` released it as `v0.33.0` on 2026-09-27, as
dburl D25. dburl D34 later removed that port, because the driver picks it.

The `usql` session reported on 2026-09-27 that its change is staged for
a maintainer. `drivers/couchbase` imports the driver at `v0.1.0`, reads the version
with no `strconv.Unquote`, reports the code and the message of an `Error`,
and adds `txtimeout=30m` to a URL that has none. It does not set
`durability_level`. It can commit only after `dburl` tags the rename of the
scheme, because `usql` pins `dburl` `v0.32.0`, where the scheme is still
`n1ql`. `dburl` `v0.33.0` has the rename, and the `usql` session was told.

The `usql` session reported on 2026-09-27 that its change is staged for
a maintainer, on `dburl` `v0.33.0`, and that its tests pass. `couchbase://` and
`n1ql://` both reach the driver through `usql`.

The `dbmeta` session reported on 2026-09-27 that its change is staged for
a maintainer. It uses the driver at `v0.1.0`, and renames its dialect from `n1ql` to
`couchbase` (dbmeta D101). It measured its model on 8.0.3 through the
driver, as both principals.

Each of the three sessions reported that its change is staged, so this item
is done. `usql` committed its change on 2026-09-27 as `8407785`, on `dbimp`
`v0.1.0` and `dburl` `v0.33.0`. A maintainer decided that `usql` does not set
`durability_level`. Its README explains `durability_level=none` for a server
of one node instead.

At the move of step 16, three repositories change. The `n1ql` session listed
them in its W13:

1. `dburl`: the scheme gets the `Driver` name `couchbase`, with `n1ql` as an
   alias, and a new `GoPackage` and `DriverURL`. The `Dialect` becomes
   `couchbase`, so `usql`, `dbtpl` and `dbmeta` change any match on `n1ql` in
   the same release (D30). The `dburl` session writes its generator from the
   parser of this driver, at the version that `usql` pins.
2. `usql`: `drivers/couchbase` imports this driver, changes the prefix of
   its errors, and drops the `strconv.Unquote` in its `Version` function. It
   adds `txtimeout=30m`, or another long default, to a URL that has no
   `txtimeout`, so that a person who types into a transaction has the time
   (D46).
3. `dbmeta`: it measures its Couchbase model on this driver (dbmeta D94).

## W6. Write the tests that hold DRIVER.md. Done.

Write the gates that hold the steps of [DRIVER.md](DRIVER.md), before the
first driver is done. Each one fails with a message that names the step that
was skipped. Where a table can be made from the code, generate it and test
only that the file is current. The `dbmeta` session proposed the list, from
what its own gate tests caught.

The gates are in `gates_test.go`, and "The tests that tell you what you
forgot" in [DRIVER.md](DRIVER.md) lists them. When the gates went in, the
repository had no driver, so each gate passed with nothing to read. `gates_self_test.go` makes
sure that each gate passes a complete driver and fails an incomplete one.
The code and the design of W4 went in with the gates, on 2026-09-27, staged
for a maintainer to review. A maintainer committed them the same day as `f1dfe6d`.

## W7. Add the survey of features and the round trip of types. Done.

Steps 5a and 14a of [DRIVER.md](DRIVER.md) needed three things, which went
in on 2026-09-27, staged for a maintainer to review. Gemini and DeepSeek proposed the
parts, and a maintainer asked for them.

1. `dbimptest.Features` is the form of `testdata/<driver>/features.json`.
2. `dbimptest.RoundTrip` runs the round trip of one type. It runs every step
   itself and compares each value and its Go type, so a test cannot skip a
   step or compare nothing. Its tests hold a store in memory with three
   faults, and each one fails.
3. `TestEveryDriverHasItsFeatures` in `gates_test.go` holds the survey. The
   complete driver and the incomplete driver of `gates_self_test.go` hold
   the gate itself.

[DESIGN.md](DESIGN.md) describes the first two, and the table in
[DRIVER.md](DRIVER.md) lists the gate. A maintainer committed them on 2026-09-27 as
`c9795a5`.

Two ideas of the models were not taken. A gate on the history of git, which
makes sure that the survey came before the tests, breaks when a branch is
rebased or squashed, and a maintainer reviews the order of the work anyway. A linter
that looks for a comparison after each `Scan` is a guess, and the helper
does the comparing itself.

## W8. Write the SurrealDB driver. Done.

A maintainer named SurrealDB as the second target on 2026-09-27 (Q1 in
[PLAN.md](PLAN.md)). Follow [DRIVER.md](DRIVER.md) from step 2.
[SURREALDB.md](SURREALDB.md) holds every fact about its HTTP interface.

`dbrun` starts 2.7.0 and 3.3.0 in the Tested tier, and 3.1.6 and 3.2.4 in
the Nightly tier, from dbmeta D103 at commit `78f1e44`, with the ordinary
user `dbmeta_user`. When the work began, `dburl` had no scheme for
SurrealDB, and `usql` had no driver for it.

Steps 1 to 15 and 17 went in on 2026-09-27, staged for a maintainer to review. A maintainer
decided D47 to D57. The package `surrealdb` holds the driver, with its DSN,
contract, replay, codec and table tests. `surrealdb/integration_test.go`
names a test for each entry of the survey, and every one passed on 2.7.0,
3.1.6, 3.2.4 and 3.3.0 as both principals on 2026-09-27. The root package
gained the CBOR codec of D49, and `dbimptest` gained a binary body for an
exchange, a content type for the contract, named arguments for the round
trip, and a body of text or CBOR and headers for each principal in the
recording command.

The fuzz test of the DSN found a fault that `v0.1.0` has for Couchbase too:
`net/url` reads the host `::` as `:`. `dbimp.ParseURL` now refuses it.

Step 16 wrote these requests. Step 20 sends them after a maintainer approves the
release that holds the driver, and each names that tag:

1. `dburl`: add a scheme whose `Driver` and `Dialect` are `surrealdb` (D47),
   with the `GoPackage` `github.com/xo/dbimp/surrealdb` and `RequiresCGO`
   false. Its generator writes
   `surrealdb://user:pass@host:port/<namespace>/<database>`, and passes the
   keys `tls`, `auth` and `encoding` through (D48, D49 and D51). It adds no
   port, because the driver uses 8000 (dburl D34). Aliases such as `surreal` are for
   `dburl` and a maintainer.
2. `usql`: add `drivers/surrealdb`, which imports the driver. Its `Version`
   asserts `*sql.DB`, takes a `Conn`, and calls `surrealdb.Version` inside
   `Conn.Raw` (D57). Each statement of a query is a result set (D52), so it
   shows each one.
3. `dbmeta`: nothing to change now. Its entry already holds what the tests
   need. A model for SurrealDB is a question for a maintainer.

A maintainer committed steps 1 to 17 on 2026-09-27 as `bd0f165`, and the workflow
passed on it, with 2.7.0 and 3.3.0 as both principals:
https://github.com/xo/dbimp/actions/runs/36316196918. That is the gate of
step 18. At a maintainer's request, the session tagged `v0.2.0` on `82c1902` the same day. It holds the
driver, and `dburl` released the scheme `surrealdb` in `v0.34.0`, checked
against `v0.2.0` (dburl D26). The `usql` session added `drivers/surrealdb` on
`v0.2.0` before step 20, in its commit `54c12a4` (W10). The release notes
and the GitHub release of step 19, and the requests of step 20, waited for
a maintainer. On 2026-09-29, a maintainer closed this item as overtaken: `v0.4.0` and
`v0.5.0` are the GitHub releases that hold the driver, and the step 20 of
`v0.5.0` in W13 reached `dburl`, `dbmeta` and `usql`. The tag `v0.2.0` stays,
with no GitHub release.

## W9. Write the Neo4j driver. Done.

A maintainer named Neo4j as the third target on 2026-09-27 (Q1 in
[PLAN.md](PLAN.md)). Cypher meets S by D58, so it is P1. `dbrun` runs the
Enterprise Edition under the evaluation agreement (D59). Follow
[DRIVER.md](DRIVER.md).

When the work began, `dburl` had no scheme for Neo4j, and `usql` had no
driver for it. A maintainer chose the aliases `nj`, `neo` and `n4j`. The `dbmeta`
session was asked for the entry of step 4 on 2026-09-27, with the facts
below, which this session read and did not measure:

- The image is `docker.io/library/neo4j`, and each release has a tag with
  `-enterprise`. On 2026-09-27 three lines were rebuilt that month: 4.4
  (4.4.48), 5.26, the release of long term support (5.26.31), and the
  monthly releases, the newest 2026.09.0. The support page of Neo4j gives
  5.26 hotfixes until 2028-06-06, gives each monthly release hotfixes until
  the next one, and ended the support of 4.4 on 2025-11-30.
- 4.4 cannot run under the evaluation agreement (D59), so the floor is 5.26
  and the ceiling is the newest monthly release.
- The HTTP interface is on port 7474. Bolt, on port 7687, is not HTTP.
- In the Community Edition every user is an administrator. The Enterprise
  Edition has the roles `PUBLIC`, which every user holds, `reader`, `editor`,
  `publisher`, `architect` and `admin` (the Operations Manual of Neo4j, read
  on 2026-09-27). `publisher` reads, writes, and makes new labels, property
  keys and types of relationship, and cannot make an index or a constraint,
  so it is the proposal for the ordinary user.

Steps 3 and 5a went in on 2026-09-27, staged for a maintainer to review:
[NEO4J.md](NEO4J.md) is the draft of step 3, and
`testdata/neo4j/features.json` is the survey, with every entry not measured.
The Query API of 5.19 and later, `POST /db/<database>/query/v2`, is the
interface to measure. It names the columns before the rows, and it has
explicit transactions from 5.26.

Steps 4 to 9 went in on 2026-09-27, staged for a maintainer to review:

- Step 4: dbmeta commit `1335428` on `main` holds the entry, from
  dbmeta D106, with `neo4j-5.26.31` and `neo4j-2026.09.0` in the Tested tier.
- Step 6: `testdata/neo4j/` holds the recordings of every request of
  `requests.json` on both releases, as both principals, and
  `manifest.json`. Every entry of `features.json` is settled against
  2026.09.0: APOC and decimal are `no`, and every other entry is `yes`.
- Step 7: the leads of Gemini and DeepSeek, and what the servers answered,
  are in the Second opinions of [NEO4J.md](NEO4J.md).
- Step 8: [NEO4J.md](NEO4J.md) was complete, apart from the type table and
  the interface table of step 10.
- Step 9: D60 to D69 in [decisions/](decisions/README.md). A maintainer chose the path, the
  positional arguments, the three ways to cancel, the temporal types and the
  context of a transaction, and accepted the ten decisions, on 2026-09-27.

Steps 10 to 17 went in on 2026-09-27, staged for a maintainer to review:

- Step 10: `neo4j/tables_test.go` writes the type table and the interface
  table into [NEO4J.md](NEO4J.md).
- Steps 11 to 13: the package `neo4j/`, with its replay tests of the
  recordings, the contract, the tests of the cancel of D67 against a fake
  server with recorded answers, and the tests of the DSN. The fuzz tests of
  the DSN, of a duration and of a date ran for 60 seconds each and found
  nothing.
- Steps 14 and 14a: `neo4j/integration_test.go` passed on 5.26.31 and
  2026.09.0 as both principals. Every entry of the survey names its test.
- Step 15: the workflow needs no new job, because its matrix comes from the
  folders under `testdata/`. `DBMETA_COMMIT` moved to `19a8a9a`, which names
  the URL of Neo4j (dbmeta D109).
- Step 17: the row of [TARGETS.md](TARGETS.md) names the package.

The work found a fault in the root package: `dbimp.ArrayRows` took a row
with fewer values than columns, and kept the values of the row before in
the gap. It now returns `ErrColumnCount`, as [DESIGN.md](DESIGN.md) says.

Step 16 wrote these requests. Step 20 sends them after a maintainer approves the
release that holds the driver, and each names that tag:

1. `dburl`: add a scheme whose `Driver` and `Dialect` are `neo4j` (D60),
   with the aliases `nj`, `neo` and `n4j` that a maintainer chose, the `GoPackage`
   `github.com/xo/dbimp/neo4j` and `RequiresCGO` false. Its generator writes
   `neo4j://user:pass@host:port/<database>`, and passes the keys `tls` and
   `cancel` through (D61 and D67). It adds no port, because the driver uses
   7474, or 7473 with `tls=true` (dburl D34). A path that is empty means the database `neo4j`. The tools
   of Neo4j write `neo4j://host:7687` for Bolt, which this driver does not
   speak.
2. `usql`: add `drivers/neo4j`, which imports the driver. Its `Version` runs
   `CALL dbms.components() YIELD name, versions WHERE name = 'Neo4j Kernel'
   RETURN versions[0]`, which the ordinary user can run (recorded). A
   statement with no `RETURN`, such as `CREATE (:A)`, gives a result set with
   no columns, which `tblfmt` writes as `psql` does from `v0.19.1` (tblfmt
   D31).
3. `dbmeta`: nothing to change now. `dbrun` names the URL of Neo4j from
   dbmeta D109. A model for Neo4j is a question for a maintainer.

A maintainer committed steps 1 to 17 on 2026-09-27 as `b475894`, and the workflow
passed on it, on 5.26.31 and 2026.09.0:
https://github.com/xo/dbimp/actions/runs/36330535630. That is the gate of
step 18. The tag `v0.3.0` is on `b475894`, and `v0.4.0` is the first GitHub
release that holds the driver. The release notes of `v0.3.0`, and the
requests of step 20, waited for a maintainer. On 2026-09-29, a maintainer closed this item as
overtaken: `v0.4.0` and `v0.5.0` hold the driver, and the step 20 of
`v0.5.0` in W13 reached `dburl`, `dbmeta` and `usql`. The tag `v0.3.0`
stays, with no GitHub release. dburl D28 added
the scheme `neo4j` on 2026-09-28, and dburl `v0.35.0` holds it.

## W10. Fix the faults that usql found in the SurrealDB driver. Done.

The `dbmeta` session ran `usql` at commit `54c12a4`, which pins `v0.2.0` of
the SurrealDB driver, against 3.3.0 on 2026-09-27. It found two faults:

1. A statement that returns no rows gives a result set with no columns, and
   `tblfmt` `v0.16.0` refused it with "result set has no columns". The
   statement still ran. `tblfmt` settled it on its side in its D31, released
   in `v0.19.1`, which `usql` requires. So D52 stands, and the driver does
   not change (Q12 in [PLAN.md](PLAN.md)).
2. A record id inside an array prints as the fields of `RecordID`, such as
   `[{"Table": "book", "ID": "earthsea"}]`. D70 gives it `MarshalText`, and
   `TestRecordIDText` holds it. That change is committed in `b475894`, and a maintainer
   accepted D70 on 2026-09-29.

The session also reported that a `usql` user who writes `$1` gets a parse
error from the server, and that `\bind` passes positional arguments, which
the driver refuses by D50. `usql` has no way to pass `sql.Named`. D50 does
not change.

On 2026-09-27 every SurrealDB server of `dbrun` belonged to the owner
`dbimp-w8`, so this item measured nothing on a server. The facts come from
the recordings of 3.3.0, from the source of `usql` and of `tblfmt` v0.16.0,
and from `tblfmt` run on a result set with no rows.

A fix reaches `usql` only in a new release of `dbimp`, by steps 18 to 20 of
[DRIVER.md](DRIVER.md). The first fault needs nothing more, and a maintainer accepted
D70 on 2026-09-29, so this item is done. The tag `v0.3.0` holds the fix of
the second fault, and `usql` has it through `v0.4.0`.

## W11. Write the InfluxDB driver. Done.

InfluxDB was the next target, by D73. Follow [DRIVER.md](DRIVER.md) from step
2. After InfluxDB come ArangoDB, Databend, TDengine, Apache Pinot,
rqlite, libSQL and then Avatica (D73, D74 and D88). Each one gets a work
item of its own when its turn comes.

Step 3 went in on 2026-09-28 for each target that D73 names, staged for a maintainer
to review: [INFLUXDB.md](INFLUXDB.md), [CRATEDB.md](CRATEDB.md),
[ARANGODB.md](ARANGODB.md), [DATABEND.md](DATABEND.md),
[TDENGINE.md](TDENGINE.md), [PINOT.md](PINOT.md), [RQLITE.md](RQLITE.md) and
[LIBSQL.md](LIBSQL.md). Each is a draft, with every fact not measured, and
each lists its open questions for a maintainer at its end. D76 names the Databend,
libSQL and CrateDB drivers ahead of their turn.

A maintainer decided these on 2026-09-28, and they are staged for review:

- D75: Flux meets S, so Flux does not rule out InfluxDB 2.
- D77: a JSON result that is an array of objects becomes rows by rule 2 of
  D18. D80 amends it.
- D78: one driver, `influxdb`, serves InfluxDB 1, InfluxDB 2, and InfluxDB 3
  and later, as flavors. The dialect `influxdb` is SQL, on InfluxDB 3 and
  later only. The dialect `influxql` is InfluxQL, on every release. The
  driver does not speak Flux. The key `sqlmode` chooses the language when
  the driver connects.
- D79: the tests run 1.13.1, 2.9.1, 3.9.13 and 3.11.5 in the Tested tier, and
  1.11.8, 2.8.0 and 3.10.6 in the Nightly tier.

On 2026-09-28, dburl D29 added the schemes `influxdb` and `influxql` of
D78, as `a2f1a3a`, which dburl `v0.35.0` holds.

On 2026-09-28, dbmeta D112 and dbmeta D114 added the `dbrun` entries for
InfluxDB 3, and for InfluxDB 1 and 2. `dbmeta` committed them the same day,
so step 4 is done.

Steps 5 to 8 went in on 2026-09-28, staged for a maintainer to review:

- Step 5a: `testdata/influxdb/features.json` asked Gemini, DeepSeek and four
  clients. Every entry has a verdict from a server.
- Step 6: `testdata/influxdb/requests.json` was recorded on all seven
  releases, as the administrator and, on InfluxDB 1 and 2, as the ordinary
  user. For it, `-ordinary` of the recorder can be empty for a release that
  has no ordinary user, and a request can name its `releases`. A response
  whose body the server closed early is kept with `truncated`, and `Replay`
  closes it early too.
- Step 7: the leads of Gemini and DeepSeek were tested on 1.13.1, 2.9.1 and
  3.11.5.
- Step 8: [INFLUXDB.md](INFLUXDB.md) holds every measured fact.

A maintainer decided the rest of step 9 on the same day: D80 (the columns of SQL
come from `DESCRIBE`), D81 (a series of InfluxQL is a result set with its
name and its tags), D82 (the DSN), and D83 (chunks only on InfluxDB 1, the
gaps in `statement_id`, and the numbers of InfluxQL).

Steps 10 to 17 went in on 2026-09-28, staged for a maintainer to review:

- Steps 10 to 13: the package `influxdb/`, its type table and interface
  table in [INFLUXDB.md](INFLUXDB.md), the contract, the replay of every
  recording, and the DSN tests. The fuzz test ran for 60 seconds, with 20
  million inputs, and found nothing.
- A maintainer decided D85 on the same day: the driver takes INSERT of the `influx`
  shell and sends it to `/write`, and sends DELETE to the server. On
  2026-09-29 the maintainer accepted D86, the three fields that let RoundTrip serve
  InfluxDB, and added the rule for the column time to D83.
- Steps 14 and 14a: every integration test passed on all seven releases, one
  at a time, as both principals where the release has an ordinary user.
- Step 15: the job `releases` selects a release of the Staged tier by its
  cadence (dbmeta D120), and fails when a product has no release. It pins dbmeta
  `415e830`, which prints the `url` of D82 for each InfluxDB principal. The
  Test step of the workflow passed with that pin on 1.13.1, 2.9.1 and 3.11.5
  on 2026-09-29.
- Step 17: the row in [TARGETS.md](TARGETS.md) names the package.

The requests of step 16, which step 20 sends after the release that holds
the driver:

1. To `dburl`: the schemes `influxdb` and `influxql` of dburl D29 already
   name the `GoPackage` `github.com/xo/dbimp/influxdb`, and their generators
   write the URL of D82. Please make sure that `RequiresCGO` is false for
   both, and that `GenInfluxQL` keeps the keys `describe`, `chunked`, `rp`
   and `tls` of the URL, which the driver reads (D82 and D83).
2. To `dbmeta`: dbmeta has no model for InfluxDB, so there is nothing to
   measure on the package yet. When a model comes, it reads the driver
   `influxdb`, whose dialect `influxdb` is SQL with an `information_schema`,
   and whose dialect `influxql` has the SHOW statements (D78).
3. To `usql`: add `drivers/influxdb/influxdb.go`, which imports
   `github.com/xo/dbimp/influxdb` for the schemes `influxdb` and `influxql`.
   It reads the version with `influxdb.Version` and the dialect with
   `influxdb.Dialect`, each inside `sql.Conn.Raw` (D78). An InfluxQL result
   has a result set for each series, so it needs `NextResultSet` (D81).

A maintainer committed steps 1 to 17 on 2026-09-29 as `8548135` and `e29bd29`. The
workflow passed on `e29bd29`, on 1.13.1, 2.9.1, 3.9.13 and 3.11.5, which is
the gate of step 18:
https://github.com/xo/dbimp/actions/runs/36469657061. At a maintainer's request, the
session tagged `v0.4.0` on `e29bd29` and published it the same day, which is the
gate of step 19: https://github.com/xo/dbimp/releases/tag/v0.4.0. The
requests of step 20 waited for a maintainer. On 2026-09-29, a maintainer closed this item as
overtaken: the step 20 of `v0.5.0` in W13 reached `dburl`, `dbmeta` and
`usql`, and `usql` checked the InfluxDB driver of `v0.5.0` on a server.

## W12. Write the CrateDB driver. Dropped.

CrateDB was second in the order after Neo4j (D73). A maintainer decided on
2026-09-29 that dbimp writes no driver for it (D88). `usql` reaches it with
`pgx` on the PostgreSQL wire protocol, which the `dbmeta` session measured
on 6.4.5 that day, and `dbmeta` reads it through a dialect of its own. A maintainer,
and not this session, asks the `dbmeta` session for the dialects of CrateDB and
CockroachDB. Step 3 of the driver is in [CRATEDB.md](CRATEDB.md), which stays as
the record of why. ArangoDB is the next driver.

## W13. Write the ArangoDB driver. Done.

ArangoDB is the next target, by D73 and D88. Follow [DRIVER.md](DRIVER.md).
Step 1 is done by D73, and step 2 by D75 and the entry of dbmeta D112, which
starts 3.12.12. Step 3 is in [ARANGODB.md](ARANGODB.md). A maintainer asked on
2026-09-29 for the work to begin.

Steps 4 to 17a went in on 2026-09-29:

- Step 5a and step 6: `testdata/arangodb/features.json` and the recordings of
  3.12.12, as both principals. The recorder now writes a captured value into
  a header too, for `x-arango-trx-id`.
- Step 7: the leads of Gemini and DeepSeek were tested. In the second round,
  on 2026-09-29, DeepSeek gave no answer.
- Step 9: a maintainer decided D89 to D94, D99, D103, D104 and D106 on 2026-09-29.
  D94 is the convention of every HTTP driver: the secret is the password,
  and `auth=basic|bearer`.
- Steps 10 to 14a: the package `arangodb/`, its tables, the contract, the
  replay tests, the DSN tests, and the integration tests, which passed on
  3.12.12 as both principals.
- Step 15: CI runs `arangodb-3.12.12`. dbmeta printed the `url` of D93 for
  it from 29395a1, and the pin moved to 00d9f72, which holds it. The
  integration tests passed against that commit on 2026-09-29, as both
  principals. `actionlint` passes on the workflow.
- Step 17a: `## Compared with Couchbase` is in ARANGODB.md, and D97 gave
  SurrealDB, Neo4j and InfluxDB the same section. A maintainer reviewed them before
  step 18 (D97).

A maintainer committed steps 4 to 17a on 2026-09-29 as `109da2c` and `611397c`. The
workflow passed on `611397c`, on every release of every driver, with
`arangodb-3.12.12` for the first time, which is the gate of step 18:
https://github.com/xo/dbimp/actions/runs/36501952076. At a maintainer's request, the
session tagged `v0.5.0` on `c6167b3`, on which the workflow passed too, and
published it the same day, which is the gate of step 19:
https://github.com/xo/dbimp/releases/tag/v0.5.0.

Step 20 sent the requests below on 2026-09-29, each naming `v0.5.0`:

- `dburl` checked `GenArangoDB` of `v0.36.0` against `arangodb.ParseDSN`,
  which needs no change, and staged dburl D32, where `arangodb` is no longer
  provisional.
- `usql` staged `drivers/arangodb` and the move to `v0.5.0`, and checked
  each change to the drivers of `v0.4.0` on a server. The error positions of
  Neo4j and the two columns named `name` of InfluxQL, which `usql` found in
  `v0.4.0`, are fixed.
- `dbmeta` has no model for ArangoDB, InfluxDB or Neo4j, and uses only the
  Couchbase driver, at `v0.1.0`. It moves its test module to `v0.5.0`, and
  runs the three releases of Couchbase, after a maintainer decides on the change that
  it has staged. So this item stays open until `dbmeta` reports.

`dbmeta` moved its test module from dbimp `v0.1.0` straight to `v0.6.0`
instead, on 2026-09-29, as dbmeta `03876ce`, and the three releases of
Couchbase passed there. That closed this item.

The release that holds this driver also carries D95, D96, D100, D105 and
D107, which change the drivers of `v0.4.0`, and the fixes of the review of
D97, such as `BeginTx` of SurrealDB. Step 20 tells `usql` of each:

- The tag of Neo4j now ends each statement (D95).
- The first column of an InfluxQL result set is `measurement` (D96).
- A Neo4j rollback now runs after its context ends (D100).
- An early `Close` of Neo4j rows stops a statement that runs on, and in a
  transaction reads the rest of the answer (D105).
- A failure before the first row no longer wraps `dbimp.ErrIncomplete`,
  which changes Couchbase (D107).

The requests of step 16, which step 20 sends after the release that holds
the driver:

1. To `dburl`: the provisional scheme `arangodb` of dburl D32, which dburl
   `v0.36.0` releases, matches D93. Please check `GenArangoDB` against the
   release: the path is the database, the query passes through, and the
   generator adds no port, because the driver uses 8529 (dburl D34).
2. To `dbmeta`: dbmeta has no model for ArangoDB, so nothing to measure yet.
3. To `usql`: add `drivers/arangodb/arangodb.go`, which imports
   `github.com/xo/dbimp/arangodb` for the scheme `arangodb`. It reads the
   version with `RETURN VERSION()`. A document arrives as one column that
   holds a map, and a projection as its columns (D89).

## W14. Add the key auth to the InfluxDB and Neo4j drivers. Done.

D94 gives every HTTP driver the key `auth=basic|bearer`, and D110 names the
drivers that take it. The InfluxDB and Neo4j drivers of `v0.5.0` send basic
authentication only (D82 and D61). Add the key to both, with `basic` as the
default, and `bearer`, which sends the secret as `Authorization: Bearer`,
and sends no user.

- InfluxDB 3 takes it (measured, in "Requests" of
  [INFLUXDB.md](INFLUXDB.md)). Measure it on InfluxDB 2, which took
  `Authorization: Token` in step 6.
- Neo4j offers Bearer in `Www-Authenticate` (recorded). Measure a Bearer
  token on 5.26.31 and 2026.09.0, which need a server that issues one.

Couchbase stays with basic authentication, and SurrealDB keeps its key
`auth` for the level of the user (D110). Record it in the next release.

It went in on 2026-09-29. A maintainer decided D116: `auth=bearer` sends `Token` to
InfluxDB 2, which refuses `Bearer`, and `Bearer` to every other release and
to Neo4j. The root package holds `dbimp.SetAuth` and `Query.Auth`, which the
ArangoDB, InfluxDB and Neo4j drivers share. `TestIntegrationBearer` passed on
InfluxDB 1.13.1, 2.9.1 and 3.11.5, where InfluxDB 1 refuses a token that is
not a JWT, and on Neo4j 5.26.31 and 2026.09.0, where the server refuses the
scheme. The accepting path of Neo4j is not measured, because dbrun runs no
identity provider.

## W15. Give every driver the same options. Done.

D109 gives every driver options for one statement, through the machinery
of the root package. Couchbase has them now (D40), and moves to that
machinery. For each driver:

1. Move `Option`, `WithOptions` and the order DSN, then context, then
   argument, into `dbimp.Option[T]`, `dbimp.WithOptions` and
   `dbimp.Resolve`, with a test of the order and of the removal of an
   `Option` argument.
2. Give each driver `WithTimeout`, `WithReadonly`, `WithParameter` and
   `WithDatabase`. Map each one to the setting of its server, measure it,
   and return an error that wraps `dbimp.ErrNotSupported` where the server
   has none. These are the leads, which step 6 of each driver measures:

   | Driver | `WithTimeout` | `WithReadonly` | `WithDatabase` |
   | --- | --- | --- | --- |
   | Couchbase | `timeout` | `readonly` | `query_context` |
   | Neo4j | `maxExecutionTime` on 2026.04 and later | `accessMode: READ` | the path of the request |
   | ArangoDB | `options.maxRuntime` | not known | the path of the request |
   | SurrealDB | not known | not known | the header `Surreal-DB` |
   | InfluxDB | not known | not known | `db` |

3. Give each driver an option for each key of its DSN that can change for
   one statement, with the same meaning (D109).
4. Write the options into the section "Compared with Couchbase" of each
   product document, and into the table of interfaces where they change it.

Record it in the next release. It adds to the API of every driver, and
changes the type of `couchbase.Option`, which stays source compatible.

It went in on 2026-09-29. The root package holds `options.go`, with
`MarshalParams` for the keys of `WithParameter`. The gate
`TestEveryDriverTakesTheCommonOptions` holds the five common functions and
the alias `Option` in each driver, and step 12 of [DRIVER.md](DRIVER.md)
holds the rest. The measurements settled the leads:

| Driver | `WithTimeout` | `WithReadonly` | `WithDatabase` | Options of the DSN |
| --- | --- | --- | --- | --- |
| Couchbase | `timeout` | `readonly` | `query_context` | `WithQueryContext`, `WithScanConsistency`, `WithDurability`, `WithTransactionTimeout` |
| Neo4j | `maxExecutionTime`, in whole seconds, on 2026.04 and later | `accessMode: READ` | the path | `WithCancel` |
| ArangoDB | `options.maxRuntime`, in seconds with a fraction | a read-only transaction only | the path | `WithBatch`, `WithCancel` |
| SurrealDB | `dbimp.ErrNotSupported` | `dbimp.ErrNotSupported` | `Surreal-DB` | `WithNamespace` |
| InfluxDB | `dbimp.ErrNotSupported` | `dbimp.ErrNotSupported` | `db` | `WithRetentionPolicy`, `WithChunked`, `WithDescribe` |

Each product document holds the measurements, and D109 holds what the work
settled. The integration tests passed on Neo4j 5.26.31 and 2026.09.0,
ArangoDB 3.12.12, SurrealDB 2.7.0 and 3.3.0, InfluxDB 1.13.1, 2.9.1 and
3.11.5, and Couchbase 8.0.3.

## W16. Write the Databend driver. Done.

Databend is the next target, by D73 and D88. A maintainer named it at step 1 on
2026-09-29. Follow [DRIVER.md](DRIVER.md). Step 3 is in
[DATABEND.md](DATABEND.md), and D76 decides that this driver replaces the
Go driver in `usql` and `dburl`.

Step 2 went in on 2026-09-29. `dbrun` starts `databend-1.2.881` and
`databend-1.2.948`, both in the Staged tier with the cadence `tested`, so
step 14 runs both. `POST /v1/query` answered `SELECT version()` on both, as
`root` and as `dbmeta_user`, so R, H and S hold.

Steps 5a to 8 went in on 2026-09-29:

- Step 5a: `testdata/databend/features.json`, from Gemini, DeepSeek,
  databend-go and the Python driver of bendsql.
- Step 6: the recordings of 1.2.881 and 1.2.948, as both principals. The
  recorder gained `follow`, which reads each page by `next_uri`, and it
  escapes a kept value inside a JSON body, for `session.internal`.
- Step 7: DeepSeek gave seven leads, and each was tested. Gemini timed out
  three times and gave no answer.
- Step 8: DATABEND.md holds the measured facts. Each entry of
  `features.json` has a verdict.

Step 9 is D117 to D123, which a maintainer decided on 2026-09-29. D124, decided
the same day, amends D120: a decimal argument goes as a string,
because the server reads a JSON number with a fraction as a `Float64`.

Steps 10 to 17a went in on 2026-09-29:

- Steps 10 to 13: the package `databend/`, its tables, the contract, the
  replay tests, the unit tests of the types and the options, and the DSN
  tests. The fuzz test ran for 60 seconds and found nothing.
- Steps 14 and 14a: the integration tests passed on 1.2.881 and 1.2.948, as
  both principals, with the round trip of every type. They ran with the URL
  of D117, which the entry of dbrun does not print yet (below).
- Step 15: the workflow needs no change but its pin. The `dbmeta` session
  dropped `?sslmode=disable` from the `url` of both principals in dbmeta
  `7907cd9`, on 2026-09-29, and the pin moved there from `00d9f72`. The
  integration tests passed with that `url`, as `dbrun` prints it, on both
  releases, as both principals. The first push, `198a3ed`, ran before the
  move, and its two Databend jobs failed on the key `sslmode`, as expected.
- Step 16: `SELECT version();` gives the version to both principals. The
  requests below wait for the release.
- Step 17a: `## Compared with Couchbase` is in DATABEND.md, and a maintainer
  reviewed it on 2026-09-29. He decided D125 for the one difference that no
  decision explained: `RowsAffected` returns an error for a statement whose
  result names no count, such as `REPLACE INTO`.

A maintainer committed steps 2 to 17a on 2026-09-29 as `198a3ed`, and the pin as
`54e9563`. The workflow passed on `54e9563`, on every release of every
driver, with both releases of Databend for the first time, which is the gate
of step 18: https://github.com/xo/dbimp/actions/runs/36566730781. At a maintainer's
request, the session tagged `v0.6.0` on `54e9563` and published it the same
day, which is the gate of step 19:
https://github.com/xo/dbimp/releases/tag/v0.6.0. The release also holds the
options of W15 (D109) and the key `auth` of W14.

Step 20 sent the requests below on 2026-09-29, each naming `v0.6.0`. This
item stays open until each session reports its change as staged.

`dburl` reported the same day that `GenDatabend` matches `databend.ParseDSN`
of `v0.6.0` with no change, and released it in dburl `v0.37.0` (dburl D39).
`dbmeta` moved to `v0.6.0` as dbmeta `03876ce`, which needed nothing for
Databend.

`usql` staged its switch to `v0.6.0` and dburl `v0.37.0`, and measured it on
both releases. It found that D122 dropped `USE` and `SET` between its
statements, because `database/sql` calls `ResetSession` each time a
connection goes back to the pool. A maintainer decided D126 the same day, which drops
`ResetSession`. It also found that a DDL statement, whose result names no
count, gives no `RowsAffected` (D125), and `usql` maps that error to 0 in its
driver. D126 needs a release, which this item waits for.

At a maintainer's request, the session released D126 in `v0.6.1` on `42e2f36`, on
which the workflow passed on every release, and sent it to `usql` the same
day: https://github.com/xo/dbimp/releases/tag/v0.6.1.

`usql` staged its move to `v0.6.1` the same day, with the switch of
`drivers/databend` and dburl `v0.38.0`. On both releases, through `*sql.DB`,
`use system` then `select current_database()` gave `system`, a `SET` read
back, and a transaction worked. That closed this item.

1. To `dburl`: dburl D39, staged, moves the scheme `databend` to
   `github.com/xo/dbimp/databend`. Please check `GenDatabend` against the
   release: the path is the database, the keys `tls`, `auth`, `cancel` and
   `timezone` pass through, and the generator adds no port, because the
   driver uses 8000 (D117).
2. To `dbmeta`: dbmeta has no model for Databend, so nothing to measure
   yet. The `url` of the entry has the form of D117 (step 15).
3. To `usql`: change `drivers/databend/databend.go` to import
   `github.com/xo/dbimp/databend`, which replaces
   `github.com/datafuselabs/databend-go` (D76). It reads the version with
   `SELECT version();`, which works for both principals. The metadata reads
   `information_schema` with `?`, which the driver binds on the server
   (D120).

## W17. Read Databend in Arrow as well as JSON. Done.

This item has the lowest priority of the backlog. A maintainer asked for it on
2026-09-29, in D119. The Databend driver read JSON only. Arrow is a binary
encoding, so it needed a maintainer's approval before any code (D13). A maintainer approved it
on 2026-12-14, written here with the standard library, in the package
`github.com/xo/dbimp/arrow` so that no other driver links it (D239). The work
is done. A maintainer confirmed D241 and its choices on 2026-12-16.

- Done: the measure on 1.2.881 and 1.2.976 is in [DATABEND.md](DATABEND.md), under "Arrow, measured on
  2026-12-14", and the exchanges are in `testdata/databend/`. A `Bitmap` arrives as bytes in Arrow.
  1.2.948 is no longer in `dbrun`, so it was not measured again.
- Done: the package `arrow` reads the stream, and the Databend reader sits beside the JSON one, through the
  `pageReader` interface (D108 and D119). The DSN key `encoding` chooses it, and JSON stays the default (D241).
- Not done: a `Variant` that arrives as JSONB, from 1.2.881 and from version 1 of 1.2.976, is refused with
  `dbimp.ErrNotSupported`. The driver does not decode JSONB.
- Not done: an option of one statement for the encoding, which D109 allows if a maintainer wants it.

## W18. Write the TDengine driver. Dropped.

TDengine is the next target, by D73 and D88. A maintainer named it at step 1 on
2026-09-29. Follow [DRIVER.md](DRIVER.md). Step 3 is in
[TDENGINE.md](TDENGINE.md). `usql` has no driver for TDengine, so this
driver replaces none (D24), and `dburl` holds the provisional scheme
`tdengine` (dburl D36).

Step 6 measures first the question at the end of TDENGINE.md: whether the
server drops an error that comes after some rows, and whether
`restfulRowLimit` cuts a result with no sign. Either one meets a condition
of "When it cannot be a driver" in DRIVER.md, and then the work stops for
a maintainer.

Step 2 went in on 2026-09-29: R, H and S hold on 3.3.8.8 and 3.4.2.8, as
both principals. The first measurement of step 6 stopped the work: a query
killed while its result streams ends with a valid body, `code` 0 and a
`rows` that counts only what was sent, on both releases (TDENGINE.md,
Errors). So the server cuts a result short with no sign (D21), and the work
waits for a maintainer.

A maintainer asked on 2026-09-29 for the WebSocket interface to be measured first.
It reports the failure that REST loses: after `DROP DATABASE` during the
fetches, the next `fetch` answered `code` 24 on both releases, where REST
ended with `code` 0 and a partial `rows`. Its rows arrive as binary blocks
of taosd, and it is no request of HTTP for each statement (D14). The work
waits for a maintainer again.

A maintainer decided the same day that dbimp writes no driver for TDengine, and moved
it to P3 (D127). TDENGINE.md stays as the record of why. Apache Pinot is the
next target.

## W19. Write the Apache Pinot driver. Done.

Apache Pinot is the next target, by D73 and D127. A maintainer named it at step 1 on
2026-09-30. Follow [DRIVER.md](DRIVER.md). Step 3 is in [PINOT.md](PINOT.md).
`usql` has no driver for Pinot, so this driver replaces none (D24), and
`dburl` holds the provisional scheme `pinot` (dburl D36).

Step 6 measures first two points that can stop the work for a maintainer: Pinot takes
no insert, update or delete of rows through SQL, which DRIVER.md names as a
stop, and the Broker builds each whole result before it sends it, which
the cursor of `getCursor=true` can page.

Step 2 went in on 2026-09-30: R, H and S hold on 1.4.0 and 1.5.1, as both
principals. The first measurements of step 6 found that the Broker refuses
every insert, update and delete of rows, on both engines, and that the cursor
pages a result (PINOT.md, Parameters). The work waited for a maintainer, as DRIVER.md
says for a server that refuses one of insert, select, update and delete, and
D128 was decided the same day: the driver runs queries and takes no write.

Steps 5a to 9 went in on 2026-09-30:

- Step 5a: `testdata/pinot/features.json`, from Gemini, DeepSeek, the Go
  client and the JDBC client.
- Step 6: the recordings of 1.4.0 and 1.5.1, as both principals. The
  recorder gained `-second` and `"server": "second"`, so that the setup of
  the script makes its tables and loads its rows through the Controller,
  which the `dbmeta` session publishes as the second port of the entry.
- Step 9 is D128 to D133, which a maintainer decided on 2026-09-30. He accepted
  D134 the same day, after the commit. It amends D133: the driver cancels
  only a query whose answer has not arrived.

Steps 10 to 17a went in on 2026-09-30:

- Steps 10 to 13: the package `pinot/`, its tables, the contract, the
  replay tests, the unit tests of the literals, the types and the options,
  and the DSN tests. The fuzz test ran for 60 seconds and found nothing.
- Steps 14 and 14a: the integration tests passed on 1.4.0 and 1.5.1, as
  both principals, with the round trip of every type. The type tests load
  their rows through the Controller, with a connector of the tests that
  sends each write of `dbimptest.RoundTrip` there. The ordinary user can
  read only `baseballStats` (dbmeta D112), so it gets HTTP 403 for the
  tables of the tests, and the administrator runs the rest. On 1.4.0 the
  test of the cancel skips, because its Broker has query cancellation off.
- Step 15: the workflow exports `<PRODUCT>_SECOND_ADDRESS` from
  `secondAddress`. The first push, `7f29343`, ran at the pin `7907cd9`, and
  its two Pinot jobs failed, as expected, because that entry of `dbrun` gave
  an `http` URL and no Controller. The `dbmeta` session committed both
  changes as dbmeta `6b24b13` on 2026-09-30, and the pin moved there.
- Step 16: no statement on the Broker gives the version, for either
  principal. `SELECT version()` fails with 700, and `GET /version` of the
  Broker is HTTP 404. The Controller gives it with no user (PINOT.md,
  Principals). The requests below wait for the release.
- Step 17a: `## Compared with Couchbase` is in PINOT.md, and a maintainer
  reviewed it on 2026-09-30.

A maintainer committed the type work of W20 and W21 and the pin on 2026-09-30 as
`25131b5`. The workflow passed on `25131b5`, on every release of every
driver, with both releases of Pinot for the first time, which is the gate
of step 18: https://github.com/xo/dbimp/actions/runs/36682954332. Its first
attempt failed on `TestIntegrationErrors` of Databend 1.2.881 only, and a
second attempt of that job passed. At a maintainer's request, the session tagged
`v0.7.0` on `25131b5` and published it the same day, which is the gate of
step 19: https://github.com/xo/dbimp/releases/tag/v0.7.0.

Step 20 sent the requests below on 2026-09-30, each naming `v0.7.0`. The
request to `dburl` also asks it to make `GenPinot` add no port, because it
adds 8000, and the request to `usql` names the Go types that D136 to D139
change.

`dburl` reported the same day that dburl D43 settles the scheme `pinot`
against `pinot.ParseDSN` of `v0.7.0`, and that `GenPinot` adds no port, so
the driver uses 8099. The 8000 had come from the port of the Broker in the
entry of `dbrun`. It released the change in dburl `v0.39.0`. `dbmeta`
staged its move to `v0.7.0`, which named no type of `dbimp`, and its
Databend and Couchbase models passed on it. `usql` staged `drivers/pinot`
and its move to `v0.7.0` and dburl `v0.39.0`. Through its own binary, the
types of D138 and D139 printed as ISO 8601 on Neo4j, Databend and InfluxDB,
and nothing in `usql` named a type that `v0.7.0` removed. That closed this
item.

A maintainer committed steps 2 to 17a on 2026-09-30 as `7f29343`. He settled the
`JSON` column that the multi-stage engine names `STRING` the same day with
D135: a value has the Go type that fits the type that the server names.

1. To `dburl`: dbimp D129 settles the provisional scheme `pinot` (dburl
   D36). Please set its `GoPackage` to `github.com/xo/dbimp/pinot` and
   `RequiresCGO` to false. The URL is `pinot://user:password@host:port`,
   with no path, and the driver refuses a path. With no port, the driver
   uses 8099, the port of a Broker, so the generator adds none (dburl D34).
   The keys `tls`, `auth`, `cancel` and `engine` pass through, and any
   other key is refused.
2. To `dbmeta`: dbmeta has no model for Pinot, so there is nothing to
   measure yet. The `url` of the entry has the form of D129, and
   `secondAddress` names the Controller (step 15).
3. To `usql`: `usql` has no driver for Pinot, so this is a new driver:
   `drivers/pinot/pinot.go` imports `github.com/xo/dbimp/pinot`. No
   statement gives the version, so its `Version` cannot run SQL. The driver
   takes no write, and a write fails with the error of the server (D128).

## W20. Map the types of every driver onto one list of kinds. Done.

A maintainer asked for this on 2026-09-30, after D135. He asked for a table of every
type that every driver supports, with its Go type, for the types that the
root package would share, and for a step of [DRIVER.md](DRIVER.md) that maps
the types of a new driver, with two models, before any code is written.

The first part went in on 2026-09-30:

- D136 fixed the five breaks of D135 that an audit found: the Databend
  geometry follows `geometry_output_format`, the InfluxDB `Duration` is a
  `time.Duration`, a Couchbase value that disagrees with its signature is an
  error, a scan type is `T` for a nullable column, and a type with no Go type
  keeps its text.
- Gemini and DeepSeek reviewed the kinds and the shared types.
- D137 made [TYPES.md](TYPES.md), with the list of kinds and the table of
  every driver, which `TestTheTypeMatrixIsCurrent` writes from the product
  documents, and step 8a of [DRIVER.md](DRIVER.md). The type table of each
  product document has the column Kind, which `TestEveryTypeHasAKind` holds.

A maintainer reviewed the staged changes, which held the table of
[TYPES.md](TYPES.md), and committed them on 2026-09-30 as `25131b5`. That
closed this item.

## W21. Define the types of D138. Done.

A maintainer decided D138 on 2026-09-30, and D139, which adds `OffsetTime` and
`Vector`, the same day. This item carries both out.

The work went in on 2026-09-30:

- `civil.go` in the root package holds `Date`, `LocalTime`, `OffsetTime`,
  `LocalDateTime`, `Interval` and `Vector[T]`, with ISO 8601 in both
  directions, and `Assign` converts each one for a `*string`, a `*time.Time`
  and an `sql.Null` of either.
- Neo4j reads and sends the six types, and `neo4j.Time`, `neo4j.Date`,
  `neo4j.LocalTime`, `neo4j.LocalDateTime`, `neo4j.Duration` and
  `neo4j.Vector` are gone.
- Databend reads a `Date`, an `Interval`, a `UInt64` and a `Vector` as a
  `dbimp.Date`, a `dbimp.Interval`, a `uint64` and a `dbimp.Vector[float32]`.
  It sends an interval in the form of the server, because the server takes
  no ISO 8601 part with a sign, and refuses an interval argument with a
  fraction of a microsecond, which the server drops.
- InfluxDB reads a `Date32` and a `Date64` as a `dbimp.Date`, a `Time32` and
  a `Time64` as a `dbimp.LocalTime`, and an `Interval` as a
  `dbimp.Interval`, and sends an interval in the form of the server.
- The integration tests passed on Neo4j 2026.09.0 and 5.26.31, Databend
  1.2.881 and 1.2.948, and InfluxDB 1.13.1, 2.9.1, 3.9.13 and 3.11.5, before
  D139. They ran again on Neo4j and Databend after it.

A maintainer committed the work on 2026-09-30 as `25131b5`, and approved its
release in `v0.7.0` the same day. The notes of the release say which Go type
changes for a caller of each driver. That closed this item.

## W22. Write the rqlite driver. Done.

rqlite is the next target, by D73. A maintainer named it at step 1 on 2026-09-30,
after the release of `v0.7.0`. Follow [DRIVER.md](DRIVER.md). Step 3 is in
[RQLITE.md](RQLITE.md). `usql` has no driver for rqlite, so this driver
replaces none (D24), and `dburl` holds the provisional scheme `rqlite`
(dburl D36). The `dbmeta` session staged a model for rqlite the same day
(dbmeta D148), which runs through gorqlite until this driver exists.

Steps 2 to 8a went in on 2026-09-30, staged for a maintainer's review:

- Step 2: `dbrun` starts `rqlite-9.4.5` and `rqlite-10.3.6`, both in the
  Staged tier with the cadence `tested`. `POST /db/query` answered
  `SELECT sqlite_version()` on both, as `admin` and as `dbmeta_user`, so R,
  H and S hold.
- Step 5a: `testdata/rqlite/features.json`, from Gemini, DeepSeek, gorqlite
  and pyrqlite.
- Step 6: the recordings of 9.4.5 and 10.3.6, as both principals. rqlite has
  one namespace, which the `dbmeta` session shares, so each request of the
  script makes and drops its own tables with the prefix `dbimp_`. The first
  run left `PRAGMA foreign_keys = ON` on the shared write connection of
  10.3.6 for four minutes, and the session told `dbmeta`. The script now
  turns it off.
- Step 7: both models were asked twice. Four of their leads proved wrong on
  the server, among them that a read runs on after the client leaves.
- Step 8: RQLITE.md holds the measured facts, and each entry of
  `features.json` has a verdict.
- Step 8a: the type table of RQLITE.md, which both models reviewed. A maintainer
  reviewed it on 2026-09-30 and decided D140: a column follows the rules of
  affinity of SQLite, a value that does not fit its column keeps the Go type
  of its JSON form, a `DATE` is a `dbimp.Date` and a `DATETIME` a
  `dbimp.LocalDateTime`, and `ANY` is not a supported type.

Step 9 is D141 to D145, which a maintainer decided on 2026-09-30: the DSN
`rqlite://user:password@host:port` with the keys `tls`, `level` and
`freshness` (D141), one statement a request, a query on `/db/request` and a
count of 0 for a statement that changes no rows (D142), each argument bound
on the server, with a string of the form `x'...'` written as a literal
(D143), no transactions (D144), and `db_timeout` from the deadline of the
context (D145).

Steps 10 to 17a went in on 2026-09-30, staged for a maintainer's review:

- Steps 10 to 13: the package `rqlite/`, its tables, the contract, the
  replay tests, the unit tests of the types, the arguments and the options,
  and the DSN tests. The fuzz test ran for 60 seconds and found nothing.
- Steps 14 and 14a: the integration tests passed on 9.4.5 and 10.3.6, as
  both principals, 127 on each with none skipped, with the round trip of
  every type. They found that 9.4.5 ignores `db_timeout` for a read on
  `/db/request`. A maintainer decided D146 the same day: `WithTimeout` ends the
  request at that time too, which stops a read on both releases. They also
  found that a BLOB in a column with no declared type is damaged when it is
  in the first row, and that a read of a table hides a later index from the
  plan, both in RQLITE.md.
- Step 15: the workflow needs no change but its pin. The `url` of the entry
  of `dbrun` is an `http` URL, which the driver refuses. The session asked
  the `dbmeta` session on 2026-09-30 for the form of D141, and it staged
  the change the same day, for a maintainer's review there. The integration tests
  passed with the `url` that the staged `dbrun` prints, 127 on each release
  with none skipped. The `dbmeta` session committed it as dbmeta `f7e3cbb`
  on 2026-09-30, with its rqlite model, and the pin moved there from
  `6b24b13`.
- Step 16: `SELECT sqlite_version()` gives the version of SQLite to both
  principals, and the header `X-Rqlite-Version` gives the release of
  rqlite on every answer. The requests below wait for the release.
- Step 17a: `## Compared with Couchbase` is in RQLITE.md. Every difference
  that a caller sees has a decision, or is a fact of the server. A maintainer
  reviewed it on 2026-09-30.

A maintainer committed steps 2 to 17a and the pin on 2026-09-30 as `af64706`. The
workflow passed on `af64706`, on every release of every driver, with both
releases of rqlite for the first time, which is the gate of step 18:
https://github.com/xo/dbimp/actions/runs/36701186227. At a maintainer's request, the
session tagged `v0.8.0` on `af64706` and published it the same day, which
is the gate of step 19: https://github.com/xo/dbimp/releases/tag/v0.8.0.
Step 20 sent the requests below on 2026-10-01, each naming `v0.8.0`. The
request to `dburl` also asks it to make `GenRqlite` add no port, because it
adds 4001. This item stays open until each session reports its change as
staged.

`dburl` reported the same day that dburl D44, staged, settles the scheme
`rqlite` against `rqlite.ParseDSN` of `v0.8.0`, and that `GenRqlite` adds no
port, so the driver uses 4001. That leaves no provisional scheme in `dburl`.
It released the change in dburl `v0.40.0` on 2026-10-01.

`usql` staged `drivers/rqlite` on `v0.8.0` the same day. `\copy` inserts with
no transaction, because `BeginTx` fails (D144), and the version comes from
the rqlite model of `dbmeta`, which runs `SELECT sqlite_version()`. On
10.3.6, through `usql`, each type of the type table printed as the driver
documents, `INSERT`, `UPDATE` and `DELETE` gave their counts, `\copy` copied
a quote, a NULL and a BLOB, `\dt`, `\d` and `\di` answered through the
model of `dbmeta`, and a missing table and a wrong password gave their
errors. It left no table and no `PRAGMA` on the server.

`dbmeta` staged its move to `v0.8.0` the same day, as dbmeta D151, which
amends dbmeta D148. Its tests and `dbrun` import this driver in place of
gorqlite, and the entry of `dbrun` gives the `rqlite://` URL as its `dsn`
too. The model reads a boolean of the `sqlite3` model directly again,
because each integer is an `int64` (D140). Both releases passed on the
driver, as both principals. That closed this item.

1. To `dburl`: dbimp D141 settles the provisional scheme `rqlite` (dburl
   D36). Please set its `GoPackage` to `github.com/xo/dbimp/rqlite` and
   `RequiresCGO` to false. The URL is `rqlite://user:password@host:port`,
   with no path, and the driver refuses a path. With no port, the driver
   uses 4001, so the generator adds none (dburl D34). The keys `tls`,
   `level` and `freshness` pass through, and any other key is refused.
2. To `dbmeta`: the rqlite model of dbmeta D148 runs through gorqlite.
   Please move it to `github.com/xo/dbimp/rqlite`, as dbmeta D101 moved
   Couchbase, and measure it. A number is an `int64` or a `float64` by the
   affinity of its column (D140), where gorqlite gave a `float64`, and the
   driver reads no `/status`.
3. To `usql`: `usql` has no driver for rqlite, so this is a new driver:
   `drivers/rqlite/rqlite.go` imports `github.com/xo/dbimp/rqlite`. Its
   `Version` can run `SELECT sqlite_version()`, which gives the version of
   SQLite, for both principals. The driver has no transactions (D144).

## W23. Write the libSQL and Turso driver. Done.

libSQL and Turso are the next target, by D73. A maintainer named them at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 is in
[LIBSQL.md](LIBSQL.md), and D76 names the package `libsql`, with `turso` as an
alias in `dburl`. `usql` has no driver for libSQL, so this driver replaces
none (D24).

Step 2 went in on 2026-10-01. `dbrun` starts `libsql-0.24.33`, in the Staged
tier with the cadence `tested`. `POST /v2/pipeline` answered
`SELECT sqlite_version()` as the administrator, so R, H and S hold.

Step 4: the entry has one user, by basic authentication. A maintainer decided on
2026-10-01 that it gets an ordinary user through a JWT. The session asked
the `dbmeta` session the same day for an entry that starts `sqld` with an
Ed25519 key, and prints the administrator with a token that can write and
`dbmeta_user` with a token that can only read.

Steps 5a to 9 went in on 2026-10-01:

- Step 5a: `testdata/libsql/features.json`, from Gemini, DeepSeek, the Go
  client and the TypeScript client.
- Step 6: the recordings of 0.24.33, as both principals. The recorder gained
  `"auth": "bearer"`, which sends the password of each URL as a Bearer
  token. The cursor of 500000 rows, 58MB, was measured with `curl` and not
  recorded.
- Step 7: both models were asked, and each lead was tested. Both were wrong
  that a disconnect leaves a statement running.
- Steps 8 and 8a: LIBSQL.md holds the measured facts and the type table,
  which a maintainer reviewed. He decided D147 the same day.
- Step 9 is D148 to D152, which a maintainer decided on 2026-10-01.
- Step 15: the pin moved to dbmeta `a59c0c1`, which prints the URL of D148
  for each principal, after dbmeta `b868c8d`, which holds the entry with
  its two tokens (dbmeta D153), and dbmeta `9b691b3`.

Steps 10 to 17a went in on 2026-10-01, staged for a maintainer's review:

- The rules of affinity of SQLite moved from `rqlite` to the root package,
  as `dbimp.Affinity` and `dbimp.AffinityOf`, because two drivers need them
  (D4).
- Steps 10 to 13: the package `libsql/`, its tables, the contract, the
  replay tests, the unit tests of the values, the statements, the options
  and the transaction, and the DSN tests. The fuzz test ran for 60 seconds
  and found nothing.
- Steps 14 and 14a: the integration tests passed on 0.24.33, 110 with none
  skipped, with the URL that `dbrun` prints. The ordinary user can write
  nothing, so the administrator makes and fills every table, the ordinary
  user reads it and gets HTTP 403 for each write, and the round trip of
  each type runs as the administrator.
- Step 16: `SELECT sqlite_version()` gives the version of SQLite to both
  principals, and `GET /version` gives the release of `sqld` with no
  credentials. The requests below wait for the release.
- Step 17a: `## Compared with Couchbase` is in LIBSQL.md. One difference
  has no decision yet: `WithTimeout` ends the request and sets no timeout on
  the server, because Hrana has none.

1. To `dburl`: dbimp D148 settles the name `libsql`, with `turso` as an
   alias (D76). Please add the scheme `libsql`, with the alias `turso`, the
   `GoPackage` `github.com/xo/dbimp/libsql` and `RequiresCGO` false. The
   URL is `libsql://user:token@host:port`, with no path. TLS is on by
   default, and `tls=false` needs a port, so the generator adds no port. The
   keys `tls`, `auth` and `namespace` pass through, and any other key is
   refused.
2. To `dbmeta`: `dbmeta` has no model for libSQL. The `url` of the entry has
   the form of D148 (step 15).
3. To `usql`: `usql` has no driver for libSQL, so this is a new driver:
   `drivers/libsql/libsql.go` imports `github.com/xo/dbimp/libsql`. Its
   `Version` can run `SELECT sqlite_version()`, which works for both
   principals. The driver has transactions on a stream, which expires after
   10 seconds with no statement (D150).

A maintainer committed steps 2 to 17a and the pin on 2026-10-01 as `5397646`. Its
workflow failed on `TestIntegrationLargeResult` of libSQL only: the stream of
a cursor of 300000 rows expired while CI read it slowly, and its close got
`STREAM_EXPIRED`. At a maintainer's request, the session committed the fix as
`c81d449`, which takes that code at the close as a stream that is closed
already. The workflow passed on `c81d449`, on every release of every driver,
which is the gate of step 18:
https://github.com/xo/dbimp/actions/runs/36776177993. At a maintainer's request, the
session tagged `v0.9.0` on `c81d449` and published it the same day, which is
the gate of step 19: https://github.com/xo/dbimp/releases/tag/v0.9.0.

Step 20 sent the requests above on 2026-10-01, each naming `v0.9.0`. This
item stays open until each session reports its change as staged.

`dburl` reported the same day that dburl D45, staged, adds the scheme
`libsql` with the aliases `ls` and `turso`, checked against `libsql.ParseDSN` of
`v0.9.0`, and that its generator adds no port. It released the change in
dburl `v0.40.0` the same day. `usql` waited for that release before it adds
`drivers/libsql`.

`usql` staged `drivers/libsql` on `v0.9.0` and dburl `v0.40.0` the same day.
On 0.24.33, as both principals, each type of the type table printed as the
driver documents, a write with the token that can only read was refused,
`\begin` with `\commit` kept a row and with `\rollback` dropped it, and a
transaction idle for 12 seconds failed with `STREAM_EXPIRED` and lost its
row. `dbmeta` has no model for libSQL, so it has nothing to move.

## W24. Write the Avatica driver. Done.

Apache Calcite Avatica is the next target, by D74. A maintainer named it at step 1
on 2026-10-01, as the next driver after libSQL. Follow [DRIVER.md](DRIVER.md).
Step 3 is in [AVATICA.md](AVATICA.md). `usql` and `dburl` reach Avatica
through `github.com/apache/calcite-avatica-go`, which this driver can
replace (D24).

Step 2 went in on 2026-10-01. `avatica-1.29.0` answered a body of JSON with
an `ErrorResponse` in protobuf. A maintainer decided the same day that the driver
speaks JSON only (D153), and that Druid gets a driver of its own and is no
flavor of this one (D154). The session asked the `dbmeta` session the same
day to start the Avatica and Phoenix entries with JSON, and it staged the
change as dbmeta D155. Over JSON, `openConnection`, `createStatement`,
`prepareAndExecute` and `closeConnection` answered on `avatica-1.28.0`,
`avatica-1.29.0` and `phoenix-2.0-5.0`, so R, H and S hold on each.

Steps 4 to 9 went in on 2026-10-01:

- Step 4: the `dbmeta` session gave the standalone server the ordinary user
  `dbmeta_user`, who reads `DBMETA.READABLE` only (dbmeta D155). Phoenix
  checks users through Kerberos only, so it has none.
- Step 5a: `testdata/avatica/features.json`, from Gemini, DeepSeek, the Go
  driver and phoenixdb, with each entry of CRUD and of the schema named for
  its flavor.
- Step 6: the recordings of 1.28.0, 1.29.0 and Phoenix 2.0-5.0. The recorder
  gained the kept values `{{user}}` and `{{password}}` in a body, which it
  writes as `REDACTED`, and the capture of a number and of an object. A query
  of `WITH RECURSIVE` stopped both standalone servers, which were the
  `dbmeta` session's, and the recordings use `UNNEST(SEQUENCE_ARRAY(...))`
  in its place.
- Step 7: both models were asked, and each lead was tested. The server runs
  a query to its end after the client leaves, and after `closeStatement`.
- Steps 8 and 8a: AVATICA.md holds the measured facts and the type table,
  which a maintainer reviewed. He decided D155 the same day.
- Step 9 is D156 to D159, which a maintainer decided on 2026-10-01.
- Step 15: the pin moved to dbmeta `585a1f8`, which starts the Avatica and
  Phoenix entries with JSON and prints the URL of D156 for each principal
  (dbmeta D155).

Steps 10 to 17a went in on 2026-10-01, staged for a maintainer's review:

- Steps 10 to 13: the package `avatica/`, its tables, the contract, the
  replay tests, the unit tests of the values, the calls, the options and the
  transaction, and the DSN tests. The contract answers the calls that open
  and close a connection or a statement in a fake transport, because it
  serves one body for every request. Each fuzz test ran for 60 seconds and
  found nothing.
- Steps 14 and 14a: the integration tests passed on 1.28.0 and 1.29.0, 55
  each, and on Phoenix 2.0-5.0, 42. The other skip, because each holds for
  the other flavor. The gate wanted item 11 of step 6 as the ordinary user,
  so the requests of a transaction that need no table run as both users,
  and 1.28.0 and 1.29.0 were recorded again. The CRUD entries of HSQLDB are
  named `insert`, `select`, `update` and `delete`, as the gate wants.
- Step 16: `databaseProperties` gives `GET_DATABASE_PRODUCT_VERSION` on
  both flavors, and `VALUES (DATABASE_VERSION())` gives it on HSQLDB to both
  users. The requests below wait for the release.
- Step 17a: `## Compared with Couchbase` is in AVATICA.md. Two differences
  have no decision yet: `WithTimeout` above zero fails, and `LastInsertId`
  fails. AVATICA.md lists five more open questions, and a maintainer answered each
  the same day. The driver keeps the calendar of the server and binds no
  array or interval (D160). Hard rule 4 takes the three contexts that the
  driver keeps. The end of a transaction sets `readOnly` and
  `transactionIsolation` back (D159). The workflow tests each product that
  the manifest of a driver recorded, so `phoenix-2.0-5.0` runs the tests of
  `avatica` (D161).

1. To `dburl`: the scheme `avatica`, with the alias `phoenix`, names the
   `GoPackage` `github.com/apache/calcite-avatica-go/v5`, and its generator
   makes an `http` URL with a path. Please name the `GoPackage`
   `github.com/xo/dbimp/avatica`, with `RequiresCGO` false, and generate
   `avatica://user:password@host:port` with no path (D156). The keys `tls`
   and `auth` pass through, and any other key is refused.
2. To `dbmeta`: the `url` of each entry has the form of D156, which dbmeta
   D155 prints. The product of `phoenix-2.0-5.0` is `phoenix`, so the
   workflow of `dbimp` does not test it (AVATICA.md, open question 3).
3. To `usql`: `drivers/avatica/avatica.go` imports
   `github.com/xo/dbimp/avatica` in place of `calcite-avatica-go`. Its `Err`
   reads `*avatica.Error`, with `Code` and `Message`. Its `Version` can send
   `VALUES (DATABASE_VERSION())` on HSQLDB. On Phoenix, the version is in
   `databaseProperties`, which the driver does not send.

A maintainer committed steps 2 to 17a on 2026-10-01 as `bb7b044`, and the workflow
change of D161 as `68b2e0d`. The session moved the pin to dbmeta `585a1f8`
as `c010ab3`, after the `dbmeta` session committed D155 there. The
workflow passed on `c010ab3`, on every release of every driver and on
`phoenix-2.0-5.0` for the first time. At a maintainer's request, a review of the
other drivers then found two faults in how a transaction ends, which
`68425cf` fixes in `libsql` and `databend` (D150 and D122). The workflow
passed on `68425cf`, which is the gate of step 18:
https://github.com/xo/dbimp/actions/runs/36799423965. At a maintainer's request, the
session tagged `v0.10.0` on `68425cf` and published it the same day, which
is the gate of step 19: https://github.com/xo/dbimp/releases/tag/v0.10.0.

Step 20 waits for a maintainer. The requests above name `v0.10.0`.

Step 20 sent the requests of step 16 on 2026-10-07, at a maintainer's word, to the
`dburl`, `usql` and `dbmeta` sessions, each naming `v0.10.0`. This item
stays open until each session reports its change as staged.

## W25. Write the Apache Druid driver. Done.

Apache Druid is a target after Avatica, by D162. A maintainer named it at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[DRUID.md](DRUID.md), and the package is `druid`. `dbrun` starts `druid-36.0.0` and `druid-37.0.0`. D154 gave it a driver of its own. `dburl` has no scheme for it, and `usql` has no driver.
The six drivers of D162 go through step 9 together, before step 10 of any.

Steps 2 to 9 went in on 2026-10-01 and 2026-10-02: the recordings of
`druid-36.0.0` and `druid-37.0.0` as both principals, the survey, and
DRUID.md with its type table. A maintainer decided D163 and D164 on 2026-10-02.

Steps 10 to 17a went in on 2026-10-02, staged for a maintainer's review:

- Steps 10 to 13: the package `druid/`, its tables, the contract, the replay
  tests, the unit tests, and the DSN tests. The fuzz test ran for 60 seconds
  and found nothing. The replay server writes a recorded `array` body as
  lines, because most recordings asked for `array`.
- Steps 14 and 14a: the integration tests passed on both releases. A round
  trip writes each value through a task, so it takes about 45 minutes for
  each release.
- Step 17a: `## Compared with Couchbase` is in DRUID.md.

1. To `dburl`: please add the scheme `druid`, with the `GoPackage`
   `github.com/xo/dbimp/druid` and `RequiresCGO` false. The URL is
   `druid://user:password@host:port`, with no path, and the keys `tls`,
   `timezone` and `timeout` (D164).
2. To `dbmeta`: the `url` of the Druid entry is `http://`, and the driver
   takes `druid://` (D164). `dbmeta_user` cannot read the version, and the
   nano quickstart has two task slots.
3. To `usql`: `drivers/druid/druid.go` imports `github.com/xo/dbimp/druid`.
   Its `Version` can run `SELECT server_type, version FROM sys.servers`,
   which answers HTTP 403 to `dbmeta_user`.

A maintainer committed steps 2 to 17a as `5bf3b5b`, and the fixes of the cancel and of
the CI as `f134612` and `6c20b76`. At a maintainer's word, the session tagged
`v0.11.0` on `6c20b76` and published it on 2026-10-07, which is the gate of
step 19, before the integration jobs of Druid had finished:
https://github.com/xo/dbimp/releases/tag/v0.11.0. The driver was tested on
the machine of the author only on 36.0.0 and 37.0.0. Step 20 sent the
requests of step 16 on the same day. The `dburl` session released the scheme
`druid` in dburl `v0.42.0` as provisional, and waits to check it against
`v0.11.0`. The `dbmeta` session builds its Dialect for Druid on the driver.

## W26. Write the Apache Drill driver. Done.

Apache Drill is a target after Avatica, by D162. A maintainer named it at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[DRILL.md](DRILL.md), and the package is `drill`. `dbrun` starts `drill-1.21.2` and `drill-1.22.0`. `dburl` has no scheme for it, and `usql` has no driver.
The six drivers of D162 go through step 9 together, before step 10 of any.

Steps 2 to 9 went in on 2026-10-02, and D165 holds the decisions. Steps 10 to
17a went in on 2026-10-07, and were committed on 2026-10-07 as `1d18692`:

- Steps 10 to 13: the package `drill/`, its tables, the contract, the replay
  tests over the recorded exchanges of both releases, the unit tests of the
  types, the literals, the options, the cancel, the profile and the session
  cookie, the tests of the DSN, and the fuzz test, which ran for 60 seconds and
  found nothing.
- Steps 14 and 14a: the integration tests passed on `drill-1.21.2` and
  `drill-1.22.0` as both principals, with 241 tests on each and none skipped.
  The round trip of each type that `features.json` marks yes makes a table
  with `CREATE TABLE AS` for each key, as D163 says, and drops it.
- Step 15: no new job. The job `releases` reads `testdata/drill/` and its
  manifest, and the tests read `DRILL_DSN` and `DRILL_ORDINARY_DSN`. The pin
  of `dbmeta` is `v0.3.0`, which starts both releases and prints the URL
  `drill://`.
- Step 16: `usql` has no driver for Drill, so there is no statement of
  `usql` to run. `SELECT version FROM sys.version` gave the version to both
  principals on both releases (DRILL.md, Principals).
- Step 17a: `## Compared with Couchbase` is in DRILL.md. Question 9 there is
  closed by D178, and open questions 10 to 15 wait for a maintainer.

1. To `dburl`: the scheme `drill` names `github.com/xo/dbimp/drill`, with
   `RequiresCGO` false. D165 settles the DSN: `drill://user:password@host:8047`,
   with no path, the keys `tls`, `schema` and `autolimit`, and the port 8047
   with `tls=true` too. The driver speaks HTTP only, and registers the name
   `drill` with no alias.
2. To `dbmeta`: nothing is needed to run the tests, because the entry prints
   the `url` `drill://user:password@127.0.0.1:<port>` and the user
   `dbmeta_user` already. A model for Drill can be built on this driver. Note
   that `dbmeta_user` can read `sys.options` and `INFORMATION_SCHEMA`, and
   cannot read `GET /storage.json` or change a system option.
3. To `usql`: add `drivers/drill/drill.go`, which imports
   `github.com/xo/dbimp/drill`. There is no driver to replace. The version is
   `SELECT version FROM sys.version`. The driver gives `*drill.Error` with the
   message of the server, `drill.ErrLogin` for a wrong password, and
   `dbimp.ErrIncomplete` for a result that failed after some rows. A statement
   with a semicolon at its end fails on the server, so `usql` cuts it.

Do not send these requests before the tag of step 19 (step 20).

## W27. Write the Apache Solr driver. Done.

Apache Solr is a target after Avatica, by D162. A maintainer named it at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[SOLR.md](SOLR.md), and the package is `solr`. `dbrun` starts `solr-9.9.0`, `solr-9.10.1` and `solr-10.0.0`. `dburl` has no scheme for it, and `usql` has no driver.
The six drivers of D162 go through step 9 together, before step 10 of any.

Steps 2 to 9 went in on 2026-10-02, and D166 holds the decisions. Steps 10 to
17a went in on 2026-10-07, and were committed on 2026-10-07 as `8b5cf8f`:

- Steps 10 to 13: the package `solr/`, its tables, the contract, the replay
  tests over the recorded exchanges of all three releases, the unit tests of the
  types, the literals, the tables of a statement, the schema and the options,
  the tests of the DSN, and the fuzz test, which ran for 60 seconds and found
  nothing.
- Steps 14 and 14a: the integration tests passed on `solr-9.9.0`,
  `solr-9.10.1` and `solr-10.0.0` as both principals, with 291 tests on each and
  none skipped. The SQL of Solr takes no write, so the round trip of each type
  that `features.json` marks yes adds a field through the Schema API, writes each
  value as a document through the update handler, and reads it through the
  driver (D163).
- Step 15: no new job. The job `releases` reads `testdata/solr/` and its
  manifest, and the tests read `SOLR_DSN` and `SOLR_ORDINARY_DSN`. The pin of
  `dbmeta` is `v0.3.0`, which starts the three releases and prints the URL
  `solr://` with no path. `actionlint` passes.
- Step 16: `usql` has no driver for Solr, so there is no statement of `usql` to
  run. The administrator reads the version at `/solr/admin/info/system`, and the
  ordinary user gets HTTP 403 (SOLR.md, Principals).
- Step 17a: `## Compared with Couchbase` is in SOLR.md. Question 8 there is
  closed by D178 (item 4): the class of the field type comes from the luke
  handler, because `metadata.COLUMNS` does not name it, which amends D166.
  Open questions 9 to 15 wait for a maintainer.

1. To `dburl`: add the scheme `solr` with `GoPackage`
   `github.com/xo/dbimp/solr` and `RequiresCGO` false. D166 settles the DSN:
   `solr://user:password@host:8983/<collection>`, with the keys `tls` and `mode`,
   and the port 8983 with `tls=true` too. The path names the collection that
   takes the statement. The driver speaks HTTP only, and registers the name
   `solr` with no alias.
2. To `dbmeta`: nothing is needed to run the tests, because the entry prints
   the `url` `solr://user:password@host:port` and the user `dbmeta_user`
   already. A model for Solr can be built on this driver. Note that
   `dbmeta_user` can read the luke handler and `metadata.COLUMNS`, and cannot
   read the Schema API, the list of collections or the version. The `url` has
   no path, so a model must name a collection, such as `dbmeta`.
3. To `usql`: add `drivers/solr/solr.go`, which imports
   `github.com/xo/dbimp/solr`. There is no driver to replace. The driver gives
   `*solr.Error` with the message of the server, and `dbimp.ErrIncomplete` for a
   result that failed after some rows. A statement with a semicolon at its end
   fails on the server, so `usql` cuts it. The version has no statement, and
   only the administrator reads it.

Do not send these requests before the tag of step 19 (step 20).

## W28. Write the Elasticsearch driver. Done.

Elasticsearch is a target after Avatica, by D162. A maintainer named it at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[ELASTICSEARCH.md](ELASTICSEARCH.md), and the package is `elasticsearch`. `dbrun` starts `elasticsearch-8.19.22`, `elasticsearch-9.4.6` and `elasticsearch-9.5.3`. The driver reads SQL through `_sql`. `dburl` has no scheme for it, and `usql` has no driver.
The six drivers of D162 go through step 9 together, before step 10 of any.

Steps 2 to 9 went in on 2026-10-01 and 2026-10-02, and a maintainer decided step 9 on
2026-10-02 (D167). Steps 10 to 17a went in on 2026-10-07, and were committed
on 2026-10-07 as `d0753b1`:

- Steps 10 to 13: the package `elasticsearch/`, its tables, the contract, the
  replay tests over the recorded exchanges of all three releases, the tests of
  the pages, the cursor, the cancel, the options and the types, the tests of the
  DSN, and the fuzz test, which ran for 60 seconds and found nothing.
- Steps 14 and 14a: the integration tests passed on all three releases as both
  principals, with 362 tests on each of `elasticsearch-8.19.22`, `elasticsearch-9.4.6` and `elasticsearch-9.5.3`, and none skipped (ELASTICSEARCH.md, Integration tests).
- Step 15: no new job. The workflow reads the folder `testdata/elasticsearch`,
  and the pin of `dbmeta` already starts each release with the user
  `dbmeta_user` and the URL `elasticsearch://`. Only the comment of the pin
  changed.
- Step 17a: `## Compared with Couchbase` is in ELASTICSEARCH.md. Questions 6 and 7
  there are closed by D178, and open questions 8 to 13 wait for a maintainer.

1. To `dburl`: add the scheme `elasticsearch`, which has none today, with the
   `GoPackage` `github.com/xo/dbimp/elasticsearch` and `RequiresCGO` false. D167
   settles the DSN: `elasticsearch://user:password@host:9200`, with no path and
   the keys `tls`, `auth` (`basic` or `apikey`), `fetch_size`, `time_zone`,
   `field_multi_value_leniency` and `catalog`. The port is 9200 with `tls=true`
   too. Any other key is refused.
2. To `dbmeta`: no change is needed for the driver, because `dbmeta` has no model
   for Elasticsearch, and its entry prints the URL with the scheme
   `elasticsearch`. If a maintainer wants the version, give `dbmeta_user` the cluster
   privilege `monitor`, which lets it read `GET /` (ELASTICSEARCH.md, Principals).
3. To `usql`: add `drivers/elasticsearch/elasticsearch.go`, which imports
   `github.com/xo/dbimp/elasticsearch`. There is no driver to replace. The driver
   gives `*elasticsearch.Error` with the type and the reason of the server, and
   `dbimp.ErrIncomplete` for a result that failed on a later page. A statement
   with a semicolon at its end fails on the server, so `usql` cuts it. SQL has no
   function for the version, and only the administrator can read it with `GET /`.

Do not send these requests before the tag of step 19 (step 20).

## W29. Write the OpenSearch driver. Done.

OpenSearch is a target after Avatica, by D162. A maintainer named it at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[OPENSEARCH.md](OPENSEARCH.md), and the package is `opensearch`. `dbrun` starts `opensearch-2.19.6` and `opensearch-3.9.0`. `dburl` has no scheme for it, and `usql` has no driver.
The six drivers of D162 go through step 9 together, before step 10 of any.

Steps 10 to 17a went in on 2026-10-07, and were committed on 2026-10-07 as
`2360739`:

- Steps 10 to 13: the package `opensearch/`, its tables, the contract, the replay
  tests over the recorded exchanges of 2.19.6 and 3.9.0, the unit tests of the
  types, the literals, the pages, the options and the DSN, and the fuzz test,
  which ran for 60 seconds and found nothing.
- Steps 14 and 14a: `dbrun` lists `opensearch-3.9.0` now and no longer lists
  `opensearch-3.8.0`, so step 6 was recorded again on 3.9.0, and the
  integration tests ran on `opensearch-2.19.6` and `opensearch-3.9.0`. They passed as both principals,
  with 347 tests on 2.19.6 and 361 on 3.9.0, and 34 and 20 skipped for the
  release or for the ordinary user of 2.19.6.
- Step 15: no new job. The workflow derives the driver from `testdata/opensearch/`
  and reads `OPENSEARCH_DSN` and `OPENSEARCH_ORDINARY_DSN` from its prefix, and
  only its comment changed. `actionlint` passes.
- Step 17a: `## Compared with Couchbase` is in OPENSEARCH.md. Questions 11, 13, 14
  and 17 there are closed by D178, and open questions 12, 15, 16 and 18 wait
  for a maintainer.

1. To `dburl`: the scheme `opensearch` names `github.com/xo/dbimp/opensearch`. D168
   settles the DSN: `opensearch://user:password@host:9200`, with no path, the keys
   `tls` and `fetch_size`, the port 9200 with and without TLS, and any other key
   refused. `dburl` has no scheme for OpenSearch today.
2. To `dbmeta`: no change is needed, because `dbmeta` has no model for OpenSearch
   and its entry already prints the URL `opensearch://` and the user `dbmeta_user`.
   A model that reads through this driver meets two facts: the ordinary user of
   2.19.6 cannot read a cursor, so each plain `SELECT` of the driver fails for it
   (OPENSEARCH.md, Open questions 13), and `DESCRIBE TABLES` on 2.19.6 gives a
   row that the driver refuses (Open questions 15).
3. To `usql`: add `drivers/opensearch/opensearch.go`, which imports
   `github.com/xo/dbimp/opensearch`. `usql` has no driver for OpenSearch, so none
   goes away. SQL has no statement for the version, because `SELECT VERSION()`
   fails with HTTP 400, and `GET /` needs a privilege that the ordinary user
   lacks. `SHOW TABLES` and `DESCRIBE TABLES` are the statements for the
   metadata, and `SHOW TABLES` is refused to the ordinary user.

Do not send these requests before the tag of step 19 (step 20).

## W30. Write the Amazon DynamoDB driver. Done.

Amazon DynamoDB is a target after Avatica, by D162. A maintainer named it at step 1 on
2026-10-01. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[DYNAMODB.md](DYNAMODB.md), and the package is `dynamodb`. `dbrun` starts `dynamodb-3.2.0` and `dynamodb-3.3.1`, and ScyllaDB Alternator as `alternator-2025.1` and `alternator-2026.3`, which D163 dropped from the driver. A maintainer removed its recordings on 2026-10-07, so Alternator is not part of this driver. DynamoDB Local checks no key, so it has no ordinary user. `usql` reaches DynamoDB through `btnguyen2k/godynamo`, under the `dburl` scheme `godynamo`, and this driver can replace it (D24).
The six drivers of D162 go through step 9 together, before step 10 of any.

Steps 10 to 17a went in on 2026-10-07, and were committed on 2026-10-07 as
`ff1449c`:

- Steps 10 to 13: the package `dynamodb/`, its tables, the contract, the
  replay tests of both releases, the tests of the pages, the options, the
  arguments, the statements and the signature, and the DSN tests. The fuzz test
  ran for 60 seconds and found nothing. The driver writes AWS Signature
  Version 4 with the standard library, and `TestSignV4` checks it against a
  vector of the test suite of AWS.
- Steps 14 and 14a: the integration tests passed on `dynamodb-3.2.0` and on
  `dynamodb-3.3.1` as the administrator. DynamoDB Local has no ordinary user.
  The tests found two facts about the server, `ORDER BY sk DESC` and the limit
  of 8192 characters of a statement (DYNAMODB.md, Responses).
- Step 15: the list of releases in `.github/workflows/test.yml` had a filter
  that dropped the releases of Alternator for this driver. A maintainer removed the
  recordings of Alternator on 2026-10-07, so the filter is gone. `dbrun` prints the DSN with no `tls` key, so the tests
  add `tls=false` for a host on this machine.
- Step 17a: `## Compared with Couchbase` is in DYNAMODB.md. The rows of the
  driver keep the context of the query for the request of each page after the
  first. D178 item 8 and hard rule 4 of AGENTS.md name them.

The requests of step 16 wait for the tag of step 19:

1. To `dburl`: please set the `GoPackage` of the scheme `godynamo`, with the
   alias `dynamodb`, to `github.com/xo/dbimp/dynamodb`, set `RequiresCGO` to
   false, and rename the scheme to `dynamodb`, keeping `godynamo` as an alias
   (D28 and D30). The URL is `dynamodb://key:secret@host:port?region=r`, with
   no path, and the keys `tls`, `region` and `token` (D169). The region is the key
   `region` and no longer the host.
2. To `dbmeta`: DynamoDB Local has no model yet (dbmeta D66). The URL of the
   entries has no `tls` key, and the driver turns TLS on by default, so the
   URL needs `tls=false` for a local server.
3. To `usql`: `drivers/dynamodb/dynamodb.go` imports
   `github.com/xo/dbimp/dynamodb` in place of `btnguyen2k/godynamo`. The
   driver has no `Version`, because DynamoDB has no statement for it.

## W31. Write the Trino and Presto driver. Done.

Trino and Presto are the next target, by D173. A maintainer named them on 2026-10-07
at step 1. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[TRINO.md](TRINO.md). One driver, `trino`, serves both, and Presto is a
flavor (D173). `dbrun` starts `trino-476`, `trino-483` and `presto-0.299`,
which `dbmeta` reads already. `dburl` has the schemes `trino` and `presto`,
and `usql` has a driver for each (`trinodb/trino-go-client` and
`prestodb/presto-go-client`), which this driver can replace (D24).

Steps 2 to 9 went in on 2026-10-07: the recordings of `trino-476`,
`trino-483` and `presto-0.299`, the survey, TRINO.md with its type table, and
D175, which a maintainer decided the same day. The recorder gained the follow of an
absolute `nextUri` and the capture of a response header.

Steps 10 to 17a went in on 2026-10-07, staged for a maintainer's review:

- Steps 10 to 13: the package `trino/`, its tables, the contract, the replay
  tests over the recorded polls, the unit tests of the values, the options and
  the DSN, and the fuzz test, which ran for 60 seconds and found nothing.
- Steps 14 and 14a: the integration tests passed on all three releases, 104
  tests each, with 24 skipped for the flavor or the release.
- Step 17a: `## Compared with Couchbase` is in TRINO.md.

1. To `dburl`: the schemes `trino` and `presto` name `github.com/xo/dbimp/trino`
   in dburl `v0.43.0`, as provisional. D175 settles the DSN:
   `trino://user@host:8080/catalog/schema`, with the keys `tls`, `source`,
   `timezone`, `timeout`, `session.<name>` and `flavor`, the port 8443 with
   `tls=true`, and any other key refused. Please check both generators against
   `trino.ParseDSN` at the tag.
2. To `dbmeta`: the `url` of the Trino and Presto entries is the DSN of D175.
   The images accept no password, so there is no ordinary user.
3. To `usql`: `drivers/trino` and `drivers/presto` import
   `github.com/xo/dbimp/trino`. Its `Version` can read `GET /v1/info` or run
   `SELECT version()` on Trino, and Presto has no `version()`.

A maintainer committed the driver as `79ed261`, and the removal of the `Row` type as
`52cf9a2`. At a maintainer's word, the session tagged `v0.12.0` on `52cf9a2` after CI
passed 30 of 30 jobs, and published it on 2026-10-07:
https://github.com/xo/dbimp/releases/tag/v0.12.0. Step 20 sent the requests
above on the same day.

## W32. Write the ClickHouse driver. Done.

ClickHouse is the next target after Trino and Presto, by D174. A maintainer named it
on 2026-10-07 at step 1. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[CLICKHOUSE.md](CLICKHOUSE.md), and the package is `clickhouse`. `dbrun`
starts `clickhouse-25.3`, `clickhouse-25.8` and `clickhouse-26.9`, which
`dbmeta` reads already. `dburl` has the scheme `clickhouse`, with the alias
`ch`, and names `ClickHouse/clickhouse-go/v2`, which `usql` uses. That client
speaks the native protocol by default. This driver speaks HTTP only, so it
replaces that client in `usql` only if it matches it for a caller (D24).

Steps 2 to 8a went in on 2026-10-07, over HTTP, on `clickhouse-25.3`,
`clickhouse-25.8` and `clickhouse-26.9`. A maintainer decided the format, the
parameters, the end of a result, the cancel and `UPDATE` the same day (D176),
and the Go types, the DSN, transactions, redirects and flavors (D177), which
ends step 9. `dbmeta` v0.3.0 prints the port 8123, an `api` address and the user
`dbmeta_user`, which step 14 needs. The next step is step 10.

Steps 10 to 17a went in on 2026-10-07, staged for a maintainer's review:

- Steps 10 to 13: the package `clickhouse/`, its tables, the contract, the replay
  tests over the recorded exchanges, the unit tests of the types, the parameters,
  the stream, the cancel and the options, the tests of the DSN, and the fuzz test,
  which ran for 60 seconds and found nothing.
- Steps 14 and 14a: the integration tests passed on all three releases as both
  principals, with 412 tests on `clickhouse-25.3` and 415 on `clickhouse-25.8` and
  `clickhouse-26.9`, and 11 and 10 skipped for the release.
- Step 15: no new job. The workflow sets `CLICKHOUSE_SECOND_ADDRESS`, which the
  tests read, and its pin of `dbmeta` must move to the commit that holds the
  staged change (CLICKHOUSE.md, Open questions).
- Step 17a: `## Compared with Couchbase` is in CLICKHOUSE.md. Question 15 there is
  decided, and open questions 16 to 23 wait for a maintainer.

1. To `dburl`: the scheme `clickhouse` names `github.com/xo/dbimp/clickhouse`.
   D177 settles the DSN: `clickhouse://user:password@host:8123/database`, with the
   one key `tls`, the port 8443 with `tls=true`, and any other key refused. The
   driver speaks HTTP only, so the generator writes the HTTP port 8123 where it
   wrote 9000. The driver registers the name `clickhouse`, as `clickhouse-go` does,
   so a program links one of the two (dburl D34).
2. To `dbmeta`: commit the change that is staged, which publishes the HTTP port
   8123 as `secondAddress`, prints `api` and makes `dbmeta_user`. The `url` of the
   entry holds the native port today, and the DSN of this driver needs the HTTP
   port. The workflow of `dbimp` then moves its pin to that commit. This is
   done: `dbmeta` released `v0.3.0` with it, and the pin is there.
3. To `usql`: `drivers/clickhouse` imports `github.com/xo/dbimp/clickhouse` in
   place of `clickhouse-go/v2`, and drops its `RowsAffected` that returns 0. The
   driver gives `*clickhouse.Error` with the code 194 and 516 for a wrong password,
   and `SELECT version()` gives the version.

Do not send these requests before the tag of step 19 (step 20).

A maintainer committed the driver as `db7a4eb`, and the pin of `dbmeta` at `v0.3.0` as
`54d087b`. At a maintainer's word, the session tagged `v0.13.0` on `54d087b` after CI
passed 32 of 32 jobs, and published it on 2026-10-07:
https://github.com/xo/dbimp/releases/tag/v0.13.0. Step 20 waits for a maintainer.

## W33. Write the VoltDB driver. Dropped.

VoltDB was the next target after ClickHouse, by D179. A maintainer named it on
2026-10-08 at step 1. Step 2 found that neither release that `dbrun` starts
serves an HTTP interface, so a maintainer decided on the same day that dbimp writes no
driver for it (D180). [VOLTDB.md](VOLTDB.md) holds the facts. `usql` keeps its
driver on the native protocol.

## W34. Measure Snowflake for a driver. Done.

A maintainer asked on 2026-10-08, by D182, for a measurement of Snowflake over its SQL
REST API. Follow [DRIVER.md](DRIVER.md) steps 2 to 8a. Step 3 goes in
[SNOWFLAKE.md](SNOWFLAKE.md), and the package would be `snowflake`. `dbrun`
names the entry `snowflake`, a hosted service with a live trial account, and
`dburl` has the scheme `snowflake` and names `snowflakedb/gosnowflake`, which
`usql` uses. Whether a driver is possible is the result of step 2.


Released in `v0.16.0` (D183), and `v0.16.1` fixed the boolean of a piped statement.
The package `snowflake/`, its tests and [SNOWFLAKE.md](SNOWFLAKE.md) are done. The
integration tests ran on the live trial account before the release, and CI leaves
a hosted driver out of its jobs. Steps 18 to 20 are done.

## W35. Write the Google BigQuery driver. Done.

A maintainer asked for it on 2026-10-10, by D184. Follow [DRIVER.md](DRIVER.md). Step 3
goes in [BIGQUERY.md](BIGQUERY.md), and the package is `bigquery`. `dbrun`
starts `bigquery-0.7.2` and `bigquery-0.8.1`, the community emulator, which
`dbmeta` reads already. `dburl` has the scheme `bigquery`, and `usql` has a
driver on `gorm.io/driver/bigquery`, which pulls in the Arrow-based Storage
Read API. This driver uses the REST API with JSON only.

Released in `v0.17.0` (D184, D189 and D195). The package `bigquery/`, its tests and
[BIGQUERY.md](BIGQUERY.md) are done. The integration tests passed on the emulator
`bigquery-0.8.1`, which CI runs, and on a hosted project on 2026-10-11. The driver
does not support `bigquery-0.7.2`, and its tests skip on that release. Steps 18 to
20 are done.

The requests of step 16 follow. Step 20 sent them after the tag, on 2026-10-11.

1. To `dburl`: the scheme `bigquery` names `github.com/xo/dbimp/bigquery`, and
   its generator writes the URL of D189: `bigquery://<project>/<dataset>`, with
   the path `/<location>/<dataset>` when the location is set, and the keys
   `credential_file`, `disable_auth`, `endpoint`, `location`, `scopes`, `timeout`
   and `max_results`. The driver registers the name `bigquery`, and the alias
   `bq` stays in `dburl` (D30). `RequiresCGO` is false. The driver refuses a
   password in the URL, so the generator must never write one.
2. To `dbmeta`: measure its model on the new package when the model exists. The
   `url` that `dbrun` prints for `bigquery-0.8.1` has the form that the driver
   reads: `bigquery://admin@dbmeta/dbmeta?endpoint=...&disable_auth=true`. The
   driver does not support `bigquery-0.7.2` (D189 item 4), so say whether the
   entry for it stays.
3. To `usql`: `drivers/bigquery` imports `github.com/xo/dbimp/bigquery` in place
   of `gorm.io/driver/bigquery/driver`, which drops the Google Cloud SDK and Arrow
   v15 from `go.mod`. `usql` has no `Version` function for BigQuery, and the
   service has no statement for the release, so it needs none. The driver has no
   transactions, so a `\begin` fails with `dbimp.ErrNotSupported`, where the old
   driver returned a transaction whose `Commit` and `Rollback` did nothing.

## W36. Write the Azure Cosmos DB driver. Done.

A maintainer asked for it on 2026-10-10, by D184. Follow [DRIVER.md](DRIVER.md). Step 3
goes in [COSMOS.md](COSMOS.md), and the package is `cosmos`. `dbrun` starts
`cosmos-EN20260907`, the emulator. `dburl` has the scheme `cosmos`, and `usql`
has a driver on `btnguyen2k/gocosmos`. The `usql` session reported on
2026-10-10 that its old hook stripped a trailing semicolon from every
statement, because Cosmos DB refuses it. Step 2 measures that, and step 9 says
whether the driver accepts a trailing semicolon.

Released in `v0.17.0` (D184 and D190), with the catalog statements of W41. The
package `cosmos/`, its tests and [COSMOS.md](COSMOS.md) are done. The integration
tests passed on the emulator `cosmos-EN20260907`, which CI runs, and on a hosted
account on 2026-10-11, where a burst of reads also gave the HTTP 429. Steps 18 to
20 are done.

The requests of step 16. Step 20 sent them after the release, on 2026-10-11. The
statement that `usql` runs for the version is none, because its file registers the
driver with an empty `drivers.Driver{}`.

- To `dburl`: the scheme `cosmos` already names `github.com/xo/dbimp/cosmos`. Make
  its generator write the DSN of D190, `cosmos://x:<key>@<host>/<database>/<container>`,
  with the master key as the password, and let a URL that has no user and a key
  as the user stay valid for the old tests. The key `insecure=true` accepts the
  certificate of the emulator. Set `RequiresCGO` to false.
- To `dbmeta`: `dbrun dsn --json cosmos-EN20260907` prints the key as the user and
  the key `InsecureSkipVerify=true`. Print the DSN of D190 instead:
  `cosmos://x:<key>@127.0.0.1:<port>/?insecure=true`, with the key escaped. The
  integration tests turn the old form into the new one, so the change is not
  urgent. `dbmeta` builds no model for this product (dbmeta D194), so it has
  nothing to measure on the new package.
- To `usql`: change `drivers/cosmos/cosmos.go` to import `github.com/xo/dbimp/cosmos`
  in place of `github.com/btnguyen2k/gocosmos`. The new driver reads only, so
  `usql` loses the statements that `gocosmos` parsed for writes until W40 gives
  one. The driver strips a trailing semicolon, so `usql` needs no hook for it.
  Remove `gocosmos` from `go.mod`.

## W37. Write the Amazon Athena driver. Done.

A maintainer asked for it on 2026-10-10, by D184. Follow [DRIVER.md](DRIVER.md). Step 3
goes in [ATHENA.md](ATHENA.md), and the package is `athena`. Athena has no
emulator and no entry in `dbrun`. `usql` has a driver on `uber/athenadriver`. The
`usql` session reported on 2026-10-10 that its hook strips a trailing semicolon,
and that its `Version` statement is `SELECT node_version FROM system.runtime.nodes
LIMIT 1`, because Athena is Trino underneath (D181 gives a product with such a
query no `SELECT version()`). The measurement needs an account of Amazon, which `dbsetup` provisions when a maintainer
asks (dbmeta D117). The `dynamodb` driver signs requests already.

Released in `v0.17.0` (D184 and D192). The package `athena/`, its tests and
[ATHENA.md](ATHENA.md) are done. The integration tests passed on a hosted account
on 2026-10-11, with a Lambda connector for the federated query. CI leaves a hosted
driver out of its jobs, as for Snowflake. Steps 18 to 20 are done.

The requests of step 16 are written here. Step 20 sent them after the release was
public, on 2026-10-11, and named its tag.

1. The `dburl` session sets the `GoPackage` of the scheme `athena` to
   `github.com/xo/dbimp/athena` (it is that already), and `RequiresCGO` to false.
   It makes the generator write the URL of D192 item 10, which is
   `athena://[key:secret@]athena.<region>.amazonaws.com/<database>`, with the
   keys `workgroup`, `output`, `token` and `catalog`. `GenSchemeHost("athena")`
   writes the scheme and the host only. The host must hold the label `athena`
   and then the region, because the driver reads the region from the host.
   `awsathena`, `s3` and `aws` stay aliases of `athena` (D30), because the driver
   registers the one name `athena`.
2. The `dbmeta` session measures its model on the new package, as dbmeta D93 did
   when Cassandra moved. This work did not read `dbmeta`, so the session finds
   out whether it has a model for Athena. The facts that the model needs are in
   [ATHENA.md](ATHENA.md): the first row of a `SELECT` is a header row that the
   driver drops, `DESCRIBE` gives one value in the first column and NULL in the
   others, `ARRAY`, `MAP` and `ROW` are the text of the server in a `string`, and
   `DECIMAL` is an `*apd.Decimal`. `dbmeta` passes before a release of `usql`
   uses the driver.
3. The `usql` session changes `drivers/athena/athena.go` to import
   `github.com/xo/dbimp/athena` in place of `github.com/uber/athenadriver/go`.
   The registered name is `athena`, and `dburl` keeps `awsathena` as an alias. It
   removes the `Version` function, because the server refuses
   `SELECT node_version FROM system.runtime.nodes LIMIT 1` with HTTP 400 and the
   text "Queries of this type are not supported", and the driver answers no
   version request (D181 and D192 item 6). It removes the hook that strips a
   trailing semicolon, because the server accepts one (recorded: "a select with a
   trailing semicolon"). A statement of two parts is refused by the server, so
   `usql` splits its input before it sends it.

## W38. Write the Google Cloud Spanner driver. Done.

A maintainer asked for it on 2026-10-10, by D185. Step 2 found that the only server of
`dbrun`, Spanner Omni, serves gRPC and no REST API, so a maintainer decided on the same
day that dbimp writes no driver for it (D186). A maintainer then decided that the
drivers are built on the hosted services, so D187 reopens it. The measurement
runs on the hosted instance, and again on the Cloud Spanner emulator when
`dbmeta` has its entry. [SPANNER.md](SPANNER.md) holds the facts.

Released in `v0.17.0` (D185, D187 and D191), and `v0.17.1` added the emulator (D196).
The package `spanner/`, its tests and [SPANNER.md](SPANNER.md) are done. The
integration tests passed on the hosted instance and on the emulator
`spanneremulator-1.5.58`, which CI runs, on 2026-10-11. Steps 18 to 20 are done.

A maintainer asked on 2026-10-11 that the Spanner integration tests run on the emulator of
`dbmeta` (D187 item 2). D196 holds the work: the driver reads the stream and the errors
of the emulator, the recordings of the release `spanneremulator-1.5.58` are in
`testdata/spanner/`, and the workflow runs the integration tests on that release and no
longer lists `spanner` as hosted. The integration tests passed on the emulator, with
the skips that [SPANNER.md](SPANNER.md) lists. They did not run on the hosted service
after the change.

The requests of step 16, which step 20 sent after the release, on 2026-10-11:

1. To `dburl`: the scheme `spanner` names `github.com/xo/dbimp/spanner`, and
   `RequiresCGO` is false (D5 and D14). The driver registers the name `spanner`,
   which is the `Name` of the scheme. The generator writes the URL of D191:
   `spanner://host:port/project/instance/database`, with the host and the port left
   out for the hosted service. The driver refuses user information, so the generator
   writes none, and the credential is the query key `credential_file`, which holds the
   path to the key file of a service account. The driver reads the one other key `tls`,
   which defaults to true for a host that is not localhost or a loopback address. The
   emulator is `spanner://localhost:9020/project/instance/database`, and the driver
   uses port 9020 and no TLS for it.
2. To `dbmeta`: measure the model of Spanner on the new package, as `dbmeta` D93 did
   for Cassandra. Its version query, `SELECT CAST(MAX(version) AS STRING) AS version
   FROM spanner_sys.supported_optimizer_versions`, answered `"9"` on the hosted
   service. The driver reads no other statement as a version. Add the entry of the
   Cloud Spanner emulator, which serves REST on port 9020, so that `dbrun` starts it
   and the integration tests run in CI (D187 and D191 item 2). The `url` of that entry
   is the DSN of the driver.
3. To `usql`: `drivers/spanner/spanner.go` imports `github.com/xo/dbimp/spanner` in
   place of `github.com/googleapis/go-sql-spanner`. That drops gRPC, the Google Cloud
   SDK and the protos of Envoy from `go.mod` (`usql` BACKLOG item 17.4). The hook sets
   no `Version` function today, and it needs none. A user gives the key file as the
   query key `credential_file`. The types of the values change, as the section Faults of
   [SPANNER.md](SPANNER.md) says: a `NULL` of a `JSON` column is nil, a `DATE` and a
   `UUID` have their own types, and an `ARRAY` of `STRUCT` or of `INTERVAL` reads.

Do not send these requests before the tag of step 19 (step 20).

## W39. Write the Databricks driver. Done.

A maintainer asked for it on 2026-10-10, by D188. Follow [DRIVER.md](DRIVER.md). Step 3
goes in [DATABRICKS.md](DATABRICKS.md), and the package is `databricks`.
Databricks has no emulator and no entry in `dbrun`. `usql` has a driver on
`databricks/databricks-sql-go`. The measurement needs a workspace and a SQL
warehouse, which `dbsetup` provisions (dbmeta D117). The API is
`POST /api/2.0/sql/statements`, with a personal access token as a Bearer value.

Released in `v0.17.0` (D188 and D193). The package `databricks/`, its tests and
[DATABRICKS.md](DATABRICKS.md) are done. The unit tests run on the 331 recorded
exchanges, and the integration tests passed on a free workspace on 2026-10-11. CI
leaves a hosted driver out of its jobs. Steps 18 to 20 are done.

The version for step 16: `usql` runs no statement for the version on this driver.
`SELECT version()` answers `4.2.0` and a hash to the one login, and the driver gives
no answer of its own (D181). Step 20 sent the requests below after the release, on 2026-10-11.

- To `dburl`: set the `GoPackage` of the scheme `databricks` to
  `github.com/xo/dbimp/databricks`, and set `RequiresCGO` to false (D5 and D14). Make
  `genSchemeSuffix("databricks", ".cloud.databricks.com", true)` write the URL of D193
  item 4: `databricks://token:<token>@<host>/<warehouse id>?catalog=&schema=`, with the
  token as the password and the id of the warehouse as the only segment of the path.
  The driver reads no `http_path` such as `/sql/1.0/warehouses/<id>`, and no key
  `timeout` that has no unit, such as `maxRows`. The driver registers one name,
  `databricks`, so the aliases `br`, `brick`, `bricks` and `databrick` stay in `dburl`
  (D30).
- To `dbmeta`: measure its model on the new package, as dbmeta D93 did for
  Cassandra. `dbmeta` reads the dialect `databricks` and the entry of the hosted
  service already. The driver has no transaction, so a model that needs one must run
  each statement alone, and the session does not last, so a `USE` in one statement
  does not reach the next. `SHOW TABLES` and `information_schema` answer with the
  principal that owns the schema only (DATABRICKS.md, Principals).
- To `usql`: change `usql/drivers/databricks/databricks.go` to import
  `github.com/xo/dbimp/databricks` in place of `github.com/databricks/databricks-sql-go`,
  and drop `databricks-sql-go` and its Arrow dependencies from `go.mod` (D24). The
  error hook reads `sql_state` through `*databricks.Error`, with `errors.As`, in place of
  `DBExecutionError`. `\copy` inserts with no transaction, because `BeginTx` fails
  with `dbimp.ErrNotSupported` (D20).

## W40. Write a small parser for INSERT, UPDATE and DELETE. Done.

A maintainer asked for it on 2026-10-10, with D190. The Cosmos DB driver reads only,
because the SQL of Cosmos DB has no statement that writes, and a write is a REST
request on a document. A driver of this repository can need a
minimal parser and implementation that turns `INSERT`, `UPDATE` and `DELETE`
into those requests, so that `usql` and `dbtpl` can write. Decide the language
first. The `gocosmos` statements and a JSON command are the two known forms
(W36 and [COSMOS.md](COSMOS.md)). Other drivers that can need it have not
been named. The root package holds code that drivers share (D4), so a parser
that two drivers use goes there.

A maintainer decided the language on 2026-12-14: SQL write statements. The work is
written, and a maintainer confirmed D242 on 2026-12-16.

- Done. `dbimp.ParseWrite`, `dbimp.IsWrite`, `dbimp.Write` and `dbimp.WriteKind` in
  `write.go` of the root package, with table tests, error tests and a fuzz test
  (`write_test.go`). The grammar is in D242 and in the comment of `ParseWrite`.
- Done. The `cosmos` driver maps an `INSERT`, an `UPDATE` and a `DELETE` to the
  requests of a document (`cosmos/write.go`): a create, a patch or a read and
  a replace with the etag, and a delete. `RowsAffected` counts the documents, and
  `LastInsertId` fails with `dbimp.ErrNotSupported`. Every other statement still fails
  with `dbimp.ErrNotSupported`, and so does `BeginTx`.
- Done. The recording of the requests on the emulator `cosmos-EN20261123`
  (`testdata/cosmos-write/`), replay tests (`cosmos/write_test.go`), and the
  integration test `TestIntegrationWrite` on the emulator.
- Done. D242, COSMOS.md (Writes), DESIGN.md and the comments of the driver.
- Done. A maintainer confirmed the choices that D242 lists. D242 amends items 2 and 14 of D190, on both
  sides.
- Open. The hosted account has not run the write requests, so the escape of a name
  with a slash or a tilde in a patch, an id that the service refuses, and the
  signature of an id with a space are not measured.
- Open. `dbtpl` must move to a release that holds the writes, which is `v0.27.2` or later.
  `usql` and `dbmeta` use `v0.28.0`. `dbtpl` uses `v0.26.2` (read on 2026-12-25).
  `usql` can write to Cosmos DB through this driver, with the SQL of the
  grammar. It still loses the statements of `gocosmos` that the grammar leaves out,
  such as `UPSERT`, `CREATE DATABASE`, `DROP` and `WITH pk=`.

## W41. Add the catalog statements of the Cosmos DB driver. Done.

`dbmeta` asked on 2026-10-11, and a maintainer decided the same day (D190 item 17), that
the `cosmos` driver answers read-only catalog statements, so that a `dbmeta` model
reads databases, containers, the partition key, the policies, the stored
procedures, the triggers, the functions, the throughput, the users and the
permissions on the driver that `dburl` names. A statement is a `SELECT` against
a reserved name such as `$containers`. Write the columns in
[COSMOS.md](COSMOS.md), the statements with tests on recorded exchanges and on
the emulator and the hosted account, and tell `dbmeta` the forms, the columns,
the tag and the DSN. The keys of the hosted account of `dbmeta` reach every
database of the account, so a test uses names of its own.

## W42. Give a caller one way to ask any dbimp error whether the credential was refused. Done.

The `usql` session asked for it on 2026-10-11. `usql` prints a dbimp error as its own
`Error()` says, and it treats an HTTP 401 as a wrong credential for every driver.
It still holds a check for a wrong password that is not a 401, for seven drivers:
Athena (`InvalidSignature` or `UnrecognizedClient` in `Error.Type`), Avatica (the
Java exception `SQLInvalidAuthorizationSpecException` in `Error.Exception`),
ClickHouse (codes 194 and 516), Databricks (HTTP 403 and the message
`Invalid access token`), Drill (`drill.ErrLogin`), DynamoDB (an Alternator
`UnrecognizedClientException`) and Neo4j. `usql` wants one function in the root
package, such as `dbimp.IsAuth(err)`, or an `ErrAuthentication` that the error of
each driver wraps for those cases, so that `errors.Is` works and `usql` can drop all
seven checks and its rule for a 401. A maintainer has not decided it. The question for a maintainer is
the form (a function or a wrapped sentinel), and whether the 401 of every driver
and the refusals of the seven drivers all count. It touches the error types of
about twenty drivers, so it is a release of its own. `usql` also takes each insert
of `\copy` alone when `BeginTx` returns `dbimp.ErrNotSupported`, and counts zero
rows for an error that wraps `dbimp.ErrNotSupported`, so no driver needs to change
for those.

W42 is released in `v0.18.0` (D197).

## W43. Add the database role and DDL batches to the Spanner driver. Done.

`dbmeta` asked on 2026-10-11, and a maintainer decided the same day (D198). Add the DSN key
`database_role`, sent as the role of the session, and a DDL batch: one `Exec` with
several DDL statements separated by semicolons goes in one `updateDatabaseDdl`
request. A fixture of about 60 statements took 461 s on the hosted instance with one
statement per request. Test both on the hosted instance and on the emulator of
`dbmeta`, and tell `dbmeta` when the tag exists.

Released in `v0.19.0` (D198). The driver reads the key `database_role` and the option
`WithDatabaseRole`, and a text of several DDL statements separated by semicolons goes
in one `updateDatabaseDdl` request. The tests passed on the hosted instance and on the
emulator on 2026-10-11: a batch of four statements made three tables and an index in
one request. Tell `dbmeta` the tag, so that it can move its hosted tests of Spanner.

## W44. Write the Exasol driver. Done.

A maintainer asked for it on 2026-10-11, by D200. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[EXASOL.md](EXASOL.md), and the package is `exasol`. `dbrun` starts `exasol-2026.2.0`.
`dburl` has the scheme `exasol` and names `github.com/exasol/exasol-driver-go`, which
`usql` uses. The protocol is JSON over a WebSocket. Before step 6, the root package gets a
WebSocket client (D200 item 2), and `dbimptest` gets a way to record and replay the
messages of a WebSocket (D200 item 3). Whether a driver is possible is the result of
step 2.

Status: released in `v0.20.0`. A maintainer answered step 9 on 2026-10-11 (D203 to D214),
and accepted the change of rule 4 (D215). The package, its unit tests, its integration tests, the
tables, the sections Integration tests and Compared with Couchbase of [EXASOL.md](EXASOL.md) and the
second set of cases of `dbimptest.RunContract` for a WebSocket are written. The integration tests
passed on `exasol-2026.2.0` as both principals. `dburl` and `dbmeta` use the tag, and `v0.20.1` holds the fixes of
the review of the WebSocket client (D217).

## W45. Add five more catalog statements to the Cosmos DB driver. Done.

`dbmeta` asked on 2026-10-11, and a maintainer decided the same day (D201): `$index_paths`,
`$unique_keys`, `$unique_key_paths`, `$routines`, `$partition_key_ranges` and `$session`. Write
the columns in [COSMOS.md](COSMOS.md) (generated, so they cannot go stale), the tests on
recorded exchanges, on the emulator and on the hosted account, and tell `dbmeta` the tag and
the columns.

Status: released in `v0.20.0`. `dbmeta` v0.15.0 uses the statements (15 kinds).

## W46. A NULL argument is the literal NULL in the BigQuery driver. Done.

The `usql` session reported on 2026-10-11 that an `INSERT` with a NULL argument fails for a
`NUMERIC` or a `TIMESTAMP` column, because the driver sent the NULL as a `STRING`. A maintainer decided
the same day to fix it (D216). The driver writes a NULL argument as the literal `NULL` in the
text of the statement, with the parser for placeholders of the root package, and sends no
parameter for it.

Status: the code, the unit tests, the integration test `TestIntegrationNullArgumentsFitEveryColumn`
(run on the hosted project, 11 column types) and D216 are written. Released in `v0.20.0`, and `usql` knows. The measurements of the types of a NULL parameter were made by hand
on 2026-10-11 and are not in `testdata`.

## W47. Write the MaxCompute driver. Done.

A maintainer asked for it on 2026-10-29. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[MAXCOMPUTE.md](MAXCOMPUTE.md), and the package is `maxcompute`. `dburl` has the scheme
`maxcompute` (alias `mc`), and it names `github.com/aliyun/aliyun-odps-go-sdk/sqldriver`, which
`usql` uses. MaxCompute is a hosted service, so it fails R in the way that Snowflake does, and
its integration tests run only where a person supplies an account. The `dbsetup` session is
making that account. `dbmeta` D218 says that MaxCompute has no account, so the account is new.
A maintainer decided on 2026-10-29: CSV results only, no Tunnel and no Arrow, V4 signatures only, and no
code copied from the SDK.

Status: released in `v0.21.0`. The driver, its tests, MAXCOMPUTE.md and D218 to D221 are in. The
integration tests passed live on the project `dbimp` on 2026-10-29. D220 and D221 are `Decided`.
The hosted project is deleted. A maintainer decided on 2026-12-25 not to make another account, so the
integration tests of `maxcompute` stay skipped, and the replay tests cover the driver.

## W48. Write the Tablestore driver. Done.

A maintainer asked for it on 2026-10-29, together with MaxCompute (W47). Follow [DRIVER.md](DRIVER.md).
Step 3 goes in [TABLESTORE.md](TABLESTORE.md). `dburl` has the scheme `ots` (alias `tablestore`),
and it names `github.com/aliyun/aliyun-tablestore-go-sql-driver`, which `usql` uses. Tablestore is
a hosted service, so it fails R in the way that Snowflake does. The API is not JSON: a request is
protobuf, and the rows of a SQL query are FlatBuffers. A maintainer approved on 2026-10-29 a binary
encoding that is written in this repository with no package (D13). Step 9 must still decide the
name of the package and of the registered driver, because the scheme is `ots`.

Status: released in `v0.21.0`. The driver, its tests, TABLESTORE.md and D222 to D224 are in. The
integration tests passed live on the instance `dbmeta` on 2026-10-29. D224 is `Decided`.

## W49. Add the table helpers to the Tablestore connector. Done.

A maintainer decided on 2026-10-30 that the package `tablestore` makes and deletes a table, as methods of
`*Connector`, because `dbmeta` needs it for its fixtures and SQL cannot make a table. He decided on
the same day that each method takes options in the pattern of D109, that there is no `DropIndex` and
no local index, that the methods do not retry, and that the release is `v0.22.0`. The decision is
[D225](decisions/D225-the-tablestore-connector-makes-and-deletes-a-table.md), and the facts are in
[TABLESTORE.md](TABLESTORE.md) under "Making and deleting a table".

Status: written and staged, with unit tests of each option on the wire and a live integration test of
2026-10-30. D225 is `Decided`. Released in `v0.22.0`.

## W50. Add search indexes and the list of tables to the Tablestore connector. Done.

`dbmeta` asked on 2026-10-30 for the calls that its fixture still needs from the SDK of Aliyun: a search index on
a table, its delete, the list of the search indexes of a table, and the list of the tables of the instance. A maintainer
approved the four methods in chat on 2026-10-30, as methods of `*Connector` in the pattern of D225, and decided
that the release is `v0.23.0`. The decision is
[D226](decisions/D226-the-tablestore-connector-makes-search-indexes-and-lists-tables.md), and the facts are in
[TABLESTORE.md](TABLESTORE.md) under "Search indexes and the list of tables".

Status: written and staged, with unit tests that replay the two recordings and check each request on the wire, and
a live integration test of 2026-10-30. D226 is `Decided`. Released in `v0.23.0`.

## W51. Add the method AuthenticationRefused to the errors of the drivers. Done.

The `usql` session set a contract on 2026-11-02 for a refused credential (W66 of `usql`): a method
`AuthenticationRefused() bool` on the error type, which `usql` reads through an interface of its own, and
no sentinel. A maintainer told this session to implement it. The decision is
[D227](decisions/D227-the-error-of-a-driver-has-a-method-authenticationrefused.md). It adds the method to
`dbimp.Error`, to `*dbimp.StatusError` and to the error type of each of the 27 drivers, and it extends the
gate of step 12.

Status: written and staged. The release is not tagged, and `usql` waits for the tag.

## W52. Give a decimal the scale of its column. Done.

The `tblfmt` session reported on 2026-11-04 that ClickHouse printed `toDecimal64(1.5, 2)` as `1.5`
(`usql` with ClickHouse 26.9 and `tblfmt` v0.21.2). A maintainer told this session to survey every driver and to fix
them all the same way. The decision is
[D228](decisions/D228-a-decimal-has-the-scale-of-its-column.md). It adds `dbimp.PadScale` to the root
package, and it calls it in `clickhouse`, `exasol`, `avatica`, `databend`, `databricks`, `drill`,
`maxcompute`, `snowflake`, `athena` and `trino`. The survey found that only ClickHouse and Exasol drop the
zeros in the recordings. A maintainer decided that `bigquery` and `spanner` do not pad (D228, item 5).

## W53. Store a decimal in a destination with Compose. Done.

The `cassandra` session reported on 2026-11-04 that `dbimp.Assign` turned a decimal into text for a
destination that has the method `Compose`, so a scan from a `driver.RowsColumnScanner` failed, where
`convertAssign` of `database/sql` succeeds. The decision is
[D229](decisions/D229-assign-stores-a-decimal-in-a-destination-with-compose.md). `Assign` now calls
`dest.Compose(src.Decompose(nil))`, and a test holds it. The `cassandra` checkout pins `v0.15.0`, so it
needs a later tag to get the change.

Status: written and staged.

## W54. Add the method ErrVerbose to the errors of the drivers. Done.

The `usql` session added `\errverbose` on 2026-11-08 and asked each driver for a method `ErrVerbose(query
string) string` on its error type (W160 of `usql`). A maintainer told this session to implement it. The decision is
[D230](decisions/D230-the-error-of-a-driver-has-a-method-errverbose.md). It adds `dbimp.Verbose` to the
root package, the method to the error type of each of the 27 drivers, and `ResponseError` of Couchbase,
Neo4j and SurrealDB, and it extends the gate of step 12.

Status: written and staged.

## W55. Write ErrVerbose in the layout of psql. Done.

The `usql` session reported on 2026-11-08 that a maintainer wants `\errverbose` to look like `psql` for every driver.
The decision is [D231](decisions/D231-errverbose-writes-the-layout-of-psql.md). It changes `dbimp.Verbose`,
adds `dbimp.Position`, and rewrites the method of the 27 drivers and of the response errors of Couchbase, Neo4j and
SurrealDB. W54 gave the method, and this item gives its format. The Trino method leaves the position out of its message when it writes the `LINE` line.

## W56. Write the Hive and Impala driver. Done.

A maintainer asked for it on 2026-11-09, after the question whether the HTTP mode of the `hive` driver of
`usql` can be the base of a driver here. Follow [DRIVER.md](DRIVER.md). Step 3 goes in
[HIVE.md](HIVE.md). `dburl` has the scheme `hive` (alias `hive2`), which names
`github.com/beltran/gohive/v2`, and the scheme `impala`, which names `github.com/sclgo/impala-go`.
Both use the Thrift protocol of HiveServer2. A maintainer approved the Thrift binary protocol for both on
2026-11-09, written here with no package (D232). The driver speaks it over HTTP only. A maintainer decided on
2026-11-09 that the package is `hive` and that Impala is a flavor of it (D233). Step 9 must still
decide the DSN. `dbrun`
starts Hive 4.0.1 and 4.2.1 and Impala 4.4.1 and 4.5.3, but publishes only their binary Thrift
ports, so `dbmeta` must add HTTP entries before step 5.

Status: released. The Thrift codec is `thrift.go`, the recorder is `dbimptest/cmd/record/thrift.go`, and the recordings of four releases are in `testdata/hive/`. A maintainer accepted the type mapping and the DSN on 2026-11-09 (D234) and the other items of step 9 (D235). The driver in `hive/`, its tests and the recordings are staged. The integration tests passed on `hive-4.2.1` and `impala-4.5.3` on 2026-11-09. Released in `v0.26.0`. `v0.26.1` makes Hive name a column as the statement writes it (D237).

## W57. Name the minimum release of each server in the product documents. Done.

The site `dbimp-site` asked for it on 2026-12-14 (its item W3). The documents of the drivers and the list of `dbrun`
do not agree on the oldest release that each driver supports, so no page of the site states one. Add the minimum
release to each `docs/<PRODUCT>.md`, with the evidence for it (a recorded exchange or a measurement), and make the
documents and the releases that `dbrun` starts agree. The site reads the figure from the document.

Step 1 is done: this list, read on 2026-12-25 from the manifests in `testdata/`, the jobs of the workflow and `dbrun list`.
"CI" means that the integration tests passed on that release in the workflow of 2026-12-25, which pins an older commit of
`dbmeta`. "Recorded" means that `testdata/` holds its answers.

| Driver | Server | Oldest release tested | Evidence | Oldest in `dbrun` now | Limit |
| --- | --- | --- | --- | --- | --- |
| `arangodb` | ArangoDB | 3.12.12 | CI, recorded | 3.12.14 |  |
| `avatica` | Avatica | 1.28.0 | CI, recorded | 1.29.0 |  |
| `avatica` | Phoenix | 2.0-5.0 | CI, recorded | 2.0-5.0 |  |
| `clickhouse` | ClickHouse | 25.3 | CI, recorded | 25.8 |  |
| `couchbase` | Couchbase | 7.2.9 | CI, recorded | 7.2.9 |  |
| `databend` | Databend | 1.2.881 | CI, recorded | 1.2.881 | `encoding=arrow` needs 1.2.899 |
| `drill` | Drill | 1.21.2 | CI, recorded | 1.21.2 |  |
| `druid` | Druid | 36.0.0 | Recorded. CI starts at 37.0.0 | 37.0.0 |  |
| `dynamodb` | DynamoDB Local | 3.2.0 | CI, recorded | 3.2.0 |  |
| `elasticsearch` | Elasticsearch | 8.19.22 | CI, recorded. Writes: CI only | 8.19.26 |  |
| `exasol` | Exasol | 2026.2.0 | CI, recorded | 2025.2.1, which was not run | `protocol=5` needs 8.32.0, by its documents |
| `hive` | Hive | 4.0.1 | Recorded, not in CI | 4.0.1 |  |
| `hive` | Impala | 4.4.1 | Recorded, not in CI | 4.4.1 |  |
| `influxdb` | InfluxDB 1 | 1.11.8 | CI, recorded | 1.11.8 |  |
| `influxdb` | InfluxDB 2 | 2.8.0 | CI, recorded | 2.9.1 |  |
| `influxdb` | InfluxDB 3 | 3.9.13 | Recorded. CI starts at 3.10.6 | 3.10.6 |  |
| `libsql` | libSQL server | 0.24.33 | CI, recorded | 0.24.33 |  |
| `neo4j` | Neo4j | 5.26.31 | CI, recorded | 5.26.35 |  |
| `opensearch` | OpenSearch | 2.19.6 | CI, recorded. Writes: CI only | 2.19.8 |  |
| `pinot` | Pinot | 1.4.0 | CI, recorded | 1.5.1 |  |
| `rqlite` | rqlite | 9.4.5 | CI, recorded | 9.4.5 |  |
| `solr` | Solr | 9.9.0 | CI, recorded | 9.9.0 |  |
| `surrealdb` | SurrealDB | 2.7.0 | CI, recorded | 2.7.0 |  |
| `trino` | Trino | 476 | CI, recorded | 476 |  |
| `trino` | Presto | 0.299 | CI, recorded | 0.299 |  |
| `bigquery` | BigQuery emulator | 0.8.1 | CI, recorded | 0.8.1 | 0.7.2 is recorded, and D189 does not support it |
| `cosmos` | Cosmos DB emulator | EN20260907 | CI, recorded | EN20261123 |  |
| `spanner` | Spanner emulator | 1.5.58 | CI, recorded | 1.5.61 |  |

What the list shows:

- No release older than the third column was tested, except BigQuery 0.7.2. So the column is the oldest release that is
  known to work, and not the release below which a driver fails.
- `athena`, `databricks`, `maxcompute`, `snowflake` and `tablestore` serve a hosted service only, which has no release to
  name. The same holds for the hosted side of `bigquery`, `cosmos`, `dynamodb` and `spanner`.
- `dbrun` no longer starts the oldest tested release of ClickHouse, Druid, InfluxDB 2, InfluxDB 3, Avatica and Pinot. When
  CI moves to a newer commit of `dbmeta`, it stops testing them.

Step 2 is done: a maintainer decided on 2026-12-25 that a document names the oldest release tested, and not a minimum.
Each product document has the line `Oldest release tested: ...` below its title, and `TestEveryDriverHasItsDocument` holds
it. The site can show the line after the next release of this module.

## W58. Say what each option does in the package comments. Done.

The site `dbimp-site` asked for it on 2026-12-14 (its item W4). The meaning of some options is not in the package
comment of the driver, so the option tables of the site show only the signatures. These are `WithLevel` and
`WithFreshness` of `rqlite`, `WithEngine` of `pinot`, `WithSource` of `trino` and `WithAutoLimit` of `drill`. Write one
sentence for each option, and check the others in the same way.

- Done on 2026-12-25: each option has a comment. The comments of `WithLevel`, `WithFreshness`, `WithEngine` and
  `WithSource` now name the values, the meaning and the default. `WithAutoLimit` already did.
- The site shows only the first sentence of each comment. So its page does not show that a driver refuses an option, such
  as `WithReadonly` of `databend`. That is a change in `cmd/gen` of `dbimp-site`.

## W59. Give the port of each driver in its table of the README. Done.

The site `dbimp-site` asked for it on 2026-12-14 (its item W5). The table of drivers in `README.md` has no port for the
hosted drivers and for `influxdb`, `libsql` and `dynamodb`, so the data of the site has an empty port for each. Add the
port that the driver uses by default, or write that the driver has none because the service is hosted.

- Done on 2026-12-25: the table has the column "Default port", and each port is the one that the code of the driver gives
  to a DSN with no port. The generator of the site must read the column.

## W60. Write documents in Elasticsearch, OpenSearch and Solr with INSERT, UPDATE and DELETE. Done.

A maintainer asked for it on 2026-12-18, after W40. The survey of the drivers is in D243. The work is
released in `v0.28.0`, and a maintainer confirmed D243 on 2026-12-25.

- Done: `elasticsearch`, `opensearch` and `solr` run the three statements on one document (`write.go` in each
  package), with replay tests, an integration test `TestIntegrationWrite` and a recording under
  `testdata/<driver>-write/`.
- Done: Elasticsearch and OpenSearch share the rules of `refresh=true` and the guard of a missing index.
- Not done: `document`, `literal` and `rowError` are near copies in `cosmos`, `elasticsearch`, `opensearch` and `solr`.
  Move them into the root package if a maintainer wants it.
- Open: `dbtpl` must move to `v0.28.0`. `usql` and `dbmeta` use `v0.28.0`. `dbtpl` uses `v0.26.2` (read on 2026-12-25).

## W61. Add a catalog statement for the key of a document in the Cosmos DB driver. Done.

`dbmeta` asked for it on 2026-12-25, because `dbtpl` needs the `id` and the paths of the partition key to write a
document. The design is in D244, which a maintainer confirmed the same day.

- Done: the statement `"$document_key_paths"`, its tests and its columns in [COSMOS.md](COSMOS.md). The integration test
  passed on the emulator `cosmos-EN20261123`.
- Done: released in `v0.29.0` (https://github.com/xo/dbimp/releases/tag/v0.29.0). `dbmeta` and `dbtpl` have the tag and
  the columns.

## W62. Let UPDATE and DELETE find the partition key when it is on /id in the Cosmos DB driver. Done.

Measured on 2026-12-25 with a fake server: if the partition key of a container is `/id`, `DELETE FROM c WHERE id = 'a'` and
`UPDATE c SET n = 1 WHERE id = 'a'` fail with "the statement has no value for id". The statement has the value, but
`target` in `cosmos/write.go` took `id` out of the conditions before it looked for the key. `INSERT` worked. In `v0.27.2`
to `v0.28.0`, a caller must name the key with `WithPartitionKey`.

- Done on 2026-12-25: `target` takes the id as the key of such a container. A test on a fake server and an integration
  test run the three statements. Released in `v0.29.0`.
