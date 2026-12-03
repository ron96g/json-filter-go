// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package de.telekom.jsonfilter.conformance;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.module.SimpleModule;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.JsonNodeFactory;
import com.fasterxml.jackson.databind.node.ObjectNode;
import com.fasterxml.jackson.dataformat.yaml.YAMLFactory;
import com.jayway.jsonpath.InvalidJsonException;
import com.jayway.jsonpath.InvalidPathException;
import com.jayway.jsonpath.JsonPath;
import com.jayway.jsonpath.JsonPathException;
import com.jayway.jsonpath.PathNotFoundException;
import com.jayway.jsonpath.internal.path.PathCompiler;
import de.telekom.jsonfilter.Validator;
import de.telekom.jsonfilter.exception.OperatorParsingException;
import de.telekom.jsonfilter.operator.EvaluationResult;
import de.telekom.jsonfilter.operator.Operator;
import de.telekom.jsonfilter.operator.ValidationResult;
import de.telekom.jsonfilter.operator.comparison.ComparisonOperator;
import de.telekom.jsonfilter.operator.comparison.ComparisonOperatorEnum;
import de.telekom.jsonfilter.operator.logic.LogicOperator;
import de.telekom.jsonfilter.operator.logic.LogicOperatorEnum;
import de.telekom.jsonfilter.serde.OperatorDeserializer;
import de.telekom.jsonfilter.serde.OperatorSerializer;

import java.io.BufferedReader;
import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Conformance adapter for the reference implementation.
 * <p>
 * Reads one JSON request per line from stdin and writes one normalized JSON response per line to stdout.
 * See {@code spec/protocol.md} for the protocol. The adapter only <em>observes</em> the library: it calls the
 * public API and translates Java-specific artefacts (exception texts, Jackson pretty printing) into the
 * implementation-agnostic error model. Raw texts are preserved in non-normative {@code detail} fields.
 */
public final class Adapter {

    private static final JsonNodeFactory F = JsonNodeFactory.instance;
    private static final ObjectMapper PROTOCOL = new ObjectMapper();

    static final String PARSE_PREFIX = "An error occurred during the parsing of the JSON-filter.\nError: ";
    static final String NODE_SEPARATOR = "\nNode:\n";
    static final String EVAL_EXCEPTION_PREFIX = "An exception occurred during the evaluation: \n";
    static final Pattern VALIDATION_MESSAGE = Pattern.compile("^Operator of type (.*?) was created, but is not valid: (.*)$", Pattern.DOTALL);
    static final Pattern UNKNOWN_OPERATOR = Pattern.compile("^Operator (.*) is no valid operator$", Pattern.DOTALL);
    static final Pattern NO_SINGLE_VALUE = Pattern.compile("^The evaluation of \"(.*)\" did not return a single value\\. Expected 1 value, got (\\d+)\\.$", Pattern.DOTALL);
    static final Pattern CLASS_CAST = Pattern.compile("^class \\S+ cannot be cast to class \\S+.*$", Pattern.DOTALL);
    static final Pattern HELPFUL_NPE = Pattern.compile("^Cannot .* because .* is null$", Pattern.DOTALL);
    static final String UNEXPECTED_IOE = "Unexpected IOException (of type " + OperatorParsingException.class.getName() + "): ";

    private Adapter() {
    }

    public static void main(String[] args) throws Exception {
        var out = new PrintStream(new FileOutputStream(FileDescriptor.out), true, StandardCharsets.UTF_8);
        // Keep the protocol channel clean: anything printed by libraries goes to stderr.
        System.setOut(new PrintStream(new FileOutputStream(FileDescriptor.err), true, StandardCharsets.UTF_8));
        var in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        String line;
        while ((line = in.readLine()) != null) {
            if (line.isBlank()) {
                continue;
            }
            ObjectNode response;
            JsonNode request = null;
            try {
                request = PROTOCOL.readTree(line);
                response = handle((ObjectNode) request);
            } catch (Throwable t) {
                response = F.objectNode();
                if (request != null) response.set("id", request.get("id"));
                response.put("adapterError", t.toString());
            }
            out.println(PROTOCOL.writeValueAsString(response));
        }
    }

