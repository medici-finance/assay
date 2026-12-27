package main

// The verifier credential a landing's statusgen audits run under: it must have enough
// life left for them, and a refused read must never be reported as a finding.

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The line statusgen prints when the forge refuses the credential on an approval read.
// TestLintAuditRefusedReadReal has it from statusgen itself.
const refusedProblem = "PROBLEM: beta/01 (checks): could-not-check: the comments on pull request 7 were not read from the forge: " +
	"forge API POST /graphql returned HTTP 401 [gate-forge-unread]"

type mintTransport func(*http.Request) (*http.Response, error)

func (f mintTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A cached verifier credential near the end of its life is replaced by a fresh mint of the
// SAME role before the landing uses it; a young one is reused with no forge call.
// regression: #8395
func TestVerifierMintAgedCache(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, owner string
		age, left   time.Duration // left zero: no recorded expiry (a legacy cache)
		want        string
		mints       int
	}{
		{"near expiry", "aged-owner", 45 * time.Minute, 10 * time.Minute, "fresh-cred", 1},
		{"legacy cache", "legacy-owner", 20 * time.Minute, 0, "fresh-cred", 1},
		{"young", "young-owner", time.Minute, 59 * time.Minute, "old-cred", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv(deskkit.EnvConfigHome, "") // fall back to the fixture home
			plantFixtureRoster(t, home)
			t.Setenv("DESK_TOOLS_DISABLED", "")
			t.Setenv("CLAUDE_SESSION_ID", "test")
			t.Setenv("DESK_LOOP", "verify-desk")

			dir := t.TempDir()
			keyPath, cache := filepath.Join(dir, "app.pem"), filepath.Join(dir, "cached")
			block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
			if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
				t.Fatal(err)
			}
			prefix := deskkit.AppEnvPrefix(deskkit.AppBinding("verifier"))
			t.Setenv(prefix+"_APP_ID", "12345")
			t.Setenv(prefix+"_PEM", keyPath)
			t.Setenv(prefix+"_INSTALL_ID", "4242")
			t.Setenv(prefix+"_TOKEN", cache)

			if err := os.WriteFile(cache, []byte("old-cred\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.left > 0 {
				expiry := time.Now().Add(tc.left).UTC().Format(time.RFC3339) + "\n"
				if err := os.WriteFile(cache+".expires", []byte(expiry), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			mtime := time.Now().Add(-tc.age)
			if err := os.Chtimes(cache, mtime, mtime); err != nil {
				t.Fatal(err)
			}

			mints := 0
			t.Cleanup(deskkit.SetCredentialHTTP(&http.Client{Transport: mintTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.Path != "/app/installations/4242/access_tokens" {
					t.Errorf("unexpected forge call %s %s", r.Method, r.URL.Path)
				}
				mints++
				body := `{"token":"fresh-cred","expires_at":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`
				return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{},
					Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}))

			cred, err := mintVerifierToken(tc.owner + "/tracker")
			if err != nil {
				t.Fatalf("mintVerifierToken: %v", err)
			}
			if cred.Token != tc.want || ghToken != tc.want || mints != tc.mints {
				t.Fatalf("credential=%q forge binding=%q mints=%d, want %q and %d mints",
					cred.Token, ghToken, mints, tc.want, tc.mints)
			}
			ghToken = ""
		})
	}
}

// The credential that dies between the before and the after lint refuses the landing as
// could-not-check. So does one already dead for both, whose identical lines would otherwise
// cancel out of the delta and land with approvals never read.
// regression: #8395
func TestLintAuditRefusedRead(t *testing.T) {
	const ordinary = "PROBLEM: x/01: a finding about this content"
	for _, tc := range []struct {
		name, line string
		from       int // the lint call from which the fake prints line
		wantCode   int
		wantPuts   int
	}{
		{"expires midway", refusedProblem, 2, deskkit.ExitUnverifiable, 0},
		{"expired for both", refusedProblem, 1, deskkit.ExitUnverifiable, 0},
		{"control: real new problem", ordinary, 2, deskkit.ExitRefused, 0},
		{"control: clean", ordinary, 99, deskkit.ExitOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := setupFake(t)
			lintDiffFn = lintDiffAt
			target := "docs/streams/x/a.md"
			root := committed(t, rootWithFile(t, target, "# A\n"))
			f.setFile(target, "old A")
			calls := filepath.Join(t.TempDir(), "calls")
			fakeStatusgenOnPath(t, `echo x >> '`+calls+`'
if [ "$(wc -l < '`+calls+`')" -ge `+strconv.Itoa(tc.from)+` ]; then
  echo '`+tc.line+`'
  echo 'LINT: FAIL'
  exit 1
fi
echo 'LINT: PASS'`)
			var said strings.Builder
			old := stderr
			stderr = &said
			t.Cleanup(func() { stderr = old })

			code := run([]string{"example-org/tracker", "main", "--root", root, "--evidence-file", target, "--acceptance-forge"})
			if code != tc.wantCode || f.putCalls != tc.wantPuts {
				t.Fatalf("exit=%d writes=%d, want %d and %d; said:\n%s", code, f.putCalls, tc.wantCode, tc.wantPuts, said.String())
			}
			if tc.wantCode != deskkit.ExitUnverifiable {
				return
			}
			// What the operator reads names the credential and the refused read, and
			// reports no finding as introduced.
			for _, want := range []string{"could-not-check: the verifier App installation credential",
				"the comments on pull request 7 were not read from the forge: forge API POST /graphql returned HTTP 401"} {
				if !strings.Contains(said.String(), want) {
					t.Fatalf("diagnostic lacks %q:\n%s", want, said.String())
				}
			}
			if strings.Contains(said.String(), "introduced:") || strings.Contains(said.String(), "would introduce") {
				t.Fatalf("a refused read was reported as an introduced finding:\n%s", said.String())
			}
		})
	}
}

