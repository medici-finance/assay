package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// TestVerifiedOnGitLab walks from the run to verified where the forge says who opened a merge
// request and who wrote a comment, and nothing about who made a commit.
func TestVerifiedOnGitLab(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	const maker, tester = "service_account_group_9_aa@noreply.gitlab.com", "service_account_group_9_bb@noreply.gitlab.com"
	r := newRepo(t)
	jobRoster(t)
	t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "reviewer=gitlab:judge:13,verifier=gitlab:checker:22,worker=gitlab:worker:11")
	t.Setenv("ASSAY_GITLAB_ROLE_EMAILS", "worker="+maker+",verifier="+tester)
	r.git("config", "remote.origin.url", "https://gitlab.com/acme/app.git")
	as := func(email, token string) {
		r.git("config", "user.email", email)
		r.git("config", "user.name", "Service")
		*r.me = token
	}
	commit := func(message string) string {
		r.git("add", "-A")
		r.git("commit", "-q", "--allow-empty", "-m", message)
		return r.git("rev-parse", "HEAD")
	}
	as(maker, worker)
	r.write("src/01.txt", "done\n")
	merge := commit("add it\n\nBrief: alpha/01")
	f := r.merged(merge)
	f.PRs[7].Author = fact.Actor{Login: "worker", UID: 11, Kind: "app"}
	f.PRs[7].Comments = tree.Read[tree.Comment]()
	snapshot := func() string {
		r.snapshot(f)
		for _, s := range f.Commits {
			s.Verified, s.Mute, s.Committer, s.Author = false, true, fact.Actor{}, f.PRs[7].Author
			if parts, _ := s.Parts.All(); len(parts) > 0 {
				s.Parts = tree.Read(tree.Signed{SHA: parts[0].SHA, Mute: true, Author: s.Author})
			}
		}
		return r.said(f)
	}
	r.run("reconcile", "--apply", "--forge-snapshot", snapshot())
	commit("record the delivery")

	as(tester, checker)
	if code, out, errs := r.run("verifyrun", "alpha/01"); code != Yes || strings.Contains(errs, "would not count") {
		t.Fatalf("the run: %d %s%s", code, out, errs)
	}
	commit("record the run")
	names, _ := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*-run-*.json"))
	if len(names) != 1 {
		t.Fatalf("%q", names)
	}
	code, out, _ := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", snapshot())
	_, line, found := strings.Cut(out, `comment "`)
	line, _, _ = strings.Cut(line, `"`)
	if code == Yes || !found {
		t.Fatalf("nobody said who ran it: %d %s", code, out)
	}
	for _, c := range []struct {
		by   fact.Actor
		want int
	}{{fact.Actor{Login: "worker", UID: 11, Kind: "app"}, Unchecked}, {fact.Actor{Login: "checker", UID: 22, Kind: "app"}, Yes}} {
		f.PRs[7].Comments.Add(tree.Comment{ID: c.by.UID, Author: c.by, Body: line, At: *r.now})
		if code, out, errs := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", snapshot()); code != c.want {
			t.Errorf("after %s said %q: %d, want %d\n%s%s", c.by.Login, line, code, c.want, out, errs)
		}
	}
	if code, out, errs := r.run("verifyflip", "--brief", "alpha/01", "--sha", r.git("rev-parse", "HEAD^"), "--runner", "checker", "--forge-snapshot", snapshot()); code != Yes ||
		!strings.Contains(r.read("docs/streams/alpha/README.md"), "| verified |") {
		t.Errorf("the flip: %d\n%s%s", code, out, errs)
	}
}

// TestWhoRanOnGitLab: there too the runner is the account of the token. The address that the roster
// gives the verifier, and the job's variables, name nobody.
// regression: #10127
func TestWhoRanOnGitLab(t *testing.T) {
	const tester = "service_account_group_9_bb@noreply.gitlab.com"
	r := newRepo(t)
	jobRoster(t)
	t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "reviewer=gitlab:judge:13,verifier=gitlab:checker:22,worker=gitlab:worker:11")
	t.Setenv("ASSAY_GITLAB_ROLE_EMAILS", "verifier="+tester)
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it")
	r.git("config", "remote.origin.url", "https://gitlab.com/acme/app.git")
	r.git("config", "user.email", tester)
	r.git("config", "user.name", "checker")
	for _, c := range []struct {
		me   string
		want fact.Actor
	}{
		{checker, fact.Actor{Login: "checker", UID: 22, Kind: "app", For: "ada"}},
		{worker, fact.Actor{Login: "worker", UID: 11, Kind: "app", For: "ada"}},
		{"33+checker@", fact.Actor{Login: "checker", UID: 33, Kind: "human"}}, // the name of another account
		{"", fact.Actor{Kind: "unknown"}},
	} {
		got, errs := r.whoRan(c.me, "GITLAB_CI=true", "GITLAB_USER_LOGIN=checker", "GITLAB_USER_ID=22", "GITLAB_USER_EMAIL="+tester, "GIT_AUTHOR_NAME=checker", "GIT_AUTHOR_EMAIL="+tester)
		if got != c.want || strings.Contains(errs, nobodyRan) != (c.me == "") {
			t.Errorf("as %q: recorded as %+v, want %+v\n%s", c.me, got, c.want, errs)
		}
	}
}
