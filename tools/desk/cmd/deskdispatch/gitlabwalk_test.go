package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
)

// Who is who on the GitLab of this test. The roles are service accounts; ada is the owner and eve
// somebody nobody has heard of.
const (
	glWorker, glDesk, glJudge, glChecker = 11, 12, 13, 22
	glAda, glEve                         = 20, 31
)

func glMail(id int64) string {
	return fmt.Sprintf("service_account_group_9_%d@noreply.gitlab.example.com", id)
}

// glWalk is a repository on a self-hosted GitLab, and the real statusgen, deskread and deskdispatch
// in one install folder. GitLab answers over HTTP as the real one does. The one stand-in is deskgit,
// which reads the branches over HTTPS only.
type glWalk struct {
	*testing.T
	dir, bin, home string
	gl             *gitlabtest.Server
	now            *time.Time
}

func newGLWalk(t *testing.T) glWalk {
	if runtime.GOOS != "linux" {
		t.Skip("a ci check runs in a network namespace")
	}
	if out, err := exec.Command("unshare", "--user", "--net", "true").CombinedOutput(); err != nil {
		if os.Getenv("ASSAY_TEST_SANDBOX") == "required" {
			t.Fatalf("no sandbox on this machine: %v %s", err, out)
		}
		t.Skipf("no sandbox on this machine: %v %s", err, out)
	}
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	top := t.TempDir()
	w := glWalk{T: t, dir: filepath.Join(top, "app"), bin: filepath.Join(top, "bin"), home: filepath.Join(top, "home"), gl: gitlabtest.New(t, "acme/app"), now: &now}
	for _, d := range []string{w.dir, w.bin, w.home} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"../..", "./cmd/deskread", "./cmd/deskdispatch", "./cmd/deskreconcile"}, {"../../../../statusgen", "."}} {
		build := exec.Command("go", append([]string{"build", "-o", w.bin + "/"}, args[1:]...)...)
		build.Dir, build.Env = args[0], append(os.Environ(), "GOWORK=off")
		if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
			t.Fatalf("%q: %v\n%s", args, err, out)
		}
	}
	w.file(filepath.Join(w.bin, "deskgit"), "#!/bin/sh\ncd '"+w.dir+"' || exit 1\nlist() { git for-each-ref --format=\"$1\" refs/heads | paste -sd, -; }\n"+
		`printf '{"schema":1,"repo":"acme/app","complete":true,"heads":[%s],"tips":{%s}}' "$(list '"%(refname)"')" "$(list '"%(refname)":"%(objectname)"')"`+"\n", 0o755)

	conf := filepath.Join(w.home, ".config/assay")
	w.file(filepath.Join(conf, "roster.env"), strings.Join([]string{
		"ASSAY_ALLOWED_REPOS=acme/app:ci:private", "ASSAY_REPO_FORGES=acme/app=gitlab",
		"ASSAY_TRUSTED_BOT_SLUGS=desk=gitlab:desk:12,reviewer=gitlab:judge:13,verifier=gitlab:checker:22,worker=gitlab:worker:11",
		"ASSAY_GITLAB_ROLE_EMAILS=desk=" + glMail(glDesk) + ",reviewer=" + glMail(glJudge) + ",verifier=" + glMail(glChecker) + ",worker=" + glMail(glWorker),
		"ASSAY_BLESS_LOGIN=ada:20", "ASSAY_TRUSTED_LOGINS=ada:20", "ASSAY_HUMAN_LOGIN_MAP=ada:ada", ""}, "\n"), 0o600)
	for role, id := range map[string]int64{"worker": glWorker, "desk": glDesk, "reviewer": glJudge, "verifier": glChecker} {
		w.file(filepath.Join(conf, "gitlab-"+role+".token"), "fixture-"+role, 0o600)
		w.gl.Tokens["fixture-"+role] = id
	}
	for id, name := range map[int64]string{glWorker: "worker", glDesk: "desk", glJudge: "judge", glChecker: "checker", glAda: "ada", glEve: "eve"} {
		w.gl.Users = append(w.gl.Users, gitlabtest.User{ID: id, Username: name, Email: glMail(id), Bot: id != glAda && id != glEve})
	}

	w.git("init", "-q", "-b", "main")
	w.git("config", "remote.origin.url", "https://gitlab.example.com/acme/app.git")
	w.write("docs/spec.md", "# Spec\n")
	w.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n")
	// One brief at a time, so that a branch which counts as work holds back the next brief.
	w.write("docs/streams/alpha/README.md", "---\nstream: alpha\ntitle: Alpha\nserves: app\nstatus: active\nmax-concurrent: 1\npriority: P1\nrepo: acme/app\nboard: generated\n---\n"+
		"# Alpha\n\n<!-- statusgen:briefs:begin -->\n<!-- statusgen:briefs:end -->\n")
	for num, depends := range map[string]string{"01": "", "02": "alpha/01"} {
		w.write("docs/streams/alpha/brief-"+num+"-part.md", strings.NewReplacer("NUM", num, "WAVE", num[1:], "DEPENDS", depends).Replace(`---
schema: brief-v2
brief: acme:app:alpha:NUM
title: Part NUM
authored: 2029-12-01
wave: WAVE
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
risk-why: nothing here can hurt
exec-tier: any
value: med
issues: []
unblocks: []
outcome: none
sources: ["docs/spec.md"]
checks:
  - {id: c1, class: ci, run: "test -f src/NUM.txt", expect: [{kind: exit, value: "0"}]}
depends: [DEPENDS]
---
# Part NUM
`))
	}
	w.write("docs/streams/alpha/records/01/import.jsonl", "")
	w.write("STATUS.md", "old\n")
	w.commit(glAda, "start")
	return w
}

