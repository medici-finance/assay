package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const one = "docs/streams/alpha/brief-01-one.md"

// edited is a branch of a repository in which alpha/01 was delivered, or not, with two checks.
func edited(t *testing.T, delivered bool) repo {
	r := newRepo(t)
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "reviewer=judge:13,verifier=checker:22,worker=worker:11")
	t.Setenv("ASSAY_BLESS_LOGIN", "ada:20")
	t.Setenv("ASSAY_HUMAN_LOGIN_MAP", "ada:ada")
	r.write(one, strings.Replace(brief("01", "depends: []\ndecision-issue: 4\n"), "\ndepends", "\n  - {id: c2, class: ci, run: \"test -f docs/spec.md\", expect: [{kind: exit, value: \"0\"}]}\ndepends", 1))
	r.commit(worker, "a second check")
	if delivered {
		r.write("src/01.txt", "done\n")
		r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
		r.run("reconcile", "--apply")
		r.commit(worker, "record the delivery")
	}
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "work")
	return r
}

// Whose word a change of a check waits for: a person's on a brief with a risk, else that of anybody else.
func TestWhoseWordAChangeWaitsFor(t *testing.T) {
	for risk, human := range map[string]bool{"no": false, "yes": true} {
		r := edited(t, true)
		if human {
			r.edit("customer: no", "customer: "+risk)
			r.commit(worker, "the risk")
			r.git("update-ref", "refs/remotes/origin/main", "HEAD")
		}
		r.edit("test -f src/01.txt", "test -s src/01.txt")
		if code, got, errs := r.checkChange("--reason", "c1=x", "--dry-run"); code != Yes || got.Human != human {
			t.Errorf("customer %s: %d %+v %s", risk, code, got, errs)
		}
	}
}

func (r repo) edit(old, new string) {
	r.Helper()
	was := r.read(one)
	now := strings.Replace(was, old, new, 1)
	if was == now {
		r.Fatalf("%q is not in the brief", old)
	}
	r.write(one, now)
}

type reworked struct {
	Delivered, Human bool
	Fixed            bool
	Changes          []struct{ Check, Old, New string }
	Files            []string
	Digest, Approve  string
	Issue            int
}

func (r repo) checkChange(args ...string) (code int, got reworked, errs string) {
	r.Helper()
	code, out, errs := r.run(append([]string{"check-change", "alpha/01", "--json"}, args...)...)
	if code == Yes {
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			r.Fatalf("%v: %s", err, out)
		}
	} else if out != "" {
		r.Errorf("exit %d and an answer: %s", code, out)
	}
	return code, got, errs
}

