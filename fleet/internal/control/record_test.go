package control

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/brief"
)

const (
	verifierID = "77+verifier-app[bot]" + "@users.noreply.github.com"
	roster     = "ASSAY_BLESS_LOGIN=kim:5\nASSAY_TRUSTED_LOGINS=kim:5\nASSAY_TRUSTED_BOT_SLUGS=verifier=verifier-app:77,reviewer=reviewer-app:88\n" +
		"ASSAY_ALLOWED_REPOS=o/r\nASSAY_HOME_REPO=o/r\nASSAY_HUMAN_LOGIN_MAP=kim:kim\n"
)

// Brief 02 has what is hard to copy into a table: a pipe and backticks. The others only read their own file, which statusgen can tell.
func checkRows(num string) string {
	if num == "02" {
		return "| 1 | `look` | exit 0 |\n| 2 | ``echo `date` \\| cat`` | exit 0 |"
	}
	return "| 1 | `cat f/" + num + ".txt` | exit 0 |\n| 2 | `cat f/" + num + ".txt \\| wc -l` | exit 0 |"
}

func briefText(num, gate string) string {
	return strings.NewReplacer("NUM", num, "GATE", gate, "ROWS", checkRows(num)).Replace(`---
brief: alpha/NUM
title: Brief NUM
why: The fleet needs a file here so that a later brief can build on it.
wave: 0
depends: []
unblocks: []
effort: S
gate: GATE
gate-why: A person wants to see this one first.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v1
authored: 2026-01-01 by a test
sources: ["test"]
decision-issue: 9
ruling: https://github.com/o/r/issues/9#issuecomment-1
---

# Brief NUM

## Context
files: f/NUM.txt
facts:
- none

## Task
1. Write f/NUM.txt.

## Verify (executable — no prose-only DoD items)
| # | Command | Expect |
|---|---------|--------|
ROWS

## Evidence
<!-- appended at implementation time by a NON-implementer. -->

## Review
Gate: GATE (from frontmatter).
`)
}

// newBoardRig has a repository with briefs in it: status by number; a number from 50 on needs a person.
func newBoardRig(t *testing.T, status map[string]string) *rig {
	r := newRig(t)
	r.forge.bodies = map[int]string{}
	r.verifier = &Identity{Login: "verifier-app[bot]", ID: 77, Forge: identity{r.forge, "verifier-app[bot]"}}
	r.reviewer = &Identity{Login: "reviewer-app[bot]", ID: 88, Forge: identity{r.forge, "reviewer-app[bot]"}}
	files := map[string]string{}
	board := "---\nstream: alpha\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# alpha\n\nA stream.\n\n## Briefs\n\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|-------|------|--------|--------|----------|----------|\n"
	var nums []string
	for n := range status {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	for _, n := range nums {
		files["docs/streams/alpha/brief-"+n+"-x.md"] = briefText(n, gateOf(n))
		board += fmt.Sprintf("| %s | [Brief %s](./brief-%s-x.md) | 0 | S | %s | — | — |\n", n, n, n, status[n])
	}
	files["docs/streams/alpha/README.md"] = board + "\n## Critical path\nNone.\n\n## Dependency waves\n- Wave 0: " + strings.Join(nums, ", ") + "\n"
	r.push(t, "seed the board", "", files)
	return r
}

func gateOf(num string) string {
	if num >= "50" {
		return "human"
	}
	return "model"
}

// push commits files to main as somebody outside the fleet.
func (r *rig) push(t *testing.T, msg, merge string, files map[string]string) {
	t.Helper()
	d := filepath.Join(r.dir, "seed")
	git(t, d, "pull", "-q", "--ff-only", r.forge.dir, "main")
	if merge != "" {
		git(t, d, "fetch", "-q", r.forge.dir, merge)
		git(t, d, "merge", "-q", "--no-ff", "-m", msg, "FETCH_HEAD")
	}
	for p, text := range files {
		p = filepath.Join(d, p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if files != nil {
		git(t, d, "add", "-A")
		git(t, d, "commit", "-qm", msg)
	}
	git(t, d, "push", "-q", r.forge.dir, "main")
}

func (r *rig) main(t *testing.T, path string) string {
	t.Helper()
	return git(t, r.forge.dir, "show", "main:"+path)
}

func (r *rig) row(t *testing.T, num string) string {
	t.Helper()
	status, verified, err := brief.BoardRow(r.main(t, "docs/streams/alpha/README.md"), num)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(status + " " + verified)
}

func (r *rig) submitBriefs(t *testing.T, c *Controller, nums []string, built bool) {
	t.Helper()
	var jobs []NewJob
	for _, n := range nums {
		p := "docs/streams/alpha/brief-" + n + "-x.md"
		b, err := brief.Read("alpha/"+n, r.main(t, p)+"\n")
		if err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, NewJob{Key: "alpha/" + n, Title: n, BriefPath: p, Brief: b.Text, Gate: b.Gate, Checks: b.Checks, DataClass: "fake", Built: built})
	}
	if _, err := c.Submit(context.Background(), "test", jobs); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) evidencePR(t *testing.T) string {
	t.Helper()
	r.forge.mu.Lock()
	defer r.forge.mu.Unlock()
	last := ""
	for b, n := range r.forge.prs {
		if strings.HasPrefix(b, "fleet/evidence-") && (last == "" || n > r.forge.prs[last]) {
			last = b
		}
	}
	return last
}

// statusgen is the real board tool, built from this checkout.
func statusgen(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("FLEET_TEST_STATUSGEN"); p != "" {
		return p
	}
	src, _ := filepath.Abs("../../../statusgen")
	if _, err := os.Stat(src); err != nil {
		t.Skip("statusgen is not in this checkout")
	}
	bin := filepath.Join(t.TempDir(), "statusgen")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build statusgen: %v\n%s", err, out)
	}
	return bin
}

// tool runs statusgen in a fresh clone of the forge's main, with a gh that knows this forge, and returns the clone and the output.
func (r *rig) tool(t *testing.T, bin string, ok bool, args ...string) (dir, out string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "clone")
	git(t, r.dir, "clone", "-q", r.forge.dir, dir)
	return dir, r.toolIn(t, bin, dir, ok, args...)
}

