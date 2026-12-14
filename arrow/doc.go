// Package arrow reads a stream of Apache Arrow, in the format of the IPC
// streaming protocol, with the standard library only (D239 and D241).
//
// The package is for a driver whose server can send a result as Arrow, such
// as Databend. It lives apart from the root package, so that a program that
// imports no such driver links none of it.
//
// A Reader reads the schema first, and then one record batch at a time, so a
// result is never held whole in memory (D25). A record batch gives one Array
// for each column. An Array gives the value at a row through a method for
// each storage class, such as Int, Float64 or String, and the caller maps the
// storage to a Go type by the type of the column. The package reads these
// types, which are the ones that Databend sends (docs/DATABEND.md):
//
//   - Null and Boolean.
//   - Int8 to Int64, and UInt8 to UInt64.
//   - Float32 and Float64.
//   - Binary, String and their large forms, and FixedSizeBinary.
//   - Date32 and Timestamp.
//   - Decimal of 64, 128 and 256 bits.
//   - List, LargeList, FixedSizeList, Struct and Map.
//
// Any other type, a dictionary, and a body that is compressed make the reader
// return an error that wraps ErrUnsupported. The reader never panics on bad
// input. It returns an error that wraps ErrInvalid.
//
// The package holds no configuration and logs nothing (D7).
package arrow
