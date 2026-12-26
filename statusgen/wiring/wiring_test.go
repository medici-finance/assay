// Package wiring tests what stands around the statusgen binary: the workflows and shell scripts
// that call it and the entrypoints of the verify-runner image. It has no code of its own.
package wiring

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet"
	"github.com/medici-finance/assay/statusgen/scaffold"
)

// TestMain works in statusgen/, where the scripts stand, and drops what a runner or a desk session
// would add to the answers.
func TestMain(m *testing.M) {
	if os.Getenv(forgeFile) != "" {
		os.Exit(answerAsForge(os.Args[1:]))
	}
	if err := os.Chdir(".."); err != nil {
		panic(err)
	}
	for _, k := range []string{"GITHUB_ACTIONS", "GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH", "DESK_LOOP", "DESK_ROOTS"} {
		if err := os.Unsetenv(k); err != nil {
			panic(err)
		}
	}
	os.Exit(gitquiet.Run(m))
}

// jobFile is the CI file `statusgen init` writes for the forge.
func jobFile(t *testing.T, forge, path string) string {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init", "-q")
	if code := (scaffold.Init{Root: root, Forge: forge, Version: "v1.0.0", Out: t.Output(), Err: t.Output()}).Run(); code != 0 {
		t.Fatalf("init --forge %s: exit %d", forge, code)
	}
	return getFile(t, filepath.Join(root, path))
}

func initWorkflow(t *testing.T) string {
	return jobFile(t, "github", ".github/workflows/assay-statusgen.yml")
}

func initGitlabCI(t *testing.T) string { return jobFile(t, "gitlab", ".gitlab-ci.yml") }

func putFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// putBuilt writes a stand-in where the jobs build that program: in a folder of its own under temp.
func putBuilt(t *testing.T, temp, name, body string) {
	t.Helper()
	path := filepath.Join(temp, "bin", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func getFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(raw)
}

// runGit runs git with no configuration but the repository's own.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// The init templates carry their own copies of the scripts the workflows source.
func TestScaffoldCarriesTheSameScripts(t *testing.T) {
	if getFile(t, "pushcred.sh") != getFile(t, "scaffold/files/pushcred.sh") {
		t.Error("statusgen/pushcred.sh and the copy statusgen init embeds differ")
	}
}
