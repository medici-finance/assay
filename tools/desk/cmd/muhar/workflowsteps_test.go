package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var stepSpecRe = regexp.MustCompile(`-spec ([\w./-]+\.json)`)

// TestWorkflowStepsShowTheReport runs the shell text of every workflow step that captures a report
// with `report=$(go run ./cmd/muhar …)`, against the real muhar. When a mutation is open, the step
// ends red and its log still holds the whole report, although `set -e` stops it at the exit code.
func TestWorkflowStepsShowTheReport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the steps run under bash on Linux")
	}
	needGo(t)
	bin := muharTestBinary(t)
	// `go run` ends with 1 for every other code than 0 and names the real one.
	fakeGo := filepath.Join(t.TempDir(), "go")
	writeFixture(t, fakeGo, fmt.Sprintf("#!/bin/sh\n[ \"$1\" = run ] || exit 0\nshift 2\n'%s' \"$@\"\nrc=$?\n[ $rc = 0 ] && exit 0\necho \"exit status $rc\" >&2\nexit 1\n", bin))
	if err := os.Chmod(fakeGo, 0o755); err != nil {
		t.Fatal(err)
	}
	const control = `{"name": "control", "file": "p.txt", "old": "answer=42", "new": "answer=43"}`
	specs := map[string]string{
		"clean":       control,
		"not caught":  control + `, {"name": "survives", "file": "p.txt", "old": "note", "new": "other"}`,
		"not planted": control + `, {"name": "stale", "file": "p.txt", "old": "gone", "new": "x"}`,
	}
	for _, file := range []string{".github/workflows/release.yml", ".github/workflows/truth-suite.yml", "ci/staged-workflows/release.yml", "ci/staged-workflows/truth-suite.yml"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), file))
		if err != nil {
			t.Fatal(err)
		}
		var flow struct {
			Jobs map[string]struct {
				Steps []struct{ Name, Run string }
			}
		}
		if err := yaml.Unmarshal(raw, &flow); err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, job := range flow.Jobs {
			for _, step := range job.Steps {
				if !strings.Contains(step.Run, "go run ./cmd/muhar") {
					continue
				}
				found++
				for name, mutations := range specs {
					t.Run(file+"/"+step.Name+"/"+name, func(t *testing.T) {
						spec := "spec.json"
						if m := stepSpecRe.FindStringSubmatch(step.Run); m != nil {
							spec = m[1]
						}
						dir := t.TempDir()
						writeFiles(t, dir, map[string]string{
							"tools/desk/p.txt":   "answer=42\nnote\n",
							"tools/desk/" + spec: `{"test": "grep -q answer=42 p.txt", "control": ` + control + `, "mutations": [` + mutations + `]}`,
							"step.sh":            step.Run,
						})
						direct := exec.Command(bin, "-j", "2", "-spec", spec)
						startIn(direct, filepath.Join(dir, "tools/desk"))
						report, _ := direct.Output()
						if !strings.Contains(string(report), "Totals: ") {
							t.Fatalf("muhar gives no report: %s", report)
						}

						cmd := exec.Command("bash", "-e", filepath.Join(dir, "step.sh"))
						cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(fakeGo)+string(os.PathListSeparator)+os.Getenv("PATH"),
							"RUNNER_TEMP="+filepath.Join(dir, "runner"), "MUHAR_SHARD=0/1", "SPEC="+spec)
						startIn(cmd, dir)
						log, err := cmd.CombinedOutput()
						if (err == nil) != (name == "clean") {
							t.Errorf("the step ended with %v\n%s", err, log)
						}
						if n := strings.Count(string(log), string(report)); n != 1 {
							t.Errorf("the log holds the report %d times, want 1\n%s\nthe report:\n%s", n, log, report)
						}
					})
				}
			}
		}
		if found == 0 {
			t.Errorf("%s: no step runs muhar", file)
		}
	}
}

// TestStagedWorkspaceStepRunsBothLists runs the shell text of the mutation gate in the staged
// workspace.yml: an open mutation in one list ends the step red, and the other list still runs.
func TestStagedWorkspaceStepRunsBothLists(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the step runs under bash on Linux")
	}
	needGo(t)
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "ci/staged-workflows/workspace.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, step, found := strings.Cut(string(raw), "- name: Mutation gate\n        run: |\n")
	if !found {
		t.Fatal("the staged workspace.yml has no mutation gate")
	}
	bin := muharTestBinary(t)
	const control = `{"name": "control", "file": "p.txt", "old": "answer=42", "new": "answer=43"}`
	list := func(more string) string {
		return `{"test": "grep -q answer=42 p.txt", "control": ` + control + `, "mutations": [` + control + more + `]}`
	}
	open := list(`, {"name": "survives", "file": "p.txt", "old": "note", "new": "other"}`)
	for name, c := range map[string]struct {
		first, second string
		code          int
	}{
		"clean":           {list(""), list(""), 0},
		"open in first":   {open, list(""), 3},
		"open in second":  {list(""), open, 3},
		"broken in first": {"no list", list(""), 1},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"tools/desk/go.mod":              "module example.com/desk\n",
				"workspace/p.txt":                "answer=42\nnote\n",
				"workspace/mutations.json":       c.first,
				"workspace/local/mutations.json": c.second,
				"bin/go":                         "#!/bin/sh\ncp '" + bin + "' \"$RUNNER_TEMP/muhar\"\n",
				"step.sh":                        step,
			})
			if err := os.Chmod(filepath.Join(dir, "bin/go"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", "-e", filepath.Join(dir, "step.sh"))
			cmd.Env = append(os.Environ(), "PATH="+filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"), "RUNNER_TEMP="+dir)
			startIn(cmd, dir)
			var stdout strings.Builder
			cmd.Stdout = &stdout
			_ = cmd.Run()
			if got := cmd.ProcessState.ExitCode(); got != c.code {
				t.Errorf("the step ended with %d, want %d\n%s", got, c.code, stdout.String())
			}
			want := 2
			if c.code == 1 {
				want = 1
			}
			if n := strings.Count(stdout.String(), "Totals: "); n != want {
				t.Errorf("%d lists gave a report, want %d\n%s", n, want, stdout.String())
			}
		})
	}
}
