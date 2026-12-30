package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/readercaps"
)

// TestNewbriefAsksEveryReader: a brief of the newest format is written only when every other program
// that has to read it says that it can, and then with both ends of each edge. A refusal writes nothing.
func TestNewbriefAsksEveryReader(t *testing.T) {
	r := newRepo(t)
	at := t.TempDir()
	file := func(name, text string) string {
		p := filepath.Join(at, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	says := func(schema string) string {
		return `{"schema":"reader-capabilities-v1","provider":"other","version":"1","operations":[{"operation":"syntax","schemas":["` + schema + `"],"semantics":[]}]}`
	}
	good, wrapped := file("good", says("brief-v4")), file("wrapped", `{"version":"1","readerCapabilities":`+says("brief-v4")+"}")
	old, broken := file("old", says("brief-v2")), file("broken", `{"schema":"reader-capabilities-v1","provider":"x"`)

	r.write("docs/streams/alpha/brief-03-new.md", strings.NewReplacer("brief-v2", "brief-v4\nversion: 1\nid: 00000000-0000-4000-8000-000000000003", ":alpha:03", ":alpha:b-03").
		Replace(brief("03", "depends: [\"alpha:b-02\"]\nreader-requirements:\n  schema: reader-requirements-v1\n  required:\n    - {operation: syntax, schemas: [brief-v4], semantics: []}\n")))
	r.write("docs/streams/alpha/brief-02-two.md", strings.Replace(r.read("docs/streams/alpha/brief-02-two.md"), "unblocks: []", "unblocks: [\"alpha:b-03\"]", 1))
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nself: app\nrepos:\n  app: {cell: acme, repo: acme/app}\n  lib: {cell: acme, repo: acme/lib}\n")
	r.run("regen", "--readmes")
	r.commit(worker, "a brief of the newest format")
	add := func(more ...string) (int, string) {
		code, out, errs := r.run(append(append([]string{"newbrief", "--stream", "alpha", "--title", "The fourth part", "--effort", "S", "--offline"}, strings.Fields(riskAnswers+"no")...), more...)...)
		return code, out + errs
	}
	v4 := func(more ...string) []string { return append([]string{"--schema", "brief-v4"}, more...) }
	for name, c := range map[string]struct {
		args []string
		says string
	}{
		"nobody was asked":                               {v4(), "needs --reader-caps"},
		"a reader that is too old":                       {v4("--reader-caps", old), "refused"},
		"one too old beside one that can":                {v4("--reader-caps", good, "--reader-caps", old), "refused"},
		"the other way round":                            {v4("--reader-caps", old, "--reader-caps", good), "refused"},
		"a broken answer":                                {v4("--reader-caps", good, "--reader-caps", broken), "refused"},
		"an answer that is not there":                    {v4("--reader-caps", good, "--reader-caps", filepath.Join(at, "absent")), "could-not-check"},
		"a stream that has the format, and nobody chose": {nil, "choose --schema brief-v4 or --schema legacy"},
		"a format nobody knows":                          {[]string{"--schema", "brief-v5"}, "not legacy or brief-v4"},
		"a milestone in the old format":                  {[]string{"--schema", "legacy", "--requires-milestone", "alpha:m-01@1"}, "need --schema brief-v4"},
		"a milestone, and nobody chose":                  {[]string{"--requires-milestone", "alpha:m-01@1"}, "need --schema brief-v4"},
		"a milestone as a dependency":                    {v4("--reader-caps", good, "--depends", "alpha:m-01@1"), "is not a brief"},
		"a dependency with its repository":               {v4("--reader-caps", good, "--depends", "app:alpha:b-01"), "names another repository"},
		"a dependency with a version":                    {v4("--reader-caps", good, "--depends", "alpha:b-01@2"), "or a revision"},
		"a dependency under both names":                  {v4("--reader-caps", good, "--depends", "alpha/01", "--depends", "alpha:b-01"), "given twice"},
		"a milestone without a version":                  {v4("--reader-caps", good, "--requires-milestone", "alpha:m-01"), "<version>"},
		"a milestone of a repository nobody knows":       {v4("--reader-caps", good, "--requires-milestone", "other:alpha:m-01@1"), "names repository other"},
		"a milestone without a record":                   {v4("--reader-caps", good, "--requires-milestone", "alpha:m-01@1"), "no record of alpha:m-01@1"},
	} {
		if code, out := add(c.args...); code != Unchecked || !strings.Contains(out, c.says) || r.git("status", "--porcelain") != "" {
			t.Errorf("%s: exit %d\n%s\n%s", name, code, out, r.git("status", "--porcelain"))
		}
	}

	// Asked for by name, the old format is still written, without what only the new one has.
	if code, out := add("--schema", "legacy", "--depends", "alpha/01"); code != Yes {
		t.Fatalf("the old format: exit %d\n%s", code, out)
	}
	page := r.read("docs/streams/alpha/brief-04-the-fourth-part.md")
	if !strings.Contains(page, "\nschema: brief-v2\n") || !strings.Contains(page, "\nbrief: acme:app:alpha:04\n") || !strings.Contains(page, "depends: [\"alpha/01\"]\n") ||
		strings.Contains(page, "reader-requirements") || strings.Contains(page, "requires-milestones") || !strings.Contains(r.read("docs/streams/alpha/brief-01-one.md"), `"alpha/04"`) {
		t.Errorf("the old format:\n%s\n%s", page, r.read("docs/streams/alpha/brief-01-one.md"))
	}
	if code, out, errs := r.run("lint"); code != Yes {
		t.Errorf("lint refuses the old format: exit %d\n%s%s", code, out, errs)
	}
	r.git("reset", "-q", "--hard")
	r.git("clean", "-fdq")

	if code, out := add(v4("--reader-caps", good, "--reader-caps", wrapped, "--depends", "alpha/01", "--depends", "alpha:b-03", "--requires-milestone", "lib:beta:m-01@1")...); code != Yes {
		t.Fatalf("exit %d\n%s", code, out)
	}
	const dir = "docs/streams/alpha/brief-"
	text := r.read(dir + "04-the-fourth-part.md")
	for _, want := range []string{"\nbrief: acme:app:alpha:b-04\n", "\nschema: brief-v4\n", "\nversion: 1\n", "\nid: ", "\nwave: 4\n", "\"alpha:b-01\", \"alpha:b-03\"]\n", "\nrequires-milestones: [\"lib:beta:m-01@1\"]\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for f, want := range map[string]string{"01-one": `"alpha/04"`, "03-new": `"alpha:b-04"`} { // each in the words its format has
		if !strings.Contains(r.read(dir+f+".md"), want) {
			t.Errorf("brief %s does not point back:\n%s", f, r.read(dir+f+".md"))
		}
	}
	if code, out, errs := r.run("lint"); code != Yes || !strings.Contains(out+errs, "could-not-check: requires-milestones: lib:beta:m-01@1: ") { // it is not checked out
		t.Errorf("lint: exit %d\n%s%s", code, out, errs)
	}
	if _, out, _ := r.run("--eligibility"); !strings.Contains(out, "alpha/04  held") || !strings.Contains(out, "lib:beta:m-01@1") {
		t.Errorf("the milestone does not hold it:\n%s", out)
	}
	// Whoever reads it as plain YAML is told what a reader needs.
	front, _, _ := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(front), &keys); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(keys["reader-requirements"])
	need, err := readercaps.DecodeRequirements(raw)
	if err != nil {
		t.Fatal(err)
	}
	for schema, want := range map[string]readercaps.State{"brief-v2": readercaps.Unsupported, "brief-v4": readercaps.Supported} {
		adv, err := readercaps.DecodeAdvertisement([]byte(says(schema)))
		if got := readercaps.Assess(need, readercaps.Observation{State: readercaps.Current, Advertisement: adv}); err != nil || got.State != want {
			t.Errorf("a reader of %s: %v %+v", schema, err, got)
		}
	}
}
