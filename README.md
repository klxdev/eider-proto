# eider-proto

Protocol Buffers (proto3) for [Eider](https://github.com/klxdev/eider-lang), in pure Eider: no capability, and it depends on nothing (no HTTP, no RPC).

- **`proto`**: the wire format as a `std/serialization` format. Varints and zigzag, fixed32/64, length-delimited fields, packed repeated fields, maps, oneofs, enums, nested messages; **unknown fields are kept** through a decode and an encode. A type that is `@[derive(Serialize, Deserialize)]` goes to bytes with `proto.encode(registry, "pkg.Message", x)` and back with `proto.decode[T](registry, "pkg.Message", bytes)`. Limits on nesting, size and elements; malformed input is an `Err` that says where.
- **`@[derive(Schema)]`** (in `proto`): a record describes its own message, with no `.proto` file and no hand-built registry. `@[proto(name = "demo.Person")]` on the type, `@[proto(tag = 1)]` on a field (also `kind = "sint64"` and the like, `key` for a map's key type, `unpacked`); `proto.schema[Person]()` is the registry, `proto.marshal(reg, x)` and `proto.unmarshal[Person](reg, bytes)` write and read it. Nested records, `Option`, `List`, `Map[String, V]`, `Box` (a type that contains itself) and oneofs (an `Option` of an enum whose variants have tags).
- **`proto/parser`**: a `.proto` parser (proto3, and the proto2 syntax found in imported files): messages, nested types, `map`, `oneof`, `optional`, enums, `service`/`rpc` with streaming, `reserved`, options. gogoproto and every other option are tolerated.
- **`proto/gen`**: writes Eider modules from parsed files: record types with `@[derive(Serialize, Deserialize)]`, enums, oneof enums, the `Registry` of the schema, recursive messages (the field that closes a cycle is a `Box`; Eider 0.7.11), `encode_<msg>` / `decode_<msg>`. `proto/wkt` has `Any`, `Timestamp`, `Duration`, `Empty`, `FieldMask`, the wrappers, and `Struct`, `Value` and `ListValue`.
- **`examples/protoc/protoc_eider.ei`**: the command line: `eider run examples/protoc/protoc_eider.ei <out dir> <include dir> <strip prefix|-> <package prefix|-> <root.proto>...`.

How proto3 maps to Eider types is in the header of `proto.ei` and `gen.ei` (enum fields are `i32`, `float` is `f64`, a map is `Map[String, V]` with integer keys as text, a singular message is an `Option`).

## Tests

`tests/proto_test` (wire primitives, every field kind, merging, unknown fields, malformed input), `tests/parser_test`, `tests/session_test` (the session services: filesync, auth, secrets, sshforward, upload, exporter and fsutil's wire types), `tests/buildkit_test` (types generated from BuildKit's `control.proto` and what it imports, in `tests/buildkit/`), and **`tests/golden_test`**: 498 random instances of BuildKit's control, ops, policy, worker and status messages written by Google's protobuf for Python (`tests/golden/python.txt`) decode and re-encode without losing a byte; `tests/golden.sh` has the reference parser read what Eider wrote and compare it with the originals (498 of 498 equal).

**`tests/derive_test`**: a derived registry is the hand-built one field for field, and writes the same bytes.

### Conformance

`tests/conformance_test` holds the wire format to the conformance suite's proto3 test message, `TestAllTypesProto3` (generated into `tests/conformance/` from the descriptor that Google's protobuf for Go carries), on 1970 inputs: 1555 valid ones and 415 that must be refused. The cases follow the categories of the official runner's binary cases: valid data for every scalar type as a singular, repeated (packed, unpacked and mixed input), map and oneof field, the last value winning, merging of message fields, the well-known types as messages, unknown fields of every wire type (groups too), premature end of input at every point, illegal tags, varints, lengths and groups, invalid UTF-8, and 60 random messages. Every input goes through `decode_value`/`encode_value` and through the generated record type.

What each input must do is decided by the reference implementation, not by this library: `tests/conformance.sh` (needs `go`; `skip` without) has protobuf-go generate the cases, say which are valid, and read every re-encoding Eider writes, which must parse to a message equal to its own parse of the input, unknown fields included. `tests/conformance/proto3.txt` is the result as last recorded and verified, so the test runs without Go.

What is not covered:

- The official runner (`conformance_test_runner`) is not run. Its cases are built in C++ and need protobuf's build; these are generated after its categories, not copied from it.
- JSON and text format: eider-proto has no ProtoJSON mapping (int64 as strings, enum names, the well-known types' own JSON forms) and no text format. A message's JSON through eider-json is the record's, not ProtoJSON.
- proto2 and editions: groups as fields, `required`, default values, extensions and closed enums are not implemented (the parser reads proto2 syntax only as far as imported files need). An unknown group is kept like any unknown field.
- A `string` that contains U+0000 is valid protobuf, and an Eider `String` cannot hold one: `decode[T]` into a record is an `Err` for such a message (17 of the valid inputs), `decode_value` reads it.
- Message nesting is limited to 64 levels by default (`Limits.max_depth`); the reference allows 10000.

Used by: eider-rpc (gRPC and Connect, `rpc/grpc`).