func TestCheckChange(t *testing.T) {
	r := edited(t, true)
	no := func(why string, want int, args ...string) {
		t.Helper()
		before := r.git("status", "--porcelain")
		if code, _, errs := r.checkChange(args...); code != want || r.git("status", "--porcelain") != before {
			t.Errorf("%s: %d %s", why, code, errs)
		}
	}
	no("nothing changed", Unchecked, "--reason", "c1=moved")

	r.edit("test -f src/01.txt", "test -s src/01.txt")
	r.edit("id: c2", "id: c3") // one is gone and one is new
	no("no reason", Unchecked)
	no("an empty reason", Unchecked, "--reason", "c1= ", "--reason", "c2=x", "--reason", "c3=x")
	no("one reason for three", Unchecked, "--reason", "c1=must not be empty")
	no("a check that did not change", Unchecked, "--reason", "c1=x", "--reason", "c2=x", "--reason", "c3=x", "--reason", "c9=x")
	no("no base", Unchecked, "--reason", "c1=x", "--reason", "c2=x", "--reason", "c3=x", "--base", "nowhere")
	all := []string{"--reason", "c1=must = hold something", "--reason", "c2=renumbered", "--reason", "c3=was c2"}
	*r.me = ""
	no("nobody knows who", Unchecked, all...)
	*r.me = checker
	no("git commits as somebody else", Unchecked, all...)
	*r.me = worker
	if code, got, errs := r.checkChange(append(all, "--dry-run")...); code != Yes || len(got.Files) != 3 || !strings.HasSuffix(r.git("status", "--porcelain"), one) {
		t.Errorf("a dry run: %d %+v %s", code, got, errs)
	}

	code, got, errs := r.checkChange(all...)
	if code != Yes || len(got.Files) != 3 || len(got.Changes) != 3 || !got.Delivered || got.Human || got.Issue != 4 {
		t.Fatalf("%d %+v %s", code, got, errs)
	}
	why := map[string]string{}
	for _, f := range got.Files {
		e, err := fact.DecodeEvent([]byte(strings.ReplaceAll(r.read(f), "\n", " ")))
		if err != nil {
			t.Fatal(err)
		}
		why[e.Change.Check] = e.Change.Why
		if e.By.UID != 11 || e.Approval != nil || (e.Change.Old == "") != (e.Change.Check == "c3") || (e.Change.New == "") != (e.Change.Check == "c2") {
			t.Errorf("%s: %+v by %+v", f, e.Change, e.By)
		}
	}
	if why["c1"] != "must = hold something" || why["c2"] != "renumbered" || why["c3"] != "was c2" {
		t.Errorf("reasons: %v", why)
	}
	for _, args := range [][]string{all, nil} {
		if code, again, errs := r.checkChange(args...); code != Yes || len(again.Files) != 0 || again.Approve != got.Approve {
			t.Errorf("a second time: %d %+v %s", code, again, errs)
		}
	}
	r.commit(worker, "change the checks")

	// It approves nothing: that takes somebody else, who saw these checks.
	landed := r.git("rev-parse", "main^")
	lint := func(uid int64, login, body string) (int, string) {
		t.Helper()
		f := &tree.Forge{At: *r.now, PRs: map[int]*tree.PR{7: {Number: 7, State: "merged", Merge: landed, HeadSHA: landed, MergedAt: clock, BodyRead: true, Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "app"}, Briefs: []fact.ID{"alpha/01"}}}, Issues: map[int]*tree.Issue{4: {Number: 4, State: "open", History: true, Comments: tree.Read[tree.Comment]()}}}
		if body != "" {
			f.Issues[4].Comments = tree.Read(tree.Comment{ID: 9, Author: fact.Actor{Login: login, UID: uid, Kind: map[bool]string{true: "human", false: "app"}[uid == 20]}, Body: body, At: *r.now})
		}
		code, _, errs := r.run("lint", "--base", "origin/main", "--forge-snapshot", r.snapshot(f))
		return code, errs
	}
	if code, errs := lint(0, "", ""); code != No || !strings.Contains(errs, "gate-needs-second") || !strings.Contains(errs, got.Approve) || strings.Contains(errs, "gate-check-edited") {
		t.Errorf("nobody approved: %d %s", code, errs)
	}
	if code, errs := lint(11, "worker[bot]", got.Approve); code != No {
		t.Errorf("its author approved: %d %s", code, errs)
	}
	if code, errs := lint(13, "judge[bot]", got.Approve); code != Yes {
		t.Errorf("another agent approved: %d %s", code, errs)
	}
	if code, errs := lint(20, "ada", got.Approve); code != Yes {
		t.Errorf("a person approved: %d %s", code, errs)
	}
	r.edit("test -s src/01.txt", "test -d src")
	if code, next, errs := r.checkChange("--reason", "c1=simpler"); code != Yes || len(next.Files) != 1 || next.Approve == got.Approve {
		t.Errorf("edited once more: %d %+v %s", code, next, errs)
	}
	r.commit(worker, "change one more")
	if code, errs := lint(20, "ada", got.Approve); code != No || !strings.Contains(errs, "gate-approval-elsewhere") {
		t.Errorf("the old approval: %d %s", code, errs)
	}
}

func TestABrokenBriefIsNotAMissingOne(t *testing.T) {
	r := edited(t, true)
	r.edit("checks:", "checks: [")
	if code, _, errs := r.checkChange("--reason", "c1=x"); code != Unchecked || !strings.Contains(errs, one) {
		t.Errorf("%d %s", code, errs)
	}
}

func TestCheckChangeBeforeDelivery(t *testing.T) {
	r := edited(t, false)
	r.edit("test -f src/01.txt", "test -s src/01.txt")
	if code, got, errs := r.checkChange("--reason", "c1=x"); code != Yes || got.Delivered || got.Approve != "" || len(got.Files) != 0 {
		t.Errorf("%d %+v %s", code, got, errs)
	}
}

