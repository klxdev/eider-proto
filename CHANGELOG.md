# Changelog

eider-proto's versions (semver). Before 1.0 the MAJOR.MINOR is the Eider toolchain's it goes
with (`eider` in eider.toml), the PATCH its own.

## 0.10.2

Additions (eider-lang#32). Nothing that built with 0.10.1 changes: the types, the wire output and every recorded test output are as they were.

- **`proto/protojson`**: ProtoJSON, written and read, for generated messages, records that derive `Schema` and schemas from descriptors: `marshal` / `unmarshal[T]`, `encode` / `decode[T]` (and `_with` an `Options`: `emit_defaults`, `proto_names`, `enum_numbers`, `ignore_unknown`, `max_depth`), `encode_value` / `decode_value`, `from_wire` / `to_wire`. JSON names (both forms read), 64-bit integers as strings, base64 (standard and URL-safe read), enum names and numbers, `NaN` and the infinities, defaults left out, `null`, oneofs, maps of every key type, and the well-known types: `Timestamp`, `Duration`, `FieldMask`, the wrappers, `Struct`, `Value`, `ListValue`, `NullValue`, `Empty`, and `Any` through the registry. The JSON reader and writer are the module's own: no new dependency.
- **`proto.Extra`**: what a schema says beyond `Registry` (whose `Field` and `Message` keep their shape): `EnumType`, `FieldExtra`, `extra()`, `enum_type(...).value(...)`, `Extra.add_enum`, `set_enum`, `set_json_name`, `require`, `set_default`, `field`, `enum_of`, `find_enum`; `default_value`, `json_name`, `key_of`, `text_of`. `encode_ex`, `decode_ex`, `encode_value_ex` and `decode_value_ex` take one.
- **proto2**, for the fields an `Extra` describes: `required` (a message without the field is an `Err`, decoding and encoding), closed enums (a number that is not a value stays in `unknown_fields`: the element of a repeated field, the whole entry of a map), declared defaults. Groups are a field kind of the registry: `proto.GROUP`, `Message.group_field`, `repeated_group`; an unknown group is kept as before.
- **`@[proto(...)]`**: `required`, `json = "name"`, `enum_type = "pkg.Enum"`, and `kind = "group"` for a message field; `proto.add_extra[T]` and `proto.add_enum_type[E]` read them.
- **`proto/reflect`**: registries and `Extra`s from serialized `FileDescriptorProto`s, proto2 and proto3: `extra_of(descs)` for a generated module, `add_file`, `add_extra`, `load`, `add_well_known`. Extensions are fields named `[pkg.name]`.
- **Conformance**: the official `conformance_test_runner` (protobuf v29.3, `--enforce_recommended`, no failure list) passes 2675 of 2675 binary and JSON tests for the proto3 and proto2 test messages against `examples/conformance/testee.ei` (`tests/runner.sh`); its requests and the accepted responses are recorded and replayed by `examples/conformance/tests/replay_test`. `tests/conformance.sh` also has protobuf-go's `protojson` read Eider's JSON and Eider read its JSON, on the 1555 valid inputs. Tests: `tests/protojson_test`, `tests/proto2_test`.

## 0.10.1

Additions, and one decoder fix (eider-lang#32). Nothing that built with 0.10.0 changes.

- **`@[derive(Schema)]`**: a record's registry from the record. `@[proto(name = "pkg.Message")]` on the type; `@[proto(tag = N)]` on a field, with `kind` (`sint32`, `sfixed32`, `enum`, `sint64`, `sfixed64`, `fixed32`, `fixed64`, `float`), `key` (a map's key type) and `unpacked`; a field without a `tag` has its position as its number. `proto.schema[T]()`, `proto.add_schema[T](inout reg)`, `proto.name_of[T]()`, `proto.marshal(reg, x)` and `proto.unmarshal[T](reg, bytes)`. Nested records, `Option`, `List`, `Map[String, V]`, `Box`, and oneofs (an `Option` of an enum that derives `Schema`, each variant with a `tag` and one field `value`). What cannot be a schema (no `name`, a number used twice, a `kind` that does not fit) traps when the schema is built. Test: `tests/derive_test`.
- **Conformance with the reference implementation**: `tests/conformance_test` runs 1970 inputs for the conformance suite's proto3 test message (`TestAllTypesProto3`), 1555 valid and 415 that must be refused, through the registry and through the generated record type. `tests/conformance.sh` has Google's protobuf for Go (1.35.2) generate them, decide each one and read back everything Eider writes: all equal. The official runner, JSON, text format and proto2 are not covered (README, "Conformance").
- **Fix**: field number 0 (or one past 2^29 - 1) inside an unknown group was accepted and kept; it is now an `Err`, as at the top level. Found by the conformance cases.
- **`proto/wkt`**: `google/protobuf/struct.proto` (`Struct`, `Value`, `ListValue`, `NullValue`), so files that import it generate.

## 0.10.0

For Eider 0.10: the version and the `eider` series move to 0.10 with the toolchain; no source changes.

## 0.9.0

For Eider 0.9: the version and the `eider` series move to 0.9 with the toolchain; no source changes. eider-lang's `scripts/version.sh bump` and `scripts/check-tools.sh` now know this repository.

## 0.8.1

For Eider 0.8.1: `std/serial` is now `std/serialization` and the attribute `@[serial(...)]` is `@[serialization(...)]` (#207; the old names are removed, no alias). Sources that name the module or the attribute are migrated; nothing else changes.

## 0.8.0

For Eider 0.8: the version and the `eider` series move to 0.8 with the toolchain; no source changes.

## 0.7.1

Recursive messages (eider-proto#1 follow-up; eider-lang#249). Generated modules for them need Eider 0.7.11 (`Serialize` and `Deserialize` for `Box[T]`); the library itself builds on 0.7.10.

- **`proto/gen`**: a message that contains itself by value (directly, through a oneof, or through other messages: `message Node { Node next = 1; }`) is generated instead of refused. The field that closes the cycle is `Option[Box[Node]]`, a oneof member `Box[Node]`; the other fields are as before (the DFS in declaration order picks the field, so the output is stable). Repeated fields and maps are unchanged. Test: `tests/recursive_test.ei` (generated `tests/recursive/tree.ei`): a chain, a tree, a oneof that holds a node, a cycle through two messages; the bytes parse with Google's protobuf for Python. `tests/cycle_test` now lists what is boxed.

## 0.7.0

First version (eider-lang#247): the proto3 wire format as a `std/serial` format with unknown fields kept (`proto`), a `.proto` parser (`proto/parser`), a generator of Eider types and registries (`proto/gen`, `proto/wkt`, `tools/protoc_eider.ei`). `proto/gen` exposes a `Resolver` for generators of service stubs (eider-rpc's `rpc/gen`) and generates `unknown_fields` with `@[serial(default)]` so JSON decoding does not need it. A message that contains itself by value (directly, through a oneof or through other messages) is refused with the cycle named (`tests/cycle_test`): Eider records cannot contain themselves and `std/serial` cannot yet derive `Box[T]` (eider-lang#249); repeated fields and maps are fine. `proto/descriptor` builds the serialized `FileDescriptorProto` of a parsed file, and the generated modules have `file_desc()` / `add_descs` for server reflection (identical to protoc's for the BuildKit control files: `tests/descriptors.sh`). Verified against Google's protobuf for Python on 498 messages of BuildKit's control, ops, policy, worker and status protos, both directions (`tests/golden*`).
