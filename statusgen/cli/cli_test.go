package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

const worker, checker = "11+worker[bot]@users.noreply." + "github.com", "22+checker[bot]@users.noreply." + "github.com"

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
	return r.runIn(nil, args...)
}

func (r repo) runIn(extra []string, args ...string) (code int, out, errs string) {
	r.Helper()
	*r.now = r.now.Add(time.Second)
	var o, e bytes.Buffer
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1", "ASSAY_SERVICE_TARGET=" + os.Getenv("ASSAY_SERVICE_TARGET")}
	env = append(env, extra...)
	if *r.me != "" {
		env = append(env, "GITHUB_ACTOR=eve")
	}
	c := &Call{Ask: r.ask, Version: "v9", Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Env: env, Now: *r.now}
	code = c.Do(append(args, "--root", r.dir))
	return code, o.String(), e.String()
}

// ask is the read verb, asked whose credential it has.
func (r repo) ask(_ context.Context, name string, args ...string) ([]byte, error) {
	id, rest, ok := strings.Cut(*r.me, "+")
	if !ok || name != "deskread" || args[0] != "self" {
		return nil, errors.New("no credential")
	}
	login, _, _ := strings.Cut(rest, "@")
	kind := "User"
	if strings.HasSuffix(login, "[bot]") {
		kind = "Bot"
	}
	return fmt.Appendf(nil, `{"schema":1,"repos":[{"repo":%q,"self":{"login":%q,"id":%s,"type":%q}}]}`, args[2], login, id, kind), nil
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
	repo{T: t, dir: os.Getenv("HOME")}.write(".config/assay/roster.env", "# nobody is trusted\n")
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
		{"verify-gate-close --ref acme:app:alpha:01 --dry-run --offline", No, ""},
		{"verify-gate-close --ref else:app:alpha:01 --dry-run --offline", Unchecked, ""},
		{"brief else:app:alpha:01", Unchecked, ""},
		{"--launch --launch-target alpha/02", Yes, "BLOCKED: 1 of 1"},
		{"--drive-snapshot nothing", Unchecked, ""},
		{"--throughput --since 2029-12-01 --until 2030-01-01 --json", Yes, `"until": "2030-01-01T00:00:00Z"`},
		{"--throughput --since yesterday", Unchecked, ""},
		{"--roadmap --cadence daily", Unchecked, ""},
		{"--roadmap --cadence weekly --dry-run", Yes, "docs/reports/weekly/"},
		{"--gate-telemetry --json", Unchecked, "could-not-check"},
		{"--signoff-digest --json", Yes, `"awaiting_count": 0`},
		{"--graph jsonl", Yes, `"alpha/02"`},
		{"--graph dot", Yes, "digraph assay {"},
		{"--graph dot", Yes, `"alpha" -> "alpha/02" [label="contains"];`},
		{"--graph svg", Unchecked, ""},
		{"export", Yes, `"v":1`},
		{"human-name --login somebody", No, ""},
		{"--consumers --base HEAD", Yes, "summary: 0 corroborated"},
		{"--decision-gate --decision-gate-base HEAD --offline", Yes, "clean"},
		{"rules", Yes, "ref-resolves"},
		{"conform", Yes, "LINT: PASS"},
		{"conform", Yes, "conform: 2 brief files read"},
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
// A stream that is not converted keeps its runs in the brief file.
func TestEvidenceVerdict(t *testing.T) {
	r := newRepo(t)
	text := func(status, said string) string {
		return strings.Replace(brief("01", "status: "+status+"\n"), "brief: alpha/01", "brief: old/01", 1) + "\n## Evidence\nA run.\n\nVERIFY: PASS\n" + said
	}
	for _, c := range []struct {
		status, before, after string
		code                  int
		out                   string
	}{
		{"verified", "", "\nVERIFY: BLOCKED\n", No, `"verified" and the run says VERIFY: BLOCKED`},
		{"done", "", "\nVERIFY: NEEDS-CONTEXT\n", No, "outcome record only"},
		{"verified", "", "\nVERIFY: FAIL\n", Yes, "landable"},
		{"verified", "", "\nVERIFY: PASS\n", Yes, "landable"},
		{"verified", "\nVERIFY: BLOCKED\n", "\nVERIFY: BLOCKED\n\nA note.\n", Yes, "no new verdict"},
		{"verified", "", "\nVERIFY: PASS\n\n~~VERIFY: BLOCKED~~\n", Yes, "landable"},
		{"implemented", "", "\nVERIFY: BLOCKED\n", Yes, "landable"},
	} {
		r.write("docs/streams/old/README.md", "---\nstream: old\ntitle: Old\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Old\n\n## Briefs\n\n| # | Brief | Wave | Status | Verified | Reviewed |\n|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | "+c.status+" | - | - |\n")
		r.write("docs/streams/old/brief-01-one.md", text(c.status, c.before))
		r.write("before", text(c.status, c.before))
		r.write("after", text(c.status, c.after))
		code, out, errs := r.run("evidenceverdict", "--brief-path", "docs/streams/old/brief-01-one.md", "--before", r.dir+"/before", "--after", r.dir+"/after")
		if code != c.code || !strings.Contains(out, c.out) {
			t.Errorf("%s, then %q: exit %d\n%s%s", c.status, c.after, code, out, errs)
		}
	}
	if code, _, _ := r.run("evidenceverdict", "--brief-path", "docs/streams/old/brief-01-one.md", "--after", r.dir+"/gone"); code != Unchecked {
		t.Errorf("a file that is not there: exit %d", code)
	}

	// The table says verified; a failed row, or a held one, still means no.
	// Who wrote the row down is known only from the forge, as is whether a person signed it off all the same.
	r.write("src/old.txt", "done")
	work := r.commit(worker, "old/01: the work (#7)\n\nBrief: old/01")
	for result, want := range map[string]int{"pass": Yes, "fail exit=1": No, "held": No, "": No} {
		for _, status := range []string{"verified", "done"} {
			table := "\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check:ci | `true` | exit 0 |\n" +
				"\n## Evidence\n\n| # | Command | Result | Date | By |\n|---|---|---|---|---|\n| 1 | `true` | " + result + " | 2030-01-01 | checker[bot] |\n\n**VERIFY: PASS**\n"
			r.write("docs/streams/old/README.md", regexp.MustCompile(`\| 1 \| \w+ \|`).ReplaceAllString(r.read("docs/streams/old/README.md"), "| 1 | "+status+" |"))
			r.write("docs/streams/old/brief-01-one.md", regexp.MustCompile(`(?m)^checks:\n.*\n`).ReplaceAllString(strings.Replace(brief("01", "depends: []\n"), "acme:app:alpha:01", "acme:app:old:01", 1), "")+table)
			r.commit(checker, status+" with "+result)
			r.git("update-ref", "refs/remotes/origin/main", "HEAD")
			f := r.merged(work)
			f.PRs[7].Briefs = []fact.ID{"old/01"}
			code, out, errs := r.run("verifyclosure", "--brief", "old/01", "--forge-snapshot", r.snapshot(f))
			if code != want {
				t.Errorf("%s with %s: exit %d, want %d\n%s%s", status, result, code, want, out, errs)
			}
			if code, _, _ := r.run("verifyclosure", "--brief", "old/01"); (status == "done" || result == "pass") && code != Unchecked {
				t.Errorf("%s with %s, without the forge: exit %d", status, result, code)
			}
		}
	}

	// Nobody admits a verifier here, so nothing is run for a record.
	r.git("add", "-A")
	at := r.git("status", "--porcelain")
	code, out, errs := r.run("verifyrun", "old/01", "--sandbox", "none")
	if code != Unchecked || !strings.Contains(errs, "could not check: this repository is not converted yet") || !strings.Contains(errs, "`statusgen migrate records-v1`") || out != "" {
		t.Errorf("verifyrun: exit %d\n%s%s", code, out, errs)
	}
	if now := r.git("status", "--porcelain"); now != at {
		t.Errorf("it left something behind:\n%s", now)
	}
	if code, out, errs := r.run("verifyrun", "old/01", "--sandbox", "none", "--dry-run"); !strings.Contains(out, "VERIFY: ") || strings.Contains(out, "record: ") {
		t.Errorf("a run without a record: exit %d\n%s%s", code, out, errs)
	}
}

// The window of a gate report is a folder of its own, outside any stream.
func TestGateWindow(t *testing.T) {
	at := clock
	r := repo{T: t, dir: t.TempDir(), now: &at, me: new(string)}
	r.write("audit.jsonl", `{"tool":"deskboard","verb":"stalled","result":"ok"}`)
	r.write("gates.json", `[{"class":"deskpost-refusal","auditSourced":true}]`)
	if code, out, errs := r.run("--gate-telemetry"); code != Unchecked || !strings.Contains(out, "holds no line of deskpost") || strings.Contains(out, "fires=") {
		t.Errorf("exit %d\n%s%s", code, out, errs)
	}
}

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
	var both struct {
		Rows      []any             `json:"rows"`
		Known     bool              `json:"claimsKnown"`
		Decisions []json.RawMessage `json:"decisions"`
	}
	code, out, errs = r.run("--forge=false", "queue", "--json", "--role-claims", "--decisions", "--now", "2030-02-01T00:00:00Z")
	if err := json.Unmarshal([]byte(out), &both); err != nil || code != Yes || both.Known || len(both.Rows) != 1 || len(both.Decisions) != len(lines) {
		t.Fatalf("%d, %v: %s%s", code, err, out, errs)
	}
	for i, line := range lines {
		if string(both.Decisions[i]) != line {
			t.Errorf("the queue says %s, decisions says %s", both.Decisions[i], line)
		}
	}
	if _, out, _ = r.run("queue"); strings.Contains(out, "decisions") {
		t.Errorf("nobody asked for them: %s", out)
	}
	if code, _, _ = r.run("eligibility", "--decisions"); code == Yes {
		t.Error("only the queue has them")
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
	for _, text := range []string{"It leaks.", "It leaks twice."} { // the page follows its entries, every time
		r.write("docs/streams/findings/F-a-leaky-pipe.md", "---\nid: F-a-leaky-pipe\ndate: \"2030-01-01\"\ntitle: Leak\naffects: [alpha/01]\nresolved: false\n---\n\n"+text+"\n")
		if code, _, errs := r.run(); code != Yes || !strings.Contains(r.read("docs/streams/FINDINGS.md"), "\n"+text+"\n") {
			t.Errorf("exit %d, the register's page lacks %q: %s", code, text, errs)
		}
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
	a.write(".tool/roles/one.md", "five words are in here\n")
	a.commit(worker, "a role")
	for budget, want := range map[string]int{".tool/roles/one.md:5": Yes, ".tool/roles/one.md:4": No, "docs/spec.md:10,.tool/roles/one.md:4": No, ".tool/roles/two.md:4": No, ".tool/roles:5": No, "spec/none.md:4": No} {
		if code, out, errs := a.run("--lint", "--budget", budget); code != want {
			t.Errorf("--budget %s: exit %d\n%s%s", budget, code, out, errs)
		}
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
	offered := func(args ...string) string { // what the reviewers read: a list, or nothing when it did not look
		_, out, _ := r.run(append([]string{"reconcile", "--json"}, args...)...)
		var got struct{ WouldApply json.RawMessage }
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Errorf("reconcile %v: %v\n%s", args, err, out)
		}
		return string(got.WouldApply)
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
	seen := r.snapshot(r.merged(landed))
	if read, not, wrote := offered("--forge-snapshot", seen), offered("--offline"), offered("--apply", "--forge-snapshot", seen); read != "[]" || not != "" || wrote != "" {
		t.Errorf("nothing to move: %q, not read: %q, applied: %q", read, not, wrote)
	}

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
	sandboxtest.Need(t, runner.Netns{}.Ready)
	for _, c := range []struct {
		who           string
		token         bool
		flip, offline int
	}{{worker, true, No, No}, {checker, true, Yes, Unchecked}, {checker, false, Unchecked, Unchecked}} {
		r := newRepo(t)
		jobRoster(t)
		r.write("docs/streams/alpha/brief-01-one.md", brief("01", "depends: []\nhandoffs:\n  - {consumer: alpha/02, needs: the file, contract: c1}\n"))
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
		if code, out, _ := r.run("verifyrun", "alpha/01", "--check"); code != Unchecked || strings.Contains(out, "c1,") {
			t.Errorf("a run that nobody committed is no pass yet: %d %s", code, out)
		}
		r.commit(c.who, "record the run")
		file := r.snapshot(r.merged(sha + "^"))
		if code, out, _ := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", file); (code == Yes) != (c.flip == Yes) {
			t.Errorf("does the run count: %d, and the flip %d: %s", code, c.flip, out)
		}
		for _, args := range [][]string{{"--eligibility", "--json"}, {"--next-up"}} {
			_, out, _ := r.run(append(args, "--consumer-receipts", "--forge-snapshot", file)...)
			if got := strings.Contains(strings.ReplaceAll(out, " ", ""), `"state":"satisfied","landing_commit":"`+r.git("rev-parse", sha+"^")+`","result":"pass","digest":"cr1-`); got != (c.flip == Yes) {
				t.Errorf("%v as %s: the next brief may start: %v\n%s", args, c.who, got, out)
			}
			if got := strings.Contains(out, `"receiptDigest":"cr1-`); got != (c.flip == Yes && len(args) == 1) {
				t.Errorf("%v as %s: the offer names what let it start: %v", args, c.who, got)
			}
		}
		login := strings.TrimPrefix(c.who[:strings.Index(c.who, "@")], c.who[:3])
		args := []string{"verifyflip", "--brief", "alpha/01", "--sha", sha, "--runner", login, "--forge-snapshot", file}
		if code, _, _ := r.run(append(args[:len(args)-2:len(args)-2], "--offline")...); code != c.offline {
			t.Errorf("%s: without the forge: %d", login, code)
		}
		code, out, errs := r.run(append(args, "--dry-run")...)
		if code != c.flip || r.git("status", "--porcelain") != "" {
			t.Fatalf("%s: the plan: %d, want %d, and nothing written\n%s%s", login, code, c.flip, out, errs)
		}
		for given, want := range map[string]int{sha[:7]: c.flip, sha[:6]: Unchecked, "HEAD": Unchecked, sha + "0": Unchecked} {
			short := slices.Clone(args)
			short[4] = given
			if code, _, _ := r.run(append(short, "--dry-run")...); code != want {
				t.Errorf("--sha %s: %d, want %d", given, code, want)
			}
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

// TestWhoRan: the runner in a record is the account whose credential reads the forge, whatever git's
// settings and the job's variables say, and nobody where there is no credential.
func TestWhoRan(t *testing.T) {
	r := newRepo(t)
	jobRoster(t)
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it")
	for _, c := range []struct {
		me   string
		want fact.Actor
	}{
		{checker, fact.Actor{Login: "checker[bot]", UID: 22, Kind: "app", For: "ada"}},
		{"33+passer[bot]@users.noreply." + "github.com", fact.Actor{Login: "passer[bot]", UID: 33, Kind: "app", For: "ada"}},
		{"33+checker[bot]@users.noreply." + "github.com", fact.Actor{Login: "checker[bot]", UID: 33, Kind: "app", For: "ada"}}, // the name of another account
		{"", fact.Actor{Kind: "unknown"}},
	} {
		got, errs := r.whoRan(c.me, "GITHUB_ACTIONS=true", "GITHUB_ACTOR=checker[bot]", "GIT_AUTHOR_NAME=checker[bot]", "GIT_AUTHOR_EMAIL="+checker)
		if got != c.want || strings.Contains(errs, nobodyRan) != (c.me == "") {
			t.Errorf("as %q: recorded as %+v, want %+v\n%s", c.me, got, c.want, errs)
		}
	}
}

const nobodyRan = "NOTICE: who ran this is unknown, so it does not count as an independent verification"

// whoRan runs the checks of alpha/01 as the account me, and answers whom the record names.
func (r repo) whoRan(me string, env ...string) (by fact.Actor, errs string) {
	r.Helper()
	*r.me = me
	_, _, errs = r.runIn(env, "verifyrun", "alpha/01", "--sandbox", "none")
	names, err := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*run*.json"))
	if err != nil || len(names) != 1 {
		r.Fatalf("as %q: %v %v\n%s", me, names, err, errs)
	}
	raw, err := os.ReadFile(names[0])
	var e fact.Event
	if err == nil {
		err = json.Unmarshal(raw, &e)
	}
	if err == nil {
		err = os.Remove(names[0])
	}
	if err != nil {
		r.Fatal(err)
	}
	return e.By, errs
}

// jobRoster is the roster of a job on the forge: who has which role, and whom the apps work for.
func jobRoster(t *testing.T) {
	for k, v := range map[string]string{
		"GITHUB_ACTIONS":          "true",
		"ASSAY_TRUSTED_BOT_SLUGS": "reviewer=judge:13,verifier=checker:22,worker=worker:11",
		"ASSAY_BLESS_LOGIN":       "ada:20",
		"ASSAY_TRUSTED_LOGINS":    "ada:20",
		"ASSAY_HUMAN_LOGIN_MAP":   "ada:ada",
	} {
		t.Setenv(k, v)
	}
}

// merged is a forge that knows of one pull request, by which the worker brought alpha/01 in as at.
func (r repo) merged(at string) *tree.Forge {
	return &tree.Forge{At: clock, PRs: map[int]*tree.PR{7: {Number: 7, State: "merged", Merge: r.git("rev-parse", at), MergedAt: clock,
		Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "bot"}, Briefs: []fact.ID{"alpha/01"}, BodyRead: true}}}
}

// snapshot writes what the forge says to a file, every commit so far made by it for its author.
func (r repo) snapshot(f *tree.Forge) string {
	r.Helper()
	f.Commits = map[string]*tree.Signed{}
	main := "\n"
	if _, err := exec.Command("git", "-C", r.dir, "rev-parse", "-q", "--verify", "origin/main").Output(); err == nil {
		main += r.git("log", "--format=%H", "origin/main") + "\n"
	}
	for _, l := range strings.Split(r.git("log", "--format=%H %ae"), "\n") {
		sha, mail, _ := strings.Cut(l, " ")
		id, login, _ := strings.Cut(strings.Split(mail, "@")[0], "+")
		uid, _ := strconv.ParseInt(id, 10, 64)
		f.Commits[sha] = &tree.Signed{SHA: sha, Verified: true, Author: fact.Actor{Login: login, UID: uid}, Committer: fact.Actor{UID: 19864447}, Changes: tree.Read[tree.Change]()}
		if !strings.Contains(main, "\n"+sha+"\n") { // on a branch, so on somebody's pull request
			f.Commits[sha].Changes.Add(tree.Change{Number: 900, Opener: f.Commits[sha].Author})
		}
		for _, pr := range f.PRs {
			if _, read := pr.Comments.All(); !read {
				pr.Comments = tree.Read[tree.Comment]()
			}
			if pr.Merge == sha { // the squash of a branch with one commit
				s, part := f.Commits[sha], *f.Commits[sha]
				part.SHA = "part of " + sha
				s.Parts = tree.Read(part)
				s.Changes = tree.Read(tree.Change{Number: pr.Number, Merge: sha, Opener: pr.Author})
				part.Changes = s.Changes
				f.Commits[part.SHA] = &part
			}
		}
	}
	return r.said(f)
}

func (r repo) said(f *tree.Forge) string {
	r.Helper()
	raw, err := forge.Encode("acme/app", f)
	if err != nil {
		r.Fatal(err)
	}
	file := filepath.Join(r.TempDir(), "forge.json")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		r.Fatal(err)
	}
	return file
}

// listsBeforeItCloses: --dry-run names what a person needs to judge each close, and moves nothing.
func (r repo) listsBeforeItCloses(delivery string) {
	r.write("src/02.txt", "more\n")
	r.commit(worker, "polish (alpha/01) (#9)")
	at := r.git("rev-parse", delivery)
	pr := func(n int, state, title string) *tree.PR {
		return &tree.PR{Number: n, Title: title, State: state, Merge: at, HeadSHA: at, MergedAt: clock, BodyRead: true,
			Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "bot"}, Briefs: []fact.ID{"alpha/01"},
			Reviews: tree.Read(tree.Review{Author: fact.Actor{Login: "judge[bot]", UID: 13, Kind: "bot"}, State: "APPROVED", Commit: at, At: clock})}
	}
	file := r.snapshot(&tree.Forge{At: clock,
		PRs:    map[int]*tree.PR{7: pr(7, "merged", "add it"), 12: {Number: 12, Title: "rework alpha/01", State: "open"}},
		Issues: map[int]*tree.Issue{5: {Number: 5, State: "open", Title: "is alpha/01 right?"}, 6: {Number: 6, State: "open", Title: "alpha/011"}}})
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
	r.closesOverOthers(file)
	if code, out, errs := r.run("--auto-flip-model", "--forge-snapshot", file); code != Yes || !strings.Contains(out, "alpha/01 FLIPPED verified→done") {
		r.Errorf("the close: %d\n%s%s", code, out, errs)
	}
}

// closesOverOthers: whoever closes a brief or accepts it stops at a problem of that brief, and only there.
func (r repo) closesOverOthers(file string) {
	const one, two = "docs/streams/alpha/brief-01-one.md", "docs/streams/alpha/brief-02-two.md"
	for _, c := range []struct {
		path string
		code int
	}{{two, Yes}, {one, No}} {
		was := r.read(c.path)
		r.write(c.path, strings.Replace(was, "effort: S", "effort: huge", 1))
		for _, args := range [][]string{{"verifyclosure", "--brief", "alpha/01", "--forge-snapshot", file}, {"close-verify", "--brief", "alpha/01", "--dry-run", "--forge-snapshot", file}} {
			if code, out, errs := r.run(args...); (code == Yes) != (c.code == Yes) {
				r.Errorf("a problem in %s, %v: %d\n%s%s", c.path, args, code, out, errs)
			}
		}
		code, out, errs := r.run("--auto-flip-model", "--check", "--dry-run", "--forge-snapshot", file)
		if ready := strings.Contains(out, "alpha/01 READY"); ready != (c.code == Yes) || ready == strings.Contains(out, "alpha/01 REFUSED (stays verified)") || (code == Yes) != ready {
			r.Errorf("a problem in %s, the flip: %d\n%s%s", c.path, code, out, errs)
		}
		r.write(c.path, was)
	}
	const key = "ASSAY_TRUSTED_BOT_SLUGS"
	was := os.Getenv(key)
	r.Setenv(key, "nobody can read this")
	if code, out, _ := r.run("--auto-flip-model", "--check", "--dry-run", "--forge-snapshot", file); code == Yes || strings.Contains(out, "alpha/01 READY") {
		r.Errorf("without a roster that reads: %d\n%s", code, out)
	}
	r.Setenv(key, was)
}

// A folder is touched by any file under it, so the report says by which, and how many there are.
func TestAFolderSaysWhatChangedInIt(t *testing.T) {
	x := &tree.Tree{Paths: map[string]tree.PathKind{}}
	add := func(kind tree.PathKind, names ...string) {
		for _, n := range names {
			x.Paths[n] = kind
		}
	}
	add(tree.Dir, "web")
	add(tree.File, "web/a", "web/b", "web/c", "web/d", "web/e", "web/f", "web/g", "webs/a")
	for changed, want := range map[string]string{
		"web/b web/a webs/a":                        "the change touches web (2 changed: web/a, web/b)",
		"web/e web/d web/c web/b web/a":             "the change touches web (5 changed: web/a, web/b, web/c, web/d, web/e)",
		"web/g web/f web/e web/d web/c web/b web/a": "the change touches web (7 changed: web/a, web/b, web/c, web/d, web/e, +2 more)",
	} {
		x.Changed = strings.Fields(changed)
		if result, why := fixedHere(x, []string{"web"}, ""); result != corroborated || why != want {
			t.Errorf("%s: %s %q, want %q", changed, result, why, want)
		}
	}
	if _, why := fixedHere(x, []string{"web/a"}, ""); why != "the change touches web/a" {
		t.Errorf("a file says more than its name: %q", why)
	}
}

func TestConsumers(t *testing.T) {
	r := newRepo(t)
	r.write("web/a.go", "1")
	r.write("web/b.go", "1")
	r.write("web/old.go", "1")
	r.write("old/z.go", "1")
	for _, f := range []string{"x/a.go", "x/old/k.go", "x/web/b.go", "y/b.go", "y/still.go", "own.txt"} {
		r.write("lib/one/"+f, "1")
	}
	r.write("docs/streams/alpha/brief-02-two.md", brief("02", "depends: [alpha/01]\n"))
	r.commit(worker, "before")
	base := r.git("rev-parse", "HEAD")
	const yes, no, open = "1 corroborated, 0 disproved, 0 unchecked", "0 corroborated, 1 disproved, 0 unchecked", "0 corroborated, 0 disproved, 1 unchecked"
	for line, want := range map[string]string{
		"src/new.txt: fixed-here":                          yes,
		"src: Fixed-here (all of it)":                      open,
		"src/:Fixed-here (all of it)":                      yes,
		"**src/new.txt** (the reader): fixed-here":         yes,
		"web/a.go, src/new.txt: fixed-here":                yes,
		"web/{a.go,old.go}: fixed-here":                    yes,
		"web/old.go: fixed-here":                           yes, // taken away
		"web/b.go: fixed-here":                             no,
		"web/gone.go: fixed-here":                          no,
		"src/ghost/: fixed-here":                           no,
		"src/new.txt, src/ghost.txt: fixed-here":           no,
		"web/{a,ghost}.go: fixed-here":                     no,
		"web/ghost*.go: fixed-here":                        no,
		"web/*.go: fixed-here":                             no, // one of two
		"web/a.go, old.go and more: fixed-here":            yes,
		"web/a.go, b.go: fixed-here":                       no,
		"web/a.go, ghost.go: fixed-here":                   no,
		"web/a.go (with b.go, ghost.go): fixed-here":       yes,
		"lib/one/x/a.go, y/b.go, own.txt: fixed-here":      yes, // each from a folder of the path before it
		"lib/one/x/, y/: fixed-here":                       yes,
		"lib/one/x/a.go, y/still.go: fixed-here":           no,
		"lib/one/x/a.go, y/ghost.go: fixed-here":           no,
		"lib/one/x/a.go, web/b.go: fixed-here":             no,  // the one at the top comes first
		"lib/one/x/a.go, old/: fixed-here":                 yes, // that one too when the change removes it
		"web/(group)/a.go: fixed-here":                     no,  // another file than web/a.go
		"src/*: fixed-here":                                yes,
		"[other] web/gone.go: fixed-here":                  open,
		"~" + "/web/gone.go: fixed-here":                   open,
		"../other/web/gone.go: fixed-here":                 open,
		"the board: fixed-here":                            open,
		"web/a.go: fixed-hereabouts":                       no,
		"web/a.go":                                         no,
		"web/b.go: follow-up alpha/02":                     yes,
		"web/b.go: follow-up alpha/77":                     no,
		"web/b.go: follow-up alpha/02-two":                 yes,
		"web/b.go: follow-up alpha/77-two":                 no,
		"web/a.go: follow-up alpha/01-one":                 yes,
		"web/b.go: follow-up later":                        open,
		"web/b.go: follow-up alpha/02, follow-up alpha/77": "1 corroborated, 1 disproved, 0 unchecked",
		"web/a.go: follow-up alpha/01":                     yes, // its own work, and here it is
		"web/b.go: follow-up alpha/01":                     open,
		"web/gone.go: follow-up alpha/01":                  open,
		"web/b.go: out-of-scope (it reads the old value)":  open,
		"web/gone.go: out-of-scope (it reads nothing)":     open,
		"web/a.go: out-of-scope (it reads the old value)":  no,
		"web: out-of-scope (it reads the old value)":       open,
	} {
		r.git("reset", "-q", "--hard", base)
		text := brief("01", "depends: []\nconsumers:\n  - \""+line+"\"\n")
		r.write("docs/streams/alpha/brief-01-one.md", text)
		written := r.commit(worker, "write it down")
		r.write("web/a.go", "2")
		r.write("src/new.txt", "x")
		for _, f := range []string{"x/a.go", "x/web/b.go", "y/b.go", "own.txt"} {
			r.write("lib/one/"+f, "2")
		}
		r.git("rm", "-q", "web/old.go", "old/z.go")
		landed := r.commit(worker, "change")
		code := Yes
		if !strings.Contains(want, "0 disproved") {
			code = No
		}
		if got, out, errs := r.run("--consumers", "--base", base); got != code || !strings.Contains(out, "summary: "+want) {
			t.Errorf("%s: exit %d, want %q\n%s%s", line, got, want, out, errs)
		}
		if want == open {
			code = Unchecked
		}
		if got, out, errs := r.run("--consumers", "--brief", "alpha/01", "--base", written, "--delivery", landed); got != code || !strings.Contains(out, "summary: "+want) {
			t.Errorf("%s, as a delivery: exit %d, want %q\n%s%s", line, got, want, out, errs)
		}
		if got, out, _ := r.run("--consumers", "--base", landed); got == No {
			t.Errorf("%s: a change that did not write it is blamed: %s", line, out)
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
		trend weekly daily autonomy gate-telemetry roadmap cadence alarms standing-age-days flood-threshold version module-cache build-cache`) {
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

// A person is never asked when the list is short because the forge could not be read.
func TestTheCardListNeedsTheReadItAskedFor(t *testing.T) {
	r := newRepo(t)
	for want, missing := range map[int]map[string]string{Yes: {"issues": tree.NotAsked, "cards": tree.NotAsked}, Unchecked: {"cards": "HTTP 502"}} {
		raw, err := forge.Encode("acme/app", &tree.Forge{At: clock, Missing: missing})
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "forge.json")
		if err := os.WriteFile(file, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		for _, ci := range []string{"", "true"} { // with nothing open the forge is asked for no card
			if code, out := r.under([]string{"GITHUB_ACTIONS=" + ci}, "--verify-issues", "--forge-snapshot", file); code != want || strings.HasPrefix(out, "[]") != (want == Yes) {
				t.Errorf("%v, GITHUB_ACTIONS=%q: exit %d, %q", missing, ci, code, out)
			}
		}
	}
	for ci, want := range map[string]int{"": Yes, "true": Unchecked} { // the job of the last release never asked, and opened the cards as itself
		if code, out := r.under([]string{"GITHUB_ACTIONS=" + ci}, "--verify-issues"); code != want || strings.HasPrefix(out, "[]") != (want == Yes) {
			t.Errorf("GITHUB_ACTIONS=%q: exit %d, %q", ci, code, out)
		}
	}
}
