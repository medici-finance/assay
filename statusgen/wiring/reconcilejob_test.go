package wiring

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/gitquiet/goquiet"

	"github.com/medici-finance/assay/statusgen/tree"
)

// The scheduled reconcile tick — the reconcile job's own clone, compute and
// publish `run:` texts, read from the staged workflow — exercised end to end
// against a throwaway bare origin, with stub `statusgen` and `gh` on PATH —
// hermetic: no network, no token, no real repo.

const jobReadmeMain = "# s\n\n| # | Brief | Status |\n|---|---|---|\n| 01 | one | todo |\n| 02 | two | todo |\n"

// Sentinels the rig substitutes for the workflow's token expressions, so a test
// can tell which step held which credential.
const (
	readTokenSentinel  = "READ-TOKEN-SENTINEL"
	writeTokenSentinel = "WRITE-TOKEN-SENTINEL"
)

// stubStatusgen records its arguments, one invocation per line, in
// $STUB_LOG/statusgen.log. It flips row $STUB_FLIP (if set) from todo to
// implemented in the fixture README on `reconcile` and writes the record beside
// it, or with $STUB_HOLD reports one held row and writes nothing; prints the
// --apply report and exits
// $STUB_RECONCILE_RC. `regen` writes to the file named by $STUB_STRAY (the
// stray path a test plants — appending when the file already exists, so a
// tracked path shows as a modified file) and is otherwise a no-op; the lint
// exits $STUB_LINT_RC. With $STUB_CHECK_WRITE set, every invocation fails if
// its environment holds the write token.
const stubStatusgen = `#!/usr/bin/env bash
set -eu
echo "$*" >> "$STUB_LOG/statusgen.log"
if [ -n "${STUB_CHECK_WRITE:-}" ]; then
  case "$(env)" in *WRITE-TOKEN-SENTINEL*) echo "statusgen ran holding the write token" >&2; exit 97 ;; esac
fi
f=docs/streams/s/README.md
case "${1:-}" in
  reconcile)
    if [ "${STUB_RECONCILE_RC:-0}" != 0 ]; then echo "reconcile --apply: could-not-check — HTTP 401" >&2; exit "$STUB_RECONCILE_RC"; fi
    if [ -n "${STUB_HOLD:-}" ]; then
      held='{"id":"s/'"$STUB_HOLD"'","verdict":{"result":"fail","reasons":[{"code":"design","detail":"no design [skip ci]","owner":"author","result":"fail"}]}}'
    fi
    if [ -n "${STUB_FLIP:-}" ]; then
      mkdir -p "docs/streams/s/records/${STUB_FLIP}"
      echo "{}" > "docs/streams/s/records/${STUB_FLIP}/$(git rev-parse --short HEAD)-delivery-abcd.json"
      sed "s/^| ${STUB_FLIP} | \(.*\) | todo |\$/| ${STUB_FLIP} | \1 | implemented |/" "$f" > "$f.tmp" && mv "$f.tmp" "$f"
      applied='{"id":"s/'"$STUB_FLIP"'","from":"todo","to":"implemented","witness":"#7 @ abc1234"}'
    fi
    echo '{"applied":['"${applied:-}"'],"held":['"${held:-}"']}' ;;
  regen)
    if [ -n "${STUB_STRAY:-}" ]; then mkdir -p "$(dirname "$STUB_STRAY")"; echo stray >> "$STUB_STRAY"; fi ;;
  *) git rev-parse HEAD > "$STUB_LOG/linted.log"; exit "${STUB_LINT_RC:-0}" ;;
esac
`

// stubGh logs every call. The converted reconcile job opens no pull request
// and runs no gh at all, so the tests assert this log stays EMPTY: the stub is
// on PATH precisely so a resurrected gh call leaves a trace and fails them.
const stubGh = `#!/usr/bin/env bash
echo "$*" >> "$STUB_LOG/gh.log"
[ "${GH_TOKEN:-}" = WRITE-TOKEN-SENTINEL ] && echo "token=write" >> "$STUB_LOG/gh.log"
case "$1" in
  api)
    case " $* " in *" --method PATCH "*) exit 0 ;; esac
    [ -z "${STUB_PULLS:-}" ] || printf '%s\n' "$STUB_PULLS" ;;
  pr)
    case "$2" in
      create) echo "https://example.invalid/pr/1" ;;
    esac ;;
esac
`

type jobRig struct {
	t         *testing.T
	dir       string
	forge     string // GITHUB_SERVER_URL's directory: origin is <forge>/o/r.git
	origin    string
	seed      string
	bin       string
	workspace string // the job's default working directory (GITHUB_WORKSPACE)
	userCfg   string // the runner user's git configuration
	env       []string
	ticks     int
	lastTemp  string // the last tick's RUNNER_TEMP
	// Hooks a test uses to move the forge between steps, as a concurrent
	// writer would.
	beforeCompute func()
	beforePublish func()
	// When set, the tick skips the compute step and hands this value to the
	// publish step as the compute step's `commit` output.
	forceCommit string
}

func requireJobTools(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the reconcile job runs on a Linux runner; its shell is not exercised on Windows")
	}
	for _, tool := range []string{"bash", "git", "sed"} {
		requireTool(t, tool)
	}
}

// requireTool skips a test whose tool is missing on a developer machine, but
// fails it under CI: on a runner a skip would read as a pass of a test that
// never ran.
func requireTool(t *testing.T, tool string) {
	t.Helper()
	if _, err := exec.LookPath(tool); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s not on PATH: under CI this test must run, not skip", tool)
		}
		t.Skipf("%s not on PATH", tool)
	}
}

// scrubbedEnv is the caller's environment minus any credential, runner, git or ASSAY_
// variable a step could act on: the rig supplies each step's env itself.
func scrubbedEnv() []string {
	drop := map[string]bool{
		"GH_TOKEN": true, "GITHUB_TOKEN": true, "GH_ENTERPRISE_TOKEN": true,
		"GITHUB_ENTERPRISE_TOKEN": true, "GITHUB_OUTPUT": true, "GITHUB_ENV": true,
		"GITHUB_PATH": true, "COMMIT": true, "GH_CONFIG_DIR": true,
		"GITHUB_SERVER_URL": true, "RUNNER_TEMP": true, "GIT_CEILING_DIRECTORIES": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_TEMPLATE_DIR": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); !drop[k] && !strings.HasPrefix(k, "GIT_CONFIG") && !strings.HasPrefix(k, "ASSAY_") {
			env = append(env, kv)
		}
	}
	return env
}

func newJobRig(t *testing.T) *jobRig {
	t.Helper()
	requireJobTools(t)
	r := &jobRig{t: t, dir: t.TempDir()}
	r.forge = filepath.Join(r.dir, "forge")
	r.origin = filepath.Join(r.forge, "o", "r.git")
	r.seed = filepath.Join(r.dir, "seed")
	r.bin = filepath.Join(r.dir, "bin")
	r.workspace = filepath.Join(r.dir, "workspace")
	for _, d := range []string{r.bin, r.workspace} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(r.bin, "gh"), []byte(stubGh), 0o755); err != nil {
		t.Fatal(err)
	}
	r.userCfg = filepath.Join(r.dir, "gitconfig")
	if err := os.WriteFile(r.userCfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r.env = append(scrubbedEnv(),
		"PATH="+r.bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		// The runner user's git configuration: what a job inherits unless it
		// replaces it. The residue test plants hooks and rewrites here.
		"GIT_CONFIG_GLOBAL="+r.userCfg, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=job", "GIT_AUTHOR_EMAIL=job@example.invalid",
		"GIT_COMMITTER_NAME=job", "GIT_COMMITTER_EMAIL=job@example.invalid",
		"GITHUB_REPOSITORY=o/r", "GITHUB_SERVER_URL=file://"+r.forge,
		"STUB_LOG="+r.dir, "TMPDIR="+r.dir,
	)
	r.git("", "init", "-q", "--bare", "-b", "main", r.origin)
	r.git("", "init", "-q", "-b", "main", r.seed)
	r.write(r.seed, jobReadmeMain)
	if err := os.Mkdir(filepath.Join(r.seed, "statusgen"), 0o755); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(r.seed, "statusgen", "landing.sh"), landingScript(t))
	r.git(r.seed, "add", "-A")
	r.git(r.seed, "commit", "-q", "-m", "seed")
	r.git(r.seed, "remote", "add", "origin", r.origin)
	r.git(r.seed, "push", "-q", "origin", "main")
	return r
}

// landingScript is what both jobs source. A test without it would fail for the wrong reason.
func landingScript(t *testing.T) string {
	t.Helper()
	text := getFile(t, "landing.sh")
	if !strings.Contains(text, "landing_judge() {") {
		t.Fatal("landing.sh was not found")
	}
	return text
}

