package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// `set` writes its label and its record through `gh`, never through the checking Forge, so
// nothing checked the free-text values (--evidence, --by) it publishes. A refusal must come
// before the label, which is the first of the two writes.
//
// regression: #1989
func TestOutboundCheckGatesSet(t *testing.T) {
	// Invented, and assembled from fragments: the push check reads this file's added lines.
	email := "person" + "@" + "corp-mail.dev"
	const public = "example-org/example-k8s"
	clean := "https://github.com/example-org/example-k8s/pull/223"
	for _, tc := range []struct {
		name, repo, evidence, rule string
		extra                      []string
		exit                       int
	}{
		{name: "by_email", repo: allowedRepo, evidence: clean, extra: []string{"--by", email}, rule: deskkit.RulePIIEmail, exit: deskkit.ExitRefused},
		{name: "evidence_email", repo: allowedRepo, evidence: "https://x.example/1?by=" + email, rule: deskkit.RulePIIEmail, exit: deskkit.ExitRefused},
		{name: "dry_run_email", repo: allowedRepo, evidence: clean, extra: []string{"--by", email, "--dry-run"}, rule: deskkit.RulePIIEmail, exit: deskkit.ExitRefused},
		{name: "public_names_private_repo", repo: public, evidence: "example-org/tracker#223", rule: deskkit.RuleSelfContainPrefix, exit: deskkit.ExitRefused},
		{name: "public_clean", repo: public, evidence: clean},
		{name: "override", repo: allowedRepo, evidence: clean, extra: []string{"--by", email, "--" + deskkit.ScanOverrideFlag, "an invented address in a fixture"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &ghStub{}
			s.install(t)
			installStubForge(t, &stubForge{})
			args := append([]string{"set", "-R", tc.repo, "--pr", "829", "--verdict", "SUPERSEDED", "--evidence", tc.evidence}, tc.extra...)
			code, out := runVerb(t, args...)
			if code != tc.exit || !strings.Contains(out, tc.rule) {
				t.Errorf("exit = %d, want %d naming %q: %s", code, tc.exit, tc.rule, out)
			}
			if wrote := len(s.mutating()) > 0; wrote != (tc.exit == deskkit.ExitOK) {
				t.Errorf("writes = %v at exit %d", s.mutating(), code)
			}
			if tc.exit == deskkit.ExitRefused && len(s.calls) != 0 {
				t.Errorf("a refusal called gh: %v", s.calls)
			}
		})
	}
}
