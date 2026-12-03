// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Compiles JSON-Filter filters into JSON Schemas (draft 2020-12).
//
//  * syntaxSchema(k)        – schema deciding whether a filter document is valid (static filter.schema.json plus a
//                             generated complexity bound k)
//  * compileFilter(filter)  – schema accepting exactly the payloads the filter matches, or throws Unsupported
//
// The translation follows spec/SPEC.md. Everything that cannot be expressed is rejected with Unsupported and a reason
// code; see docs/jsonschema-feasibility.md.

import fs from "node:fs";

export const FILTER_SCHEMA = JSON.parse(fs.readFileSync(new URL("../../spec/schema/filter.schema.json", import.meta.url), "utf8"));

export class Unsupported extends Error {
  constructor(reason, detail) {
    super(`${reason}${detail ? `: ${detail}` : ""}`);
    this.reason = reason;
  }
}

const LOGIC = "^(?:[aA][nN][dD]|[oO][rR])$";
const COMPARISON = "^(?:[eE][qQ]|[nN][eE]|[lL][tTeE]|[gG][tTeE]|[cC][tT]|[nN][cC][tT]|[rR][xX]|(?:[iIı]|[nN][iIı])[nN])$";

// ------------------------------------------------------------------------------------------------ typed filter values

/** A number of the filter document, carrying the Java type implied by its spelling. */
export class Num {
  constructor(source) {
    this.source = source.trim();
    const s = this.source.replace(/_/g, "");
    const neg = s.startsWith("-");
    const body = s.replace(/^[-+]/, "");
    if (/^0x[0-9a-f]+$/i.test(body) || /^0[0-7]+$/.test(body) || /^\d+$/.test(body)) {
      let v = /^0[0-7]+$/.test(body) ? BigInt("0o" + body.slice(1)) : BigInt(body);
      if (neg) v = -v;
      this.big = v;
      this.kind = v >= -(2n ** 31n) && v < 2n ** 31n ? "int32" : v >= -(2n ** 63n) && v < 2n ** 63n ? "int64" : "bigint";
      this.value = Number(v);
    } else {
      this.kind = "double";
      this.value = Number(s);
    }
  }

  exact() {
    if (!Number.isFinite(this.value)) throw new Unsupported("non-finite-number", this.source);
    if (this.kind !== "double" && (this.big > BigInt(Number.MAX_SAFE_INTEGER) || this.big < -BigInt(Number.MAX_SAFE_INTEGER))) {
      throw new Unsupported("validator-number-precision", this.source);
    }
    return this.value;
  }
}

/** Parses a JSON filter keeping the spelling of numbers. */
export function parseTypedJson(text) {
  return JSON.parse(text, (key, value, context) => (typeof value === "number" ? new Num(context.source) : value));
}

/** Converts a YAML document node into a typed tree. */
export function typedYaml(node) {
  if (node == null) return null;
  if (node.items !== undefined && node.constructor.name === "YAMLMap") {
    const result = {};
    for (const pair of node.items) result[String(pair.key?.value ?? pair.key)] = typedYaml(pair.value);
    return result;
  }
  if (node.items !== undefined) return node.items.map(typedYaml);
  if (typeof node.value === "number") return new Num(node.source);
  return node.value;
}

// ------------------------------------------------------------------------------------------------ syntax + complexity

const complexityCache = new Map();

/**
 * Schema bounding the complexity (number of operator nodes) of a filter by k.
 *
 *   E_c     an operator node whose complexity is exactly c
 *   S_{b,i} an array whose items from index i on have a total complexity of exactly b
 *
 * Every node has exactly one complexity, so at most one branch of each anyOf can match and validation does not
 * explore all compositions of the budget (an "at most" formulation is exponential for validators without
 * memoization). Children given as an object (the reference iterates its values) cannot be summed in JSON Schema;
 * such logic nodes are accepted for every c (over-approximation).
 */
