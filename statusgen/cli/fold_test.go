package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Every input that moves a brief reaches it through the commands that the jobs run: the merge, the
// labels of the issue it comes from, the run, the review, and a person's word where the gate asks for it.
func TestFoldWiresAllInputs(t *testing.T) {
	ada := fact.Actor{Login: "ada", UID: 20, Kind: "human"}
	issue := func(body string, labels ...string) *tree.Issue {
		return &tree.Issue{Number: 9, State: "open", Title: "a wish", Body: body, Labels: labels, Author: ada, Created: clock, History: true, Comments: tree.Read[tree.Comment](), LabelLog: tree.Read[tree.LabelEvent]()}
	}
	design := tree.Comment{ID: 5, Author: ada, Body: "approve DR-one-alpha-one\nRuling-Subject: acme:app:alpha:b-01@1 card=none", At: clock}
	const ruling = "https://github.com/acme/app/issues/9#issuecomment-5"
	const designed = "decision-issue: 9\ngate-why: a person decides\ndesign: DR-one-alpha-one\nruling: \"" + ruling + "\"\n"
	for name, c := range map[string]struct {
		gate, extra string
		issue       func(now time.Time) *tree.Issue
		revert      bool
		result      fact.Result
		approved    bool
		want, held  string
	}{
		"gate: model, all there": {"model", "", nil, false, fact.Pass, true, "done", ""},
		"gate: model, no review": {"model", "", nil, false, fact.Pass, false, "verified", "needs-review"},
		"gate: model, a red run": {"model", "", nil, false, fact.Fail, true, "implemented", "mend what made checks c1 fail"},
		"gate: human, all there": {"human", designed, func(now time.Time) *tree.Issue {
			i := issue("<!-- decision-gate: alpha/01 -->")
			i.Comments.Add(design)
			i.Comments.Add(tree.Comment{ID: 6, Author: ada, Body: "approve alpha/01 delivery", At: now})
			return i
		}, false, fact.Pass, true, "done", ""},
		"gate: human, nobody said so": {"human", designed, func(now time.Time) *tree.Issue {
			i := issue("<!-- decision-gate: alpha/01 -->")
			i.Comments.Add(design)
			return i
		}, false, fact.Pass, true, "verified", "close the sign-off card"},
		"its issue waits for a person": {"model", "issues: [9]\n", func(now time.Time) *tree.Issue { return issue("", "security") }, false, fact.Pass, true, "todo", "risk-label"},
		"its issue waits for nobody":   {"model", "issues: [9]\n", func(now time.Time) *tree.Issue { return issue("", "bug") }, false, fact.Pass, true, "done", ""},
		"the merge was taken back":     {"model", "", nil, true, fact.Pass, true, "todo", "receipt-stale"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			jobRoster(t)
			t.Setenv("ASSAY_STRONG_MODELS", "best-1")
			text := strings.Replace(brief("01", "depends: []\n"+c.extra), "gate: model\n", "gate: "+c.gate+"\n", 1)
			if strings.Contains(c.extra, "issues:") {
				text = strings.Replace(text, "issues: []\n", "", 1)
			}
			r.write(one, text)
			r.write("docs/streams/decisions/DR-one-alpha-one.md", "---\nid: DR-one-alpha-one\ndate: \"2029-01-02\"\ntitle: One\nconsequence: minor\ndecided-by: \"human:ada "+ruling+"\"\nalternatives: [\"none\"]\naccepted: [\"it stays\"]\n---\n\nText.\n")
			r.commit(worker, "the brief")
			r.write("src/01.txt", "done\n")
			at := r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
			if c.revert {
				r.identity(worker)
				r.git("revert", "--no-edit", at)
			}
			seen := func() string {
				f := r.merged(at)
				f.PRs[7].Title, f.PRs[7].HeadSHA, f.PRs[7].Reviews = "add it", at, tree.Read[tree.Review]()
				if c.approved {
					f.PRs[7].Reviews.Add(tree.Review{Author: fact.Actor{Login: "judge[bot]", UID: 13, Kind: "bot"}, State: "APPROVED", Commit: at, At: clock})
				}
				if c.issue != nil {
					f.Issues = map[int]*tree.Issue{9: c.issue(*r.now)}
				}
				return r.snapshot(f)
			}
			said := ""
			do := func(args ...string) {
				_, out, errs := r.run(append(args, "--forge-snapshot", seen())...)
				said += out + errs
				r.commit(worker, "record it")
			}
			do("reconcile", "--apply", "--json")
			if strings.Contains(r.read("docs/streams/alpha/README.md"), "| implemented |") {
				r.passed()
				r.ended(c.result)
				do("flip")
				_, more, errs := r.run("waiting", "--json", "--forge-snapshot", seen())
				said += more + errs
			}
			row := regexp.MustCompile(`(?m)^\| 01 \|.*`).FindString(r.read("docs/streams/alpha/README.md"))
			if c.want == "todo" && row == "" {
				_, row, _ = r.run("brief", "alpha/01", "--json")
				row = strings.Replace(row, `"status": "todo"`, "| todo |", 1)
			}
			if !strings.Contains(row, "| "+c.want+" |") || !strings.Contains(said, c.held) {
				t.Errorf("want %s, held for %q:\n%s\n%s", c.want, c.held, row, said)
			}
		})
	}
}

