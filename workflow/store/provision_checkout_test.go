package store_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #5749
//
// The mutation script writes faults into production sources, so it must refuse
// a primary checkout (and any layout it cannot verify) before touching a file,
// while a linked worktree, branch or detached, still reaches its next screen.
// The test never supplies a database DSN beyond a placeholder that is never
// opened, and plants no fault.
func TestProvisionCheckoutGuard(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("requires python3:", err)
	}
	script, err := os.ReadFile("testdata/provision_mutations.py")
	if err != nil {
		t.Fatal(err)
	}
	// No home directory is set: git's global and system config are pinned off
	// above, and leaving HOME out keeps every per-user file out of reach without
	// moving HOME (which the go telemetry class guard would rightly flag).
	env := []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "KUBECONFIG=" + os.DevNull, "PATH=" + os.Getenv("PATH")}

	for _, tc := range []struct{ layout, want string }{
		{"primary", "linked worktree required"},
		{"separate-git-dir", "linked worktree required"},
		{"invalid-git-file", "linked worktree required"},
		{"linked-branch", "explicit disposable test DSN required"},
		{"linked-detached", "explicit disposable test DSN required"},
		{"linked-dirty", "faulted files must be unmodified"},
	} {
		t.Run(tc.layout, func(t *testing.T) {
			root := t.TempDir()
			primary := filepath.Join(root, "primary")
			if err := os.Mkdir(primary, 0700); err != nil {
				t.Fatal(err)
			}
			git := func(dir string, args ...string) string {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir, cmd.Env = dir, env
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("fixture git %v: %v\n%s", args, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			init := []string{"init", "--quiet"}
			if tc.layout == "separate-git-dir" {
				init = append(init, "--separate-git-dir", filepath.Join(root, "separate"))
			}
			git(primary, init...)
			commit := func(message string) {
				git(primary, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid",
					"-c", "commit.gpgsign=false", "commit", "--quiet", "--allow-empty", "-m", message)
			}
			commit("base")
			base := git(primary, "rev-parse", "HEAD")
			commit("delivery")
			delivery := git(primary, "rev-parse", "HEAD")

			checkout := primary
			switch tc.layout {
			case "linked-detached":
				checkout = filepath.Join(root, "linked")
				git(primary, "worktree", "add", "--quiet", "--detach", checkout, "HEAD")
			case "linked-branch", "linked-dirty":
				checkout = filepath.Join(root, "linked")
				git(primary, "worktree", "add", "--quiet", "-b", "fixture-branch", checkout, "HEAD")
			case "invalid-git-file":
				checkout = filepath.Join(root, "invalid")
				if err := os.Mkdir(checkout, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(checkout, ".git"), []byte("gitdir: missing\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(checkout, "workflow", "store", "testdata", "provision_mutations.py")
			marker := filepath.Join(checkout, "workflow", "store", "refresh_provision.go")
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			before := []byte("fixture source must remain untouched\n")
			for name, data := range map[string][]byte{path: script, marker: before} {
				if err := os.WriteFile(name, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(python, path, "--delivery", delivery, "--base", base)
			cmd.Dir, cmd.Env = checkout, env
			if tc.layout == "linked-dirty" {
				// The untracked fault target must stop the run before any fixture opens.
				cmd.Env = append(append([]string{}, env...), "ASSAY_TEST_POSTGRES_DSN=placeholder-never-opened")
			}
			out, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(out, []byte(tc.want)) {
				t.Fatalf("wanted refusal %q, got %v\n%s", tc.want, err, out)
			}
			for name, expected := range map[string][]byte{path: script, marker: before} {
				if actual, err := os.ReadFile(name); err != nil || !bytes.Equal(actual, expected) {
					t.Fatalf("preflight changed %s: %v", name, err)
				}
			}
		})
	}
}