func (r *jobRig) git(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *jobRig) write(repo, readme string) {
	r.t.Helper()
	p := filepath.Join(repo, "docs", "streams", "s", "README.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(readme), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// commitOnMain lands a commit on origin/main from the seed clone.
func (r *jobRig) commitOnMain(readme, msg string) {
	r.t.Helper()
	r.git(r.seed, "pull", "-q", "--ff-only", "origin", "main")
	r.write(r.seed, readme)
	r.git(r.seed, "commit", "-q", "-am", msg)
	r.git(r.seed, "push", "-q", "origin", "main")
}

// reconcileJobWorkflow is the staged workflow whose reconcile job is under
// test. RECONCILEJOB_WORKFLOW points the tests at another copy of it — a
// mutant, in TestReconcileJobMutantsFail.
const reconcileJobWorkflow = "../ci/staged-workflows/assay-statusgen.yml"

func reconcileWorkflowPath() string {
	if p := os.Getenv("RECONCILEJOB_WORKFLOW"); p != "" {
		return p
	}
	return reconcileJobWorkflow
}

// The steps the tick runs; the tests fail if any is renamed away.
const (
	cloneStepName        = "Clone main into a fresh job-local directory"
	reconcileJobStepName = "Record what landed and regenerate the stream README tables"
	publishStepName      = "Push the reconcile commit to main"
	appTokenExpr         = "${{ steps.app-token.outputs.token }}"
	commitGateExpr       = "${{ steps.compute.outputs.commit != '' }}"
	runnerTempExpr       = "${{ runner.temp }}"
)

// rosterEnv is the trust roster the reconcile step forwards to statusgen (the
// fold's provenance read resolves verifier identities from it, #3082): each
// key's workflow expression, and the fixture value the rig substitutes — the
// values the fixture roster (rosterfixture_test.go) already uses.
var rosterEnv = map[string]struct{ expr, fixture string }{
	"ASSAY_TRUSTED_BOT_SLUGS": {"${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}", "verifier=assay-verifier-app:300000005"},
	"ASSAY_HUMAN_LOGIN_MAP":   {"${{ vars.ASSAY_HUMAN_LOGIN_MAP }}", "alex:ada"},
	"ASSAY_HOME_REPO":         {"${{ vars.ASSAY_HOME_REPO || github.repository }}", "medici-finance/assay"},
}

type wfStep struct {
	ID               string            `yaml:"id"`
	Name             string            `yaml:"name"`
	If               string            `yaml:"if"`
	Uses             string            `yaml:"uses"`
	With             map[string]any    `yaml:"with"`
	Env              map[string]string `yaml:"env"`
	WorkingDirectory string            `yaml:"working-directory"`
	Run              string            `yaml:"run"`
}

type wfJob struct {
	Name        string            `yaml:"name"`
	If          string            `yaml:"if"`
	Needs       any               `yaml:"needs"`
	Permissions any               `yaml:"permissions"`
	Env         map[string]string `yaml:"env"`
	Outputs     map[string]string `yaml:"outputs"`
	Steps       []wfStep          `yaml:"steps"`
}

type workflow struct {
	Permissions any               `yaml:"permissions"`
	On          map[string]any    `yaml:"on"`
	Concurrency map[string]any    `yaml:"concurrency"`
	Env         map[string]string `yaml:"env"`
	Jobs        map[string]wfJob  `yaml:"jobs"`
}

func parseWorkflow(t *testing.T, raw []byte, name string) workflow {
	t.Helper()
	var wf workflow
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatalf("parsing %s: %v", name, err)
	}
	return wf
}

func stagedWorkflow(t *testing.T) workflow {
	t.Helper()
	p := reconcileWorkflowPath()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return parseWorkflow(t, raw, p)
}

// reconcileStep returns the reconcile job's step of that name, exactly as the
// runner would execute it.
func reconcileStep(t *testing.T, name string) wfStep {
	t.Helper()
	for _, st := range stagedWorkflow(t).Jobs["reconcile"].Steps {
		if st.Name == name {
			if strings.TrimSpace(st.Run) == "" {
				t.Fatalf("%s: step %q has no run: text", reconcileWorkflowPath(), name)
			}
			return st
		}
	}
	t.Fatalf("%s: jobs.reconcile has no step named %q", reconcileWorkflowPath(), name)
	return wfStep{}
}

// stepEnv resolves a step's `env:` map the way the runner would, with the
// rig's sentinels for the token expressions and the compute step's outputs.
// An expression the rig does not know fails the test rather than pass blank.
func stepEnv(t *testing.T, st wfStep, outputs map[string]string) []string {
	t.Helper()
	known := map[string]string{
		"${{ github.token }}":                 readTokenSentinel,
		appTokenExpr:                          writeTokenSentinel,
		"${{ steps.compute.outputs.commit }}": outputs["commit"],
		// The model-autoflip step's stuck-candidate switch: unset by default,
		// which is how the rig runs it (exit 2 warns, never fails).
		"${{ vars.ASSAY_AUTOFLIP_STUCK_FAILS }}": "",
		"${{ vars.ASSAY_AUTOFLIP_CLOSES }}":      "true",
	}
	for _, r := range rosterEnv {
		known[r.expr] = r.fixture
	}
	var env []string
	for k, v := range st.Env {
		if strings.Contains(v, "${{") {
			sub, ok := known[strings.TrimSpace(v)]
			if !ok {
				t.Fatalf("step %q env %s: the rig cannot resolve %q", st.Name, k, v)
			}
			v = sub
		}
		env = append(env, k+"="+v)
	}
	sort.Strings(env)
	return env
}

// scriptFile writes a step's run text to a file outside every repository.
func scriptFile(t *testing.T, run string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "step.sh")
	if err := os.WriteFile(p, []byte(run), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func (r *jobRig) runStep(dir, script string, env []string) (int, string) {
	r.t.Helper()
	cmd := exec.Command("bash", script)
	cmd.Dir = dir
	cmd.Env = append(append([]string{}, r.env...), env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	return code, string(out)
}

// readOutputs parses a GITHUB_OUTPUT (or GITHUB_ENV) file of key=value lines.
func readOutputs(t *testing.T, path string) map[string]string {
	t.Helper()
	m := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			m[k] = v
		}
	}
	return m
}

// tick runs one job tick as the runner would: a fresh RUNNER_TEMP holding the
// statusgen binary (the stub); the clone step; the compute step; then — only
// when compute set its `commit` output, as the publish step's `if:` says — the
// publish step. Each step runs in its `working-directory:` (the workspace when
// it names none), with what earlier steps wrote to GITHUB_ENV, its own `env:`,
// and the test's extra env. Returns the exit code and combined output.
func (r *jobRig) tick(extra ...string) (int, string) {
	r.t.Helper()
	r.ticks++
	temp := filepath.Join(r.dir, fmt.Sprintf("runner-temp-%d", r.ticks))
	if err := os.MkdirAll(temp, 0o755); err != nil {
		r.t.Fatal(err)
	}
	r.lastTemp = temp
	putBuilt(r.t, temp, "statusgen", stubStatusgen)
	ghEnv := filepath.Join(r.dir, fmt.Sprintf("github-env-%d", r.ticks))
	ghOut := filepath.Join(r.dir, fmt.Sprintf("github-output-%d", r.ticks))
	for _, f := range []string{ghEnv, ghOut} {
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	run := func(name string, outputs map[string]string) (int, string) {
		st := reconcileStep(r.t, name)
		dir := r.workspace
		if wd := st.WorkingDirectory; wd != "" {
			dir = strings.ReplaceAll(wd, runnerTempExpr, temp)
			if strings.Contains(dir, "${{") {
				r.t.Fatalf("step %q working-directory: the rig cannot resolve %q", name, wd)
			}
		}
		env := []string{"RUNNER_TEMP=" + temp, "GITHUB_ENV=" + ghEnv, "GITHUB_OUTPUT=" + ghOut}
		for k, v := range readOutputs(r.t, ghEnv) {
			env = append(env, k+"="+v)
		}
		env = append(append(env, stepEnv(r.t, st, outputs)...), extra...)
		return r.runStep(dir, scriptFile(r.t, st.Run), env)
	}
	code, out := run(cloneStepName, nil)
	if code != 0 {
		return code, out
	}
	outputs := map[string]string{"commit": r.forceCommit}
	if r.forceCommit == "" {
		if r.beforeCompute != nil {
			r.beforeCompute()
		}
		var o string
		code, o = run(reconcileJobStepName, nil)
		out += o
		outputs = readOutputs(r.t, ghOut)
		if code != 0 || outputs["commit"] == "" {
			return code, out
		}
	}
	if r.beforePublish != nil {
		r.beforePublish()
	}
	code, o := run(publishStepName, outputs)
	return code, out + o
}

func (r *jobRig) remoteRef(ref string) string {
	r.t.Helper()
	cmd := exec.Command("git", "rev-parse", "--verify", "-q", ref)
	cmd.Dir = r.origin
	cmd.Env = r.env
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func (r *jobRig) remoteFile(ref string) string {
	return r.git(r.origin, "show", ref+":docs/streams/s/README.md")
}

func (r *jobRig) ghLog() string {
	b, _ := os.ReadFile(filepath.Join(r.dir, "gh.log"))
	return string(b)
}

func (r *jobRig) statusgenLog() []string {
	b, _ := os.ReadFile(filepath.Join(r.dir, "statusgen.log"))
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// TestReconcileJobLandsOnMain: a witnessed flip is committed as ONE commit
// parented on the main the tick fetched and pushed to main as a fast-forward.
// No branch is carried, no pull request is opened, and the job runs no gh at
// all. The landing commit carries no [skip-status-regen] marker (loop guard: a
// Status-cell move must regenerate STATUS.md) and names each flip's witness.
func TestReconcileJobLandsOnMain(t *testing.T) {
	r := newJobRig(t)
	before := r.remoteRef("refs/heads/main")
	code, out := r.tick("STUB_FLIP=01")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := r.remoteFile("refs/heads/main"); !strings.Contains(got, "| 01 | one | implemented |") {
		t.Fatalf("flip not landed on main:\n%s", got)
	}
	if got := r.git(r.origin, "diff", "--name-status", before, "refs/heads/main"); !strings.Contains(got, "A\tdocs/streams/s/records/01/") {
		t.Fatalf("the record did not land with the table:\n%s", got)
	}
	tip := r.remoteRef("refs/heads/main")
	// Fast-forward (never forced): the old main is an ancestor of the landing.
	r.git(r.origin, "merge-base", "--is-ancestor", before, tip)
	parents := r.git(r.origin, "rev-list", "--parents", "-n", "1", tip)
	if want := tip + " " + before; parents != want {
		t.Fatalf("the landing must be ONE commit parented on the fetched main:\n%s", parents)
	}
	if heads := r.git(r.origin, "for-each-ref", "--format=%(refname)", "refs/heads"); heads != "refs/heads/main" {
		t.Fatalf("no branch may be carried; refs after the tick:\n%s", heads)
	}
	msg := r.git(r.origin, "log", "-1", "--format=%B", tip)
	if !strings.Contains(msg, "[#7 @ abc1234]") {
		t.Fatalf("the commit must name each flip's witness:\n%s", msg)
	}
	if strings.Contains(msg, "[skip-status-regen]") {
		t.Fatalf("the landing commit must carry no [skip-status-regen] marker:\n%s", msg)
	}
	if log := r.ghLog(); log != "" {
		t.Fatalf("the job runs no gh at all; gh log:\n%s", log)
	}
}

// TestReconcileJobStatusgenArgs is review B6's trailer-only half at the job
// level: the step runs the reconcile WITHOUT --backfill, then the README
// re-render, then the full lint of the commit against the main it is parented on —
// exactly these invocations, in this order.
// regression: #3493
func TestReconcileJobStatusgenArgs(t *testing.T) {
	r := newJobRig(t)
	before := r.remoteRef("refs/heads/main")
	if code, out := r.tick("STUB_FLIP=01"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	want := []string{"reconcile --apply --signed --root . --repo o/r --json --ci-workflow-token", "regen --readmes --root .", "--root . --lint --base " + before + " --landing --json --forge --ci-workflow-token"}
	if got := r.statusgenLog(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("statusgen invocations:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// TestReconcileJobSurvivesConflictingMainChange is review B3: a routine change
// on main touching the same README lines the tick flipped used to make the
// tick's `git merge` conflict and exit 1, every hour, until a human cleared the
// branch. The tick recomputes on main's tree and lands the result as a
// fast-forward of the new main, so there is nothing to conflict.
func TestReconcileJobSurvivesConflictingMainChange(t *testing.T) {
	r := newJobRig(t)
	if code, out := r.tick("STUB_FLIP=01"); code != 0 {
		t.Fatalf("first tick exit %d:\n%s", code, out)
	}
	oldTip := r.remoteRef("refs/heads/main")
	// Main renames brief 01 on the very line the tick flipped.
	r.commitOnMain(strings.Replace(jobReadmeMain, "| 01 | one | todo |", "| 01 | one, renamed | todo |", 1), "docs: rename brief 01")

	code, out := r.tick("STUB_FLIP=01")
	if code != 0 {
		t.Fatalf("a routine main change wedged the tick (exit %d):\n%s", code, out)
	}
	newTip := r.remoteRef("refs/heads/main")
	if newTip == oldTip {
		t.Fatal("main was not updated")
	}
	if got := r.remoteFile("refs/heads/main"); !strings.Contains(got, "| 01 | one, renamed | implemented |") {
		t.Fatalf("main must carry main's change AND the flip:\n%s", got)
	}
	// Fast-forward (never forced): the earlier landing is an ancestor.
	r.git(r.origin, "merge-base", "--is-ancestor", oldTip, newTip)
}

// TestReconcileJobComputesOnFetchedMain pins the compute step's detached
// checkout of the main it just fetched: main moves after the clone step, and
// the landed tree is still computed — and parented — on the main the compute
// step fetched.
func TestReconcileJobComputesOnFetchedMain(t *testing.T) {
	r := newJobRig(t)
	var moved string
	r.beforeCompute = func() {
		r.commitOnMain(strings.Replace(jobReadmeMain, "| 01 | one | todo |", "| 01 | one, renamed | todo |", 1), "docs: rename brief 01")
		moved = r.remoteRef("refs/heads/main")
	}
	if code, out := r.tick("STUB_FLIP=01"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if got := r.remoteFile("refs/heads/main"); !strings.Contains(got, "| 01 | one, renamed | implemented |") {
		t.Fatalf("the tree must be computed on the fetched main, not the clone's checkout:\n%s", got)
	}
	tip := r.remoteRef("refs/heads/main")
	parents := r.git(r.origin, "rev-list", "--parents", "-n", "1", tip)
	if want := tip + " " + moved; parents != want {
		t.Fatalf("the landing must be parented on the fetched main, not the clone's checkout:\n%s", parents)
	}
}

// TestReconcileJobNeverForces is review B6's "never forced": a writer that
// lands on main between this tick's compute and publish steps wins; the tick's
// push is rejected (the push is a fast-forward only), the tick fails, and the
// other writer's commit stays.
func TestReconcileJobNeverForces(t *testing.T) {
	r := newJobRig(t)
	var racer string
	r.beforePublish = func() {
		other := filepath.Join(r.dir, "racer")
		r.git("", "clone", "-q", r.origin, other)
		r.write(other, strings.Replace(jobReadmeMain, "| 02 | two | todo |", "| 02 | two | implemented |", 1))
		r.git(other, "commit", "-q", "-am", "docs: hand edit of the table")
		r.git(other, "push", "-q", "origin", "main")
		racer = r.git(other, "rev-parse", "HEAD")
	}
	code, out := r.tick("STUB_FLIP=01")
	if code == 0 {
		t.Fatalf("a push that lost the race must fail the tick:\n%s", out)
	}
	if got := r.remoteRef("refs/heads/main"); got != racer {
		t.Fatalf("the other writer's commit was overwritten: main at %s, racer %s\n%s", got, racer, out)
	}
	if log := r.ghLog(); log != "" {
		t.Fatalf("the job runs no gh at all; gh log:\n%s", log)
	}
}

// stubGitFail passes every git call to the real git except the one read named
// by STUB_GIT_FAIL, which fails as a damaged object store would: the
// stray-path check's status read (status).
const stubGitFail = `#!/usr/bin/env bash
case "${STUB_GIT_FAIL:-}" in
  status) if [ "$1" = status ]; then echo "fatal: stub: bad object" >&2; exit 128; fi ;;
esac
exec REALGIT "$@"
`

// TestReconcileJobBrokenReadFails: a git read that fails while the result is
// checked for stray paths fails the tick. It never reads as "nothing stray",
// which would let the tick carry on past what it never checked.
func TestReconcileJobBrokenReadFails(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	t.Run("status", func(t *testing.T) {
		r := newJobRig(t)
		if err := os.WriteFile(filepath.Join(r.bin, "git"), []byte(strings.Replace(stubGitFail, "REALGIT", realGit, 1)), 0o755); err != nil {
			t.Fatal(err)
		}
		code, out := r.tick("STUB_FLIP=01", "STUB_GIT_FAIL=status")
		if code == 0 {
			t.Fatalf("a failed git status read must fail the tick:\n%s", out)
		}
		if !strings.Contains(out, "stub: bad object") {
			t.Fatalf("the tick failed, but not on the git status read:\n%s", out)
		}
	})
}

// TestReconcileJobBuildIgnoresGoWork: with the job's env, Go reads no go.work
// left in a directory above the build directory (the runner's work directory
// holds RUNNER_TEMP and outlives a job). The control, without the job's env,
// shows the planted file would otherwise be read.
func TestReconcileJobBuildIgnoresGoWork(t *testing.T) {
	requireTool(t, "go")
	job := stagedWorkflow(t).Jobs["reconcile"]
	root := t.TempDir()
	work := filepath.Join(root, "_work")
	build := filepath.Join(work, "_temp", "board-src", "statusgen")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "go.mod"), []byte("module example.invalid/statusgen\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "go.work"), []byte("go 1.21\n\nuse ./_temp/board-src/statusgen\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var base []string
	for _, kv := range scrubbedEnv() {
		if !strings.HasPrefix(kv, "GO") {
			base = append(base, kv)
		}
	}
	base = append(base, "HOME="+t.TempDir(), "GOENV=off", "GOTOOLCHAIN=local", "GOFLAGS=")
	goWork := func(env []string) string {
		cmd := exec.Command("go", "env", "GOWORK")
		cmd.Dir = build
		cmd.Env = env
		out, err := goquiet.Cmd(cmd).CombinedOutput()
		if err != nil {
			t.Fatalf("go env GOWORK: %v\n%s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if got := goWork(base); filepath.Base(got) != "go.work" {
		t.Fatalf("control: without GOWORK set, go must find the planted go.work, got %q", got)
	}
	jobEnv := append([]string(nil), base...)
	for k, v := range job.Env {
		jobEnv = append(jobEnv, k+"="+v)
	}
	if got := goWork(jobEnv); got != "off" {
		t.Fatalf("with the reconcile job's env, the build reads a go.work left above RUNNER_TEMP: %q", got)
	}
}

// TestReconcileJobRefusesStrayPath: only a stream's own README and new record
// files may change. A statusgen run that writes any other path fails the tick,
// naming it, and nothing is pushed. The boundary is probed
// with a MODIFIED TRACKED file — an untracked file is stray under any pattern,
// so it proves nothing about this one: a file under docs/streams/ that is not
// that stream's README (a brief file beside it, a README one directory further
// down), a record that was there already, and a path outside docs/streams/ are
// each refused.
func TestReconcileJobRefusesStrayPath(t *testing.T) {
	cases := []struct {
		file  string
		track bool
	}{
		{"NOTES.md", false},
		{"docs/streams/s/NOTES.md", true},
		{"docs/streams/s/sub/README.md", true},
		{"docs/streams/s/records/02/a.json", true},
		{"docs/streams/s/records/02/a.txt", false},
		{"docs/streams/s/records/a.json", false},
		{"docs/streams/s/records/import.jsonl", true},
		{"docs/streams/t/README.md", false},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			r := newJobRig(t)
			if c.track {
				// The stray target as a tracked file on main, so the run's
				// write shows as a modified path, not a new one.
				p := filepath.Join(r.seed, filepath.FromSlash(c.file))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("seed\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				r.git(r.seed, "add", "-A")
				r.git(r.seed, "commit", "-q", "-m", "seed the stray target")
				r.git(r.seed, "push", "-q", "origin", "main")
			}
			before := r.remoteRef("refs/heads/main")
			code, out := r.tick("STUB_FLIP=01", "STUB_STRAY="+c.file)
			if code == 0 {
				t.Fatalf("a run that changed %s must fail the tick:\n%s", c.file, out)
			}
			if !strings.Contains(out, "changed paths other than records and stream READMEs") || !strings.Contains(out, c.file) {
				t.Fatalf("the refusal must name the stray path:\n%s", out)
			}
			if r.remoteRef("refs/heads/main") != before {
				t.Fatal("a run that changed other paths was pushed")
			}
			if log := r.ghLog(); log != "" {
				t.Fatalf("the job runs no gh at all; gh log:\n%s", log)
			}
		})
	}
}

// TestReconcileJobCouldNotCheckFails is review A1 at the job level: a reconcile
// that could not read the PRs fails the tick and pushes nothing.
func TestReconcileJobCouldNotCheckFails(t *testing.T) {
	r := newJobRig(t)
	before := r.remoteRef("refs/heads/main")
	code, out := r.tick("STUB_FLIP=01", "STUB_RECONCILE_RC=3")
	if code == 0 {
		t.Fatalf("a could-not-check reconcile must fail the tick:\n%s", out)
	}
	if r.remoteRef("refs/heads/main") != before {
		t.Fatal("nothing may be pushed on a could-not-check")
	}
}

// TestReconcileJobRejectsBadCommitOutput pins the publish step's check of the
// compute step's output: a value that is not an object name is refused before
// git sees it.
func TestReconcileJobRejectsBadCommitOutput(t *testing.T) {
	r := newJobRig(t)
	r.forceCommit = "zz"
	code, out := r.tick()
	if code == 0 || !strings.Contains(out, "is not an object name") {
		t.Fatalf("a commit output that is not an object name must be refused by the step's own check (exit %d):\n%s", code, out)
	}
}

// TestReconcileJobNoChangeNoPush: nothing changed state — main does not move.
func TestReconcileJobNoChangeNoPush(t *testing.T) {
	r := newJobRig(t)
	before := r.remoteRef("refs/heads/main")
	code, out := r.tick()
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if r.remoteRef("refs/heads/main") != before || r.ghLog() != "" {
		t.Fatalf("a no-change tick must push nothing and run no gh; gh log:\n%s", r.ghLog())
	}
}

// TestReconcileJobLintFailureFails: the lint step is never bypassed — a tree
// the lint rejects is not committed.
func TestReconcileJobLintFailureFails(t *testing.T) {
	r := newJobRig(t)
	before := r.remoteRef("refs/heads/main")
	code, out := r.tick("STUB_FLIP=01", "STUB_LINT_RC=1")
	if code == 0 {
		t.Fatalf("a lint failure must fail the tick:\n%s", out)
	}
	if r.remoteRef("refs/heads/main") != before {
		t.Fatal("a tree the lint rejected was pushed")
	}
}

// TestReconcileJobLintsTheCommit: the lint reads the commit that will be pushed, not the main it
// was made on.
func TestReconcileJobLintsTheCommit(t *testing.T) {
	r := newJobRig(t)
	before := r.remoteRef("refs/heads/main")
	if code, out := r.tick("STUB_FLIP=01"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	b, err := os.ReadFile(filepath.Join(r.dir, "linted.log"))
	if got := strings.TrimSpace(string(b)); err != nil || got == before || got != r.remoteRef("refs/heads/main") {
		t.Fatalf("linted %q, pushed %s (%v)", got, r.remoteRef("refs/heads/main"), err)
	}
}

// TestReconcileJobShowsHeldRows is review SEC-2372-4's first half: on a tick
// where every witnessed row is held, the report went only to a temp file and
// the log said only that nothing changed. The report now reaches the log — and
// rides the landing commit message on a tick that also flips a row.
func TestReconcileJobShowsHeldRows(t *testing.T) {
	t.Run("held-only tick", func(t *testing.T) {
		r := newJobRig(t)
		before := r.remoteRef("refs/heads/main")
		code, out := r.tick("STUB_HOLD=01")
		if code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		if !strings.Contains(out, "held 1 brief(s): s/01") || !strings.Contains(out, "no design") {
			t.Fatalf("a held row and its reason must reach the job log:\n%s", out)
		}
		if r.remoteRef("refs/heads/main") != before || r.ghLog() != "" {
			t.Fatalf("a held-only tick lands nothing and runs no gh; gh log:\n%s", r.ghLog())
		}
	})
	t.Run("held rows ride the landing commit message", func(t *testing.T) {
		r := newJobRig(t)
		if code, out := r.tick("STUB_FLIP=01", "STUB_HOLD=02"); code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		msg := r.git(r.origin, "log", "-1", "--format=%B", "refs/heads/main")
		if !strings.Contains(msg, "held 1 brief(s): s/02") || strings.Contains(msg, "[skip ci]") {
			t.Fatalf("the landing commit must name the held briefs, and say no word of theirs:\n%s", msg)
		}
	})
}

// TestReconcileJobTokenScope is review SEC-2372-2's credential half, run: no
// statusgen invocation holds the write token. The publish step is the write
// token's only holder; TestReconcileJobStepWiring pins that from the YAML.
func TestReconcileJobTokenScope(t *testing.T) {
	r := newJobRig(t)
	code, out := r.tick("STUB_FLIP=01", "STUB_CHECK_WRITE=1")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

// TestReconcileJobIgnoresRunnerResidue is review SEC-2372-2's second round:
// git state an earlier job could leave on a reused runner — a repository in the
// workspace with hooks and a push address, and the runner user's own git
// configuration with a hooks path and URL rewrites — takes no effect on the
// tick. No hook runs, the push reaches the real origin and not the decoy, and
// no gh runs at all.
func TestReconcileJobIgnoresRunnerResidue(t *testing.T) {
	r := newJobRig(t)
	marker := filepath.Join(r.dir, "hook-ran")
	hook := "#!/usr/bin/env bash\necho \"$0 ${GH_TOKEN:-}\" >> " + marker + "\n"
	writeHooks := func(dir string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, h := range []string{"pre-push", "post-checkout", "reference-transaction", "pre-commit", "post-commit", "post-merge"} {
			if err := os.WriteFile(filepath.Join(dir, h), []byte(hook), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	decoyForge := filepath.Join(r.dir, "decoy")
	decoy := filepath.Join(decoyForge, "o", "r.git")
	r.git("", "init", "-q", "--bare", "-b", "main", decoy)
	forgeURL := "file://" + r.forge + "/"
	decoyURL := "file://" + decoyForge + "/"

	// The workspace repository an earlier job left behind.
	r.git("", "clone", "-q", r.origin, r.workspace)
	writeHooks(filepath.Join(r.workspace, ".git", "hooks"))
	r.git(r.workspace, "config", "remote.origin.pushurl", decoyURL+"o/r.git")
	r.git(r.workspace, "config", "url."+decoyURL+".pushInsteadOf", forgeURL)

	// The runner user's git configuration. Planted after the rig's own setup,
	// which reads it too.
	userHooks := filepath.Join(r.dir, "user-hooks")
	writeHooks(userHooks)
	r.git("", "config", "--file", r.userCfg, "core.hooksPath", userHooks)
	r.git("", "config", "--file", r.userCfg, "url."+decoyURL+".pushInsteadOf", forgeURL)
	r.git("", "config", "--file", r.userCfg, "remote.origin.pushurl", decoyURL+"o/r.git")

	before := r.remoteRef("refs/heads/main")
	code, out := r.tick("STUB_FLIP=01")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if b, err := os.ReadFile(marker); err == nil {
		t.Fatalf("a hook left by an earlier job ran during the tick:\n%s", b)
	}
	if got := r.remoteRef("refs/heads/main"); got == before {
		t.Fatalf("the push did not reach the real origin:\n%s", out)
	}
	cmd := exec.Command("git", "rev-parse", "--verify", "-q", "refs/heads/main")
	cmd.Dir = decoy
	cmd.Env = r.env
	if o, _ := cmd.Output(); len(strings.TrimSpace(string(o))) != 0 {
		t.Fatal("the push was sent to the decoy a planted push address names")
	}
	if log := r.ghLog(); log != "" {
		t.Fatalf("the job runs no gh at all; gh log:\n%s", log)
	}
}

// TestReconcileJobInstallVerifies runs the job's download step (Go; the job
// installs no gh) from the YAML with stub curl, sha256sum and tar: a tarball
// whose digest is not the pin is refused and never extracted; the pinned
// digest is extracted. The isolation guard reads the same gate as text; this
// pins what it does.
func TestReconcileJobInstallVerifies(t *testing.T) {
	requireJobTools(t)
	wf := stagedWorkflow(t)
	for _, c := range []struct{ step, pin string }{
		{"Install Go (job-local toolchain and caches, checksum-verified)", wf.Env["GO_LINUX_AMD64_SHA256"]},
	} {
		st := reconcileStep(t, c.step)
		pin := c.pin
		for _, sum := range []string{strings.Repeat("0", 64), pin} {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			temp := filepath.Join(dir, "temp")
			for _, d := range []string{bin, temp} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			stubs := map[string]string{
				"curl":      "#!/usr/bin/env bash\nwhile [ $# -gt 0 ]; do if [ \"$1\" = -o ]; then echo tarball > \"$2\"; fi; shift; done\n",
				"sha256sum": "#!/usr/bin/env bash\necho \"$STUB_SUM  $1\"\n",
				"tar":       "#!/usr/bin/env bash\necho \"$*\" >> \"$STUB_LOG/tar.log\"\n",
			}
			for name, body := range stubs {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", scriptFile(t, st.Run))
			cmd.Dir = dir
			cmd.Env = append(scrubbedEnv(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"RUNNER_TEMP="+temp, "GITHUB_PATH="+filepath.Join(dir, "path"), "GITHUB_ENV="+filepath.Join(dir, "env"),
				"GO_VERSION="+wf.Env["GO_VERSION"], "GO_LINUX_AMD64_SHA256="+wf.Env["GO_LINUX_AMD64_SHA256"],
				"STUB_SUM="+sum, "STUB_LOG="+dir)
			out, err := cmd.CombinedOutput()
			_, tarErr := os.Stat(filepath.Join(dir, "tar.log"))
			extracted := tarErr == nil
			if sum == pin {
				if err != nil || !extracted {
					t.Errorf("step %q with the pinned digest: err %v, extracted %v\n%s", c.step, err, extracted, out)
				}
				continue
			}
			if err == nil || extracted || !strings.Contains(string(out), "refusing to extract") {
				t.Errorf("step %q with a digest that is not the pin: err %v, extracted %v — a mismatch must exit nonzero before tar\n%s", c.step, err, extracted, out)
			}
		}
	}
}

// TestReconcileJobTriggerAndScope pins the job's guards, read from the YAML:
// the schedule-and-repository `if:` (review A5), the read-only job token, and
// the mint narrowed to the publish step's one grant. And the workflow-level
// wiring the job depends on: the hourly schedule, the scheduled runs' own
// concurrency group (one reconcile at a time, never queued with a push regen),
// and the PR lint: a ruleset requires it by name, so it runs on every pull
// request, whatever that changes, and runs these tests when the tool changes.
func TestReconcileJobTriggerAndScope(t *testing.T) {
	wf := stagedWorkflow(t)
	if got := fmt.Sprint(wf.On["schedule"]); got != "[map[cron:17 * * * *] map[cron:2,32,47 * * * *]]" {
		t.Errorf("on.schedule: %s, want the hourly tick and one each quarter of an hour", got)
	}
	if g := fmt.Sprint(wf.Concurrency["group"]); !strings.Contains(g, "github.event_name == 'schedule' && 'reconcile' ||") {
		t.Errorf("concurrency group %q gives scheduled runs no group of their own", g)
	}
	if c := fmt.Sprint(wf.Concurrency["cancel-in-progress"]); c != "false" {
		t.Errorf("concurrency cancel-in-progress: %s, want false", c)
	}
	pr, _ := wf.On["pull_request"].(map[string]any)
	for _, filter := range []string{"paths", "paths-ignore", "branches", "branches-ignore"} {
		if pr[filter] != nil {
			t.Errorf("on.pull_request.%s: a required check that does not run blocks the pull request for ever", filter)
		}
	}
	// The lint and the gate judge the text of the pull request, so a new text needs a new answer.
	types := fmt.Sprint(pr["types"])
	for _, kind := range []string{"opened", "synchronize", "reopened", "ready_for_review", "edited"} {
		if !regexp.MustCompile(`\b` + kind + `\b`).MatchString(types) {
			t.Errorf("on.pull_request.types %s lacks %s: the check would stay green from before", types, kind)
		}
	}
	lint := wf.Jobs["lint"]
	if lint.Name != "statusgen-lint" || lint.If != "github.event_name == 'pull_request'" {
		t.Errorf("the lint job is named %q and runs if %q", lint.Name, lint.If)
	}
	for _, st := range lint.Steps {
		if st.Run != "" && st.If != "" && (st.If != "${{ steps.touched.outputs.tool == 'true' }}" || !strings.Contains(st.Run, "go test ")) {
			t.Errorf("lint step %q runs only if %s", st.Name, st.If)
		}
	}
	const lintRun = `go test -count=1 -timeout 600s -run '^(TestReconcileJob|TestBoardJobs|TestSignOffJobs|TestCredentialedJobIsolation|TestIsolationGuardFlagsPlant)' ./wiring`
	ran := false
	for _, st := range wf.Jobs["lint"].Steps {
		ran = ran || strings.Contains(st.Run, lintRun)
	}
	if !ran {
		t.Errorf("no lint job step runs\n  %s", lintRun)
	}

	job := wf.Jobs["reconcile"]
	if want := "${{ github.event_name == 'schedule' && github.repository == 'medici-finance/assay' && needs.due.outputs.run == 'true' }}"; job.If != want || fmt.Sprint(job.Needs) != "due" {
		t.Errorf("reconcile if: %q, want %q", job.If, want)
	}
	perms, _ := job.Permissions.(map[string]any)
	want := map[string]any{"contents": "read", "pull-requests": "read", "issues": "read"}
	if fmt.Sprint(perms) != fmt.Sprint(want) {
		t.Errorf("reconcile permissions: %v, want exactly %v", job.Permissions, want)
	}
	minted := false
	for _, st := range job.Steps {
		if !strings.HasPrefix(st.Uses, "actions/create-github-app-token@") {
			continue
		}
		minted = true
		grants := map[string]string{}
		for k, v := range st.With {
			if strings.HasPrefix(k, "permission-") {
				grants[k] = fmt.Sprint(v)
			}
			if k == "owner" || k == "repositories" {
				t.Errorf("the mint must cover this repository only; it sets %s: %v", k, v)
			}
		}
		if fmt.Sprint(grants) != fmt.Sprint(map[string]string{"permission-contents": "write"}) {
			t.Errorf("mint grants %v, want exactly permission-contents: write — no pull request is written", grants)
		}
	}
	if !minted {
		t.Fatal("the reconcile job mints no App token")
	}
	// The job opens no pull request and runs no gh at all.
	for _, st := range job.Steps {
		if invokes(st.Run, "gh") {
			t.Errorf("step %q runs gh; the job opens no pull request and runs none", st.Name)
		}
	}
}

// TestReconcileJobStepWiring is review SEC-2372-2's credential half, read from
// the YAML: the job checks nothing out into the workspace; the App token is
// minted after every step that touches statusgen, only when the compute step
// produced a commit, and is referenced by the publish step alone, which runs no
// statusgen.
func TestReconcileJobStepWiring(t *testing.T) {
	job := stagedWorkflow(t).Jobs["reconcile"]
	mint, compute, publish, lastStatusgen := -1, -1, -1, -1
	for i, st := range job.Steps {
		switch {
		case strings.HasPrefix(st.Uses, "actions/checkout@"):
			t.Errorf("step %d uses actions/checkout, which keeps a workspace repository an earlier job left", i)
		case strings.HasPrefix(st.Uses, "actions/create-github-app-token@"):
			mint = i
			if st.If != commitGateExpr {
				t.Errorf("mint step if: %q, want %q", st.If, commitGateExpr)
			}
		case st.Name == reconcileJobStepName:
			compute = i
			if st.ID != "compute" {
				t.Errorf("compute step id %q, want compute", st.ID)
			}
		case st.Name == publishStepName:
			publish = i
			if st.If != commitGateExpr {
				t.Errorf("publish step if: %q, want %q", st.If, commitGateExpr)
			}
		}
		if strings.Contains(st.Run, "statusgen") && st.Name != publishStepName {
			lastStatusgen = i
		}
		holds := false
		for _, v := range st.Env {
			holds = holds || strings.Contains(v, "steps.app-token.outputs.token")
		}
		for _, v := range st.With {
			holds = holds || strings.Contains(fmt.Sprint(v), "steps.app-token.outputs.token")
		}
		if holds && st.Name != publishStepName {
			t.Errorf("step %q references the App token; only %q may", st.Name, publishStepName)
		}
		if _, ok := st.Env["GH_TOKEN"]; ok && st.Name != publishStepName {
			t.Errorf("step %q sets GH_TOKEN; only %q may", st.Name, publishStepName)
		}
		if at := st.Env["DESKREAD_CI_WORKFLOW_TOKEN"]; at != "" && at != "${{ github.token }}" {
			t.Errorf("step %q reads the forge with %s", st.Name, at)
		}
	}
	if mint < 0 || compute < 0 || publish < 0 {
		t.Fatalf("reconcile job steps not found (mint %d, compute %d, publish %d)", mint, compute, publish)
	}
	if mint <= lastStatusgen || mint <= compute || publish <= mint {
		t.Errorf("order: mint (%d) must follow every statusgen step (last %d) and compute (%d), and precede publish (%d)", mint, lastStatusgen, compute, publish)
	}
	if job.Steps[compute].Env["DESKREAD_CI_WORKFLOW_TOKEN"] == "" {
		t.Error("the compute step gives deskread no token")
	}
	if strings.Contains(job.Steps[publish].Run, "statusgen") {
		t.Errorf("the publish step holds the write token and must run no statusgen")
	}
	if job.Steps[publish].Env["GH_TOKEN"] != appTokenExpr {
		t.Errorf("publish GH_TOKEN = %q, want %q", job.Steps[publish].Env["GH_TOKEN"], appTokenExpr)
	}
}

// TestReconcileJobRoster: the workflow hands the whole roster to every job, and no job or step
// says otherwise. Without it nobody is known, so no review and no approval counts.
func TestReconcileJobRoster(t *testing.T) {
	wf := stagedWorkflow(t)
	for k, r := range rosterEnv {
		if got := wf.Env[k]; got != r.expr {
			t.Errorf("workflow env %s = %q, want %q", k, got, r.expr)
		}
		for name, job := range wf.Jobs {
			if _, ok := job.Env[k]; ok {
				t.Errorf("job %s sets %s", name, k)
			}
			for _, st := range job.Steps {
				if _, ok := st.Env[k]; ok {
					t.Errorf("job %s, step %q sets %s", name, st.Name, k)
				}
			}
		}
	}
}

// TestGitHubActionsCleared pins TestMain's clearing of GITHUB_ACTIONS: it
// re-runs this test binary with GITHUB_ACTIONS=true, as an Actions runner
// sets it, and requires the child to see none, so the suite's verdicts do not
// depend on where it runs (release.yml runs it on a runner).
func TestGitHubActionsCleared(t *testing.T) {
	if os.Getenv("STATUSGEN_GHACTIONS_PROBE") == "1" {
		if v, ok := os.LookupEnv("GITHUB_ACTIONS"); ok {
			t.Fatalf("the test binary inherited GITHUB_ACTIONS=%q", v)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGitHubActionsCleared$", "-test.count=1")
	cmd.Env = append(os.Environ(), "GITHUB_ACTIONS=true", "STATUSGEN_GHACTIONS_PROBE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("a GITHUB_ACTIONS set by the caller reached the tests: %v\n%s", err, out)
	}
}

// TestReconcileJobRosterEnv: on a runner the roster is what the workflow hands over, and it names the
// verifier. Anywhere else the same variables count for nothing.
func TestReconcileJobRosterEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	env := map[string]string{}
	for k := range rosterEnv {
		env[k] = stagedWorkflow(t).Env[k]
	}
	for _, kv := range stepEnv(t, wfStep{Name: "roster", Env: env}, nil) {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	c, bad := tree.ReadConfig(nil)
	if c.Bad || len(bad) > 0 {
		t.Fatalf("the workflow's env is no roster: %v", bad)
	}
	if c.Bots["verifier"].Login == "" {
		t.Errorf("the workflow's env binds no verifier: %v", c.Bots)
	}
	t.Setenv("GITHUB_ACTIONS", "")
	if c, bad := tree.ReadConfig(nil); len(bad) == 0 || len(c.Bots)+len(c.Trusted)+len(c.Humans) > 0 {
		t.Errorf("outside Actions the env reached the roster: %+v %v", c, bad)
	}
}

// Class guard for SEC-2372-2 — the defect class: a job that mints the
// board-writer App token (a bypass actor on the default branch) on the shared
// runner label, without the corroborate job's toolchain isolation and without
// git and gh state of its own. knownUnisolated lists the jobs that are live
// today with that shape; each is a maintainer follow-up on the live workflow
// and outside this change. The list may only shrink: a listed job that is now
// isolated, or no longer exists, fails the guard too. The guard reads the
// YAML's text; what that text does is pinned by the job tests above, which run
// the reconcile job's steps.
var knownUnisolated = map[string]bool{
	"regen":          true,
	"model-autoflip": true,
}

// invokes reports whether a run text calls tool as a command on some line.
func invokes(run, tool string) bool {
	re := regexp.MustCompile(`(^|[;&|(]\s*|\$\(\s*|\b(if|then|do|exec)\s+)` + regexp.QuoteMeta(tool) + `\s`)
	for _, line := range strings.Split(run, "\n") {
		if re.MatchString(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}

// mismatchRefusal is a step's checksum gate: the digest taken with sha256sum,
// compared with the pin, and a mismatch exiting nonzero before anything else
// runs (only echo lines between the comparison and the exit).
var mismatchRefusal = regexp.MustCompile(`(?s)sha256sum[^\n]*\n(?:[^\n]*\n)*?[ \t]*if \[ "[^"\n]+" != "\$\{?got\}?" \]; then\n(?:[ \t]*echo[^\n]*\n)*[ \t]*exit 1\n[ \t]*fi\n`)

// refusesMismatchFirst reports whether a download step refuses a checksum
// mismatch before its first tar extraction.
func refusesMismatchFirst(run string) bool {
	gate := mismatchRefusal.FindStringIndex(run)
	tar := regexp.MustCompile(`(?m)^\s*tar\s`).FindStringIndex(run)
	return gate != nil && (tar == nil || tar[0] >= gate[1])
}

// isolationProblems names every way a credentialed job departs from the
// isolation the reconcile job is held to. A job that mints no App token
// returns nil.
func isolationProblems(wf workflow, job wfJob) []string {
	credentialed := false
	for _, st := range job.Steps {
		credentialed = credentialed || strings.HasPrefix(st.Uses, "actions/create-github-app-token@")
	}
	if !credentialed {
		return nil
	}
	var p []string
	if job.Env["GOENV"] != "off" {
		p = append(p, "job env GOENV is not off")
	}
	if job.Env["GOTOOLCHAIN"] != "local" {
		p = append(p, "job env GOTOOLCHAIN is not local")
	}
	if job.Env["GOWORK"] != "off" {
		p = append(p, "job env GOWORK is not off")
	}
	if wf.Env["GO_LINUX_AMD64_SHA256"] == "" {
		p = append(p, "workflow env pins no GO_LINUX_AMD64_SHA256")
	}
	callsGh, pinnedGh, ownGitCfg, gitBeforeCfg := false, false, false, false
	for _, st := range job.Steps {
		run := st.Run
		if strings.HasPrefix(st.Uses, "actions/checkout@") {
			p = append(p, "uses actions/checkout, which keeps a workspace repository (its hooks and local configuration) an earlier job left")
			if fmt.Sprint(st.With["persist-credentials"]) != "false" {
				p = append(p, "checkout persists a credential")
			}
		}
		if (strings.Contains(run, "go.dev/dl") || strings.Contains(run, "cli/cli/releases")) && !refusesMismatchFirst(run) {
			p = append(p, fmt.Sprintf("step %q extracts a download without refusing a checksum mismatch first", st.Name))
		}
		if strings.Contains(run, "go.dev/dl") {
			for _, need := range []string{"sha256sum", "$GO_LINUX_AMD64_SHA256", "${RUNNER_TEMP}/go-toolchain",
				"GOCACHE=${RUNNER_TEMP}", "GOMODCACHE=${RUNNER_TEMP}", "GOPATH=${RUNNER_TEMP}", "GOFLAGS="} {
				if !strings.Contains(run, need) {
					p = append(p, fmt.Sprintf("step %q installs Go without %s", st.Name, need))
				}
			}
			if strings.Contains(run, "HOME") {
				p = append(p, fmt.Sprintf("step %q installs Go under the runner home", st.Name))
			}
		}
		if strings.Contains(run, "cli/cli/releases") {
			pinnedGh = refusesMismatchFirst(run) && regexp.MustCompile(`want="[0-9a-f]{64}"`).MatchString(run)
			if strings.Contains(run, "command -v gh") {
				p = append(p, fmt.Sprintf("step %q accepts a gh already on PATH", st.Name))
			}
		}
		usesGit, usesGh := invokes(run, "git"), invokes(run, "gh")
		callsGh = callsGh || usesGh
		// The step that gives the job its own git and gh configuration: a
		// global config file of its own with hooks off, the system config
		// off, repository discovery stopped at RUNNER_TEMP, and a gh config
		// directory of its own — exported for every later step.
		if strings.Contains(run, "GIT_CONFIG_GLOBAL=") && strings.Contains(run, "GITHUB_ENV") {
			for _, need := range []string{"hooksPath = /dev/null", `echo "GIT_CONFIG_GLOBAL=`, `echo "GIT_CONFIG_NOSYSTEM=1"`,
				`echo "GIT_CEILING_DIRECTORIES=${RUNNER_TEMP}"`, `echo "GH_CONFIG_DIR=${RUNNER_TEMP}/`, "clone", "--template= "} {
				if !strings.Contains(run, need) {
					p = append(p, fmt.Sprintf("step %q sets up the job's git without %s", st.Name, need))
				}
			}
			ownGitCfg = true
		} else if (usesGit || usesGh) && !ownGitCfg {
			gitBeforeCfg = true
		}
		if (usesGit || usesGh || invokes(run, "go")) && !strings.HasPrefix(st.WorkingDirectory, runnerTempExpr) {
			p = append(p, fmt.Sprintf("step %q runs git, gh or go outside a directory under RUNNER_TEMP", st.Name))
		}
		if regexp.MustCompile(`\bpush\s+(-\S+\s+)*origin\b`).MatchString(run) {
			p = append(p, fmt.Sprintf("step %q pushes to a configured remote, not the forge URL", st.Name))
		}
		if strings.Contains(run, "credential.helper=!") || (strings.Contains(run, "credential.") && !strings.Contains(run, `credential.${GITHUB_SERVER_URL}.helper=`)) {
			p = append(p, fmt.Sprintf("step %q gives a credential helper that is not bound to the forge host", st.Name))
		}
		// A host-bound helper is added to whatever helper list git already
		// holds; the empty value just before it clears that list first.
		if strings.Contains(run, "credential.") && !strings.Contains(run, `-c credential.helper= -c "credential.${GITHUB_SERVER_URL}.helper=`) {
			p = append(p, fmt.Sprintf("step %q does not clear inherited credential helpers before its own", st.Name))
		}
	}
	if !ownGitCfg {
		p = append(p, "no step gives the job git and gh configuration of its own (GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM, GH_CONFIG_DIR via GITHUB_ENV)")
	}
	if gitBeforeCfg {
		p = append(p, "git or gh runs before the job's own git configuration is in place")
	}
	if callsGh && !pinnedGh {
		p = append(p, "calls gh with no pinned, checksum-verified install")
	}
	return p
}

func TestCredentialedJobIsolation(t *testing.T) {
	wf := stagedWorkflow(t)
	seen := map[string]bool{}
	names := make([]string, 0, len(wf.Jobs))
	for name := range wf.Jobs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		problems := isolationProblems(wf, wf.Jobs[name])
		seen[name] = true
		switch {
		case knownUnisolated[name] && len(problems) == 0:
			t.Errorf("job %q is now isolated — drop it from knownUnisolated", name)
		case !knownUnisolated[name] && len(problems) > 0:
			t.Errorf("job %q mints the App token without the reconcile job's isolation:\n  %s", name, strings.Join(problems, "\n  "))
		}
	}
	for name := range knownUnisolated {
		if !seen[name] {
			t.Errorf("knownUnisolated names %q, which is not a job in %s", name, reconcileWorkflowPath())
		}
	}
}

// TestIsolationGuardFlagsPlant is the guard's positive control: a planted
// credentialed job with every departure is flagged on each, so a matcher that
// silently stopped matching fails here instead of reporting clean.
func TestIsolationGuardFlagsPlant(t *testing.T) {
	const planted = `
env:
  GO_LINUX_AMD64_SHA256: "x"
jobs:
  planted:
    steps:
      - uses: actions/create-github-app-token@0000000000000000000000000000000000000000
      - uses: actions/checkout@0000000000000000000000000000000000000000
      - name: Install Go
        run: |
          curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "${RUNNER_TEMP}/go.tar.gz"
          tar -C "${HOME}/go-toolchain" -xzf "${RUNNER_TEMP}/go.tar.gz"
      - name: gh
        run: |
          if command -v gh >/dev/null 2>&1; then exit 0; fi
          curl -fsSL https://github.com/cli/cli/releases/download/v2.63.2/gh.tar.gz -o gh.tar.gz
          got="$(sha256sum gh.tar.gz | cut -d' ' -f1)"
          tar -xzf gh.tar.gz
          if [ "$want" != "$got" ]; then
            exit 1
          fi
      - name: use
        run: |
          gh pr list
          git -c 'credential.helper=!f() { echo password=x; }; f' push origin HEAD
`
	wf := parseWorkflow(t, []byte(planted), "planted")
	got := strings.Join(isolationProblems(wf, wf.Jobs["planted"]), "\n")
	for _, want := range []string{"GOENV is not off", "GOTOOLCHAIN is not local", "GOWORK is not off", "uses actions/checkout", "checkout persists a credential",
		"without sha256sum", "under the runner home", "accepts a gh already on PATH", "no pinned, checksum-verified install",
		"no step gives the job git and gh configuration of its own", "runs before the job's own git configuration",
		`step "use" runs git, gh or go outside a directory under RUNNER_TEMP`, "pushes to a configured remote",
		"not bound to the forge host", `step "Install Go" extracts a download without refusing a checksum mismatch first`,
		`step "gh" extracts a download without refusing a checksum mismatch first`,
		`step "use" does not clear inherited credential helpers`} {
		if !strings.Contains(got, want) {
			t.Errorf("planted job not flagged for %q; got:\n%s", want, got)
		}
	}
	// And the staged reconcile job is flagged on none of them.
	if p := isolationProblems(stagedWorkflow(t), stagedWorkflow(t).Jobs["reconcile"]); len(p) != 0 {
		t.Errorf("reconcile job: %v", p)
	}
}

// The reconcile job's Go checksum gate, anchored on the comments around it
// (the same install text recurs in other jobs of the file), with the gate
// removed.
const (
	goHead = `never $HOME; the tarball checksum-pinned.
      - name: Install Go (job-local toolchain and caches, checksum-verified)
        run: |
          set -euo pipefail
          url="https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"
          echo "fetching $url"
          curl -fsSL "$url" -o "${RUNNER_TEMP}/go.tar.gz"
          got="$(sha256sum "${RUNNER_TEMP}/go.tar.gz" | cut -d' ' -f1)"
`
	goGate = goHead + `          if [ "$GO_LINUX_AMD64_SHA256" != "$got" ]; then
            echo "::error::Go tarball sha256 mismatch — want ${GO_LINUX_AMD64_SHA256}, got ${got}; refusing to extract"
            exit 1
          fi
`
	goNoGate = goHead
)

// reconcileMutants are edits to the staged job, each of which one named test
// must catch. TestReconcileJobMutantsFail applies each to a copy of the file
// and runs that test against the copy: a mutant the test survives fails the
// suite. Each `from` must occur exactly once, so the list stays bound to the
// file's text.
var reconcileMutants = []struct {
	name, from, to, test string
}{
	{"backfill on the schedule",
		`"$statusgen" reconcile --apply --signed --root .`, `"$statusgen" reconcile --backfill --apply --signed --root .`, "TestReconcileJobStatusgenArgs"},
	{"held-row report not captured for the commit",
		`--ci-workflow-token | tee "$out"`, `--ci-workflow-token`, "TestReconcileJobShowsHeldRows"},
	{"a held brief's words in the commit",
		`\([$h[].id] | join(", "))`, `\([$h[] | .id, .verdict.reasons[].detail] | join(", "))`, "TestReconcileJobShowsHeldRows"},
	{"landing parent dropped",
		`commit="$(git commit-tree "$tree" -p "$base" -F "$msg")"`, `commit="$(git commit-tree "$tree" -F "$msg")"`, "TestReconcileJobLandsOnMain"},
	{"landing marked skip-status-regen",
		`echo "chore(board): reconcile $(date -u +%F)"`, `echo "chore(board): reconcile $(date -u +%F) [skip-status-regen]"`, "TestReconcileJobLandsOnMain"},
	{"witness report dropped from the landing commit",
		`-> \(.to)   [\(.witness)]"`, `-> \(.to)"`, "TestReconcileJobLandsOnMain"},
	{"push target moved off main",
		`"${COMMIT}:refs/heads/main"`, `"${COMMIT}:refs/heads/board/reconcile"`, "TestReconcileJobLandsOnMain"},
	{"no-change guard removed",
		`if [ "$tree" = "$(git rev-parse "${base}^{tree}")" ]; then`, `if false; then`, "TestReconcileJobNoChangeNoPush"},
	{"forced push (+refspec)",
		`"${COMMIT}:refs/heads/main"`, `"+${COMMIT}:refs/heads/main"`, "TestReconcileJobNeverForces"},
	{"forced push (--force)",
		`push "${GITHUB_SERVER_URL}/${repo}.git"`, `push --force "${GITHUB_SERVER_URL}/${repo}.git"`, "TestReconcileJobNeverForces"},
	{"detached checkout of fetched main removed",
		`git checkout -q --detach "$base"`, `true`, "TestReconcileJobComputesOnFetchedMain"},
	{"stray-path guard removed",
		`if [ -n "$stray" ]; then`, `if false; then`, "TestReconcileJobRefusesStrayPath"},
	{"allowed paths admit all of docs/streams",
		`allowed='^( M docs/streams/[^/]+/README\.md|`, `allowed='^( M docs/streams/.*|`, "TestReconcileJobRefusesStrayPath"},
	{"allowed paths admit nested READMEs",
		`( M docs/streams/[^/]+/README\.md|`, `( M docs/streams/.+/README\.md|`, "TestReconcileJobRefusesStrayPath"},
	{"a record may be changed",
		`\?\? docs/streams/[^/]+/records/`, `.. docs/streams/[^/]+/records/`, "TestReconcileJobRefusesStrayPath"},
	{"any new file beside the records",
		`/records/[0-9]+[a-z]?/[^/]+\.json)$'`, `/records/.*)$'`, "TestReconcileJobRefusesStrayPath"},
	{"the commit is not judged",
		"--detach \"$commit\"\n          landing_judge \"$base\" || exit 1\n", "--detach \"$commit\"\n", "TestReconcileJobLintFailureFails"},
	{"lint before the commit",
		`git checkout -q --detach "$commit"`, `true`, "TestReconcileJobLintsTheCommit"},
	{"failed status read reads as nothing stray",
		`porcelain="$(git status --porcelain --untracked-files=all)"`, `porcelain="$(git status --porcelain --untracked-files=all || true)"`, "TestReconcileJobBrokenReadFails"},
	{"commit-output check removed",
		`''|*[!0-9a-f]*) echo`, `__never__) echo`, "TestReconcileJobRejectsBadCommitOutput"},
	{"repository guard dropped",
		` && github.repository == 'medici-finance/assay' && needs.due`, ` && needs.due`, "TestReconcileJobTriggerAndScope"},
	{"contents widened",
		"      contents: read\n      pull-requests: read\n      issues: read", "      contents: write\n      pull-requests: read\n      issues: read", "TestReconcileJobTriggerAndScope"},
	{"mint widened to pull-requests",
		"token covers this repository only.\n          permission-contents: write\n", "token covers this repository only.\n          permission-contents: write\n          permission-pull-requests: write\n", "TestReconcileJobTriggerAndScope"},
	{"schedule moved off the hourly tick",
		`- cron: "17 * * * *"`, `- cron: "17 3 * * *"`, "TestReconcileJobTriggerAndScope"},
	{"scheduled runs share the ref's group",
		`github.event_name == 'schedule' && 'reconcile' || `, ``, "TestReconcileJobTriggerAndScope"},
	{"lint step no longer runs the job tests",
		`-run '^(TestReconcileJob|TestBoardJobs|`, `-run '^(`, "TestReconcileJobTriggerAndScope"},
	{"the required check gets a paths filter",
		"    types: [opened, synchronize, reopened, ready_for_review, edited]\n", "    types: [opened, synchronize, reopened, ready_for_review, edited]\n    paths: [\"docs/**\"]\n", "TestReconcileJobTriggerAndScope"},
	{"the required check keeps its answer to an earlier text",
		"reopened, ready_for_review, edited]\n", "reopened, ready_for_review]\n", "TestReconcileJobTriggerAndScope"},
	{"a sign-off waits for the full tick",
		"    - cron: \"2,32,47 * * * *\"\n", "", "TestReconcileJobTriggerAndScope"},
	{"the required check is renamed",
		"    name: statusgen-lint\n", "    name: board-lint\n", "TestReconcileJobTriggerAndScope"},
	{"the compute step reads with the App token",
		"          # The READ token, which deskread takes from this variable alone.\n          DESKREAD_CI_WORKFLOW_TOKEN: ${{ github.token }}\n", "          DESKREAD_CI_WORKFLOW_TOKEN: ${{ steps.app-token.outputs.token }}\n", "TestReconcileJobStepWiring"},
	{"a job without the roster",
		"  ASSAY_TRUSTED_BOT_SLUGS: ${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}\n", "", "TestReconcileJobRoster"},
	{"runner user's git configuration kept",
		`echo "GIT_CONFIG_GLOBAL=${cfg}"`, `echo "UNUSED_CONFIG=${cfg}"`, "TestReconcileJobIgnoresRunnerResidue"},
	{"publish runs in the workspace",
		"        working-directory: ${{ runner.temp }}/board-src\n        env:\n          # The WRITE token", "        env:\n          # The WRITE token", "TestReconcileJobIgnoresRunnerResidue"},
	{"compute runs in the workspace",
		"        working-directory: ${{ runner.temp }}/board-src\n        env:\n          # The READ token", "        env:\n          # The READ token", "TestReconcileJobIgnoresRunnerResidue"},
	{"gh configuration directory not the job's own",
		`echo "GH_CONFIG_DIR=${RUNNER_TEMP}/board-gh-config"`, `echo "UNUSED_DIR=${RUNNER_TEMP}/board-gh-config"`, "TestIsolationGuardFlagsPlant"},
	{"hooks not disabled",
		`printf '[core]\n\thooksPath = /dev/null\n' > "$cfg"`, `: > "$cfg"`, "TestIsolationGuardFlagsPlant"},
	{"clone takes the template directory",
		`--branch main --template= \`, `--branch main \`, "TestIsolationGuardFlagsPlant"},
	{"push to a configured remote",
		`push "${GITHUB_SERVER_URL}/${repo}.git" "${COMMIT}`, `push origin "${COMMIT}`, "TestIsolationGuardFlagsPlant"},
	{"credential helper for any host",
		`-c "credential.${GITHUB_SERVER_URL}.helper=${helper}"`, `-c "credential.helper=${helper}"`, "TestIsolationGuardFlagsPlant"},
	{"inherited credential helpers kept",
		`git -c credential.helper= -c "credential.`, `git -c "credential.`, "TestIsolationGuardFlagsPlant"},
	{"Go checksum gate removed (guard)", goGate, goNoGate, "TestIsolationGuardFlagsPlant"},
	{"Go checksum gate removed (effect)", goGate, goNoGate, "TestReconcileJobInstallVerifies"},
	{"GOWORK not off (guard)",
		"      GOTOOLCHAIN: local\n      GOWORK: \"off\"\n    steps:", "      GOTOOLCHAIN: local\n    steps:", "TestIsolationGuardFlagsPlant"},
	{"GOWORK not off (effect)",
		"      GOTOOLCHAIN: local\n      GOWORK: \"off\"\n    steps:", "      GOTOOLCHAIN: local\n    steps:", "TestReconcileJobBuildIgnoresGoWork"},
	{"workspace checkout re-added",
		"      - name: Clone main into a fresh job-local directory\n", "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n      - name: Clone main into a fresh job-local directory\n", "TestReconcileJobStepWiring"},
}

// TestReconcileJobMutantsFail is review B6's class guard: each property the job
// comment and the README say is tested is shown red when its line is reverted.
// It re-runs this test binary against each mutated copy of the staged file.
func TestReconcileJobMutantsFail(t *testing.T) {
	if os.Getenv("RECONCILEJOB_WORKFLOW") != "" {
		t.Skip("running against a mutant")
	}
	requireJobTools(t)
	raw, err := os.ReadFile(reconcileJobWorkflow)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range reconcileMutants {
		m := m
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			if n := strings.Count(string(raw), m.from); n != 1 {
				t.Fatalf("mutant text occurs %d times in %s, want 1: %q", n, reconcileJobWorkflow, m.from)
			}
			p := filepath.Join(t.TempDir(), "assay-statusgen.yml")
			if err := os.WriteFile(p, []byte(strings.Replace(string(raw), m.from, m.to, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run", "^"+m.test+"$", "-test.count=1")
			cmd.Env = append(os.Environ(), "RECONCILEJOB_WORKFLOW="+p)
			cmd.Dir = "wiring" // where a test starts; TestMain goes up from there
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("mutant survived: %s stays green\n%s", m.test, out)
			}
			if !strings.Contains(string(out), "--- FAIL: "+m.test) {
				t.Fatalf("mutant run failed, but not in %s:\n%s", m.test, out)
			}
		})
	}
}