func (w glWalk) file(name, text string, mode os.FileMode) {
	w.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		w.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), mode); err != nil {
		w.Fatal(err)
	}
}

func (w glWalk) write(name, text string) { w.Helper(); w.file(filepath.Join(w.dir, name), text, 0o644) }

func (w glWalk) git(args ...string) string { w.Helper(); return w.gitIn(w.dir, args...) }

func (w glWalk) gitIn(dir string, args ...string) string {
	w.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit is a commit of everything as id, and GitLab knows it: by the addresses typed in it.
func (w glWalk) commit(id int64, message string) string {
	w.Helper()
	return w.commitIn(w.dir, id, message)
}

func (w glWalk) commitIn(dir string, id int64, message string, how ...string) string {
	w.Helper()
	w.gitIn(dir, "add", "-A")
	as := []string{"-c", "user.name=somebody", "-c", "user.email=" + glMail(id)}
	if how == nil {
		how = []string{"commit", "-q", "--allow-empty"}
	}
	w.gitIn(dir, append(append(as, how...), "-m", message)...)
	sha := w.gitIn(dir, "rev-parse", "HEAD")
	w.gl.Lock()
	defer w.gl.Unlock()
	w.gl.Commits[sha] = gitlabtest.Commit{SHA: sha, AuthorEmail: glMail(id), CommitterEmail: glMail(id)}
	return sha
}

// land merges a branch as a merge request of id, that the judge approved and ada merged. The branch
// stays on origin.
func (w glWalk) land(iid int, by int64, branch, title, body string) {
	w.Helper()
	base, head := w.git("rev-parse", "main"), w.git("rev-parse", branch)
	merge := w.commitIn(w.dir, glAda, fmt.Sprintf("Merge branch '%s' into 'main'\n\n%s\n\nSee merge request acme/app!%d", branch, title, iid), "merge", "-q", "--no-ff", branch)
	w.git("update-ref", "refs/remotes/origin/main", "main")
	w.gl.Lock()
	w.gl.Changes[iid] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: iid, Author: by, Title: title, Body: body, State: "merged", Created: *w.now, Updated: *w.now},
		Source: branch, Target: "main", SHA: head, Base: base, HeadSince: *w.now, Commits: strings.Fields(w.git("rev-list", base+".."+head)),
		Merged: w.now.Add(10 * time.Second), MergedBy: glAda, Merge: merge}
	w.gl.Unlock()
	w.gl.Approve(iid, glJudge, "Verdict: approve\n\nIt does what the brief asks.", w.now.Add(5*time.Second))
}

func (w glWalk) env(loop string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + w.home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "DESK_LOOP=" + loop, "GITLAB_API_BASE=" + w.gl.API()}
}

// statusgen is one call of the installed program, in the session of a desk. The clock moves on.
func (w glWalk) statusgen(loop, dir string, args ...string) (code int, out, errs string) {
	w.Helper()
	*w.now = w.now.Add(time.Minute)
	var o, e bytes.Buffer
	cmd := exec.Command(filepath.Join(w.bin, "statusgen"), append(args, "--root", dir, "--now", w.now.Format(time.RFC3339))...)
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = dir, &o, &e, w.env(loop)
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		w.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), o.String(), e.String()
}

