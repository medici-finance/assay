package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The declared-name add-back (verifyrun-services/02, decision issue #8271):
// an admitted run hands a row the inherited value of each ASSAY_TEST_* name
// that row's own `service:<name>` Env cell declares, and nothing else, and
// only through the row's redaction set and origin record.

const (
	dsnName  = "ASSAY_TEST_POSTGRES_DSN"
	dsnValue = "postgres://fixture-user@db.invalid:5432/fixture-secret-db"
	dsnCell  = "service:disposable-postgres:" + dsnName
)

// envRows runs a Verify table with an Env column through verifyrun --dry-run
// and returns its exit and everything it printed. Each row is {env, command}.
func envRows(t *testing.T, root string, rows ...[2]string) (int, string) {
	t.Helper()
	tick := string(rune(96))
	body := "# Fixture\n\n## Verify\n\n" + envHeader + "\n" + envSep + "\n"
	for i, r := range rows {
		if strings.Contains(r[1], "|") {
			t.Fatalf("row %d: a | would split the table cell", i+1)
		}
		body += "| " + string(rune('1'+i)) + " | check | " + r[0] + " | " + tick + r[1] + tick + " | exit 0 |\n"
	}
	brief := filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(brief, []byte(body+"\n## Evidence\n\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, out := captureVerifyrunOut(t, []string{"--brief", brief, "--root", root, "--dry-run"})
	return got.code, out
}

// rowLine returns the report line verifyrun printed for row id.
func rowLine(t *testing.T, out, id string) string {
	t.Helper()
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "row "+id+": ") {
			return l
		}
	}
	t.Fatalf("no report line for row %s in:\n%s", id, out)
	return ""
}

// wantRow asserts row id's state and that its line names every fragment.
func wantRow(t *testing.T, out, id, state string, fragments ...string) {
	t.Helper()
	l := rowLine(t, out, id)
	if !strings.HasPrefix(l, "row "+id+": "+state+" ") {
		t.Errorf("row %s: want %s, got %q", id, state, l)
	}
	for _, f := range fragments {
		if !strings.Contains(l, f) {
			t.Errorf("row %s line %q does not name %q", id, l, f)
		}
	}
}

// regression: #8271
// TestDeclaredNameAddBack: a row that declares the name receives its value;
// a row that does not declare it, and a name no row declares, stay scrubbed;
// an ASSAY_ name outside ASSAY_TEST_ is never added back, even declared.
func TestDeclaredNameAddBack(t *testing.T) {
	root, _ := admittedFixture(t, true)
	t.Setenv(dsnName, dsnValue)
	t.Setenv("ASSAY_TEST_OTHER_DSN", "other-fixture-value")
	t.Setenv("ASSAY_FIXTURE_TOKEN", "fixture-token-value")
	_, out := envRows(t, root,
		[2]string{dsnCell, `test -n "$` + dsnName + `"`},
		[2]string{"", `test -n "$` + dsnName + `"`},
		[2]string{dsnCell, `printenv ASSAY_TEST_OTHER_DSN; test $? -eq 1`},
		[2]string{"service:x:ASSAY_FIXTURE_TOKEN", `printenv ASSAY_FIXTURE_TOKEN; test $? -eq 1`},
	)
	wantRow(t, out, "1", "pass")
	wantRow(t, out, "2", "could-not-run", dsnName, "unless the row's own service tag declares it")
	wantRow(t, out, "3", "pass")
	wantRow(t, out, "4", "pass")
}

// regression: #8271
// TestDeclaredDockerNameScrubbed: an ASSAY_TEST_DOCKER_* name is a lint
// PROBLEM when declared, and an admitted row that declares one anyway never
// receives it. Each half holds on its own.
func TestDeclaredDockerNameScrubbed(t *testing.T) {
	probs := rowEnvProblems(t, envHeader, envSep,
		"| 1 | check | service:x:ASSAY_TEST_DOCKER_HOST | `true` | exit 0 |",
		"| 2 | check | service:x:ASSAY_TEST_QUEUE_URL | `true` | exit 0 |")
	wantOneEnvProblem(t, probs, "Verify row 1", "ASSAY_TEST_DOCKER_HOST", "ASSAY_TEST_DOCKER_", "verifyrun-services/02")

	root, _ := admittedFixture(t, true)
	t.Setenv("ASSAY_TEST_DOCKER_HOST", "tcp://engine.invalid:2375")
	_, out := envRows(t, root,
		[2]string{"service:x:ASSAY_TEST_DOCKER_HOST", `printenv ASSAY_TEST_DOCKER_HOST; test $? -eq 1`})
	wantRow(t, out, "1", "pass")
}

// regression: #8271
// TestDisposablePostgresDeclarationLint: a disposable-postgres cell must
// declare ASSAY_TEST_POSTGRES_DSN; any other bare service cell declares
// nothing and stays clean.
func TestDisposablePostgresDeclarationLint(t *testing.T) {
	for _, cell := range []string{"service:disposable-postgres", "service:disposable-postgres:ASSAY_TEST_OTHER_DSN"} {
		probs := rowEnvProblems(t, envHeader, envSep, "| 1 | check | "+cell+" | `true` | exit 0 |")
		wantOneEnvProblem(t, probs, "Verify row 1", dsnName, "verifyrun-services/02")
	}
	if probs := rowEnvProblems(t, envHeader, envSep,
		"| 1 | check | "+dsnCell+" | `true` | exit 0 |",
		"| 2 | check | service:orders-staging | `true` | exit 0 |"); len(probs) != 0 {
		t.Fatalf("declared or other bare service cells: got %v, want none", probs)
	}
	// The bare cell declares nothing, so an admitted row under it receives
	// nothing from the add-back.
	root, _ := admittedFixture(t, true)
	t.Setenv(dsnName, dsnValue)
	_, out := envRows(t, root, [2]string{"service:disposable-postgres", "printenv " + dsnName + "; test $? -eq 1"})
	wantRow(t, out, "1", "pass")
}

// regression: #8271
// TestDeclaredNameCouldNotRun: an untagged row reading the name is
// could-not-run with the scrub note, with a value inherited or not; a tagged
// row whose declared name has no value is could-not-run with its own note.
// Neither is a fail. The tagged row with a value passes (the control).
func TestDeclaredNameCouldNotRun(t *testing.T) {
	root, _ := admittedFixture(t, true)
	read := `test -n "$` + dsnName + `"`
	tagged, untagged := [2]string{dsnCell, read}, [2]string{"", read}
	const scrub = "unless the row's own service tag declares it, so it cannot run as written here"
	const unset = "service tag declares " + dsnName + ", but this run has no value for it"
	t.Setenv(dsnName, dsnValue)
	_, out := envRows(t, root, tagged, untagged)
	wantRow(t, out, "1", "pass")
	wantRow(t, out, "2", "could-not-run", dsnName, scrub)
	for _, empty := range []bool{true, false} {
		if empty {
			t.Setenv(dsnName, "")
		} else {
			if err := os.Unsetenv(dsnName); err != nil {
				t.Fatal(err)
			}
		}
		_, out = envRows(t, root, tagged, untagged)
		wantRow(t, out, "1", "could-not-run", unset)
		wantRow(t, out, "2", "could-not-run", dsnName, scrub)
	}
}

// regression: #8271
// TestRowRedactionAndOrigin: a received value never appears in what
// verifyrun writes, the output hash is taken over the redacted output, the
// origin record names the value inherited, and a row whose redaction set or
// origin record cannot be built is could-not-check.
func TestRowRedactionAndOrigin(t *testing.T) {
	root, _ := admittedFixture(t, true)
	const other, otherValue = "ASSAY_TEST_OTHER_DSN", "other-fixture-value"
	t.Setenv(dsnName, dsnValue)
	t.Setenv(other, otherValue)
	_, out := envRows(t, root,
		[2]string{dsnCell, `echo "$` + dsnName + `"`},
		[2]string{dsnCell, `echo "$` + dsnName + `"; exit 3`},
		[2]string{"service:x:" + dsnName + "," + other, `echo "$` + dsnName + ` $` + other + `"`})
	for _, v := range []string{dsnValue, "fixture-secret", otherValue} {
		if strings.Contains(out, v) {
			t.Fatalf("the received value %q reached verifyrun's output:\n%s", v, out)
		}
	}
	redacted := hashOutput([]byte("[redacted " + dsnName + "]\n"))
	wantRow(t, out, "1", "pass", "sha256:"+redacted, "origin: "+dsnName+"=inherited")
	wantRow(t, out, "2", "fail", "sha256:"+redacted, "origin: "+dsnName+"=inherited")
	both := hashOutput([]byte("[redacted " + dsnName + "] [redacted " + other + "]\n"))
	wantRow(t, out, "3", "pass", "sha256:"+both, "origin: "+dsnName+"=inherited, "+other+"=inherited")

	t.Setenv(dsnName, "abc")
	_, out = envRows(t, root, [2]string{dsnCell, `echo "$` + dsnName + `"`})
	wantRow(t, out, "1", "could-not-run", "could-not-check: ", "redaction set")

	t.Setenv(dsnName, dsnValue)
	_, out = envRows(t, root, [2]string{dsnCell + "," + dsnName, `true`})
	wantRow(t, out, "1", "could-not-run", "could-not-check: ", "origin record")
}

// regression: #8271
// TestRedactOwnPlaceholder: a value its own placeholder would show again
// ("[redacted NAME]" contains it) means the redaction set cannot be built,
// so nothing is added back and the row is could-not-check.
func TestRedactOwnPlaceholder(t *testing.T) {
	const name = "ASSAY_TEST_PLACEHOLDER"
	in, reason := admittedRowDeclaredInputs([]string{name}, []string{name + "=redacted"})
	if !strings.Contains(reason, "appears in its own redaction placeholder") {
		t.Fatalf("a value inside its own placeholder was not refused: reason %q", reason)
	}
	if len(in.env) != 0 || in.redact != nil || len(in.origins) != 0 {
		t.Fatalf("a refused row still received inputs: %+v", in)
	}
}

// regression: #8271
// TestInheritedTwiceRefused: a declared name the inherited environment
// carries more than once leaves the origin record unable to say which value
// the row received, so nothing is added back and the row is could-not-check.
func TestInheritedTwiceRefused(t *testing.T) {
	const name = "ASSAY_TEST_TWICE"
	in, reason := admittedRowDeclaredInputs([]string{name},
		[]string{name + "=first-fixture-value", "PATH=/usr/bin", name + "=second-fixture-value"})
	if !strings.Contains(reason, "carries "+name+" more than once") {
		t.Fatalf("a name inherited twice was not refused: reason %q", reason)
	}
	if len(in.env) != 0 || in.redact != nil || len(in.origins) != 0 {
		t.Fatalf("a refused row still received inputs: %+v", in)
	}
}

// regression: #8271
// TestRedactLongestFirst: when one received value starts with another, the
// longer one is replaced whole. Declared shorter-first, so an order that
// follows the declaration would leave the longer value's tail in the output.
func TestRedactLongestFirst(t *testing.T) {
	const short, long = "ASSAY_TEST_SHORT", "ASSAY_TEST_LONG"
	const shortValue, longValue = "fixture", "fixture-with-a-tail"
	in, reason := admittedRowDeclaredInputs([]string{short, long},
		[]string{short + "=" + shortValue, long + "=" + longValue})
	if reason != "" || in.redact == nil {
		t.Fatalf("the redaction set was not built: reason %q", reason)
	}
	got := in.redact.Replace(longValue + " " + shortValue)
	want := "[redacted " + long + "] [redacted " + short + "]"
	if got != want {
		t.Fatalf("redaction of a value that starts with another: got %q, want %q", got, want)
	}
}
