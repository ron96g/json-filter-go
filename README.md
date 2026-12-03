<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: CC0-1.0
-->

# json-filter-go

Port of [telekom/JSON-Filter](https://github.com/telekom/JSON-Filter) (Java) to Go. The port is checked against a
**language-agnostic conformance suite** that was itself proven against the Java implementation.

The work happens in three phases, each delivered through its own issue and pull request:

| Phase | Goal                                                                                  | Status                          |
|-------|---------------------------------------------------------------------------------------|---------------------------------|
| 1     | Agnostic conformance suite, confirmed against Java, 100 % coverage of reachable code  | see [Java baseline](docs/proofs/java-coverage.md) |
| 2     | Can the filter language be expressed as JSON Schema? Run the suite against it          | partially — see [JSON Schema feasibility](docs/jsonschema-feasibility.md) |
| 3     | Go implementation, verified by the same suite                                          | done — see [Go proof](docs/proofs/go-coverage.md) |

## Using the Go library

```go
import jsonfilter "github.com/ron96g/json-filter-go"

filter, err := jsonfilter.ParseYAML([]byte(`
and:
  - eq: {field: $.processing.state, value: IN_PROGRESS}
  - ge: {field: $.total.amount, value: 100000}
`))                                    // or jsonfilter.Parse for JSON, WithMaxComplexity(n) to change the limit
result := filter.Evaluate(payload)     // result.Match, result.CauseDescription, result.ChildOperators, result.Err
jsonfilter.Serialize(filter)           // canonical JSON form
filter.Validate()                      // ValidationResult
jsonfilter.IsValidFilter(document)     // like Validator.isValidFilterOperator
```

Operators can also be built in code with `NewComparison`/`NewLogic`. Results, error messages and all quirks follow
the Java implementation; the few deliberate differences are listed in [docs/deviations.md](docs/deviations.md).
The operators are described in [spec/SPEC.md](spec/SPEC.md).

## How the proof works

1. **Spec claims.** Every case in [`conformance/cases`](conformance/cases) states the expected outcome
   (`expect`). Expectations were written *before* running the reference; every disagreement was investigated and is
   recorded in [docs/findings.md](docs/findings.md).
2. **Oracle confirmation.** The runner executes all cases against the unmodified Java sources pinned at
   `upstream/JSON-Filter` (`ff38a57`). All claims must hold.
3. **Golden record.** The full normalized output of the reference is stored in
   [`conformance/golden/reference.json`](conformance/golden/reference.json), bound to the suite by a SHA-256 hash.
   Any other implementation must reproduce it exactly (except non-normative native error texts), or carry an
   explicit, reasoned deviation in the case.
4. **Coverage.** JaCoCo (Java) and `go build -cover` (Go) measure the upstream classes while the suite runs. Everything the suite does not reach is
   either Java-only API surface (covered by [binding tests](adapters/java/src/test/java)) or listed in
   [docs/proofs/java-unreachable.json](docs/proofs/java-unreachable.json) with a proof. CI fails if the set of missed
   items differs from that list. The same rule applies to the Go port
   ([docs/proofs/go-unreachable.json](docs/proofs/go-unreachable.json)).
5. **Libraries.** The Java libraries whose behavior JSON-Filter exposes (Jayway JsonPath, json-smart,
   `java.util.regex`, Jackson/SnakeYAML) were ported with oracle corpora recorded from the originals.
6. **Differential testing.** 100 000 random requests produced identical results in Java and Go.

See [spec/SPEC.md](spec/SPEC.md) for the resulting behavior specification and [spec/protocol.md](spec/protocol.md)
for the adapter protocol.

## Layout

```
spec/                    behavior specification, adapter protocol, JSON Schemas of the suite formats
conformance/cases/       the agnostic test cases (JSON)
conformance/golden/      recorded responses of the reference implementation
conformance/runner/      runner (Python standard library only) and its self-tests
adapters/java/           adapter for the Java reference (+ binding tests)
adapters/jsonschema/     JSON Schema experiment: filter-to-schema compiler + adapter (Node.js)
*.go                     the Go port (package jsonfilter)
internal/                ports of the Java libraries' behavior (jsonpath, jsonsmart, javaregex, filterdoc, value)
cmd/jsonfilter-conformance/  conformance adapter of the Go port
upstream/JSON-Filter/    git submodule: the reference implementation, pinned
scripts/                 entry points (java-baseline.sh, …)
docs/                    proofs, findings, architecture decision records
```

## Running

Requirements: Python ≥ 3.9, JDK 21 (Gradle finds or provisions it via toolchains), Go ≥ 1.26, git.

```sh
git submodule update --init
python3 -m unittest discover -s conformance/runner -p 'test_*.py'   # runner self-tests
./scripts/java-baseline.sh                                         # suite + coverage against Java
./scripts/jsonschema-feasibility.sh                                # suite against the JSON Schema experiment (Node.js ≥ 22)
go test -race ./...                                                # Go unit, oracle and binding tests
./scripts/go-conformance.sh                                        # suite + coverage proof against Go
python3 scripts/differential.py --reference scripts/java-adapter.sh \
  --candidate build/go/jsonfilter-conformance -n 5000              # random differential test Java vs. Go
```

Any implementation can be checked by providing an adapter (see [spec/protocol.md](spec/protocol.md)):

```sh
python3 conformance/runner/run.py --impl <name> --adapter "<command starting the adapter>"
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). This project follows the
[Contributor Covenant](CODE_OF_CONDUCT.md) code of conduct.

## Licensing

This project follows the [REUSE standard](https://reuse.software/). Code is licensed under Apache-2.0 (it is a
derivative of telekom/JSON-Filter, see [NOTICE](NOTICE)), see [LICENSES](LICENSES) and [REUSE.toml](REUSE.toml).
