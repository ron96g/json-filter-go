<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Can JSON-Filter be expressed with JSON Schema?

**Short answer: partially.** JSON Schema (draft 2020-12) can describe the *syntax* of filter documents well and can
express the *evaluation* of a large, practically relevant subset of filters. It **cannot** express the reference
semantics completely: several behaviors are provably impossible in JSON Schema (proofs below), and some are outside
its scope. JSON Schema is therefore not a language-agnostic drop-in replacement for JSON-Filter, but a useful
interoperability format for the expressible subset and for editor/tooling support.

Reproduce: `./scripts/jsonschema-feasibility.sh` (runs in CI and fails if the outcome changes in any way).

## Approach

Two questions were tested separately with the conformance suite (profile `match`: only *is the filter valid?* and
*does it match?* are compared, because JSON Schema has no notion of cause descriptions or error codes):

1. **Syntax.** [`spec/schema/filter.schema.json`](../spec/schema/filter.schema.json) describes valid filter documents.
   The complexity limit is added as a generated schema (see [complexity](#the-complexity-limit-is-expressible)).
   `build.ok` := the document validates.
2. **Semantics.** [`adapters/jsonschema/translate.mjs`](../adapters/jsonschema/translate.mjs) compiles a filter into a
   payload schema that accepts exactly the payloads the filter matches. `evaluate.match` := the payload validates.
   Filters using features without (implemented) translation are reported `unsupported`, never guessed.

Validator: Ajv 8 (`Ajv2020`). Filter documents are parsed with standard parsers (`JSON.parse`, `yaml` in YAML 1.1
mode); payloads with `JSON.parse`.

## Result

387 requests (245 cases):

| Outcome | Requests | Share | Meaning |
|---|---:|---:|---|
| pass | 284 | 73.4 % | same validity and match result as the reference |
| fail — P2 number identity | 12 | 3.1 % | impossible, see P2 |
| fail — P5 document parsing | 8 | 2.1 % | outside JSON Schema, see P5 |
| fail — P4 regex dialect | 7 | 1.8 % | impossible, see P4 |
| fail — P1 member order | 1 | 0.3 % | impossible, see P1 |
| unsupported — not implemented | 33 | 8.5 % | expressible, translator does not cover it (JsonPath filters, unions, slices, Java regex classes, `length()`/`max()`) |
| unsupported — programmatic API | 28 | 7.2 % | building operators in code has no schema counterpart |
| unsupported — P3 counting over object members | 5 | 1.3 % | impossible, see P3 |
| unsupported — validator limitation | 4 | 1.0 % | expressible, but Ajv compares numbers as IEEE doubles |
| unsupported — P6 position from the end | 2 | 0.5 % | impossible, see P6 |
| unsupported — P7 arithmetic aggregate | 2 | 0.5 % | impossible, see P7 |
| unsupported — P8 cross-instance comparison | 1 | 0.3 % | impossible, see P8 |

Per question:

* **Syntax:** for 348 of the 359 parse decisions (96.9 %) the schema agrees with the reference. Of the 11
  disagreements, 3 stem from the parser (P5); 8 are impossible to fix within JSON Schema (P1, P4).
* **Semantics:** 210 of the 304 evaluations (69.1 %; 74.5 % of the 282 parsed filters) are compiled and agree with
  the reference; every compiled filter that disagrees does so for a proven reason (P2, P5). No compiled filter
  disagrees because of a translation error.

The exact per-request classification is [docs/proofs/jsonschema-expected.json](proofs/jsonschema-expected.json).

## What works

* All 13 operators, `and`/`or` (including the empty-operator quirks), the first-key-only and object-children quirks
  of logic operators (structurally), case-insensitive operator names incl. `ı`.
* Definite paths (`$.a.b`, `$['a']`, `$[0]`, implicit `$.`): existence via `required`/`prefixItems`, so a missing field
  fails every operator, as in the reference (`ne`, `nin`, `nct` included).
* The **single-value rule** (exactly one comparable value, arrays flattened one level) via
  `contains` + `minContains`/`maxContains`.
* `ct`/`nct` on wildcards and **deep scans** via recursive `$defs` (`not: {additionalProperties: {not: X}}` = "some
  member satisfies X").
* **Typed ordering**: int32 vs int64 vs double by value ranges; booleans; **string order by UTF-16 code units**
  compiled into a regular expression (the set of strings greater than a fixed string is regular).
* Java regexes of a common subset translated to ECMA-262 (`.` excluding `\u0085`, ASCII `\s`, `\Q…\E`, look-around,
  back references, Unicode general categories).

### The complexity limit is expressible

"At most 42 operator nodes in the whole tree" is a global count, yet it is expressible: with `E_c` = "node of
complexity exactly c" and `S_{b,i}` = "array items from index i on have total complexity exactly b",

```
E_c     = comparison (c = 1)  |  logic whose children satisfy S_{c-1,0}
S_{b,i} = (b = 0 ∧ maxItems i)  |  ∨_{c=1..b} (item i satisfies E_c ∧ S_{b-c,i+1})
valid   = null | ∨_{c=1..42} E_c
```

All 14 complexity cases pass. The price: the generated schema is **1.8 MB with 945 definitions**
(`O(k³)`), and children given as an *object* (a reference quirk) cannot be summed (over-approximated).

### Validator dependence (finding)

The same, standard schema validated in under 0.1 s per document with Ajv's `Ajv2020` class once evaluation tracking
for `unevaluated*` was disabled, but took **seconds to minutes (exponential)** with the class defaults, and Ajv's core
class with `next: true` silently ignored `prefixItems` (wrong results). Portability of complex schemas across
validators is therefore not a given — another argument against JSON Schema as the normative execution format.

## Proofs of impossibility

All proofs use the JSON Schema 2020-12 data model and keyword semantics (Core §4.2, Validation §6, Core §10).

**P1 — member order.** JSON Schema instances are JSON values where an object is *"an unordered set of properties"*
(Core §4.2.1) and two objects are equal iff they have the same members (Core §4.2.2). Hence
`{"eq": E, "foo": 1}` and `{"foo": 1, "eq": E}` are the same instance and every schema gives both the same result.
The reference accepts the first and rejects the second (`structure.first-key-wins`, `structure.first-key-unknown`). ∎

**P2 — number identity.** Numbers are compared by mathematical value (Core §4.2.2); `integer` is any number with zero
fractional part (Core §4.2.1). Thus `1` and `1.0`, `0.0` and `-0.0`, `3.14159265358979` and
`3.141592653589790000000` are the same instance. The reference distinguishes them by their spelling (int vs. double,
IEEE signed zero, json-smart's 18-character rule) (`eq.int#decimal`, `numbers.negative-zero-equality`,
`numbers.decimal-literal-length`). ∎

**P3 — counting over object members.** Claim: no schema decides "exactly one value found by `$..type`". Every
keyword that inspects object members either names concrete keys (`properties`, `required`, `dependent*`), classifies
keys by finitely many regexes (`patternProperties`, `propertyNames`), applies one subschema to *all* remaining
members (`additionalProperties`, `unevaluatedProperties`), or counts *all* members (`min/maxProperties`). A schema
has finitely many subschemas, so a member value is characterised by the finite vector of subschema results, and a
key by its finite pattern class. By the pigeonhole principle there are three keys `k1, k2, k3` not named in the schema
with equal pattern class. Let `X = {"type": "A"}`, `Y = {}`. The instances `{k1: X, k2: Y, k3: Y}` and
`{k1: X, k2: X, k3: Y}` have the same member count and the same *set* of (key class, value vector) pairs, so every
keyword above yields the same result on both (by induction over the schema). The reference finds one value in the
first (match for `eq "A"`) and two in the second (`NO_SINGLE_VALUE`). ∎

**P4 — Java regex syntax.** The validity of an `rx` value is decided by `java.util.regex`. In JSON Schema the only
regex-aware assertions are `pattern` and `format: "regex"`, both defined by ECMA-262 (Validation §6.3.3, §7.3.8).
`format: "regex"` accepts ECMA syntax, which differs from Java (rejects `(?i)…`, `a*+`, `(?>…)`, `(?x)`; accepts
patterns Java rejects). Checking Java syntax with `pattern` instead would require recognizing balanced
parentheses of arbitrary depth (groups nest), i.e. the Dyck language, which is not regular; ECMA-262 regexes add
backreferences and look-around but no recursion, and cannot recognize it. ∎

**P5 — document parsing.** JSON Schema validates *instances* of the JSON data model; how text becomes an instance is
out of scope. The reference accepts non-standard text (json-smart: single quotes, unquoted keys, trailing commas or
content, leading zeros; Jackson: trailing content) and rejects YAML `.inf`/`.nan`. No schema can change what a parser
does with the text. ∎

**P6 — position from the end** (`[-1]`, `[-2:]`). Array keywords address positions from the start (`prefixItems`,
finitely many), apply one subschema to all further items (`items`) or count items (`contains`, `min/maxContains`,
`min/maxItems`). Take n larger than every `prefixItems` length in the schema and the arrays
`[Y,…,Y,X]` and `[Y,…,X,Y]` (length n+2): they agree on all prefix positions, length and the multiset of item vectors,
so every schema gives the same result; their last elements differ. ∎

**P7 — arithmetic aggregates** (`sum()`). Same construction: choose numbers `a ≠ b` with identical results for the
finitely many numeric subschemas (`const`/`enum` exclude finitely many values, ranges and `multipleOf` leave infinitely
many candidates), put them beyond the prefix: `[…, a, c]` vs `[…, b, c]` are indistinguishable, their sums differ. ∎

**P8 — cross-instance comparison** (`@.price == $.store.bicycle.price`). Every assertion keyword compares an instance
location with a constant taken from the schema; no keyword compares two locations of the instance (`$data` is an Ajv
extension, not standard). Payloads `{p: 1, q: 1}` vs `{p: 1, q: 2}` must be distinguished for all values of `p`,
requiring infinitely many constants. ∎

## Conclusion and recommendation

* JSON Schema **cannot** replace JSON-Filter as the normative, language-agnostic definition: equality and ordering
  of numbers (P2), member order (P1), single-value counting over objects (P3), and several JsonPath features
  (P6–P8) are inexpressible, regardless of tooling.
* The **conformance suite** remains the language-agnostic definition of the behavior; implementations (Java, Go)
  execute it.
* Worth keeping:
  * [`filter.schema.json`](../spec/schema/filter.schema.json) for editor completion and early validation of filter
    files (agreement 96.9 % on the suite; the differences are documented).
  * Optionally, *compile-to-JSON-Schema* as an export for consumers that only have a JSON Schema validator, restricted
    to the expressible subset and with the documented differences.
