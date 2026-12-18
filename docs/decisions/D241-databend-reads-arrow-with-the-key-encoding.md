# D241. Databend reads Arrow with the key encoding

Status: Decided on 2026-12-16.

D239 approved Arrow for the Databend driver and put its code in the package `github.com/xo/dbimp/arrow`. This
decision says how the driver uses it. It follows the measure in [DATABEND.md](../DATABEND.md), under "Arrow,
measured on 2026-12-14". It is the work of W17 in [BACKLOG.md](../BACKLOG.md).

## The package

- The package `arrow` reads an Arrow IPC stream, one record batch at a time. It uses the standard library only,
  and a test fails if a file of the package imports anything else.
- It reads the types that Databend sends: Null, Boolean, the integers, Float32 and Float64, the three binary
  and the three string forms (including the view forms), a fixed size binary, Date32, Timestamp, Decimal, List,
  LargeList, FixedSizeList, Struct and Map. It refuses any other type, a dictionary, a big endian stream and an
  extension of a union with the error `ErrUnsupported`.
- It reads the LZ4 frames that the server uses for each buffer of a record batch. It does not check the
  checksums of a frame. It refuses ZSTD with `ErrUnsupported`.
- It checks every offset, length and index when it builds an array, so an accessor never fails. A stream that
  is not valid gives `ErrInvalid`. The package has fuzz tests for the reader and for the LZ4 decoder.

## The driver

- The DSN has the key `encoding`, with the values `json` and `arrow`. The default is `json`, and the field
  `Config.Encoding` holds it. The key follows `encoding` of the SurrealDB driver (D49). D117 lists the keys, and
  this decision adds one.
- The default stays JSON. Arrow is not better on every release. On 1.2.881 the server sends a `Variant` as JSONB
  in Arrow, which the driver does not decode, and JSON gives every type there.
- With `encoding=arrow`, the driver sends `Accept: application/vnd.apache.arrow.stream` and the member
  `arrow_result_version_max` with the value 2. Version 2 is the lowest version that sends a `Variant` as JSON text
  on a release that has it. 1.2.976 refuses an Arrow request that has no version.
- The reader is chosen for each response, from its content type, because the server answers a result with no rows,
  a DDL statement, an error and `final_uri` in JSON even when the request asks for Arrow.
- The Arrow reader is a `pageReader` beside the JSON one (D108 and D119), so the code of `rows.go` does not change
  except for the choice of the reader. The JSON head of a response is in the metadata `response_header` of the
  schema, and the same function reads it for both formats.
- The values have the Go types of D118, D119, D135 and D138, whichever format the driver reads. A `Bitmap`
  reads as `[]byte`, as it arrives. A Geometry reads as text or as bytes, as `geometry_output_format` says.
- A `Variant` that arrives as JSONB, from 1.2.881 or from version 1, fails with `dbimp.ErrNotSupported`, and the
  message says that only `encoding=json` reads it.
- There is no option for one statement. The key does not change from one statement to the next in practice, and
  D109 gives an option to a key that does.

## What a maintainer confirmed on 2026-12-16

- That the name is `encoding`, and not `query_result_format`, which the Go driver uses.
- That JSON stays the default.
- That a JSONB `Variant` is refused, and not decoded.
- That `arrow_result_version_max` is 2, and not 3, which differs from 2 in nothing that the driver reads.
- That LZ4 checksums are not checked.
- That there is no option for one statement.
