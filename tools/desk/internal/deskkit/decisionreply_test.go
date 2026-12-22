package deskkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/workref"
)

// pastedReply is what a driver gets by copying the "How to reply" block of a composed
// decision issue and replacing only the option placeholder.
func pastedReply(t *testing.T, body string) string {
	t.Helper()
	_, rest, ok := strings.Cut(body, "How to reply:")
	if !ok {
		t.Fatalf("no reply instructions in:\n%s", body)
	}
	_, rest, ok = strings.Cut(rest, "\n```text\n")
	if !ok {
		t.Fatalf("no pasteable reply block in:\n%s", body)
	}
	block, _, ok := strings.Cut(rest, "\n```\n")
	if !ok {
		t.Fatalf("unterminated reply block in:\n%s", body)
	}
	return strings.Replace(block, "<option>", "1", 1)
}

// composeDecisionBody runs ensure as a dry run on a brief in dir and returns the body it
// would file.
func composeDecisionBody(t *testing.T, dir string) (body, stderr string) {
	t.Helper()
	run := runDecisionCase(t, dir, newFakeDecisionForge(t, filepath.Join(dir, "forge")), true)
	if run.res.Code != 0 {
		t.Fatalf("exit %d:\n%s", run.res.Code, run.err)
	}
	_, body = dryRunBody(t, run.out)
	return body, run.err
}

// A reply copied from the composed body binds at the ruling gate, after the cutover.
// statusgen's gate reads the same body.golden files (TestDecisionReplyStatusgenGate).
//
// regression: #7560
func TestDecisionReplyPassesGate(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("testdata", "decisionreply"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, declared string
		version        uint64
	}{
		{"plain", "example:ex:sdlc:18", 2},
		{"elided", "sdlc/18", 3},
		{"carded", "example:ex:sdlc:18", 1},
		{"synth", "example:ex:sdlc:18", 4}, // the composed-core path
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(root, tc.name)
			body, _ := composeDecisionBody(t, dir)
			declaring, registry := rsgRegistry(t)
			got := RulingSubjectGate(RulingSubjectInput{
				Comment: &RulingCommentObservation{Repo: rsgRepo, Issue: rsgIssue, ID: rsgComment,
					Author: Account{Login: rsgHuman, Type: "User"}, Body: pastedReply(t, body),
					CreatedAt: rsgPost, UpdatedAt: rsgPost},
				Issue:         &RulingIssueObservation{Repo: rsgRepo, Number: rsgIssue, Body: body},
				ExpectedRepo:  rsgRepo,
				ExpectedIssue: rsgIssue,
				ExpectedID:    rsgComment,
				Roster:        Config{HumanLogins: map[string]string{"example": rsgHuman}},
				Declared:      tc.declared,
				Version:       tc.version,
				Declaring:     declaring,
				Registry:      registry,
			})
			if got.State != workref.Bound || got.Legacy {
				t.Fatalf("the pasted reply does not bind: %+v\nreply:\n%s", got, pastedReply(t, body))
			}
			want, err := os.ReadFile(filepath.Join(dir, "body.golden"))
			if err != nil {
				t.Fatal(err)
			}
			if body+"\n" != string(want) {
				t.Errorf("composed body differs from body.golden:\n%s", body)
			}
		})
	}
}

// Where no line would be accepted, the body says so and offers no line to paste.
//
// regression: #7560
func TestDecisionReplyNoSubject(t *testing.T) {
	const head = "---\nbrief: example:ex:sdlc:18\ntitle: T\ngate: human\n"
	const ask = "---\n\n## Human decision\n\n1. Yes.\n\n"
	const tail = "\nDefault if no answer: option 1 after 2026-12-01\n"
	card := func(version string) string {
		return rsgCard(version, "") + "\n"
	}
	for _, tc := range []struct{ name, brief, want string }{
		{"no version", head + ask + tail, "declares no `version:`"},
		{"quoted version", head + "version: \"2\"\n" + ask + tail, "declares no `version:`"},
		{"zero version", head + "version: 0\n" + ask + tail, "declares no `version:`"},
		{"card of another version", head + "version: 2\n" + ask + card("1") + tail, "does not name this brief and version"},
		{"unreadable card", head + "version: 2\n" + ask + "<!-- assay-card: {} -->\n" + tail, "on this issue cannot be read"},
		{"unparseable id", strings.Replace(head, "example:ex:sdlc:18", "DR-example", 1) + "version: 2\n" + ask + tail, "is not a brief reference"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "brief.md"), []byte(tc.brief), 0o644); err != nil {
				t.Fatal(err)
			}
			body, stderr := composeDecisionBody(t, dir)
			if !strings.Contains(body, "cannot take a ruling yet") || !strings.Contains(body, tc.want) {
				t.Errorf("body does not say why no reply can rule (%q):\n%s", tc.want, body)
			}
			if !strings.Contains(stderr, "NOTICE: no Ruling-Subject line") {
				t.Errorf("stderr lacks the notice:\n%s", stderr)
			}
			// An author's card stays in the body; no printed line may claim there is none.
			if strings.Contains(body, "card=none") && strings.Contains(body, rulingCardPrefix) {
				t.Errorf("body offers card=none beside a card:\n%s", body)
			}
		})
	}
}
