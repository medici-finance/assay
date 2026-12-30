package contract

// This is the subset of JSON Schema the three contracts use, applied to a value decoded from
// YAML. A keyword it does not implement is a red test, never silently ignored.
import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// schemaNode is a parsed schema (object) plus the raw map for keyword coverage.
type schemaNode struct {
	raw map[string]any
}

func parseSchema(b []byte) (*schemaNode, error) {
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil { // JSON is a subset of YAML; reuse the one decoder.
		return nil, err
	}
	return &schemaNode{raw: m}, nil
}

// schemaKeywords is the closed set of keywords this validator implements. The
// coverage test asserts the committed schema uses no keyword outside it.
var schemaKeywords = map[string]bool{
	"$schema": true, "$id": true, "title": true, "description": true,
	"type": true, "const": true, "enum": true, "required": true,
	"properties": true, "additionalProperties": true, "items": true,
	"minItems": true, "maxItems": true, "minimum": true, "pattern": true,
	"if": true, "then": true, "else": true, "not": true,
}

// validateValue validates v against schema, returning human-readable violations
// each prefixed with the JSON-pointer-ish path to the offending value.
func validateValue(schema *schemaNode, v any, path string) []string {
	return validateNode(schema.raw, v, path)
}

func validateNode(node map[string]any, v any, path string) []string {
	var out []string
	label := path
	if label == "" {
		label = "(root)"
	}

	// Conditional shape constraints used by effect-free human decision nodes.
	if condition, ok := node["if"].(map[string]any); ok {
		branch := "else"
		if len(validateNode(condition, v, path)) == 0 {
			branch = "then"
		}
		if selected, ok := node[branch].(map[string]any); ok {
			out = append(out, validateNode(selected, v, path)...)
		}
	}
	if forbidden, ok := node["not"].(map[string]any); ok && len(validateNode(forbidden, v, path)) == 0 {
		out = append(out, fmt.Sprintf("%s: matches forbidden schema", label))
	}

	// type
	if t, ok := node["type"]; ok && !typeMatches(t, v) {
		out = append(out, fmt.Sprintf("%s: wrong type (want %s, got %s)", label, typeWant(t), goTypeName(v)))
		// A wrong type makes the sub-keyword checks below meaningless; stop here.
		return out
	}

	// const
	if c, ok := node["const"]; ok && !scalarEqual(c, v) {
		out = append(out, fmt.Sprintf("%s: must equal %v", label, c))
	}

	// enum
	if e, ok := node["enum"].([]any); ok {
		matched := false
		for _, cand := range e {
			if scalarEqual(cand, v) {
				matched = true
				break
			}
		}
		if !matched {
			out = append(out, fmt.Sprintf("%s: %v is not one of the allowed values %v", label, v, e))
		}
	}

	// minimum (numeric only) — the inclusive lower bound. Applied only to a value
	// that is actually numeric; a wrong type already returned above.
	if mn, ok := node["minimum"]; ok {
		if want, wantOK := numericValue(mn); wantOK {
			if got, gotOK := numericValue(v); gotOK && got < want {
				out = append(out, fmt.Sprintf("%s: %v is below the minimum %v", label, v, mn))
			}
		}
	}

	// pattern (string only)
	if p, ok := node["pattern"].(string); ok {
		if sv, isStr := v.(string); isStr {
			if re, err := regexp.Compile(p); err == nil && !re.MatchString(sv) {
				out = append(out, fmt.Sprintf("%s: %q does not match required pattern %s", label, sv, p))
			}
		}
	}

	// object keywords
	if m, isObj := v.(map[string]any); isObj {
		out = append(out, validateObject(node, m, path)...)
	}

	// array keywords
	if arr, isArr := v.([]any); isArr {
		if limit, ok := numericValue(node["maxItems"]); ok && float64(len(arr)) > limit {
			out = append(out, fmt.Sprintf("%s: array has %d items, maximum is %v", label, len(arr), limit))
		}
		out = append(out, validateArray(node, arr, path)...)
	}

	return out
}

func validateObject(node map[string]any, m map[string]any, path string) []string {
	var out []string

	if req, ok := node["required"].([]any); ok {
		for _, rk := range req {
			key, _ := rk.(string)
			if _, present := m[key]; !present {
				out = append(out, fmt.Sprintf("%s: missing required key %q", joinPath(path, ""), key))
			}
		}
	}

	props, _ := node["properties"].(map[string]any)
	// additionalProperties: only the boolean form is used by this schema.
	addlAllowed := true
	if ap, ok := node["additionalProperties"].(bool); ok {
		addlAllowed = ap
	}

	// stable key order for deterministic messages
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sub, defined := props[k]
		if !defined {
			if !addlAllowed {
				out = append(out, fmt.Sprintf("%s: unknown key %q is not allowed here", joinPath(path, k), k))
			}
			continue
		}
		subMap, _ := sub.(map[string]any)
		out = append(out, validateNode(subMap, m[k], joinPath(path, k))...)
	}
	return out
}

func validateArray(node map[string]any, arr []any, path string) []string {
	var out []string
	if mi, ok := node["minItems"]; ok {
		if n := toInt(mi); len(arr) < n {
			out = append(out, fmt.Sprintf("%s: needs at least %d item(s), got %d", joinPath(path, ""), n, len(arr)))
		}
	}
	if items, ok := node["items"].(map[string]any); ok {
		for i, el := range arr {
			out = append(out, validateNode(items, el, fmt.Sprintf("%s[%d]", joinPath(path, ""), i))...)
		}
	}
	return out
}

// typeMatches reports whether v satisfies a schema `type` (a string or a list of
// strings — the union form).
func typeMatches(t any, v any) bool {
	switch tv := t.(type) {
	case string:
		return jsonTypeMatch(tv, v)
	case []any:
		for _, one := range tv {
			if s, ok := one.(string); ok && jsonTypeMatch(s, v) {
				return true
			}
		}
		return false
	}
	return false
}

func jsonTypeMatch(name string, v any) bool {
	switch name {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "integer":
		switch v.(type) {
		case int, int64:
			return true
		}
		return false
	case "number":
		switch v.(type) {
		case int, int64, float64:
			return true
		}
		return false
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	}
	return false
}

func typeWant(t any) string {
	switch tv := t.(type) {
	case string:
		return tv
	case []any:
		parts := make([]string, 0, len(tv))
		for _, one := range tv {
			if s, ok := one.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " or ")
	}
	return fmt.Sprintf("%v", t)
}

func goTypeName(v any) string {
	if v == nil {
		return "null"
	}
	switch v.(type) {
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

// scalarEqual compares two scalars across the int/int64/float64 spread YAML and
// JSON decode numbers into, and by value for strings/bools.
func scalarEqual(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	an, aok := numericValue(a)
	bn, bok := numericValue(b)
	if aok && bok {
		return an == bn
	}
	return false
}

func numericValue(v any) (float64, bool) {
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

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func joinPath(path, key string) string {
	switch {
	case path == "" && key == "":
		return "(root)"
	case path == "":
		return key
	case key == "":
		return path
	default:
		return path + "." + key
	}
}
