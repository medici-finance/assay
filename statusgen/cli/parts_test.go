package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// merged is one merged change: its message, and the files it brings (one of code if none is named).
type merged struct {
	message string
	files   []string
}

// TestOnlyWholeWorkMovesABrief: the job that writes the board moves a brief for a merge that holds its
// work, not for a part of it, a mention, or a record of a run.
func TestOnlyWholeWorkMovesABrief(t *testing.T) {
	const page, readme = "docs/streams/alpha/brief-01-one.md", "docs/streams/alpha/README.md"
	const evidence = "docs/streams/alpha/records/01/run"
	part, whole := merged{"the first half (#7)\n\nBrief: alpha/01", nil}, merged{"the rest (#8)\n\nBrief: alpha/01", nil}
	is := func(covers ...string) string { return "delivery: [" + strings.Join(covers, ", ") + "]\n" }
	const seven, eight, nine = `{in: "app#7", covers: partial}`, `{in: "app#8", covers: partial}`, `{in: "app#9", covers: partial}`
	event := func(r repo, e fact.Event) {
		e.V, e.At, e.Commit, e.Basis = 1, *r.now, r.git("rev-parse", "HEAD"), fact.Recorded
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		r.write("docs/streams/alpha/records/"+string(e.Brief[len(e.Brief)-2:])+"/"+e.FileName(), string(raw)+"\n")
	}
	ran := func(r repo, brief fact.ID, got fact.Result) {
		event(r, fact.Event{Kind: fact.KRun, Brief: brief, By: fact.Actor{Login: "checker[bot]", UID: 22, Kind: "bot"},
			Run: &fact.Run{Verdict: got, Checks: []fact.CheckResult{{ID: "c1", Result: got}}}})
	}
	for name, c := range map[string]struct {
		says   string // what the brief says about its deliveries
		merges []merged
		by     string // the merge that delivered it; empty = none did
		held   string // why the job could not tell
	}{
		"a part":                            {is(seven), []merged{part}, "", ""},
		"the same, and the brief is silent": {"", []merged{part}, "#7", ""},
		"nothing but parts":                 {is(seven, eight), []merged{part, whole}, "", ""},
		"a part, then the rest":             {is(seven), []merged{part, whole}, "#8", ""},
		"all of it, then a part":            {is(eight), []merged{part, whole}, "#7", ""},
		"a part by its title":               {"", []merged{{"one (partial) (#7)\n\nBrief: alpha/01", nil}}, "", ""},
		"the change that wrote the brief":   {"", []merged{{"add briefs (#7)\n\nAuthors: alpha/01", nil}}, "", ""},
		"a word about it":                   {"", []merged{{"clear the way for alpha/01 (#7)\n\nalpha/01 needs this.", nil}}, "", ""},
		"an example":                        {"", []merged{{"explain it (#7)\n\n```\nBrief: alpha/01\n```", nil}}, "", ""},
		"work on another":                   {"", []merged{{"add it (#7)\n\nAuthors: alpha/01\nBrief: beta/02", nil}}, "", ""},
		"a record of a run":                 {"", []merged{{"verify it (#7)\n\nBrief: alpha/01", []string{evidence}}}, "", ""},
		"a new word in the brief":           {"", []merged{{"say it better (#7)\n\nBrief: alpha/01", []string{page}}}, "", ""},
		"work, then a record of a run":      {"", []merged{part, {"verify it (#8)\n\nBrief: alpha/01", []string{evidence}}}, "#7", ""},
		"work on both":                      {"", []merged{{"add both (#7)\n\nBrief: alpha/01, alpha/02", nil}}, "", "delivery-unproven"},
		"work on both, and it says so":      {is(`{in: "app#7", covers: full}`), []merged{{"add both (#7)\n\nBrief: alpha/01, alpha/02", nil}}, "#7", ""},
		"work, and the issue behind it":     {"", []merged{{"add it (#7)\n\nBrief: alpha/01\nIssue: #5", nil}}, "#7", ""},
		"work that also wrote another":      {"", []merged{{"add it (#7)\n\nBrief: alpha/01\nAuthors: alpha/02", nil}}, "#7", ""},
		"no word on what a merge covers":    {is(`{in: "app#7", covers: some}`), []merged{part}, "", "delivery-undecided"},
		"one that is a part, one unsaid":    {is(seven, `{in: "app#8"}`), []merged{part}, "", "delivery-undecided"},
		"no such name for a merge":          {is(`{in: "app7", covers: partial}`), []merged{part}, "", "delivery-undecided"},
		"a part, a mention and a record": {is(nine), []merged{{"clear the way for alpha/01 (#7)", nil},
			{"verify it (#8)\n\nBrief: alpha/01", []string{evidence}}, {"a half (#9)\n\nBrief: alpha/01", nil}}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.write("docs/streams/alpha/brief-03-three.md", brief("03", "depends: []\n"))
			ran(r, "alpha/03", fact.Pass)
			ada := fact.Actor{Login: "ada", UID: 1, Kind: "human"}
			event(r, fact.Event{Kind: fact.KApproval, Brief: "alpha/03", By: ada, Approval: &fact.Approval{Scope: "delivery", Verdict: fact.Pass, Issue: 5}})
			event(r, fact.Event{Kind: fact.KState, Brief: "alpha/03", By: ada, State: &fact.StateChange{From: fact.Verified, To: fact.Done}})
			r.run("regen", "--readmes")
			r.write(page, strings.Replace(r.read(page), "depends: []\n", "depends: []\n"+c.says, 1))
			r.commit(worker, "say it")
			for i, m := range c.merges {
				files := m.files
				if files == nil {
					files = []string{"src/01.txt"}
				}
				for _, f := range files {
					switch f {
					case evidence:
						ran(r, "alpha/01", fact.Fail)
					case page:
						r.write(f, r.read(f)+"more\n")
					default:
						r.write(f, strings.Repeat("more\n", i+1))
					}
				}
				r.commit(worker, m.message)
			}
			was := r.read(readme)
			if !strings.Contains(was, "| done | 2030-01-02 checker[bot] @ ") || !strings.Contains(was, "approved in #5 |") {
				t.Fatalf("no signed brief beside it:\n%s", was)
			}
			code, out, errs := r.run("reconcile", "--apply", "--json")
			var got struct {
				Applied []struct{ ID, To, Witness string }
				Held    []struct {
					ID      string
					Verdict struct{ Reasons []struct{ Code string } }
				}
			}
			if err := json.Unmarshal([]byte(out), &got); err != nil || code != Yes {
				t.Fatalf("exit %d, %v\n%s%s", code, err, out, errs)
			}
			want := was
			if c.by != "" {
				line := was[strings.Index(was, "| 01 |"):]
				line = line[:strings.Index(line, "\n")]
				want = strings.Replace(was, line, strings.Replace(line, "| todo |", "| implemented |", 1), 1)
				if len(got.Applied) != 1 || got.Applied[0].ID != "alpha/01" || got.Applied[0].To != "implemented" || !strings.HasPrefix(got.Applied[0].Witness, c.by+" @ ") {
					t.Errorf("wrote %+v, want one brief moved by %s", got.Applied, c.by)
				}
			} else if len(got.Applied) != 0 || c.held != "" && r.git("status", "--porcelain") != "" {
				t.Errorf("wrote %+v\n%s", got.Applied, r.git("status", "--porcelain"))
			}
			if now := r.read(readme); now != want {
				t.Errorf("the table is\n%s\nwant\n%s", now, want)
			}
			held := ""
			for _, h := range got.Held {
				if h.ID == "alpha/01" {
					held = h.Verdict.Reasons[0].Code
				}
			}
			if held != c.held {
				t.Errorf("held for %q, want %q", held, c.held)
			}
			if c.by == "" {
				return
			}
			// Nothing that comes later takes the work away.
			r.commit(worker, "record it")
			*r.now = r.now.Add(time.Hour)
			r.write(page, strings.Replace(r.read(page), "depends: []\n"+c.says, "depends: []\n"+is(nine), 1))
			r.write("src/01.txt", "a little more\n")
			r.commit(worker, "one half (#9)\n\nBrief: alpha/01")
			ran(r, "alpha/01", fact.Fail)
			r.commit(checker, "it fails")
			if code, out, errs := r.run("reconcile", "--apply", "--json"); code != Yes || strings.Contains(out, `"applied"`) {
				t.Errorf("after a later part and a failed run: exit %d\n%s%s", code, out, errs)
			}
			r.run("regen", "--readmes")
			if now := r.read(readme); now != want {
				t.Errorf("after a later part and a failed run the table is\n%s\nwant\n%s", now, want)
			}
		})
	}
}

