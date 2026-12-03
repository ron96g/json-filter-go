<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# json-smart oracle

`inputs.hex` holds the corpus (one hex-encoded input per line). `Oracle.java` parses every input with
`new JSONParser(JSONParser.MODE_PERMISSIVE).parse(s, JSONValue.defaultReader.DEFAULT_ORDERED)` (json-smart 2.5.1) and
prints a typed dump or the exception; `gen.go` (`go run gen.go`) turns that output into `../../corpus_test.go`.

```sh
LIB=../../../../adapters/java/build/install/json-filter-java-adapter/lib
javac -cp "$LIB/*" -d /tmp/oracle Oracle.java && java -cp "$LIB/*:/tmp/oracle" Oracle inputs.hex > expected.txt
go run gen.go   # see the file header for arguments
```
