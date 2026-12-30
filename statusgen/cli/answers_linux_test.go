package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
)

const asksModel = `  - {id: m, class: model, tags: [risk-bearing], run: "cat src/01.txt", text: "does it say that it is done?"}` + "\n"

// answersFile answers check m of alpha/01 with the digest that the last run printed.
func answersFile(t *testing.T, printed, id, path string) string {
	t.Helper()
	m := regexp.MustCompile(`check m is for a model .* digest is ([0-9a-f]+):`).FindStringSubmatch(printed)
	if m == nil {
		t.Fatalf("no digest to answer with: %s", printed)
	}
	b, _ := json.Marshal(map[string]any{"v": 1, "answers": []any{map[string]any{"id": id, "digest": m[1], "result": "pass", "at": map[string]string{"path": path, "lines": "1"}, "reason": "it says done"}}})
	file := filepath.Join(t.TempDir(), "answers.json")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// What a verifier model says to a model's check moves a brief exactly as a command's pass does, and
// no further.
func TestAModelAnswers(t *testing.T) {
	r, at := podRepo(t, asksModel)
	jobRoster(t)
	flip := func(ran string) (int, string) {
		code, out, errs := r.run("verifyflip", "--brief", "alpha/01", "--sha", ran, "--runner", "checker[bot]", "--forge-snapshot", r.snapshot(r.merged(at+"^")))
		return code, out + errs
	}
	r.identity(checker)
	code, _, printed := r.run("verifyrun", "alpha/01")
	if code != Unchecked {
		t.Fatalf("without an answer: %d %s", code, printed)
	}
	first := r.commit(checker, "record the first run")
	if code, out := flip(at); code == Yes {
		t.Fatalf("moved without an answer: %s", out)
	}
	good := answersFile(t, printed, "m", "src/01.txt")
	for what, file := range map[string]string{
		"a command check": answersFile(t, printed, "c1", "src/01.txt"),
		"a place outside": answersFile(t, printed, "m", "../src/01.txt"),
		"no file":         good + ".not",
	} {
		if code, out, _ := r.run("verifyrun", "alpha/01", "--answers", file); code != Unchecked || strings.Contains(out, "record: ") {
			t.Errorf("%s: %d %s", what, code, out)
		}
	}
	inside := filepath.Join(r.dir, "answers.json")
	exchange(t, good, inside, "done", "done")
	if code, out, _ := r.run("verifyrun", "alpha/01", "--answers", inside); code != Unchecked || strings.Contains(out, "record: ") {
		t.Errorf("a file inside the repository: %d %s", code, out)
	}
	if err := os.Remove(inside); err != nil {
		t.Fatal(err)
	}

	path := "docs/streams/alpha/brief-01-one.md"
	was := r.read(path)
	r.write(path, strings.Replace(was, "that it is done?", "anything?", 1))
	r.commit(worker, "ask something else")
	r.identity(checker)
	if code, out, _ := r.run("verifyrun", "alpha/01", "--answers", good); code != Unchecked || strings.Contains(out, "record: ") {
		t.Errorf("an answer to the old question: %d %s", code, out)
	}
	r.git("reset", "-q", "--hard", "HEAD^")

	// Only the open question is answered now; the command's pass is on record already.
	if code, out, errs := r.run("verifyrun", "alpha/01", "--rows", "m", "--answers", good); code != Yes || strings.Contains(errs, "digest is") {
		t.Fatalf("with an answer: %d %s%s", code, out, errs)
	}
	r.commit(checker, "record the answer")
	if code, out := flip(first); code != Yes {
		t.Errorf("not moved: %s", out)
	}
}

func TestABuilderAnswersTheirOwn(t *testing.T) {
	r, at := podRepo(t, asksModel)
	r.identity(worker)
	_, _, printed := r.run("verifyrun", "alpha/01", "--dry-run")
	if code, out, errs := r.run("verifyrun", "alpha/01", "--answers", answersFile(t, printed, "m", "src/01.txt")); code != Yes {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	r.commit(worker, "record the run")
	if code, out, _ := r.run("verifyflip", "--brief", "alpha/01", "--sha", at, "--runner", "worker[bot]", "--forge-snapshot", r.snapshot(r.merged(at+"^"))); code != No {
		t.Errorf("their own answer moved it: %d %s", code, out)
	}
}

// The pod runs the commands, and the account that takes its answers over brings the model's.
func TestAModelAnswersBesideAPod(t *testing.T) {
	r, at := podRepo(t, asksModel)
	jobRoster(t)
	d := t.TempDir()
	order, answer := filepath.Join(d, "order.json"), filepath.Join(d, "run.json")
	r.identity(checker)
	_, _, printed := r.run("verifyrun", "alpha/01", "--dry-run")
	words := answersFile(t, printed, "m", "src/01.txt")
	if code, _, _ := r.run("verifyrun", "alpha/01", "--image", podImage, "--answers", words, "--order", order); code == Yes {
		t.Error("the order took answers")
	}
	if code, out, errs := r.run("verifyrun", "alpha/01", "--image", podImage, "--order", order); code != Yes {
		t.Fatalf("the order: %s%s", out, errs)
	}
	if code, out := r.pod("verifyrun", "--ordered", order, "--out", answer); code != Unchecked {
		t.Fatalf("in the pod: %d %s", code, out)
	}
	if code, out, errs := r.run("verifyrun", "--order", order, "--take-over", answer, "--answers", words); code != Yes {
		t.Fatalf("taking it over: %d %s%s", code, out, errs)
	}
	r.commit(checker, "record the run")
	if code, out, errs := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", r.snapshot(r.merged(at+"^"))); code != Yes {
		t.Errorf("it does not count: %d %s%s", code, out, errs)
	}
}

// Before an older commit that has nothing to do with the brief, something else was missing.
func TestADeliveryCannotBeChosenFreely(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	r := newRepo(t)
	r.write("notes.txt", "x\n")
	other := r.commit("5+ann-gh@users.noreply."+"github.com", "take notes")
	path := "docs/streams/alpha/brief-01-one.md"
	r.write(path, strings.Replace(r.read(path), "checks:\n", "checks:\n"+`  - {id: r, class: ci, tags: [risk-bearing], run: "test -f notes.txt", expect: [{kind: exit, value: "0"}]}`+"\n", 1))
	r.write("src/01.txt", "done\n")
	work := r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	r.run("reconcile", "--apply")
	at := r.commit(worker, "record the delivery")
	jobRoster(t)
	r.identity(checker)
	for _, args := range [][]string{nil, {"--delivering-commit", other}} {
		if code, out, errs := r.run(append([]string{"verifyrun", "alpha/01"}, args...)...); code != Yes {
			t.Fatalf("%v: %d %s%s", args, code, out, errs)
		}
		ran := at
		at = r.commit(checker, "record the run")
		if code, out, errs := r.run("verifyflip", "--brief", "alpha/01", "--sha", ran, "--runner", "checker[bot]", "--forge-snapshot", r.snapshot(r.merged(work))); code == Yes || !strings.Contains(out+errs, "check r") {
			t.Errorf("%v: a check that passes without the work: %d %s%s", args, code, out, errs)
		}
	}
}

func TestTheClusterRunsOnlyListedProbes(t *testing.T) {
	r, _ := podRepo(t, `  - {id: k, class: cluster, needs: [cluster], run: "sh src/probe.sh", expect: [{kind: exit, value: "0"}]}`+"\n")
	jobRoster(t)
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1", "KUBECONFIG=" + filepath.Join(t.TempDir(), "none")}
	r.write("src/probe.sh", "exit 0\n")
	for list, want := range map[string]int{"probe.sh\n": Unchecked, "src/probe.sh\n": Yes} {
		r.write("docs/streams/.pod-probes", list)
		r.git("update-ref", "refs/remotes/origin/main", r.commit(worker, "list "+list))
		r.identity(checker)
		var out bytes.Buffer
		c := &Call{Ask: r.ask, Version: "v9", Ctx: t.Context(), In: strings.NewReader(""), Out: &out, Err: &out, Env: env, Now: *r.now}
		if code := c.Do([]string{"verifyrun", "alpha/01", "--rows", "k", "--grant", "cluster", "--dry-run", "--root", r.dir}); code != want {
			t.Errorf("list %q: want exit %d, got %d: %s", list, want, code, &out)
		}
	}
}

// The folder that a call names with its root reaches the check, and without the root nothing does.
func TestACallOpensAFolder(t *testing.T) {
	r, _ := podRepo(t, `  - {id: k, class: host, env: "host:lab:ASSAY_INPUT_A=dir", run: "test -f \"$ASSAY_INPUT_A/f\"", expect: [{kind: exit, value: "0"}]}`+"\n")
	jobRoster(t)
	root := t.TempDir()
	if err := errors.Join(os.Mkdir(filepath.Join(root, "in"), 0o755), os.WriteFile(filepath.Join(root, "in", "f"), nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1", "ASSAY_HOST_TARGET=lab", "ASSAY_INPUT_A=" + filepath.Join(root, "in")}
	for _, c := range []struct {
		more []string
		want int
	}{{[]string{"--input-root", root}, Yes}, {nil, Unchecked}} {
		r.identity(checker)
		var out bytes.Buffer
		call := &Call{Ask: r.ask, Version: "v9", Ctx: t.Context(), In: strings.NewReader(""), Out: &out, Err: &out, Env: env, Now: *r.now}
		if code := call.Do(append([]string{"verifyrun", "alpha/01", "--rows", "k", "--dry-run", "--root", r.dir}, c.more...)); code != c.want {
			t.Errorf("%q: want exit %d, got %d: %s", c.more, c.want, code, &out)
		}
	}
}

// A slip in the list of checks must not start one that nobody chose.
func TestAListOfChecksIsTakenAsItIsWritten(t *testing.T) {
	r, _ := podRepo(t, `  - {id: k, class: ci, run: "true", expect: [{kind: exit, value: "0"}]}`+"\n"+`  - {id: l, class: ci, run: "true", expect: [{kind: exit, value: "0"}]}`+"\n")
	jobRoster(t)
	for list, want := range map[string]string{
		"": "empty check id", ",": "empty check id", " ": "empty check id", "k,": "empty check id", "k,,l": "empty check id",
		"k,k": `check "k" is named twice`, "k l": `there is no check "k l"`, "k,x": `there is no check "x"`, "x,k": `there is no check "x"`, "l, k": "", "k": "",
	} {
		r.identity(checker)
		code, out, errs := r.run("verifyrun", "alpha/01", "--rows", list, "--dry-run")
		if refused := code == Unchecked && strings.Contains(errs, want); want != "" && !refused || want == "" && code != Yes {
			t.Errorf("--rows %q: exit %d, want %q\n%s%s", list, code, want, out, errs)
		}
	}

	// A run that would be recorded leaves nothing behind either.
	page := r.read("docs/streams/alpha/brief-01-one.md")
	for _, list := range []string{",", "k,k", "k,x"} {
		r.identity(checker)
		code, out, errs := r.run("verifyrun", "alpha/01", "--rows", list)
		if left := r.git("status", "--porcelain", "--untracked-files=all"); code != Unchecked || strings.Contains(out, "record: ") || left != "" || r.read("docs/streams/alpha/brief-01-one.md") != page {
			t.Errorf("--rows %q: exit %d, left %q\n%s%s", list, code, left, out, errs)
		}
	}
	r.identity(checker)
	if code, out, errs := r.run("verifyrun", "alpha/01", "--rows", "k"); !strings.Contains(out, "record: ") || r.git("status", "--porcelain", "--untracked-files=all") == "" {
		t.Errorf("a list that is right is not recorded: exit %d\n%s%s", code, out, errs)
	}
	// Nor is an answer about all checks, or about those of an order, given for the ones named.
	for flag, more := range map[string][]string{
		"--check": {"alpha/01"}, "--ordered": {filepath.Join(t.TempDir(), "order"), "--out", filepath.Join(t.TempDir(), "answer")}, "--take-over": {filepath.Join(t.TempDir(), "answer")},
	} {
		for _, list := range []string{"k", "x", ""} {
			if code, out, errs := r.run(append([]string{"verifyrun", "--rows", list, flag}, more...)...); code != Unchecked || out != "" || !strings.Contains(errs, "--rows ") || !strings.Contains(errs, flag) {
				t.Errorf("--rows %q with %s: exit %d\n%s%s", list, flag, code, out, errs)
			}
		}
	}
	if _, out, _ := r.run("verifyrun", "--help"); !strings.Contains(out, "\n  --rows ") {
		t.Errorf("the help does not name --rows:\n%s", out)
	}
}
