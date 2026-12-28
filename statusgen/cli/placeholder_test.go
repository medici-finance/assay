package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// loopRepo is a repository with a stream for issues, in a working copy of its own: a scan refuses the
// checkout that others share.
func loopRepo(t *testing.T) repo {
	r := newRepo(t)
	repo{T: t, dir: os.Getenv("HOME")}.write(".config/assay/roster.env", "ASSAY_BLESS_LOGIN=ada:20\nASSAY_TRUSTED_LOGINS=ada:20\nASSAY_HOME_REPO=acme/app\nASSAY_SCAN_REPOS=acme/app\n")
	r.write("docs/streams/issue-loop/README.md", "---\nstream: issue-loop\ntitle: Issues\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Issues\n")
	r.commit(checker, "a stream for issues (#5)")
	linked := filepath.Join(t.TempDir(), "linked")
	r.git("worktree", "add", "-q", linked)
	r.git("update-ref", "refs/remotes/origin/main", "main")
	r.dir = linked
	return r
}

func plainIssue(n int, title string, labels ...string) *tree.Issue {
	return &tree.Issue{Number: n, Title: title, State: "open", Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"},
		Labels: labels, Created: clock, History: true, Comments: tree.Read[tree.Comment](), LabelLog: tree.Read[tree.LabelEvent]()}
}

// The lint has nothing against the files a scan writes, they keep the gate the issue gave them, and a
// second scan of the same issues writes nothing.
func TestTheLintTakesWhatAScanWrites(t *testing.T) {
	r := loopRepo(t)
	open := r.snapshot(&tree.Forge{At: clock, Issues: map[int]*tree.Issue{401: plainIssue(401, "plain bug", "bug"), 402: plainIssue(402, "auth token bug", "bug")}})
	scan := func() {
		t.Helper()
		if code, out, errs := r.run("--scan-issues", "--forge-snapshot", open); code != Yes || errs != "" {
			t.Fatalf("the scan: exit %d\n%s%s", code, out, errs)
		}
	}
	scan()
	for n, gate := range map[string]string{"401": "model", "402": "human"} {
		if code, out, errs := r.run("brief", "issue-loop/issue-"+n, "--json"); code != Yes || !strings.Contains(out, `"gate": "`+gate+`"`) {
			t.Errorf("issue-%s, want gate %s: exit %d\n%s%s", n, gate, code, out, errs)
		}
	}
	r.commit(checker, "placeholders (#6)")
	if code, out, errs := r.run("--lint", "--forge-snapshot", open); code != Yes || strings.Contains(out+errs, "PROBLEM") || strings.Contains(out+errs, "issue-loop") {
		t.Errorf("the lint: exit %d\n%s%s", code, out, errs)
	}
	was := r.allUnder("docs")
	scan()
	if now := r.allUnder("docs"); now != was {
		t.Errorf("a second scan changed\n%s\nto\n%s", was, now)
	}
}

// A settled placeholder is in the queue with its gate, until a branch works on its issue.
func TestAPlaceholderIsQueuedUntilItIsClaimed(t *testing.T) {
	r := loopRepo(t)
	r.write("docs/streams/issue-loop/issue-77.md", "---\nschema: placeholder-v1\nbrief: issue-loop/issue-77\nissue: 77\nrepo: acme/app\nwave: 0\nstatus: todo\nlabels: [bug, security]\nhandoff: issue-77.handoff.json\nhandoff-opened: \"2026-10-25T12:00:00Z\"\n---\nSee the issue.\n")
	r.write("docs/streams/issue-loop/issue-77.handoff.json", `{"schema":"intake-handoff-v1","item":"acme/app#77","opened":"2026-10-25T12:00:00Z","revision":1,"deciding_role":"intake-desk","disposition":"repair","delivered":false,"route":"repair","successor":"acme/app#77","author_tier":"","external_role":"","required_action":"","wake_condition":"","evidence":"acme/app#77","verification":null}`+"\n")
	r.commit(checker, "a settled placeholder (#6)")
	if code, out, errs := r.run("brief", "issue-loop/issue-77", "--json"); code != Yes || !strings.Contains(out, "acme/app#77 — see issue (gate:human, effort:M)") {
		t.Errorf("its title does not show its gate: exit %d\n%s%s", code, out, errs)
	}
	for branch, want := range map[string]bool{"feat/other": true, "fix/issue-77-auth-gate": false} {
		f := &tree.Forge{At: clock, Branches: tree.Read("main", branch), Issues: map[int]*tree.Issue{77: plainIssue(77, "a bug", "bug", "security")}}
		code, out, errs := r.run("queue", "--json", "--forge-snapshot", r.snapshot(f))
		if code != Yes || !strings.Contains(out, `"claimsKnown":true`) || strings.Contains(out, `"brief":"issue-loop/issue-77"`) != want {
			t.Errorf("with the branch %s, want it in the queue: %t: exit %d\n%s%s", branch, want, code, out, errs)
		}
	}
}
