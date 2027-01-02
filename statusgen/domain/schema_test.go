package domain

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// schemaKeys are the JSON Schema keywords that the published schema uses and that accepts knows. Any
// other one fails the test, so the schema cannot ask for something nobody checks here.
var schemaKeys = []string{"$schema", "$id", "title", "description", "$defs", "$ref", "type", "const", "enum", "minimum",
	"required", "properties", "additionalProperties", "items", "pattern",
	"minItems", "maxItems"}

func readSchema(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../schemas/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func onlyKnownKeys(t *testing.T, node map[string]any) {
	t.Helper()
	for k, v := range node {
		if !slices.Contains(schemaKeys, k) {
			t.Fatalf("the schema uses %q, which this test does not check", k)
		}
		switch sub, _ := v.(map[string]any); k {
		case "properties", "$defs":
			for _, p := range sub {
				onlyKnownKeys(t, p.(map[string]any))
			}
		case "items":
			onlyKnownKeys(t, sub)
		}
	}
}

func accepts(root map[string]any, raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	return fits(root, root, v, "$")
}

func fits(root, n map[string]any, v any, at string) error {
	if ref, ok := n["$ref"].(string); ok {
		def := root["$defs"].(map[string]any)[strings.TrimPrefix(ref, "#/$defs/")]
		return fits(root, def.(map[string]any), v, at)
	}
	kind := map[reflect.Kind]string{reflect.Map: "object", reflect.Slice: "array", reflect.String: "string", reflect.Float64: "integer",
		reflect.Bool: "boolean"}[reflect.ValueOf(v).Kind()]
	if want, ok := n["type"]; ok && want != kind {
		return fmt.Errorf("%s: %s, want %v", at, kind, want)
	}
	if c, ok := n["const"]; ok && c != v {
		return fmt.Errorf("%s: %v, want %v", at, v, c)
	}
	if e, ok := n["enum"].([]any); ok && !slices.Contains(e, v) {
		return fmt.Errorf("%s: %v is not one of %v", at, v, e)
	}
	switch v := v.(type) {
	case float64:
		if low, ok := n["minimum"].(float64); v != float64(int64(v)) || ok && v < low {
			return fmt.Errorf("%s: %v", at, v)
		}
	case string:
		if p, ok := n["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(v) {
			return fmt.Errorf("%s: %q", at, v)
		}
	case []any:
		low, _ := n["minItems"].(float64)
		if high, ok := n["maxItems"].(float64); len(v) < int(low) || ok && len(v) > int(high) {
			return fmt.Errorf("%s: %d items", at, len(v))
		}
		for _, x := range v {
			if err := fits(root, n["items"].(map[string]any), x, at+"[]"); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, k := range n["required"].([]any) {
			if _, ok := v[k.(string)]; !ok {
				return fmt.Errorf("%s: no %s", at, k)
			}
		}
		for k, x := range v {
			p, ok := n["properties"].(map[string]any)[k].(map[string]any)
			if !ok {
				return fmt.Errorf("%s: unknown %s", at, k)
			}
			if err := fits(root, p, x, at+"."+k); err != nil {
				return err
			}
		}
	}
	return nil
}
