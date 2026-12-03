// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package filterdoc

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ron96g/json-filter-go/internal/value"
)

// The implicit resolvers of SnakeYAML 2.2 (org.yaml.snakeyaml.resolver.Resolver, YAML 1.1 rules).
var (
	yamlBool  = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	yamlFloat = regexp.MustCompile(`^(` + `[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+]?[0-9]+)?` +
		`|[-+]?(?:[0-9][0-9_]*)(?:[eE][-+]?[0-9]+)` +
		`|[-+]?\.[0-9_]+(?:[eE][-+]?[0-9]+)?` +
		`|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*` +
		`|[-+]?\.(?:inf|Inf|INF)` + `|\.(?:nan|NaN|NAN)` + `)$`)
	yamlInt = regexp.MustCompile(`^(?:` + `[-+]?0b_*[0-1][0-1_]*` +
		`|[-+]?0_*[0-7][0-7_]*` +
		`|[-+]?(?:0|[1-9][0-9_]*)` +
		`|[-+]?0x_*[0-9a-fA-F][0-9a-fA-F_]*` +
		`|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+` + `)$`)
	yamlMerge     = regexp.MustCompile(`^(?:<<)$`)
	yamlNull      = regexp.MustCompile(`^(?:~|null|Null|NULL| )$`)
	yamlTimestamp = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)$`)
)

type resolver struct {
	tag   string
	re    *regexp.Regexp
	limit int
}

// resolvers by first character, in SnakeYAML's registration order.
var resolvers = func() map[rune][]resolver {
	m := map[rune][]resolver{}
	add := func(tag string, re *regexp.Regexp, first string, limit int) {
		for _, c := range first {
			m[c] = append(m[c], resolver{tag, re, limit})
		}
	}
	add("bool", yamlBool, "yYnNtTfFoO", 10)
	add("int", yamlInt, "-+0123456789", 1024)
	add("float", yamlFloat, "-+0123456789.", 1024)
	add("merge", yamlMerge, "<", 10)
	add("null", yamlNull, "~nN", 10)
	add("timestamp", yamlTimestamp, "0123456789", 50)
	return m
}()

// resolveImplicit mirrors Resolver.resolve for a plain scalar.
func resolveImplicit(v string) string {
	if v == "" {
		return "null"
	}
	for _, r := range resolvers[[]rune(v)[0]] {
		if len([]rune(v)) <= r.limit && r.re.MatchString(v) {
			return r.tag
		}
	}
	if len([]rune(v)) <= 10 && yamlNull.MatchString(v) {
		return "null"
	}
	return "str"
}

// ParseYAML parses the first YAML document of data like Jackson's YAMLMapper.readTree.
func ParseYAML(data []byte) (any, error) {
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrNoContent
		}
		return nil, &SyntaxError{Msg: err.Error()}
	}
	if len(doc.Content) == 0 {
		return nil, ErrNoContent
	}
	return convertYAML(doc.Content[0], 0)
}

func convertYAML(n *yaml.Node, depth int) (any, error) {
	switch n.Kind {
	case yaml.MappingNode:
		if depth+1 > maxNestingDepth {
			return nil, &SyntaxError{Msg: "Document nesting depth exceeds the maximum allowed (1000)"}
		}
		obj := value.NewObject()
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode && k.Kind != yaml.AliasNode {
				return nil, &SyntaxError{Msg: "Expected a field name (Scalar value in YAML), got this instead: " + kindName(k)}
			}
			v, err := convertYAML(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			obj.Set(k.Value, v)
		}
		return obj, nil
	case yaml.SequenceNode:
		if depth+1 > maxNestingDepth {
			return nil, &SyntaxError{Msg: "Document nesting depth exceeds the maximum allowed (1000)"}
		}
		arr := []any{}
		for _, c := range n.Content {
			v, err := convertYAML(c, depth+1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		return arr, nil
	case yaml.AliasNode:
		return n.Value, nil // Jackson does not expand aliases: the anchor name becomes a string
	}
	return scalar(n)
}

func kindName(n *yaml.Node) string {
	if n.Kind == yaml.MappingNode {
		return "MappingStart"
	}
	return "SequenceStart"
}

// scalar mirrors YAMLParser._decodeScalar of jackson-dataformat-yaml 2.17.
func scalar(n *yaml.Node) (any, error) {
	v := n.Value
	plain := n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0
	tag := ""
	if n.Style&yaml.TaggedStyle != 0 {
		tag = n.Tag
	}
	if tag == "" || tag == "!" {
		resolved := "str"
		if plain && tag == "" {
			resolved = resolveImplicit(v)
		}
		switch resolved {
		case "int":
			return decodeNumberScalar(v)
		case "float":
			return yamlDouble(v)
		case "bool":
			return matchYAMLBoolean(v), nil
		case "null":
			return nil, nil
		}
		return v, nil
	}
	tag = strings.TrimPrefix(strings.TrimPrefix(tag, "tag:yaml.org,2002:"), "!!")
	tag, _, _ = strings.Cut(tag, ",")
	switch {
	case tag == "binary":
		return decodeBinary(strings.TrimSpace(v))
	case tag == "bool":
		if b := matchYAMLBoolean(v); b != nil {
			return b, nil
		}
	case v != "" && tag == "int":
		return decodeNumberScalar(v)
	case v != "" && tag == "float":
		return yamlDouble(v)
	case v != "" && tag == "null":
		return nil, nil
	}
	return v, nil
}

// matchYAMLBoolean mirrors YAMLParser._matchYAMLBoolean; it returns nil (Java null) for other words.
func matchYAMLBoolean(v string) any {
	switch len(v) {
	case 1:
		switch v[0] {
		case 'y', 'Y':
			return true
		case 'n', 'N':
			return false
		}
	case 2:
		if strings.EqualFold(v, "no") {
			return false
		}
		if strings.EqualFold(v, "on") {
			return true
		}
	case 3:
		if strings.EqualFold(v, "yes") {
			return true
		}
		if strings.EqualFold(v, "off") {
			return false
		}
	case 4:
		if strings.EqualFold(v, "true") {
			return true
		}
	case 5:
		if strings.EqualFold(v, "false") {
			return false
		}
	}
	return nil
}

func yamlDouble(v string) (any, error) {
	clean := v
	if strings.Contains(v, "_") {
		clean = strings.ReplaceAll(strings.TrimPrefix(v, "+"), "_", "")
	}
	if len(clean) > maxNumberLength {
		return nil, &SyntaxError{Msg: "Number value length exceeds the maximum allowed (1000)"}
	}
	// Double.parseDouble accepts the decimal forms matched by the FLOAT resolver, but not ".inf", ".nan" or base 60.
	if strings.ContainsAny(clean, ":nN") || strings.Contains(strings.ToLower(clean), "inf") {
		return nil, &SyntaxError{Msg: "Malformed numeric value '" + v + "'"}
	}
	f, err := strconv.ParseFloat(clean, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil, &SyntaxError{Msg: "Malformed numeric value '" + v + "'"}
	}
	return f, nil
}

// decodeNumberScalar mirrors YAMLParser._decodeNumberScalar and the number typing of _parseNumericValue.
func decodeNumberScalar(v string) (any, error) {
	i, neg := 0, false
	switch v[0] {
	case '-':
		neg, i = true, 1
	case '+':
		if len(v) == 1 {
			return v, nil
		}
		i = 1
	}
	if i == len(v) {
		return v, nil
	}
	if v[i] == '0' {
		i++
		if i == len(v) {
			return int32(0), nil
		}
		switch v[i] {
		case 'b', 'B':
			return decodeRadix(v[i+1:], 2, neg, 31, 63, true)
		case 'x', 'X':
			return decodeRadix(v[i+1:], 16, neg, 7, 15, false)
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '_':
			return decodeRadix(v[i:], 8, neg, 10, 21, false)
		}
		return v, nil
	}
	underscores := false
	for ; i < len(v); i++ {
		if v[i] == '_' {
			underscores = true
		} else if v[i] < '0' || v[i] > '9' {
			return v, nil
		}
	}
	clean := v
	if underscores {
		clean = strings.ReplaceAll(strings.TrimPrefix(v, "+"), "_", "")
		if clean == "" || clean == "-" {
			return nil, &SyntaxError{Msg: "Invalid number ('" + v + "')"}
		}
	}
	n := len(clean)
	if neg {
		n--
	}
	if n > maxNumberLength {
		return nil, &SyntaxError{Msg: "Number value length exceeds the maximum allowed (1000)"}
	}
	switch {
	case n <= 9:
		x, _ := strconv.ParseInt(clean, 10, 32)
		return int32(x), nil
	case n <= 18:
		x, _ := strconv.ParseInt(clean, 10, 64)
		if n == 10 && x >= -2147483648 && x <= 2147483647 {
			return int32(x), nil
		}
		return x, nil
	}
	b, _ := new(big.Int).SetString(strings.TrimPrefix(clean, "+"), 10)
	if n == 19 && b.BitLen() <= 63 {
		return b.Int64(), nil
	}
	return b, nil
}

// decodeRadix mirrors _decodeNumberIntBinary/Octal/Hex: the Java type depends on the number of digits.
func decodeRadix(digits string, base int, neg bool, intDigits, longDigits int, binary bool) (any, error) {
	clean := strings.ReplaceAll(digits, "_", "")
	n := len(clean)
	invalid := &SyntaxError{Msg: "Invalid number"}
	switch {
	case n <= intDigits:
		x, err := strconv.ParseInt(clean, base, 32)
		if err != nil {
			return nil, invalid
		}
		if neg {
			x = -x
		}
		return int32(x), nil
	case n <= longDigits:
		x, err := strconv.ParseInt(clean, base, 64)
		if err != nil {
			return nil, invalid
		}
		checkIfInt := (binary && n == 32) || (base == 16 && n == 8)
		if neg {
			x = -x
			if checkIfInt && x >= -2147483648 {
				return int32(x), nil
			}
			return x, nil
		}
		if checkIfInt && x < 2147483647 {
			return int32(x), nil
		}
		return x, nil
	}
	b, ok := new(big.Int).SetString(clean, base)
	if !ok {
		return nil, invalid
	}
	if neg {
		b.Neg(b)
	}
	return b, nil
}

// decodeBinary mirrors Base64Variants.MIME.decode: whitespace is skipped, padding is required.
func decodeBinary(v string) (any, error) {
	clean := strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, v)
	b, err := base64.StdEncoding.DecodeString(clean)
	if err != nil {
		return nil, &SyntaxError{Msg: "Cannot decode base64 binary value: " + err.Error()}
	}
	return b, nil
}