// offers fails unless the queue offers exactly these briefs.
func (w glWalk) offers(when string, want ...string) {
	w.Helper()
	code, out, errs := w.statusgen("worker-desk", w.dir, "--next-up", "--role-claims", "--forge")
	var got struct {
		Known bool `json:"claimsKnown"`
		Rows  []struct {
			Brief string `json:"brief"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || !got.Known {
		w.Fatalf("%s, the queue: %d %v\n%s%s", when, code, err, out, errs)
	}
	var ids []string
	for _, r := range got.Rows {
		ids = append(ids, r.Brief)
	}
	if strings.Join(ids, " ") != strings.Join(want, " ") {
		w.Errorf("%s the queue offers %q, want %q\n%s", when, ids, want, errs)
	}
}

// dispatched is a verifier's home, prepared as a dispatch does it.
func (w glWalk) dispatched(brief string) string {
	w.Helper()
	home := filepath.Join(filepath.Dir(w.dir), "verifier")
	w.git("worktree", "add", "-q", "--detach", home, "main")
	for _, kv := range w.env("the-desk") {
		k, v, _ := strings.Cut(kv, "=")
		w.Setenv(k, v)
	}
	if got, err := attestVerifierDispatch(dispatchOpts{root: w.dir, brief: brief, model: "example-model", tier: "strong"}, "acme/app", home); err != nil || !strings.HasPrefix(got, "OK: ") {
		w.Fatalf("the verifier's dispatch: %q %v", got, err)
	}
	return home
}

// TestAWholeBriefOnGitLab walks one brief from the queue to verified on a self-hosted GitLab, until the
// brief that waits for it can start, and on to done.
func TestAWholeBriefOnGitLab(t *testing.T) {
	w := newGLWalk(t)
	const brief = "docs/streams/alpha/brief-01-part.md"

	w.offers("at the start", "alpha/01")
	w.git("checkout", "-q", "-b", "feat/alpha-01")
	w.write("src/01.txt", "done\n")
	w.commit(glWorker, "add it")
	w.git("checkout", "-q", "main")
	w.offers("while somebody is at it")
	w.land(7, glWorker, "feat/alpha-01", "add it", "Brief: alpha/01")

	w.git("config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	w.git("config", "url."+w.dir+".insteadOf", "https://gitlab.example.com/acme/app.git") // a fetch asks this checkout itself
	preview := exec.Command(filepath.Join(w.bin, "deskreconcile"), "--root", w.dir, "--worktree", filepath.Join(w.home, "preview"), "--dry-run")
	clock := filepath.Join(w.home, "clock") // the real statusgen, at the time of the walk
	w.file(filepath.Join(clock, "statusgen"), "#!/bin/sh\nexec '"+w.bin+"/statusgen' \"$@\" --now "+w.now.Add(time.Minute).Format(time.RFC3339)+"\n", 0o755)
	preview.Env = append(w.env("the-desk"), "PATH="+clock+":"+os.Getenv("PATH"))
	if out, err := preview.CombinedOutput(); err != nil || !strings.Contains(string(out), "alpha/01: todo -> implemented") {
		t.Errorf("deskreconcile: %v\n%s", err, out)
	}
	w.git("checkout", "-q", "-b", "board/delivery")
	if code, out, errs := w.statusgen("the-desk", w.dir, "reconcile", "--apply", "--forge"); code != 0 || !strings.Contains(w.git("status", "--porcelain", "-uall"), "-delivery-") {
		t.Fatalf("no delivery on record: %d %s%s", code, out, errs)
	}
	w.commit(glDesk, "record the delivery")
	w.git("checkout", "-q", "main")
	w.land(8, glDesk, "board/delivery", "record the delivery", "")
	w.offers("before anybody ran the checks")

	home := w.dispatched(filepath.Join(w.dir, brief))
	w.gitIn(home, "config", "user.email", glMail(glChecker))
	if code, out, errs := w.statusgen("verify-desk", home, "verifyrun", brief, "--forge"); code != 0 || strings.Contains(errs, "would not count") {
		t.Fatalf("the run: %d %s%s", code, out, errs)
	}
	w.commitIn(home, glChecker, "record the run")
	w.git("branch", "verify/alpha-01", w.gitIn(home, "rev-parse", "HEAD"))
	w.land(9, glChecker, "verify/alpha-01", "record the run", "")

	check := func() (int, string) {
		code, out, errs := w.statusgen("the-desk", w.dir, "verifyrun", brief, "--check", "--forge")
		return code, out + errs
	}
	code, out := check()
	line := regexp.MustCompile(`comment "([^"]+)"`).FindStringSubmatch(out)
	if code == 0 || line == nil {
		t.Fatalf("a run counts without the word of the account that ran it: %d %s", code, out)
	}
	w.neverCounts(line[1], check)
	w.gl.Say(true, 7, glChecker, line[1], *w.now)
	if code, out := check(); code != 0 {
		t.Fatalf("the verifier approved its run: %d %s", code, out)
	}

	w.git("checkout", "-q", "-b", "verify/flip-alpha-01")
	if code, out, errs := w.statusgen("verify-desk", w.dir, "verifyflip", "--brief", "alpha/01", "--sha", w.gitIn(home, "rev-parse", "HEAD^"), "--runner", "checker", "--forge"); code != 0 {
		t.Fatalf("the flip: %d %s%s", code, out, errs)
	}
	w.commit(glChecker, "alpha/01 is verified")
	w.git("checkout", "-q", "main")
	w.land(10, glChecker, "verify/flip-alpha-01", "alpha/01 is verified", "")
	if code, out, errs := w.statusgen("", w.dir, "regen", "--readmes"); code != 0 { // the board job, on main
		t.Fatalf("the board: %d %s%s", code, out, errs)
	}
	board, _ := os.ReadFile(filepath.Join(w.dir, "docs/streams/alpha/README.md"))
	if !regexp.MustCompile(`(?m)^\| 01 .*\| verified \|`).Match(board) {
		t.Errorf("the board does not say verified:\n%s", board)
	}
	w.commit(glDesk, "regenerate the board")
	w.git("update-ref", "refs/remotes/origin/main", "main")
	w.offers("after that, with every merged branch still there,", "alpha/02")
	w.git("branch", "feat/alpha-02", "main")
	w.offers("while somebody is at the second one")
	for by, want := range map[int64][]string{glWorker: {"alpha/02"}, glEve: nil} {
		w.gl.Lock()
		w.gl.Changes[11] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 11, Author: by, Title: "given up", State: "closed", Created: *w.now, Updated: *w.now},
			Source: "feat/alpha-02", Target: "main", SHA: w.git("rev-parse", "main"), HeadSince: *w.now}
		w.gl.Unlock()
		w.offers(fmt.Sprintf("when account %d opened its merge request and it was closed", by), want...)
	}
	w.git("branch", "-q", "-D", "feat/alpha-02")
	w.gl.Lock()
	delete(w.gl.Changes, 11)
	w.gl.Unlock()
	for _, c := range []struct {
		target  string
		counted int
	}{{"wip", 3}, {"", 3}, {"main", 4}} {
		w.gl.Lock()
		w.gl.Changes[7].Target = c.target
		w.gl.Unlock()
		if code, out, errs := w.statusgen("the-desk", w.dir, "export", "--forge"); code != 0 {
			t.Fatalf("the export: %d %s", code, errs)
		} else if n, unread := counted(t, out); n != c.counted || unread != (c.target == "") {
			t.Errorf("merged into %q: %d changes and unread is %v, want %d", c.target, n, unread, c.counted)
		}
		if c.target != "main" {
			w.offers("while the merge went into \"" + c.target + "\"")
		}
		if code, out, errs := w.statusgen("the-desk", w.dir, "board", "--forge"); code != 0 {
			t.Fatalf("the board: %d %s%s", code, out, errs)
		}
		page, _ := os.ReadFile(filepath.Join(w.dir, "STATUS.md"))
		if says := "into which branch pull request #7 was merged was not read (alpha/01)"; strings.Contains(string(page), says) != (c.target == "") {
			t.Errorf("merged into %q, and the board:\n%s", c.target, page)
		}
		w.git("checkout", "-q", "--", "STATUS.md")
	}
	w.git("checkout", "-q", "feat/alpha-01")
	w.commit(glWorker, "more of it")
	w.git("checkout", "-q", "main")
	w.offers("while somebody goes on with the merged branch")

	flip := func() string {
		_, out, errs := w.statusgen("the-desk", w.dir, "--auto-flip-model", "--dry-run", "--forge")
		return out + errs
	}
	if out := flip(); !strings.Contains(out, "alpha/01 READY verified→done") {
		t.Errorf("reviewed, merged and verified, and it is not done:\n%s", out)
	}
	w.gl.Lock()
	first := *w.gl.Changes[7]
	judged := func(n gitlabtest.Note) bool { return n.Author == glJudge }
	w.gl.Changes[7].Notes = slices.DeleteFunc(slices.Clone(first.Notes), judged)
	w.gl.Changes[7].Approved = []gitlabtest.Approval{{By: glAda, At: *w.now}}
	w.gl.Unlock()
	if out := flip(); strings.Contains(out, "READY") || !strings.Contains(out, `on GitLab with the comment "Verdict: approve" on the merge request`) {
		t.Errorf("a person's click on the page closes the brief, or nothing says what to do instead:\n%s", out)
	}
	w.gl.Say(true, 7, glAda, "Verdict: approve", w.now.Add(time.Second))
	for i, clicked := range []time.Time{*w.now, w.now.Add(time.Minute)} { // before the comment, and after it
		w.gl.Lock()
		w.gl.Changes[7].Approved[0].At = clicked
		w.gl.Unlock()
		if out := flip(); !strings.Contains(out, "alpha/01 READY verified→done") {
			t.Errorf("%d: a person approved with a comment, and it is not done:\n%s", i, out)
		}
	}
	w.gl.Lock()
	*w.gl.Changes[7] = first
	w.gl.Changes[7].HeadSince = w.now.Add(time.Hour) // the push of the head came after the review
	w.gl.Unlock()
	if out := flip(); strings.Contains(out, "READY") {
		t.Errorf("a review from before the last push closes the brief:\n%s", out)
	}
	if len(w.gl.Unknown) > 0 {
		t.Errorf("asked of GitLab, and not answered by its stand-in: %q", w.gl.Unknown)
	}
}

