package rules

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The published schemas and lint ask the same of a brief: which keys it must have and which values
// a closed set holds. An optional key that only lint knows is no fault: the schemas allow any other key.
func TestPublishedSchemas(t *testing.T) {
	type property struct {
		Enum  []string
		Const string
	}
	for _, v := range []string{"brief-v1", "brief-v2", "brief-v3", "brief-v4"} {
		raw, err := os.ReadFile("../../schemas/" + v + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Required   []string
			Properties map[string]property
		}
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		left := maps.Clone(s.Properties)
		for _, f := range briefFields {
			if f.from > v {
				continue
			}
			p, there := s.Properties[f.key]
			delete(left, f.key)
			must := f.must || f.when != nil && f.key != "gate-why" && f.when(meta{"schema": v})
			if !there && !must {
				continue
			}
			if must != slices.Contains(s.Required, f.key) {
				t.Errorf("%s and lint disagree on whether %q must be there", v, f.key)
			}
			if f.key == "schema" {
				if p.Const != v {
					t.Errorf("%s says it is %q", v, p.Const)
				}
			} else if !slices.Equal(p.Enum, f.enum) {
				t.Errorf("%s allows %q in %q, lint %q", v, p.Enum, f.key, f.enum)
			}
		}
		delete(left, "consumers") // read from the text by refs.go
		delete(left, "feathers")  // reserved
		delete(left, "checks")    // read by fact.DecodeChecks, see below
		for k := range left {
			t.Errorf("%s has %q, which lint does not know", v, k)
		}
	}
}

type shape struct {
	Type       any
	Required   []string
	Properties map[string]*shape
	Items      *shape
	Enum       []string
	Extra      *bool `json:"additionalProperties"`
}

// same names every key, type or value on which the published shape and the one read by the code differ.
func (want *shape) same(t *testing.T, at string, got *shape) {
	if want == nil || got == nil {
		if want != got {
			t.Errorf("%s: published %v, read %v", at, got != nil, want != nil)
		}
		return
	}
	kind := got.Type
	if l, ok := kind.([]any); ok { // a key without a value is no key
		kind = slices.DeleteFunc(l, func(x any) bool { return x == "null" })[0]
	}
	sorted := func(l []string) []string { return slices.Sorted(slices.Values(l)) }
	if kind != want.Type || !slices.Equal(sorted(got.Required), sorted(want.Required)) || !slices.Equal(sorted(got.Enum), sorted(want.Enum)) ||
		(got.Extra != nil && !*got.Extra) != (want.Properties != nil) {
		t.Errorf("%s: published %+v, read %+v", at, got, want)
	}
	for k := range want.Properties {
		if got.Properties[k] == nil {
			t.Errorf("%s.%s is read and not published", at, k)
		}
	}
	for k, p := range got.Properties {
		if want.Properties[k] == nil {
			t.Errorf("%s.%s is published and nobody reads it", at, k)
			continue
		}
		want.Properties[k].same(t, at+"."+k, p)
	}
	want.Items.same(t, at+"[]", got.Items)
}

func shapeOfField(f field) *shape {
	in := &shape{Type: "string", Enum: f.enum}
	switch f.kind {
	case flag:
		in.Type = "boolean"
	case objs:
		in = &shape{Type: "object", Properties: map[string]*shape{}}
		for _, s := range f.sub {
			in.Properties[s.key] = shapeOfField(s)
			if s.must {
				in.Required = append(in.Required, s.key)
			}
		}
	}
	if f.kind == strs || f.kind == objs {
		return &shape{Type: "array", Items: in}
	}
	return in
}

// shapeOfType reads the struct that a strict decoder fills. sets are the values lint allows.
func shapeOfType(rt reflect.Type, at string, sets map[string][]string) *shape {
	switch rt.Kind() {
	case reflect.Slice:
		return &shape{Type: "array", Items: shapeOfType(rt.Elem(), at, sets)}
	case reflect.Struct:
		s := &shape{Type: "object", Properties: map[string]*shape{}}
		for i := range rt.NumField() {
			name, opts, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			s.Properties[name] = shapeOfType(rt.Field(i).Type, at+"."+name, sets)
			if opts != "omitempty" {
				s.Required = append(s.Required, name)
			}
		}
		return s
	}
	return &shape{Type: rt.Kind().String(), Enum: sets[at]}
}

// The newest schema describes checks, files and holds exactly as the code reads them. The values of
// needs, kind and op belong to the packages that act on them, and their tests compare those.
func TestPublishedChecksFilesAndHolds(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/brief-v4.json")
	if err != nil {
		t.Fatal(err)
	}
	var s shape
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	p := s.Properties
	check := p["checks"].Items
	want := shapeOfType(reflect.TypeFor[[]fact.Check](), "checks", map[string][]string{
		"checks.class":       slices.Collect(maps.Keys(classEnv)),
		"checks.tags":        slices.Concat(checkTags, shells),
		"checks.needs":       check.Properties["needs"].Items.Enum,
		"checks.expect.kind": check.Properties["expect"].Items.Properties["kind"].Enum,
		"checks.expect.op":   check.Properties["expect"].Items.Properties["op"].Enum,
	})
	want.same(t, "checks", p["checks"])
	for _, key := range []string{"files", "holds"} {
		i := slices.IndexFunc(briefFields, func(f field) bool { return f.key == key })
		shapeOfField(briefFields[i]).same(t, key, p[key])
	}
}

// A pattern of the newest schema refuses what lint refuses, on examples of each.
func TestPublishedPatterns(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/brief-v4.json")
	if err != nil {
		t.Fatal(err)
	}
	type property struct {
		Pattern string
		Items   *property
	}
	var s struct{ Properties map[string]property }
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	for key, cases := range map[string]map[string]bool{
		"id": {"0b8f2f0e-6f0e-4b52-9a56-0f6f3b1c2d3e": true, "0b8f2f0e-6f0e-1b52-9a56-0f6f3b1c2d3e": false, "0b8f2f0e-6f0e-4b52-7a56-0f6f3b1c2d3e": false, "": false},
		"requires-milestones": {"alpha:m-01@1": true, "app:alpha:m-01@12": true, "acme:app:alpha:m-01@1": true, "alpha:m-01": false,
			"alpha:m-01@0": false, "alpha:b-01@1": false, "x:acme:app:alpha:m-01@1": false},
		"homed-in": {"acme/app": true, "app": false, "acme/app/x": false},
	} {
		p, f := s.Properties[key], briefFields[slices.IndexFunc(briefFields, func(f field) bool { return f.key == key })]
		if p.Items != nil {
			p = *p.Items
		}
		re := regexp.MustCompile(p.Pattern)
		for text, good := range cases {
			if re.MatchString(text) != good || f.is(text) != good {
				t.Errorf("%s %q: schema %v, lint %v, want %v", key, text, re.MatchString(text), f.is(text), good)
			}
		}
	}
	re := regexp.MustCompile(s.Properties["brief"].Pattern)
	for text, good := range map[string]bool{"acme:app:alpha:b-01": true, "acme:app:alpha:b-01a": true, "alpha:b-01": false, "acme:app:alpha:01": false, "acme:app:alpha:b-01@2": false} {
		r, ok := tree.ParseRef(text)
		read := ok && r.Cell != "" && r.ID != "" && r.Rev == 0 && strings.Contains(text, ":b-")
		if re.MatchString(text) != good || read != good {
			t.Errorf("brief %q: schema %v, reader %v (%+v), want %v", text, re.MatchString(text), read, r, good)
		}
	}
}
