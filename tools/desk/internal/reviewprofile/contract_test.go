package reviewprofile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

func TestMain(m *testing.M) { os.Exit(gitquiet.Run(m)) }

const (
	perfCase = "cases/perf-alloc-regression/"
	archCase = "cases/arch-adapter-boundary/"
)

// TestAssessmentContract is the brief's Verify row 1: the frozen kit replays
// offline against its independent expected results, every refusal class fires,
// unknown usage stays unknown, packets withhold labels and later repairs, and
// the committed schema matches the Go reader.
//
// regression: F-review-assessment
func TestAssessmentContract(t *testing.T) {
	t.Run("kit replays offline against independent expected results", func(t *testing.T) {
		results, err := Replay(os.DirFS("testdata"), "kit.json")
		if err != nil {
			t.Fatalf("replay: %v", err)
		}
		classes := map[string]bool{}
		for _, r := range results {
			if !r.Match {
				t.Errorf("case %s: %v", r.CaseID, r.Mismatches)
			}
			classes[r.Class] = true
		}
		for _, c := range []string{"positive", "negative", "transition"} {
			if !classes[c] {
				t.Errorf("the kit has no %s case", c)
			}
		}
	})

	t.Run("assessment refusals", testAssessmentRefusals)
	t.Run("replay binding refusals", testReplayBinding)
	t.Run("packet withholds labels and later repairs", testPacketWithholds)
	t.Run("unknown usage stays unknown", testUnknownUsage)
	t.Run("schema file matches the reader", testSchemaFile)
	t.Run("manifest digest matches the spec vector", testDigestVector)
	t.Run("unknown field names are deterministic", testUnknownFieldOrder)
	t.Run("package stays pure", testPureImports)
	t.Run("finding lanes are review-finding-v1 lanes", func(t *testing.T) {
		want := []string{deskkit.LaneCorrectness.Name, deskkit.LaneSecurity.Name, deskkit.LaneFactCheck.Name, deskkit.LaneFailFirst.Name}
		if !reflect.DeepEqual(Lanes, want) {
			t.Fatalf("Lanes = %v, deskkit lanes = %v", Lanes, want)
		}
	})
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodedAssessment(t *testing.T, name string) Assessment {
	t.Helper()
	a, err := DecodeAssessment(fixture(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return a
}

func decodedPacket(t *testing.T, name string) Packet {
	t.Helper()
	p, err := DecodePacket(fixture(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return p
}

// encode re-marshals a typed value, refreshing the manifest digest so a
// mutation exercises the rule it targets and not the digest check.
func encode(t *testing.T, a Assessment) []byte {
	t.Helper()
	a.Context.ManifestDigest = ManifestDigest(a.Context)
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mutateJSON edits the generic JSON form, for shape mutations the typed form
// cannot express.
func mutateJSON(t *testing.T, raw []byte, edit func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func wantKind(t *testing.T, name string, err error, kind ErrorKind) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: accepted, want %s refusal", name, kind)
		return
	}
	if got := KindOf(err); got != kind {
		t.Errorf("%s: refusal kind %q (%v), want %s", name, got, err, kind)
		return
	}
	t.Logf("%s: %v", name, err)
}

func testAssessmentRefusals(t *testing.T) {
	perfRaw := fixture(t, perfCase+"assessment.json")
	typed := []struct {
		name string
		kind ErrorKind
		edit func(*Assessment)
	}{
		{"blocking authority", ErrInvalid, func(a *Assessment) { a.Authority = "blocking" }},
		{"short head revision", ErrInvalid, func(a *Assessment) { a.Subject.Head = "2222222" }},
		{"same base and head", ErrInvalid, func(a *Assessment) { a.Subject.Head = a.Subject.Base }},
		{"unknown trigger", ErrInvalid, func(a *Assessment) { a.Context.Trigger = "nightly" }},
		{"contract source off contract revision", ErrInvalid, func(a *Assessment) { a.Context.Sources[1].Revision = a.Subject.Head }},
		{"stale source with complete coverage", ErrInvalid, func(a *Assessment) { a.Context.Sources[0].Freshness = "stale" }},
		{"unpinned run input", ErrInvalid, func(a *Assessment) { a.Run.Pricing = "" }},
		{"no routing reason", ErrInvalid, func(a *Assessment) { a.Applicability.Reason = " " }},
		{"conclusion without reasons", ErrInvalid, func(a *Assessment) { a.Conclusion.Reasons = []string{} }},
		{"no-justified-alternative over a recorded opportunity", ErrInvalid, func(a *Assessment) { a.Conclusion.Value = "no-justified-alternative" }},
		{"architecture conclusion on a performance profile", ErrInvalid, func(a *Assessment) { a.Conclusion.Value = "advances" }},
		{"cannot-assess with complete coverage", ErrInvalid, func(a *Assessment) { a.Conclusion.Value = "cannot-assess" }},
		{"not-assessed while applicable", ErrInvalid, func(a *Assessment) { a.Conclusion.Value = "not-assessed" }},
		{"unsupported profile with observations", ErrInvalid, func(a *Assessment) {
			a.Applicability.Status = "unsupported"
			a.Conclusion.Value = "not-assessed"
		}},
		{"measurement without a benchmark workload", ErrInvalid, func(a *Assessment) { a.Run.Workload = "none" }},
		{"measurement off the subject revisions", ErrInvalid, func(a *Assessment) {
			a.Observations[0].Evidence[0].Revision = "cccccccccccccccccccccccccccccccccccccccc"
		}},
		{"observation without evidence", ErrInvalid, func(a *Assessment) { a.Observations[2].Evidence = []EvidenceRef{} }},
		{"design opportunity without an alternative", ErrInvalid, func(a *Assessment) { a.Observations[2].Alternative = nil }},
		{"alternative without a validation plan", ErrInvalid, func(a *Assessment) { a.Observations[2].Alternative.ValidationPlan = "" }},
		{"budget violation without a budget", ErrInvalid, func(a *Assessment) { a.Observations[1].Budget = nil }},
		{"budget not exceeded", ErrInvalid, func(a *Assessment) { a.Observations[1].Budget.Observed = 1200 }},
		{"budget on a regression", ErrInvalid, func(a *Assessment) {
			b := *a.Observations[1].Budget
			a.Observations[0].Budget = &b
		}},
		{"unknown without what is missing", ErrInvalid, func(a *Assessment) {
			a.Observations[0].Kind = "unknown"
		}},
		{"missing on a known observation", ErrInvalid, func(a *Assessment) { a.Observations[0].Missing = []string{"x"} }},
		{"duplicate observation id", ErrInvalid, func(a *Assessment) { a.Observations[1].ID = "o1" }},
		{"architecture kind on a performance profile", ErrInvalid, func(a *Assessment) { a.Observations[0].Kind = "advances" }},
		{"finding on an unknown lane", ErrInvalid, func(a *Assessment) { a.Findings[0].Lane = "style" }},
		{"finding id with a slash", ErrInvalid, func(a *Assessment) { a.Findings[0].ID = "correctness/perf" }},
		{"finding naming no observation", ErrInvalid, func(a *Assessment) { a.Findings[0].Observation = "o9" }},
		{"duplicate finding identity", ErrInvalid, func(a *Assessment) { a.Findings = append(a.Findings, a.Findings[0]) }},
		{"unknown usage written as zero", ErrInvalid, func(a *Assessment) {
			zero := int64(0)
			a.Resources.WallMillis.Value = &zero
		}},
		{"observed usage without a value", ErrInvalid, func(a *Assessment) { a.Resources.Tokens.Value = nil }},
		{"unknown profile version", ErrUnsupported, func(a *Assessment) { a.Profile.Version = "2" }},
		{"unknown profile", ErrUnsupported, func(a *Assessment) { a.Profile.ID = "security" }},
	}
	for _, c := range typed {
		a := decodedAssessment(t, perfCase+"assessment.json")
		c.edit(&a)
		_, err := DecodeAssessment(encode(t, a))
		wantKind(t, c.name, err, c.kind)
	}

	arch := []struct {
		name string
		edit func(*Assessment)
	}{
		{"architecture profile without the approved architecture", func(a *Assessment) { a.Context.Sources[0].Scope = "context" }},
		{"architecture source off the architecture revision", func(a *Assessment) { a.Context.Sources[0].Revision = a.Subject.Head }},
		{"advances without an advances observation", func(a *Assessment) { a.Observations[0].Kind = "preserves" }},
		{"transition without its owner", func(a *Assessment) {
			a.Observations = append(a.Observations, Observation{ID: "o2", Kind: "transition", Statement: "s",
				Evidence: []EvidenceRef{{Ref: "r", Revision: a.Subject.Head}}, Missing: []string{},
				Transition: &Transition{RemovalCondition: "c", Decision: "d"}})
		}},
	}
	for _, c := range arch {
		a := decodedAssessment(t, archCase+"assessment.json")
		c.edit(&a)
		_, err := DecodeAssessment(encode(t, a))
		wantKind(t, c.name, err, ErrInvalid)
	}

	raw := []struct {
		name string
		kind ErrorKind
		data []byte
	}{
		{"newer schema version", ErrUnsupported, mutateJSON(t, perfRaw, func(m map[string]any) { m["schema"] = "review-assessment-v2" })},
		{"unknown field", ErrMalformed, mutateJSON(t, perfRaw, func(m map[string]any) { m["verdict"] = "approve" })},
		{"missing required field", ErrMalformed, mutateJSON(t, perfRaw, func(m map[string]any) { delete(m, "coverage") })},
		{"null run", ErrMalformed, mutateJSON(t, perfRaw, func(m map[string]any) { m["run"] = nil })},
		{"string where a number belongs", ErrMalformed, mutateJSON(t, perfRaw, func(m map[string]any) {
			m["observations"].([]any)[1].(map[string]any)["budget"].(map[string]any)["limit"] = "1200"
		})},
		{"duplicate key", ErrMalformed, bytes.Replace(perfRaw, []byte(`"authority": "advisory"`), []byte(`"authority": "advisory", "authority": "advisory"`), 1)},
		{"trailing value", ErrMalformed, append(append([]byte{}, perfRaw...), []byte(" {}")...)},
		{"tampered manifest", ErrInvalid, bytes.Replace(perfRaw, []byte(`"path": "internal/render/batch.go"`), []byte(`"path": "internal/render/other.go"`), 1)},
	}
	for _, c := range raw {
		_, err := DecodeAssessment(c.data)
		wantKind(t, c.name, err, c.kind)
	}
}

// kitFS copies the frozen kit into memory so a mutation never touches testdata.
func kitFS(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(os.DirFS("testdata"), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(os.DirFS("testdata"), p)
		m[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func testReplayBinding(t *testing.T) {
	cases := []struct {
		name string
		kind ErrorKind
		edit func(t *testing.T, m fstest.MapFS)
	}{
		{"missing candidate", ErrBinding, func(t *testing.T, m fstest.MapFS) { delete(m, archCase+"assessment.json") }},
		{"wrong candidate change", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			a := decodedAssessment(t, archCase+"assessment.json")
			a.Subject.Head = "8888888888888888888888888888888888888888"
			m[archCase+"assessment.json"].Data = encode(t, a)
		}},
		{"candidate for another case", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			m[archCase+"assessment.json"].Data = fixture(t, "cases/arch-dual-write/assessment.json")
		}},
		{"wrong contract revision", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			a := decodedAssessment(t, archCase+"assessment.json")
			a.Context.ContractRevision = "dddddddddddddddddddddddddddddddddddddddd"
			m[archCase+"assessment.json"].Data = encode(t, a)
		}},
		{"wrong source scope", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			a := decodedAssessment(t, archCase+"assessment.json")
			a.Context.Sources[1].Scope = "context"
			m[archCase+"assessment.json"].Data = encode(t, a)
		}},
		{"wrong profile version", ErrUnsupported, func(t *testing.T, m fstest.MapFS) {
			a := decodedAssessment(t, archCase+"assessment.json")
			a.Profile.Version = "2"
			m[archCase+"assessment.json"].Data = encode(t, a)
		}},
		{"wrong profile", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			m[archCase+"expected.json"].Data = mutateJSON(t, fixture(t, archCase+"expected.json"), func(e map[string]any) {
				e["profile"] = map[string]any{"id": "performance", "version": "1"}
				e["conclusion"] = "no-justified-alternative"
				e["observationKinds"] = []any{}
			})
		}},
		{"unsupported packet schema", ErrUnsupported, func(t *testing.T, m fstest.MapFS) {
			m[archCase+"packet.json"].Data = mutateJSON(t, fixture(t, archCase+"packet.json"), func(p map[string]any) { p["schema"] = "review-assessment-packet-v2" })
		}},
		{"unsupported kit schema", ErrUnsupported, func(t *testing.T, m fstest.MapFS) {
			m["kit.json"].Data = mutateJSON(t, fixture(t, "kit.json"), func(p map[string]any) { p["schema"] = "review-assessment-kit-v0" })
		}},
		{"untrusted workload", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			m["kit.json"].Data = mutateJSON(t, fixture(t, "kit.json"), func(p map[string]any) { p["benchmarks"] = []any{} })
		}},
		{"kit case escaping the kit", ErrInvalid, func(t *testing.T, m fstest.MapFS) {
			m["kit.json"].Data = bytes.Replace(fixture(t, "kit.json"), []byte(`"cases/arch-adapter-boundary/packet.json"`), []byte(`"../packet.json"`), 1)
		}},
		{"kit class disagreeing with expected", ErrBinding, func(t *testing.T, m fstest.MapFS) {
			m[archCase+"expected.json"].Data = bytes.Replace(fixture(t, archCase+"expected.json"), []byte(`"positive"`), []byte(`"negative"`), 1)
		}},
	}
	for _, c := range cases {
		m := kitFS(t)
		c.edit(t, m)
		_, err := Replay(m, "kit.json")
		wantKind(t, c.name, unwrap(err), c.kind)
	}

	m := kitFS(t)
	m[archCase+"expected.json"].Data = bytes.Replace(fixture(t, archCase+"expected.json"), []byte(`"conclusion": "advances"`), []byte(`"conclusion": "preserves"`), 1)
	results, err := Replay(m, "kit.json")
	if err != nil {
		t.Fatalf("a disagreeing expected result must be a mismatch, not a refusal: %v", err)
	}
	if results[0].Match || len(results[0].Mismatches) != 1 {
		t.Errorf("disagreeing expected result: %+v", results[0])
	}
}

func unwrap(err error) error {
	for err != nil {
		if _, ok := err.(*Error); ok {
			return err
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return err
		}
		err = u.Unwrap()
	}
	return nil
}

func testPacketWithholds(t *testing.T) {
	raw := fixture(t, perfCase+"packet.json")
	for _, field := range []string{"expected", "class", "label", "repairHead", "conclusion", "observations"} {
		_, err := DecodePacket(mutateJSON(t, raw, func(m map[string]any) { m[field] = "x" }))
		wantKind(t, "packet carrying "+field, err, ErrMalformed)
	}
	kit, err := DecodeKit(fixture(t, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := DecodeExpected(fixture(t, perfCase+"expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := decodedAssessment(t, perfCase+"assessment.json")
	p := decodedPacket(t, perfCase+"packet.json")
	if r, err := ReplayCase(kit, p, a, e); err != nil || !r.Match {
		t.Fatalf("clean case: %+v %v", r, err)
	}
	leak := p
	leak.Context.Sources = append([]Source{}, p.Context.Sources...)
	leak.Context.Sources[0].Revision = *e.RepairHead
	_, err = ReplayCase(kit, leak, a, e)
	wantKind(t, "packet reading the later repair", err, ErrBinding)
	if err == nil || !strings.Contains(err.Error(), "later repair") {
		t.Errorf("packet reading the later repair: refused for the wrong reason: %v", err)
	}
	leak = p
	leak.Subject.Head = *e.RepairHead
	_, err = ReplayCase(kit, leak, a, e)
	wantKind(t, "packet at the later repair", err, ErrBinding)
	if err == nil || !strings.Contains(err.Error(), "later repair") {
		t.Errorf("packet at the later repair: refused for the wrong reason: %v", err)
	}
}

func testUnknownUsage(t *testing.T) {
	a := decodedAssessment(t, perfCase+"assessment.json")
	r := a.Resources
	if r.WallMillis.State != "unknown" || r.WallMillis.Value != nil {
		t.Fatalf("unknown wall time decoded as %+v", r.WallMillis)
	}
	if r.CostMicros.State != "not-collected" || r.CostMicros.Value != nil {
		t.Fatalf("uncollected cost decoded as %+v", r.CostMicros)
	}
	out, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`"wallMillis":{"state":"unknown","source":""}`)) {
		t.Fatalf("unknown usage did not round-trip as unknown: %s", out)
	}
	again, err := DecodeAssessment(out)
	if err != nil || !reflect.DeepEqual(again, a) {
		t.Fatalf("round trip changed the assessment: %v", err)
	}
	b := decodedAssessment(t, archCase+"assessment.json")
	if b.Resources != nil {
		t.Fatalf("absent resources must stay absent")
	}
}

// --- schema file ---

func loadSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", "review-assessment-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var s map[string]any
	if err := d.Decode(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func testSchemaFile(t *testing.T) {
	root := loadSchema(t)
	defs := root["$defs"].(map[string]any)
	if root["$ref"] != "#/$defs/Assessment" {
		t.Fatalf("top-level schema must describe Assessment")
	}
	for _, v := range []any{Assessment{}, Packet{}, Expected{}, Kit{}} {
		schemaShape(t, defs, reflect.TypeOf(v), map[reflect.Type]bool{})
	}

	fixtures := map[string]string{"kit.json": "Kit"}
	for _, c := range []string{"perf-alloc-regression", "arch-adapter-boundary", "arch-dual-write"} {
		fixtures["cases/"+c+"/packet.json"] = "Packet"
		fixtures["cases/"+c+"/expected.json"] = "Expected"
		fixtures["cases/"+c+"/assessment.json"] = "Assessment"
	}
	names := make([]string, 0, len(fixtures))
	for n := range fixtures {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := checkSchema(root, map[string]any{"$ref": "#/$defs/" + fixtures[n]}, jsonValue(t, fixture(t, n)), n); err != nil {
			t.Errorf("fixture %s fails the schema: %v", n, err)
		}
	}

	perf := fixture(t, perfCase+"assessment.json")
	for name, data := range map[string][]byte{
		"unknown field":    mutateJSON(t, perf, func(m map[string]any) { m["verdict"] = "approve" }),
		"missing coverage": mutateJSON(t, perf, func(m map[string]any) { delete(m, "coverage") }),
		"blocking":         mutateJSON(t, perf, func(m map[string]any) { m["authority"] = "blocking" }),
		"short head":       mutateJSON(t, perf, func(m map[string]any) { m["subject"].(map[string]any)["head"] = "2222" }),
		"finding slash":    mutateJSON(t, perf, func(m map[string]any) { m["findings"].([]any)[0].(map[string]any)["id"] = "a/b" }),
		"negative usage": mutateJSON(t, perf, func(m map[string]any) {
			m["resources"].(map[string]any)["tokens"].(map[string]any)["value"] = -1
		}),
	} {
		if checkSchema(root, root, jsonValue(t, data), "assessment") == nil {
			t.Errorf("schema accepted %s", name)
		}
		if _, err := DecodeAssessment(data); err == nil {
			t.Errorf("reader accepted %s", name)
		}
	}
}

func jsonValue(t *testing.T, b []byte) any {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// schemaShape holds every Go struct to the $defs entry of the same name: the
// same property names, and required exactly for the non-pointer fields.
func schemaShape(t *testing.T, defs map[string]any, typ reflect.Type, seen map[reflect.Type]bool) {
	t.Helper()
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || seen[typ] {
		return
	}
	seen[typ] = true
	def, ok := defs[typ.Name()].(map[string]any)
	if !ok {
		t.Errorf("schema has no $defs.%s", typ.Name())
		return
	}
	if def["additionalProperties"] != false {
		t.Errorf("$defs.%s must be closed", typ.Name())
	}
	props := def["properties"].(map[string]any)
	required := map[string]bool{}
	for _, r := range def["required"].([]any) {
		required[r.(string)] = true
	}
	fields := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		fields[name] = true
		if _, ok := props[name]; !ok {
			t.Errorf("$defs.%s lacks property %s", typ.Name(), name)
		}
		if required[name] == (f.Type.Kind() == reflect.Pointer) {
			t.Errorf("$defs.%s.%s: required=%v but Go optional=%v", typ.Name(), name, required[name], f.Type.Kind() == reflect.Pointer)
		}
		schemaShape(t, defs, f.Type, seen)
	}
	for name := range props {
		if !fields[name] {
			t.Errorf("$defs.%s has property %s the reader does not know", typ.Name(), name)
		}
	}
}

// checkSchema is the small JSON Schema subset the committed schema uses.
func checkSchema(root, s map[string]any, v any, path string) error {
	if ref, ok := s["$ref"].(string); ok {
		name := strings.TrimPrefix(ref, "#/$defs/")
		def, ok := root["$defs"].(map[string]any)[name].(map[string]any)
		if !ok {
			return fmt.Errorf("%s: unresolved %s", path, ref)
		}
		return checkSchema(root, def, v, path)
	}
	if c, ok := s["const"]; ok && c != v {
		return fmt.Errorf("%s: %v is not %v", path, v, c)
	}
	if e, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range e {
			found = found || x == v
		}
		if !found {
			return fmt.Errorf("%s: %v not in enum", path, v)
		}
	}
	switch s["type"] {
	case "object":
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: not an object", path)
		}
		props, _ := s["properties"].(map[string]any)
		for _, r := range s["required"].([]any) {
			if _, ok := obj[r.(string)]; !ok {
				return fmt.Errorf("%s.%s: required", path, r)
			}
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ps, ok := props[k].(map[string]any)
			if !ok {
				if s["additionalProperties"] == false {
					return fmt.Errorf("%s.%s: not allowed", path, k)
				}
				continue
			}
			if err := checkSchema(root, ps, obj[k], path+"."+k); err != nil {
				return err
			}
		}
	case "array":
		items, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s: not an array", path)
		}
		if n, ok := s["minItems"].(json.Number); ok {
			if min, _ := n.Int64(); int64(len(items)) < min {
				return fmt.Errorf("%s: fewer than %d items", path, min)
			}
		}
		if is, ok := s["items"].(map[string]any); ok {
			for i, x := range items {
				if err := checkSchema(root, is, x, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s: not a string", path)
		}
		if n, ok := s["minLength"].(json.Number); ok {
			if min, _ := n.Int64(); int64(len(str)) < min {
				return fmt.Errorf("%s: shorter than %d", path, min)
			}
		}
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(str) {
			return fmt.Errorf("%s: %q does not match %s", path, str, p)
		}
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return fmt.Errorf("%s: not a number", path)
		}
		i, err := strconv.ParseInt(n.String(), 10, 64)
		if err != nil {
			return fmt.Errorf("%s: not an integer", path)
		}
		if m, ok := s["minimum"].(json.Number); ok {
			if min, _ := m.Int64(); i < min {
				return fmt.Errorf("%s: below %d", path, min)
			}
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s: not a boolean", path)
		}
	}
	return nil
}

// pureImports is the closed set the contract package may import: standard
// library packages that touch no filesystem, process, network or clock, plus
// the repository's one JCS canonicaliser, which reads no configuration,
// credentials, files or network. Anything else is refused, so a new import is
// a reviewed edit to this list.
var pureImports = map[string]bool{
	"bytes": true, "crypto/sha256": true, "encoding/hex": true, "encoding/json": true,
	"errors": true, "fmt": true, "io": true, "io/fs": true, "path": true, "reflect": true,
	"regexp": true, "sort": true, "strings": true,
	"github.com/medici-finance/assay/deskcore/verdict": true,
}

func testPureImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if !pureImports[p] {
				t.Errorf("%s imports %s: the contract package reads only what it is handed", f, p)
			}
		}
	}
}

