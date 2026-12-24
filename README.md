<div align="center">
  <a href="#use" title="Use">Use</a> |
  <a href="#drivers" title="Drivers">Drivers</a> |
  <a href="#documents" title="Documents">Documents</a> |
  <a href="#related-projects" title="Related Projects">Related Projects</a> |
  <a href="https://pkg.go.dev/github.com/xo/dbimp" title="Go Reference">Reference</a> |
  <a href="https://github.com/xo/dbimp/releases" title="Releases">Releases</a> |
  <a href="CONTRIBUTING.md" title="Contributing">Contributing</a>
</div>

<br/>

[![Unit Tests][dbimp-ci-status]][dbimp-ci]
[![Go Reference][goref-dbimp-status]][goref-dbimp]
[![Releases][release-status]][releases]
[![Discord Discussion][discord-status]][discord]

[dbimp-ci]: https://github.com/xo/dbimp/actions/workflows/test.yml "Test CI"
[dbimp-ci-status]: https://github.com/xo/dbimp/actions/workflows/test.yml/badge.svg "Test CI"
[goref-dbimp]: https://pkg.go.dev/github.com/xo/dbimp "Go Reference"
[goref-dbimp-status]: https://pkg.go.dev/badge/github.com/xo/dbimp.svg "Go Reference"
[release-status]: https://img.shields.io/github/v/release/xo/dbimp?display_name=tag "Latest Release"
[releases]: https://github.com/xo/dbimp/releases "Releases"
[discord]: https://discord.gg/WDWAgXwJqN "Discord Discussion"
[discord-status]: https://img.shields.io/discord/829150509658013727.svg?label=Discord&logo=Discord&colorB=7289da&style=flat-square "Discord Discussion"

# dbimp

