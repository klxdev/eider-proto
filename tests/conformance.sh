#!/bin/sh
# The wire format against the reference implementation on the conformance suite's proto3 test message.
#
#   sh tests/conformance.sh           check (needs `go` and google.golang.org/protobuf v1.35.2 in its module cache
#                                     or on the network; else `skip`)
#   sh tests/conformance.sh record    the same, and write tests/conformance/proto3.txt
#
# tests/conformance/go is the oracle: Google's protobuf for Go. It generates the cases (categories of the official
# runner's binary cases, see gen.go), says for each whether the input is valid, and reads every re-encoding Eider
# writes (through the registry alone, and through the generated record type): each must parse to a message equal to
# its own parse of the input, unknown fields included. tests/conformance/proto3.txt is that file as last recorded;
# tests/conformance_test.ei holds Eider to it without Go. This also checks that the recorded file is still what the
# oracle generates and Eider writes, and that tests/conformance/protos/.../test_messages_proto3.proto is the oracle's
# printing of the descriptor (tests/conformance/test_messages_proto3.desc.hex, from protobuf-go's
# internal/testprotos/conformance/test_messages_proto3.pb.go with `oracle extract`).
#
# ProtoJSON (proto/protojson) is checked on the same valid inputs, live: protobuf-go's protojson must read the JSON
# Eider writes for each as the input's message (without its unknown fields), and Eider must read protobuf-go's JSON as
# that message too. A message protobuf-go has no JSON for must have none here.
#
# The official runner (conformance_test_runner, C++) is tests/runner.sh.
here=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$here" || exit 1
C=tests/conformance
MSG=protobuf_test_messages.proto3.TestAllTypesProto3
if ! command -v go >/dev/null 2>&1; then
  echo "skip conformance (reference implementation): go is not installed"
  exit 0
fi
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
if ! (cd $C/go && go build -o "$T/oracle" .) > "$T/go.log" 2>&1; then
  echo "skip conformance (reference implementation): go build of $C/go failed ($(head -1 "$T/go.log"))"
  exit 0
fi
. scripts/env.sh
fail=0
"$T/oracle" print $C/test_messages_proto3.desc.hex > "$T/t3.proto" || exit 1
if cmp -s "$T/t3.proto" $C/protos/google/protobuf/test_messages_proto3.proto; then
  echo "ok   conformance: test_messages_proto3.proto is the descriptor's"
else
  echo "FAIL conformance: test_messages_proto3.proto is not what the oracle prints from the descriptor"; fail=1
fi
"$T/oracle" gen $C/test_messages_proto3.desc.hex $MSG > "$T/cases" || { echo "FAIL conformance: oracle gen"; exit 1; }
ei run tests/conformance_test.ei emit "$T/cases" > "$T/out" 2> "$T/err" || { echo "FAIL conformance: eider"; head -5 "$T/err"; exit 1; }
if [ -s "$T/err" ]; then echo "FAIL conformance: Eider and the reference disagree"; head -20 "$T/err"; fail=1; fi
if out=$("$T/oracle" check $C/test_messages_proto3.desc.hex $MSG "$T/out" 2>&1); then echo "ok   conformance: $out"; else echo "FAIL conformance:"; echo "$out" | head -20; fail=1; fi
# ProtoJSON, both ways, for the valid inputs: the reference reads Eider's JSON, Eider reads the reference's (not recorded)
"$T/oracle" json $C/test_messages_proto3.desc.hex $MSG "$T/out" > "$T/json" || { echo "FAIL conformance: oracle json"; exit 1; }
ei run tests/conformance_test.ei json "$T/json" > "$T/jsonout" 2> "$T/jsonerr" || { echo "FAIL conformance: eider (json)"; head -5 "$T/jsonerr"; exit 1; }
if out=$("$T/oracle" jsoncheck $C/test_messages_proto3.desc.hex $MSG "$T/jsonout" 2>&1); then echo "ok   conformance: $out"; else echo "FAIL conformance (JSON):"; echo "$out" | cut -c1-600 | head -30; fail=1; fi
if [ "$1" = record ] && [ $fail = 0 ]; then
  cp "$T/out" $C/proto3.txt
  echo "recorded $C/proto3.txt"
elif cmp -s "$T/out" $C/proto3.txt; then
  echo "ok   conformance: tests/conformance/proto3.txt is what the oracle generates and Eider writes"
else
  echo "FAIL conformance: tests/conformance/proto3.txt differs (sh tests/conformance.sh record)"; fail=1
fi
exit $fail
