package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A container table can carry a row the run records without executing it: a
// prose-led row (a `cmd:`-marked shell comment, #1805/#2684) or a cluster row
// (verdict-lane/07). The run writes it could-not-run, exit=-, with a bare
// `sha256:` Output cell and its reason. The close step must accept the row it
// wrote itself, keep it could-not-run, and still refuse every other row that
// is not a witness row (#9270).

// closeUnexecFixture opens, runs and returns the container witness for a
// fixture whose brief's Verify section is replaced by verify (the touch row's
// command is written as %s). It returns the fixture, the witness text and the
// close arguments.
func closeUnexecFixture(t *testing.T, verify string) (containerFixture, string, []string) {
	t.Helper()
	fx := newContainerFixture(t)
	t.Setenv("DESK_LOOP", "")
	clock := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	savedNow := nowFunc
	nowFunc = func() time.Time { return clock }
	t.Cleanup(func() { nowFunc = savedNow })
	body := "# Fixture\n\n## Verify\n\n" + strings.ReplaceAll(verify, "%s", "`touch "+fx.marker+"`") + "\n## Evidence\n\n## Review\n\nnone\n"
	if err := os.WriteFile(fx.brief, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, fx.home, "add", ".")
	runGit(t, fx.home, "commit", "-m", "fixture rows")
	putFile(t, fx.check, validCheck)
	open := []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt}
	if res, stderr := captureVerifyrun(t, open); res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d stderr %q", res.code, stderr)
	}
	clock = clock.Add(time.Minute)
	// The run itself exits could-not-run: one row did not execute.
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitCouldNot {
		t.Fatalf("container run: exit %d stderr %q, want could-not-run", res.code, stderr)
	}
	witness := getFile(t, fx.witness)
	if witness == "" {
		t.Fatal("the container run wrote no witness")
	}
	return fx, witness, []string{"--close-bracket", "--root", fx.home, "--brief", fx.brief, "--admission-receipt", fx.receipt, "--witness", fx.witness}
}

// unexecRow returns the witness's row 2, which must be the unexecuted row
// carrying want in its Result cell.
func unexecRow(t *testing.T, witness, want string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^\| 2 \|.*$`).FindString(witness)
	if m == "" || !strings.Contains(m, "| could-not-run exit=- — "+want) || !strings.Contains(m, "| sha256: |") {
		t.Fatalf("fixture drift: row 2 is not the unexecuted could-not-run row naming %q:\n%s", want, witness)
	}
	return m
}

// regression: #9270
func TestCloseBracketProseLedRow(t *testing.T) {
	fx, witness, closeArgs := closeUnexecFixture(t, "| # | Command | Expect |\n|---|---|---|\n| 1 | %s | exit 0 |\n| 2 | `cmd: # PRODUCTION-ONLY online lane, not runnable offline` | exit 0 |\n")
	row := unexecRow(t, witness, ruleProseLedCommand+": not executed;")
	res, stderr := captureVerifyrun(t, closeArgs)
	if res.code != verifyrunExitPass {
		t.Fatalf("close of a witness carrying the run's own prose-led row: exit %d stderr %q", res.code, stderr)
	}
	got := getFile(t, fx.witness)
	above, _, ok := strings.Cut(got, admissionBracketPrefix)
	if !ok || above != witness {
		t.Fatalf("the close did not append one bracket under the unchanged witness:\n%s", got)
	}
	// The row stays in the record, could-not-run, and is never read as a pass.
	if !strings.Contains(got, row+"\n") || witnessStateOf(row) == statePass {
		t.Fatalf("the prose-led row is no longer the could-not-run row the run wrote:\n%s", got)
	}
}

// regression: #9270
func TestCloseBracketClusterRow(t *testing.T) {
	_, witness, closeArgs := closeUnexecFixture(t, "| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check | %s | exit 0 |\n| 2 | check:cluster | `kubectl exec p -- probe-participant.sh` | exit 0 |\n")
	unexecRow(t, witness, "cluster-row (pod-runner-pending, probe=probe-participant.sh)")
	if res, stderr := captureVerifyrun(t, closeArgs); res.code != verifyrunExitPass {
		t.Fatalf("close of a witness carrying the run's own cluster row: exit %d stderr %q", res.code, stderr)
	}
}

