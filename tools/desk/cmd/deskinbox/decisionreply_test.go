package main

// decisionreply_test.go — on a decision-gate issue neither inbox printer may offer a reply the
// ruling gate refuses. The issue bodies are the composer's own golden files, the command is the
// one the shipped script prints, and what it would post is judged by the gate itself.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/workref"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	gateAsk = "\n## Options\n\n1. Keep 30 days (recommended)\n2. Keep 90 days\n\n" +
		"## How to answer\n\nReply \"" + gatePhrase + "\" to accept.\n"
	gatePhrase = "1 — it's fine (all of it), keep $HOME!now"
	gateMarker = "<!-- decision-gate: example:ex:sdlc:18 -->\n"
	gatePair   = "```text\nsdlc/18: <option>\nRuling-Subject: example:ex:sdlc:b-18@2 card=none\n```\n"
)

func gateItem() jqItem {
	return jqItem{Repo: "example-org/example-repo", Number: 41, Title: "Decision",
		URL: "https://example.invalid/issues/41", CreatedAt: "2026-12-02T09:00:00Z", Labels: []jqLabel{{Name: "needs-decision"}}}
}

// gateOracle renders one body through the script's program and checks that the port prints
// the same reply text.
func gateOracle(t *testing.T, body, author string) jqRenderedOut {
	t.Helper()
	requireJQ(t)
	t.Setenv("ASSAY_INBOX_TRUSTED_JSON", `["ada"]`)
	t.Setenv("ASSAY_INBOX_RATIFIER", "ada")
	t.Setenv("ASSAY_INBOX_APPS_JSON", `[]`)
	t.Setenv("DRIVER_LOGIN", "example-human")
	got := runOracleFormat(t, extractJQFMTProgram(t), gateItem(), jqDetail{Body: body, Author: &jqCommentAuthor{Login: author}}, 0, 1)
	if port := buildRendered(toGoItem(gateItem()), issueDetail{Body: body}, 0, 1, time.Now()); port.Reply != got.Reply {
		t.Errorf("reply differs\n port:   %q\n script: %q", port.Reply, got.Reply)
	}
	return got
}

// postedBody types the command into a shell with a stub gh and returns the --body it got. bash
// reads it with history expansion on, as an interactive session does.
func postedBody(t *testing.T, shell, command string) string {
	t.Helper()
	dir := t.TempDir()
	stub := "#!/bin/sh\nif [ \"$1\" = auth ]; then echo example-token; exit 0; fi\n" +
		"while [ $# -gt 1 ]; do if [ \"$1\" = --body ]; then printf '%s' \"$2\" > \"$POSTED\"; fi; shift; done\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd, script := exec.Command(shell), command+"\n"
	if shell != "sh" {
		script = "set -o history\nset -H\n" + script
	}
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "POSTED="+filepath.Join(dir, "body"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", shell, err, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "body"))
	if err != nil {
		t.Fatalf("the command posted nothing: %s", command)
	}
	return string(raw)
}

// regression: #9628
func TestGateReplyCommandBinds(t *testing.T) {
	registry, err := workref.NewRegistry([]workref.Root{{Cell: "example", Repo: "ex"}}, []workref.Binding{{
		Identity: workref.Identity{Kind: workref.Brief, Cell: "example", Repo: "ex", Stream: "sdlc", Number: "18"},
		Key:      "00000000-0000-4000-8000-000000000018"}})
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
		{"synth", "example:ex:sdlc:18", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "deskkit", "testdata", "decisionreply", tc.name, "body.golden"))
			if err != nil {
				t.Fatal(err)
			}
			// The author's section with a recommended option takes the place of synth's own.
			filed, _, _ := strings.Cut(string(raw), "\n## Options\n")
			body := filed + gateAsk
			got := gateOracle(t, body, "ada")
			if !strings.Contains(got.Reply, "both lines") || strings.Contains(got.Reply, "nothing else is needed") {
				t.Errorf("reply shape: %q", got.Reply)
			}
			if strings.Contains(got.Command, "\n") {
				t.Errorf("the command spans lines, so the page would join them: %q", got.Command)
			}
			// The bash that expands `!` in single quotes inside double quotes is macOS's; this
			// holds the printed form to it on every host.
			if head, _, ok := strings.Cut(got.Command, "1 — it"); !ok || strings.Count(head, `"`)%2 != 0 {
				t.Errorf("the ruling text sits inside double quotes: %s", got.Command)
			}
			const at = "2026-12-02T10:00:00Z"
			for _, shell := range []string{"bash", "sh"} {
				posted := postedBody(t, shell, got.Command)
				if !strings.HasPrefix(posted, "sdlc/18: "+gatePhrase+"\n") {
					t.Errorf("%s: first line of %q", shell, posted)
				}
				res := deskkit.RulingSubjectGate(deskkit.RulingSubjectInput{
					Comment: &deskkit.RulingCommentObservation{Repo: "example-org/example-repo", Issue: 41, ID: 9001,
						Author: deskkit.Account{Login: "example-human", Type: "User"}, Body: posted, CreatedAt: at, UpdatedAt: at},
					Issue:        &deskkit.RulingIssueObservation{Repo: "example-org/example-repo", Number: 41, Body: body},
					ExpectedRepo: "example-org/example-repo", ExpectedIssue: 41, ExpectedID: 9001,
					Roster:   deskkit.Config{HumanLogins: map[string]string{"example": "example-human"}},
					Declared: tc.declared, Version: tc.version,
					Declaring: &workref.Context{Cell: "example", Repo: "ex"}, Registry: registry,
				})
				if res.State != workref.Bound || res.Legacy {
					t.Errorf("%s: the posted reply does not bind: %+v\n%s", shell, res, posted)
				}
			}
		})
	}
}

