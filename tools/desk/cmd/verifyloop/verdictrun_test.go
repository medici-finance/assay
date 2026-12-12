package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// writeTestKey generates a fresh RSA key, writes its PKCS#1 PEM to a temp file, and returns
// the path plus the matching public key for verification.
func writeTestKey(t *testing.T) (pemPath string, pub *rsa.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: der})
	pemPath = filepath.Join(t.TempDir(), "verifier-app.pem")
	if err := os.WriteFile(pemPath, pemBytes, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return pemPath, &key.PublicKey
}

// --- Row 1: payload composition + FAIL row inclusion + provenance digest -----

func TestComposePayloadIncludesFailRowsAndStampsProvenance(t *testing.T) {
	ts := time.Date(2026, 8, 17, 20, 30, 0, 0, time.UTC)
	meta := sessionMeta{ID: "wd-demo", Runner: "assay-verifier-app[bot]"}
	rows := []rowResult{
		{BriefPath: "docs/streams/demo/brief-01.md", Row: 1, Class: "check:ci", Command: "go test ./...", Exit: 0, Output: "ok\n"},
		{BriefPath: "docs/streams/demo/brief-02.md", Row: 2, Class: "check", Command: "false", Exit: 1, Output: "FAIL: boom\n"},
	}
	p := composePayload("medici-finance/assay", "deadbeef", ts, meta, rows)

	if p.Schema != deskkit.VerdictSchemaVersion {
		t.Fatalf("schema = %q, want %q", p.Schema, deskkit.VerdictSchemaVersion)
	}
	if len(p.Entries) != 2 {
		t.Fatalf("entries = %d, want 2 (FAIL rows are INCLUDED, not dropped)", len(p.Entries))
	}
	if p.Entries[0].Result != loopengine.VerdictPass {
		t.Fatalf("row 1 result = %q, want PASS", p.Entries[0].Result)
	}
	if p.Entries[1].Result != loopengine.VerdictFail {
		t.Fatalf("row 2 result = %q, want FAIL (the verdict carries the failure)", p.Entries[1].Result)
	}
	// Provenance digest is the engine's sha256 of the RAW transcript it received.
	want := sha256.Sum256([]byte("FAIL: boom\n"))
	if got := p.Entries[1].Session.TranscriptSHA256; got != hex.EncodeToString(want[:]) {
		t.Fatalf("transcript_sha256 = %q, want %q", got, hex.EncodeToString(want[:]))
	}
	if p.Entries[1].Session.Runner != meta.Runner {
		t.Fatalf("session runner = %q, want %q", p.Entries[1].Session.Runner, meta.Runner)
	}
}

// --- Row 2: dry-run body verifies; one flipped byte then refuses -------------

func TestSignedBodyVerifiesAndTamperRefuses(t *testing.T) {
	pemPath, pub := writeTestKey(t)
	p := composePayload("medici-finance/assay", "cafe1234", time.Now(),
		sessionMeta{ID: "s", Runner: "r"},
		[]rowResult{{BriefPath: "b.md", Row: 1, Class: "check:ci", Command: "true", Exit: 0, Output: "ok"}})

	body, err := signPayload(p, pemPath)
	if err != nil {
		t.Fatalf("signPayload: %v", err)
	}
	if state, msg := deskkit.VerifyVerdictBody(body, pub); state != deskkit.VerdictVerified {
		t.Fatalf("VerifyVerdictBody(untampered) = %v (%s), want Verified", state, msg)
	}

	// Flip one byte of the logical payload (PASS -> FAIL) and the signature must refuse.
	tampered := strings.Replace(body, `"result":"PASS"`, `"result":"FAIL"`, 1)
	if tampered == body {
		t.Fatalf("test setup: could not find the result field to flip in the body")
	}
	if state, msg := deskkit.VerifyVerdictBody(tampered, pub); state != deskkit.VerdictRefused {
		t.Fatalf("VerifyVerdictBody(tampered) = %v (%s), want Refused", state, msg)
	}
}