// digestVectorPin is the vector's digest as an independent JCS implementation
// computes it (Python json.dumps with sorted keys, compact separators and
// ensure_ascii off, over the same ordered manifest), so the spec block and the
// reader cannot drift together.
const digestVectorPin = "sha256:5e55d8d71acca815a158d5e02277cb94675d4d1a225e2f51c3dcddca248bbfe6"

// testDigestVector reads the worked vector in spec/review-assessment-v1.md
// section 3 and requires the reader's ManifestDigest to equal the digest the
// spec states for it.
//
// regression: F1-manifest-digest
func testDigestVector(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "spec", "review-assessment-v1.md"))
	if err != nil {
		t.Fatal(err)
	}
	const begin, end = "<!-- manifest-digest-vector:begin -->", "<!-- manifest-digest-vector:end -->"
	i, j := bytes.Index(raw, []byte(begin)), bytes.Index(raw, []byte(end))
	if i < 0 || j < i {
		t.Fatalf("spec has no manifest digest vector block")
	}
	block := string(raw[i+len(begin) : j])
	lo := strings.Index(block, "```json")
	hi := strings.LastIndex(block, "```")
	if lo < 0 || hi <= lo {
		t.Fatalf("vector block has no json fence")
	}
	d := json.NewDecoder(strings.NewReader(block[lo+len("```json") : hi]))
	d.DisallowUnknownFields()
	var c Context
	if err := d.Decode(&c); err != nil {
		t.Fatalf("vector: %v", err)
	}
	text := c.MigrationStage + strings.Join(c.Unavailable, "")
	for _, r := range []string{"<", ">", "&", "\u2028", "\t", `"`, `\`} {
		if !strings.Contains(text, r) {
			t.Errorf("vector strings lack %q, so it no longer exercises the escaping rule", r)
		}
	}
	if len(c.Sources) < 2 || c.Sources[0].Path < c.Sources[1].Path {
		t.Errorf("vector sources must be out of path order")
	}
	if c.ManifestDigest != digestVectorPin {
		t.Errorf("spec vector digest = %s, independent pin %s", c.ManifestDigest, digestVectorPin)
	}
	if got := ManifestDigest(c); got != c.ManifestDigest {
		t.Errorf("ManifestDigest(vector) = %s, spec states %s", got, c.ManifestDigest)
	}
	if err := checkContext(c, ProfilePerformance, "context"); err != nil {
		t.Errorf("vector context refused: %v", err)
	}
}

// testUnknownFieldOrder: with several unknown fields the refusal names the
// same one, the first by name, on every run.
func testUnknownFieldOrder(t *testing.T) {
	raw := mutateJSON(t, fixture(t, perfCase+"assessment.json"), func(m map[string]any) {
		for _, k := range []string{"zeta", "mu", "beta", "omega", "kappa", "alpha", "tau"} {
			m[k] = true
		}
	})
	for n := 0; n < 20; n++ {
		_, err := DecodeAssessment(raw)
		if err == nil || !strings.Contains(err.Error(), "assessment.alpha is unknown") {
			t.Fatalf("run %d: %v, want the refusal to name assessment.alpha", n, err)
		}
	}
}
