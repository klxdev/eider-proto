#!/bin/sh
# The official conformance runner against an Eider testee.
#
#   sh tests/runner.sh           run it (needs protobuf's conformance_test_runner: $CONFORMANCE_TEST_RUNNER, or on
#                                the PATH; else `skip`)
#   sh tests/runner.sh record    the same, and write tests/conformance/runner.txt
#
# conformance_test_runner is built from github.com/protocolbuffers/protobuf (cmake -Dprotobuf_BUILD_CONFORMANCE=ON,
# target conformance_test_runner; protobuf has no binary release of it). It pipes ConformanceRequest messages to
# examples/conformance/testee.ei, built here, and checks every response: the binary format and ProtoJSON of the
# proto3 and proto2 test messages, required and recommended cases (--enforce_recommended). The editions messages
# and the text format are answered `skipped`. A test that fails is listed and fails this script: there is no list of
# expected failures.
#
# tests/conformance/runner.txt is every request of such a run with the response the runner accepted;
# examples/conformance/tests/replay_test.ei replays it without the runner. This also checks that the file is still
# what the runner sends and the testee answers (the same version of the runner: the file's first line names it).
here=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$here" || exit 1
runner=${CONFORMANCE_TEST_RUNNER:-$(command -v conformance_test_runner 2>/dev/null)}
if [ -z "$runner" ] || [ ! -x "$runner" ]; then
  echo "skip conformance runner: conformance_test_runner is not installed (CONFORMANCE_TEST_RUNNER)"
  exit 0
fi
. scripts/env.sh
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
if ! ei build examples/conformance/testee.ei -o "$T/testee" > "$T/build.log" 2>&1; then
  echo "FAIL conformance runner: the testee does not build"; head -20 "$T/build.log"; exit 1
fi
# the runner starts the testee once for each of its suites: one recording per process, the largest is the binary and JSON suite
printf '#!/bin/sh\nexec "%s" record "%s/rec.$$"\n' "$T/testee" "$T" > "$T/testee.sh"
chmod +x "$T/testee.sh"
fail=0
(cd "$T" && "$runner" --enforce_recommended --output_dir "$T" "$T/testee.sh") > "$T/run.log" 2>&1 || fail=1
summary=$(grep 'CONFORMANCE SUITE' "$T/run.log" | head -1)
if [ $fail = 0 ]; then
  echo "ok   conformance runner: $summary"
else
  echo "FAIL conformance runner: $summary"; grep '^ERROR' "$T/run.log" | cut -c1-300 | head -20
  exit 1
fi
rec=$(ls -S "$T"/rec.* | head -1)
n=$(grep -c . "$rec")
if [ "$1" = record ]; then
  version=${CONFORMANCE_TEST_RUNNER_VERSION:-unknown version}
  {
    echo "# conformance_test_runner (protobuf $version) --enforce_recommended: every request it sent to examples/conformance/testee.ei and the"
    echo "# response it accepted ($n of $n tests passed), each as hex: <ConformanceRequest> <ConformanceResponse>. Written by tests/runner.sh record."
    cat "$rec"
  } > tests/conformance/runner.txt
  echo "recorded tests/conformance/runner.txt"
elif grep -v '^#' tests/conformance/runner.txt | cmp -s - "$rec"; then
  echo "ok   conformance runner: tests/conformance/runner.txt is what the runner sends and the testee answers"
else
  echo "FAIL conformance runner: tests/conformance/runner.txt differs (another version of the runner? sh tests/runner.sh record)"; fail=1
fi
exit $fail
