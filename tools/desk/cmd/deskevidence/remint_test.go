package main

// A landing whose lint outlives the verifier credential minted before it must enter the
// write window on a fresh mint of the same role, never on the credential the lint started
// with (#9484). The clock and the credential's expiry are injected: no test sleeps.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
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
	issued  map[string]time.Time // every credential handed out, with its expiry
}

// child stands in for running one statusgen child: the real constructor builds it, then its
// approval read, at the start or the end of a run lasting d, is refused if the credential in
// the child's own environment has expired by then.
func (c *credClock) child(kind closureAudit, o childOptions, d time.Duration, readsAtEnd bool) error {
	cmd := statusgenAudit(context.Background(), kind, "example-root", o)
	if cmd.Err != nil {
		return cmd.Err
	}
	var expires time.Time
	for _, kv := range cmd.Env {
		if token, ok := strings.CutPrefix(kv, "GH_TOKEN="); ok {
			expires = c.issued[token]
		}
	}
	read := c.now
	c.now = c.now.Add(d)
	if readsAtEnd {
		read = c.now
	}
	if !read.Before(expires) {
		return deskkit.Unverifiable(string(kind)+" child: approval read refused, HTTP 401", nil)
	}
	return nil
}

func (c *credClock) mint(string) (deskkit.RoleCredential, error) {
	if c.token == "" || c.expires.Sub(c.now) < verifierCredentialLife {
		c.mints++
		c.token, c.expires = fmt.Sprintf("cred-%d", c.mints), c.now.Add(time.Hour)
	}
	if c.issued == nil {
		c.issued = map[string]time.Time{}
	}
	c.issued[c.token] = c.expires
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

// One check runs several statusgen children back to back, so every child that follows a lint
// must start on a credential renewed after that lint. The checks are the production ones;
// only the run of each child is on the clock.
//
// regression: #9484
func TestAuditChildrenRemint(t *testing.T) {
	const minute = time.Minute
	for _, tc := range []struct {
		name, shape string
		lint        time.Duration
		readsAtEnd  bool
		mintFails   bool // every mint after the first lint fails
	}{
		{name: "evidence 30m end", shape: "evidence", lint: 30 * minute, readsAtEnd: true},
		{name: "evidence 50m start", shape: "evidence", lint: 50 * minute},
		{name: "evidence 49m end", shape: "evidence", lint: 49 * minute, readsAtEnd: true},
		{name: "record 17m start", shape: "record", lint: 17 * minute}, // only verifyclosure outlives it
		{name: "record 25m start", shape: "record", lint: 25 * minute},
		{name: "record 30m end", shape: "record", lint: 30 * minute, readsAtEnd: true},
		{name: "pair 30m end", shape: "pair", lint: 30 * minute, readsAtEnd: true},
		{name: "pair 50m start", shape: "pair", lint: 50 * minute},
		{name: "renewal fails", shape: "evidence", lint: minute, mintFails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			fakeStatusgenOnPath(t, "exit 99") // resolved by the constructor, never run
			clk := &credClock{now: time.Unix(1_800_000_000, 0), token: "cred-0"}
			clk.expires = clk.now.Add(verifierCredentialLife)
			lints := 0
			mintTokenFn = func(repo string) (deskkit.RoleCredential, error) {
				if tc.mintFails && lints > 0 {
					return deskkit.RoleCredential{}, deskkit.Unverifiable("mint unavailable", errors.New("fixture"))
				}
				return clk.mint(repo)
			}
			var wrote string
			forgeForFn = func(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
				e := &expiringForge{fakeForge: f, clk: clk, token: ghToken, expires: clk.expires, wrote: &wrote}
				return deskkit.OutboundChecked(e, "verifier"), deskkit.ForgeRepo{Owner: owner, Name: name}, nil
			}

			const brief = "docs/streams/example-stream/brief-14-stub.md"
			const board = "docs/streams/example-stream/README.md"
			oldLint, oldClosure, oldPlan := statusgenLintFn, closureCheckFn, verifyOutcomeFlipPlanFn
			t.Cleanup(func() { statusgenLintFn, closureCheckFn, verifyOutcomeFlipPlanFn = oldLint, oldClosure, oldPlan })
			lintDiffFn, outcomeGuardFn = lintDiffAt, guardVerifiedOutcomes
			statusgenLintFn = func(_ string, o childOptions) ([]string, error) {
				err := clk.child(auditLint, o, tc.lint, tc.readsAtEnd)
				if err == nil {
					lints++
				}
				return nil, err
			}
			closureCheckFn = func(_, _ string, o childOptions) (string, error) {
				return brief, clk.child(auditBrief, o, 0, false)
			}
			verifiedClosureCheckFn = func(_, _ string, o childOptions) (closureVerdict, string, error) {
				return closureAccepted, "", clk.child(auditClosure, o, 0, false)
			}
			verifyOutcomeFlipPlanFn = func(_, _, _, _, _ string, o childOptions) (outcomeFlipPlan, error) {
				return outcomeFlipPlan{Record: board, Updated: []byte("# verified\n")}, clk.child(auditFlip, o, 0, false)
			}

			receipt, err := verifierEvidenceAdmissionFn("", "", "docs/streams/verify-outcomes/example-stream/14-stub.json", nil)
			if err != nil {
				t.Fatal(err)
			}
			ran := "# brief\n\n## Evidence\n| 1 | a | a |\n\n" + receipt.EvidenceBinding() + "\n\n**VERIFY: PASS**\n"
			root := rootWithFile(t, board, "# board\n")
			if _, err := stageBoardEdits(root, []boardEdit{{Path: brief, Content: []byte(ran)}}); err != nil {
				t.Fatal(err)
			}
			committed(t, root)
			f.setFile(board, "# board\n")
			f.setFile(brief, ran)
			args := []string{"example-org/tracker", "main", "--acceptance-forge", "--root", root}
			wantLints := 2
			if tc.shape == "evidence" {
				args = append(args, "--evidence-file", brief)
				f.setFile(brief, "# brief\n\n## Evidence\n")
			} else {
				line := `{"ts":"2026-09-07T02:00:00Z","brief":"example-stream/14","outcome":"verified","rows_passed":5,"rows_total":5,"sha":"0000002","source_sha":"` + receipt.Binding.Source + `"}`
				args = append(args, "--outcome-record", writeRepoFile(t, "record.json", line+"\n"))
			}
			switch tc.shape {
			case "record":
				wantLints = 3 // the closure guard's lint, then the pair
			case "pair":
				landedClosureFn = func(root, _ string, _, _ []byte, _ bool, _ deskkit.Forge, _ deskkit.ForgeRepo, _ string, _ deskkit.VerifierReceipt) (string, string, func(), error) {
					return root, strings.Repeat("c", 40), func() {}, nil
				}
				args = append(args, "--flip-verified")
			}

			code := run(args)
			if tc.mintFails {
				if code != deskkit.ExitUnverifiable || lints != 1 || f.putCalls != 0 || !strings.Contains(errBuf.String(), "mint unavailable") {
					t.Fatalf("exit=%d lints=%d writes=%d, want %d, 1 and 0 naming the failed mint; stderr:\n%s",
						code, lints, f.putCalls, deskkit.ExitUnverifiable, errBuf.String())
				}
				return
			}
			if code != deskkit.ExitOK || f.putCalls != 1 || lints != wantLints || wrote != clk.token {
				t.Fatalf("exit=%d writes=%d lints=%d under %q, want 0, 1, %d under %q; stderr:\n%s",
					code, f.putCalls, lints, wrote, wantLints, clk.token, errBuf.String())
			}
		})
	}
}
