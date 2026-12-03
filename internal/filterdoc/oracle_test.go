// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package filterdoc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/ron96g/json-filter-go/internal/value"
)

// dump renders a parsed document like the out-of-tree Java oracle (type tags, UTF-16 code units for strings).
func dump(v any) string {
	switch x := v.(type) {
	case nil:
		return "N"
	case bool:
		return fmt.Sprintf("B:%v", x)
	case string:
		return "S:" + units(x)
	case []byte:
		return "BIN:" + base64.StdEncoding.EncodeToString(x)
	case int32:
		return fmt.Sprintf("I:%d", x)
	case int64:
		return fmt.Sprintf("L:%d", x)
	case *big.Int:
		return "BI:" + x.String()
	case float64:
		return "D:" + value.FormatDouble(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = dump(e)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *value.Object:
		parts := make([]string, 0, x.Len())
		for _, k := range x.Keys() {
			e, _ := x.Get(k)
			parts = append(parts, units(k)+"="+dump(e))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return fmt.Sprintf("?%T", v)
}

func units(s string) string {
	u := value.ToUTF16(s)
	parts := make([]string, len(u))
	for i, c := range u {
		parts[i] = fmt.Sprint(c)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// knownDifferences are inputs on which the Go parser deliberately differs: yaml.v3 rejects aliases to undefined
// anchors while composing nodes, whereas Jackson does not resolve aliases at all and returns the anchor name.
var knownDifferences = map[string]bool{"v: *undefined": true}

// TestJacksonOracle compares parsing with results recorded from Jackson (ObjectMapper.readValue + readTree).
func TestJacksonOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/jackson-oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var o struct {
		JSON, YAML []struct{ Input, Expect string }
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		t.Fatal(err)
	}
	check := func(format string, parse func([]byte) (any, error), cases []struct{ Input, Expect string }) {
		for _, c := range cases {
			v, err := parse([]byte(c.Input))
			got := "ERR"
			switch {
			case err == nil && v == nil:
				got = "NULLDOC"
			case err == nil:
				got = dump(v)
			}
			if knownDifferences[c.Input] {
				if got == c.Expect {
					t.Errorf("%s %q: known difference no longer differs", format, c.Input)
				}
				continue
			}
			if got != c.Expect {
				in := c.Input
				if len(in) > 60 {
					in = in[:60] + "..."
				}
				t.Errorf("%s %q:\n go:   %s (%v)\n java: %s", format, in, got, err, c.Expect)
			}
		}
	}
	check("json", ParseJSON, o.JSON)
	check("yaml", ParseYAML, o.YAML)
}
