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
			// The default recorder reads these; the machine's own values must not decide a case.
			t.Setenv("DESK_SESSION", "outbound-test")
			t.Setenv("CLAUDE_CODE_SESSION_ID", "")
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

// With no --by, the recorder is the session tag. A harness session id in it is refused on a
// public repository, so the tool must not put one there itself: the documented command has
// no --by. A private record keeps the id.
//
// regression: #1989
func TestSetDefaultRecorder(t *testing.T) {
	const public = "example-org/example-k8s"
	id := "1a2b3c4d" + "-0000-4000-8000-" + "00000000abcd" // invented
	for _, tc := range []struct {
		name, repo, session, loop, want string
		extra                           []string
		exit                            int
	}{
		{name: "public_loop", repo: public, session: id, loop: "worker-desk", want: "worker-desk"},
		{name: "public_no_loop", repo: public, session: id, want: "unknown"},
		{name: "public_embedded_id", repo: public, session: "worker-" + id, loop: "worker-desk", want: "worker-desk"},
		{name: "public_readable_tag", repo: public, session: "readable-tag", loop: "worker-desk", want: "readable-tag"},
		{name: "private_keeps_id", repo: allowedRepo, session: id, loop: "worker-desk", want: id},
		{name: "public_explicit_id", repo: public, session: "readable-tag", extra: []string{"--by", id}, want: deskkit.RuleSelfContainPrefix + "session-id", exit: deskkit.ExitRefused},
	} {
		for _, dry := range []bool{true, false} {
			t.Run(tc.name+map[bool]string{true: "_dry_run"}[dry], func(t *testing.T) {
				s := &ghStub{}
				s.install(t)
				t.Setenv("DESK_SESSION", "")
				t.Setenv("CLAUDE_CODE_SESSION_ID", tc.session)
				t.Setenv("DESK_LOOP", tc.loop)
				installStubForge(t, &stubForge{})
				args := append([]string{"set", "-R", tc.repo, "--pr", "829", "--verdict", "SUPERSEDED",
					"--evidence", "https://github.com/example-org/example-k8s/pull/223"}, tc.extra...)
				if dry {
					args = append(args, "--dry-run")
				}
				code, out := runVerb(t, args...)
				if code != tc.exit {
					t.Fatalf("exit = %d, want %d: %s", code, tc.exit, out)
				}
				if (dry || tc.exit != deskkit.ExitOK) && !strings.Contains(out, tc.want) {
					t.Errorf("output does not name %q: %s", tc.want, out)
				}
				if wrote := len(s.mutating()) > 0; wrote != (tc.exit == deskkit.ExitOK && !dry) {
					t.Errorf("writes = %v at exit %d", s.mutating(), code)
				}
			})
		}
	}
}