// Every audit kind, however its output is collected, reports a refused read as
// could-not-check. A new audit consumer gets this from the constructor, with no code of its
// own. Without a forwarded credential, or on any other failure, the child's result stands.
// regression: #8395
func TestAuditRefusedReadKinds(t *testing.T) {
	lines := map[string]string{
		"approval": refusedProblem,
		"with a body": "PROBLEM: x/01 (done): could-not-check: the merged pull requests were not read, and one may name this brief: " +
			"forge API GET /repos/o/r/pulls returned HTTP 401: Bad credentials (see the docs) [gate-delivery-unknown]",
		"closure": "x/01: NOT accepted — it is done: the sign-off cards were not read, so a close cannot count: " +
			"forge API POST /graphql returned HTTP 401 (card-unread, operator); check 1 has no run (check-not-run, verifier)",
	}
	run := map[string]func(c auditRunner) error{
		"output":   func(c auditRunner) error { _, err := c.Output(); return err },
		"combined": func(c auditRunner) error { _, err := c.CombinedOutput(); return err },
		"run": func(c auditRunner) error {
			return c.Run()
		},
	}
	options := fixtureAuditOptions(true, "fixture", deskkit.ForgeGitHub)
	for _, kind := range []closureAudit{auditLint, auditBrief, auditClosure, auditFlip, auditVerdict, auditDecision} {
		for name, line := range lines {
			for how, collect := range run {
				for _, stream := range []string{"", " >&2"} {
					fakeStatusgenOnPath(t, "echo '"+line+"'"+stream+"\nexit 1")
					err := collect(statusgenAudit(context.Background(), kind, t.TempDir(), options))
					// Output() does not collect stderr for the caller, but the constructor still judges it.
					var exit *exec.ExitError
					if deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || errors.As(err, &exit) {
						t.Fatalf("%s %s %s%s: error = %v, want could-not-check", kind, name, how, stream, err)
					}
				}
			}
		}
	}
	for name, c := range map[string]struct {
		line    string
		options childOptions
	}{
		"not forwarded": {refusedProblem, childOptions{}},
		"other failure": {strings.Replace(refusedProblem, "401", "404", 1), options},
		"quoted prose":  {"PROBLEM: x/01 (title): title says forge API POST /graphql returned HTTP 401. [brief-schema]", options},
	} {
		fakeStatusgenOnPath(t, "echo '"+c.line+"'\nexit 1")
		_, err := statusgenAudit(context.Background(), auditLint, t.TempDir(), c.options).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("control %s: error = %v, want the child's own exit status", name, err)
		}
	}
}