func (r *rig) toolIn(t *testing.T, bin, dir string, ok bool, args ...string) string {
	t.Helper()
	home, tools := t.TempDir(), t.TempDir()
	conf := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(conf, 0o700); err != nil {
		t.Fatal(err)
	}
	r.forge.mu.Lock()
	state, _ := json.Marshal(ghState{r.forge.dir, r.forge.prs, r.forge.bodies, r.forge.reviews})
	r.forge.mu.Unlock()
	self, _ := os.Executable()
	for p, text := range map[string]string{filepath.Join(conf, "roster.env"): roster, filepath.Join(tools, "state.json"): string(state),
		filepath.Join(tools, "gh"): "#!/bin/sh\nFLEET_FAKE_GH=" + filepath.Join(tools, "state.json") + " exec " + self + " \"$@\"\n"} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Chmod(filepath.Join(tools, "gh"), 0o700)
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	for _, kv := range os.Environ() { // the tool declines a repository when git is configured from outside
		if !strings.HasPrefix(kv, "GIT") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "PATH="+tools+":"+os.Getenv("PATH"), "GH_TOKEN=x", "GIT_CONFIG_NOSYSTEM=1", "HTTPS_PROXY=http://127.0.0.1:1", "https_proxy=http://127.0.0.1:1")
	quiet := exec.Command("go", "telemetry", "off") // the tool may run go, whose telemetry child would outlive this home
	quiet.Env = cmd.Env
	if out, err := quiet.CombinedOutput(); err != nil {
		t.Fatalf("go telemetry off: %v\n%s", err, out)
	}
	out, err := cmd.CombinedOutput()
	if (err == nil) != ok {
		t.Fatalf("statusgen %v: %v\n%s", args, err, out)
	}
	return string(out)
}

type ghState struct {
	Dir     string
	PRs     map[string]int
	Bodies  map[int]string
	Reviews []string
}