    static ObjectNode handle(ObjectNode request) throws Exception {
        var response = F.objectNode();
        response.set("id", request.get("id"));
        if (request.path("hello").asBoolean(false)) {
            var impl = response.putObject("implementation");
            impl.put("name", "telekom/JSON-Filter (Java reference)");
            impl.put("language", "java");
            impl.put("runtime", System.getProperty("java.vendor") + " " + System.getProperty("java.version"));
            impl.put("upstreamCommit", System.getProperty("conformance.upstreamCommit", "unknown"));
            return response;
        }
        var ops = new ArrayList<String>();
        request.withArray("ops").forEach(o -> ops.add(o.asText()));
        String payload = request.hasNonNull("payload") ? request.get("payload").asText() : null;

        Operator op = null;
        var build = F.objectNode();
        try {
            if (request.has("construct")) {
                op = construct(request.get("construct"));
            } else {
                op = parse(request.get("filter"), request.get("maxComplexity"));
            }
            build.put("ok", true);
            if (op == null) {
                build.put("null", true);
            }
        } catch (Throwable t) {
            build.put("ok", false);
            build.set("error", buildError(t));
        }
        response.set("build", build);

        for (String o : ops) {
            switch (o) {
                case "serialize" -> {
                    if (op != null) response.set("serialize", serialize(op));
                }
                case "validate" -> {
                    if (op != null) response.set("validate", validate(op));
                }
                case "evaluate" -> {
                    if (op != null) response.set("evaluate", evaluate(op, payload));
                }
                case "isValidFilter" -> response.set("isValidFilter", isValidFilter(request.get("filter")));
                default -> throw new IllegalArgumentException("unknown op " + o);
            }
        }
        return response;
    }

    // ------------------------------------------------------------------ build

    static ObjectMapper filterMapper(String format, JsonNode maxComplexity) {
        var module = new SimpleModule();
        module.addSerializer(Operator.class, new OperatorSerializer());
        if (maxComplexity == null || maxComplexity.isNull()) {
            module.addDeserializer(Operator.class, new OperatorDeserializer());
        } else {
            module.addDeserializer(Operator.class, new OperatorDeserializer(maxComplexity.intValue()));
        }
        var om = "yaml".equals(format) ? new ObjectMapper(new YAMLFactory()) : new ObjectMapper();
        om.registerModule(module);
        return om;
    }

    static Operator parse(JsonNode filter, JsonNode maxComplexity) throws Exception {
        var format = filter.get("format").asText();
        var text = filter.get("text").asText();
        return filterMapper(format, maxComplexity).readValue(text, Operator.class);
    }

    /** Builds an operator tree through the programmatic API (no parse-time validation). */
    static Operator construct(JsonNode node) {
        if (!node.isObject() || node.size() != 1) {
            throw new AdapterException("construct node must be an object with exactly one key");
        }
        Map.Entry<String, JsonNode> entry = node.fields().next();
        var name = entry.getKey().toUpperCase(Locale.ROOT);
        for (var logic : LogicOperatorEnum.values()) {
            if (logic.name().equals(name)) {
                var children = new ArrayList<Operator>();
                entry.getValue().forEach(c -> children.add(construct(c)));
                return LogicOperator.instantiate(logic, children);
            }
        }
        var comparison = ComparisonOperatorEnum.valueOf(name);
        var body = entry.getValue();
        String field = body.hasNonNull("field") ? body.get("field").asText() : null;
        Object value = toJava(body.get("value"));
        return ComparisonOperator.instantiate(comparison, field, value);
    }

    static Object toJava(JsonNode n) {
        if (n == null || n.isNull()) return null;
        if (n.isTextual()) return n.textValue();
        if (n.isNumber()) return n.numberValue();
        if (n.isBoolean()) return n.booleanValue();
        if (n.isArray()) {
            var list = new ArrayList<>();
            n.forEach(c -> list.add(toJava(c)));
            return list;
        }
        throw new AdapterException("unsupported construct value: " + n.getNodeType());
    }

    // ------------------------------------------------------------------ ops

    static ObjectNode serialize(Operator op) {
        var result = F.objectNode();
        try {
            var text = filterMapper("json", null).writeValueAsString(op);
            result.put("ok", true);
            if (text.isEmpty()) {
                result.put("empty", true);
            } else {
                result.set("value", PROTOCOL.readTree(text));
            }
        } catch (Throwable t) {
            result.put("ok", false);
            result.set("error", genericError("SERIALIZATION_ERROR", t));
        }
        return result;
    }

    static ObjectNode validate(Operator op) {
        var result = F.objectNode();
        ValidationResult vr;
        try {
            vr = op.validate();
        } catch (Throwable t) {
            result.putNull("valid");
            result.put("escaped", true);
            result.set("error", buildError(t));
            return result;
        }
        result.put("valid", vr.isValid());
        if (!vr.isValid()) {
            result.put("operator", vr.getOperator() == null ? null : vr.getOperator().getValue());
            var err = F.objectNode();
            if (op instanceof LogicOperator) {
                err.put("code", "CHILDREN_INVALID");
                err.put("message", vr.getValidationError());
            } else {
                var c = (ComparisonOperator<?>) op;
                err.put("code", classifyValidation(c.getJsonPath(), c.getExpectedValue(), vr.getValidationError()));
                err.put("detail", vr.getValidationError());
            }
            result.set("error", err);
        }
        return result;
    }

