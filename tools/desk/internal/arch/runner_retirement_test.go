package arch_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/regression"
)

func TestMain(m *testing.M) { os.Exit(gitquiet.Run(m)) }

// Keep the guard's own fixtures out of literal searches for the retired path.
const retiredRunner = "internal/" + "cellprocess"
const formerRunner = "tools/desk/" + retiredRunner

// TestRetiredProcessReferences checks tracked worktree content, including
// non-Go consumers such as workflows and mutation manifests. The architecture
// test is independent of the original acceptance run discussed in #8905.
// regression: #8944
func TestRetiredProcessReferences(t *testing.T) {
	root, ok := repoRoot(moduleRoot(t))
	if !ok {
		t.Skip("requires the full Assay repository")
	}
	if err := checkRunnerRetirement(root); err != nil {
		t.Fatal(err)
	}
}

func checkRunnerRetirement(root string) error {
	if _, err := os.Lstat(filepath.Join(root, formerRunner)); err == nil {
		return fmt.Errorf("retired runner still present at %s", formerRunner)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	cmd := exec.Command("git", "-C", root, "grep", "--no-heading", "--no-color", "--no-column", "-anFz", "-e", retiredRunner,
		"--", ".", ":(exclude)CHANGELOG.md", ":(exclude)changelog/", ":(exclude)docs/streams/", ":(exclude)statusgen/strength_test.go")
	cmd.Env = regression.FixtureEnv("GIT_CEILING_DIRECTORIES=" + filepath.Dir(root))
	var diagnostics strings.Builder
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	if diagnostics.Len() != 0 {
		return fmt.Errorf("search for retired runner: %s", strings.TrimSpace(diagnostics.String()))
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && len(out) == 0 {
			return nil // grep found no matches
		}
		return fmt.Errorf("search for retired runner: %w", err)
	}
	var stale []string
	for _, hit := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		path, rest, ok := strings.Cut(hit, "\x00")
		number, line, hasNumber := strings.Cut(rest, "\x00")
		if !ok || !hasNumber {
			return errors.New("malformed git grep result for retired runner")
		}
		if !runnerProvenance(path, strings.TrimSuffix(line, "\r")) {
			stale = append(stale, path+":"+number)
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("stale %s reference at %s", retiredRunner, strings.Join(stale, ", "))
	}
	return nil
}

// Only explicit past-tense migration notes qualify. Never exempt a whole
// report or hide a second reference on a provenance line.
func runnerProvenance(path, line string) bool {
	if strings.Count(line, retiredRunner) != 1 {
		return false
	}
	switch path {
	case "loopadmin/README.md":
		// Check the row and its citation shape without shipping a real stream ID.
		rest, ok := strings.CutPrefix(line, "| `process/` | The one process runner, moved here from `"+formerRunner+"` ")
		return ok && regexp.MustCompile(`^\([a-z][a-z0-9-]*/26\)\. It runs one harness invocation `).MatchString(rest)
	case "tools/desk/internal/deskkit/forge_surface_test.go":
		return line == "// (loopadmin/process, moved from "+retiredRunner+", #5492)."
	}
	if !strings.HasPrefix(path, "docs/reports/") || !strings.HasSuffix(path, ".md") {
		return false
	}
	return strings.Contains(line, "`loopadmin/process` `Runner` (moved from `"+formerRunner+"`)") ||
		strings.Contains(line, "The brief names `"+formerRunner+"`. That package has since moved into `loopadmin/process`")
}

// regression: #8944
func TestRunnerRetirementControls(t *testing.T) {
	root := t.TempDir()
	template := gitquiet.TemplateDir(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = regression.FixtureEnv("GIT_TEMPLATE_DIR="+template, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	requireError := func(want string) {
		t.Helper()
		err := checkRunnerRetirement(root)
		if want == "" && err == nil {
			return
		}
		if want == "" || err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("wanted %q, got %v", want, err)
		}
	}
	requireError("search for retired runner")
	git("init", "-q")
	requireError("")
	const readme = "| `process/` | The one process runner, moved here from `" + formerRunner + "` (example-stream/26). It runs one harness invocation per group. "
	const report = "docs/reports/new/pilot.md"
	const moved = "`loopadmin/process` `Runner` (moved from `" + formerRunner + "`)"
	const note = "The brief names `" + formerRunner + "`. That package has since moved into `loopadmin/process`"
	for _, tc := range []struct {
		path, text string
		historical bool
	}{
		{report, moved + "\n" + note, true},
		{report, moved + " and use " + formerRunner, false},
		{report, note + "\nUse " + formerRunner, false},
		{report, "Use " + formerRunner, false},
		{"docs/current.md", moved, false},
		{"tools/go-analysis/baseline.txt", formerRunner, false},
		{"tools/ci-load/shards.json", formerRunner, false},
		{"docs/streams/archive/provenance.md", formerRunner, true},
		{"docs/reports/new/run.sh", moved, false},
		{"tools/desk/internal/cellscratch/mutations.json", formerRunner, false},
		{".github/workflows/check.yml", formerRunner, false},
		{"pkg/run.go", "import \"" + formerRunner + "\"", false},
		{"loopadmin/README.md", readme, true},
		{"loopadmin/README.md", readme + formerRunner, false},
		{"loopadmin/README.md", strings.Replace(readme, "example-stream/26", "missing", 1), false},
		{"tools/desk/internal/deskkit/forge_surface_test.go", "// (loopadmin/process, moved from " + retiredRunner + ", #5492).\n" + retiredRunner, false},
	} {
		file := filepath.Join(root, tc.path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(tc.text+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		git("add", "--", tc.path)
		if tc.historical {
			requireError("")
		} else {
			requireError(tc.path + ":")
		}
		if err := os.WriteFile(file, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	requireError("")
	if err := os.MkdirAll(filepath.Join(root, formerRunner), 0755); err != nil {
		t.Fatal(err)
	}
	requireError("retired runner still present")
}