// TestACutOffListMovesNothing: a list of pull requests that may go on is no list.
func TestACutOffListMovesNothing(t *testing.T) {
	for area, why := range map[string]string{"prs": "it was cut off after 3 pages", "all": "the forge did not answer"} {
		r := newRepo(t)
		r.write("src/01.txt", "done\n")
		r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
		seen := r.snapshot(&tree.Forge{At: clock, Missing: map[string]string{area: why}})
		if code, out, errs := r.run("reconcile", "--apply", "--forge", "--forge-snapshot", seen); code != Unchecked || out != "" || !strings.Contains(errs, why) || r.git("status", "--porcelain") != "" {
			t.Errorf("%s: exit %d\n%s%s", area, code, out, errs)
		}
	}
	// A long list always stops somewhere. History has answered for this brief, and the end is named.
	r := newRepo(t)
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	seen := r.snapshot(&tree.Forge{At: clock, Missing: map[string]string{tree.OlderPRs: "only the 3 that changed last were read"}})
	if code, out, errs := r.run("reconcile", "--apply", "--forge", "--forge-snapshot", seen); code != Yes || !strings.Contains(out, "wrote 1 row(s)") || !strings.Contains(out+errs, "only the 3 that changed last were read") {
		t.Errorf("the oldest are missing: exit %d\n%s%s", code, out, errs)
	}
}
