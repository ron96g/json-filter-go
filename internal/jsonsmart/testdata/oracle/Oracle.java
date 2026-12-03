// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

import java.math.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import net.minidev.json.JSONValue;
import net.minidev.json.parser.*;

public class Oracle {
  public static void main(String[] a) throws Exception {
    List<String> lines = Files.readAllLines(Path.of(a[0]));
    StringBuilder out = new StringBuilder();
    for (String l : lines) {
      byte[] b = HexFormat.of().parseHex(l.trim());
      String s = new String(b, StandardCharsets.UTF_8);
      String r;
      try {
        Object o = new JSONParser(JSONParser.MODE_PERMISSIVE).parse(s, JSONValue.defaultReader.DEFAULT_ORDERED);
        StringBuilder sb = new StringBuilder();
        dump(o, sb);
        r = sb.toString();
      } catch (Throwable e) {
        StringBuilder sb = new StringBuilder("ERR:" + e.getClass().getSimpleName() + ":");
        str(e.getMessage(), sb);
        r = sb.toString();
      }
      out.append(r).append('\n');
    }
    Files.writeString(Path.of(a[1]), out.toString());
  }
  static void str(String s, StringBuilder sb) {
    if (s == null) { sb.append("null"); return; }
    sb.append('"');
    for (int i = 0; i < s.length(); i++) {
      char c = s.charAt(i);
      if (Character.isHighSurrogate(c) && i + 1 < s.length() && Character.isLowSurrogate(s.charAt(i + 1))) {
        sb.append(String.format("\\u%04X\\u%04X", (int) c, (int) s.charAt(i + 1)));
        i++;
        continue;
      }
      if (c < 0x20 || c > 0x7e || c == '"' || c == '\\') sb.append(String.format("\\u%04X", (int) c));
      else sb.append(c);
    }
    sb.append('"');
  }
  static void dump(Object o, StringBuilder sb) {
    if (o == null) sb.append("null");
    else if (o instanceof Boolean) sb.append("B:").append(o);
    else if (o instanceof String) { sb.append("S:"); str((String) o, sb); }
    else if (o instanceof Integer) sb.append("I:").append(o);
    else if (o instanceof Long) sb.append("L:").append(o);
    else if (o instanceof BigInteger) sb.append("BI:").append(o);
    else if (o instanceof Double) sb.append("D:").append(Long.toHexString(Double.doubleToRawLongBits((Double) o)));
    else if (o instanceof Float) sb.append("F:").append(Integer.toHexString(Float.floatToRawIntBits((Float) o)));
    else if (o instanceof BigDecimal) { BigDecimal d = (BigDecimal) o; sb.append("BD:(").append(d.unscaledValue()).append(",").append(d.scale()).append(")"); }
    else if (o instanceof net.minidev.json.JSONArray) {
      sb.append('[');
      boolean first = true;
      for (Object e : (List<?>) o) { if (!first) sb.append(','); first = false; dump(e, sb); }
      sb.append(']');
    } else if (o instanceof LinkedHashMap) {
      sb.append('{');
      boolean first = true;
      for (Map.Entry<?, ?> e : ((Map<?, ?>) o).entrySet()) { if (!first) sb.append(','); first = false; str((String) e.getKey(), sb); sb.append(':'); dump(e.getValue(), sb); }
      sb.append('}');
    } else sb.append("?" + o.getClass().getName());
  }
}