// counted is how many merged changes an export has, and whether it says that some were not read.
func counted(t *testing.T, out string) (n int, unread bool) {
	t.Helper()
	var x struct {
		Changes []struct{}        `json:"changes"`
		Unread  map[string]string `json:"unread"`
	}
	if err := json.Unmarshal([]byte(out), &x); err != nil {
		t.Fatal(err)
	}
	return len(x.Changes), x.Unread["changes"] != ""
}

// neverCounts puts the right words on the merge request in every way that is no approval. A person whom
// the roster lets decide is not in the list: their word counts, as it does on GitHub.
func (w glWalk) neverCounts(line string, check func() (int, string)) {
	w.Helper()
	checker := &w.gl.Users[slices.IndexFunc(w.gl.Users, func(u gitlabtest.User) bool { return u.ID == glChecker })]
	real, before := *checker, slices.Clone(w.gl.Changes[7].Notes)
	for _, c := range []struct {
		name string
		by   int64
		note func(*gitlabtest.Note)
		user func(*gitlabtest.User)
	}{
		{name: "the account that did the work", by: glWorker},
		{name: "another role", by: glJudge},
		{name: "a stranger", by: glEve},
		{name: "an account that is gone", by: 99},
		{name: "a person under the verifier's number", by: glChecker, user: func(u *gitlabtest.User) { u.Bot = false }},
		{name: "an account that GitLab does not describe", by: glChecker, user: func(u *gitlabtest.User) { u.Unread = true }},
		{name: "an account of which GitLab does not say what it is", by: glChecker, user: func(u *gitlabtest.User) { u.Mute = true }},
		{name: "an internal note", by: glChecker, note: func(n *gitlabtest.Note) { n.Internal = true }},
		{name: "a comment that came with an import", by: glChecker, note: func(n *gitlabtest.Note) { n.Imported = true }},
		{name: "a comment that was edited", by: glChecker, note: func(n *gitlabtest.Note) { n.Updated = n.Created.Add(time.Second) }},
		{name: "a comment that was edited at once", by: glChecker, note: func(n *gitlabtest.Note) { n.Updated = n.Created.Add(time.Millisecond) }},
		{name: "a line that GitLab wrote", by: glChecker, note: func(n *gitlabtest.Note) { n.System = true }},
	} {
		w.gl.Say(true, 7, c.by, line, *w.now)
		w.gl.Lock()
		notes := w.gl.Changes[7].Notes
		if c.note != nil {
			c.note(&notes[len(notes)-1])
		}
		if c.user != nil {
			c.user(checker)
		}
		w.gl.Unlock()
		if code, out := check(); code == 0 {
			w.Errorf("%s: it counts as an approval\n%s", c.name, out)
		}
		w.gl.Lock()
		*checker, w.gl.Changes[7].Notes = real, before
		w.gl.Unlock()
	}
}
