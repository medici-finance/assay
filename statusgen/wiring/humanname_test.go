package wiring

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// mapShellReadRe matches a shell expansion of either name:login map: `$ASSAY_HUMAN_LOGIN_MAP`
// or `${ASSAY_HUMAN_LOGIN_MAP...}`. The env mapping `${{ vars.ASSAY_HUMAN_LOGIN_MAP }}` is not
// one, and neither is a comment naming the variable.
var mapShellReadRe = regexp.MustCompile(`\$\{?ASSAY_(?:FORMER_)?HUMAN_LOGIN_MAP\b`)

// workflowMapReads returns the lines of a workflow file that read a name:login map in shell.
func workflowMapReads(text string) []string {
	var hits []string
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if mapShellReadRe.MatchString(line) {
			hits = append(hits, strings.TrimSpace(line)+" (line "+strconv.Itoa(i+1)+")")
		}
	}
	return hits
}

// TestHumanNameWorkflowGuard closes the class: no workflow, live or staged, parses a
// name:login map in its own shell.
// regression: #8602
func TestHumanNameWorkflowGuard(t *testing.T) {
	var files []string
	for _, dir := range []string{"../.github/workflows", "../ci/staged-workflows"} {
		m, err := filepath.Glob(filepath.Join(dir, "*.yml"))
		if err != nil || len(m) == 0 {
			t.Fatalf("could-not-check: no workflow files under %s (%v)", dir, err)
		}
		files = append(files, m...)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		if hits := workflowMapReads(string(raw)); len(hits) > 0 {
			t.Errorf("%s parses a name:login map in shell; resolve names with `statusgen human-name` instead:\n  %s",
				f, strings.Join(hits, "\n  "))
		}
	}
}

// TestHumanNameGuardPlant is the guard's positive control: the shell loop this change removed
// is flagged, and the env mapping every workflow carries is not.
func TestHumanNameGuardPlant(t *testing.T) {
	planted := `          ASSAY_HUMAN_LOGIN_MAP: ${{ vars.ASSAY_HUMAN_LOGIN_MAP }}
            # ASSAY_HUMAN_LOGIN_MAP is read by statusgen
            for entry in $(printf '%s' "${ASSAY_HUMAN_LOGIN_MAP:-}" | tr ',;' '  '); do
            echo "$ASSAY_FORMER_HUMAN_LOGIN_MAP"
`
	hits := workflowMapReads(planted)
	if len(hits) != 2 || !strings.Contains(hits[0], "line 3") || !strings.Contains(hits[1], "line 4") {
		t.Fatalf("guard flagged %q, want exactly the two shell reads on lines 3 and 4", hits)
	}
}

// TestCorroborateFilter: a change that adds or alters a ruling, a decision record or a finding is
// judged by the guard built from main; other changes skip it.
func TestCorroborateFilter(t *testing.T) {
	brief := func(extra string) string {
		return "---\nbrief: s/18\ntitle: Brief 18\n" + extra + "---\n\n# Brief 18\n"
	}
	const ruled = "decision-issue: 41\nruling: https://github.com/example-org/example-repo/issues/41#issuecomment-1\n"
	const path, archived, dr = "docs/streams/s/brief-18-x.md", "docs/archive/s/done/brief-1.md", "docs/streams/decisions/DR-example-ruling-rec.md"
	base := map[string]string{path: brief("decision-issue: 41\n")}
	for _, tc := range []struct {
		name       string
		base, head map[string]string
		want       bool
	}{
		{"decision record added", base, map[string]string{dr: "---\nid: DR-example-ruling-rec\n---\n"}, true},
		{"brief ruling added", base, map[string]string{path: brief(ruled)}, true},
		{"decision issue changed, same ruling", map[string]string{path: brief(ruled)},
			map[string]string{path: brief(strings.Replace(ruled, "decision-issue: 41", "decision-issue: 42", 1))}, true},
		{"archived brief ruling added", map[string]string{archived: brief("decision-issue: 41\n")}, map[string]string{archived: brief(ruled)}, true},
		{"findings entry", base, map[string]string{"docs/streams/findings/F-example.md": "x\n"}, true},
		{"brief edit without a ruling", base, map[string]string{path: brief("decision-issue: 41\nwave-note: x\n")}, true},
		{"unrelated file", base, map[string]string{"README.md": "x\n"}, false},
	} {
		if code, out, ran := runCorroborate(t, tc.base, tc.head); code != 0 || ran != tc.want {
			t.Errorf("%s: exit %d, guard ran = %v, want %v:\n%s", tc.name, code, ran, tc.want, out)
		}
	}
}

func runCorroborate(t *testing.T, base, head map[string]string) (int, string, bool) {
	t.Helper()
	requireTool(t, "bash")
	root, tmp := t.TempDir(), t.TempDir()
	runGit(t, root, "init", "-q", "-b", "main")
	for _, files := range []map[string]string{base, head} {
		for p, body := range files {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err != nil {
				t.Fatal(err)
			}
			putFile(t, filepath.Join(root, p), body)
		}
		runGit(t, root, "add", "-A")
		runGit(t, root, "commit", "-q", "--allow-empty", "-m", "a change")
	}
	ran, bin := filepath.Join(tmp, "guard-ran"), filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{filepath.Join(bin, "statusgen-base"): "echo ran > '" + ran + "'", filepath.Join(bin, "gh"): "echo main"} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := ""
	for _, st := range stagedWorkflow(t).Jobs["corroborate"].Steps {
		if strings.Contains(st.Run, "--corroborate --base HEAD^1 --pr") {
			script = st.Run
		}
	}
	if script == "" {
		t.Fatalf("%s: jobs.corroborate has no --corroborate step", reconcileWorkflowPath())
	}
	cmd := exec.Command("bash", scriptFile(t, script))
	cmd.Dir = root
	cmd.Env = append(scrubbedEnv(), "RUNNER_TEMP="+tmp, "PR_NUMBER=7", "BASE_REF=main",
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		t.Fatal(err)
	}
	_, statErr := os.Stat(ran)
	return cmd.ProcessState.ExitCode(), string(out), statErr == nil
}