// signPayload marshals the payload, canonicalises it, signs the SHA-256 of the canonical
// bytes (RS256) with the verifier private key at pemPath, and returns the assembled
// issue-body block (fenced canonical payload + HTML-comment signature trailer). It reuses
// the deskkit verdict primitives verbatim so signing and verifying share one canonical form.
func signPayload(p verdictPayload, pemPath string) (string, error) {
	canonical, err := canonicalPayloadBytes(p)
	if err != nil {
		return "", err
	}
	keyPEM, err := os.ReadFile(pemPath)
	if err != nil {
		return "", fmt.Errorf("cannot read verifier key at %s: %w", pemPath, err)
	}
	key, err := deskkit.ParseRSAPrivateKeyPEM(keyPEM)
	if err != nil {
		return "", fmt.Errorf("%w (%s)", err, pemPath)
	}
	sig, err := deskkit.SignVerdictCanonical(canonical, key)
	if err != nil {
		return "", err
	}
	return deskkit.AssembleVerdictBody(canonical, sig), nil
}

// regression: #8684
func TestRunnerRequiresUnsignedOutput(t *testing.T) {
	for _, args := range [][]string{nil, {"--dry-run"}, {"--pem", "unused"}, {"--window", "1m"}, {"--unsigned-out="}} {
		if _, err := parseVerdictFlags(args); deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
			t.Fatalf("expected refusal for %q", args)
		}
	}
	r := &recExec{}
	if err := runVerdict(verdictRunConfig{root: demoRoot(t), exec: r.run}); deskkit.ExitCodeOf(err) != deskkit.ExitRefused || r.calls != 0 {
		t.Fatal("ran rows without unsigned output")
	}
}

// The ordinary Linux shards may have no bubblewrap. They must observe the
// same explicit refusal for every runnable row. Set
// ASSAY_REQUIRE_BWRAP=1 on Linux to require the sandbox success path.
func rowIsolationRefused(t *testing.T, exit int, out string) bool {
	t.Helper()
	if !testfixture.MissingBubblewrap(t) {
		return false
	}
	if exit != couldNotRunExit || !strings.Contains(out, "cannot isolate verifier row") {
		t.Fatalf("expected missing isolation refusal, got %d %q", exit, out)
	}
	return true
}

// regression: #8684
func TestRowExecOfflineHome(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "signing-fixture")
	if err := os.WriteFile(outside, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VERIFIER_PEM", outside)
	t.Setenv("GITLAB_TOKEN", "fixture")
	exit, out := shellExec(root, fmt.Sprintf(`test -z "$VERIFIER_PEM$GITLAB_TOKEN" && test "$GOPROXY" = off && test ! -r '%s' && echo isolated`, outside))
	if rowIsolationRefused(t, exit, out) {
		return
	}
	if exit != 0 || out != "isolated\n" {
		t.Fatalf("row isolation failed: %d %q", exit, out)
	}
}

// verdictFenceTagLiteral is the fenced-block opener the signed body carries.
const verdictFenceTagLiteral = "```verdict-payload"

// fakeExec is a deterministic rowExec: `true`/anything-0 → exit 0, `false` → exit 1. No real
// shell, so the batch/payload/sign path is exercised hermetically.
func fakeExec(root, command string) (int, string) {
	if strings.TrimSpace(command) == "false" {
		return 1, "boom\n"
	}
	return 0, "ok\n"
}

// demoRoot builds a controlled repo tree: one stream with an implemented brief whose Verify
// table has a check:ci row, a check row, and a gate:model row (the last skipped by the runner).
func demoRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	readme := "---\nstream: demo\n---\n\n" +
		"| # | status | verified | reviewed |\n" +
		"|---|--------|----------|----------|\n" +
		"| 01 | implemented | — | — |\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	brief := "---\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n\n" +
		"## Verify\n\n" +
		"| # | Class | Command | Expect |\n" +
		"|---|-------|---------|--------|\n" +
		"| 1 | check:ci | true | exit 0 |\n" +
		"| 2 | check | false | exit non-zero |\n" +
		"| 3 | gate:model | a model judges | ok |\n\n" +
		"## Evidence\n<!-- appended at implementation time -->\n"
	if err := os.WriteFile(filepath.Join(dir, "brief-01-demo.md"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// regression: #4823
// TestRowExecGitEnv: a Verify row runs real git under the declared verifier Git
// environment: a present key is found, a --worktree write succeeds, and nothing the
// launch must remove is inherited.
func TestRowExecGitEnv(t *testing.T) {
	repo, _ := gitEnvRepo(t)
	inheritBadGitEnv(t)
	exit, out := shellExec(repo, gitEnvProbe)
	if rowIsolationRefused(t, exit, out) {
		return
	}
	if exit != 0 || out != gitEnvWant {
		t.Fatalf("row Git env = %q (exit %d), want %q", out, exit, gitEnvWant)
	}
}
