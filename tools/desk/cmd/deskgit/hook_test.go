package main

import (
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #8684
func TestPushGuardBeforeToken(t *testing.T) {
	for _, stop := range []bool{true, false} {
		work := newRepo(t, allowedSlug)
		onBranch(t, work, "guarded")
		withEnv(t, work)
		called := asWorker(t)
		t.Setenv("GH_TOKEN", fixtureToken)
		dir := t.TempDir()
		mustGit(t, work, "config", "core.hooksPath", dir)
		hook := "#!/bin/sh\nread ref sha dest old || exit 9\nprintf '%s %s %s %s\\n' \"$ref\" \"$dest\" \"$DESKGIT_TOKEN\" \"$GH_TOKEN\" >>\"$HOME/guard\"\necho fixture-guard-output >&2\n"
		if stop {
			hook += "exit 2\n"
		}
		if err := os.WriteFile(filepath.Join(dir, "pre-push"), []byte(hook), 0700); err != nil {
			t.Fatal(err)
		}
		code := run([]string{"push", "--as", "worker"})
		if (stop && (code != deskkit.ExitRefused || *called)) || (!stop && (code != 0 || !*called)) {
			t.Fatalf("stop=%v exit=%d read=%v", stop, code, *called)
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "guard"))
		if err != nil || string(data) != "refs/heads/guarded refs/heads/guarded  \n" {
			t.Fatalf("guard input, count or environment changed: %v", err)
		}
		for _, row := range readAudit(t) {
			if strings.Contains(row.Detail, "fixture-guard-output") || strings.Contains(row.Detail, fixtureToken) {
				t.Fatal("audit contains guard output or credential")
			}
		}
	}
}
