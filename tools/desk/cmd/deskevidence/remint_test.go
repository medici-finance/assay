package main

// A landing whose lint outlives the verifier credential minted before it must enter the
// write window on a fresh mint of the same role, never on the credential the lint started
// with (#9484). The clock and the credential's expiry are injected: no test sleeps.

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// credClock is a verifier credential issuer on an injected clock. mint mirrors the
// production life bound: the held credential is reused while it has at least
// verifierCredentialLife left, otherwise a fresh one is minted with an hour of life.
type credClock struct {
	now     time.Time
	token   string
	expires time.Time
	mints   int
}

func (c *credClock) mint(string) (deskkit.RoleCredential, error) {
	if c.token == "" || c.expires.Sub(c.now) < verifierCredentialLife {
		c.mints++
		c.token, c.expires = fmt.Sprintf("cred-%d", c.mints), c.now.Add(time.Hour)
	}
	ghToken = c.token
	return deskkit.RoleCredential{Token: c.token, Resolution: deskkit.ForgeResolution{Kind: deskkit.ForgeGitHub}}, nil
}

// expiringForge is the fake forge as served under one credential, captured when the forge
// was resolved (as custody does). Once that credential has expired on the clock, every read
// and the write are refused with the forge's 401.
type expiringForge struct {
	*fakeForge
	clk     *credClock
	token   string
	expires time.Time
	wrote   *string
}

func (e *expiringForge) refused(method, path string) error {
	if e.clk.now.Before(e.expires) {
		return nil
	}
	return &deskkit.ForgeAPIError{Status: http.StatusUnauthorized, Method: method, Path: path}
}

func (e *expiringForge) GetIssueTyped(_ deskkit.ForgeRepo, n int, _ deskkit.TargetKind) (*deskkit.Issue, error) {
	if err := e.refused(http.MethodGet, "issue"); err != nil {
		return nil, err
	}
	return &deskkit.Issue{Number: n}, nil
}

func (e *expiringForge) ReadFile(r deskkit.ForgeRepo, in deskkit.ReadFileInput) (*deskkit.FileContent, error) {
	if err := e.refused(http.MethodGet, in.File); err != nil {
		return nil, err
	}
	return e.fakeForge.ReadFile(r, in)
}

func (e *expiringForge) WriteFile(r deskkit.ForgeRepo, in deskkit.WriteFileInput) (*deskkit.WriteFileResult, error) {
	if err := e.refused(http.MethodPut, in.File); err != nil {
		return nil, err
	}
	*e.wrote = e.token
	return e.fakeForge.WriteFile(r, in)
}

// regression: #9484
func TestWriteWindowRemints(t *testing.T) {
	f, errBuf := setupFake(t)
	// The cached credential is at the life floor: reused for the landing, and it expires
	// exactly when the lint ends.
	clk := &credClock{now: time.Unix(1_800_000_000, 0), token: "cred-0"}
	clk.expires = clk.now.Add(verifierCredentialLife)
	mintTokenFn = clk.mint
	var wrote string
	forgeForFn = func(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		e := &expiringForge{fakeForge: f, clk: clk, token: ghToken, expires: clk.expires, wrote: &wrote}
		return deskkit.OutboundChecked(e, "verifier"), deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	// Admission reads the forge it is handed, in preparation and in the write window.
	verifierEvidenceAdmissionFn = func(_, _, target string, fg deskkit.Forge) (deskkit.VerifierReceipt, error) {
		if _, err := fg.GetIssueTyped(deskkit.ForgeRepo{}, 1, deskkit.TargetIssue); err != nil {
			return deskkit.VerifierReceipt{}, err
		}
		return stubAdmittedReceipt(target), nil
	}
	lintDiffFn = func(string, string, []byte, childOptions) ([]string, error) {
		clk.now = clk.now.Add(verifierCredentialLife) // the long lint
		return nil, nil
	}
	var gateCred string
	decisionGateDiffFn = func(_, _ string, _ []byte, _ bool, _ []byte, _ []boardEdit, o childOptions) ([]string, error) {
		gateCred = o.credential.Token // the statusgen child's GH_TOKEN
		return nil, nil
	}

	target := "docs/streams/x/a.md"
	root := rootWithFile(t, target, "# A\n")
	f.setFile(target, "old A")
	code := run([]string{"example-org/tracker", "main", "--root", root, "--evidence-file", target})
	if code != deskkit.ExitOK || f.putCalls != 1 {
		t.Fatalf("exit=%d writes=%d, want 0 and 1; stderr:\n%s", code, f.putCalls, errBuf.String())
	}
	if clk.mints != 1 || wrote != "cred-1" || gateCred != "cred-1" {
		t.Fatalf("fresh mints=%d, write under %q, write-window gate under %q; want 1, cred-1, cred-1",
			clk.mints, wrote, gateCred)
	}
}

// A wake receipt is validated against the forge after the lint, ahead of the write window, so
// the outcome-record landing renews again between the two.
//
// regression: #9484
func TestOutcomeReceiptReadRemints(t *testing.T) {
	f, errBuf := setupFake(t)
	clk := &credClock{now: time.Unix(1_800_000_000, 0), token: "cred-0"}
	clk.expires = clk.now.Add(verifierCredentialLife)
	mintTokenFn = clk.mint
	var wrote string
	forgeForFn = func(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		e := &expiringForge{fakeForge: f, clk: clk, token: ghToken, expires: clk.expires, wrote: &wrote}
		return deskkit.OutboundChecked(e, "verifier"), deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	lintDiffFn = func(string, string, []byte, childOptions) ([]string, error) {
		clk.now = clk.now.Add(verifierCredentialLife) // the long lint
		return nil, nil
	}
	receiptValidateFn = func(_ string, fg deskkit.Forge, fr deskkit.ForgeRepo, _, _ string, _ deskkit.WakeReceipt) error {
		_, err := fg.GetIssueTyped(fr, 1, deskkit.TargetIssue)
		return err
	}

	line := completeFail(t, `{"ts":"2026-09-07T02:00:00Z","brief":"example-stream/14","outcome":"verify-fail","sha":"0000002"}`)
	recFile := writeRepoFile(t, "record.json", line+"\n")
	code := run([]string{"example-org/tracker", "main", "--outcome-record", recFile})
	if code != deskkit.ExitOK || f.putCalls != 1 {
		t.Fatalf("exit=%d writes=%d, want 0 and 1; stderr:\n%s", code, f.putCalls, errBuf.String())
	}
	if wrote != "cred-1" {
		t.Fatalf("write under %q, want cred-1", wrote)
	}
}
