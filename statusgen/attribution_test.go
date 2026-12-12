package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// attrProblems copies the shared attribution fixture tree into a temp root,
// loads the streams, and returns the runner-attribution problems.
func attrProblems(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/attribution")); err != nil {
		t.Fatal(err)
	}
	streams, _, err := loadStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	problems, _ := attributionProblems(streams)
	return problems
}

func TestAttributionHealthyBriefPasses(t *testing.T) {
	problems := attrProblems(t)
	if hasProblem(problems, "attr/brief-01") {
		t.Errorf("healthy verified brief (dated cell, distinct verifier, independent evidence row) should raise no problems; got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAttributionBadVerifiedFormat(t *testing.T) {
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-02", "Verified cell must name a dated runner") {
		t.Errorf("want a bad-Verified-format problem; got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAttributionSelfVerificationByName(t *testing.T) {
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-03", "self-verification") {
		t.Errorf("want a self-verification problem when verifier token == author token; got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAttributionVerifierNamesImplementer(t *testing.T) {
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-04", "self-verification") {
		t.Errorf("want a self-verification problem when the Verified cell names the implementer; got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAttributionEvidenceAllImplementer(t *testing.T) {
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-05", "independent (non-implementer) Evidence row") {
		t.Errorf("want an evidence-independence problem when every Evidence row is implementer-attributed; got:\n%s", strings.Join(problems, "\n"))
	}
}

// TestAttributionEvidenceEscapedPipeAllImplementer pins an
// Evidence table whose every Runner cell is implementer-attributed must still
// be flagged even when one of its rows contains an escaped pipe (`\|`) in an
// earlier cell (e.g. a `grep -ciE "arm64\|amd64"` Command). Before the fix,
// evidenceHasIndependentRow split rows with the non-escape-aware splitRow,
// so the escaped pipe shifted every later row's Runner read off its named
// column and onto a cell that never says "implementer" — the all-implementer
// table read as independently backed and the gate went green.
func TestAttributionEvidenceEscapedPipeAllImplementer(t *testing.T) {
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-08", "independent (non-implementer) Evidence row") {
		t.Errorf("an all-implementer Evidence table must be flagged even with an escaped pipe in an earlier row; got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAttributionImplementedStatusExempt(t *testing.T) {
	problems := attrProblems(t)
	if hasProblem(problems, "attr/brief-06") {
		t.Errorf("an implemented-status brief-v1 brief is out of scope for this check; got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAttributionLegacyDoneExempt(t *testing.T) {
	problems := attrProblems(t)
	if hasProblem(problems, "attr/brief-07") {
		t.Errorf("a legacy no-frontmatter done brief must be exempt; got:\n%s", strings.Join(problems, "\n"))
	}
}

// --- unit-level tests of the helpers ---

func TestAuthorToken(t *testing.T) {
	cases := []struct {
		authored string
		tok      string
		ok       bool
	}{
		{"2026-07-08 by Fable session (test)", "fable", true},
		{"2026-07-08 by Sonnet-Verifier", "sonnet-verifier", true},
		{"2026-07-08", "", false}, // bare-date authored: no " by " marker
		{"", "", false},
	}
	for _, c := range cases {
		tok, ok := authorToken(c.authored)
		if tok != c.tok || ok != c.ok {
			t.Errorf("authorToken(%q) = (%q,%v), want (%q,%v)", c.authored, tok, ok, c.tok, c.ok)
		}
	}
}

func TestSelfVerificationReason(t *testing.T) {
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 fable"); r == "" {
		t.Error("verifier token equal to author token should be flagged")
	}
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 implementer"); r == "" {
		t.Error("a verifier token containing \"implementer\" should be flagged")
	}
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 self"); r == "" {
		t.Error("a verifier token equal to \"self\" should be flagged")
	}
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 sonnet-verifier"); r != "" {
		t.Errorf("a distinct verifier token should not be flagged; got %q", r)
	}
	// No " by " marker in authored: nothing to compare against, so this
	// comparison is skipped rather than guessed at.
	if r := selfVerificationReason("2026-07-08", "2026-07-08 fable"); r != "" {
		t.Errorf("with no author token to compare, no reason should be reported; got %q", r)
	}
}

func TestEvidenceHasIndependentRow(t *testing.T) {
	implementerOnly := "| # | Command | Runner |\n|---|---|---|\n| 1 | x | implementer (Opus) |\n"
	if evidenceHasIndependentRow(implementerOnly) {
		t.Error("all-implementer rows should not count as independent")
	}
	mixed := "| # | Command | Runner |\n|---|---|---|\n| 1 | x | implementer (Opus) |\n| 2 | y | sonnet-verifier |\n"
	if !evidenceHasIndependentRow(mixed) {
		t.Error("a row with a distinct runner should count as independent")
	}
	// "(non-implementer)" is a SELF-ASSERTION, not proof of independence
	// (security-hardening ID-2, hole-1): a session can slap "(non-implementer)"
	// on its own Evidence row and the old strip counted it as independent. A
	// Runner cell containing "implementer" in any spelling — the plain
	// "implementer" and the self-labelled "(non-implementer)" — now reads as
	// implementer-attributed and does NOT count as an independent row. An honest
	// independent verifier names the runner instead (see the `mixed` /
	// `sonnet-verifier` cases above), which still counts.
	nonImplementerSelfLabel := "| # | Command | Runner |\n|---|---|---|\n| 1 | x | sonnet verifier (non-implementer) |\n"
	if evidenceHasIndependentRow(nonImplementerSelfLabel) {
		t.Error(`a "(non-implementer)" self-label is a self-assertion and must NOT count as an independent row (ID-2 hole-1)`)
	}
	// The honest form an independent verifier should use — a named runner with
	// no "implementer" token — still counts, so the fix does not over-reject.
	namedIndependentRunner := "| # | Command | Runner |\n|---|---|---|\n| 1 | x | opus-verifier (verify-desk) |\n"
	if !evidenceHasIndependentRow(namedIndependentRunner) {
		t.Error("a named independent runner with no \"implementer\" token must still count as independent")
	}
	empty := ""
	if evidenceHasIndependentRow(empty) {
		t.Error("empty evidence has no independent row")
	}
	// Two tables in one section: the first is implementer-only, the second
	// (an "independent re-run") has a distinct runner — must still be found.
	twoTables := "Implementer run:\n\n" +
		"| # | Command | Runner |\n|---|---|---|\n| 1 | x | implementer (Opus) |\n\n" +
		"Independent re-run:\n\n" +
		"| # | Command | Runner |\n|---|---|---|\n| 1 | x | opus-verifier |\n"
	if !evidenceHasIndependentRow(twoTables) {
		t.Error("an independent row in a second table should still be found")
	}
	// The header row's own "Runner" cell must never be mistaken for content.
	headerOnly := "| # | Command | Runner |\n|---|---|---|\n"
	if evidenceHasIndependentRow(headerOnly) {
		t.Error("a header-only table (no content rows) has no independent row")
	}
	// When a header names the Runner column, a trailing extra column must not
	// shift what gets read.
	extraColumn := "| # | Command | Runner | Notes |\n|---|---|---|---|\n| 1 | x | implementer (Opus) | see log |\n"
	if evidenceHasIndependentRow(extraColumn) {
		t.Error("with a named Runner column, the implementer attribution must be read from it, not from a trailing Notes cell")
	}
	extraColumnIndependent := "| # | Command | Runner | Notes |\n|---|---|---|---|\n| 1 | x | opus-verifier | ran by implementer's teammate |\n"
	if !evidenceHasIndependentRow(extraColumnIndependent) {
		t.Error("an independent runner must count even when a trailing cell mentions the implementer")
	}
	// a Command cell containing an escaped pipe (`\|`) must
	// not shift the Runner column read on that row or any row after it. Before
	// the fix, splitRow (not escape-aware) split ON the escaped pipe too, so a
	// header-named Runner column read the WRONG cell for this row — one that
	// never says "implementer" — and an all-implementer table read as
	// independently backed.
	escapedPipeAllImplementer := "| # | Command | Exit | Result | Date | Runner |\n" +
		"|---|---------|------|--------|------|--------|\n" +
		"| 1 | `go test ./...` | 0 | ok | 2026-07-08 | implementer (k3) |\n" +
		"| 2 | `grep -ciE \"arm64\\|amd64\"` | 0 | 0 | 2026-07-08 | implementer (k3) |\n" +
		"| 3 | `go vet ./...` | 0 | clean | 2026-07-08 | implementer (k3) |\n"
	if evidenceHasIndependentRow(escapedPipeAllImplementer) {
		t.Error("an escaped pipe in a Command cell must not make an all-implementer table read as independent")
	}
	escapedPipeWithIndependentRow := "| # | Command | Exit | Result | Date | Runner |\n" +
		"|---|---------|------|--------|------|--------|\n" +
		"| 1 | `grep -ciE \"arm64\\|amd64\"` | 0 | 0 | 2026-07-08 | implementer (k3) |\n" +
		"| 2 | `go vet ./...` | 0 | clean | 2026-07-08 | opus-verifier |\n"
	if !evidenceHasIndependentRow(escapedPipeWithIndependentRow) {
		t.Error("a genuinely independent row after an escaped-pipe row must still be found")
	}
	// An UNESCAPED pipe in a Command cell is the more
	// common author mistake (forgetting to escape) and is the sibling of the
	// escaped-pipe bug — briefdoc.SplitRowEscaped correctly treats it as a real delimiter, so
	// it still shifts every cell after it and would mis-locate the Runner
	// column by index. Before the cell-count/row-alignment check, this row
	// read cell 5 ("2026-07-08", the Date) as Runner — no "implementer"
	// substring — so the all-implementer table went green as independently
	// backed. It must now be skipped (ragged row => not independent), not
	// misread as independent.
	unescapedPipeAllImplementer := "| # | Command | Exit | Result | Date | Runner |\n" +
		"|---|---------|------|--------|------|--------|\n" +
		"| 1 | `grep foo | bar` | 0 | ok | 2026-07-08 | implementer (k3) |\n"
	if evidenceHasIndependentRow(unescapedPipeAllImplementer) {
		t.Error("an unescaped pipe in a Command cell must not make an all-implementer table read as independent (ragged row must fail closed)")
	}
	unescapedPipeWithIndependentRow := "| # | Command | Exit | Result | Date | Runner |\n" +
		"|---|---------|------|--------|------|--------|\n" +
		"| 1 | `grep foo | bar` | 0 | ok | 2026-07-08 | implementer (k3) |\n" +
		"| 2 | `go vet ./...` | 0 | clean | 2026-07-08 | opus-verifier |\n"
	if !evidenceHasIndependentRow(unescapedPipeWithIndependentRow) {
		t.Error("a genuinely independent row after an unescaped-pipe (ragged) row must still be found")
	}
}

// TestVerifierFloorFailure pins the verifier floor's membership test at the
// unit level. Three properties matter:
//
//  1. Membership is CAPABILITY, not price. `glm-5.2` is inexpensive to run and
//     strong; it must clear the floor. An older list held a bare `glm` and so
//     rejected every `glm-*` verifier.
//  2. Families are matched at NAME-SEGMENT boundaries, not as substrings.
//     Substring matching silently swallows unrelated names — `gemini-*` on
//     `mini`, `elite-*` on `lite` — which is the same defect class that made
//     `glm` unsafe.
//  3. A `human:` token clears the floor only when it is the RUNNER token and
//     names a WELL-FORMED human login — by the leaver principle, whether or not
//     that login is in today's map (a historical stamp is not invalidated by a
//     later roster change; live-identity enforcement is --corroborate's job). The
//     cases carrying that property are grouped at the bottom and each is paired
//     with its opposite direction: the human stamp that must still clear (mapped
//     OR an unmapped leaver), next to the forgery — a below-floor model wearing a
//     human suffix, or a human token that names no real login — that must be caught.
func TestVerifierFloorFailure(t *testing.T) {
	cases := []struct {
		verified string
		want     bool // true = FAILS the floor
		why      string
	}{
		// Below the floor: the named weak families.
		{"2026-07-09 deepseek-verifier", true, "deepseek is a named below-floor family"},
		{"2026-07-09 sonnet-verifier", true, "sonnet is a named below-floor family"},
		{"2026-07-09 haiku-verifier", true, "haiku is a named below-floor family"},
		{"2026-07-09 gpt-4o-mini", true, "mini is a small-model family name"},
		{"2026-07-09 gemini-2.5-flash", true, "flash is a small-model family name"},
		{"2026-07-09 gemini-2.5-flash-lite", true, "lite is a small-model family name"},
		{"2026-07-09 via-deepseek", true, "the family need not lead the token"},
		{"2026-07-09 claude-sonnet-5", true, "a versioned family name still matches"},
		{"2026-07-09 sonnet5", true, "trailing version digits are stripped"},
		{"2026-07-09 SONNET-verifier", true, "matching is case-insensitive"},
		{"2026-07-09 model:sonnet", true, "a model: prefix does not hide the family"},

		// Above the floor.
		{"2026-07-09 glm-5.2-verifier", false, "glm-5.2 is cheap on price, strong on capability"},
		{"2026-07-09 glm-verifier", false, "no glm line is below the floor"},
		{"2026-07-09 opus-verifier", false, "opus is above the floor"},
		{"2026-07-09 fable-verifier", false, "fable is above the floor"},
		{"2026-07-09 gemini-verifier", false, "gemini must not trip the mini family (segment, not substring)"},
		{"2026-07-09 elite-verifier", false, "elite must not trip the lite family (segment, not substring)"},

		// ---- the human-token exemption, BOTH directions ----
		//
		// ACCEPT (a genuine human-run verification must still clear the floor):
		{"2026-07-09 human:alex", false, "a known human as the RUNNER token still clears the floor"},
		{"2026-07-09 human:ALEX", false, "the human-name lookup is case-insensitive"},
		{"2026-07-09 human:alex (sonnet-assisted)", false, "a known human runner clears it even when a weak model is named as an assist"},
		{"2026-07-09 human:alex,", false, "trailing punctuation on the name does not break the lookup"},
		//
		// REJECT (the forgeries built from that same accept):
		{"2026-07-09 sonnet-verifier human:alex", true,
			"appending a human token must NOT suppress the floor — the RUNNER is sonnet-verifier"},
		{"2026-07-09 haiku-verifier (reviewed by human:alex)", true,
			"a human named anywhere but the runner slot suppresses nothing"},
		{"2026-07-09 glm-5.2-verifier human:alex", false,
			"must not over-correct: the runner is above the floor, so this still clears"},
		//
		// THE LEAVER PRINCIPLE — a human confirmed HISTORICALLY clears the floor even
		// when no longer in TODAY's map. `bob` and `former_lead` are NOT in the current
		// map (only `alex` is) but ARE in the fixture's ASSAY_FORMER_HUMAN_LOGIN_MAP, so
		// they CLEAR: a Verified cell records who signed off THEN, and dropping a human
		// from the current roster must not retroactively red every board they ran. The
		// floor is a model-capability gate; live-identity enforcement is --corroborate's
		// and the register's job, both of which consult the CURRENT map only.
		{"2026-07-09 human:bob", false,
			"a human in the FORMER-humans map (departed) still clears — the leaver principle: a historical stamp is not invalidated by a later roster change"},
		{"2026-07-09 human:former_lead", false,
			"another departed human recorded in the former-humans map clears for the same reason"},
		//
		// NEVER-CONFIRMED NOW FAILS — a well-formed login SHAPE that was NEVER a confirmed
		// human (in neither the current nor the former map) must FAIL. This is the
		// forgery rejection #104's shape-only form dropped and this rework restores:
		// "any plausible login shape" is not proof a human acted.
		{"2026-07-09 human:carol", true,
			"a well-formed login that was never a confirmed human (not in the current map, not in the former-humans map) must FAIL — shape alone is not confirmation"},
		{"2026-07-09 human:nobody", true,
			"another plausible-but-never-confirmed login fails for the same reason"},
		//
		// FORGERY STILL CAUGHT — a human token that names NO real login fails loud, with a
		// distinct malformed-token reason. These plus the never-confirmed names above are
		// the human-token shapes the floor rejects.
		{"2026-07-09 human:іan", true,
			"a homoglyph name (Cyrillic і) yields an EMPTY login and must not clear"},
		{"2026-07-09 human:", true,
			"a human token with no name at all names no login and must not clear"},
		{"2026-07-09 human:@@@", true,
			"a human token whose name is all punctuation yields an EMPTY login and must not clear"},
		{"2026-07-09 superhuman:alex", false,
			"superhuman: is not a human stamp, so it is judged as an ordinary runner token — and superhuman names no weak family"},
		{"2026-07-09 superhuman:sonnet", true,
			"a non-stamp runner is still judged on its model family"},

		// Shape cases the floor deliberately does not own.
		{"no-date-here sonnet-verifier", false, "an undated cell is attributionProblems' to report, not the floor's"},
		{"", false, "an empty cell is not the floor's to report"},
	}

	for _, c := range cases {
		reason, failed := verifierFloorFailure(c.verified)
		if failed != c.want {
			t.Errorf("verifierFloorFailure(%q) = %v, want %v — %s", c.verified, failed, c.want, c.why)
			continue
		}
		if failed && reason == "" {
			t.Errorf("verifierFloorFailure(%q) failed the floor but returned no reason to name in the error", c.verified)
		}
		if !failed && reason != "" {
			t.Errorf("verifierFloorFailure(%q) cleared the floor but returned reason %q", c.verified, reason)
		}
	}
}

// TestEvidenceFloorFailure pins the Evidence read that completes the floor: the
// Verified cell is one line an agent can edit, so the floor must ALSO read the
// ## Evidence section — the per-row record of who actually ran the check. A row
// whose completed Evidence runners are all below the floor poisons the gate; a
// row cured by an above-floor (or human) re-run does not.
func TestEvidenceFloorFailure(t *testing.T) {
	cases := []struct {
		name     string
		evidence string
		want     bool // true = FAILS the floor
	}{
		{
			// RunnerID from tools/desk/internal/runnertable.TestRunnerArtifact.
			name: "native runner using a below-floor model",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | acp:sha256:f16d05ec6b29248d2c61adb1e9263f78e4f7bace1b955014a2d17872cfe4064d#claude-haiku-4.5 |",
			want: true,
		},
		{
			name: "a single row run only below the floor fails",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | haiku-verifier |",
			want: true,
		},
		{
			name: "an above-floor run clears",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | opus-verifier |",
			want: false,
		},
		{
			name: "a below-floor run cured by a strong re-run (second table) clears",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | haiku-verifier |\n\n" +
				"| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-10 | opus-verifier |",
			want: false,
		},
		{
			name: "a resolvable human runner clears the row",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | human:alex |",
			want: false,
		},
		{
			name: "one uncured below-floor row among several cleared ones still fails",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | opus-verifier |\n" +
				"| 2 | 2026-07-09 | sonnet-verifier |",
			want: true,
		},
		{
			name: "a below-floor row explicitly marked UNRUN is not a completed cheap run",
			evidence: "| # | Date | Runner | Result |\n|---|------|--------|--------|\n" +
				"| 1 | 2026-07-09 | haiku-verifier | UNRUN |",
			want: false,
		},
		{
			name:     "an empty Evidence section is not the floor's to fail on",
			evidence: "",
			want:     false,
		},
		{
			// False-REJECT direction: a table with no `Runner` column makes the
			// last cell (free-text output) the "runner"; a family word anywhere
			// in it must NOT segment-match and fail an otherwise-strong run.
			name: "a free-text output cell in a table with no Runner column does not poison the floor",
			evidence: "| # | Command | Exit | Key output |\n|---|---------|------|------------|\n" +
				"| 1 | `go test ./...` | 0 | all green; drafted by the sonnet worker earlier |",
			want: false,
		},
		{
			// False-ACCEPT (laundering) direction: a below-floor row in a
			// column-named table must NOT be cured by a later table that has no
			// `Runner` column, whose last cell happens to read as a strong token.
			name: "a below-floor row is not laundered clear by a later table with no Runner column",
			evidence: "| # | Date | Runner |\n|---|------|--------|\n" +
				"| 1 | 2026-07-09 | haiku-verifier |\n\n" +
				"| # | Command | Exit | Result |\n|---|---------|------|--------|\n" +
				"| 1 | `go test` | 0 | opus-verifier |",
			want: true,
		},
	}
	for _, c := range cases {
		reason, failed := evidenceFloorFailure(c.evidence)
		if failed != c.want {
			t.Errorf("%s: evidenceFloorFailure() = %v, want %v", c.name, failed, c.want)
			continue
		}
		if failed && reason == "" {
			t.Errorf("%s: failed the floor but returned no reason to name in the error", c.name)
		}
	}
}

// TestVerifierFloorHumanTokenIsNotASuppressor is the regression test for
// The exemption is stated as the property rather than as a table row: for EVERY
// below-floor runner, appending a human token to the cell must not change the
// verdict. That is the invariant the old `hasHumanReviewer` early return broke —
// it was a single `if` whose effect was to switch the whole control off from
// anywhere in the string.
func TestVerifierFloorHumanTokenIsNotASuppressor(t *testing.T) {
	for _, runner := range []string{"sonnet-verifier", "haiku-verifier", "deepseek-verifier", "gpt-4o-mini"} {
		bare := "2026-07-31 " + runner
		if _, failed := verifierFloorFailure(bare); !failed {
			t.Fatalf("precondition: %q should fail the floor", bare)
		}
		for _, suffix := range []string{" human:alex", " (human:alex)", " human:alex human:alex", " — human:alex signed"} {
			cell := bare + suffix
			if _, failed := verifierFloorFailure(cell); !failed {
				t.Errorf("verifierFloorFailure(%q) cleared the floor — a human token outside the runner slot must not suppress the check", cell)
			}
		}
	}
}

// TestHumanRunnerName covers the token-shape half directly, including the
// Confusables: "superhuman:"/"non-human:" are not human stamps,
// and a homoglyph name parses to the empty name rather than to something that
// looks like a login.
func TestHumanRunnerName(t *testing.T) {
	cases := []struct {
		token    string
		wantName string
		wantOk   bool
	}{
		{"human:alex", "alex", true},
		{"human:ALEX", "ALEX", true},
		{"human:alex,", "alex", true},
		{"human:alex(x)", "alex", true},
		{"human:", "", true},
		{"human:іan", "", true}, // Cyrillic first rune -> empty ASCII name
		{"superhuman:alex", "", false},
		{"non-human:alex", "", false},
		{"sonnet-verifier", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		name, ok := humanRunnerName(c.token)
		if ok != c.wantOk || name != c.wantName {
			t.Errorf("humanRunnerName(%q) = (%q, %v), want (%q, %v)", c.token, name, ok, c.wantName, c.wantOk)
		}
	}
}

// TestAttributionEvidenceNonImplementerSelfLabelRejected is the fixture-level
// pin for security-hardening ID-2 hole-1: a verified brief whose only Evidence
// Runner cell self-labels "(non-implementer)" no longer counts as independently
// backed. FAIL-FIRST: against the old implementerAttributed (which stripped the
// literal "non-implementer" before the substring test) evidenceHasIndependentRow
// returned true and NO problem was raised, so this assertion failed; with the
// strip removed the self-label reads as implementer-attributed and the
// Evidence-independence problem fires. The Verified cell names a distinct runner
// so the ONLY problem on this brief is the Evidence-independence one.
func TestAttributionEvidenceNonImplementerSelfLabelRejected(t *testing.T) {
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-09", "independent (non-implementer) Evidence row") {
		t.Errorf("a \"(non-implementer)\" self-labelled Evidence row must NOT count as independent (ID-2 hole-1); got:\n%s", strings.Join(problems, "\n"))
	}
	// And it must not additionally read as a Verified-cell self-verification —
	// the Verified runner is a distinct token.
	if hasProblem(problems, "attr/brief-09", "self-verification") {
		t.Errorf("brief-09's distinct Verified runner must not be flagged as self-verification; got:\n%s", strings.Join(problems, "\n"))
	}
}

// TestImplementerAttributed pins the predicate directly (security-hardening
// ID-2 hole-1). A cell containing "implementer" in ANY spelling — plain or the
// self-labelled "(non-implementer)" — names the implementer; an honest
// independent runner token contains no such substring.
func TestImplementerAttributed(t *testing.T) {
	cases := []struct {
		cell string
		want bool
	}{
		{"implementer (Opus 4.8)", true},
		{"Implementer", true},              // case-insensitive
		{"worker (non-implementer)", true}, // ID-2 hole-1: a self-label is still a self-assertion
		{"sonnet verifier (non-implementer)", true},
		{"non-implementer", true},
		{"opus-verifier", false},
		{"sonnet-verifier (verify-desk)", false},
		{"human:alex", false},
		{"", false},
	}
	for _, c := range cases {
		if got := implementerAttributed(c.cell); got != c.want {
			t.Errorf("implementerAttributed(%q) = %v, want %v", c.cell, got, c.want)
		}
	}
}

// TestSelfVerificationReasonNonImplementerToken pins that a Verified runner
// token of "non-implementer" (or "implementer") is now flagged — the same
// hole-1 fix reaches the Verified-cell path via implementerAttributed.
func TestSelfVerificationReasonNonImplementerToken(t *testing.T) {
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 non-implementer"); r == "" {
		t.Error(`a verifier token of "non-implementer" is a self-assertion and must be flagged`)
	}
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 opus-verifier"); r != "" {
		t.Errorf("a distinct verifier token must not be flagged; got %q", r)
	}
}

// --- committer-identity cross-check (security-hardening ID-2, hole-2) ---

// gitAvailable reports whether a real git binary is on PATH; the identity
// cross-check tests need actual commits.
func gitAvailable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH; skipping committer-identity cross-check tests")
	}
}

