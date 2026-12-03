// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package de.telekom.jsonfilter.conformance;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.module.SimpleModule;
import de.telekom.jsonfilter.Validator;
import de.telekom.jsonfilter.operator.EvaluationResult;
import de.telekom.jsonfilter.operator.Operator;
import de.telekom.jsonfilter.serde.OperatorDeserializer;
import de.telekom.jsonfilter.serde.OperatorSerializer;
import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

/**
 * Covers the Java-binding-only API surface of the reference implementation: constructor overloads, Java object
 * methods and factory methods that the library itself never calls. These have no language-agnostic meaning and are
 * therefore not part of the conformance suite (see docs/proofs/java-coverage.md).
 */
class BindingSurfaceTest {

    static ObjectMapper mapper(OperatorDeserializer deserializer) {
        var module = new SimpleModule();
        module.addDeserializer(Operator.class, deserializer);
        module.addSerializer(Operator.class, new OperatorSerializer());
        var om = new ObjectMapper();
        om.registerModule(module);
        return om;
    }

    @Test
    void validatorIsInstantiable() {
        assertNotNull(new Validator());
    }

    @Test
    void deserializerWithHandledTypeAndComplexity() throws Exception {
        var om = mapper(new OperatorDeserializer(Operator.class, 1));
        assertNotNull(om.readValue("{\"eq\":{\"field\":\"$.a\",\"value\":1}}", Operator.class));
        var e = assertThrows(Exception.class,
                () -> om.readValue("{\"and\":[{\"eq\":{\"field\":\"$.a\",\"value\":1}}]}", Operator.class));
        assertTrue(e.getMessage().contains("Complexity of the filter exceeds the allowed complexity of 1"));
    }

    @Test
    void parsingWithAssertionsEnabled() throws Exception {
        // Gradle runs tests with -ea, so the `assert op != null` in OperatorDeserializer is evaluated here.
        assertTrue(OperatorDeserializer.class.desiredAssertionStatus());
        var op = mapper(new OperatorDeserializer()).readValue("{\"ne\":{\"field\":\"$.a\",\"value\":\"x\"}}", Operator.class);
        assertTrue(op.evaluate("{\"a\":\"y\"}").isMatch());
    }

    @Test
    void emptyEvaluationResult() {
        var r = EvaluationResult.empty();
        assertTrue(r.isMatch());
        assertEquals("noop", r.getOperatorName());
        assertNull(r.getOperator());
        assertNull(r.getCauseDescription());
        assertNull(r.getChildOperators());
    }

    @Test
    void evaluationResultToString() throws Exception {
        var op = mapper(new OperatorDeserializer()).readValue("{\"eq\":{\"field\":\"$.a\",\"value\":1}}", Operator.class);
        var text = op.evaluate("{\"a\":2}").toString();
        assertTrue(text.contains("operatorName: \"equal\""), text);
        assertTrue(text.contains("match: false"), text);
        assertTrue(text.contains("causeDescription: \"Actual value did not equal expected value.\""), text);
    }

    @Test
    void evaluationResultToStringOfEmptyLogicOperatorFails() throws Exception {
        // The serializer writes nothing for an empty logic operator, which leaves the "operator" property without
        // a value and makes the YAML generator fail.
        var op = mapper(new OperatorDeserializer()).readValue("{\"and\":[]}", Operator.class);
        var result = op.evaluate("{}");
        assertTrue(result.isMatch());
        assertEquals("invalid EvaluationResult", result.toString());
    }
}
