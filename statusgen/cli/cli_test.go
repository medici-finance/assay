package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// noreply is the forge's commit address of the account with this id and login.
func noreply(id int, login string) string {
	return fmt.Sprintf("%d+%s@users.noreply.github.com", id, login)
}

var worker, checker = noreply(11, "worker[bot]"), noreply(22, "checker[bot]")

// repo is a small converted repository with a history.
type repo struct {
	*testing.T
	dir string
	now *time.Time
	me  *string // the account the forge says our token belongs to; empty = we have none
}

func (r repo) write(name, text string) {
	r.Helper()
	p := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.Fatal(err)
	}
}

func (r repo) read(name string) string {
	b, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		r.Fatal(err)
	}
	return string(b)
}

func (r repo) git(args ...string) string {
	r.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) identity(who string) {
	name, _, _ := strings.Cut(who, "@")
	*r.me = who
	r.git("config", "user.email", who)
	r.git("config", "user.name", name[strings.Index(name, "+")+1:])
}

// commit is one commit by the given identity.
func (r repo) commit(who, message string) string {
	r.Helper()
	r.identity(who)
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

var clock = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

// run is one command line; the clock moves on with each.
func (r repo) run(args ...string) (code int, out, errs string) {
	r.Helper()
	*r.now = r.now.Add(time.Second)
	var o, e bytes.Buffer
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1"}
	if *r.me != "" {
		env = append(env, "GH_TOKEN=x", "GITHUB_ACTOR=eve")
	}
	c := &Call{Web: r, Version: "v9", Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Env: env, Now: *r.now}
	code = c.Do(append(args, "--root", r.dir))
	return code, o.String(), e.String()
}

// RoundTrip is the forge, asked who we are.
func (r repo) RoundTrip(req *http.Request) (*http.Response, error) {
	id, rest, _ := strings.Cut(*r.me, "+")
	login, _, _ := strings.Cut(rest, "@")
	body := fmt.Sprintf(`{"data":{"viewer":{"login":%q,"databaseId":%s}}}`, login, id)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func brief(num, extra string) string {
	return `---
schema: brief-v2
brief: acme:app:alpha:` + num + `
title: Part ` + num + `
authored: 2029-12-01
wave: ` + strings.TrimPrefix(num, "0") + `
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
  - {id: c1, class: ci, run: "test -f src/` + num + `.txt", expect: [{kind: exit, value: "0"}]}
` + extra + `---
# Part ` + num + `
`
}

func newRepo(t *testing.T) repo {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GITHUB_ACTIONS", "")
	now := clock
	r := repo{t, t.TempDir(), &now, new(string)}
	r.git("init", "-q", "-b", "main")
	r.git("config", "remote.origin.url", "https://github.com/acme/app.git")
	r.git("config", "url."+r.dir+".insteadOf", "https://github.com/acme/app.git")
	r.write("docs/spec.md", "# Spec\n")
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n")
	r.write("docs/streams/alpha/README.md", `---
stream: alpha
title: Alpha
serves: app
status: active
priority: P1
repo: acme/app
board: generated
---
# Alpha

<!-- statusgen:briefs:begin -->
<!-- statusgen:briefs:end -->
`)
	r.write("docs/streams/alpha/brief-01-one.md", brief("01", "depends: []\n"))
	r.write("docs/streams/alpha/brief-02-two.md", brief("02", "depends: [alpha/01]\n"))
	r.write("docs/streams/alpha/records/.keep", "")
	r.write("STATUS.md", "old\n")
	if err := os.Remove(filepath.Join(r.dir, "docs/streams/alpha/records/.keep")); err != nil {
		r.Fatal(err)
	}
	r.write("docs/streams/alpha/records/01/import.jsonl", "")
	r.commit(worker, "start")
	return r
}

func TestAnswers(t *testing.T) {
	r := newRepo(t)
	for _, c := range []struct {
		args string
		code int
		out  string // what the output must contain
	}{
		{"--version", Yes, "v9"},
		{"version --json", Yes, `"reader-capabilities-v1"`},
		{"help", Yes, "--decision-gate"},
		{"lint --help", Yes, "--budget"},
		{"--gate-scores", Yes, "[]"},
		{"--next-up --role-claims", Yes, `"claimsKnown":false`},
		{"--next-up --span 1", Yes, `"span":1`},
		{"--eligibility --json", Yes, `"id":"alpha/02","verdict":"held"`},
		{"--eligibility", Yes, "alpha/02  held  held by alpha/01"},
		{"brief alpha/01 --json", Yes, `"file": "docs/streams/alpha/brief-01-one.md"`},
		{"brief alpha/09", Unchecked, ""},
		{"brief alpha/01 --json --check-verified --check-attribution", No, ""},
		{"verifyclosure --brief alpha/01", No, "NOT accepted"},
		{"verifyclosure --brief alpha/09", Unchecked, ""},
		{"evidenceverdict --brief-path docs/streams/alpha/brief-01-one.md --verdict BLOCKED", Yes, "landable"},
		{"evidenceverdict --brief-path docs/streams/alpha/brief-09.md --verdict PASS", Unchecked, ""},
		{"evidenceverdict", Unchecked, ""},
		{"verifyflip --brief alpha/01 --sha abcdef0 --runner x", No, ""},
		{"verify-gate-close --ref alpha/01 --dry-run --offline", No, ""},
		{"--launch --launch-target alpha/02", Yes, "BLOCKED: 1 of 1"},
		{"--drive-snapshot nothing", Unchecked, ""},
		{"--throughput --since 2029-12-01 --until 2030-01-01 --json", Yes, `"until": "2030-01-01T00:00:00Z"`},
		{"--throughput --since yesterday", Unchecked, ""},
		{"--roadmap --cadence daily", Unchecked, ""},
		{"--roadmap --cadence weekly --dry-run", Yes, "docs/reports/weekly/"},
		{"--gate-telemetry --json", Unchecked, "could-not-check"},
		{"--signoff-digest --json", Yes, `"awaiting_count": 0`},
		{"--graph jsonl", Yes, `"alpha/02"`},
		{"export", Yes, `"v":1`},
		{"human-name --login somebody", Unchecked, ""}, // no roster
		{"--consumers --base HEAD", Yes, "summary: 0 corroborated"},
		{"--decision-gate --decision-gate-base HEAD --offline", Yes, "clean"},
		{"rules", Yes, "ref-resolves"},
		{"conform", Yes, "LINT: PASS"},
		{"lint no-such-rule", Unchecked, ""},

		{"frobnicate", Unchecked, ""},
		{"--frobnicate", Unchecked, ""},
		{"--lint extra words", Unchecked, ""},
		{"rules --sha abc", Unchecked, ""},
		{"--gate-scores --sha abc", Yes, "[]"}, // the older spelling lets a stray flag pass
		{"--changed list.txt --lint", Unchecked, ""},
		{"newbrief --stream alpha --offline", Unchecked, ""}, // the four questions have no answer
		{"shardcheck", Unchecked, ""},
		{"shardcheck --brief alpha/01", Yes, "none-declared"},
		{"shardcheck --shard a=docs/spec.md --shard b=docs/spec.md", No, "COLLISION"},
		{"mergecheck --base HEAD", Yes, "VERDICT: checked-clean"},
		{"mergecheck --base no-such-ref", Unchecked, ""},
		{"preview-stamps --base-ref HEAD", Yes, "0 claim(s)"},
		{"withdrawal-audit --prs no-such-file", Unchecked, ""},
		{"milestone-report --milestone alpha:m-01", Unchecked, ""},
		{"init --forge nowhere", Unchecked, ""},
		{"--decision-issues", Yes, "[]"},
		{"--verify-issues", Yes, "[]"},
		{"--scan-issues", Unchecked, ""}, // no roster
		{"--scan-issues --judgments x", Unchecked, ""},
		{"transcribe-verdict", Unchecked, ""},
		{"enforcement-status", Yes, "| `ref-resolves` |"},
		{"lint --check ref-resolves", Yes, ""},
		{"migrate brief-v1-to-v2", Unchecked, ""},
		{"migrate gitlab-anchors --dry-run", Yes, ""},
	} {
		code, out, errs := r.run(strings.Fields(c.args)...)
		if code != c.code || !strings.Contains(out, c.out) {
			t.Errorf("%s: %d, want %d with %q\n%s%s", c.args, code, c.code, c.out, out, errs)
		}
		if code == Unchecked && errs == "" && out == "" {
			t.Errorf("%s: could not check and did not say why", c.args)
		}
	}
	if r.git("status", "--porcelain") != "" {
		t.Error("a question changed the repository")
	}
}

// TestNothingIsWritten: a command that cannot run leaves the board alone.
func TestDecisions(t *testing.T) {
	r := newRepo(t)
	code, out, errs := r.run("--forge=false", "decisions", "--now", "2030-02-01T00:00:00Z")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != Yes || len(lines) != 2 {
		t.Fatalf("%d, %d lines: %s", code, len(lines), errs)
	}
	for i, want := range []struct {
		id, verdict string
		offered     bool
	}{{"alpha/01", "eligible", true}, {"alpha/02", "held", false}} {
		var d decision
		if err := json.Unmarshal([]byte(lines[i]), &d); err != nil {
			t.Fatal(err)
		}
		if string(d.ID) != want.id || d.Eligibility.Verdict != want.verdict || d.Offered != want.offered || d.NextUp > 0 != want.offered {
			t.Errorf("%+v, want %+v", d, want)
		}
	}
	if code, _, _ := r.run("decisions", "--now", "yesterday"); code != Unchecked {
		t.Error("a time that does not read was accepted")
	}
}

func TestNothingIsWritten(t *testing.T) {
	r := newRepo(t)
	for _, c := range [][]string{{"frobnicate"}, {"--frobnicate"}, {"--main-health", "green"}, {"--check"}, {"board", "--dry-run"}} {
		if code, _, _ := r.run(c...); code == Yes {
			t.Errorf("%v answered yes", c)
		}
		if got := r.read("STATUS.md"); got != "old\n" {
			t.Errorf("%v wrote the board", c)
		}
	}
}

func TestBoard(t *testing.T) {
	r := newRepo(t)
	if code, _, errs := r.run("--write-and-record", "--acceptance-forge=false", "--consumer-receipts"); code != Yes {
		t.Fatalf("exit %d: %s", code, errs)
	}
	text := r.read("STATUS.md")
	for _, want := range []string{"## Next up", "Part 01"} {
		if !strings.Contains(text, want) {
			t.Errorf("the board has no %q", want)
		}
	}
	if code, _, _ := r.run("--check"); code != Yes {
		t.Error("the board just written is out of date")
	}
	r.write("docs/streams/alpha/brief-03-three.md", "no frontmatter\n")
	r.write("STATUS.md", "old\n")
	if code, _, errs := r.run(); code != No || !strings.Contains(errs, "PROBLEM: ") || r.read("STATUS.md") != "old\n" {
		t.Errorf("a broken brief: exit %d, board %q", code, r.read("STATUS.md"))
	}
	if code, out, _ := r.run("--lint", "--json"); code != No || !json.Valid([]byte(out)) {
		t.Errorf("lint: exit %d, %s", code, out)
	}
	if code, out, _ := r.run("--lint"); code != No || !strings.HasPrefix(out, "LINT: FAIL ") {
		t.Errorf("lint: exit %d, %s", code, out)
	}
}

func TestLintRoots(t *testing.T) {
	a, b := newRepo(t), newRepo(t)
	if code, out, errs := a.run("--lint", "--acceptance-forge=false", "--budget", "docs/spec.md:10"); code != Yes || out != "LINT: PASS\n" {
		t.Errorf("exit %d %q\n%s", code, out, errs)
	}
	if code, _, _ := a.run("--lint", "--budget", "docs/spec.md:1"); code != No {
		t.Errorf("over the word budget: exit %d", code)
	}
	if code, _, errs := a.run("--lint", "--root", b.dir); code != No || !strings.Contains(errs, "[root-overlap]") {
		t.Errorf("two roots with one stream: exit %d\n%s", code, errs)
	}
	if code, _, _ := a.run("--gate-scores", "--root", b.dir); code != Unchecked {
		t.Errorf("one answer for two roots: exit %d", code)
	}
	if code, _, _ := a.run("--lint", "--root", t.TempDir()); code == Yes {
		t.Error("a root without a board passed")
	}
}

// TestLife takes one brief from delivery to verified through the commands the jobs run.
func TestLife(t *testing.T) {
	r := newRepo(t)
	r.write("src/01.txt", "done\n")
	landed := r.commit(worker, "add it (#7)\n\nBrief: alpha/01")

	r.run("regen", "--readmes")
	if code, out, errs := r.run("reconcile", "--backfill", "--json"); code != Yes || !strings.Contains(out, `"wouldApply"`) || !regexp.MustCompile(`"rowBefore": ".*todo.*"\s*,\s*"rowAfter": ".*implemented`).MatchString(out) || strings.Contains(out, `"applied"`) {
		t.Fatalf("reconcile without --apply: %d %s%s", code, out, errs)
	}
	code, out, errs := r.run("reconcile", "--apply", "--json")
	var got struct {
		Applied []struct{ ID, From, To string }
	}
	if err := json.Unmarshal([]byte(out), &got); code != Yes || err != nil || len(got.Applied) != 1 || got.Applied[0].To != "implemented" {
		t.Fatalf("reconcile: %d %v %s%s", code, err, out, errs)
	}
	if !strings.Contains(r.read("docs/streams/alpha/README.md"), "| implemented |") {
		t.Error("the stream's table was not written again")
	}
	r.commit(worker, "record the delivery")

	code, out, errs = r.run("verifyrun", "--brief", "docs/streams/alpha/brief-01-one.md", "--sandbox", "none")
	if code != Unchecked || !strings.Contains(out, "VERIFY: ") {
		t.Fatalf("a lane with a network must not pass a check of class ci: %d %s%s", code, out, errs)
	}
	for _, by := range []string{"--runner", "--actor"} {
		if code, out, _ := r.run("verifyrun", "alpha/01", "--sandbox", "none", by, "checker[bot]"); code != Unchecked || out != "" {
			t.Errorf("%s says who ran it: %d %s", by, code, out)
		}
	}
	if code, _, _ := r.run("verifyrun", "alpha/01", "--check"); code == Yes {
		t.Error("--check passed a brief without a passing run")
	}
	if _, out, _ := r.run("--gate-scores"); !strings.Contains(out, `"brief":"alpha/01"`) {
		t.Errorf("a delivered brief does not wait: %s", out)
	}
	if code, _, _ := r.run("--consumers", "--brief", "alpha/01", "--delivery", landed); code != Unchecked {
		t.Errorf("a delivery that proves nothing: exit %d", code)
	}
	if code, out, _ := r.run("--auto-flip-model", "--check", "--offline"); strings.Contains(out, "FLIPPED") {
		t.Errorf("flipped without a passing run: %d %s", code, out)
	}
}

// TestVerified: a run by somebody else moves the brief, a run by its author does not.
func TestVerified(t *testing.T) {
	if err := (runner.Netns{}).Ready(context.Background()); err != nil {
		t.Skip("no sandbox here:", err)
	}
	for _, c := range []struct {
		who   string
		token bool
		flip  int
	}{{worker, true, No}, {checker, true, Yes}, {checker, false, Unchecked}} {
		r := newRepo(t)
		r.write("src/01.txt", "done\n")
		r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
		r.run("reconcile", "--apply")
		sha := r.commit(worker, "record the delivery")

		r.identity(c.who)
		if !c.token {
			*r.me = ""
		}
		if code, out, errs := r.run("verifyrun", "alpha/01"); code != Yes {
			t.Fatalf("the run: %d %s%s", code, out, errs)
		}
		if code, _, _ := r.run("verifyrun", "alpha/01", "--check"); code != Yes {
			t.Error("the run is not on record")
		}
		r.commit(c.who, "record the run")
		login := strings.TrimPrefix(c.who[:strings.Index(c.who, "@")], c.who[:3])
		args := []string{"verifyflip", "--brief", "alpha/01", "--sha", sha, "--runner", login}
		code, out, errs := r.run(append(args, "--dry-run")...)
		if code != c.flip || r.git("status", "--porcelain") != "" {
			t.Fatalf("%s: the plan: %d, want %d, and nothing written\n%s%s", login, code, c.flip, out, errs)
		}
		if code, out, errs = r.run(args...); code != c.flip {
			t.Fatalf("%s: the flip: %d, want %d\n%s%s", login, code, c.flip, out, errs)
		}
		if got := strings.Contains(r.read("docs/streams/alpha/README.md"), "| verified |"); got != (c.flip == Yes) {
			t.Errorf("%s: the table says verified: %v", login, got)
		}
		if c.flip == Yes {
			r.commit(c.who, "verified")
			r.listsBeforeItCloses(sha + "^")
		}
	}
}

// listsBeforeItCloses: --dry-run names what a person needs to judge each close, and moves nothing.
func (r repo) listsBeforeItCloses(delivery string) {
	r.Setenv("GITHUB_ACTIONS", "true")
	r.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "reviewer=judge:13,verifier=checker:22,worker=worker:11")
	r.write("src/02.txt", "more\n")
	r.commit(worker, "polish (alpha/01) (#9)")
	at := r.git("rev-parse", delivery)
	pr := func(n int, state, title string) *tree.PR {
		return &tree.PR{Number: n, Title: title, State: state, Merge: at, HeadSHA: at, MergedAt: clock, BodyRead: true,
			Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "bot"}, Briefs: []fact.ID{"alpha/01"},
			Reviews: []tree.Review{{Author: fact.Actor{Login: "judge[bot]", UID: 13, Kind: "bot"}, State: "APPROVED", Commit: at, At: clock}}}
	}
	raw, err := forge.Encode("acme/app", &tree.Forge{At: clock,
		PRs:    map[int]*tree.PR{7: pr(7, "merged", "add it"), 12: {Number: 12, Title: "rework alpha/01", State: "open"}},
		Issues: map[int]*tree.Issue{5: {Number: 5, State: "open", Title: "is alpha/01 right?"}, 6: {Number: 6, State: "open", Title: "alpha/011"}}})
	if err != nil {
		r.Fatal(err)
	}
	file := filepath.Join(r.TempDir(), "forge.json")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		r.Fatal(err)
	}
	code, out, errs := r.run("--auto-flip-model", "--dry-run", "--forge-snapshot", file)
	if code != Yes || r.git("status", "--porcelain") != "" || strings.Contains(out, "FLIPPED") {
		r.Errorf("the list: %d, it must change nothing\n%s%s", code, out, errs)
	}
	for _, want := range []string{"alpha/01 READY verified→done", "#7", "1 of 1", "judge[bot]", "#9", "NOT shown", "issue #5", "pull request #12"} {
		if !strings.Contains(out, want) {
			r.Errorf("the list lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "#6") {
		r.Errorf("another brief's issue is listed:\n%s", out)
	}
	if code, out, errs := r.run("--auto-flip-model", "--forge-snapshot", file); code != Yes || !strings.Contains(out, "alpha/01 FLIPPED verified→done") {
		r.Errorf("the close: %d\n%s%s", code, out, errs)
	}
}

func TestConsumers(t *testing.T) {
	r := newRepo(t)
	base := r.git("rev-parse", "HEAD")
	add := func(lines ...string) int {
		text := "consumers:\n"
		for _, l := range lines {
			text += "  - \"" + l + "\"\n"
		}
		r.write("docs/streams/alpha/brief-01-one.md", brief("01", "depends: []\n"+text))
		r.write("src/new.txt", strings.Join(lines, ""))
		r.commit(worker, "change")
		code, out, errs := r.run("--consumers", "--base", base)
		t.Logf("%s%s", out, errs)
		return code
	}
	for _, c := range []struct {
		line string
		code int
	}{
		{"src/new.txt: fixed-here", Yes},
		{"src: Fixed-here (all of it)", Yes},
		{"docs/spec.md: fixed-here", No},
		{"elsewhere/x.go: fixed-here", Yes}, // another repository; a reviewer looks
		{"docs/spec.md: follow-up alpha/02", Yes},
		{"docs/spec.md: follow-up alpha/77", No},
		{"docs/spec.md: out-of-scope", Yes},
	} {
		if code := add(c.line); code != c.code {
			t.Errorf("%s: exit %d, want %d", c.line, code, c.code)
		}
	}
}

func TestWatchdog(t *testing.T) {
	r := newRepo(t)
	at := func(d time.Duration) (int, string) {
		cmd := exec.Command("git", "commit", "-q", "--amend", "-C", "HEAD", "--allow-empty")
		cmd.Dir, cmd.Env = r.dir, append(os.Environ(), "GIT_COMMITTER_DATE="+clock.Add(-d).Format(time.RFC3339))
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		code, out, _ := r.run("--watchdog")
		return code, out
	}
	if code, out := at(47 * time.Hour); code != Yes || out != "" {
		t.Errorf("a fresh board: %d %s", code, out)
	}
	code, out := at(49 * time.Hour)
	var issues []struct {
		Title, Body, Marker string
		Labels              []string
	}
	if err := json.Unmarshal([]byte(out), &issues); err != nil || code != No || len(issues) != 1 || !strings.HasPrefix(issues[0].Body, issues[0].Marker) || issues[0].Labels[0] != "board-freeze" {
		t.Errorf("a frozen board: %d %v %s", code, err, out)
	}
	if err := os.Remove(filepath.Join(r.dir, "STATUS.md")); err != nil {
		r.Fatal(err)
	}
	r.git("rm", "-q", "--cached", "STATUS.md")
	r.git("commit", "-q", "--amend", "-m", "none")
	if code, _ := at(0); code != Unchecked {
		t.Errorf("no board: %d", code)
	}
}

// TestCallersFlags: a flag some script passes today must keep parsing. A renamed one breaks it.
func TestCallersFlags(t *testing.T) {
	c := &Call{Err: os.Stderr}
	table := commands()
	fs := c.flags(table)
	for _, name := range strings.Fields(`root lint check forge acceptance-forge dry-run json since until allow-empty-root budget base
		brief delivery pr gate-scores next-up span role-claims eligibility consumer-receipts consumers graph launch launch-target
		drive-snapshot intake-handoffs intake-exits cynefin verify-issues existing-markers watchdog scan-issues judgments scan-target
		transcribe-scan transcribe-verdict pubkey close-verify auto-flip-model corroborate ruling-record ruling-brief decision-gate
		decision-gate-base diff-base write-and-record record signoff-digest bottleneck intake-debt net-flow throughput leadtime by-size
		flow-efficiency first-pass-yield review-rework decision-latency assayscore dora dora-json dora-limit dora-timing verif-backlog
		trend weekly daily autonomy gate-telemetry roadmap cadence alarms standing-age-days flood-threshold version`) {
		if fs.Lookup(name) == nil {
			t.Errorf("--%s is not known", name)
		}
	}
	var names []string
	for _, x := range table {
		if slices.Contains(names, x.Name) {
			t.Errorf("two commands are called %s", x.Name)
		}
		names = append(names, x.Name)
		for _, f := range strings.Fields(x.Takes) {
			if fs.Lookup(f) == nil {
				t.Errorf("%s takes --%s, which does not exist", x.Name, f)
			}
		}
	}
	for _, name := range strings.Fields(`verifyrun verifyclosure evidenceverdict verifyflip brief reconcile regen verify-gate-close
		human-name migrate init newbrief conform mergecheck shardcheck withdrawal-audit preview-stamps enforcement-status
		milestone-report receipt rowread lint context acceptance-route lifecycle-preflight version`) {
		if !slices.Contains(names, name) {
			t.Errorf("there is no command %s", name)
		}
	}
}