func TestMain(m *testing.M) {
	if f := os.Getenv("FLEET_FAKE_GH"); f != "" {
		os.Exit(fakeGH(f, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeGH answers what statusgen asks the gh command about pull requests.
func fakeGH(file string, args []string) int {
	raw, _ := os.ReadFile(file)
	var s ghState
	if err := json.Unmarshal(raw, &s); err != nil {
		return 1
	}
	run := func(a ...string) string {
		out, _ := exec.Command("git", append([]string{"-C", s.Dir}, a...)...).Output()
		return strings.TrimSpace(string(out))
	}
	type pr struct {
		n                 int
		head, merge, date string
	}
	all := map[string]pr{}
	for b, n := range s.PRs {
		p := pr{n: n, head: run("rev-parse", "refs/heads/"+b)}
		// The first commit of main's own line that holds the head is the merge.
		for _, l := range strings.Fields(run("log", "--first-parent", "--reverse", "--format=%H", p.head+"..main")) {
			if exec.Command("git", "-C", s.Dir, "merge-base", "--is-ancestor", p.head, l).Run() == nil {
				p.merge, p.date = l, run("show", "-s", "--format=%cd", "--date=format-local:%Y-%m-%dT%H:%M:%SZ", l)
				break
			}
		}
		all[fmt.Sprint(n)] = p
	}
	say := func(v any) int { return map[bool]int{true: 0, false: 1}[json.NewEncoder(os.Stdout).Encode(v) == nil] }
	all1 := strings.Join(args, " ")
	word := func(prefix string) string {
		_, rest, _ := strings.Cut(all1, prefix)
		return strings.FieldsFunc(rest+" ", func(c rune) bool { return c == '/' || c == ' ' || c == '?' })[0]
	}
	switch {
	case strings.Contains(all1, "graphql"):
		fmt.Println(`{"data":{"repository":{"pullRequest":{"lastEditedAt":null}}}}`)
		return 0
	case strings.Contains(all1, "/contents/"):
		_, rest, _ := strings.Cut(all1, "/contents/")
		path, ref, _ := strings.Cut(rest, "?ref=")
		out, err := exec.Command("git", "-C", s.Dir, "show", ref+":"+path).Output()
		_, _ = os.Stdout.Write(out)
		return map[bool]int{true: 0, false: 1}[err == nil]
	case strings.HasPrefix(all1, "pr list"):
		found := []map[string]int{}
		for _, p := range all {
			for _, a := range args {
				if q := strings.Trim(strings.TrimSuffix(a, " in:body"), `"`); q != a && p.merge != "" && strings.Contains(s.Bodies[p.n], q) {
					found = append(found, map[string]int{"number": p.n})
				}
			}
		}
		return say(found)
	case strings.HasPrefix(all1, "pr view"):
		p := all[args[2]]
		return say(map[string]string{"headRefOid": p.head, "state": map[bool]string{true: "MERGED", false: "OPEN"}[p.merge != ""], "mergedAt": p.date})
	case strings.Contains(all1, "/commits/"):
		sha := word("/commits/")
		found := []any{}
		for _, p := range all {
			if p.merge != "" && (sha == p.head || sha == p.merge) {
				found = append(found, map[string]any{"number": p.n, "merged_at": p.date, "merge_commit_sha": p.merge, "head": map[string]string{"sha": p.head}})
			}
		}
		return say(found)
	case strings.Contains(all1, "/pulls/"):
		p := all[word("/pulls/")]
		files := strings.Fields(run("diff-tree", "-r", "--name-only", p.head+"^", p.head))
		switch {
		case strings.Contains(all1, "/commits"):
			return say([]map[string]string{{"sha": p.head}})
		case strings.Contains(all1, "/files"):
			for _, f := range files {
				_, patch, _ := strings.Cut(run("diff", p.head+"^", p.head, "--", f), "\n@@")
				_ = say([]any{f, "", "@@" + patch})
			}
			return 0
		case strings.Contains(all1, "/reviews"):
			found := []any{}
			for _, login := range []string{"reviewer-app[bot]", "verifier-app[bot]"} {
				if slices.Contains(s.Reviews, fmt.Sprint(p.n, p.head, login)) {
					found = append(found, map[string]any{"user": map[string]string{"login": login, "type": "Bot"}, "state": "APPROVED", "commit_id": p.head})
				}
			}
			return say(found)
		}
		return say(map[string]any{"body": s.Bodies[p.n], "changed_files": len(files), "user": map[string]string{"login": "lander-app[bot]"}, "head": map[string]string{"sha": p.head},
			"base": map[string]any{"ref": "main", "repo": map[string]string{"default_branch": "main"}}})
	}
	fmt.Fprintln(os.Stderr, "fake gh: unknown", all1)
	return 1
}

// The repository's own tools accept what the fleet wrote: landed work goes implemented, verified, done, and a brief that needs a
// person stays where it is until that person signs it off.
func TestRealBoardToolsAcceptTheEvidence(t *testing.T) {
	bin := statusgen(t)
	r := newBoardRig(t, map[string]string{"01": "todo", "02": "todo", "03": "implemented", "50": "todo"})
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01", "02", "50"}, false)
	r.submitBriefs(t, c, []string{"03"}, true) // on main already, says the board; the file is not there
	eventually(t, "the brief for a person waits", func() bool {
		return r.count(t, `SELECT count(*) FROM jobs WHERE state='ready' AND key='alpha/50'`) == 1
	})
	var id int64
	var head string
	if err := r.db.QueryRow(context.Background(), `SELECT id, head_sha FROM jobs WHERE key='alpha/50'`).Scan(&id, &head); err != nil {
		t.Fatal(err)
	}
	if err := c.Approve(context.Background(), "owner", id, head); err != nil {
		t.Fatal(err)
	}
	eventually(t, "everything landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 4 })
	if n := r.count(t, `SELECT count(*) FROM records r JOIN jobs j ON j.id=r.job_id WHERE j.key='alpha/03' AND (outcome='verify-fail' OR outcome='verified' AND j.pr<>0)`); n != 2 {
		t.Errorf("work that failed on main was not repaired once: %d records", n)
	}
	eventually(t, "evidence on main", func() bool { return r.count(t, `SELECT count(*) FROM records WHERE state='owed'`) == 0 })

	if got := r.row(t, "01"); got != "todo" {
		t.Errorf("the fleet moved a row that only reconcile may move: %q", got)
	}
	if got := r.row(t, "03"); !strings.HasPrefix(got, "verified 20") {
		t.Errorf("the row of a brief that was implemented is %q", got)
	}
	// What the hourly `statusgen reconcile` does with merged pull requests; it asks GitHub itself, so it cannot run here.
	r.push(t, "reconcile", "", map[string]string{"docs/streams/alpha/README.md": strings.ReplaceAll(r.main(t, "docs/streams/alpha/README.md"), "| todo |", "| implemented |")})
	before := git(t, r.forge.dir, "rev-parse", "main")
	eventually(t, "rows verified", func() bool {
		return strings.HasPrefix(r.row(t, "01"), "verified 20") && strings.HasPrefix(r.row(t, "02"), "verified 20")
	})
	if got := r.row(t, "50"); got != "implemented" {
		t.Errorf("a brief for a person moved to %q", got)
	}

	// The real verifyflip, on the commit before, makes the same row.
	dir := filepath.Join(t.TempDir(), "before")
	git(t, r.dir, "clone", "-q", r.forge.dir, dir)
	git(t, dir, "reset", "-q", "--hard", before)
	for _, n := range []string{"01", "02"} {
		var sha string
		if err := r.db.QueryRow(context.Background(), `SELECT landed_sha FROM jobs WHERE key=$1`, "alpha/"+n).Scan(&sha); err != nil {
			t.Fatal(err)
		}
		t.Log(r.toolIn(t, bin, dir, true, "verifyflip", "--brief", "alpha/"+n, "--sha", sha, "--runner", "verifier-app[bot]"))
	}
	if read(t, dir, "docs/streams/alpha/README.md") != r.main(t, "docs/streams/alpha/README.md") {
		t.Errorf("verifyflip made\n%s\nand the fleet\n%s", read(t, dir, "docs/streams/alpha/README.md"), r.main(t, "docs/streams/alpha/README.md"))
	}

	// verified -> done, by the job that runs on every push to main.
	dir, out := r.tool(t, bin, true, "--auto-flip-model", "--root", ".")
	t.Log(out)
	r.push(t, "done", "", map[string]string{"docs/streams/alpha/README.md": read(t, dir, "docs/streams/alpha/README.md")})
	if got := r.row(t, "02"); !strings.HasPrefix(got, "verified ") || !strings.Contains(out, "alpha/02 REFUSED") {
		t.Errorf("statusgen no longer asks for a new run of a check it cannot read after later landings: %q", got)
	}
	for _, n := range []string{"01", "03"} {
		if got := r.row(t, n); !strings.HasPrefix(got, "done ") {
			t.Errorf("brief %s is %q", n, got)
		}
	}
	if got := r.row(t, "50"); got != "implemented" {
		t.Errorf("the brief for a person moved to %q without one", got)
	}
	// The person's own sign-off: statusgen reads the ruling from GitHub last, after it has accepted the fleet's evidence.
	if _, out = r.tool(t, bin, false, "--root", ".", "--close-verify", "alpha/50"); !strings.Contains(out, "decision-gate hold") {
		t.Errorf("the evidence is not enough for a sign-off: %s", out)
	}
	_, out = r.tool(t, bin, true, "--root", ".", "--lint")
	if i := strings.Index(out, "LINT: "); i < 0 || !strings.HasPrefix(out[i:], "LINT: PASS") {
		t.Errorf("lint: %s", out)
	}
}

func read(t *testing.T, dir, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, p))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// entries counts what main holds for each brief: entries of the fleet and outcome files.
func (r *rig) entries(t *testing.T, num string) (evidence, files int) {
	t.Helper()
	list := git(t, r.forge.dir, "ls-tree", "-r", "--name-only", "main", "docs/streams/verify-outcomes/")
	return strings.Count(r.main(t, "docs/streams/alpha/brief-"+num+"-x.md"), "fleet job "), strings.Count(list, "/"+num+"-")
}

// With merge_mode=approve evidence waits in one draft pull request until a person merges it, and is not offered again after that.
func TestEvidenceWaitsForAPerson(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented", "04": "implemented"})
	ctx := context.Background()
	c, done := r.controller(t)
	defer done()
	set(t, c, "approve", 10, 100000)
	land := func(nums ...string) {
		r.submitBriefs(t, c, nums, false)
		for _, n := range nums {
			var id int64
			var head string
			eventually(t, n+" is ready", func() bool {
				return r.db.QueryRow(ctx, `SELECT id, head_sha FROM jobs WHERE key=$1 AND state='ready'`, "alpha/"+n).Scan(&id, &head) == nil
			})
			if err := c.Approve(ctx, "owner", id, head); err != nil {
				t.Fatal(err)
			}
		}
		eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done'`) == 0 })
	}
	pushed := func(prs, n int) {
		eventually(t, "a batch is offered", func() bool {
			return r.count(t, `SELECT count(*) FROM effects WHERE kind='evidence_pr' AND state='done'`) == prs && r.count(t, `SELECT count(*) FROM effects WHERE lane='evidence' AND state='wanted'`) == 0 &&
				r.count(t, `SELECT coalesce((SELECT jsonb_array_length(payload->'records') FROM effects WHERE kind='evidence_push' ORDER BY created_at DESC LIMIT 1),0)`) == n
		})
	}
	land("01", "02")
	pushed(1, 2)
	first := r.evidencePR(t)
	time.Sleep(1500 * time.Millisecond)
	if e, f := r.entries(t, "01"); e+f != 0 || r.row(t, "01") != "implemented" {
		t.Fatal("evidence reached main without a person")
	}
	if n := r.count(t, `SELECT count(*) FROM records WHERE state='owed'`); n != 2 {
		t.Errorf("%d owed, want 2: it is not on main", n)
	}
	head := git(t, r.forge.dir, "rev-parse", first)
	r.push(t, "someone lands something else", "", map[string]string{"other": "x"})
	time.Sleep(1500 * time.Millisecond)
	if git(t, r.forge.dir, "rev-parse", first) != head {
		t.Error("the batch was made again although it still fits")
	}
	r.push(t, "a person merges the evidence", first, nil)
	eventually(t, "nothing owed", func() bool { return r.count(t, `SELECT count(*) FROM records WHERE state<>'settled'`) == 0 })
	for _, n := range []string{"01", "02"} {
		if e, f := r.entries(t, n); e != 1 || f != 1 || !strings.HasPrefix(r.row(t, n), "verified 20") {
			t.Errorf("brief %s: %d entries, %d files, row %q", n, e, f, r.row(t, n))
		}
	}
	land("04")
	pushed(2, 1)
	if second := r.evidencePR(t); second == first {
		t.Error("new evidence went to a pull request that is merged")
	}
}

// Without a verifier and a reviewer nothing is written in their name; what is owed is written once they are there.
func TestNoIdentityNoEvidence(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented"})
	v, w := r.verifier, r.reviewer
	r.verifier, r.reviewer = nil, nil
	c, done := r.controller(t)
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01", "02"}, false)
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 2 })
	time.Sleep(1500 * time.Millisecond)
	if e, f := r.entries(t, "01"); e+f != 0 || len(r.forge.reviews) != 0 || r.evidencePR(t) != "" {
		t.Fatal("something was written without an identity for it")
	}
	if a, b := r.count(t, `SELECT count(*) FROM records WHERE state='owed'`), r.count(t, `SELECT count(*) FROM effects WHERE kind='approve_pr' AND state='wanted'`); a != 2 || b != 2 {
		t.Errorf("owed: %d records and %d approvals, want 2 and 2", a, b)
	}
	done()
	r.verifier, r.reviewer = v, w
	_, done = r.controller(t)
	defer done()
	eventually(t, "caught up", func() bool {
		return r.count(t, `SELECT count(*) FROM records WHERE state<>'settled'`)+r.count(t, `SELECT count(*) FROM effects WHERE state='wanted'`) == 0
	})
	if e, f := r.entries(t, "02"); e != 1 || f != 1 || len(r.forge.reviews) != 2 {
		t.Errorf("%d entries, %d files, %d reviews", e, f, len(r.forge.reviews))
	}
}

// A check that could not run is no failure of the work: it is recorded as blocked and the owner is asked.
func TestBlockedRunIsRecordedNotRepaired(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented"})
	c, done := r.controller(t)
	defer done()
	r.noTool = true
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01"}, true)
	eventually(t, "held", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='held'`) == 1 })
	eventually(t, "recorded", func() bool { return r.count(t, `SELECT count(*) FROM records WHERE state='settled'`) == 1 })
	e, f := r.entries(t, "01")
	file := git(t, r.forge.dir, "grep", "", "main", "--", "docs/streams/verify-outcomes/alpha/")
	if e != 0 || f != 1 || !strings.Contains(file, `"outcome":"blocked"`) || !strings.Contains(file, `{"row":"1","result":"could-not-run"}`) || r.row(t, "01") != "implemented" {
		t.Errorf("%d entries, %d files, row %q\n%s", e, f, r.row(t, "01"), file)
	}
}

// Answers get lost, controllers are replaced and act twice, others push to main: every run is recorded once, every head approved once.
func TestChaosRecordsEveryRunOnce(t *testing.T) {
	status := map[string]string{}
	var nums []string
	for i := 1; i <= 8; i++ {
		nums = append(nums, fmt.Sprintf("%02d", i))
		status[nums[i-1]] = "implemented"
	}
	r := newBoardRig(t, status)
	r.forge.lossy, r.forge.clash = 0.1, 0.1
	r.forge.outside = func() {
		d := filepath.Join(r.dir, fmt.Sprint("out", time.Now().UnixNano()))
		if exec.Command("git", "clone", "-q", r.forge.dir, d).Run() == nil {
			_ = exec.Command("git", "-C", d, "-c", "user.name=o", "-c", "user.email=o@localhost", "commit", "-q", "--allow-empty", "-m", "outside").Run()
			_ = exec.Command("git", "-C", d, "push", "-q", "origin", "main").Run()
		}
	}
	c, stop := r.controller(t)
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, nums, false)
	last, restarts := time.Now(), 0
	calm := last.Add(30 * time.Second)
	for end := time.Now().Add(2 * patience); r.count(t, `SELECT count(*) FROM jobs WHERE state<>'done'`)+r.count(t, `SELECT count(*) FROM records WHERE state<>'settled'`) > 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			r.dump(t)
			t.Fatal("not finished")
		}
		if time.Since(last) > 2*time.Second && time.Now().Before(calm) {
			last, restarts = time.Now(), restarts+1
			old, prev := stop, c
			c, stop = r.controller(t)
			if restarts%2 == 0 {
				zctx, cancel := context.WithTimeout(context.Background(), time.Second)
				var wg sync.WaitGroup
				for zctx.Err() == nil {
					prev.Tick(zctx, &wg)
					sleep(zctx, 50*time.Millisecond)
				}
				cancel()
				wg.Wait()
			}
			old()
		}
	}
	stop()
	for _, n := range nums {
		if e, f := r.entries(t, n); e != 1 || f != 1 || !strings.HasPrefix(r.row(t, n), "verified 20") {
			t.Errorf("brief %s: %d entries, %d files, row %q", n, e, f, r.row(t, n))
		}
	}
	slices.Sort(r.forge.reviews)
	if n := len(slices.Compact(slices.Clone(r.forge.reviews))); n != len(r.forge.reviews) {
		t.Errorf("%d approvals of %d heads", len(r.forge.reviews), n)
	}
	for _, l := range strings.Split(git(t, r.forge.dir, "log", "--format=%ae %s", "main", "--", "docs/streams"), "\n") {
		if !strings.HasPrefix(l, verifierID+" Evidence") && !strings.HasPrefix(l, "t@localhost seed") {
			t.Errorf("docs/streams was changed by %q", l)
		}
	}
	t.Logf("%d restarts, %d evidence batches, %d writes", restarts, r.count(t, `SELECT count(*) FROM effects WHERE kind='evidence_push'`), r.forge.writes)
}

// The stop halts evidence and approvals like every other write, and they count against the hourly cap.
func TestStopAndCapHoldForEvidence(t *testing.T) {
	r := newBoardRig(t, map[string]string{"01": "implemented", "02": "implemented", "04": "implemented"})
	v, w := r.verifier, r.reviewer
	r.verifier, r.reviewer = nil, nil
	c, done := r.controller(t)
	set(t, c, "auto", 10, 100000)
	r.submitBriefs(t, c, []string{"01", "02", "04"}, false)
	eventually(t, "landed", func() bool { return r.count(t, `SELECT count(*) FROM jobs WHERE state='done'`) == 3 })
	if err := r.db.Stop(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	done()
	r.verifier, r.reviewer = v, w
	c, done = r.controller(t)
	defer done()
	quiet := func(why string, extra int) {
		t.Helper()
		before := r.count(t, `SELECT count(*) FROM writes`)
		set(t, c, "auto", 10, before+extra)
		if extra > 0 {
			if err := r.db.Resume(context.Background(), "test"); err != nil {
				t.Fatal(err)
			}
			eventually(t, why, func() bool { return r.count(t, `SELECT count(*) FROM writes`) == before+extra })
		}
		time.Sleep(1500 * time.Millisecond)
		if n := r.count(t, `SELECT count(*) FROM writes`); n != before+extra {
			t.Errorf("%s: %d writes, want %d", why, n-before, extra)
		}
	}
	quiet("stopped", 0)
	if e, f := r.entries(t, "01"); e+f != 0 || len(r.forge.reviews) != 0 {
		t.Error("something was written after the stop")
	}
	quiet("room for two writes", 2)
	set(t, c, "auto", 10, 100000)
	if _, err := r.db.Exec(context.Background(), `UPDATE effects SET not_before=now() WHERE state='wanted'`); err != nil {
		t.Fatal(err)
	}
	eventually(t, "all written", func() bool {
		return r.count(t, `SELECT count(*) FROM records WHERE state<>'settled'`)+r.count(t, `SELECT count(*) FROM effects WHERE state='wanted'`) == 0
	})
	if len(r.forge.reviews) != 3 {
		t.Errorf("%d reviews, want 3", len(r.forge.reviews))
	}
}
