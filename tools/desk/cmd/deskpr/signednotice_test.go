package main

// The signed-commit notice (#9738). A signature is planted by writing the commit object with
// a signature header directly: no signer runs and no key on this host is read.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const signedNoticeMark = "signed-commit: NOTICE"

// signTip rewrites the branch tip as the same commit carrying a placeholder signature.
func signTip(t *testing.T, work string) {
	t.Helper()
	read := exec.Command("git", "-C", work, "cat-file", "commit", "HEAD")
	raw, err := read.Output()
	if err != nil {
		t.Fatalf("cat-file: %v", err)
	}
	header, message, ok := strings.Cut(string(raw), "\n\n")
	if !ok {
		t.Fatal("commit object has no message separator")
	}
	sig := "gpgsig -----BEGIN PGP SIGNATURE-----\n \n placeholder\n -----END PGP SIGNATURE-----"
	write := exec.Command("git", "-C", work, "hash-object", "-t", "commit", "-w", "--stdin")
	write.Stdin = strings.NewReader(header + "\n" + sig + "\n\n" + message)
	sha, err := write.Output()
	if err != nil {
		t.Fatalf("hash-object: %v", err)
	}
	mustGit(t, work, "update-ref", "HEAD", strings.TrimSpace(string(sha)))
}

// noticeArgs are the verb paths that reach a push, or check what one would publish.
var noticeArgs = []struct {
	name   string
	openPR bool
	args   []string
}{
	{"create", false, []string{"create", "--title", "add feature", "--body-min", "Brief: fixture/01\nbody"}},
	{"create check", false, []string{"create", "--check", "--title", "add feature", "--body-min", "Brief: fixture/01\nbody"}},
	{"update", true, []string{"update"}},
	{"update check", true, []string{"update", "--check"}},
}

// runNotice runs one verb path over a tip authored by email, signed or not.
func runNotice(t *testing.T, openPR, signed bool, email string, args []string) string {
	t.Helper()
	work := newBaseFixture(t)
	withEnv(t, work)
	if openPR {
		t.Setenv("FAKEGH_LIST_HAS_PR", "1")
	}
	reauthorTip(t, work, "Fixture Author", email)
	if signed {
		signTip(t, work)
	}
	rc := -1
	stderr := captureStderr(t, func() { rc = run(args) })
	if rc != deskkit.ExitOK {
		t.Fatalf("run %v rc = %d, want 0 (the notice never refuses)\n%s", args, rc, stderr)
	}
	return stderr
}

// regression: #9738
func TestSignedAppCommitNoticed(t *testing.T) {
	for _, c := range noticeArgs {
		t.Run(c.name, func(t *testing.T) {
			stderr := runNotice(t, c.openPR, true, prWorkerEmail, c.args)
			if n := strings.Count(stderr, signedNoticeMark); n != 1 {
				t.Fatalf("notice printed %d times, want once:\n%s", n, stderr)
			}
		})
	}
}

func TestSignedNoticeStaysSilent(t *testing.T) {
	for _, c := range noticeArgs {
		for _, tip := range []struct {
			name, email string
			signed      bool
		}{
			{"unsigned App", prWorkerEmail, false},
			{"signed person", "person@example.com", true},
		} {
			t.Run(c.name+"/"+tip.name, func(t *testing.T) {
				stderr := runNotice(t, c.openPR, tip.signed, tip.email, c.args)
				if strings.Contains(stderr, "signed-commit:") {
					t.Fatalf("want no signed-commit line:\n%s", stderr)
				}
			})
		}
	}
}

// A host that sets log.showSignature makes git write verifier output into `git log` output,
// ahead of the commit name. The verifier here is a script: no signer or keyring is used.
//
// regression: #9738
func TestSignedNoticeShowSignature(t *testing.T) {
	work := newBaseFixture(t)
	withEnv(t, work)
	verifier := filepath.Join(t.TempDir(), "verifier")
	if err := os.WriteFile(verifier, []byte("#!/bin/sh\necho 'placeholder verifier output' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write verifier: %v", err)
	}
	mustGit(t, work, "config", "gpg.program", verifier)
	mustGit(t, work, "config", "log.showSignature", "true")
	reauthorTip(t, work, "Fixture Author", prWorkerEmail)
	signTip(t, work)
	rc := -1
	stderr := captureStderr(t, func() { rc = run([]string{"update", "--check"}) })
	if rc != deskkit.ExitOK || !strings.Contains(stderr, signedNoticeMark) {
		t.Fatalf("rc = %d, want 0 with the notice:\n%s", rc, stderr)
	}
}
