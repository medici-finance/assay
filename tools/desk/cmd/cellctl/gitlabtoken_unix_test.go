//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The owner's GitLab token in the launching shell reaches nothing that cellctl starts:
// not the harness of a role window, on any path it is started from, and not the cockpit, whose
// server would hand it to every later window.
func TestInheritedGitLabTokenReachesNoDesk(t *testing.T) {
	const token = "GITLAB_TOKEN=fixture-owner-token"
	const record = `echo "$(basename "$0") $1 token=${GITLAB_TOKEN-none} keep=${KEEP_PROBE-none}" >> `

	for _, kind := range []string{"house", "k8s"} {
		t.Run("window-"+kind, func(t *testing.T) {
			f := newPolicyFixture(t, "2.1.278")
			f.prepareLocalLaunch(t)
			f.plainCell(t, "CELL_KIND="+kind)
			seen := filepath.Join(t.TempDir(), "seen")
			script := "#!/bin/sh\n" + record + cockpitQuote(seen) + "\ncase \"$1\" in --version) echo '2.1.278 (stub)';; esac\n"
			if err := os.WriteFile(filepath.Join(f.binDir, "claude"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			r := f.run(t, []string{"CELLCTL_DESKWT=0", token, "KEEP_PROBE=yes"}, "desk", "example", "worker-desk")
			if r.code != 0 {
				t.Fatalf("launch: %+v", r)
			}
			// The last call is the window itself, not the version or plugin probe before it.
			calls := assertNoGitLabToken(t, seen)
			if last := calls[len(calls)-1]; strings.HasPrefix(last, "claude --version") || strings.HasPrefix(last, "claude plugin") {
				t.Fatalf("the window was never started: %q", calls)
			}
		})
	}

	t.Run("cockpit", func(t *testing.T) {
		f := newRepairFixture(t)
		f.writeCellEnv(t, "ROLES=the-desk\n")
		bin := t.TempDir()
		seen := filepath.Join(bin, "seen")
		script := "#!/bin/sh\n" + record + cockpitQuote(seen) + "\ncase \"$1\" in has-session) exit 1;; esac\n"
		if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		// The stub never starts the role, so up reports it failed. Only the environment counts here.
		r := f.run(t, []string{"PATH=" + bin + ":/usr/bin:/bin", token, "KEEP_PROBE=yes"},
			"up", "example", "--cockpit", "tmux", "--no-attach", "--lease-wait", "1s")
		if calls := assertNoGitLabToken(t, seen); !strings.Contains(strings.Join(calls, "\n"), "tmux new-session") {
			t.Fatalf("no window was opened: %q\n%+v", calls, r)
		}
	})
}

// assertNoGitLabToken fails when a recorded call held the token. KEEP_PROBE proves that the
// recording works and that the rest of the shell still arrives.
func assertNoGitLabToken(t *testing.T, seen string) []string {
	t.Helper()
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatalf("nothing was started: %v", err)
	}
	calls := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, c := range calls {
		if !strings.HasSuffix(c, " token=none keep=yes") {
			t.Errorf("started with the wrong environment: %q", c)
		}
	}
	return calls
}
