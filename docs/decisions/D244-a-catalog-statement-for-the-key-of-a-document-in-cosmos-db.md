# D244. A catalog statement for the key of a document in Cosmos DB

Status: Decided on 2026-12-25.

`dbmeta` asked on 2026-12-25 for one row for each path of a partition key, together with the `id` that every document has.
`dbtpl` needs both to write a document, because the two together identify it. `"$containers"` holds the paths as a list in
one row, and `dbmeta` makes one object from each row. This adds to item 17 of D190 and to D201, and it follows the same rules.

1. `"$document_key_paths"` gives the paths that identify a document: the database, the container, the path, `document_id`,
   `partition_key_position` and `partition_key_kind`.
2. The first row of a container is `/id`. The service declares no such path, but every document has it. The rows of the
   partition key follow, in the order of `partitionKey.paths`.
3. A path is in one row only. If the partition key is on `/id`, that row has `document_id` true and a position in the
   partition key. So a client that makes one column from each row makes no column twice.
4. The position and the kind are `nil` for a path that is not in the partition key.
5. The `WHERE` needs the database and allows the container, as with `"$containers"`. With no container, the statement lists
   every container of the database. It sends the same requests as `"$containers"`, and it reads no document.

The name says "document key" and not "partition key", because `/id` is not a part of the partition key.