// On a real history: which merge moves the brief, and is named for it, after one of them was taken back.
// regression: #10040 — reconcile held work that is back on main, and named a merge that is gone.
// regression: #10635 — no test held the printed witness, or the order by history and not by clock.
func TestTheWitnessStands(t *testing.T) {
	for name, c := range map[string]struct {
		small bool   // a follow-up lands first
		clock string // of the last landing, where it is behind the one before
		after func(r repo, at string)
		want  string // the witness; empty: it is held
	}{
		"reverted":            {false, "", func(r repo, at string) { r.git("revert", "--no-edit", at) }, ""},
		"the revert reverted": {false, "", func(r repo, at string) { r.git("revert", "--no-edit", at); r.git("revert", "--no-edit", "HEAD") }, "#7 @ "},
		"the revert reverted in words": {false, "", func(r repo, at string) {
			r.git("revert", "--no-edit", at)
			r.commit(worker, "back\n\nThis reverts commit "+r.git("rev-parse", "HEAD")+".")
		}, ""},
		"after another one, and gone":      {true, "", func(r repo, at string) { r.git("revert", "--no-edit", at) }, ""},
		"after another one, both stand":    {true, "", func(repo, string) {}, "#7 @ "},
		"on top of one with a later clock": {true, "2020-01-02T03:04:05Z", func(repo, string) {}, "#7 @ "},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			jobRoster(t)
			r.write(one, brief("01", "depends: []\n"))
			r.commit(worker, "the brief")
			var first string
			if c.small {
				r.write("src/02.txt", "small\n")
				first = r.commit(worker, "more (#8)\n\nBrief: alpha/01")
			}
			r.write("src/01.txt", "done\n")
			if c.clock != "" {
				t.Setenv("GIT_COMMITTER_DATE", c.clock)
				t.Setenv("GIT_AUTHOR_DATE", c.clock)
			}
			at := r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
			r.identity(worker)
			c.after(r, at)
			f := r.merged(at)
			if c.small {
				pr := *f.PRs[7]
				pr.Number, pr.Merge = 8, r.git("rev-parse", first)
				if c.clock != "" {
					f.PRs[7].MergedAt = clock.Add(-time.Hour)
				}
				f.PRs[8] = &pr
			}
			var got struct {
				Would []struct{ To, Witness string } `json:"wouldApply"`
				Held  []struct{ ID string }          `json:"held"`
			}
			_, out, errs := r.run("reconcile", "--json", "--forge-snapshot", r.snapshot(f))
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("%v\n%s%s", err, out, errs)
			}
			if c.want == "" && (len(got.Would) != 0 || len(got.Held) != 1 || !strings.Contains(out, "receipt-stale")) ||
				c.want != "" && (len(got.Would) != 1 || got.Would[0].To != "implemented" || got.Would[0].Witness != c.want+r.git("rev-parse", at)) {
				t.Errorf("want %q:\n%s%s", c.want, out, errs)
			}
		})
	}
}

// ended makes the one recorded run a strong model's, with the result it ended with.
func (r repo) ended(with fact.Result) {
	r.Helper()
	names, err := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*run*.json"))
	if err != nil || len(names) != 1 {
		r.Fatal(names, err)
	}
	raw, err := os.ReadFile(names[0])
	var e fact.Event
	if err == nil {
		err = json.Unmarshal(raw, &e)
	}
	if err != nil {
		r.Fatal(err)
	}
	e.Run.Verdict, e.Run.Checks[0].Result, e.Run.Tier, e.Run.Model = with, with, "strong", "best-1"
	if raw, err = json.Marshal(e); err == nil {
		err = os.Remove(names[0])
	}
	if err != nil {
		r.Fatal(err)
	}
	r.write("docs/streams/alpha/records/01/"+e.FileName(), string(raw)+"\n")
	r.git("add", "-A")
	r.git("commit", "-q", "--amend", "--no-edit")
}

// regression: #10040 — the brief and what waits for it said todo where only the environment stops it.
func TestEnvironmentIsSaid(t *testing.T) {
	r := newRepo(t)
	for key, want := range map[string]string{"": "todo", "blocked-by: env\n": "blocked"} {
		r.write(one, brief("01", "depends: []\n"+key))
		_, out, errs := r.run("brief", "alpha/01", "--json")
		if !strings.Contains(strings.ReplaceAll(out, " ", ""), `"status":"`+want+`"`) {
			t.Errorf("%q: the brief does not say %s\n%s%s", key, want, out, errs)
		}
		_, out, errs = r.run("launch", "--launch-target", "alpha/02")
		if !regexp.MustCompile(`(?m)^alpha/01 +` + want + ` `).MatchString(out) {
			t.Errorf("%q: what waits for it does not hear %s\n%s%s", key, want, out, errs)
		}
	}
}
