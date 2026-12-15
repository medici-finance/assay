package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The declared-name add-back (verifyrun-services/02, decision issue #8271):
// an admitted run hands a row the inherited value of each ASSAY_TEST_* name
// that row's own `service:<name>` Env cell declares, and nothing else, and
// only through the row's redaction set and origin record.

const (
	dsnName  = "ASSAY_TEST_POSTGRES_DSN"
	dsnValue = "postgres://fixture-user@db.invalid:5432/fixture-secret-db"
	// dsnCell declares the name under a service other than
	// disposable-postgres: since verifyrun-services/03 a
	// disposable-postgres row outside the witness Job's lane is
	// could-not-check, so these add-back fixtures use another service.
	dsnCell = "service:fixture-db:" + dsnName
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
		"| 1 | check | service:disposable-postgres:"+dsnName+" | `true` | exit 0 |",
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

// declaredRunPlan is an admitted row plan with nothing of the name in the
// process environment: the only source of its value is plan.inherited.
func declaredRunPlan(t *testing.T, plan shellPlan) shellPlan {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX rows")
	}
	t.Setenv(dsnName, "")
	if err := os.Unsetenv(dsnName); err != nil {
		t.Fatal(err)
	}
	if plan.rowScratch == "" {
		plan.rowScratch = t.TempDir()
	}
	plan.env = os.Environ()
	plan.inherited = []string{dsnName + "=" + dsnValue}
	return plan
}

// declaredTable is a Verify table with an Env column; each row is
// {id, env, command, expect}.
func declaredTable(rows ...[4]string) string {
	tick := string(rune(96))
	v := envHeader + "\n" + envSep + "\n"
	for _, r := range rows {
		v += "| " + r[0] + " | check | " + r[1] + " | " + tick + r[2] + tick + " | " + r[3] + " |\n"
	}
	return v
}

// regression: #8271
// TestDeclaredFollowsRow: a row receives what its own Env cell declares,
// read from its own place in the table. Of two rows under one ID, the row
// that declares nothing receives nothing.
func TestDeclaredFollowsRow(t *testing.T) {
	plan := declaredRunPlan(t, resolveShellPlan())
	v := declaredTable(
		[4]string{"1", dsnCell, "printenv " + dsnName + " > /dev/null", "exit 0"},
		[4]string{"1", "", "printenv " + dsnName + "; test $? -eq 1", "exit 0"})
	rows := withRowDeclared(briefVerifyRows(v), v)
	ws := runWitnessesSandboxed(plan, sandboxUnshare, t.TempDir(), rows, "assay-verifier-app[bot]", "", r51Tree, r51Date, time.Minute, false)
	if len(ws) != 2 {
		t.Fatalf("got %d witnesses, want 2", len(ws))
	}
	if ws[0].State != statePass || !strings.Contains(ws[0].Note, "origin: "+dsnName+"=inherited") {
		t.Errorf("the declaring row: %+v", ws[0])
	}
	if ws[1].State != statePass || strings.Contains(ws[1].Note, "origin:") {
		t.Errorf("the row that declares nothing received a value: %+v", ws[1])
	}
}

// regression: #8271
// TestDeclaredRowIDShared: a row that declares names and shares its ID with
// another row is a lint PROBLEM, and an admitted run of that table runs no
// row. Two rows under one ID that declare nothing stay clean.
func TestDeclaredRowIDShared(t *testing.T) {
	probs := rowEnvProblems(t, envHeader, envSep,
		"| 1 | check | "+dsnCell+" | `true` | exit 0 |",
		"| 1 | check | tree | `true` | exit 0 |")
	wantOneEnvProblem(t, probs, "Verify row 1", "carries the same ID", "verifyrun-services/02")
	if probs := rowEnvProblems(t, envHeader, envSep,
		"| 1 | check | tree | `true` | exit 0 |",
		"| 1 | check | tree | `true` | exit 0 |"); len(probs) != 0 {
		t.Fatalf("shared ID with nothing declared: got %v, want none", probs)
	}

	root, _ := admittedFixture(t, true)
	t.Setenv(dsnName, dsnValue)
	brief := filepath.Join(t.TempDir(), "brief.md")
	body := "# Fixture\n\n## Verify\n\n" + declaredTable(
		[4]string{"1", dsnCell, "true", "exit 0"},
		[4]string{"1", "", "true", "exit 0"}) + "\n## Evidence\n\n"
	if err := os.WriteFile(brief, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, out := captureVerifyrunOut(t, []string{"--brief", brief, "--root", root, "--dry-run"})
	if got.code != verifyrunExitCouldNot || !strings.Contains(out, "carries the same ID") || strings.Contains(out, "row 1: ") {
		t.Fatalf("admitted run of a shared declaring ID: exit %d\n%s", got.code, out)
	}
}

// regression: #8271
// TestForgeRunNoDeclared: the rule-51 forge form of a row that declares a
// name runs without the row's declared values. The stub fails the forge
// form when the value reaches it.
func TestForgeRunNoDeclared(t *testing.T) {
	dir := rule51Stub(t, "0", "LINT: PASS")
	script := "#!/bin/sh\n" +
		"case \" $* \" in *' --acceptance-forge '*)\n" +
		"  test -z \"$" + dsnName + "\" || { echo 'declared value reached the forge form'; exit 9; }\n" +
		"  echo 'LINT: PASS'; exit 0;;\n" +
		"esac\n" +
		"echo 'LINT: FAIL 1 problem(s)'; exit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "statusgen"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	plan := declaredRunPlan(t, rule51TestPlan(t))
	plan.rule51, plan.readCred = true, rule51Cred(t)
	v := declaredTable([4]string{"1", dsnCell, "statusgen --root . --lint", "exit 0, `LINT: PASS`"})
	rows := withRowDeclared(briefVerifyRows(v), v)
	ws := runWitnessesSandboxed(plan, sandboxUnshare, t.TempDir(), rows, "assay-verifier-app[bot]", "", r51Tree, r51Date, time.Minute, false)
	if len(ws) != 1 {
		t.Fatalf("got %d witnesses", len(ws))
	}
	w := ws[0]
	if w.State != stateFail || !strings.Contains(w.Note, "origin: "+dsnName+"=inherited") {
		t.Fatalf("the offline run: %+v", w)
	}
	if !strings.Contains(w.Rule51, "rule51=pass ") {
		t.Fatalf("the forge form received the row's declared value: %q (%s)", w.Rule51, w.Note)
	}
}

// regression: #8271
// TestReadSetRedactsDeclared: the read set of a row that received a declared
// value records the traced go exec's arguments and GOFLAGS through the row's
// redaction set. An entry that would still carry the value writes no read
// set, and the reason recorded instead does not carry it either.
func TestReadSetRedactsDeclared(t *testing.T) {
	in, why := admittedRowDeclaredInputs([]string{dsnName}, []string{dsnName + "=" + dsnValue})
	if why != "" {
		t.Fatal(why)
	}
	top := t.TempDir()
	env := &recordEnv{Top: top, StateDir: t.TempDir(), Files: map[string]bool{"go.mod": true}, Dirs: map[string]bool{}}
	base := (&readSetTarget{env: env, brief: "docs/streams/x/brief-01-x.md", commit: strings.Repeat("a", 40)}).forRow("1", "go test .")
	target := shellPlan{env: []string{"PATH=/usr/bin"}, readSet: base}.withDeclared(in).readSet
	read := traceEvent{Kind: accRead, Path: filepath.Join(top, "go.mod"), Exe: "/bin/cat"}
	got := target.finish(traceLog{
		Events: []traceEvent{read},
		GoRuns: []traceGoRun{{Cwd: top, Args: []string{"go", "test", "-ldflags=-X main.dsn=" + dsnValue, "."},
			Env: map[string]string{"GOFLAGS": "-ldflags=-X=main.v=" + dsnValue}}},
	})
	digest, ok := strings.CutPrefix(got, "(reads sha256:")
	if !ok {
		t.Fatalf("no read set was written: %s", got)
	}
	content, err := os.ReadFile(readSetStatePath(env.StateDir, strings.TrimSuffix(digest, ")")))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "fixture-secret") || strings.Count(string(content), "[redacted "+dsnName+"]") != 2 {
		t.Fatalf("the read set does not redact the go exec:\n%s", content)
	}

	const pathValue = "fixture-secret-path"
	in, why = admittedRowDeclaredInputs([]string{dsnName}, []string{dsnName + "=" + pathValue})
	if why != "" {
		t.Fatal(why)
	}
	target = target.withRedact(in.redact)
	for _, ev := range []traceEvent{
		{Kind: accStat, Path: filepath.Join(top, pathValue), Absent: true},
		{Kind: accRead, Path: filepath.Join(top, pathValue), Exe: "/bin/cat"},
	} {
		got := target.finish(traceLog{Events: []traceEvent{read, ev}})
		if !strings.HasPrefix(got, "(reads could-not-check: ") || strings.Contains(got, pathValue) {
			t.Errorf("a value in a read path: %s", got)
		}
	}
}

// regression: #8271
// TestOriginRecordIntact: the origin record joins the note after the note is
// redacted, so a value that also appears in the record leaves it readable.
func TestOriginRecordIntact(t *testing.T) {
	root, _ := admittedFixture(t, true)
	t.Setenv(dsnName, rowOriginInherited)
	_, out := envRows(t, root, [2]string{dsnCell, `echo "$` + dsnName + `"; exit 3`})
	wantRow(t, out, "1", "fail", "origin: "+dsnName+"="+rowOriginInherited)
}
