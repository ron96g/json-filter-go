// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

import com.fasterxml.jackson.core.*;
import com.fasterxml.jackson.databind.*;
import com.fasterxml.jackson.databind.module.SimpleModule;
import com.fasterxml.jackson.databind.deser.std.StdDeserializer;
import com.fasterxml.jackson.dataformat.yaml.YAMLFactory;
import java.nio.file.*;
import java.util.*;
public class Doc {
  static class Holder { JsonNode n; }
  static class HolderDeser extends StdDeserializer<Holder> { HolderDeser(){ super(Holder.class); }
    public Holder deserialize(JsonParser p, DeserializationContext c) throws java.io.IOException { Holder h = new Holder(); h.n = p.getCodec().readTree(p); return h; } }
  static String dump(JsonNode n) {
    switch (n.getNodeType()) {
      case NULL: return "N";
      case BOOLEAN: return "B:" + n.booleanValue();
      case STRING: return "S:" + Arrays.toString(n.textValue().chars().toArray());
      case BINARY: try { return "BIN:" + Base64.getEncoder().encodeToString(n.binaryValue()); } catch (Exception e) { return "BINERR"; }
      case NUMBER: Number v = n.numberValue(); String t = v instanceof Integer ? "I" : v instanceof Long ? "L" : v instanceof java.math.BigInteger ? "BI" : v instanceof Double ? "D" : v.getClass().getSimpleName(); return t + ":" + v;
      case ARRAY: { StringBuilder b = new StringBuilder("["); for (JsonNode e : n) { if (b.length() > 1) b.append(","); b.append(dump(e)); } return b.append("]").toString(); }
      case OBJECT: { StringBuilder b = new StringBuilder("{"); var it = n.fields(); while (it.hasNext()) { var e = it.next(); if (b.length() > 1) b.append(","); b.append(Arrays.toString(e.getKey().chars().toArray())).append("=").append(dump(e.getValue())); } return b.append("}").toString(); }
      default: return "?" + n.getNodeType();
    }
  }
  public static void main(String[] a) throws Exception {
    ObjectMapper p = new ObjectMapper();
    JsonNode corpus = p.readTree(Files.readString(Path.of("corpus.json")));
    var out = p.createObjectNode();
    for (String fmt : new String[]{"json", "yaml"}) {
      ObjectMapper om = fmt.equals("yaml") ? new ObjectMapper(new YAMLFactory()) : new ObjectMapper();
      SimpleModule m = new SimpleModule(); m.addDeserializer(Holder.class, new HolderDeser()); om.registerModule(m);
      var arr = out.putArray(fmt);
      for (JsonNode c : corpus.get(fmt)) {
        String r;
        try { Holder h = om.readValue(c.asText(), Holder.class); r = h == null ? "NULLDOC" : dump(h.n); }
        catch (Throwable e) { r = "ERR"; }
        arr.add(r);
      }
    }
    Files.writeString(Path.of("java.json"), p.writeValueAsString(out));
  }
}