// rootWithNewChecks is a root whose HEAD changes the check of beta/01, which is delivered. The approval
// of that is read on pull request 7. It puts this checkout's statusgen on PATH, beside a deskread
// that can read no pull request by its number and gives reason for it.
func rootWithNewChecks(t *testing.T, reason string) string {
	t.Helper()
	statusgenBeside(t, `case "$*" in *"--change "*) `+saying(t, reason)+` ;; esac`)
	return rootOnForge(t, func(root string) {
		editFixture(t, filepath.Join(root, "docs/streams/beta/brief-01-one.md"), "`true`", "`test -d docs`")
	})
}

// statusgenBeside puts this checkout's statusgen on PATH, beside the deskread of fakeDeskread.
func statusgenBeside(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for deskread is a shell script")
	}
	landedStatusgenOnPath(t)
	tool, err := exec.LookPath("statusgen")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(tool), "deskread")); err != nil { // a link to this very test program
		t.Fatal(err)
	}
	fakeDeskread(t, filepath.Dir(tool), script)
}

// saying ends a deskread as one that could read nothing, for reason.
func saying(t *testing.T, reason string) string {
	t.Helper()
	said, err := json.Marshal(map[string]any{"schema": 1, "repos": []any{}, "items": []any{},
		"partial": []any{map[string]any{"repo": "example-org/tracker", "number": 7, "reason": reason}}})
	if err != nil {
		t.Fatal(err)
	}
	return "cat <<'E'\n" + string(said) + "\nE\nexit 6\n"
}

func editFixture(t *testing.T, file, old, with string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(raw), old) {
		t.Fatalf("%s has no %q: %v", file, old, err)
	}
	writeFixtureFile(t, file, strings.Replace(string(raw), old, with, 1))
}

// rootOnForge is a root of example-org/tracker where pull request 7 delivered beta/01 on main, and
// HEAD has one commit more, with what change does.
func rootOnForge(t *testing.T, change func(root string)) string {
	t.Helper()
	root := plantedRoot(t, nil)
	commit := func(message string) {
		t.Helper()
		flGit(t, root, "add", "-A")
		flGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", message)
	}
	flGit(t, root, "remote", "add", "origin", "https://github.com/example-org/tracker.git")
	writeFixtureFile(t, filepath.Join(root, "work.txt"), "work\n")
	editFixture(t, filepath.Join(root, "docs/streams/beta/README.md"), "| todo | |", "| implemented | #7 |")
	commit("work (#7)\n\nBrief: beta/01")
	flGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	change(root)
	commit("one more")
	return root
}

// This checkout's own statusgen says that the forge refused the credential in words that the
// audit knows, so the run is could-not-check however often the same line would come back.
// regression: #8395
func TestLintAuditRefusedReadReal(t *testing.T) {
	refused := (&deskkit.ForgeAPIError{Method: "POST", Path: "/graphql", Status: http.StatusUnauthorized}).Error()
	root := rootWithNewChecks(t, refused)
	rev, err := landingHead(root)
	if err != nil {
		t.Fatal(err)
	}
	options := fixtureAuditOptions(true, "fixture", deskkit.ForgeGitHub)
	options.rev = rev
	got, err := statusgenLintAt(root, options)
	if !deskkit.IsUnverifiable(err) || !strings.Contains(err.Error(), refused) || !strings.Contains(err.Error(), "installation credential was refused") {
		t.Fatalf("problems = %q, error = %v, want could-not-check that names the credential", got, err)
	}
}

// auditRunner is the three ways a call site collects an audit child.
type auditRunner interface {
	Run() error
	Output() ([]byte, error)
	CombinedOutput() ([]byte, error)
}
