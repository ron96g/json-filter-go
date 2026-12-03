// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Differential-testing oracle for package jsonpath: evaluates a corpus of (document, path) pairs with
// Jayway JsonPath 2.9.0 (default configuration, JsonSmartJsonProvider) and prints the typed results as JSON.
//
// Usage (see gen.sh): java -cp <jars>:. Oracle corpus.json > results.json

import com.jayway.jsonpath.Configuration;
import com.jayway.jsonpath.JsonPath;
import com.jayway.jsonpath.internal.Path;
import com.jayway.jsonpath.internal.path.PathCompiler;
import net.minidev.json.JSONArray;
import net.minidev.json.JSONObject;
import net.minidev.json.parser.JSONParser;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.Collection;
import java.util.List;
import java.util.Map;

public class Oracle {

    public static void main(String[] args) throws Exception {
        String text = new String(Files.readAllBytes(Paths.get(args[0])), StandardCharsets.UTF_8);
        JSONObject corpus = (JSONObject) new JSONParser(JSONParser.MODE_RFC4627).parse(text);
        JSONObject docs = (JSONObject) corpus.get("docs");
        JSONArray cases = (JSONArray) corpus.get("cases");

        StringBuilder sb = new StringBuilder();
        sb.append("{\"docs\":{");
        boolean first = true;
        for (String name : new java.util.TreeSet<>(docs.keySet())) {
            if (!first) sb.append(",");
            first = false;
            str(sb, name);
            sb.append(":");
            Object doc = Configuration.defaultConfiguration().jsonProvider().parse((String) docs.get(name));
            dump(sb, doc);
        }
        sb.append("},\n\"cases\":[\n");
        first = true;
        for (Object c : cases) {
            List<?> cs = (List<?>) c;
            String docName = (String) cs.get(0);
            String path = (String) cs.get(1);
            if (!first) sb.append(",\n");
            first = false;
            sb.append("{\"doc\":");
            str(sb, docName);
            sb.append(",\"path\":");
            str(sb, path);
            try {
                Path p = PathCompiler.compile(path);
                sb.append(",\"compile\":{\"definite\":").append(p.isDefinite()).append(",\"string\":");
                str(sb, p.toString());
                sb.append("}");
                Object doc = Configuration.defaultConfiguration().jsonProvider().parse((String) docs.get(docName));
                try {
                    Object res = JsonPath.compile(path).read(doc);
                    sb.append(",\"read\":");
                    dump(sb, res);
                } catch (Throwable e) {
                    sb.append(",\"readError\":");
                    err(sb, e);
                }
            } catch (Throwable e) {
                sb.append(",\"compileError\":");
                err(sb, e);
            }
            sb.append("}");
        }
        sb.append("\n]}\n");
        System.out.print(sb);
    }

    static void err(StringBuilder sb, Throwable e) {
        sb.append("{\"class\":");
        str(sb, e.getClass().getName());
        sb.append(",\"msg\":");
        str(sb, String.valueOf(e.getMessage()));
        sb.append("}");
    }

    static void dump(StringBuilder sb, Object o) {
        if (o == null) {
            sb.append("[\"N\"]");
        } else if (o instanceof String) {
            sb.append("[\"S\",");
            str(sb, (String) o);
            sb.append("]");
        } else if (o instanceof Boolean) {
            sb.append("[\"B\",").append(o).append("]");
        } else if (o instanceof Integer) {
            sb.append("[\"I\",\"").append(o).append("\"]");
        } else if (o instanceof Long) {
            sb.append("[\"L\",\"").append(o).append("\"]");
        } else if (o instanceof BigInteger) {
            sb.append("[\"BI\",\"").append(o).append("\"]");
        } else if (o instanceof Double) {
            sb.append("[\"D\",\"").append(o).append("\"]");
        } else if (o instanceof BigDecimal) {
            BigDecimal d = (BigDecimal) o;
            sb.append("[\"BD\",\"").append(d.unscaledValue()).append("\",").append(d.scale()).append("]");
        } else if (o instanceof List) {
            sb.append("[\"A\",[");
            boolean first = true;
            for (Object e : (List<?>) o) {
                if (!first) sb.append(",");
                first = false;
                dump(sb, e);
            }
            sb.append("]]");
        } else if (o instanceof Map) {
            sb.append("[\"O\",[");
            boolean first = true;
            for (Map.Entry<?, ?> e : ((Map<?, ?>) o).entrySet()) {
                if (!first) sb.append(",");
                first = false;
                sb.append("[");
                str(sb, String.valueOf(e.getKey()));
                sb.append(",");
                dump(sb, e.getValue());
                sb.append("]");
            }
            sb.append("]]");
        } else if (o instanceof Collection) {
            sb.append("[\"SET\",[");
            boolean first = true;
            for (Object e : (Collection<?>) o) {
                if (!first) sb.append(",");
                first = false;
                dump(sb, e);
            }
            sb.append("]]");
        } else {
            sb.append("[\"X\",");
            str(sb, o.getClass().getName());
            sb.append(",");
            str(sb, o.toString());
            sb.append("]");
        }
    }

    static void str(StringBuilder sb, String s) {
        sb.append('"');
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '"' || c == '\\') {
                sb.append('\\').append(c);
            } else if (c < 0x20 || c > 0x7e) {
                sb.append(String.format("\\u%04x", (int) c));
            } else {
                sb.append(c);
            }
        }
        sb.append('"');
    }
}
