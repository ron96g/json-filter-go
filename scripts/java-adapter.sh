#!/usr/bin/env sh
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
#
# Starts the Java reference adapter (JSON lines on stdin/stdout).
# Set JACOCO_DESTFILE to record coverage of the upstream classes with the JaCoCo agent.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIR="$ROOT/adapters/java"
TOOLS="$DIR/build/conformance-tools"
JAVA=$(cat "$TOOLS/java-launcher.txt")
CP="$DIR/build/install/json-filter-java-adapter/lib/*:$(cat "$TOOLS/upstream-classes.txt")"
COMMIT=$(git -C "$ROOT/upstream/JSON-Filter" rev-parse HEAD)
if [ -n "${JACOCO_DESTFILE:-}" ]; then
  exec "$JAVA" "-javaagent:$TOOLS/jacocoagent.jar=destfile=$JACOCO_DESTFILE,append=false,includes=de.telekom.jsonfilter.*,excludes=de.telekom.jsonfilter.conformance.*" \
    -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dconformance.upstreamCommit="$COMMIT" \
    -cp "$CP" de.telekom.jsonfilter.conformance.Adapter
fi
exec "$JAVA" -Duser.language=en -Duser.country=US -Dfile.encoding=UTF-8 -Dconformance.upstreamCommit="$COMMIT" \
  -cp "$CP" de.telekom.jsonfilter.conformance.Adapter