`dbimp` holds Go `database/sql` drivers for databases that have no idiomatic
Go driver, and for groups of databases that can share one implementation.
[usql](https://github.com/xo/usql) and [dbtpl](https://github.com/xo/dbtpl)
use them. The first drivers are for databases that take queries over HTTP.
The drivers use the Go standard library, with
[apd](https://github.com/cockroachdb/apd) for decimals, and need no cgo.

[docs/TARGETS.md](docs/TARGETS.md) names the databases it aims to support,
and the order of the work.

The site [dbimp.xoxo.sh](https://dbimp.xoxo.sh) shows each driver with a
working program, a recording and a page for people and for agents.

## Use

Each driver is its own package, and there is no package that imports every
driver. Import the driver for your database. Open it with the name of the
database, and with a URL whose scheme is that name:

```go
import (
	"database/sql"

	_ "github.com/xo/dbimp/couchbase"
)

db, err := sql.Open("couchbase", "couchbase://user:pass@localhost:8093/")
```

A driver registers one name and knows no alias.
[dburl](https://github.com/xo/dburl) turns an alias, such as `n1ql`, into the
URL that the driver reads, so every alias works in `usql`.

To open a database from a URL in one call, import `dburl` and the drivers that
you need. `dburl.Open` reads the scheme of the URL, finds the driver, and
returns a `*sql.DB`. A program can import as many drivers as it needs:

```go
import (
	"github.com/xo/dburl"

	_ "github.com/xo/dbimp/bigquery"
	_ "github.com/xo/dbimp/couchbase"
	_ "github.com/xo/dbimp/databricks"
)

bq, err := dburl.Open("bigquery://my-project/my_dataset?credential_file=/path/key.json")
cb, err := dburl.Open("couchbase://user:pass@localhost:8093/")
dbx, err := dburl.Open("databricks://token:dapi-secret@dbc-1234.cloud.databricks.com/warehouse-id?catalog=main&schema=default")
```

The URL of each driver, with its keys and its credential, is in its document.
BigQuery and Spanner read the path of a key file. Databricks reads a token as
the password of the URL.

## Drivers

Each row is a driver that a release holds. The name of the driver links to its
page on pkg.go.dev, and the version links to the release that first held it. The
port is the one that the driver uses when the DSN names none.

| Driver | Database | First released in | Default port |
| --- | --- | --- | --- |
| [`couchbase`](https://pkg.go.dev/github.com/xo/dbimp/couchbase) | Couchbase | [`v0.1.0`](https://github.com/xo/dbimp/releases/tag/v0.1.0) | 8093, or 18093 with TLS |
| [`surrealdb`](https://pkg.go.dev/github.com/xo/dbimp/surrealdb) | SurrealDB | [`v0.2.0`](https://github.com/xo/dbimp/releases/tag/v0.2.0) | 8000 |
| [`neo4j`](https://pkg.go.dev/github.com/xo/dbimp/neo4j) | Neo4j | [`v0.3.0`](https://github.com/xo/dbimp/releases/tag/v0.3.0) | 7474, or 7473 with TLS |
| [`influxdb`](https://pkg.go.dev/github.com/xo/dbimp/influxdb) | InfluxDB | [`v0.4.0`](https://github.com/xo/dbimp/releases/tag/v0.4.0) | 8181, or 8086 with `version=1` or `version=2` |
| [`arangodb`](https://pkg.go.dev/github.com/xo/dbimp/arangodb) | ArangoDB | [`v0.5.0`](https://github.com/xo/dbimp/releases/tag/v0.5.0) | 8529 |
| [`databend`](https://pkg.go.dev/github.com/xo/dbimp/databend) | Databend | [`v0.6.0`](https://github.com/xo/dbimp/releases/tag/v0.6.0) | 8000 |
| [`pinot`](https://pkg.go.dev/github.com/xo/dbimp/pinot) | Apache Pinot | [`v0.7.0`](https://github.com/xo/dbimp/releases/tag/v0.7.0) | 8099 |
| [`rqlite`](https://pkg.go.dev/github.com/xo/dbimp/rqlite) | rqlite | [`v0.8.0`](https://github.com/xo/dbimp/releases/tag/v0.8.0) | 4001 |
| [`libsql`](https://pkg.go.dev/github.com/xo/dbimp/libsql) | libSQL and Turso | [`v0.9.0`](https://github.com/xo/dbimp/releases/tag/v0.9.0) | 443. A DSN with `tls=false` must name a port |
| [`avatica`](https://pkg.go.dev/github.com/xo/dbimp/avatica) | Apache Phoenix and Calcite Avatica | [`v0.10.0`](https://github.com/xo/dbimp/releases/tag/v0.10.0) | 8765 |
| [`druid`](https://pkg.go.dev/github.com/xo/dbimp/druid) | Apache Druid | [`v0.11.0`](https://github.com/xo/dbimp/releases/tag/v0.11.0) | 8888 |
| [`trino`](https://pkg.go.dev/github.com/xo/dbimp/trino) | Trino and Presto | [`v0.12.0`](https://github.com/xo/dbimp/releases/tag/v0.12.0) | 8080, or 8443 with TLS |
| [`clickhouse`](https://pkg.go.dev/github.com/xo/dbimp/clickhouse) | ClickHouse | [`v0.13.0`](https://github.com/xo/dbimp/releases/tag/v0.13.0) | 8123, or 8443 with TLS |
| [`drill`](https://pkg.go.dev/github.com/xo/dbimp/drill) | Apache Drill | [`v0.14.0`](https://github.com/xo/dbimp/releases/tag/v0.14.0) | 8047 |
| [`solr`](https://pkg.go.dev/github.com/xo/dbimp/solr) | Apache Solr | [`v0.14.0`](https://github.com/xo/dbimp/releases/tag/v0.14.0) | 8983 |
| [`elasticsearch`](https://pkg.go.dev/github.com/xo/dbimp/elasticsearch) | Elasticsearch | [`v0.14.0`](https://github.com/xo/dbimp/releases/tag/v0.14.0) | 9200 |
| [`opensearch`](https://pkg.go.dev/github.com/xo/dbimp/opensearch) | OpenSearch | [`v0.14.0`](https://github.com/xo/dbimp/releases/tag/v0.14.0) | 9200 |
| [`dynamodb`](https://pkg.go.dev/github.com/xo/dbimp/dynamodb) | Amazon DynamoDB | [`v0.14.0`](https://github.com/xo/dbimp/releases/tag/v0.14.0) | 443, or 80 with `tls=false` |
| [`snowflake`](https://pkg.go.dev/github.com/xo/dbimp/snowflake) | Snowflake | [`v0.16.0`](https://github.com/xo/dbimp/releases/tag/v0.16.0) | 443 |
| [`databricks`](https://pkg.go.dev/github.com/xo/dbimp/databricks) | Databricks | [`v0.17.0`](https://github.com/xo/dbimp/releases/tag/v0.17.0) | 443 |
| [`bigquery`](https://pkg.go.dev/github.com/xo/dbimp/bigquery) | Google BigQuery | [`v0.17.0`](https://github.com/xo/dbimp/releases/tag/v0.17.0) | None. The DSN takes no port |
| [`athena`](https://pkg.go.dev/github.com/xo/dbimp/athena) | Amazon Athena | [`v0.17.0`](https://github.com/xo/dbimp/releases/tag/v0.17.0) | 443 |
| [`cosmos`](https://pkg.go.dev/github.com/xo/dbimp/cosmos) | Azure Cosmos DB | [`v0.17.0`](https://github.com/xo/dbimp/releases/tag/v0.17.0) | 443, or 80 with `tls=false` |
| [`spanner`](https://pkg.go.dev/github.com/xo/dbimp/spanner) | Google Cloud Spanner | [`v0.17.0`](https://github.com/xo/dbimp/releases/tag/v0.17.0) | 443, or 9020 with `tls=false` |
| [`exasol`](https://pkg.go.dev/github.com/xo/dbimp/exasol) | Exasol | [`v0.20.0`](https://github.com/xo/dbimp/releases/tag/v0.20.0) | 8563 |
| [`maxcompute`](https://pkg.go.dev/github.com/xo/dbimp/maxcompute) | Alibaba Cloud MaxCompute | [`v0.21.0`](https://github.com/xo/dbimp/releases/tag/v0.21.0) | 443 |
| [`tablestore`](https://pkg.go.dev/github.com/xo/dbimp/tablestore) | Alibaba Cloud Tablestore | [`v0.21.0`](https://github.com/xo/dbimp/releases/tag/v0.21.0) | 443, or 80 with `tls=false` |
| [`hive`](https://pkg.go.dev/github.com/xo/dbimp/hive) | Apache Hive and Apache Impala | [`v0.26.0`](https://github.com/xo/dbimp/releases/tag/v0.26.0) | 10001 |

### Drivers in other repositories

Three more drivers belong to the same family, and each one has a repository
of its own. Import them the same way, with a blank import and the name of the
driver in `sql.Open`:

| Repository | Database | Notes |
| --- | --- | --- |
| [`xo/cassandra`](https://github.com/xo/cassandra) | Apache Cassandra and ScyllaDB | Wraps the Apache Cassandra Go driver. It was `xo/cql` |
| [`xo/odbc`](https://github.com/xo/odbc) | Any database that has an ODBC driver | Pure Go, with no cgo. It uses `dbimp` for its value types |
| [`xo/oracle`](https://github.com/xo/oracle) | Oracle Database | Pure Go. A fork of the `v3` code of `sijms/go-ora`. It follows the design of `dbimp` |

[dburl](https://github.com/xo/dburl) names each of these drivers, and `usql`
uses them.

## Documents

| Document | Holds |
| --- | --- |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to change this repository |
| [AGENTS.md](AGENTS.md) | The rules, written for a coding agent. They apply to a person too |
| [CLAUDE.md](CLAUDE.md) | One line that imports `AGENTS.md` for Claude Code |
| [docs/PLAN.md](docs/PLAN.md) | The purpose of the project, and the open questions |
| [docs/decisions/README.md](docs/decisions/README.md) | Every decision, one file each, and their index |
| [docs/TARGETS.md](docs/TARGETS.md) | Every target database, its priority, and the review of the list |
| [docs/DRIVER.md](docs/DRIVER.md) | Every step to add a driver, in order |
| [docs/TYPES.md](docs/TYPES.md) | The kinds of type, the Go type of each, and the types of every driver |
| [docs/DESIGN.md](docs/DESIGN.md) | The design of the code that every driver shares |
| [docs/COUCHBASE.md](docs/COUCHBASE.md) | What is measured about the Couchbase query service |
| [docs/SURREALDB.md](docs/SURREALDB.md) | What is known about the HTTP interface of SurrealDB |
| [docs/NEO4J.md](docs/NEO4J.md) | What is known about the HTTP interface of Neo4j |
| [docs/AVATICA.md](docs/AVATICA.md) | What is known about Apache Calcite Avatica and the Phoenix Query Server, measured for its driver |
| [docs/INFLUXDB.md](docs/INFLUXDB.md) | What InfluxDB 1, 2 and 3 answer, as measured on seven releases |
| [docs/CRATEDB.md](docs/CRATEDB.md) | What is known about CrateDB, and the work toward its driver |
| [docs/ARANGODB.md](docs/ARANGODB.md) | What ArangoDB 3.12 answers, as measured |
| [docs/DATABEND.md](docs/DATABEND.md) | What Databend 1.2.881 and 1.2.948 answer, as measured |
| [docs/TDENGINE.md](docs/TDENGINE.md) | What TDengine answers, as measured, and why it has no driver here |
| [docs/PINOT.md](docs/PINOT.md) | What Apache Pinot 1.4.0 and 1.5.1 answer, as measured |
| [docs/RQLITE.md](docs/RQLITE.md) | What is known about rqlite, measured for its driver |
| [docs/LIBSQL.md](docs/LIBSQL.md) | What is known about libSQL and Turso, measured for its driver |
| [docs/DRUID.md](docs/DRUID.md) | What is known about Apache Druid, for its driver |
| [docs/DRILL.md](docs/DRILL.md) | What is known about Apache Drill, for its driver |
| [docs/SOLR.md](docs/SOLR.md) | What is known about Apache Solr, for its driver |
| [docs/ELASTICSEARCH.md](docs/ELASTICSEARCH.md) | What is known about Elasticsearch, for its driver |
| [docs/OPENSEARCH.md](docs/OPENSEARCH.md) | What is known about OpenSearch, for its driver |
| [docs/DYNAMODB.md](docs/DYNAMODB.md) | What is known about Amazon DynamoDB and ScyllaDB Alternator, for its driver |
| [docs/PROGRESS.md](docs/PROGRESS.md) | Where the work in progress stands, and how to resume it after a crash |
| [docs/TRINO.md](docs/TRINO.md) | What is known about Trino and Presto, for their driver |
| [docs/CLICKHOUSE.md](docs/CLICKHOUSE.md) | What is known about ClickHouse over HTTP, for its driver |
| [docs/VOLTDB.md](docs/VOLTDB.md) | What is known about VoltDB, and why it has no driver here |
| [docs/SNOWFLAKE.md](docs/SNOWFLAKE.md) | What is known about Snowflake over its SQL REST API, for its driver |
| [docs/BIGQUERY.md](docs/BIGQUERY.md) | What is known about Google BigQuery over its REST API, for its driver |
| [docs/COSMOS.md](docs/COSMOS.md) | What is known about Azure Cosmos DB over its REST API, for its driver |
| [docs/ATHENA.md](docs/ATHENA.md) | What is known about Amazon Athena over its API, for its driver |
| [docs/DATABRICKS.md](docs/DATABRICKS.md) | What is known about Databricks over its SQL Statement Execution API, for its driver |
| [docs/EXASOL.md](docs/EXASOL.md) | What is known about Exasol over its WebSocket API, for its driver |
| [docs/MAXCOMPUTE.md](docs/MAXCOMPUTE.md) | What is known about MaxCompute over its REST API, for its driver |
| [docs/HIVE.md](docs/HIVE.md) | What is known about Hive and Impala over Thrift on HTTP, for their driver |
| [docs/TABLESTORE.md](docs/TABLESTORE.md) | What is known about Tablestore over its API, for its driver |
| [docs/SPANNER.md](docs/SPANNER.md) | What is known about Google Cloud Spanner over its REST API, for its driver |
| [docs/BACKLOG.md](docs/BACKLOG.md) | The planned work, in order |

## Related projects

`dbimp` is one of the `xo` projects for databases. Each one is a separate
repository:

| Project | What it is |
| --- | --- |
| [usql](https://github.com/xo/usql) | A command line client for SQL and NoSQL databases, modeled on `psql`. It uses the drivers of `dbimp` |
| [dburl](https://github.com/xo/dburl) | Parses the URL of a database, and names the driver that opens it. It gives each driver of `dbimp` its DSN |
| [dbmeta](https://github.com/xo/dbmeta) | Reads the metadata of a database: its schemas, tables, columns and the rest. Its command `dbrun` starts the servers that the tests of `dbimp` use |
| [dbtpl](https://github.com/xo/dbtpl) | Generates Go code from the schema of a database. It reads the schema through `dbmeta` |
| [dbimp](https://github.com/xo/dbimp) | This repository: `database/sql` drivers for databases that have no idiomatic Go driver |
| [cassandra](https://github.com/xo/cassandra) | The `database/sql` driver for Cassandra, formerly `cql` |
| [odbc](https://github.com/xo/odbc) | The `database/sql` driver for ODBC, written in pure Go |
| [oracle](https://github.com/xo/oracle) | The `database/sql` driver for Oracle Database, written in pure Go |
| [tblfmt](https://github.com/xo/tblfmt) | Writes a result set as a text table, one row at a time. `usql` uses it |
| [rline](https://github.com/xo/rline) | A readline package for Go, which reads a line of text that a person edits. `usql` uses it |
| [transit](https://github.com/xo/transit) | A Go port of tree-sitter, a parser of source code. `rline` uses it to highlight syntax, and `usql` to complete statements |
