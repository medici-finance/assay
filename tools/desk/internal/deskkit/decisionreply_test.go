package deskkit

import (
	"encoding/json"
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

// Every listed element name is refused, opening, closing and in capitals, and the script holds
// the same list.
//
// regression: #9628
func TestDecisionElementNames(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "plugins", "assay", "scripts", "assay-inbox.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "\ndef elementnames: \""+decisionElementNames+"\";\n") {
		t.Error("assay-inbox.sh's elementnames differs from decisionElementNames")
	}
	names := strings.Split(decisionElementNames, "|")
	names = append(names, strings.Fields("script style template title textarea xmp plaintext noscript noembed noframes "+
		"iframe details summary picture video audio object embed base svg math")...)
	for _, n := range names {
		for _, tag := range []string{"<" + n + ">", "</" + n + ">", "<" + strings.ToUpper(n) + " x>"} {
			if !decisionMayHide([]string{"Use " + tag + " here."}) {
				t.Errorf("%s is not refused", tag)
			}
		}
	}
}

// A dry run on an open issue filed before the line was printed gives the reply it lacks, and
// that reply binds against the issue as it stands. A dispatch, a closed issue and an issue that
// prints its own line get nothing.
//
// regression: #9628
func TestDecisionOlderIssueReply(t *testing.T) {
	const core = "Context.\n\n1. Keep.\n2. Delete.\n"
	const marker = "<!-- decision-gate: example:ex:sdlc:18 -->\n\nOlder filing.\n\n" + core
	const line = "\n```text\nsdlc/18: <option>\nRuling-Subject: example:ex:sdlc:b-18@2 card=none\n```\n"
	const differs = "decision text on the issue differs from the brief as it reads now"
	for _, tc := range []struct {
		name, fm, state, body string
		live, want, differs   bool
		synth                 bool
		core                  string
	}{
		{name: "one paragraph", state: "OPEN", core: "Keep or delete?\n", body: strings.Replace(marker, core, "Keep or delete?\n", 1), want: true},
		{name: "not carried, 4", state: "OPEN", core: "Keep or delete?\n", body: strings.Replace(marker, core, "See [x](/u \"\nKeep or delete?\n\").\n", 1), differs: true},
		{name: "not carried, 5", state: "OPEN", core: "Keep or delete?\n", body: strings.Replace(marker, core, "See ![x](/u '\nKeep or delete?\n').\n", 1), differs: true},
		{name: "not carried, 6", state: "OPEN", core: "Keep or delete?\n", body: strings.Replace(marker, core, "```mermaid\n\nKeep or delete?\n\n```\n", 1), differs: true},
		{name: "marker match", state: "OPEN", body: marker, want: true},
		{name: "frontmatter", fm: "decision-issue: 41\n", state: "open", body: marker, want: true},
		{name: "indented line", state: "OPEN", body: marker + strings.ReplaceAll(line, "Ruling", "  Ruling"), want: true},
		{name: "line of another brief", state: "OPEN", body: marker + strings.ReplaceAll(line, "18", "19"), want: true},
		{name: "options swapped", state: "OPEN", body: strings.NewReplacer("Keep", "Delete", "Delete", "Keep").Replace(marker), differs: true},
		{name: "swapped, frontmatter", fm: "decision-issue: 41\n", state: "OPEN", body: strings.NewReplacer("Keep", "Delete", "Delete", "Keep").Replace(marker), differs: true},
		{name: "option dropped since", state: "OPEN", body: marker + "3. Archive.\n", differs: true},
		{name: "option added since", state: "OPEN", body: strings.Replace(marker, "2. Delete.\n", "", 1), differs: true},
		{name: "not carried, 1", state: "OPEN", body: strings.Replace(marker, core, "Another question.\n\n<!--\n"+core+"-->\n", 1), differs: true},
		{name: "not carried, 2", state: "OPEN", body: strings.Replace(marker, core, "<details>\n\n"+core+"\n</details>\n", 1), differs: true},
		{name: "not carried, 3", state: "OPEN", body: strings.Replace(marker, core, "[x]: /u '\n"+core+"'\n", 1), differs: true},
		{name: "carried", state: "OPEN", body: marker + "\n<!-- note -->\n", want: true},
		{name: "synthesized text", state: "OPEN", body: strings.Replace(marker, core, decisionSynthesizedCore(nil), 1), synth: true, want: true},
		{name: "dispatch", state: "OPEN", body: marker, live: true},
		{name: "closed", state: "CLOSED", body: marker},
		{name: "own line", state: "OPEN", body: marker + line},
		{name: "own line, older version", state: "OPEN", body: marker + strings.ReplaceAll(line, "@2", "@1"), want: true},
		{name: "issue of another brief", fm: "decision-issue: 41\n", state: "OPEN", body: strings.Replace(marker, ":18", ":19", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			text := core
			if tc.core != "" {
				text = tc.core
			}
			brief := "---\nbrief: example:ex:sdlc:18\ntitle: T\ngate: human\nversion: 2\n" + tc.fm + "---\n\n## Human decision\n\n" + text
			if tc.synth {
				brief, _, _ = strings.Cut(brief, "\n## Human decision")
			}
			if err := os.WriteFile(filepath.Join(dir, "brief.md"), []byte(brief), 0o644); err != nil {
				t.Fatal(err)
			}
			f := newFakeDecisionForge(t, filepath.Join(dir, "forge"))
			f.issues[rsgIssue] = fakeDecisionIssue{Number: rsgIssue, State: tc.state, Body: tc.body}
			if tc.fm == "" {
				if err := os.Mkdir(filepath.Join(dir, "forge"), 0o755); err != nil {
					t.Fatal(err)
				}
				raw, _ := json.Marshal([]fakeDecisionIssue{f.issues[rsgIssue]})
				if err := os.WriteFile(filepath.Join(dir, "forge", "decision_gate_example_ex_sdlc_18.json"), raw, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			run := runDecisionCase(t, dir, f, !tc.live)
			if run.res.State != "exists" {
				t.Fatalf("%+v\n%s", run.res, run.err)
			}
			if tc.differs {
				if !strings.Contains(run.err, differs) || strings.Contains(run.err, "<option>") {
					t.Errorf("a changed brief must be named and offer no reply:\n%s", run.err)
				}
				return
			}
			if !tc.want {
				if run.err != "" {
					t.Errorf("unexpected output:\n%s", run.err)
				}
				return
			}
			if !strings.Contains(run.err, "derived from the brief as it reads now, not copied from the issue") {
				t.Errorf("the reply is not labelled as derived:\n%s", run.err)
			}
			if strings.Contains(run.err, "as filed") {
				t.Errorf("a derived reply claims to match the issue as filed:\n%s", run.err)
			}
			declaring, registry := rsgRegistry(t)
			got := RulingSubjectGate(RulingSubjectInput{
				Comment: &RulingCommentObservation{Repo: rsgRepo, Issue: rsgIssue, ID: rsgComment,
					Author: Account{Login: rsgHuman, Type: "User"}, Body: pastedReply(t, run.err),
					CreatedAt: rsgPost, UpdatedAt: rsgPost},
				Issue:         &RulingIssueObservation{Repo: rsgRepo, Number: rsgIssue, Body: tc.body},
				ExpectedRepo:  rsgRepo,
				ExpectedIssue: rsgIssue,
				ExpectedID:    rsgComment,
				Roster:        Config{HumanLogins: map[string]string{"example": rsgHuman}},
				Declared:      "example:ex:sdlc:18",
				Version:       2,
				Declaring:     declaring,
				Registry:      registry,
			})
			if got.State != workref.Bound || got.Legacy {
				t.Errorf("the reply does not bind: %+v\n%s", got, run.err)
			}
		})
	}
}

// An older issue whose brief declares no usable version, or whose card a gate refuses, gets the
// reason alone: nothing to hand to the person answering.
//
// regression: #9628
func TestDecisionOlderNoReply(t *testing.T) {
	const core = "1. Keep.\n2. Delete.\n"
	for _, tc := range []struct{ name, version, extra, want string }{
		{"no version", "", "", "the brief declares no `version:`"},
		{"card a gate refuses", "version: 2\n", "\n" + rsgCard("2", `,"x":1`) + "\n", "the typed card on this issue is not one both ruling gates accept"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			brief := "---\nbrief: example:ex:sdlc:18\ntitle: T\ngate: human\ndecision-issue: 41\n" + tc.version + "---\n\n## Human decision\n\n" + core
			if err := os.WriteFile(filepath.Join(dir, "brief.md"), []byte(brief), 0o644); err != nil {
				t.Fatal(err)
			}
			f := newFakeDecisionForge(t, filepath.Join(dir, "forge"))
			f.issues[rsgIssue] = fakeDecisionIssue{Number: rsgIssue, State: "OPEN",
				Body: "<!-- decision-gate: example:ex:sdlc:18 -->\n\n" + core + tc.extra}
			got := runDecisionCase(t, dir, f, true).err
			if !strings.Contains(got, "No reply is offered: "+tc.want) || !strings.Contains(got, "cannot take a ruling yet") {
				t.Errorf("the notice does not say why:\n%s", got)
			}
			if strings.Contains(got, "give it to the person answering") || strings.Contains(got, "<option>") {
				t.Errorf("the notice also offers a reply:\n%s", got)
			}
		})
	}
}

// deskGateBinds puts comment to this module's ruling gate on issue body, for the brief at
// version 2.
func deskGateBinds(t *testing.T, comment, body string) bool {
	t.Helper()
	declaring, registry := rsgRegistry(t)
	got := RulingSubjectGate(RulingSubjectInput{
		Comment: &RulingCommentObservation{Repo: rsgRepo, Issue: rsgIssue, ID: rsgComment,
			Author: Account{Login: rsgHuman, Type: "User"}, Body: comment, CreatedAt: rsgPost, UpdatedAt: rsgPost},
		Issue:         &RulingIssueObservation{Repo: rsgRepo, Number: rsgIssue, Body: body},
		ExpectedRepo:  rsgRepo,
		ExpectedIssue: rsgIssue,
		ExpectedID:    rsgComment,
		Roster:        Config{HumanLogins: map[string]string{"example": rsgHuman}},
		Declared:      "example:ex:sdlc:18",
		Version:       2,
		Declaring:     declaring,
		Registry:      registry,
	})
	return got.State == workref.Bound && !got.Legacy
}

// The composer prints a reply only when both gates bind the same one. testdata/decisioncard
// records, per card, which reply each gate binds: "none", "card" (its digest) or "" (neither).
// statusgen's TestDecisionCardStatusgenGate holds the other column to its gate.
//
// regression: #9628
func TestDecisionCardBothGates(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "decisioncard", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Card, Desk, Statusgen string }
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatal(len(cases), err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			issue := "<!-- decision-gate: example:ex:sdlc:18 -->\n\n" + tc.Card + "\n"
			reply := func(card string) string {
				return "sdlc/18: 1\nRuling-Subject: example:ex:sdlc:b-18@2 card=" + card
			}
			digest := "none"
			if i := strings.Index(tc.Card, rulingCardPrefix); i >= 0 {
				line, _, _ := strings.Cut(tc.Card[i:], "\n")
				digest = workref.CardDigest(strings.TrimSuffix(line, "`"))
			}
			binds := ""
			if deskGateBinds(t, reply("none"), issue) {
				binds = "none"
			} else if deskGateBinds(t, reply(digest), issue) {
				binds = "card"
			}
			if binds != tc.Desk {
				t.Errorf("this gate binds %q, recorded %q", binds, tc.Desk)
			}
			dir := t.TempDir()
			brief := "---\nbrief: example:ex:sdlc:18\ntitle: T\ngate: human\nversion: 2\n---\n\n## Human decision\n\n1. Yes.\n\n" + tc.Card + "\n\nDefault if no answer: option 1 after 2026-12-01\n"
			if err := os.WriteFile(filepath.Join(dir, "brief.md"), []byte(brief), 0o644); err != nil {
				t.Fatal(err)
			}
			body, _ := composeDecisionBody(t, dir)
			want := tc.Desk != "" && tc.Desk == tc.Statusgen
			if got := strings.Contains(body, "\n```text\nsdlc/18: <option>\n"); got != want {
				t.Errorf("reply printed = %v, want %v:\n%s", got, want, body)
			}
			if want && !deskGateBinds(t, pastedReply(t, body), body) {
				t.Errorf("the printed reply does not bind:\n%s", body)
			}
		})
	}
}

// The console's own decision comments (deskd TestDecisionBodyRulingSubject writes them on the
// "plain" issue) carry a subject line this gate binds, given an author it accepts.
func TestConsoleReplyGate(t *testing.T) {
	issue, err := os.ReadFile(filepath.Join("testdata", "decisionreply", "plain", "body.golden"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"console", "signed"} {
		comment, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deskd", "internal", "answer", "testdata", "rulingsubject", name+".golden"))
		if err != nil {
			t.Fatal(err)
		}
		if !deskGateBinds(t, string(comment), string(issue)) {
			t.Errorf("%s: the comment does not bind:\n%s", name, comment)
		}
	}
}