    static ObjectNode evaluate(Operator op, String payload) {
        return node(op.evaluate(payload), payload);
    }

    static ObjectNode isValidFilter(JsonNode filter) throws Exception {
        var format = filter.get("format").asText();
        var mapper = "yaml".equals(format) ? new ObjectMapper(new YAMLFactory()) : new ObjectMapper();
        var result = F.objectNode();
        JsonNode tree;
        try {
            tree = mapper.readTree(filter.get("text").asText());
        } catch (JsonProcessingException e) {
            result.put("skipped", "input is not a JSON/YAML document");
            return result;
        }
        if (tree == null || !tree.isObject()) {
            result.put("skipped", "input is not an object");
            return result;
        }
        @SuppressWarnings("unchecked")
        Map<String, Object> input = mapper.readValue(filter.get("text").asText(), LinkedHashMap.class);
        try {
            ValidationResult vr = Validator.isValidFilterOperator(input);
            result.put("valid", vr.isValid());
            if (!vr.isValid()) {
                var message = vr.getValidationError();
                if (message.startsWith(UNEXPECTED_IOE)) {
                    result.set("error", parsingError(message.substring(UNEXPECTED_IOE.length())));
                } else {
                    result.set("error", genericError("UNCLASSIFIED", message));
                }
            }
        } catch (Throwable t) {
            result.putNull("valid");
            result.put("escaped", true);
            result.set("error", buildError(t));
        }
        return result;
    }

    // ------------------------------------------------------------------ result normalization

    static ObjectNode node(EvaluationResult r, String payload) {
        var n = F.objectNode();
        n.put("operatorName", r.getOperatorName());
        n.put("match", r.isMatch());
        var cause = r.getCauseDescription();
        if (cause != null && cause.startsWith(EVAL_EXCEPTION_PREFIX)) {
            n.putNull("causeDescription");
            n.set("exception", evaluationException(r.getOperator(), payload, cause.substring(EVAL_EXCEPTION_PREFIX.length())));
        } else {
            n.put("causeDescription", cause);
            n.putNull("exception");
        }
        if (r.getOperator() == null) {
            n.putNull("operator");
        } else {
            var s = serialize(r.getOperator());
            n.set("operator", s.has("value") ? s.get("value") : F.textNode("<empty>"));
        }
        if (r.getChildOperators() == null) {
            n.putNull("childOperators");
        } else {
            ArrayNode children = n.putArray("childOperators");
            r.getChildOperators().forEach(c -> children.add(node(c, payload)));
        }
        return n;
    }

    static ObjectNode evaluationException(Operator op, String payload, String detail) {
        var err = F.objectNode();
        if (NO_SINGLE_VALUE.matcher(detail).matches()) {
            err.put("code", "NO_SINGLE_VALUE");
            err.put("message", detail);
            return err;
        }
        String code = null;
        if (op instanceof ComparisonOperator<?> c) {
            // Re-run the JsonPath lookup to identify which exception class produced the message.
            try {
                JsonPath.read(payload, c.getJsonPath());
            } catch (Exception e) {
                if (detail.equals(String.valueOf(e.getLocalizedMessage()))) {
                    if (e instanceof PathNotFoundException) code = "PATH_NOT_FOUND";
                    else if (e instanceof InvalidPathException) code = "INVALID_PATH";
                    else if (e instanceof InvalidJsonException) code = "INVALID_PAYLOAD";
                    else if (e instanceof IllegalArgumentException) {
                        code = String.valueOf(e.getMessage()).startsWith("path") ? "INVALID_PATH" : "INVALID_PAYLOAD";
                    } else if (e instanceof JsonPathException) code = "JSONPATH_ERROR";
                }
            }
            if (code == null && c.getOperator() == ComparisonOperatorEnum.RX && c.getExpectedValue() instanceof String regex) {
                try {
                    Pattern.compile(regex);
                } catch (Exception e) {
                    if (detail.equals(String.valueOf(e.getLocalizedMessage()))) code = "INVALID_REGEX";
                }
            }
            if (code == null && c.getExpectedValue() == null && (detail.equals("null") || HELPFUL_NPE.matcher(detail).matches())) {
                code = "NULL_EXPECTED_VALUE";
            }
        }
        if (code == null && CLASS_CAST.matcher(detail).matches()) code = "TYPE_MISMATCH";
        err.put("code", code == null ? "UNCLASSIFIED" : code);
        err.put("detail", detail);
        return err;
    }

