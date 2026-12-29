package readercaps_test

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/readercaps"
)

// regression: #4531
func TestReaderCapsCompat(t *testing.T) {
	raw, err := os.ReadFile("testdata/conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name          string
		Advertisement json.RawMessage
		Requirements  json.RawMessage
		Observation   readercaps.ObservationState
		Want          readercaps.State
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("fixtures: %v", err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			a, err := readercaps.DecodeAdvertisement(c.Advertisement)
			if err != nil {
				t.Fatal(err)
			}
			r, err := readercaps.DecodeRequirements(c.Requirements)
			if err != nil {
				t.Fatal(err)
			}
			if got := readercaps.Assess(r, readercaps.Observation{State: c.Observation, Advertisement: a}); got.State != c.Want {
				t.Fatalf("got %+v want %s", got, c.Want)
			}
		})
	}
	valid := `{"schema":"reader-requirements-v1","required":[]}`
	for _, bad := range []string{
		`{"schema":"reader-requirements-v2","required":[]}`,
		`{"schema":"reader-requirements-v1"}`,
		`{"schema":"reader-requirements-v1","required":null}`,
		`{"schema":"reader-requirements-v1","required":[],"required":[]}`,
		`{"schema":"reader-requirements-v1","required":[],"optional":["must-not-hide"]}`,
		valid + valid,
		`{"schema":"reader-requirements-v1","required":[{"operation":"syntax","schemas":[],"semantics":null}]}`,
		`{"schema":"reader-requirements-v1","required":[{"operation":"syntax","schemas":[],"semantics":[]},{"operation":"syntax","schemas":[],"semantics":[]}]}`,
	} {
		if _, err := readercaps.DecodeRequirements([]byte(bad)); err == nil {
			t.Errorf("accepted malformed requirements: %s", bad)
		}
	}
	legacy, _ := readercaps.DecodeRequirements([]byte(valid))
	if got := readercaps.Assess(legacy, readercaps.Observation{}); got.State != readercaps.Supported {
		t.Fatal(got)
	}
	need := readercaps.Requirements{Schema: readercaps.RequirementsSchema, Required: []readercaps.Operation{{Operation: "dispatch", Schemas: []string{}, Semantics: []string{"milestone-acceptance-v1"}}}}
	for _, state := range []readercaps.ObservationState{"", readercaps.Missing, readercaps.Unreadable, readercaps.Malformed, readercaps.Stale, "future"} {
		if got := readercaps.Assess(need, readercaps.Observation{State: state}); got.State != readercaps.CouldNotCheck {
			t.Errorf("%s: %+v", state, got)
		}
	}
	if got := readercaps.Assess(need, readercaps.Observation{State: readercaps.Current}); got.State != readercaps.CouldNotCheck {
		t.Fatal(got)
	}
}

// regression: #4531
func TestReaderCapsBoundary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range tree.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "bytes", "encoding/json", "fmt", "io", "strings":
			default:
				t.Errorf("pure readercaps imports %s in %s", name, file)
			}
		}
	}
	cmd := exec.Command("go", "list", "-deps", "-json", ".")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var p struct {
			ImportPath string
			Standard   bool
			Error      any
		}
		err := d.Decode(&p)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if p.Error != nil || !p.Standard && p.ImportPath != "github.com/medici-finance/assay/statusgen/readercaps" || p.ImportPath == "net/http" || p.ImportPath == "os/exec" {
			t.Errorf("forbidden closure: %+v", p)
		}
	}
}

// regression: #4947
func TestReaderCapsDiagnostic(t *testing.T) {
	raw := "operation: bad\x1b[31m\nline\r\u202e" + strings.Repeat("x", 3*readercaps.DiagnosticLimit)
	got := readercaps.Diagnostic(raw)
	if len(got) > readercaps.DiagnosticLimit || !strings.Contains(got, "[truncated]") {
		t.Fatalf("diagnostic bound failed: %d bytes", len(got))
	}
	for _, b := range []byte(got) {
		if b < 0x20 || b > 0x7e {
			t.Fatal("diagnostic retained a non-printable/non-ASCII byte")
		}
	}
	if !strings.HasPrefix(got, "operation: bad") || readercaps.Diagnostic(got) != got {
		t.Fatal("safe diagnosis lost context or is not idempotent")
	}
}

// The published schema has the keys that the decoder reads, and asks for all of them as it does.
func TestPublishedSchema(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/reader-capabilities-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	type shape struct {
		Required             []string
		AdditionalProperties bool
		Properties           map[string]struct {
			Const string
			Items *shape
		}
	}
	var s struct{ Then, Else shape }
	s.Then.AdditionalProperties, s.Else.AdditionalProperties = true, true
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		got  *shape
		read reflect.Type
	}{
		{"reader-capabilities-v1", &s.Then, reflect.TypeFor[readercaps.Advertisement]()},
		{"reader-requirements-v1", &s.Else, reflect.TypeFor[readercaps.Requirements]()},
		{"operations", s.Then.Properties["operations"].Items, reflect.TypeFor[readercaps.Operation]()},
		{"required", s.Else.Properties["required"].Items, reflect.TypeFor[readercaps.Operation]()},
	} {
		var want []string
		for i := range c.read.NumField() {
			want = append(want, c.read.Field(i).Tag.Get("json"))
		}
		slices.Sort(want)
		slices.Sort(c.got.Required)
		if keys := slices.Sorted(maps.Keys(c.got.Properties)); c.got.AdditionalProperties || !slices.Equal(keys, want) || !slices.Equal(c.got.Required, want) {
			t.Errorf("%s: published %q, required %q, read %q", c.name, keys, c.got.Required, want)
		}
		if p, ok := c.got.Properties["schema"]; ok && p.Const != c.name {
			t.Errorf("%s is published as %q", c.name, p.Const)
		}
	}
}