export function complexitySchema(k) {
  if (complexityCache.has(k)) return complexityCache.get(k);
  const defs = {};
  const E = (c) => {
    const name = `E${c}`;
    if (!(name in defs)) {
      defs[name] = true; // placeholder against recursion
      const logicBody = {
        anyOf: [
          S(c - 1, 0),
          {type: "object"},
          ...(c === 1 ? [{type: ["string", "number", "boolean", "null"]}] : []),
        ],
      };
      defs[name] = {
        anyOf: [
          ...(c === 1 ? [{type: "object", patternProperties: {[COMPARISON]: true}, additionalProperties: false}] : []),
          {type: "object", patternProperties: {[LOGIC]: logicBody}, additionalProperties: false},
        ],
      };
    }
    return {$ref: `#/$defs/${name}`};
  };
  const S = (b, i) => {
    const name = `S${b}_${i}`;
    if (!(name in defs)) {
      defs[name] = true;
      const branches = b === 0 ? [{maxItems: i}] : [];
      for (let c = 1; c <= b; c++) {
        branches.push({allOf: [{minItems: i + 1}, {prefixItems: [...Array(i).fill(true), E(c)]}, S(b - c, i + 1)]});
      }
      // Guards first (allOf is evaluated in order): validators may apply $ref/applicators before type or maxItems,
      // which makes the search exponential.
      defs[name] = branches.length ? {allOf: [{type: "array"}, {maxItems: i + b}, {anyOf: branches}]} : false;
    }
    return {$ref: `#/$defs/${name}`};
  };
  const exact = [];
  for (let c = 1; c <= k; c++) exact.push(E(c));
  const schema = {$schema: "https://json-schema.org/draft/2020-12/schema", $defs: defs, anyOf: [{type: "null"}, ...exact]};
  complexityCache.set(k, schema);
  return schema;
}

// ------------------------------------------------------------------------------------------------ JSON paths

/** Tokenizes the supported subset of Jayway JsonPath. */
export function parsePath(field) {
  let p = field.replace(/\s+$/, "");
  if (!p.startsWith("$") && !p.startsWith("@")) p = "$." + p;
  const tokens = [];
  let i = 1;
  const name = () => {
    const m = /^[^.[\]()\s'"]+/.exec(p.slice(i));
    if (!m) throw new Unsupported("path-syntax", field);
    i += m[0].length;
    if (p[i] === "(") throw new Unsupported("path-function", field);
    return m[0];
  };
  while (i < p.length) {
    if (p.startsWith("..", i)) {
      i += 2;
      if (p[i] === "*") {
        i++;
        tokens.push({deepAll: true});
      } else if (p[i] === "[") {
        throw new Unsupported("path-deep-scan-bracket", field);
      } else {
        tokens.push({deep: name()});
      }
    } else if (p[i] === ".") {
      i++;
      if (p[i] === "*") {
        i++;
        tokens.push({wild: true});
      } else {
        tokens.push({prop: name()});
      }
    } else if (p[i] === "[") {
      const end = p.indexOf("]", i);
      const inner = end < 0 ? "" : p.slice(i + 1, end).trim();
      let m;
      if (inner === "*") tokens.push({wild: true});
      else if ((m = /^(\d+)$/.exec(inner))) tokens.push({index: Number(m[1])});
      else if ((m = /^'((?:[^'\\]|\\.)*)'$/.exec(inner)) || (m = /^"((?:[^"\\]|\\.)*)"$/.exec(inner))) tokens.push({prop: m[1].replace(/\\(.)/g, "$1")});
      else if (inner.startsWith("?")) throw new Unsupported("path-filter-expression", field);
      else if (inner.includes(":")) throw new Unsupported("path-slice", field);
      else if (inner.includes(",")) throw new Unsupported("path-union", field);
      else if (/^-\d+$/.test(inner)) throw new Unsupported("path-negative-index", field);
      else throw new Unsupported("path-syntax", field);
      i = end + 1;
    } else {
      throw new Unsupported("path-syntax", field);
    }
  }
  return tokens;
}

const isDefinite = (tokens) => tokens.every((t) => "prop" in t || "index" in t);

// ------------------------------------------------------------------------------------------------ value predicates

const SCALAR = {type: ["string", "number", "boolean"]};
const and = (...s) => ({allOf: s});

