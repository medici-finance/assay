package main

// calloutrows_test.go — a verb body runs more than once per attempt, and the outbound-write check
// at its top may refuse with an audit row of its own (the deployment's callout). However often the
// body ran, the ledger, the terminal and the callout see one attempt: the circuit breaker counts
// the rows, so an extra one stops every later deskpost run on the host too early.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// plantRosterLine adds one line to the test's roster.
func plantRosterLine(t *testing.T, line string) {
	t.Helper()
	roster := filepath.Join(os.Getenv("HOME"), ".config", "assay", "roster.env")
	b, err := os.ReadFile(roster)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(roster, append(b, []byte(line+"\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
}

// plantCallout configures a callout that always gives answer, captures what the outbound check
// prints, and returns a count of the callout's runs.
func plantCallout(t *testing.T, answer string) (runs func() int, printed *bytes.Buffer) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the callout fixture is a shell script")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil { // a writable directory is refused, whatever the umask
		t.Fatal(err)
	}
	log, script := filepath.Join(dir, "runs"), filepath.Join(dir, "callout.sh")
	body := "#!/bin/sh\ncat >/dev/null\necho x >>'" + log + "'\necho 'a diagnostic' >&2\necho '" + answer + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	plantRosterLine(t, "ASSAY_OUTBOUND_CALLOUT="+script)
	return func() int { b, _ := os.ReadFile(log); return bytes.Count(b, []byte("x")) }, captureOutbound(t)
}

func captureOutbound(t *testing.T) *bytes.Buffer {
	t.Helper()
	printed := &bytes.Buffer{}
	t.Cleanup(deskkit.SetOutboundNoticeWriter(printed))
	return printed
}

func ledgerVerbs(t *testing.T) (verbs []string) {
	t.Helper()
	for _, e := range auditEntries(t) {
		verb, _, _ := strings.Cut(e.Verb, ":")
		verbs = append(verbs, verb+" "+e.Result)
	}
	return verbs
}

var calloutCases = []struct {
	verb string
	args func(t *testing.T) []string
}{
	{"comment", func(t *testing.T) []string {
		return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}
	}},
	{"review", func(t *testing.T) []string {
		return reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
	}},
}

func TestCalloutRefusalIsReportedOnce(t *testing.T) {
	for _, tc := range calloutCases {
		for _, how := range []string{"at once", "queued", "no slot"} {
			t.Run(tc.verb+" "+how, func(t *testing.T) {
				f, _ := setupFake(t)
				runs, printed := plantCallout(t, "block house word")
				var code int
				switch how {
				case "queued":
					code = runQueued(t, tc.args(t), func() {})
				case "no slot":
					shortenLockWait(t)
					takeAllPrepareSlots(t)
					code = run(tc.args(t))
				default:
					code = run(tc.args(t))
				}
				if code != deskkit.ExitRefused || len(f.hits) != 0 {
					t.Fatalf("exit = %d with %d requests, want %d with none", code, len(f.hits), deskkit.ExitRefused)
				}
				if got, want := ledgerVerbs(t), []string{"outbound_callout refused", tc.verb + " refused"}; !slices.Equal(got, want) {
					t.Errorf("audit rows = %v, want %v", got, want)
				}
				if runs() != 1 {
					t.Errorf("the callout ran %d times, want once", runs())
				}
				for _, line := range []string{"house word", "a diagnostic"} {
					if n := strings.Count(printed.String(), line); n != 1 {
						t.Errorf("%q was printed %d times, want once:\n%s", line, n, printed)
					}
				}
			})
		}
	}
}

// The host-wide stop opens after as many refused writes as it ever did: twenty rows, two each.
func TestCalloutRefusalsReachTheBackstopAsBefore(t *testing.T) {
	setupFake(t)
	plantCallout(t, "block house word")
	var codes []int
	for i := 1; i <= 12; i++ {
		body := writeBody(t, "c.md", fmt.Sprintf("note %d\n", i))
		codes = append(codes, run([]string{"comment", exampleRepo, fmt.Sprint(i), "--body-file", body}))
	}
	want := append(slices.Repeat([]int{deskkit.ExitRefused}, 10), deskkit.ExitRateLimited, deskkit.ExitRateLimited)
	if !slices.Equal(codes, want) {
		t.Fatalf("exits = %v, want %v", codes, want)
	}
}

