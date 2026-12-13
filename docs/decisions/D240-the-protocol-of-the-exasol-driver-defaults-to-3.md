# D240. The key protocol of the Exasol driver defaults to 3

Status: Decided on 2026-12-14. Amends D205.

D205 says that a maintainer named the key `protocol` and gave no default, that the default 3 is the proposal of the driver,
and that the question stays open. A maintainer answered it on 2026-12-14. The default is 3.

3 is the version of every recording in `testdata/exasol/`. The server answers the version that it was asked for when
it is 3, 4 or 5. Version 5 gives the precision of a TIMESTAMP, and the document of the API says that it needs Exasol
8.32.0 or later, so a caller who needs it sets `protocol=5`.

This closes the question that the last paragraph of D205 leaves open, and no code changes.
