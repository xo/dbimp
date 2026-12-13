# D239. Arrow is approved, written here, in a package of its own

Status: Decided on 2026-12-14.

A maintainer approved a binary encoding for one database, as D13 asks. The encoding is Apache Arrow, for the Databend driver,
and it is the item W17 in [BACKLOG.md](../BACKLOG.md). The code is written in this module with the standard library,
as the code for CBOR (D49) and Thrift (D232) is. It adds no package to `go.mod`.

The code lives in the package `github.com/xo/dbimp/arrow`, and not in the root package. A program that imports no
driver that reads Arrow links none of it, so the other drivers carry no weight from it. Only a driver that needs
Arrow imports the package. The root package keeps the code that every driver can share, as D4 says.

D119 shaped the reader of the Databend driver after SurrealDB (D108), so the reader of Arrow comes beside the JSON
reader through the same interface. The work still follows [DRIVER.md](../DRIVER.md). It starts with the measurement
that W17 names: what Arrow carries on each release in the range, and whether a `Bitmap` arrives as bytes.
