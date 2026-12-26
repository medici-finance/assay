package tree

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// TestThePastIsWhatTheConversionBrought: whatever a later change writes into a converted file, on main
// or in the change under judgement, counts for nothing and is a problem.
func TestThePastIsWhatTheConversionBrought(t *testing.T) {
	line := func(id string, to fact.Status, hour int) string {
		b, err := json.Marshal(fact.Event{V: 1, Kind: fact.KState, Brief: fact.ID(id), Basis: fact.Imported,
			At: time.Date(2026, 3, 1, hour, 0, 0, 0, time.UTC), State: &fact.StateChange{To: to}})
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	at := func(n string) string { return "docs/streams/a/records/" + n + "/import.jsonl" }
	for name, c := range map[string]struct {
		do     func(r repo)
		one    fact.Status // of the first brief afterwards
		gapped bool
	}{
		"nothing":                          {func(repo) {}, "implemented", false},
		"a line added":                     {func(r repo) { r.write(at("01"), line("a/01", "implemented", 1)+line("a/01", "done", 2)) }, "implemented", true},
		"a line changed":                   {func(r repo) { r.write(at("01"), line("a/01", "done", 1)) }, "implemented", true},
		"a line removed":                   {func(r repo) { r.write(at("01"), "") }, "implemented", true},
		"the file removed":                 {func(r repo) { r.git("rm", "-q", at("01")) }, "implemented", true},
		"a file for a brief that had none": {func(r repo) { r.write(at("02"), line("a/02", "done", 1)) }, "implemented", true},
		"a file for a new brief": {func(r repo) {
			r.write("docs/streams/a/brief-03.md", briefText("a/03", "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"))
			r.write(at("03"), line("a/03", "done", 1))
		}, "implemented", true},
		"another number": {func(r repo) {
			r.git("mv", "docs/streams/a/brief-01.md", "docs/streams/a/brief-04.md")
			r.write("docs/streams/a/brief-04.md", briefText("a/04", "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"))
			r.git("rm", "-q", at("01"))
			r.write(at("04"), line("a/04", "implemented", 1))
		}, "", false},
		"another number, and more": {func(r repo) {
			r.git("mv", "docs/streams/a/brief-01.md", "docs/streams/a/brief-04.md")
			r.write("docs/streams/a/brief-04.md", briefText("a/04", "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"))
			r.git("rm", "-q", at("01"))
			r.write(at("04"), line("a/04", "done", 1))
		}, "", true},
		"another number, for two briefs": {func(r repo) {
			r.git("mv", "docs/streams/a/brief-01.md", "docs/streams/a/brief-04.md")
			for _, n := range []string{"04", "05"} {
				r.write("docs/streams/a/brief-"+n+".md", briefText("a/"+n, "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"))
				r.write(at(n), line("a/"+n, "implemented", 1))
			}
			r.git("rm", "-q", at("01"))
		}, "", true},
	} {
		for _, landed := range []bool{true, false} {
			r := newRepo(t)
			r.stream("a", "| 01 | x | 1 | M | todo | - | - |")
			for _, n := range []string{"01", "02"} {
				r.write("docs/streams/a/brief-"+n+".md", briefText("a/"+n, "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"))
			}
			r.commit("start")
			r.write(at("01"), line("a/01", "implemented", 1))
			r.commit("the conversion")
			o := Options{}
			if !landed {
				o.Base = r.git("rev-parse", "HEAD")
			}
			c.do(r)
			r.commit("later")
			tr := r.load(o)
			if landed { // a change on top of it finds the same on its base
				o.Base = r.git("rev-parse", "HEAD")
				for id, b := range r.load(o).Base.ByID {
					if b.State.Status == fact.Done {
						t.Errorf("%s: the base says %s is done", name, id)
					}
				}
			}
			if b := tr.ByID["a/01"]; c.one != "" && (b == nil || b.State.Status != c.one) {
				t.Errorf("%s, landed %v: a/01 is %+v, want %s", name, landed, b.State.Status, c.one)
			}
			for b := range tr.Rows() {
				if b.State.Status == fact.Done {
					t.Errorf("%s, landed %v: %s is done by a line that came later", name, landed, b.ID)
				}
			}
			told := false
			for _, g := range tr.Gaps {
				told = told || strings.Contains(g.Path, "/records/")
			}
			if told != c.gapped {
				t.Errorf("%s, landed %v: reported %v, want %v: %+v", name, landed, told, c.gapped, tr.Gaps)
			}
		}
	}
}
