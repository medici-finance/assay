package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// The forge lane of an admitted run (rowforgelane.go): one decider for the
// row-read socket and the run credential's path, and one credential behind
// both. Each test runs a real admitted verifyrun over a fixture brief whose
// table has an Env column. A stub `deskread` on PATH records whether it ever
// started: inside an admitted run it must not, because it would mint a second
// credential under the invoking process's role.

// laneForge is a fake forge for the brokered reader plus the deskread stub.
type laneForge struct {
	minted string
	rec    string
	mu     sync.Mutex
	auth   []string
	paths  []string
}

func newLaneForge(t *testing.T, grant string) *laneForge {
	t.Helper()
	f := &laneForge{minted: rowreadFakeToken("RUNCRED"), rec: t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.paths = append(f.paths, r.URL.Path)
		f.mu.Unlock()
		if _, err := w.Write([]byte(`[{"user":{"login":"example-bot","id":1},"created_at":"2026-11-03T00:00:00Z","body":"triage done (fixture triage)"}]`)); err != nil {
			t.Errorf("fake forge: write reply: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	prevBase := rowreadForgeBase
	rowreadForgeBase = srv.URL
	t.Cleanup(func() { rowreadForgeBase = prevBase })
	prevMint := runReadCredentialMint
	runReadCredentialMint = func(_, out string) (string, error) {
		if err := os.WriteFile(out+".perms", []byte(grant), 0o600); err != nil {
			return "", err
		}
		return out, os.WriteFile(out, []byte(f.minted), 0o600)
	}
	t.Cleanup(func() { runReadCredentialMint = prevMint })
	rowreadStub(t, "echo started >> '"+filepath.Join(f.rec, "deskread")+"'\n"+
		`echo '{"schema":1,"kind":"comments","items":[{"repo":"example-org/one","number":7,"comments":[{"authorLogin":"example-bot","authorId":1,"createdAt":"2026-11-03T00:00:00Z","body":"triage done (fixture triage)"}]}],"partial":[]}'`+"\n")
	return f
}

func (f *laneForge) deskreadStarted() bool {
	_, err := os.Stat(filepath.Join(f.rec, "deskread"))
	return err == nil
}

func (f *laneForge) requests() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.auth...), append([]string(nil), f.paths...)
}

// forgeLaneRun runs one row with the given Env cell through an admitted verifyrun
// and returns verifyrun's exit and everything it printed.
func forgeLaneRun(t *testing.T, env, row string) (int, string) {
	t.Helper()
	sg := rowreadStatusgen(t)
	root, _ := admittedFixture(t, true)
	t.Setenv("PATH", filepath.Dir(sg)+string(os.PathListSeparator)+os.Getenv("PATH"))
	tick := string(rune(96))
	brief := filepath.Join(t.TempDir(), "brief.md")
	body := "# Fixture\n\n## Verify\n\n| # | Class | Env | Command | Expect |\n|---|---|---|---|---|\n" +
		"| 1 | check | " + env + " | " + tick + row + tick + " | exit 0 |\n\n## Evidence\n\n"
	if err := os.WriteFile(brief, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, out := captureVerifyrunOut(t, []string{"--brief", brief, "--root", root, "--dry-run"})
	return got.code, out
}

const laneRead = `statusgen rowread comments --issue example-org/one#7 --body-contains '(fixture triage)'`

// regression: #4274
// TestRowreadOneCredential: a row that declares host:forge-read reads through
// the run's socket, and the run reads with its run credential alone. The
// deskread verb, which would mint a second credential under the invoking
// role, never starts. The row itself holds neither credential.
func TestRowreadOneCredential(t *testing.T) {
	f := newLaneForge(t, rcRead)
	rec := t.TempDir()
	row := laneRead + ` > "$TMPDIR/out" && test -s "$TMPDIR/out" && env > '` + filepath.Join(rec, "rowenv") + `'`
	code, out := forgeLaneRun(t, rowEnvForgeRead, row)
	if code != verifyrunExitPass {
		t.Fatalf("declared forge-read row: verifyrun exit %d, want pass\n%s", code, out)
	}
	if f.deskreadStarted() {
		t.Fatal("the run read through deskread: a second credential source")
	}
	auth, paths := f.requests()
	if len(auth) == 0 {
		t.Fatal("the fake forge received no request")
	}
	for i, a := range auth {
		if a != "Bearer "+f.minted {
			t.Fatalf("request %d did not carry the run credential", i)
		}
		if paths[i] != "/repos/example-org/one/issues/7/comments" {
			t.Fatalf("the brokered read asked for %q", paths[i])
		}
	}
	rowenv, err := os.ReadFile(filepath.Join(rec, "rowenv"))
	if err != nil {
		t.Fatalf("the row did not record its environment: %v", err)
	}
	rowreadAssertClean(t, []string{f.minted}, "row environment", rowenv)
	if strings.Contains(string(rowenv), runCredentialEnv+"=") {
		t.Error("a row with no --acceptance-forge was handed the credential path")
	}
}

// regression: #4274
// TestRowreadUndeclaredDenied: a row with no host:forge-read declaration gets
// no socket, and `statusgen rowread` inside it is a could-not-check with no
// reader of its own. Nothing reaches the forge or the deskread verb.
func TestRowreadUndeclaredDenied(t *testing.T) {
	for _, env := range []string{"", "host", "host:runner"} {
		t.Run("env="+env, func(t *testing.T) {
			f := newLaneForge(t, rcRead)
			row := `test -z "$` + rowreadSocketVar + `" && { ` + laneRead + `; test $? -eq 6; }`
			code, out := forgeLaneRun(t, env, row)
			if code != verifyrunExitPass {
				t.Fatalf("undeclared row: verifyrun exit %d, want pass (no socket, rowread exit 6)\n%s", code, out)
			}
			if f.deskreadStarted() {
				t.Fatal("an undeclared row's rowread started deskread")
			}
			if auth, _ := f.requests(); len(auth) != 0 {
				t.Fatalf("an undeclared row reached the forge (%d requests)", len(auth))
			}
		})
	}
}

// regression: #4274
// TestRowreadActionsGrant: a run credential whose grant names actions is
// refused for the lane: the declared row is could-not-run and never starts.
func TestRowreadActionsGrant(t *testing.T) {
	f := newLaneForge(t, `{"actions":"read","issues":"read","metadata":"read"}`)
	mark := filepath.Join(t.TempDir(), "ran")
	code, out := forgeLaneRun(t, rowEnvForgeRead, `touch '`+mark+`' && `+laneRead)
	if code != verifyrunExitCouldNot {
		t.Fatalf("actions grant: verifyrun exit %d, want could-not-check\n%s", code, out)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("the row ran with a credential whose grant names actions")
	}
	if auth, _ := f.requests(); len(auth) != 0 || f.deskreadStarted() {
		t.Fatal("a refused lane still read the forge")
	}
}

// TestRowreadActionsKind: control. An Actions read kind is refused before
// any reader starts. It holds on main too; it pins that the lane stays shut.
func TestRowreadActionsKind(t *testing.T) {
	sg := rowreadStatusgen(t)
	f := newLaneForge(t, rcRead)
	for _, kind := range []string{"actions", "runs", "workflow-runs", "jobs", "artifacts"} {
		err := exec.Command(sg, "rowread", kind, "--repo", "example-org/one").Run()
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != rowreadWantUsage {
			t.Errorf("rowread %s: %v, want exit %d (refused)", kind, err, rowreadWantUsage)
		}
	}
	if f.deskreadStarted() {
		t.Fatal("a refused Actions kind started a reader")
	}
}

var laneWitnessRe = regexp.MustCompile(`forge-read: lane=declared declared=yes cred=verifier-run-read repo=example-org/one ` +
	`grant=issues,metadata,pull_requests cred-digest=sha256:[0-9a-f]{12} reads=1 could-not=0`)

// regression: #4274
// TestRowreadWitnessNoValue: the declared row's witness names the credential
// class, repository, grant, a digest and the read counts, and nothing verifyrun
// prints carries the credential's value.
func TestRowreadWitnessNoValue(t *testing.T) {
	f := newLaneForge(t, rcRead)
	code, out := forgeLaneRun(t, rowEnvForgeRead, laneRead+" >/dev/null")
	if code != verifyrunExitPass {
		t.Fatalf("declared row: verifyrun exit %d, want pass\n%s", code, out)
	}
	if !laneWitnessRe.MatchString(out) {
		t.Fatalf("no forge-read witness line in the run's output:\n%s", out)
	}
	rowreadAssertClean(t, []string{f.minted}, "verifyrun output", []byte(out))
}

// TestRowreadLaneDecider pins admittedRowForgeLane's table: default-deny,
// the socket only for a declared row, the credential path for a declared
// --acceptance-forge row, the rule-51 companion and (transition) an
// undeclared --acceptance-forge row, and nothing outside an admitted run.
func TestRowreadLaneDecider(t *testing.T) {
	const af = "statusgen --root . --lint --acceptance-forge"
	for _, c := range []struct {
		name                         string
		admitted, declared, internal bool
		command                      string
		broker, credential           bool
	}{
		{"unadmitted declared", false, true, false, af, false, false},
		{"undeclared plain", true, false, false, "true", false, false},
		{"undeclared rowread", true, false, false, laneRead, false, false},
		{"undeclared acceptance-forge", true, false, false, af, false, true},
		{"declared rowread", true, true, false, laneRead, true, false},
		{"declared acceptance-forge", true, true, false, af, true, true},
		{"rule-51 companion", true, false, true, af, false, true},
	} {
		got := admittedRowForgeLane(c.admitted, c.declared, c.internal, c.command)
		if got.broker != c.broker || got.credential != c.credential {
			t.Errorf("%s: broker=%v credential=%v, want %v %v", c.name, got.broker, got.credential, c.broker, c.credential)
		}
	}
	for cell, want := range map[string]bool{
		"host:forge-read": true, "Host:Forge-Read": true, "host": false,
		"host:forge": false, "service:forge-read": false, "": false,
	} {
		if got := rowEnvForgeReadOf(cell); got != want {
			t.Errorf("rowEnvForgeReadOf(%q) = %v, want %v", cell, got, want)
		}
	}
}