function eqSchema(v) {
  if (v instanceof Num) return v.kind === "double" ? {const: v.exact()} : {type: "integer", const: v.exact()};
  if (Array.isArray(v)) return false; // an array value never equals a single actual value
  return {const: v};
}

const anyOfOrFalse = (list) => (list.length ? {anyOf: list} : false);

/** Exactly one comparable actual value (arrays flattened one level), and it satisfies e. */
function one(e) {
  const hit = and(SCALAR, e);
  return {
    anyOf: [
      hit,
      {
        type: "array",
        allOf: [
          {contains: {anyOf: [SCALAR, {type: "array", contains: SCALAR}]}, minContains: 1, maxContains: 1},
          {not: {contains: {type: "array", contains: SCALAR, minContains: 2}}},
          {contains: {anyOf: [hit, {type: "array", contains: hit}]}},
        ],
      },
    ],
  };
}

/** Some comparable actual value of a definite path satisfies e. */
const anyDefinite = (e) => ({anyOf: [and(SCALAR, e), {type: "array", contains: {anyOf: [and(SCALAR, e), {type: "array", contains: and(SCALAR, e)}]}}]});
/** Some comparable value contributed by one result of an indefinite path satisfies e. */
const anyResult = (e) => ({anyOf: [and(SCALAR, e), {type: "array", contains: and(SCALAR, e)}]});

const INT32 = {minimum: -2147483648, maximum: 2147483647};

function orderSchema(op, v) {
  const bound = {LT: "exclusiveMaximum", LE: "maximum", GT: "exclusiveMinimum", GE: "minimum"}[op];
  if (typeof v === "string") return {type: "string", pattern: stringOrderPattern(op, v)};
  if (typeof v === "boolean") {
    const table = {LT: [false, {const: false}], LE: [{const: false}, {type: "boolean"}], GT: [{const: true}, false], GE: [{type: "boolean"}, {const: true}]};
    return table[op][v ? 1 : 0];
  }
  if (v instanceof Num) {
    const x = v.exact();
    if (v.kind === "int32") return {type: "integer", ...INT32, [bound]: x};
    if (v.kind === "int64") return {type: "integer", not: INT32, [bound]: x};
    if (v.kind === "double") return {type: "number", [bound]: x};
    throw new Unsupported("validator-number-precision", v.source);
  }
  return false; // arrays: TYPE_MISMATCH
}

// --- lexicographic order of strings by UTF-16 code units, as a regular expression (u-mode) ------------------------

const cp = (c) => `\\u{${c.toString(16)}}`;
const range = (a, b) => (a > b ? null : a === b ? cp(a) : `${cp(a)}-${cp(b)}`);
const cls = (ranges) => {
  const r = ranges.filter(Boolean);
  return r.length ? `[${r.join("")}]` : null;
};
const lit = (s) => [...s].map((c) => cp(c.codePointAt(0))).join("");
const pairCp = (h, l) => (h - 0xd800) * 0x400 + (l - 0xdc00) + 0x10000;

/** Code points c whose UTF-16 encoding is greater (dir=1) or less (dir=-1) than the code point x at the same position. */
function differingFirst(x, dir) {
  if (x <= 0xffff) {
    if (dir > 0) return cls([range(x + 1, 0xffff), x < 0xd800 ? range(0x10000, 0x10ffff) : null]);
    return cls([range(0, x - 1), x >= 0xe000 ? range(0x10000, 0x10ffff) : null]);
  }
  const h = 0xd800 + ((x - 0x10000) >> 10);
  const l = 0xdc00 + ((x - 0x10000) & 0x3ff);
  if (dir > 0) return cls([range(h + 1, 0xffff), range(pairCp(h + 1, 0xdc00), 0x10ffff), range(pairCp(h, l + 1), pairCp(h, 0xdfff))]);
  return cls([range(0, h - 1), range(0x10000, pairCp(h - 1, 0xdfff)), range(pairCp(h, 0xdc00), pairCp(h, l - 1))]);
}

