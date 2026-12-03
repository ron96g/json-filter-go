#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
#
# Regenerates ../../corpus_data_test.go: builds the corpus (corpus.py), evaluates it with Jayway JsonPath 2.9.0
# (Oracle.java) and embeds the Java-observed results (gen_go.py).
#
#   gen.sh [build-dir]                       full regeneration
#   gen.sh --oracle <corpus> <out> [build]   only run the oracle on a corpus file (e.g. for ad-hoc fuzzing;
#                                            replay with JSONPATH_ORACLE_CORPUS/JSONPATH_ORACLE_RESULTS)
#
# Environment: JARS (directory with json-path-2.9.0.jar etc.), JAVA_HOME (JDK 21), FUZZ_N, FUZZ_SEED.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
lib="${JARS:-$here/../../../../adapters/java/build/install/json-filter-java-adapter/lib}"
java_home="${JAVA_HOME:-$HOME/.sdkman/candidates/java/21.0.13.1+2-tem}"
cp="$lib/json-path-2.9.0.jar:$lib/json-smart-2.5.1.jar:$lib/accessors-smart-2.5.1.jar:$lib/asm-9.6.jar:$lib/slf4j-api-2.0.12.jar"
unset JAVA_TOOL_OPTIONS

oracle() { # corpus out build
	mkdir -p "$3"
	"$java_home/bin/javac" -d "$3" -cp "$cp" "$here/Oracle.java"
	"$java_home/bin/java" -cp "$cp:$3" Oracle "$1" > "$2"
}

if [[ "${1:-}" == "--oracle" ]]; then
	oracle "$2" "$3" "${4:-$here/build}"
	exit 0
fi
build="${1:-$here/build}"
mkdir -p "$build"
CORPUS_OUT="$build/corpus.json" python3 "$here/corpus.py"
oracle "$build/corpus.json" "$build/results.json" "$build"
python3 "$here/gen_go.py" "$build/corpus.json" "$build/results.json"
