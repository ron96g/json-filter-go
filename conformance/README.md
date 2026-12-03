<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Conformance cases

Each file in [`cases/`](cases) is a JSON document `{"description": "…", "cases": [ … ]}`. The format is defined by
[`spec/schema/case-file.schema.json`](../spec/schema/case-file.schema.json) and enforced by the runner.

```json
{
  "id": "eq.int",
  "title": "optional explanation",
  "tags": ["evaluate", "eq", "numbers"],
  "filter": {"eq": {"field": "$.n", "value": 5}},
  "expect": {"build": {"ok": true}},
  "payloads": [
    {"name": "equal", "payload": {"n": 5}, "expect": {"match": true, "causeDescription": ""}},
    {"name": "decimal", "payload": {"n": 5.0}, "expect": {"match": false}}
  ]
}
```

| Key                       | Meaning                                                                                                 |
|---------------------------|---------------------------------------------------------------------------------------------------------|
| `id`                      | Unique id, `<area>.<topic>`. Request ids are `<id>` or `<id>#<payload name>`.                           |
| `filter`                  | Filter document as JSON. Sent as JSON text with key order and number spelling preserved.               |
| `filterText` + `format`   | Filter document as raw text (`json` or `yaml`). Use for YAML or malformed documents.                    |
| `construct`               | Build the filter through the programmatic API instead of parsing.                                       |
| `maxComplexity`           | Complexity limit passed to the parser.                                                                   |
| `expect`                  | Expectations for `build`, `serialize`, `validate`, `isValidFilter` (see the [protocol](../spec/protocol.md)). |
| `payloads[]`              | Payloads to evaluate: `payload` (JSON) or `payloadText` (raw); `expect` applies to the evaluation result. |
| `deviations[]`            | Accepted deviations of a named implementation: `{"impl", "sections", "expect", "reason"}`.               |
| `tags`, `title`, `notes`  | Documentation.                                                                                          |

## Semantics of `expect`

Expectations are a **deep subset** of the response: every key that is given must be present and equal; arrays must
have the same length. Scalars are compared strictly — `1`, `1.0` and `true` are three different values.

Every request is additionally compared with the **golden** response recorded from the reference implementation
(`golden/reference.json`). The golden comparison is exact, except for keys named `detail` (native error texts).

A deviation for implementation `X` replaces the expectations of the listed `sections` and skips the golden
comparison for those sections, when the runner is started with `--impl X`. Every deviation must state a reason.

## Adding a case

1. Write the case with the outcome you *expect* from reading the specification/code.
2. Run `./scripts/java-baseline.sh --no-golden -k <id>`.
3. If the reference disagrees, find out why; fix the case and record the finding in `docs/findings.md`.
4. Re-record the golden file: `./scripts/java-baseline.sh --record-golden` and commit both.

## Writing an adapter

See [spec/protocol.md](../spec/protocol.md). Run it with

```sh
python3 conformance/runner/run.py --impl <name> --adapter "<command>" [--report out.json] [-k filter] [--show]
```
