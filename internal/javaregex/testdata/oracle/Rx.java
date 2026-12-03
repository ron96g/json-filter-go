// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

import com.fasterxml.jackson.databind.*;
import java.util.regex.*;
import java.nio.file.*;
public class Rx {
  public static void main(String[] a) throws Exception {
    ObjectMapper om = new ObjectMapper();
    JsonNode cases = om.readTree(Files.readString(Path.of("corpus.json")));
    var out = om.createArrayNode();
    for (JsonNode c : cases) {
      String p = c.get(0).asText(), in = c.get(1).asText();
      var r = om.createObjectNode();
      try { Pattern pat = Pattern.compile(p); r.put("ok", true); r.put("m", pat.matcher(in).matches()); r.put("f", pat.matcher(in).find()); }
      catch (PatternSyntaxException e) { r.put("ok", false); r.put("err", e.getMessage()); }
      out.add(r);
    }
    Files.writeString(Path.of("java.json"), om.writeValueAsString(out));
  }
}
