package board

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// A small JSON-schema check, for documents read as YAML. The keywords it knows are the ones the embedded schemas use.

type schema map[string]any

func parseSchema(raw []byte) (schema, error) {
	var s map[string]any // not a schema: the decoder would give the inner maps that type too
	err := yaml.Unmarshal(raw, &s)
	return s, err
}

func (s schema) sub(key string) (schema, bool) {
	m, ok := s[key].(map[string]any)
	return m, ok
}

// faults are the ways a value breaks the schema; at is where the value stands in its document, "" for the top.
func (s schema) faults(v any, at string) (out []string) {
	label := at
	if label == "" {
		label = "(root)"
	}
	bad := func(format string, a ...any) { out = append(out, label+": "+fmt.Sprintf(format, a...)) }
	if when, ok := s.sub("if"); ok {
		branch := "else"
		if len(when.faults(v, at)) == 0 {
			branch = "then"
		}
		if then, ok := s.sub(branch); ok {
			out = then.faults(v, at)
		}
	}
	if never, ok := s.sub("not"); ok && len(never.faults(v, at)) == 0 {
		bad("matches forbidden schema")
	}
	if t, ok := s["type"]; ok {
		want := []string{}
		names, several := t.([]any)
		if !several {
			names = []any{t}
		}
		for _, n := range names {
			if n, ok := n.(string); ok {
				want = append(want, n)
			}
		}
		if got := jsonType(v); !in(got, want...) && !(got == "integer" && in("number", want...)) {
			bad("wrong type (want %s, got %s)", strings.Join(want, " or "), got)
			return out
		}
	}
	if c, ok := s["const"]; ok && !sameScalar(c, v) {
		bad("must equal %v", c)
	}
	if e, ok := s["enum"].([]any); ok && !slices.ContainsFunc(e, func(c any) bool { return sameScalar(c, v) }) {
		bad("%v is not one of the allowed values %v", v, e)
	}
	least, limited := number(s["minimum"])
	if got, ok := number(v); limited && ok && got < least {
		bad("%v is below the minimum %v", v, s["minimum"])
	}
	if text, ok := v.(string); ok {
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(text) {
			bad("%q does not match required pattern %s", text, p)
		}
	}
	switch v := v.(type) {
	case map[string]any:
		out = append(out, s.keyFaults(v, at, bad)...)
	case []any:
		if most, ok := number(s["maxItems"]); ok && float64(len(v)) > most {
			bad("array has %d items, maximum is %v", len(v), most)
		}
		if least, _ := number(s["minItems"]); len(v) < int(least) {
			bad("needs at least %d item(s), got %d", int(least), len(v))
		}
		if items, ok := s.sub("items"); ok {
			for i, e := range v {
				out = append(out, items.faults(e, fmt.Sprintf("%s[%d]", label, i))...)
			}
		}
	}
	return out
}

func (s schema) keyFaults(m map[string]any, at string, bad func(string, ...any)) (out []string) {
	required, _ := s["required"].([]any)
	for _, k := range required {
		if key, _ := k.(string); !has(m, key) {
			bad("missing required key %q", key)
		}
	}
	known, _ := s.sub("properties")
	for _, k := range slices.Sorted(maps.Keys(m)) {
		here := k
		if at != "" {
			here = at + "." + k
		}
		if want, ok := known.sub(k); ok {
			out = append(out, want.faults(m[k], here)...)
		} else if s["additionalProperties"] == false && !has(known, k) {
			out = append(out, fmt.Sprintf("%s: unknown key %q is not allowed here", here, k))
		}
	}
	return out
}

func has(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case int, int64:
		return "integer"
	case float64:
		return "number"
	case bool:
		return "boolean"
	}
	return reflect.TypeOf(v).String()
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func sameScalar(a, b any) bool {
	x, ok := number(a)
	y, ok2 := number(b)
	return ok && ok2 && x == y || reflect.DeepEqual(a, b)
}