function stringOrderPattern(op, w) {
  const chars = [...w];
  const dir = op === "GT" || op === "GE" ? 1 : -1;
  const alts = [];
  for (let k = 0; k < chars.length; k++) {
    const c = differingFirst(chars[k].codePointAt(0), dir);
    if (c) alts.push(lit(chars.slice(0, k).join("")) + c + "[\\s\\S]*");
  }
  if (dir > 0) alts.push(lit(w) + "[\\s\\S]+");
  else for (let k = 0; k < chars.length; k++) alts.push(lit(chars.slice(0, k).join("")));
  if (op === "GE" || op === "LE") alts.push(lit(w));
  return alts.length ? `^(?:${alts.join("|")})$` : "(?!)";
}

// --- Java regex -> ECMA-262 (u-mode), supported subset ---------------------------------------------------------------

const JS_SYNTAX = new Set([..."^$\\.*+?()[]{}|/"]);
const GENERAL_CATEGORY = /^(?:L[ultmo]?|M[nce]?|N[dlo]?|P[cdseifo]?|S[mcko]?|Z[slp]?|C[cfson]?)$/;

export function javaRegexToEcma(p) {
  let out = "";
  let i = 0;
  let inClass = false;
  const fail = (what) => {
    throw new Unsupported("regex-feature", what);
  };
  const esc = (c) => cp(c.codePointAt(0));
  while (i < p.length) {
    const c = p[i];
    if (c === "\\") {
      const n = p[i + 1];
      if (n === undefined) fail("trailing backslash");
      if ("dDwW".includes(n)) out += "\\" + n;
      else if (n === "s") out += inClass ? " \\t\\n\\x0B\\f\\r" : "[ \\t\\n\\x0B\\f\\r]";
      else if (n === "S") out += inClass ? fail("\\S in class") : "[^ \\t\\n\\x0B\\f\\r]";
      else if ("tnrf".includes(n)) out += "\\" + n;
      else if (n === "u" && /^[0-9a-fA-F]{4}$/.test(p.substr(i + 2, 4))) {
        out += "\\u" + p.substr(i + 2, 4);
        i += 4;
      } else if (n === "x" && /^[0-9a-fA-F]{2}$/.test(p.substr(i + 2, 2))) {
        out += "\\x" + p.substr(i + 2, 2);
        i += 2;
      } else if (/[1-9]/.test(n) && !inClass) out += "\\" + n;
      else if (n === "k" && p[i + 2] === "<" && !inClass) {
        const end = p.indexOf(">", i);
        out += p.slice(i, end + 1);
        i = end - 1;
      } else if ((n === "p" || n === "P") && p[i + 2] === "{") {
        const end = p.indexOf("}", i);
        const name = p.slice(i + 3, end);
        if (!GENERAL_CATEGORY.test(name)) fail(`\\${n}{${name}}`);
        out += `\\${n}{${name}}`;
        i = end - 1;
      } else if (n === "Q") {
        const end = p.indexOf("\\E", i + 2);
        const quoted = p.slice(i + 2, end < 0 ? p.length : end);
        out += [...quoted].map(esc).join("");
        i = (end < 0 ? p.length : end + 2) - 2;
      } else if (/[a-zA-Z0-9]/.test(n)) fail(`\\${n}`);
      else out += esc(n);
      i += 2;
      continue;
    }
    if (inClass) {
      if (c === "[") fail("nested character class");
      if (c === "&" && p[i + 1] === "&") fail("class intersection");
      if (c === "]") inClass = false;
      out += c === "-" || c === "^" || c === "]" ? c : JS_SYNTAX.has(c) ? esc(c) : c;
      i++;
      continue;
    }
    if (c === "[") {
      inClass = true;
      out += "[";
      i++;
      if (p[i] === "^") {
        out += "^";
        i++;
      }
      if (p[i] === "]") {
        out += "\\]";
        i++;
      }
      continue;
    }
    if (c === "(" && p[i + 1] === "?") {
      const rest = p.slice(i + 2);
      const m = /^(?::|=|!|<=|<!|<[a-zA-Z][a-zA-Z0-9]*>)/.exec(rest);
      if (!m) fail(`(?${rest[0] ?? ""}`);
      out += "(?" + m[0];
      i += 2 + m[0].length;
      continue;
    }
    if ("*+?}".includes(c)) {
      out += c;
      i++;
      if (p[i] === "+") fail("possessive quantifier");
      continue;
    }
    if (c === ".") out += "[^\\n\\r\\u0085\\u2028\\u2029]";
    else if (c === "$" && i !== p.length - 1) fail("$ before the end of the pattern");
    else if (c === "]") out += esc(c);
    else out += c;
    i++;
  }
  if (inClass) fail("unterminated class");
  return out;
}

