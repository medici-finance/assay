package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// corpusCase is one example of the corpus as a brief whose work has landed.
type corpusCase struct {
	Name, Want, Refusal string
	Full                string `json:"full_refusal"`
	Group               int
	Plant               bool
	Edits               []corpusEdit
	SHA, Runner         string

	dir string
	w   *world
	b   *tree.Brief
}

func corpus(t *testing.T) []corpusCase {
	t.Helper()
	var out []corpusCase
	dirs, _ := filepath.Glob("../testdata/flipcorpus/*")
	for _, dir := range dirs {
		read := func(name string) string {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			return stampMask.ReplaceAllString(string(b), "human:$1")
		}
		var file struct {
			SHA, Runner string
			Cases       []corpusCase
		}
		if err := json.Unmarshal([]byte(read("case.json")), &file); err != nil {
			t.Fatal(err)
		}
		for _, k := range file.Cases {
			ev := read("evidence.md")
			for _, e := range k.Edits {
				was := ev
				if ev = e.apply(ev); ev == was {
					t.Fatalf("%s/%s: an edit changes nothing", dir, k.Name)
				}
			}
			checks, events, bad := legacy.Facts(legacy.Input{ID: "x/1", Body: "## Verify\n" + read("verify.md") + "\n## Evidence\n" + ev, Status: "implemented"})
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Checks = checks })
			w.deliver(b, builder)
			full := file.SHA
			for _, e := range events {
				if strings.HasPrefix(e.Commit, full) {
					full = e.Commit
				}
				if e.At.After(w.Now) {
					w.Now = e.At
				}
			}
			w.put(&tree.Commit{Hash: full, At: w.at(w.n), Author: ada, Parents: []string{w.Git.Head}})
			b.Events = append(b.Events, events...)
			for _, p := range bad {
				w.Gaps = append(w.Gaps, tree.Gap{Path: b.Path, Why: p})
			}
			w.fold()
			k.SHA, k.Runner, k.dir, k.w, k.b = file.SHA, file.Runner, filepath.Base(dir), w, b
			out = append(out, k)
		}
	}
	return out
}

// against says what stands against an example, and nothing else does: codes with the checks they name.
// The examples without history say so; the rest have no recorded run for these checks.
var against = map[string]string{
	"desk-tools-38-103196f383/landed":                   "check-stale 3; wrong-repo",
	"desk-tools-38-1d00f4b93e/landed":                   "check-stale 3; wrong-repo",
	"desktools-v2-13-91ea70fbb1/landed":                 "no-witness 1 2 3 4 5 6 7 8 9 10 11 12 13",
	"harness-portability-17-6eeb929660/landed":          "check-unknown 9 11 12 13",
	"harness-portability-17-6eeb929660/plant-any-tier":  "check-unknown 9 11 12 13",
	"statusgen-18-09a7e51bc1/result-lead-could-not-run": "check-held 9",
	"statusgen-18-09a7e51bc1/result-lead-fail":          "check-fail 9",
	"statusgen-18-09a7e51bc1/result-lead-author-added":  "check-held 9",
	"desk-supervision-13-43a194cbee/plant-carried-row":  "run-unplaced 5",
}

func inShort(v Verdict) string {
	var codes []string
	checks := map[string]string{}
	for _, r := range v.Reasons {
		if !slices.Contains(codes, r.Code) {
			codes = append(codes, r.Code)
		}
		if rest, ok := strings.CutPrefix(r.Detail, "check "); ok {
			id, _, _ := strings.Cut(rest, " ")
			checks[r.Code] += " " + strings.TrimSuffix(id, ":")
		}
	}
	slices.Sort(codes)
	for i, c := range codes {
		codes[i] = c + checks[c]
	}
	return strings.Join(codes, "; ")
}

// An example that a person would call a pass is read as one, and only what the corpus does not hold
// stands against it. A planted wording is decided as its case says, in each of the four groups.
func TestFlipCorpusReasons(t *testing.T) {
	seen, groups, wants := 0, map[int]bool{}, map[string]bool{}
	for _, k := range corpus(t) {
		name := k.dir + "/" + k.Name
		if k.Plant {
			groups[k.Group], wants[k.Want] = true, true
		}
		if k.Want != "flip" && !k.Plant {
			continue
		}
		seen++
		if got := inShort(Decide(k.w.Tree, k.b.ID, fact.Verified)); got != against[name] {
			t.Errorf("%s: %q stands against it, want %q", name, got, against[name])
		}
		run := k.b.State.LastRun
		if run == nil || run.Run.Verdict != fact.Pass || run.By.Login != k.Runner || k.SHA == "" || !strings.HasPrefix(run.Commit, k.SHA) {
			t.Errorf("%s: its latest run is not read as a pass by %s at %s: %+v", name, k.Runner, k.SHA, run)
			continue
		}
		for _, c := range k.b.Checks {
			if !slices.ContainsFunc(run.Run.Checks, func(r fact.CheckResult) bool { return r.ID == c.ID }) {
				t.Errorf("%s: its latest run has no row for check %s", name, c.ID)
			}
		}
	}
	if seen != 48 || len(groups) != 4 || len(wants) != 2 {
		t.Errorf("%d examples, plants in groups %v that want %v", seen, groups, wants)
	}
}

// What verifyflip moves to verified, `brief --check-verified` then accepts, and it accepts nothing
// that verifyflip left where it was.
func TestCheckVerifiedAgrees(t *testing.T) {
	answers := map[bool]int{}
	for _, k := range corpus(t) {
		events, _ := Flip(k.w.Tree, writer)
		i := slices.IndexFunc(events, func(e fact.Event) bool { return e.Brief == k.b.ID && e.State != nil && e.State.To == fact.Verified })
		if i >= 0 {
			k.w.add(k.b, events[i], writer)
		} else {
			k.w.state(k.b, fact.Verified)
		}
		k.w.fold()
		v, _ := New(k.w.Tree).Closure(k.b)
		if (v.Result == fact.Pass) != (i >= 0) {
			t.Errorf("%s/%s: verifyflip moves it: %t, and --check-verified says %s %v", k.dir, k.Name, i >= 0, v.Result, v.Reasons)
		}
		answers[i >= 0]++
	}
	if answers[true] < 20 || answers[false] < 40 {
		t.Errorf("the corpus holds %v answers", answers)
	}
}
