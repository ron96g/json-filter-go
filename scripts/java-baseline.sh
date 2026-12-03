#!/usr/bin/env sh
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
#
# Builds the Java reference adapter, runs the conformance suite against it with
# JaCoCo attached and renders the coverage report of the upstream classes.
# Extra arguments are passed to the runner (e.g. --record-golden).
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/build/java"
TOOLS="$ROOT/adapters/java/build/conformance-tools"
mkdir -p "$OUT"
(cd "$ROOT/adapters/java" && ./gradlew --quiet conformanceTools test)
JAVA=$(cat "$TOOLS/java-launcher.txt")

status=0
JACOCO_DESTFILE="$OUT/conformance.exec" python3 "$ROOT/conformance/runner/run.py" \
  --impl java --adapter "$ROOT/scripts/java-adapter.sh" --report "$OUT/conformance-report.json" "$@" || status=$?

# Coverage of the agnostic suite alone, and merged with the Java binding tests.
"$JAVA" -jar "$TOOLS/jacococli.jar" report "$OUT/conformance.exec" \
  --classfiles "$(cat "$TOOLS/upstream-classes.txt")" --sourcefiles "$(cat "$TOOLS/upstream-sources.txt")" \
  --xml "$OUT/coverage-suite.xml" --html "$OUT/coverage-suite-html" --name "suite only" >/dev/null
"$JAVA" -jar "$TOOLS/jacococli.jar" merge "$OUT/conformance.exec" $(ls "$ROOT/adapters/java/build/jacoco/test.exec" 2>/dev/null || true) \
  --destfile "$OUT/merged.exec" >/dev/null
"$JAVA" -jar "$TOOLS/jacococli.jar" report "$OUT/merged.exec" \
  --classfiles "$(cat "$TOOLS/upstream-classes.txt")" --sourcefiles "$(cat "$TOOLS/upstream-sources.txt")" \
  --xml "$OUT/coverage-merged.xml" --html "$OUT/coverage-merged-html" --name "suite + binding tests" >/dev/null

echo
echo "== coverage: conformance suite only"
python3 "$ROOT/scripts/jacoco_summary.py" "$OUT/coverage-suite.xml" "$(cat "$TOOLS/upstream-sources.txt")"
echo
echo "== coverage: conformance suite + Java binding tests (missed items must equal docs/proofs/java-unreachable.json)"
python3 "$ROOT/scripts/jacoco_summary.py" "$OUT/coverage-merged.xml" "$(cat "$TOOLS/upstream-sources.txt")" \
  --unreachable "$ROOT/docs/proofs/java-unreachable.json" || status=1
exit $status