// attrGitInit initialises a repo with gpg signing disabled; commits are made by
// gitCommitAs (evidenceactor_test.go), which pins author+committer per call so
// gitPath{First,Last}AuthorIdentity read a controlled %ae.
func attrGitInit(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "commit.gpgsign", "false")
}

const identBriefTmpl = `---
schema: brief-v1
brief: gitattr/%s
title: t
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
authored: 2026-07-08 by Fable session (test)
sources: ["s"]
---

# Brief %s

## Evidence

| # | Command | Exit | Result | Date | Runner |
|---|---------|------|--------|------|--------|
| 1 | ` + "`go test ./...`" + ` | 0 | ok | 2026-07-08 | opus-verifier |
`

// writeIdentStream lays down a docs/streams/gitattr board with the given brief
// rows (num -> filename) all at verified status with distinct Verified runners.
func writeIdentStream(t *testing.T, root string, briefs []struct{ num, file string }) {
	t.Helper()
	dir := filepath.Join(root, "docs", "streams", "gitattr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var rows strings.Builder
	for _, b := range briefs {
		rows.WriteString("| " + b.num + " | [t](./" + b.file + ") | 0 | S | verified | 2026-07-08 opus-verifier | 2026-07-08 model:sonnet |\n")
		body := strings.ReplaceAll(identBriefTmpl, "%s", b.num)
		if err := os.WriteFile(filepath.Join(dir, b.file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readme := "---\nstream: gitattr\nstatus: active\npriority: P1\ntrack: platform\n---\n\n# Gitattr\n\n## Briefs\n\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n" +
		"|---|-------|------|--------|--------|----------|----------|\n" + rows.String()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
}

func attrProblemsAndNotices(t *testing.T, root string) (problems, notices []string) {
	t.Helper()
	streams, _, err := loadStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	return attributionProblems(streams)
}

// TestAttributionIdentityCrossCheckMultiIdentity: in a repo with more than one
// committer identity, a brief whose authoring and most-recent (Evidence-adding)
// commit share ONE identity — and whose Verified/Evidence tokens self-label as
// independent (the token layer alone would pass it) — is a hard PROBLEM: the
// security-hardening/27 Task 2 selfVerification escalation (assay#1116).
// A brief whose authoring and Evidence commits are under DISTINCT identities is
// not flagged at all — the healthy independent case.
func TestAttributionIdentityCrossCheckMultiIdentity(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	writeIdentStream(t, root, []struct{ num, file string }{
		{"01", "brief-01-t.md"}, // will stay single-identity (author == last committer)
		{"02", "brief-02-t.md"}, // will get a distinct last committer
	})
	attrGitInit(t, root)
	gitCommitAs(t, root, "Alice", "alice@example.com", "author both briefs")
	// A distinct identity re-touches brief-02 only (an independent re-run),
	// leaving brief-01's first==last identity as alice.
	b2 := filepath.Join(root, "docs", "streams", "gitattr", "brief-02-t.md")
	f, err := os.OpenFile(b2, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("\n<!-- independent re-run touch -->\n")
	f.Close()
	gitCommitAs(t, root, "Bob", "bob@example.com", "bob re-touches brief-02")

	problems, notices := attrProblemsAndNotices(t, root)
	joinedProblems := strings.Join(problems, "\n")
	if !strings.Contains(joinedProblems, "committer-identity cross-check") || !strings.Contains(joinedProblems, "brief-01") {
		t.Fatalf("want a hard committer-identity PROBLEM naming brief-01 (author==last committer, self-labeled "+
			"independent, multi-identity repo); got problems:\n%s\nnotices:\n%s", joinedProblems, strings.Join(notices, "\n"))
	}
	if strings.Contains(joinedProblems, "brief-02") {
		t.Errorf("brief-02 has distinct authoring/Evidence identities and must NOT be flagged; got:\n%s", joinedProblems)
	}
	joinedNotices := strings.Join(notices, "\n")
	if strings.Contains(joinedNotices, "brief-01") {
		t.Errorf("brief-01's finding is now a hard PROBLEM, not also a NOTICE (no double-reporting); got notices:\n%s", joinedNotices)
	}
}

// TestAttributionIdentitySameIdentityAlreadyTokenFlagged: a multi-identity repo
// where the same-identity brief's OWN tokens already read as self-verification
// (verifier token == author token) is not double-flagged by the identity layer
// as a second hard PROBLEM — the token-level check already failed it. The
// identity layer instead surfaces a bounded corroborating NOTICE, so the
// signal is still visible without manufacturing a duplicate failure.
func TestAttributionIdentitySameIdentityAlreadyTokenFlagged(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "gitattr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// authored-by token and Verified runner token are identical ("fable") —
	// selfVerificationReason already fails this brief on tokens alone.
	body := `---
schema: brief-v1
brief: gitattr/01
title: t
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
authored: 2026-07-08 by fable session (test)
sources: ["s"]
---

# Brief 01

## Evidence

| # | Command | Exit | Result | Date | Runner |
|---|---------|------|--------|------|--------|
| 1 | ` + "`go test ./...`" + ` | 0 | ok | 2026-07-08 | fable |
`
	if err := os.WriteFile(filepath.Join(dir, "brief-01-t.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// A second brief, healthy/independent, in the SAME README from the start —
	// this repo's brief history then carries more than one identity (identity
	// IS discriminating here) without a later README overwrite dropping brief-01's row.
	body2 := strings.ReplaceAll(identBriefTmpl, "%s", "02")
	if err := os.WriteFile(filepath.Join(dir, "brief-02-t.md"), []byte(body2), 0o644); err != nil {
		t.Fatal(err)
	}
	readme := "---\nstream: gitattr\nstatus: active\npriority: P1\ntrack: platform\n---\n\n# Gitattr\n\n## Briefs\n\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n" +
		"|---|-------|------|--------|--------|----------|----------|\n" +
		"| 01 | [t](./brief-01-t.md) | 0 | S | verified | 2026-07-08 fable | 2026-07-08 model:sonnet |\n" +
		"| 02 | [t](./brief-02-t.md) | 0 | S | verified | 2026-07-08 opus-verifier | 2026-07-08 model:sonnet |\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	attrGitInit(t, root)
	gitCommitAs(t, root, "Alice", "alice@example.com", "author both briefs")
	// Bob re-touches brief-02 only, giving it a distinct last committer so this
	// repo's identity set has more than one member; brief-01 stays single-
	// identity (alice authored, alice is still the last committer).
	f, err := os.OpenFile(filepath.Join(dir, "brief-02-t.md"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("\n<!-- independent re-run touch -->\n")
	f.Close()
	gitCommitAs(t, root, "Bob", "bob@example.com", "bob re-touches brief-02, distinct identity")

	problems, notices := attrProblemsAndNotices(t, root)
	joinedProblems := strings.Join(problems, "\n")
	if !strings.Contains(joinedProblems, "brief-01") || !strings.Contains(joinedProblems, "self-verification") {
		t.Fatalf("want brief-01's token-level self-verification PROBLEM; got:\n%s", joinedProblems)
	}
	// Exactly one PROBLEM should name brief-01 — not a second one from the
	// identity layer duplicating the token-level finding.
	count := strings.Count(joinedProblems, "brief-01")
	if count != 1 {
		t.Errorf("want brief-01 named in exactly one PROBLEM (no identity-layer duplicate); got %d mentions:\n%s", count, joinedProblems)
	}
	joinedNotices := strings.Join(notices, "\n")
	if !strings.Contains(joinedNotices, "committer-identity cross-check") || !strings.Contains(joinedNotices, "brief-01") {
		t.Errorf("want a corroborating identity NOTICE naming brief-01 (already flagged above); got:\n%s", joinedNotices)
	}
}

// TestAttributionIdentityCrossCheckMechanicalTouchNotMasked: the false-positive
// shape assay#1277's own review demonstrated live against this repo's tree — a
// brief IS genuinely independently verified (a distinct identity's commit lands
// inside its "## Evidence" section), but a LATER, UNRELATED, repo-wide mechanical
// commit (a formatting pass, a brief-schema migration) also touches the file
// OUTSIDE the Evidence section and, under the whole-file "most recent commit
// touching the path" signal, resets the apparent last-toucher back to the
// authoring identity. That must not read as a same-identity selfVerification
// PROBLEM: evidenceSectionTouchedByOtherIdentity's precision refinement asks
// whether an identity other than the author EVER touched the "## Evidence"
// section specifically, not just who touched the file (or even the section)
// most recently, and must see straight through the later, unrelated commit.
//
// brief-02 here is NOT decoration: without a second brief whose first/last git
// identities genuinely differ, this repo's `idents` set collapses to exactly
// one member ({alice}) — brief-01's own first (oldest: alice) and last
// (newest: alice's mechanical touch) identities are equal by this test's own
// design — and attributionProblems takes the single-identity "inconclusive"
// branch for the WHOLE repo before ever building the escalation candidate list,
// so evidenceSectionTouchedByOtherIdentity is never even called. brief-02
// establishes that identity genuinely discriminates in this repo (its own
// first=alice, last=bob) without itself becoming a same-identity candidate.
func TestAttributionIdentityCrossCheckMechanicalTouchNotMasked(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	writeIdentStream(t, root, []struct{ num, file string }{
		{"01", "brief-01-t.md"}, // the brief under test
		{"02", "brief-02-t.md"}, // control: establishes multi-identity, not itself a candidate
	})
	attrGitInit(t, root)
	gitCommitAs(t, root, "Alice", "alice@example.com", "alice authors brief-01 and brief-02")

	b1 := filepath.Join(root, "docs", "streams", "gitattr", "brief-01-t.md")
	b2 := filepath.Join(root, "docs", "streams", "gitattr", "brief-02-t.md")

	// Control: Bob touches brief-02 only, giving it a distinct last identity
	// (first=alice, last=bob) so this repo's `idents` set has more than one
	// member — identity genuinely discriminates here — without brief-02
	// itself becoming a same-identity candidate.
	appendLine(t, b2, "<!-- bob's independent touch on the control brief -->")
	gitCommitAs(t, root, "Bob", "bob@example.com", "bob touches brief-02 (control, distinct identity)")

	// Bob genuinely, independently re-verifies brief-01: a real edit INSIDE the
	// "## Evidence" section (which runs to EOF in this fixture, so any append
	// lands there).
	appendLine(t, b1, "| 2 | `go vet ./...` | 0 | ok | 2026-07-09 | bob-verifier |")
	gitCommitAs(t, root, "Bob", "bob@example.com", "bob independently re-verifies brief-01")

	// A LATER, unrelated, repo-wide mechanical commit by Alice touches brief-01
	// again — but only its title line, well OUTSIDE the "## Evidence" section —
	// the exact shape of the repo-wide brief-v1->v2 migration commit the review
	// traced. This is also the LAST commit to touch brief-01, so the fast
	// whole-file index now reads first=alice, last=alice for brief-01 — a
	// same-identity escalation CANDIDATE — even though bob's genuinely
	// independent commit sits in its Evidence-section history in between.
	body, err := os.ReadFile(b1)
	if err != nil {
		t.Fatal(err)
	}
	mechanical := strings.Replace(string(body), "# Brief 01", "# Brief 01 (mechanical title touch)", 1)
	if mechanical == string(body) {
		t.Fatal("test fixture assumption broke: title line not found to rewrite")
	}
	if err := os.WriteFile(b1, []byte(mechanical), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitAs(t, root, "Alice", "alice@example.com", "alice: unrelated mechanical title touch")

	problems, _ := attrProblemsAndNotices(t, root)
	joinedProblems := strings.Join(problems, "\n")
	if strings.Contains(joinedProblems, "brief-01") {
		t.Fatalf("brief-01 was independently re-verified by bob inside the Evidence section; a later, unrelated "+
			"mechanical commit by alice outside that section must not mask that and false-flag a "+
			"selfVerification PROBLEM; got:\n%s", joinedProblems)
	}
	if strings.Contains(joinedProblems, "brief-02") {
		t.Errorf("brief-02 has distinct authoring/last-toucher identities and must NOT be flagged; got:\n%s", joinedProblems)
	}
}

// TestAttributionIdentityCrossCheckAddendumAfterVerificationNotMasked: a second,
// distinct false-positive shape found live against this repo's own tree
// (docs/streams/desk-tools/brief-08, docs/streams/forge-gitlab/brief-08) once
// the mechanical-touch case above was fixed: a brief IS genuinely independently
// verified (a distinct identity's commit lands inside "## Evidence"), and a
// LATER commit by the ORIGINAL AUTHOR also touches the Evidence section — but
// only to append a caveat/addendum (e.g. a security-review residual note) next
// to the already-independent row, never to re-verify or replace it. Scoping the
// signal to "whoever touched Evidence MOST RECENTLY" (even when correctly
// scoped to the section, not the whole file) gets this wrong: the independent
// commit is still in that section's history, just not the newest entry.
// evidenceSectionTouchedByOtherIdentity must see the independent commit
// wherever it sits in the section's history, not only at the top.
//
// brief-02 here plays the same load-bearing role as in the test above: without
// it, brief-01's own first (alice) and last (alice's addendum) identities are
// this repo's ONLY identities, the `idents` set collapses to one member, and
// attributionProblems never reaches the escalation-candidate path at all.
func TestAttributionIdentityCrossCheckAddendumAfterVerificationNotMasked(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	writeIdentStream(t, root, []struct{ num, file string }{
		{"01", "brief-01-t.md"}, // the brief under test
		{"02", "brief-02-t.md"}, // control: establishes multi-identity, not itself a candidate
	})
	attrGitInit(t, root)
	gitCommitAs(t, root, "Alice", "alice@example.com", "alice authors brief-01 and brief-02")

	b1 := filepath.Join(root, "docs", "streams", "gitattr", "brief-01-t.md")
	b2 := filepath.Join(root, "docs", "streams", "gitattr", "brief-02-t.md")

	// Control: Bob touches brief-02 only — same role as the test above.
	appendLine(t, b2, "<!-- bob's independent touch on the control brief -->")
	gitCommitAs(t, root, "Bob", "bob@example.com", "bob touches brief-02 (control, distinct identity)")

	// Bob genuinely, independently re-verifies brief-01: a real edit INSIDE the
	// "## Evidence" section.
	appendLine(t, b1, "| 2 | `go vet ./...` | 0 | ok | 2026-07-09 | bob-verifier |")
	gitCommitAs(t, root, "Bob", "bob@example.com", "bob independently re-verifies brief-01")

	// A LATER commit by Alice — the ORIGINAL AUTHOR — appends a caveat next to
	// Bob's already-independent verification, still INSIDE the "## Evidence"
	// section, and is the LAST commit to touch brief-01. This is the
	// desk-tools/brief-08 shape: the implementer recording a residual found by
	// security review, not re-verifying anything. The fast whole-file index now
	// reads first=alice, last=alice for brief-01 (a same-identity candidate),
	// and — unlike the test above — bob's independent commit sits INSIDE the
	// same Evidence-section line range alice's own last commit touches, so a
	// signal scoped only to "most recently touched within Evidence" would still
	// get this wrong.
	appendLine(t, b1, "Carried residual -- could-not-close: see #1234.")
	gitCommitAs(t, root, "Alice", "alice@example.com", "alice: record carried residual in Evidence")

	problems, _ := attrProblemsAndNotices(t, root)
	joinedProblems := strings.Join(problems, "\n")
	if strings.Contains(joinedProblems, "brief-01") {
		t.Fatalf("brief-01 was independently re-verified by bob inside the Evidence section; alice's later "+
			"same-section addendum (a caveat, not a re-verification) must not mask that earlier independent "+
			"commit and false-flag a selfVerification PROBLEM; got:\n%s", joinedProblems)
	}
	if strings.Contains(joinedProblems, "brief-02") {
		t.Errorf("brief-02 has distinct authoring/last-toucher identities and must NOT be flagged; got:\n%s", joinedProblems)
	}
}

// TestAttributionIdentitySingleIdentityInconclusive: a repo whose entire brief
// history is one git identity emits exactly one aggregate "inconclusive" NOTICE
// — the loud, honest degradation that commit metadata cannot corroborate
// independence — and never a hard problem. This is the DELIBERATE legitimate
// exception to the security-hardening/27 Task 2 escalation (assay#1116): a
// repo/bot workflow where every commit shares one git identity by design (a
// solo-maintainer repo, or a house that commits everything under one App
// identity) gives commit metadata nothing to discriminate on, so escalating
// here would be a new false-positive class, not a caught independence gap.
// Escalation to a hard PROBLEM only applies once this repo's history shows
// MORE than one identity (see TestAttributionIdentityCrossCheckMultiIdentity).
func TestAttributionIdentitySingleIdentityInconclusive(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	writeIdentStream(t, root, []struct{ num, file string }{{"01", "brief-01-t.md"}})
	attrGitInit(t, root)
	gitCommitAs(t, root, "Solo", "solo@example.com", "author brief")

	problems, notices := attrProblemsAndNotices(t, root)
	if len(problems) != 0 {
		t.Fatalf("no hard problems expected; got:\n%s", strings.Join(problems, "\n"))
	}
	joined := strings.Join(notices, "\n")
	if !strings.Contains(joined, "inconclusive") || !strings.Contains(joined, "solo@example.com") {
		t.Errorf("want one aggregate single-identity inconclusive NOTICE naming the identity; got:\n%s", joined)
	}
}

// TestAttributionIdentityUntrackedDegradesLoudly: when .git exists but a brief
// file has no commit history (untracked / just added), the cross-check degrades
// LOUDLY with a per-brief NOTICE — never a silent pass.
func TestAttributionIdentityUntrackedDegradesLoudly(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	writeIdentStream(t, root, []struct{ num, file string }{{"01", "brief-01-t.md"}})
	attrGitInit(t, root) // .git present, but nothing committed -> brief has no history

	problems, notices := attrProblemsAndNotices(t, root)
	if len(problems) != 0 {
		t.Fatalf("no hard problems expected; got:\n%s", strings.Join(problems, "\n"))
	}
	joined := strings.Join(notices, "\n")
	if !strings.Contains(joined, "could not cross-check") || !strings.Contains(joined, "brief-01") {
		t.Errorf("an untracked brief under a .git repo must degrade loudly with a per-brief NOTICE; got:\n%s", joined)
	}
}

// TestSelfLabelHole is the assay#766 fixture the Verify table names directly
// (verify-integrity/04 item 3): a `verified` brief cannot be greened by having
// its Evidence Runner cell — or its Verified cell — self-label
// "(non-implementer)" instead of naming a real independent runner. Both paths
// (evidenceHasIndependentRow via the shared testdata/attribution corpus'
// brief-09, and selfVerificationReason directly) are exercised so the fixture
// pins the whole issue, not just one of its two holes.
func TestSelfLabelHole(t *testing.T) {
	// Evidence-row path: brief-09's Evidence Runner cell reads
	// "sonnet verifier (non-implementer)" — a self-label, not an independent
	// runner — and must still raise the independence problem (assay#766 hole-1).
	problems := attrProblems(t)
	if !hasProblem(problems, "attr/brief-09", "independent (non-implementer) Evidence row") {
		t.Errorf(`assay#766: a "(non-implementer)" self-labelled Evidence Runner cell must not count `+
			"as an independent row; got:\n%s", strings.Join(problems, "\n"))
	}

	// Verified-cell path: the cell's runner TOKEN (verifiedTokenRe captures one
	// \S+ word after the date, matching the board's single-token Verified-cell
	// convention) is itself the bare self-label and must be flagged as
	// self-verification, not accepted as a distinct runner.
	if r := selfVerificationReason("2026-07-08 by Fable session", "2026-07-08 non-implementer"); r == "" {
		t.Error(`assay#766: a Verified cell reading "non-implementer" is a self-assertion and ` +
			"must be flagged as self-verification, not accepted as independent")
	}
}

// regression: #7918
func TestGemini4VerifierFloor(t *testing.T) {
	for _, c := range []struct {
		runner string
		below  bool
	}{
		{"gemini-4-hydrogen", true},
		{"hydrogen-verifier", true},
		{"gemini-4-argon", true},
		{"gemini-4-neon", false},
		{"gemini-4-carbon", false},
		// Existing cases are unchanged.
		{"gemini-verifier", false},
		{"gemini-2.5-flash", true},
		{"glm-5.2-verifier", false},
		{"opus-verifier", false},
	} {
		if got := belowFloorRunner(c.runner); got != c.below {
			t.Errorf("belowFloorRunner(%q) = %v, want %v", c.runner, got, c.below)
		}
	}
}
