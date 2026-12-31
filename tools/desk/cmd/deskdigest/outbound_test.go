package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Invented, and assembled from fragments: the push check reads the added lines of this file.
var (
	outEmail = "person" + "@" + "corp-mail.dev"
	outPhone = "+1 (415) " + "555 0100"
)

// The digest is written through `gh`, never through the checking Forge, so nothing ran the
// personal-data and self-containment layers over it.
//
// regression: #1989
func TestOutboundCheckGatesDigest(t *testing.T) {
	const private, public = "medici-finance/assay", "example-org/example-k8s"
	open := []existing{{Number: 77, Title: "Decision digest 2026-W33", State: "OPEN"}}
	for _, tc := range []struct {
		name, target, issueTitle, rule, override string
		search                                   []existing
		exit, writes                             int
	}{
		{name: "create_email", target: private, issueTitle: "ask " + outEmail, rule: deskkit.RulePIIEmail, exit: deskkit.ExitRefused},
		{name: "edit_email", target: private, issueTitle: "ask " + outEmail, rule: deskkit.RulePIIEmail, search: open, exit: deskkit.ExitRefused},
		{name: "create_phone", target: private, issueTitle: "call " + outPhone, rule: deskkit.RulePIIPhone, exit: deskkit.ExitRefused},
		{name: "public_names_private_repo", target: public, issueTitle: "fix the docs wording", rule: deskkit.RuleSelfContainPrefix, exit: deskkit.ExitRefused},
		{name: "clean", target: private, issueTitle: "fix the docs wording", writes: 1},
		{name: "override", target: private, issueTitle: "ask " + outEmail, override: "an invented address in a fixture", writes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &ghScript{labels: []string{needsDecisionLabel, humanOnlyLabel}, search: tc.search,
				issues:  map[string][]ghIssue{needsDecisionLabel: {oneIssue(11, tc.issueTitle, "")}},
				created: "https://example.invalid/i/91"}
			g.install(t)
			args := []string{"--post", "--digest-repo", tc.target, "--repos", "example-org/tracker",
				"--now", fixedNow.Format(time.RFC3339), "--week", "2026-W33", "--rulings", writeRulings(t)}
			if tc.override != "" {
				args = append(args, "--"+deskkit.ScanOverrideFlag, tc.override)
			}
			var out, errb bytes.Buffer
			err := dispatch(args, &out, &errb)
			if got := deskkit.ExitCodeOf(err); got != tc.exit {
				t.Errorf("exit = %d, want %d: %v", got, tc.exit, err)
			}
			if tc.rule != "" && (err == nil || !strings.Contains(err.Error(), tc.rule)) {
				t.Errorf("the refusal does not name %s: %v", tc.rule, err)
			}
			if n := len(g.argvsMatching("create")) + len(g.argvsMatching("edit")); n != tc.writes {
				t.Errorf("writes = %d, want %d", n, tc.writes)
			}
		})
	}
}

// The digest's own credential scan runs before the outbound check and has no override: the
// flag is for the layers after it. With or without the flag, nothing is written.
//
// regression: #1989
func TestDigestCredentialNoOverride(t *testing.T) {
	title := "rotate gh" + "p_" + strings.Repeat("c", 36) // invented
	for name, extra := range map[string][]string{
		"plain":    nil,
		"override": {"--" + deskkit.ScanOverrideFlag, "an invented credential in a fixture"},
	} {
		t.Run(name, func(t *testing.T) {
			g := &ghScript{labels: []string{needsDecisionLabel, humanOnlyLabel},
				issues:  map[string][]ghIssue{needsDecisionLabel: {oneIssue(11, title, "")}},
				created: "https://example.invalid/i/91"}
			g.install(t)
			args := append([]string{"--post", "--digest-repo", "medici-finance/assay", "--repos", "example-org/tracker",
				"--now", fixedNow.Format(time.RFC3339), "--week", "2026-W33", "--rulings", writeRulings(t)}, extra...)
			var out, errb bytes.Buffer
			err := dispatch(args, &out, &errb)
			if !deskkit.IsRefused(err) {
				t.Fatalf("exit = %d, want a refusal: %v", deskkit.ExitCodeOf(err), err)
			}
			if !strings.Contains(err.Error(), "GitHub token prefix") {
				t.Errorf("the refusal is not the credential scan's: %v", err)
			}
			if n := len(g.argvsMatching("create")) + len(g.argvsMatching("edit")); n != 0 {
				t.Errorf("writes = %d, want 0", n)
			}
		})
	}
}