// Where the issue does not print one usable pair for its own brief, no command is offered and
// the reply says where the line comes from; it is never guessed.
//
// regression: #9628
func TestGateReplyUnderivable(t *testing.T) {
	const both, missing = "both lines", "Ask the desk for the two-line reply for brief example:ex:sdlc:18;"
	for _, tc := range []struct{ name, body, author, want string }{
		{"no line", gateMarker, "ada", missing},
		{"two lines", gateMarker + gatePair + gatePair, "ada", missing},
		{"indented line", gateMarker + strings.ReplaceAll(gatePair, "Ruling", "  Ruling"), "ada", missing},
		{"malformed line", gateMarker + strings.ReplaceAll(gatePair, "card=none", "card=maybe"), "ada", missing},
		{"line in a comment", gateMarker + "<!--\n" + gatePair + "-->\n", "ada", missing},
		{"no board line", gateMarker + strings.Replace(gatePair, "sdlc/18: <option>\n", "", 1), "ada", missing},
		{"pair of another brief", gateMarker + strings.ReplaceAll(gatePair, "18", "19"), "ada", missing},
		{"subject of another brief", gateMarker + strings.ReplaceAll(gatePair, "b-18", "b-19"), "ada", missing},
		{"subject of another repo", gateMarker + strings.ReplaceAll(gatePair, ":ex:", ":other:"), "ada", missing},
		{"escape in the subject", gateMarker + strings.ReplaceAll(gatePair, "b-18", "b-18\x1b[2K"), "ada", missing},
		{"direction mark in the subject", gateMarker + strings.ReplaceAll(gatePair, "b-18", "b-18\u202e"), "ada", missing},
		{"quote in the subject", gateMarker + strings.ReplaceAll(gatePair, "b-18", "b-18'"), "ada", missing},
		{"read as the ruling text, 1", gateMarker + gatePair + "\nRuling-\u200bSubject: example:ex:sdlc:b-19@2 card=none\n", "ada", missing},
		{"second line in other case", gateMarker + gatePair + "\n> ruling subject: example:ex:sdlc:b-19@2 card=none\n", "ada", missing},
		{"read as the ruling text, 2", gateMarker + "[x]: /u \"\n" + strings.ReplaceAll(gatePair, "```text\n", "") + "\"\n", "ada", missing},
		{"pair outside a fence", gateMarker + strings.NewReplacer("```text\n", "", "```\n", "").Replace(gatePair), "ada", missing},
		{"untrusted author", gateMarker + gatePair, "stranger", both},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gateOracle(t, tc.body+gateAsk, tc.author)
			if got.Command != commandNotDerivable {
				t.Errorf("command: %s", got.Command)
			}
			if !strings.Contains(got.Reply, tc.want) {
				t.Errorf("reply %q lacks %q", got.Reply, tc.want)
			}
		})
	}
}

// An issue with no brief marker, or one that gates a decision record, keeps the short reply.
//
// regression: #9628
func TestGateReplyOtherIssues(t *testing.T) {
	for _, marker := range []string{"", "<!-- decision-gate: DR-example -->\n"} {
		got := gateOracle(t, marker+gateAsk, "ada")
		if got.Reply != "reply with one letter (A/B) — nothing else is needed." || !strings.Contains(got.Command, " --body '1 — ") {
			t.Errorf("%q: reply %q\ncommand %s", marker, got.Reply, got.Command)
		}
	}
}

// regression: #9628
func TestShowGateReply(t *testing.T) {
	f := readyDecisionFixture(t)
	const options = "\n## Options\nA. Today\nB. Tomorrow"
	for body, want := range map[string]string{
		gateMarker + gatePair + options: "both lines",
		gateMarker + options:            "deskdecision ensure",
		options:                         "your chosen option (A/B).",
	} {
		f.issue.Body = body
		act := screenDecision(f.issue, inboxAction{URL: f.issue.URL}, nil).Act
		if !strings.HasPrefix(act, "Reply on "+f.issue.URL) || !strings.Contains(act, want) {
			t.Errorf("act %q lacks %q", act, want)
		}
	}
}
