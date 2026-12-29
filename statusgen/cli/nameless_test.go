package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The records say which account did something. No page that is written from them does, whatever a
// person did: run a check, take a run as it is, approve a changed check, review, refuse or sign off.
func TestNoPageNamesTheAccountOfAPerson(t *testing.T) {
	r := newRepo(t)
	home := repo{T: t, dir: os.Getenv("HOME")}
	home.write(".config/assay/roster.env", "ASSAY_BLESS_LOGIN=ada-login:1\nASSAY_TRUSTED_LOGINS=ada-login:1\nASSAY_HUMAN_LOGIN_MAP=ada:ada-login\nASSAY_TRUSTED_BOT_SLUGS=verifier=checker:22,worker=worker:11\n")
	if err := os.Chmod(filepath.Join(home.dir, ".config/assay/roster.env"), 0o600); err != nil {
		t.Fatal(err)
	}
	ada := fact.Actor{Login: "ada-login", UID: 1, Kind: "human"}
	event := func(num string, e fact.Event) {
		t.Helper()
		_, _, _ = r.run("version") // the clock moves on
		e.V, e.Brief, e.By, e.At, e.Commit, e.Basis = 1, fact.ID("alpha/"+num), ada, *r.now, r.git("rev-parse", "HEAD"), fact.Recorded
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		r.write("docs/streams/alpha/records/"+num+"/"+e.FileName(), string(raw)+"\n")
	}
	const digest = "0123456789abcdef0123456789abcdef01234567"
	did := func(num string, got fact.Result, to fact.Status) {
		merge := r.commit(worker, "do it (#7)\n\nBrief: alpha/"+num)
		event(num, fact.Event{Kind: fact.KDelivery, Delivery: &fact.Delivery{Repo: "acme/app", PR: 7, Merge: merge, Author: ada}})
		event(num, fact.Event{Kind: fact.KState, State: &fact.StateChange{From: fact.Todo, To: fact.Implemented}})
		event(num, fact.Event{Kind: fact.KRun, Note: "by hand", Run: &fact.Run{Verdict: got, Model: "oak-7", Dispatcher: "ada-login", Checks: []fact.CheckResult{{ID: "c1", Result: got}}}})
		for _, scope := range []string{"unshown", "own-brief", "check-change"} {
			event(num, fact.Event{Kind: fact.KApproval, Approval: &fact.Approval{Repo: "acme/app", Scope: scope, Verdict: fact.Pass, Issue: 5, Comment: 9}})
		}
		event(num, fact.Event{Kind: fact.KCheckChange, Change: &fact.CheckChange{Check: "c1", Old: digest, New: digest, Why: "it looks closer"}})
		if to.Rank() >= fact.Verified.Rank() {
			event(num, fact.Event{Kind: fact.KState, State: &fact.StateChange{From: fact.Implemented, To: fact.Verified}})
		}
		event(num, fact.Event{Kind: fact.KReview, Approval: &fact.Approval{Repo: "acme/app", Scope: "review", Verdict: fact.Pass, Issue: 7}})
		if to == fact.Done {
			event(num, fact.Event{Kind: fact.KApproval, Approval: &fact.Approval{Repo: "acme/app", Scope: "delivery", Verdict: fact.Pass, Issue: 5, Closed: true}})
			event(num, fact.Event{Kind: fact.KState, State: &fact.StateChange{From: fact.Verified, To: fact.Done}})
		}
	}
	for _, num := range []string{"03", "04", "05", "06"} {
		r.write("docs/streams/alpha/brief-"+num+"-x.md", strings.NewReplacer("gate: model", "gate: human\ngate-why: it cannot be undone", "irreversible: no", "irreversible: yes").Replace(brief(num, "depends: []\ndecision-issue: 5\n")))
	}
	const six, link = "docs/streams/alpha/brief-06-x.md", "https://github.com/acme/app/issues/5#issuecomment-"
	r.write(six, strings.Replace(r.read(six), "depends: []\n", "depends: []\ndesign: DR-one-alpha-six\nruling: \""+link+"8\"\n", 1))
	r.write("docs/streams/decisions/DR-one-alpha-six.md", "---\nid: DR-one-alpha-six\ndate: \"2029-01-02\"\ntitle: One\nconsequence: minor\ndecided-by: \"human:ada "+link+"8\"\nalternatives: [\"none\"]\naccepted: [\"it stays\"]\n---\n\nText.\n")
	r.commit(worker, "more")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD") // the lint judges what comes from here on
	did("01", fact.Pass, fact.Done)
	did("03", fact.Fail, fact.Implemented)
	did("04", fact.Pass, fact.Verified)
	did("05", fact.Pass, fact.Done)
	event("05", fact.Event{Kind: fact.KRun, Run: &fact.Run{Verdict: fact.Fail, Checks: []fact.CheckResult{{ID: "c1", Result: fact.Fail}}}}) // under its sign-off
	r.commit(checker, "record it")
	file := r.snapshot(&tree.Forge{At: clock, PRs: map[int]*tree.PR{}, Issues: map[int]*tree.Issue{5: {Number: 5, State: "closed", Title: "alpha/01", Author: ada, Created: clock, History: true,
		States: tree.Read(tree.StateEvent{At: *r.now, Closed: true, By: ada, Via: tree.ByHand}), LabelLog: tree.Read[tree.LabelEvent](),
		Comments: tree.Read(tree.Comment{ID: 8, Author: ada, At: clock, Body: "approve DR-one-alpha-six"}, tree.Comment{ID: 9, Author: ada, At: *r.now, Body: "alpha/03: not this week"}, tree.Comment{ID: 10, Author: ada, At: *r.now, Body: "reject alpha/06"})}}})

	if code, out, errs := r.run("regen", "--readmes"); code != Yes {
		t.Fatalf("the tables: exit %d\n%s%s", code, out, errs)
	}
	if code, out, errs := r.run("board", "--forge-snapshot", file); code != Yes {
		t.Fatalf("the board: exit %d\n%s%s", code, out, errs)
	}
	_, lint, notes := r.run("lint", "--all", "--forge-snapshot", file)
	if said := lint + notes; strings.Contains(said, "ada-login") || !strings.Contains(said, "the record says a person but worker[bot] committed it") {
		t.Errorf("the lint names the account, or read nothing:\n%s", said)
	}
	for _, page := range []string{"docs/streams/alpha/README.md", "STATUS.md"} {
		if text := r.read(page); !strings.Contains(text, "a person") {
			t.Errorf("%s shows nothing that a person did:\n%s", page, text)
		}
	}
	if _, all, _ := r.run("decisions", "--forge-snapshot", file); !strings.Contains(all, link+"10 says no") || !strings.Contains(r.read("STATUS.md"), "alpha/06 → #5") {
		t.Errorf("the refusal is not on the board:\n%s", all)
	}
	err := filepath.WalkDir(r.dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if err == nil && (d.Name() == ".git" || d.Name() == "records") {
				return filepath.SkipDir
			}
			return err
		}
		raw, err := os.ReadFile(name)
		for l := range strings.Lines(string(raw)) {
			if strings.Contains(l, "ada-login") {
				t.Errorf("%s: %s", name, l)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