// An allowed write asks the callout once for the verb's decision and once for each text as it goes
// out: the comment, or the review and then its labels. It asks no more because the run waited.
func TestAllowedWriteAsksTheCalloutPerText(t *testing.T) {
	for _, tc := range calloutCases {
		for _, queued := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s queued=%t", tc.verb, queued), func(t *testing.T) {
				f, errBuf := setupFake(t)
				runs, printed := plantCallout(t, "allow")
				want := map[string]int{"comment": 2, "review": 3}[tc.verb]
				var code int
				if queued {
					code = runQueued(t, tc.args(t), func() {})
				} else {
					code = run(tc.args(t))
				}
				if code != deskkit.ExitOK || f.postedCmt+f.postedReview != 1 {
					t.Fatalf("exit = %d, posted %d: %s", code, f.postedCmt+f.postedReview, errBuf)
				}
				if runs() != want || strings.Count(printed.String(), "a diagnostic") != want {
					t.Errorf("the callout ran %d times, want %d, each with its diagnostic printed:\n%s", runs(), want, printed)
				}
				if rows := auditEntries(t); len(rows) != 1 {
					t.Errorf("audit rows = %d, want 1", len(rows))
				}
			})
		}
	}
}

// The refusal for a callout that is required and not configured counts the same way.
func TestRequiredCalloutRefusalIsReportedOnce(t *testing.T) {
	setupFake(t)
	t.Setenv(deskkit.EnvOutboundCalloutRequired, "public")
	captureOutbound(t)
	code := run([]string{"comment", publicInfraRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")})
	if got, want := ledgerVerbs(t), []string{"outbound_callout refused", "comment refused"}; code != deskkit.ExitRefused || !slices.Equal(got, want) {
		t.Fatalf("exit = %d, audit rows = %v, want %d and %v", code, got, deskkit.ExitRefused, want)
	}
}

// What the check found while preparing is reported only by a run that gets as far as the check
// under the lock. One that gives up on the lock leaves the one row it always left, and prints
// nothing about the text.
func TestLockTimeoutReportsNothingAboutTheText(t *testing.T) {
	t.Run("callout refusal", func(t *testing.T) {
		setupFake(t)
		_, printed := plantCallout(t, "block house word")
		lockTimeoutLeavesOneRow(t, calloutCases[0].args(t), printed)
	})
	t.Run("override", func(t *testing.T) {
		setupFake(t)
		printed := captureOutbound(t)
		args := []string{"comment", publicInfraRepo, "1",
			"--body-file", writeBody(t, "c.md", machinePathNote),
			"--force-scan-override", "a fixture path, not a real one"}
		lockTimeoutLeavesOneRow(t, args, printed)
	})
}

// machinePathNote carries a path the self-containment scan refuses on a public repository.
const machinePathNote = "see /ho" + "me/someone/work/notes.md\n"

func lockTimeoutLeavesOneRow(t *testing.T, args []string, printed *bytes.Buffer) {
	t.Helper()
	shortenLockWait(t)
	release := holdAuditLock(t)
	defer release()
	if code := run(args); code != deskkit.ExitUnverifiable {
		t.Fatalf("exit = %d, want %d", code, deskkit.ExitUnverifiable)
	}
	if got, want := ledgerVerbs(t), []string{toolName + " " + deskkit.ResultContended}; !slices.Equal(got, want) {
		t.Errorf("audit rows = %v, want %v", got, want)
	}
	if printed.Len() != 0 {
		t.Errorf("printed about the text: %s", printed)
	}
}

// An override has one row for the caller's text and one for the text that goes out, which carries
// the on-behalf-of line; neither is written again because the body ran twice.
func TestOverrideIsReportedOncePerText(t *testing.T) {
	setupFake(t)
	printed := captureOutbound(t)
	run([]string{"comment", publicInfraRepo, "1",
		"--body-file", writeBody(t, "c.md", machinePathNote),
		"--force-scan-override", "a fixture path, not a real one"})
	want := []string{deskkit.ScanOverrideVerb + " local", deskkit.ScanOverrideVerb + " local", "comment ok"}
	if got := ledgerVerbs(t); !slices.Equal(got, want) || strings.Count(printed.String(), "scan-override RECORDED") != 2 {
		t.Fatalf("audit rows = %v, want %v\n%s", got, want, printed)
	}
}
