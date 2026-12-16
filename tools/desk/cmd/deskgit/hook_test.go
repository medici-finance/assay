package main

import (
	"errors"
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
		hook := "#!/bin/sh\n[ \"$DESKPUSHGUARD_REQUIRE_LOOKUP\" = 1 ] || exit 8\nread ref sha dest old || exit 9\nprintf '%s %s %s %s\\n' \"$ref\" \"$dest\" \"$DESKGIT_TOKEN\" \"$GH_TOKEN\" >>\"$HOME/guard\"\necho fixture-guard-output >&2\n"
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

// regression: #8684
func TestPushFailureDiagnostic(t *testing.T) {
	raw := errors.New("Password for 'http://fixture@127.0.0.1:8080': ignored")
	if got := pushFailure("", raw); !strings.Contains(got, deskkit.RedactRemoteUserinfo("http://fixture@127.0.0.1:8080")) || strings.Contains(got, "fixture") {
		t.Fatalf("unexpected prompt diagnostic: %s", got)
	}
	for detail, want := range map[string]string{
		"fatal: could not read Password for 'http://corpuser@127.0.0.1:8080': terminal prompts disabled": "Password for 'http://<redacted>@127.0.0.1:8080'",
		"remote rejected (protected branch)": "protected branch",
		"non-fast-forward":                   "non-fast-forward",
	} {
		err := errors.New(deskkit.RedactRemoteUserinfo(detail + " private-fixture"))
		if got := pushFailure("", err); !strings.Contains(got, want) || strings.Contains(got, "private-fixture") || strings.Contains(got, "corpuser") {
			t.Fatalf("unexpected push diagnostic: %s", got)
		}
	}
}