// ------------------------------------------------------------------------------------------------ filters

const LOGIC_NAMES = new Set(["AND", "OR"]);
const COMPARISON_NAMES = new Set(["EQ", "NE", "RX", "LT", "LE", "GT", "GE", "IN", "NIN", "CT", "NCT"]);

/** Compiles a typed filter tree into a payload schema. */
export function compileFilter(filter) {
  const defs = {};
  let counter = 0;
  const def = (build) => {
    const name = `d${counter++}`;
    defs[name] = true;
    defs[name] = build({$ref: `#/$defs/${name}`});
    return {$ref: `#/$defs/${name}`};
  };

  /** Value at a definite path exists and satisfies s. */
  const sat = (tokens, s) => {
    if (!tokens.length) return s;
    const [t, ...rest] = tokens;
    if ("prop" in t) return {type: "object", required: [t.prop], properties: {[t.prop]: sat(rest, s)}};
    return {type: "array", minItems: t.index + 1, prefixItems: [...Array(t.index).fill(true), sat(rest, s)]};
  };

  /** Some result of an indefinite path satisfies s. */
  const exists = (tokens, s) => {
    if (!tokens.length) return s;
    const [t, ...rest] = tokens;
    const next = exists(rest, s);
    if ("prop" in t) return {type: "object", required: [t.prop], properties: {[t.prop]: next}};
    if ("index" in t) return {type: "array", minItems: t.index + 1, prefixItems: [...Array(t.index).fill(true), next]};
    const someChild = (x) => ({anyOf: [{type: "array", contains: x}, {type: "object", not: {additionalProperties: {not: x}}}]});
    if (t.wild) return someChild(next);
    if (t.deep !== undefined) {
      return def((self) => ({anyOf: [{type: "object", required: [t.deep], properties: {[t.deep]: next}}, someChild(self)]}));
    }
    return def((self) => someChild({anyOf: [next, self]})); // deepAll
  };

  const compile = (node) => {
    const key = Object.keys(node)[0];
    const name = key.toUpperCase();
    const body = node[key];
    if (LOGIC_NAMES.has(name)) {
      const kids = Array.isArray(body) ? body : body !== null && typeof body === "object" ? Object.values(body) : [];
      const schemas = kids.map(compile);
      if (name === "AND") return schemas.length ? {allOf: schemas} : true;
      return schemas.length ? {anyOf: schemas} : false;
    }
    if (!COMPARISON_NAMES.has(name)) throw new Error(`not an operator: ${key}`);
    const tokens = parsePath(body.field);
    const v = body.value;
    const definite = isDefinite(tokens);
    if (name === "CT" || name === "NCT") {
      const hit = eqSchema(v);
      const s = definite ? sat(tokens, name === "CT" ? anyDefinite(hit) : {not: anyDefinite(hit)}) : exists(tokens, anyResult(hit));
      return !definite && name === "NCT" ? {not: s} : s;
    }
    if (!definite) throw new Unsupported("single-value-on-indefinite-path", body.field);
    let e;
    switch (name) {
      case "EQ": e = eqSchema(v); break;
      case "NE": e = {not: eqSchema(v)}; break;
      case "IN": e = anyOfOrFalse(v.map(eqSchema)); break;
      case "NIN": e = {not: anyOfOrFalse(v.map(eqSchema))}; break;
      case "RX": e = {type: "string", pattern: `^(?:${javaRegexToEcma(v)})$`}; break;
      default: e = orderSchema(name, v);
    }
    return sat(tokens, one(e));
  };

  const main = compile(filter);
  return {$schema: "https://json-schema.org/draft/2020-12/schema", $defs: defs, allOf: [main]};
}
