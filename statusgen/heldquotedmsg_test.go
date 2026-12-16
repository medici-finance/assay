package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for the quoted-message rule on the reads that run no witness check
// (heldscope.go, rule 8, #9117).
//
// A verifier's prose note on a row can quote a tool's message word for word,
// for example a lint message that names a state word while reporting on
// other briefs. The verify-gate card, close-verify and the other
// non-flip reads used to read that quoted state word as a hold on the brief,
// so a strict PASS never opened its sign-off card. Rule 8 skips exactly that
// shape and nothing wider: a lower-case state word on a prose line that names
// a row, wholly inside a double-quoted span (rule 7's fail-closed pairing),
// with message words on both sides of it inside the span. Every other shape
// below keeps refusing.

// row10Note is the landed Evidence line the issue quotes, verbatim: the
// verifier's note on row 10, quoting a lint message about six other briefs.
const row10Note = "Row 10: the offline lint exits 1 with six PROBLEMs, all " +
	"\"acceptance transition: could-not-check human authority: --acceptance-forge is required\" " +
	"on six other briefs (none on this brief). The rule-51 lane inside this admitted run ran " +
	"the pinned v1.0.103 lint with --acceptance-forge under the verifier run's read credential: " +
	"forge-rc=0, stamp recorded in the row 10 witness above; `statusgen verifyrun --check` " +
	"credits row 10. Row 5 ran with network: kubeconform printed " +
	"\"Valid: 15, Invalid: 0, Errors: 0, Skipped: 0\"."

// withNote appends a prose paragraph after heldEv's clean two-row table.
func withNote(note string) string {
	return heldEv("ok") + "\n" + note + "\n"
}

// TestHeldQuotedMsgRow10: the row 10 note is not a hold on any read, and the
// non-flip scan the card reads returns no signal for it.
// regression: #9117
func TestHeldQuotedMsgRow10(t *testing.T) {
	ev := withNote(row10Note)
	if got := scanHeldRefusals(ev, false); len(got) != 0 {
		t.Errorf("scanHeldRefusals(ev, false) = %v, want none", got)
	}
	runHeldScanCases(t, []heldScanCase{{"row 10 note", ev, false}})
}

// TestHeldQuotedMsgSecond: a second instance of the class, a different tool
// message quoting the other state word, is skipped the same way.
// regression: #9117
func TestHeldQuotedMsgSecond(t *testing.T) {
	runHeldScanCases(t, []heldScanCase{
		{"quoted lease message",
			withNote("Row 4: the claim tool printed \"lease state: held by another session, retry later\" for a sibling brief; row 4 itself passed."), false},
	})
}

// TestHeldQuotedMsgStillHeld: the neighbouring shapes the rule must not
// admit. A real hold beside the quoted note, a bare hold line, a quoted span
// that is the row's own status (the marker opens or closes the span, or is
// the whole span), a capitalised marker, a hold outside the quotes, a quoted
// span in a Result cell or on a verdict line, and a quote that pairs across
// a soft-wrapped paragraph all refuse on the card and close-verify reads.
// The flip read keeps rule 7's answer: it admits the quoted shapes it
// already admitted, behind its witness check.
// regression: #9117
func TestHeldQuotedMsgStillHeld(t *testing.T) {
	flipAdmits := map[string]bool{
		"marker opens the span":     true,
		"marker closes the span":    true,
		"capitalised quoted marker": true,
		"quoted in a Result cell":   true,
		"quoted on a verdict line":  true,
	}
	runHeldScanCasesFlip(t, []heldScanCase{
		{"real hold beside the note",
			withNote(row10Note + "\n\nRow 3: could-not-check, no Linux runner online."), true},
		{"real hold in a Result cell beside the note",
			heldEv("could-not-check — no runner online") + "\n" + row10Note + "\n", true},
		{"bare hold line", withNote("Row 10: could-not-check, the lint needs --acceptance-forge."), true},
		{"marker opens the span",
			withNote("Row 10: \"could-not-check human authority: --acceptance-forge is required\"."), true},
		{"marker closes the span",
			withNote("Row 10: \"acceptance transition: human authority could-not-check\"."), true},
		{"bare marker in quotes", withNote("Row 10: \"could-not-check\"."), true},
		{"capitalised quoted marker",
			withNote("Row 10: the lint printed \"acceptance transition: COULD-NOT-CHECK human authority\"."), true},
		{"hold outside the quotes",
			withNote("Row 10 is could-not-check: the lint printed \"acceptance transition: could-not-check human authority\"."), true},
		{"hold after the quotes",
			withNote("Row 10: the lint printed \"acceptance transition: could-not-check human authority\" and row 10 could-not-check."), true},
		{"quoted in a Result cell",
			heldEv("lint printed \"acceptance transition: could-not-check human authority: x\""), true},
		{"quoted on a verdict line",
			withNote("VERIFY: BLOCKED — row 10 printed \"acceptance transition: could-not-check human authority\"."), true},
		{"quote pairs across the paragraph",
			withNote("Row 10: lint printed \"acceptance transition: could-not-check human authority\" and\nrow 3 said \"ok\"."), true},
		{"struck span on the line",
			withNote("Row 10: ~~passed~~ the lint printed \"acceptance transition: could-not-check human authority\"."), true},
		{"unpaired quote",
			withNote("Row 10: the lint printed \"acceptance transition: could-not-check human authority."), true},
	}, flipAdmits)
}

// TestHeldQuotedMsgCard drives the rule through the verify-gate card
// (verifyIssues Path B): a gate:human implemented brief whose only state word
// is the row 10 shape opens its card; the twin with a bare hold line beside
// it does not.
// regression: #9117
func TestHeldQuotedMsgCard(t *testing.T) {
	const orig = "| 2 | `go test ./integration/...` | — | HELD — no runner online | 2026-07-10 | opus-verifier |"
	const clean = "| 2 | `go test ./integration/...` | 0 | ok | 2026-07-10 | opus-verifier |"
	card := func(t *testing.T, note string) bool {
		t.Helper()
		root := loadCHRoot(t)
		p := filepath.Join(root, "docs/streams/ch/brief-04-implemented-held.md")
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), orig) {
			t.Fatalf("fixture drifted: ch/04 no longer carries %q", orig)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), orig, clean+"\n\n"+note, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		streams, _, err := loadStreams(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, iss := range verifyIssues(root, streams, map[string]bool{}) {
			if iss.Brief == "ch/04" {
				return true
			}
		}
		return false
	}
	note := strings.ReplaceAll(row10Note, "row 10", "row 2")
	note = strings.Replace(note, "Row 10", "Row 2", 1)
	if !card(t, note) {
		t.Errorf("ch/04 whose only state word is quoted mid-message on a row note must open its card")
	}
	if card(t, note+"\n\nRow 2: could-not-check, no runner online.") {
		t.Errorf("ch/04 with a bare hold line beside the quoted note must still suppress its card")
	}
}
