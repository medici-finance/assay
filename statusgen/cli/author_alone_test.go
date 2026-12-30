package cli

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A person accepts that nobody but its author verified a brief. The move, the lint and the board all say
// who did, and why.
func TestWhoAcceptsAnAuthorsRunsIsShown(t *testing.T) {
	const why = "no other verifier has the device"
	r := newRepo(t)
	r.identity(checker) // who wrote the briefs then
	r.git("commit", "-q", "--amend", "--reset-author", "--no-edit")
	r.delivered(t)
	*r.now = r.now.Add(time.Hour)
	for _, e := range []fact.Event{ // the history knows somebody else
		{Kind: fact.KRun, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "c1", Result: fact.Pass}}}},
		{Kind: fact.KState, State: &fact.StateChange{From: fact.Implemented, To: fact.Verified}},
	} {
		e.V, e.Brief, e.At, e.Commit, e.Basis = 1, "alpha/02", *r.now, r.git("rev-parse", "HEAD"), fact.Recorded
		e.By = fact.Actor{Login: "worker[bot]", UID: 11, Kind: "app"}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		r.write("docs/streams/alpha/records/02/"+e.FileName(), string(raw)+"\n")
	}
	r.commit(worker, "another brief")
	r.passed()
	at := r.git("log", "--format=%H", "--grep=^add it")
	says := func(lines ...string) string {
		f := r.merged(at)
		f.PRs[7].Title = "add it"
		f.PRs[7].Comments = tree.Read[tree.Comment]()
		for i, l := range lines {
			f.PRs[7].Comments.Add(tree.Comment{ID: int64(70 + i), Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, Body: l, At: *r.now})
		}
		return r.snapshot(f)
	}
	_, out, errs := r.run("--auto-flip-model", "--dry-run", "--forge-snapshot", says())
	if strings.Contains(out, "READY") {
		t.Fatalf("nobody accepted it:\n%s%s", out, errs)
	}
	_, out, errs = r.run("decisions", "--forge-snapshot", says())
	line := regexp.MustCompile(`approve alpha/01 own-brief [0-9a-f]+ because `).FindString(out)
	if line == "" {
		t.Fatalf("no line to write:\n%s%s", out, errs)
	}
	word := says(line + why)
	if code, out, errs := r.run("--auto-flip-model", "--dry-run", "--forge-snapshot", word); code != Yes || !strings.Contains(out, "alpha/01 READY implemented→verified") || !strings.Contains(out, "a person accepted that because "+why) || strings.Contains(out, "ada accepted") {
		t.Fatalf("the trial: exit %d\n%s%s", code, out, errs)
	}
	if code, out, errs := r.run("--auto-flip-model", "--forge-snapshot", word); code != Yes || !strings.Contains(out, "a person accepted that because "+why) || strings.Contains(out, "ada accepted") {
		t.Fatalf("the change: exit %d\n%s%s", code, out, errs)
	}
	if kept := r.git("grep", "--untracked", "-h", "ada accepted that because", "--", "docs/streams/alpha/records/01"); !strings.Contains(kept, why) {
		t.Errorf("the record does not name the person: %s", kept)
	}
	r.commit(checker, "verified")
	for _, args := range [][]string{{"verifyclosure", "--brief", "alpha/01"}, {"lint"}, {"board"}} {
		_, out, errs := r.run(append(args, "--forge-snapshot", word)...)
		if args[0] == "board" {
			_, out, _ = strings.Cut(r.read("STATUS.md"), "## Verified by nobody but the author (1)")
			errs = ""
		}
		if !strings.Contains(out+errs, "a person accepted that because "+why) {
			t.Errorf("%v does not say it:\n%s%s", args, out, errs)
		}
	}
	if _, out, errs := r.run("lint"); !strings.Contains(errs, "a person accepted that because "+why+" (as recorded then") {
		t.Errorf("nor without the forge:\n%s%s", out, errs)
	}
}
