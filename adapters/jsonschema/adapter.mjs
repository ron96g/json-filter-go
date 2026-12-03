// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Conformance adapter for the JSON Schema feasibility experiment (spec/protocol.md).
//
//  build    – the filter document is valid iff it validates against spec/schema/filter.schema.json and the generated
//             complexity schema
//  evaluate – the filter is compiled into a payload schema (translate.mjs); match iff the payload validates
//
// Only build.ok and evaluate.match are produced (runner profile "match"). Requests that cannot be expressed are
// answered with {"evaluate": {"unsupported": reason}}; programmatic construction has no schema counterpart.

import readline from "node:readline";
import Ajv2020 from "ajv/dist/2020.js";
import addFormats from "ajv-formats";
import YAML from "yaml";
import {FILTER_SCHEMA, Unsupported, compileFilter, complexitySchema, parseTypedJson, typedYaml} from "./translate.mjs";

// Ajv2020 always tracks evaluated properties/items to support unevaluated*, which disables short-circuiting of
// anyOf and makes the generated complexity schema exponential to validate. None of our schemas use unevaluated*
// (asserted below), so the tracking is switched off. See docs/jsonschema-feasibility.md ("validator dependence").
const ajv = new Ajv2020.default({strict: false, allErrors: false, validateFormats: true, inlineRefs: false});
ajv.opts.unevaluated = false;
addFormats.default(ajv, ["regex"]);
const compile = (schema) => {
  if (/"unevaluated(Properties|Items)"/.test(JSON.stringify(schema))) throw new Error("unevaluated* is not supported");
  return ajv.compile(schema);
};
const syntax = compile(FILTER_SCHEMA);
const complexity = new Map();

const yamlOptions = {
  version: "1.1",
  // Jackson keeps timestamps as strings
  customTags: (tags) => tags.filter((t) => t.tag !== "tag:yaml.org,2002:timestamp"),
};

function parseFilter(filter) {
  if (filter.format === "yaml") {
    const doc = YAML.parseDocument(filter.text, yamlOptions);
    if (doc.errors.length) throw new Error(doc.errors[0].message);
    return {plain: doc.toJS(), typed: typedYaml(doc.contents)};
  }
  return {plain: JSON.parse(filter.text), typed: parseTypedJson(filter.text)};
}

function handle(req) {
  if (req.hello) {
    return {
      id: req.id,
      implementation: {name: "JSON Schema (filter compiled to draft 2020-12, validated by Ajv)", language: "json-schema", runtime: `node ${process.version}`, validator: "ajv 8 (Ajv2020)"},
    };
  }
  if (req.construct !== undefined) return {id: req.id, unsupported: "programmatic construction has no JSON Schema counterpart"};

  let doc;
  try {
    doc = parseFilter(req.filter);
  } catch {
    return {id: req.id, build: {ok: false}};
  }
  const k = req.maxComplexity ?? 42;
  if (!complexity.has(k)) complexity.set(k, compile(complexitySchema(k)));
  const ok = syntax(doc.plain) && complexity.get(k)(doc.plain);
  const res = {id: req.id, build: ok ? (doc.plain === null ? {ok: true, null: true} : {ok: true}) : {ok: false}};
  if (!ok || doc.plain === null || !req.ops.includes("evaluate")) return res;

  try {
    const validate = compile(compileFilter(doc.typed));
    let payload;
    try {
      payload = JSON.parse(req.payload);
    } catch {
      res.evaluate = {match: false, note: "payload is not RFC 8259 JSON"};
      return res;
    }
    res.evaluate = {match: validate(payload)};
  } catch (e) {
    if (!(e instanceof Unsupported)) throw e;
    res.evaluate = {unsupported: e.message};
  }
  return res;
}

const rl = readline.createInterface({input: process.stdin, crlfDelay: Infinity});
for await (const line of rl) {
  if (!line.trim()) continue;
  let req;
  let res;
  try {
    req = JSON.parse(line);
    res = handle(req);
  } catch (e) {
    res = {id: req?.id, adapterError: String(e?.stack ?? e)};
  }
  process.stdout.write(JSON.stringify(res) + "\n");
}