// regression: #9270
// TestCloseBracketNonWitnessRow: a row the run did not write in that shape
// is still refused, and nothing is appended.
func TestCloseBracketNonWitnessRow(t *testing.T) {
	fx, witness, closeArgs := closeUnexecFixture(t, "| # | Command | Expect |\n|---|---|---|\n| 1 | %s | exit 0 |\n| 2 | `cmd: # PRODUCTION-ONLY online lane, not runnable offline` | exit 0 |\n")
	row := unexecRow(t, witness, ruleProseLedCommand+": not executed;")
	const notWitness = "is not a witness row"
	edits := []struct{ name, from, to, why string }{
		{"pass with no output hash", "could-not-run exit=- — ", "pass exit=0 — ", notWitness},
		{"could-not-run with an exit code", "could-not-run exit=- — ", "could-not-run exit=1 — ", notWitness},
		{"could-not-run with no reason", " — " + ruleProseLedCommand, " " + ruleProseLedCommand, notWitness},
		{"another reason", ruleProseLedCommand + ": not executed;", "skipped by hand;", notWitness},
		{"cluster marker with trailing text", ruleProseLedCommand + ": not executed;", "cluster-row (pod-runner-pending, probe=x.sh) and a pass;", notWitness},
		{"Output cell carries text", "| sha256: |", "| sha256: pass |", notWitness},
		{"Runner cell not the host's", "| human:fixture", "| human:someone-else", "Runner cell"},
	}
	for _, e := range edits {
		bad := strings.Replace(row, e.from, e.to, 1)
		if bad == row {
			t.Fatalf("%s: fixture edit did not apply to %q", e.name, row)
		}
		planted := strings.Replace(witness, row, bad, 1)
		putFile(t, fx.witness, planted)
		res, stderr := captureVerifyrun(t, closeArgs)
		if res.code == verifyrunExitPass || !strings.Contains(stderr, e.why) {
			t.Fatalf("%s: exit %d stderr %q, want a refusal naming %q", e.name, res.code, stderr, e.why)
		}
		if got := getFile(t, fx.witness); got != planted {
			t.Fatalf("%s: a refused close changed the witness:\n%s", e.name, got)
		}
	}
	for name, bad := range map[string]string{
		"three-cell row": "| 2 | foo | bar |",
		"prose row":      "| 2 | ran it by hand | looked fine | | | |",
	} {
		planted := strings.Replace(witness, row, bad, 1)
		putFile(t, fx.witness, planted)
		if res, stderr := captureVerifyrun(t, closeArgs); res.code == verifyrunExitPass || !strings.Contains(stderr, notWitness) {
			t.Fatalf("%s: exit %d stderr %q, want a refusal naming %q", name, res.code, stderr, notWitness)
		}
	}
}

// regression: #9270
// TestAcceptanceWitnessUnexecRow: the acceptance close reads the same rows,
// so the run's own prose-led row passes it when its command is the planned
// one, and a changed command or a malformed row is still refused.
func TestAcceptanceWitnessUnexecRow(t *testing.T) {
	const verify = "| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n| 2 | `cmd: # online lane only` | exit 0 |\n"
	const row1 = "| 1 | `true` | pass exit=0 sandbox=container-netns | sha256:0123456789ab | 2026-10-22 | human:fixture @ 0123456789ab |"
	const row2 = "| 2 | `# online lane only` | could-not-run exit=- — prose-led-command: not executed; the marked command is a comment, not a command. Replace it | sha256: | 2026-10-22 | human:fixture @ 0123456789ab |"
	const descriptor = "Verification-Table: fixture"
	block := func(r2 string) containerBlock {
		lines := append([]string{descriptor, ""}, strings.Split(witnessHeader, "\n")...)
		lines = append(lines, row1, r2)
		rows := []string{r2, row1, lines[3]}
		return containerBlock{lines: lines, rows: rows}
	}
	a := &receiptAcceptance{Verify: verify}
	if why := acceptanceWitness(a, descriptor, block(row2), ""); why != "" {
		t.Fatalf("the run's own prose-led row was refused: %s", why)
	}
	for name, c := range map[string]struct{ row, why string }{
		"changed command": {strings.Replace(row2, "online lane only", "something else", 1), "command differs"},
		"malformed row":   {"| 2 | foo | bar |", "malformed row"},
		"pass, no hash":   {strings.Replace(row2, "could-not-run exit=-", "pass exit=0", 1), "malformed row"},
	} {
		if why := acceptanceWitness(a, descriptor, block(c.row), ""); !strings.Contains(why, c.why) {
			t.Fatalf("%s: got %q, want a refusal naming %q", name, why, c.why)
		}
	}
}
