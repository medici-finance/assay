package tree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// The desk tools answer the same questions with their own code. Both sides run the vectors of one file,
// so neither can change its answer alone.
func vectors(t *testing.T, name string, into any) {
	t.Helper()
	raw, err := os.ReadFile("../testdata/" + name)
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestTriggerCoupling(t *testing.T) {
	type question struct {
		Why, Repo, Path string
		Triggered       bool
	}
	var v struct {
		Cases, EnvCases []question
		EnvExtra        string
	}
	vectors(t, "risk_trigger_coupling.json", &v)
	raw, err := os.ReadFile("../../topology.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, topologyFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	l := &loader{src: &disk{root: dir}, t: &Tree{Config: &Config{}}}
	l.topology()
	ask := func(when string, qs []question, want func(question) bool) {
		if len(qs) == 0 {
			t.Fatalf("%s: no cases", when)
		}
		for _, q := range qs {
			if got := l.t.RiskPath(q.Repo, q.Path); (got != "") != want(q) {
				t.Errorf("%s: %s in %s falls under %q: %s", when, q.Path, q.Repo, got, q.Why)
			}
		}
	}
	said := func(q question) bool { return q.Triggered }
	ask("plain", v.Cases, said)
	ask("before the roster adds one", v.EnvCases, func(question) bool { return false })
	l.t.Config.RiskPaths, _ = riskPathsOf(map[string]string{riskSetting: v.EnvExtra})
	ask("with the roster's own", v.EnvCases, said)
}

// A change that only writes briefs down holds no work, so it delivers none of them.
func TestAuthoringCoupling(t *testing.T) {
	var v struct {
		Cases []struct {
			Why           string
			AuthoringOnly bool
			Files         []struct{ Filename string }
		}
	}
	vectors(t, "brief_authoring_vectors.json", &v)
	authored, work := 0, 0
	for _, c := range v.Cases {
		holds := slices.ContainsFunc(c.Files, func(f struct{ Filename string }) bool { return IsWork(f.Filename) })
		if c.AuthoringOnly {
			authored++
		}
		if holds {
			work++
		}
		if c.AuthoringOnly && holds {
			t.Errorf("%s: it counts as work", c.Why)
		}
	}
	if authored == 0 || work == 0 {
		t.Errorf("%d cases of authoring, %d of work: one side is not tested", authored, work)
	}
}

// Old rows in the text of a converted brief say nothing any more: neither what to run nor what passed.
func TestAConvertedBriefHasNoOldRows(t *testing.T) {
	const old = "\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check:ci | `sh other.sh` | exit 0 |\n| 2 | check:ci | `sh more.sh` | exit 0 |\n" +
		"\n## Evidence\n\n| # | Command | Result | Date | By |\n|---|---|---|---|---|\n| 1 | `sh other.sh` | PASS | 2026-01-01 | me |\n"
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | verified | me | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "")+old)
	r.commit("the old way")
	if b := r.load(Options{}).ByID["a/01"]; len(b.Checks) != 2 || b.Checks[0].Run != "sh other.sh" || b.State.Status != fact.Verified {
		t.Fatalf("unconverted: %+v %s", b.Checks, b.State.Status)
	}
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n")+old)
	r.write("docs/streams/a/records/01/import.jsonl", "{\"v\":1,\"kind\":\"state\",\"brief\":\"a/01\",\"at\":\"2026-01-01T00:00:00Z\",\"basis\":\"imported\",\"state\":{\"to\":\"implemented\"}}\n")
	r.commit("converted")
	if b := r.load(Options{}).ByID["a/01"]; len(b.Checks) != 1 || b.Checks[0].Run != "true" || b.State.Status != fact.Implemented {
		t.Errorf("converted: %+v %s", b.Checks, b.State.Status)
	}
}

// A stream whose briefs all have typed checks begins in the new form, without a conversion. A brief with
// the old table, or a README that says something was done, makes it an old one.
func TestAStreamThatBeginsNew(t *testing.T) {
	const checks = "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", checks))
	r.commit("new")
	tr := r.load(Options{})
	if b := tr.ByID["a/01"]; !b.Stream.Native || b.State.Status != fact.Todo || len(b.Checks) != 1 || len(gapPaths(tr)) > 0 {
		t.Errorf("native %v, %s, checks %+v, gaps %v", b.Stream.Native, b.State.Status, b.Checks, gapPaths(tr))
	}
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | done | me | me |")
	r.commit("done by hand")
	if b := r.load(Options{}).ByID["a/01"]; b.Stream.Native || b.State.Status != fact.Done {
		t.Errorf("a table with a done brief: native %v, %s", b.Stream.Native, b.State.Status)
	}
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-02.md", briefText("a/02", "")+"\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n")
	r.commit("old")
	if b := r.load(Options{}).ByID["a/01"]; b.Stream.Native {
		t.Error("a stream with an old brief counts as new")
	}
	r.write("docs/streams/a/records/02/import.jsonl", "")
	r.commit("converted")
	if b := r.load(Options{}).ByID["a/01"]; !b.Stream.Native {
		t.Error("a stream with records is not converted")
	}
}