// A brief with a risk: a person decides on it, checks and all.
func TestCheckChangeOfABriefWithARisk(t *testing.T) {
	r := edited(t, false)
	r.edit("customer: no", "customer: yes")
	r.edit("gate: model", "gate: human")
	r.commit(worker, "it has a risk")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.edit("test -f src/01.txt", "test -s src/01.txt")
	if code, _, _ := r.checkChange(); code != Unchecked {
		t.Errorf("no reason: %d", code)
	}
	if code, got, errs := r.checkChange("--reason", "c1=x"); code != Yes || got.Delivered || !got.Fixed || got.Human || got.Approve == "" || len(got.Files) != 1 {
		t.Errorf("%d %+v %s", code, got, errs)
	}
}

// Whoever runs the checks sees what they asked before.
func TestRunShowsEditedChecks(t *testing.T) {
	r := edited(t, false)
	r.edit("test -f src/01.txt", "true")
	r.commit(worker, "easier")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--ff-only", "work")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	_, _, errs := r.run("verifyrun", "alpha/01", "--dry-run", "--sandbox", "none")
	if !strings.Contains(errs, "test -f src/01.txt") || !strings.Contains(errs, `"true"`) {
		t.Errorf("%s", errs)
	}
	for _, landed := range []bool{true, false} {
		if !landed {
			r.commit(worker, "not merged")
		}
		at := r.git("rev-parse", "HEAD")
		if _, _, errs := r.run("verifyrun", "alpha/01", "--dry-run", "--sandbox", "none"); strings.Contains(errs, at[:9]+" has not landed") == landed {
			t.Errorf("landed %v: %s", landed, errs)
		}
	}
}

func TestCheckChangeOfTheTextAlone(t *testing.T) {
	r := edited(t, true)
	r.edit(`id: c2, class: ci, run: "test -f docs/spec.md", expect: [{kind: exit, value: "0"}]`, `id: c2, class: model, text: "is it good"`)
	r.run("check-change", "alpha/01", "--reason", "c2=a person has to look")
	r.commit(worker, "ask")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.edit("is it good", "is it there")
	code, got, errs := r.checkChange("--reason", "c2=easier")
	if code != Yes || len(got.Files) != 1 || got.Changes[0].Old != got.Changes[0].New {
		t.Fatalf("%d %+v %s", code, got, errs)
	}
	if code, again, _ := r.checkChange(); code != Yes || len(again.Files) != 0 {
		t.Errorf("a second time: %d %+v", code, again)
	}
}

// The merge ref of a pull request is judged against its first parent, main as it is now. What main
// changed after the branch was cut is not an edit of the pull request.
// regression: #9756
func TestLintOfAMergeRef(t *testing.T) {
	r := edited(t, true)
	cut := r.git("rev-parse", "HEAD")
	r.git("checkout", "-q", "main")
	r.edit("test -f src/01.txt", "test -s src/01.txt")
	r.commit(worker, "main changes a check and leaves no record")
	lint := func(base string) (int, string) {
		t.Helper()
		code, _, errs := r.run("lint", "--base", base)
		return code, errs
	}
	const refused = "gate-check-edited"

	r.git("checkout", "-q", "work")
	r.write("docs/spec.md", "# Spec\n\nMore.\n")
	r.commit(worker, "a page")
	r.git("checkout", "-q", "--detach", "main")
	r.git("merge", "-q", "--no-ff", "-m", "merge ref", "work")
	if code, errs := lint("HEAD^1"); code != Yes || strings.Contains(errs, refused) {
		t.Errorf("the edit is main's: %d %s", code, errs)
	}
	if code, errs := lint(cut); code != No || !strings.Contains(errs, refused) {
		t.Errorf("against the old main it would look like the branch's: %d %s", code, errs)
	}

	r.git("checkout", "-q", "work")
	r.edit("\ndepends", "\n  - {id: c3, class: ci, run: \"test -s docs/spec.md\", expect: [{kind: exit, value: \"0\"}]}\ndepends")
	r.commit(worker, "the branch adds a check")
	r.git("checkout", "-q", "--detach", "main")
	r.git("merge", "-q", "--no-ff", "-m", "merge ref", "work")
	if code, errs := lint("HEAD^1"); code != No || !strings.Contains(errs, refused) || !strings.Contains(errs, "check c3 changed") || strings.Contains(errs, "check c1 changed") {
		t.Errorf("one edit is the branch's: %d %s", code, errs)
	}

	r.write(".git/shallow", r.git("rev-parse", "HEAD")+"\n") // a clone of depth 1: the parents are not there
	if code, errs := lint("HEAD^1"); code != No || !strings.Contains(errs, "there is no HEAD^1 to compare with") {
		t.Errorf("no parents to compare with: %d %s", code, errs)
	}
}