    static ObjectNode buildError(Throwable t) {
        for (Throwable c = t; c != null; c = c.getCause()) {
            if (c instanceof OperatorParsingException ope) {
                return parsingError(ope.getMessage());
            }
        }
        if (t instanceof ClassCastException) return genericError("RUNTIME_TYPE_ERROR", t);
        // Only possible source: validating an rx operator without expected value (Pattern.compile(null)).
        if (t instanceof NullPointerException) return genericError("NULL_EXPECTED_VALUE", t);
        if (t instanceof JsonProcessingException jpe) {
            // ObjectMapper.readValue(String, ...) wraps the OperatorParsingException without setting a cause.
            var original = jpe.getOriginalMessage();
            if (original != null && original.startsWith(UNEXPECTED_IOE)) {
                return parsingError(original.substring(UNEXPECTED_IOE.length()));
            }
            return genericError("SYNTAX_ERROR", t);
        }
        if (t instanceof AdapterException) throw (AdapterException) t;
        return genericError("UNCLASSIFIED", t);
    }

    static ObjectNode parsingError(String full) {
        if (!full.startsWith(PARSE_PREFIX)) return genericError("UNCLASSIFIED", full);
        var rest = full.substring(PARSE_PREFIX.length());
        // The pretty-printed node is valid JSON; pick the first separator whose suffix parses.
        String message = null;
        JsonNode node = null;
        for (int i = rest.indexOf(NODE_SEPARATOR); i >= 0; i = rest.indexOf(NODE_SEPARATOR, i + 1)) {
            try {
                node = PROTOCOL.readTree(rest.substring(i + NODE_SEPARATOR.length()));
                message = rest.substring(0, i);
                break;
            } catch (JsonProcessingException ignored) {
                // separator text was part of the message
            }
        }
        if (message == null) return genericError("UNCLASSIFIED", full);

        var err = F.objectNode();
        Matcher m;
        if (message.startsWith("Complexity of the filter exceeds the allowed complexity of ")) {
            err.put("code", "COMPLEXITY_EXCEEDED");
            err.put("message", message);
        } else if ((m = VALIDATION_MESSAGE.matcher(message)).matches()) {
            var detail = m.group(2);
            var field = node.path("field").textValue();
            err.put("code", classifyValidation(field, node.has("value") ? toJavaLenient(node.get("value")) : null, detail));
            err.put("message", "Operator of type " + m.group(1) + " was created, but is not valid");
            err.put("operator", m.group(1));
            err.put("detail", detail);
        } else if (UNKNOWN_OPERATOR.matcher(message).matches()) {
            err.put("code", "UNKNOWN_OPERATOR");
            err.put("message", message);
        } else if (message.equals("Could not find field name")) {
            err.put("code", "NO_OPERATOR");
            err.put("message", message);
        } else if (message.equals("Mandatory field \"field\" not set")) {
            err.put("code", "MISSING_FIELD");
            err.put("message", message);
        } else if (message.equals("Mandatory field \"value\" not set")) {
            err.put("code", "MISSING_VALUE");
            err.put("message", message);
        } else if (message.equals("Invalid type in array")) {
            err.put("code", "INVALID_ARRAY_ITEM");
            err.put("message", message);
        } else if (message.startsWith("Cannot use value of type ")) {
            err.put("code", "INVALID_VALUE_TYPE");
            err.put("message", message);
        } else {
            err.put("code", "UNCLASSIFIED");
            err.put("detail", message);
        }
        err.set("node", node);
        return err;
    }

    static Object toJavaLenient(JsonNode n) {
        try {
            return toJava(n);
        } catch (AdapterException e) {
            return null;
        }
    }

    /** Decides whether a validation failure stems from the JSON path or from the regex (mirrors validation order). */
    static String classifyValidation(String jsonPath, Object expectedValue, String detail) {
        try {
            PathCompiler.compile(jsonPath);
        } catch (Exception e) {
            return String.valueOf(e.getLocalizedMessage()).equals(detail) ? "INVALID_PATH" : "UNCLASSIFIED";
        }
        try {
            Pattern.compile((String) expectedValue);
        } catch (Exception e) {
            return String.valueOf(e.getLocalizedMessage()).equals(detail) ? "INVALID_REGEX" : "UNCLASSIFIED";
        }
        return "UNCLASSIFIED";
    }

    static ObjectNode genericError(String code, Throwable t) {
        return genericError(code, t.getClass().getName() + ": " + t.getMessage());
    }

    static ObjectNode genericError(String code, String detail) {
        var err = F.objectNode();
        err.put("code", code);
        err.put("detail", detail);
        return err;
    }

    static final class AdapterException extends RuntimeException {
        AdapterException(String message) {
            super(message);
        }
    }
}
