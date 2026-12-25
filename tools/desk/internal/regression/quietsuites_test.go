package regression

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoCreateRE matches a line that creates a git repository: `git init` or `git clone`, through
// the real-git variable a spying suite keeps, or as a Python argument list.
var repoCreateRE = regexp.MustCompile(`(?:\bgit|"\$REALGIT")(?:\s+-[cC]\s+\S+)*\s+(?:init|clone)\s|'git',\s*'(?:init|clone)'`)

var (
	repoCommitRE  = regexp.MustCompile(`(?:\bgit|"\$REALGIT")\s.*\bcommit\s|'commit'`)
	noAutoMaintRE = regexp.MustCompile(`maintenance\.auto[' ,]+false\b`)
	noAutoGCRE    = regexp.MustCompile(`gc\.auto[' ,]+0\b`)
)

// noisyRepoFaults returns file:line for every repository src creates that can still start
// automatic maintenance: no `quiet_git` call stands above it, and its own config does not get
// both keys before the next commit or the next repository.
func noisyRepoFaults(name string, src []byte) []string {
	var faults []string
	open, maint, gc := 0, false, false
	flush := func() {
		if open > 0 && (!maint || !gc) {
			faults = append(faults, fmt.Sprintf("%s:%d: creates a repository with automatic maintenance on; call quiet_git (tools/cellctl/tests/quiet-git.sh) first", name, open))
		}
		open = 0
	}
	for i, line := range strings.Split(string(src), "\n") {
		code := strings.TrimSpace(line)
		if strings.HasPrefix(code, "#") {
			continue
		}
		if strings.HasPrefix(code, "quiet_git ") {
			break // the template covers every repository created from here on
		}
		if repoCreateRE.MatchString(line) {
			flush()
			open, maint, gc = i+1, false, false
			continue
		}
		maint = maint || noAutoMaintRE.MatchString(line)
		gc = gc || noAutoGCRE.MatchString(line)
		if repoCommitRE.MatchString(line) {
			flush()
		}
	}
	flush()
	return faults
}

// TestCellctlSuitesQuiet is the class guard for a tools/cellctl/tests script whose repository
// keeps git's automatic maintenance on. `git commit`, `fetch` and a push into a local remote
// fork a detached `git maintenance run --auto` that keeps writing inside .git, so a script that
// then copies or removes the tree fails after its assertions held. A planted control keeps the
// matcher honest.
// regression: #9740
func TestCellctlSuitesQuiet(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "cellctl", "tests")
	creators := 0
	for _, pattern := range []string{"*.sh", "*.py"} {
		files, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if repoCreateRE.Match(src) {
				creators++
			}
			if faults := noisyRepoFaults(filepath.Base(file), src); len(faults) > 0 {
				t.Errorf("%s", strings.Join(faults, "\n"))
			}
		}
	}
	if creators < 18 {
		t.Errorf("found %d scripts creating a repository in %s, want at least 18", creators, dir)
	}
	planted := strings.Join([]string{
		`git init -q --bare "$T/origin.git"`,            // 1: nothing set
		`"$REALGIT" clone -q "$T/origin.git" "$T/seed"`, // 2: one key only
		`git -C "$T/seed" config maintenance.auto false`,
		`git -C "$T/seed" commit -qm x`,
		`git -C "$T/seed" config gc.auto 0`, // too late for line 2
		`git init -q "$T/repo"`,             // 6: both keys, in time
		`git -C "$T/repo" config maintenance.auto false`,
		`git -C "$T/repo" config gc.auto 0`,
		`git -C "$T/repo" commit -qm x`,
		`# git init -q "$T/comment"`,
		`subprocess.run(['git','init','-q',str(repo)])`, // 11: nothing set
		`quiet_git "$T"`,
		`git init -q "$T/covered"`,
	}, "\n")
	got := strings.Join(noisyRepoFaults("plant.sh", []byte(planted)), "\n")
	if strings.Count(got, "\n") != 2 || !strings.Contains(got, "plant.sh:1:") || !strings.Contains(got, "plant.sh:2:") || !strings.Contains(got, "plant.sh:11:") {
		t.Errorf("planted controls: want exactly lines 1, 2 and 11 flagged, got:\n%s", got)
	}
}

// TestQuietGitHelper holds quiet-git.sh to what TestCellctlSuitesQuiet trusts it for: after
// quiet_git, a bare init and a clone each report both keys in their OWN config.
// regression: #9740
func TestQuietGitHelper(t *testing.T) {
	skipWindowsShellFixture(t)
	bash := requireBash(t)
	helper, err := filepath.Abs("../../../cellctl/tests/quiet-git.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// FixtureEnv drops every inherited GIT_*, GIT_TEMPLATE_DIR included, so only quiet_git sets it.
	env := []string{"HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "KUBECONFIG=/dev/null"}
	cmd := exec.Command(bash, "-c", `set -euo pipefail; source "$1"; quiet_git "$2"; git init -q --bare "$2/bare.git"; git clone -q "$2/bare.git" "$2/clone" 2>/dev/null`, "bash", helper, dir)
	cmd.Env = FixtureEnv(env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("quiet_git: %v\n%s", err, out)
	}
	for _, repo := range []string{"bare.git", "clone"} {
		for key, want := range map[string]string{"maintenance.auto": "false", "gc.auto": "0"} {
			get := exec.Command("git", "-C", filepath.Join(dir, repo), "config", "--local", "--default", "missing", "--get", key)
			get.Env = FixtureEnv(env...)
			out, err := get.CombinedOutput()
			if got := strings.TrimSpace(string(out)); err != nil || got != want {
				t.Errorf("%s: %s = %q (%v), want %s", repo, key, got, err, want)
			}
		}
	}
}
