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

// Refuse a reply line in author text: nothing is filed, on a real run or a dry run.
//
// regression: F-refuse-reply-line-in-author-text
func TestDecisionAuthorReplyLine(t *testing.T) {
	const line = "Ruling-Subject: example:ex:sdlc:18@2 card=none"
	digest := "Ruling-Subject: sdlc/18@2 card=sha256:" + strings.Repeat("a", 64)
	brief := func(title, front, decision string) string {
		s := "---\nbrief: example:ex:sdlc:18\ntitle: " + title + "\ngate: human\nversion: 2\n" + front + "---\n"
		if decision != "" {
			s += "\n## Human decision\n\n1. Yes.\n\n" + decision + "\n\nDefault if no answer: none — blocks until answered\n"
		}
		return s
	}
	const inTitle, inText, html = "title carries a `Ruling-Subject:` line", "decision text carries a `Ruling-Subject:` line", "title carries raw HTML"
	const textHTML, textDef, idChar = "decision text carries raw HTML", "decision text carries a link reference definition", "id carries a backtick"
	const titleCtl, textCtl, split = "title carries a control character", "decision text carries a control character", "together carry the parts of a reply line"
	const mention = "The `Ruling-Subject:` line names the brief at a version, such as `sdlc/18@2`."
	const drawn, math = "not on the plain-code list", "decision text carries a math command"
	for _, tc := range []struct{ name, brief, want string }{
		{"title", brief(line, "", "Pick."), inTitle},
		{"title mid-line", brief("Pick one "+line, "", "Pick."), inTitle},
		{"title folded", brief(">-\n  Pick one\n  "+line, "", "Pick."), inTitle},
		{"title entity", brief("Pick Ruling&#45;Subject: sdlc/18@2 card=none", "", "Pick."), inTitle},
		{"title tag", brief("Pick <b>one</b>", "", "Pick."), html},
		{"title comment", brief("Pick <!-- one", "", "Pick."), html},
		{"title uneven code", brief("Pick `<b>``", "", "Pick."), html},
		{"id", strings.Replace(brief("T", "", "Pick."), "sdlc:18\n", "sdlc:18 "+line+"\n", 1), "id carries a `Ruling-Subject:` line"},
		{"text", brief("T", "", line), inText},
		{"text digest", brief("T", "", digest), inText},
		{"text indented", brief("T", "", "   "+line), inText},
		{"text malformed", brief("T", "", "Ruling-Subject: soon"), inText},
		{"text CRLF", brief("T", "", "Pick.\r\n"+line+"\r\nPick."), inText},
		{"text fenced", brief("T", "", "```text\nsdlc/18: 1\n"+line+"\n```"), inText},
		{"text quoted", brief("T", "", "> "+line), inText},
		{"text list item", brief("T", "", "- [x] "+line), inText},
		{"text code span", brief("T", "", "Paste `"+line+"`."), inText},
		{"text emphasis", brief("T", "", "- **Ruling-Subject:** sdlc/18@2 card=none"), inText},
		{"text tag", brief("T", "", "Pick.<br>Ruling<i></i>-Subject: sdlc/18@2 card=none</br>"), textHTML},
		{"text wrapped", brief("T", "", "<p>\nRuling-Subject:\nsdlc/18@2 card=none\n</p>"), inText},
		{"synthesized gate-why", brief("T", "gate-why: "+line+"\n", ""), inText},
		{"synthesized why", brief("T", "why: >-\n  Pick one.\n  "+line+"\n", ""), inText},
		{"synthesized risk", brief("T", "risk: "+line+"\n", ""), inText},
		{"synthesized effort", brief("T", "effort: "+line+"\n", ""), inText},

		{"text wrapped mention", brief("T", "", "Say which text goes in the reply, for example the\n`Ruling-Subject:` line the tool prints."), "sits inside a line"},
		{"title leading mention", brief("Ruling-Subject: line missing from older issues", "", "Pick."), "sits inside a line"},
		{"text chars 1", brief("T", "", "Pick Ruling-\u200bSubject: sdlc/18@2 card=none"), inText},
		{"text chars 2", brief("T", "", "Pick Ruling-&#8203;Subject: sdlc/18@2 card=none"), inText},
		{"text chars 3", brief("T", "", "Pick Ruling\u2011Subject: sdlc/18@2 card=none"), inText},
		{"text chars 4", brief("T", "", "Pick Ruling-Subject:\u00a0sdlc/18@2 card=none"), inText},
		{"text html 1", brief("T", "", "Pick Ruling<i title=\">\"></i>-Subject: sdlc/18@2 card=none"), textHTML},
		{"text html 2", brief("T", "", "Pick `a <b`.\n\nRuling<i></i>-Subject: sdlc/18@2 card=none"), textHTML},
		{"text html 3", brief("T", "", "Pick Ruling<!-->-Subject: sdlc/18@2 card=none\n\n<!-- x -->"), textHTML},
		{"text html 4", brief("T", "", "Pick ` one\n`<b>` two."), textHTML},
		{"text html 5", brief("T", "", "| a | b |\n|---|---|\n| `x | <b>y` |"), textHTML},
		{"text html 6", brief("T", "", "```\nx\n```\n<b>y"), textHTML},
		{"text html 7", brief("T", "", "- a\n  ```\n\n<b>y\n\n  ```"), textHTML},
		{"text html 8", brief("T", "", "> ~~~\n\n```\nx\n```\n<b>y"), textHTML},
		{"text html 9", brief("T", "", rsgCard("2", "")+"<b>x"), textHTML},
		{"text html 10", brief("T", "", "<!-- a\nb --> <b>x"), textHTML},
		{"text html 11", brief("T", "", "<!-- a\n<!-- b -->\n<b>x\n-->"), textHTML},
		{"text html 12", brief("T", "", "```\n<!-- a\n```\n<b>x\n-->"), textHTML},
		{"text html 13", brief("T", "", "- a\n  ~~~\n<!-- a -->\n<b>x"), textHTML},
		{"text html 14", brief("T", "", "Pick <!-- a --> one"), textHTML},
		{"text link 1", brief("T", "", "Pick [Ruling-][x]Subject: sdlc/18@2 card=none\n\n[x]: /u"), textDef},
		{"text link 2", brief("T", "", "Pick [Ruling-][]Subject: sdlc/18@2 card=none\n\n[Ruling-]: /u"), textDef},
		{"text link 3", brief("T", "", "Pick [Ruling-]Subject: sdlc/18@2 card=none\n\n> [Ruling-]:\n> /u"), textDef},
		{"text link 4", brief("[Ruling-][x]Subject: sdlc/18@2 card=none", "", "[x`]: /u`\n[x]: /u"), textDef},
		{"text link 5", brief("T", "", "Pick.\n\n- [x\n  y]: /u"), textDef},
		{"text link 6", brief("T", "", "- [ ] [x]: /u\n\n[Ruling-][x]Subject: sdlc/18@2 card=none"), textDef},
		{"text link 7", brief("T", "", "- [x] [x]: /u\n\n[Ruling-][x]Subject: sdlc/18@2 card=none"), textDef},
		{"text link 8", brief("T", "", "1. [ ] [x]: /u\n\n[Ruling-][x]Subject: sdlc/18@2 card=none"), textDef},
		{"text link 9", brief("T", "", "1. [x] [x]: /u\n\n[Ruling-][x]Subject: sdlc/18@2 card=none"), textDef},
		{"text link 10", brief("T", "", "> - [ ] [x]: /u\n\n[Ruling-][x]Subject: sdlc/18@2 card=none"), textDef},
		{"text link 11", brief("T", "", "> 1. [X] [x]: /u\n\n[Ruling-][x]Subject: sdlc/18@2 card=none"), textDef},
		{"text link 12", brief("[Ruling-][x]Subject: sdlc/18@2 card=none", "", "- [ ] [x]: /u"), textDef},
		{"text link 13", brief("T", "", "Pick [one][x].\n\n- [ ] [x]: /u"), textDef},
		{"text link 14", brief("T", "", "Pick ![one][x].\n\n- [ ] [x]: /u.png"), textDef},
		{"text link 15", brief("Pick [one][x]", "", "1. [x] [x]: /u"), textDef},
		{"text link 16", brief("Pick ![one][x]", "", "> - [ ] [x]: /u.png"), textDef},
		{"text link 17", brief("T", "", "Pick `a[0]: x`."), textDef},
		{"title link", brief("Pick a[0]: x", "", "Pick."), "title carries a link reference definition"},
		{"text fence 1", brief("T", "", "````text\n```\n````\n<b>x</b>"), textHTML},
		{"text fence 2", brief("T", "", "```text\n``` text\n```\n<b>x</b>"), textHTML},
		{"id chars 1", strings.Replace(brief("T", "", "Pick."), "sdlc:18\n", "sdlc:18` x\n", 1), idChar},
		{"id chars 2", strings.Replace(brief("T", "", "Pick."), "sdlc:18\n", "sdlc:18 <i>\n", 1), idChar},
		{"text html 15", brief("T", "", "<!-- a --!>\n<b>x\n-->"), textHTML},
		{"text html piped span", brief("T", "", "Run `cmd <a|b>` now."), textHTML},
		{"text html comment no space", brief("T", "", "<!--note-->\nPick."), textHTML},
		{"text html comment indented", brief("T", "", "- a\n  <!-- note -->"), textHTML},
		{"text html comment bare opener", brief("T", "", "<!--\nnote\n-->"), textHTML},
		{"text list mention", brief("T", "", "- `Ruling-Subject:` line is printed"), "sits inside a line"},
		{"text heading mention", brief("T", "", "### Ruling-Subject: line"), "sits inside a line"},
		{"title break 1", brief("T\r  ````", "", "````\n<b>x\n````"), titleCtl},
		{"title break 2", brief("T\r~~~~", "", "~~~~\n<b>x\n~~~~"), titleCtl},
		{"title break 3", brief("T\u2028x", "", "Pick."), titleCtl},
		{"id break", strings.Replace(brief("T", "", "~~~~\n<b>x\n~~~~"), "sdlc:18\n", "sdlc:18\r~~~~\n", 1), "id carries a control character"},
		{"text break 1", brief("T", "", "```\nx\r```\n<b>y\n```"), textCtl},
		{"text break 2", brief("T", "", "Pick \u202eeno\u202c."), textCtl},
		{"synthesized break", brief("T", "why: Pick\rone\n", ""), textCtl},
		{"text split 1", brief("T", "", "```\nRuling<i></i>-Subject: sdlc/18@2 card=none\n```"), split},
		{"text split 2", brief("T", "", "`Ruling-<i>Subject: sdlc/18@2 card=none`"), textHTML},
		{"text split 3", brief("T", "", "$$\nRul%x\ning-Subject: sdlc/18@2 card=none\n$$"), split},
		{"text drawn 1", brief("T", "", "```mermaid\ngraph TD\n```"), drawn},
		{"text drawn 2", brief("T", "", "- ~~~ m&#97;th\n  x\n  ~~~"), drawn},
		{"text math 1", brief("T", "", "Pick $\\text{one}$."), math},
		{"text math 2", brief("T", "", "$$\nx = \\text{one}\n$$"), math},
		{"text math 3", brief("T", "", "Pick $`x`$."), math},
		{"text math 4", brief("T", "", "$$\n\\text{one}\n\\hspace{0pt}\n$$"), math},
		{"text math 5", brief("T", "", "Pick $x\n\\text{one}$."), math},
		{"text math 6", brief("T", "", "$$\n  \\text{one}\n$$"), math},
		{"text math 7", brief("T", "", "Pick &#36;\\text{one}&#36;."), math},
		{"text math 8", brief("T", "", "Pick $&#92;text{one}$."), math},
		{"text math 9", brief("T", "", "Pick $\\&#116;ext{one}$."), math},
		{"text math 10", brief("T", "", "Pick $`x\ny`$."), math},
		{"text math 11", brief("T", "", "It costs $5.\n\nMatch `\\d+`."), math},
		{"text math listed block", brief("T", "", "- One:\n\n  ```text\n  $\\text{one}$\n  ```"), math},
		{"text math beside listed block", brief("T", "", "```text\n$\\text{one}$\n```\n\n- One:\n\n  ```text\n  x\n  ```"), math},
		{"title math 2", brief("Pick &#36;\\text{one}$", "", "Pick."), "title carries a math command"},
		{"title math 3", brief("Pick $&#92;text{one}$", "", "Pick."), "title carries a math command"},
		{"title math 4", brief("Pick $\\&#116;ext{one}$", "", "Pick."), "title carries a math command"},
		{"text break 3", brief("T", "", "Pick &#x202e;eno&#x202c;."), textCtl},
		{"text html beside listed block", brief("T", "", "```text\nup <cell>\n```\n\n- One:\n\n  ```text\n  x\n  ```"), textHTML},
		{"text html escape by piped span", brief("T", "", "Run `a|b` on \\<cell>."), textHTML},
		{"text html escape by wrapped span", brief("T", "", "Run `up\ncell` on \\<cell>."), textHTML},
		{"text mention with version and card", brief("T", "", mention+"\n\nThe last part reads `card=none`."), split},
		{"text mention with entity and card", brief("T", "", strings.Replace(mention, "-", "&#45;", 1)+"\n\nThe last part reads `card=none`."), split},
		{"text html comment beside listed block", brief("T", "", "<!-- a\nb -->\n\n- One:\n\n  ```text\n  x\n  ```"), "fit on one line"},
		{"title html 1", brief("Pick `up <cell>`", "", "Pick."), html},
		{"title html 2", brief(`Pick \<b>`, "", "Pick."), html},
		{"title html 3", brief("Pick <1`b@example.com> <b>one</b> `", "", "Pick."), html},
		{"title html 4", brief("Pick www.example.com/a`b <b>one</b> `", "", "Pick."), html},
		{"title html 5", brief("Pick a`b@example.com <b>one</b> `", "", "Pick."), html},
		{"title html 6", brief(`Pick www.example.com/a\<b>one`, "", "Pick."), html},
		{"text html 16", brief("T", "", "Run `up <cell>` now."), textHTML},
		{"text html 17", brief("T", "", `Run \<cell> now.`), textHTML},
		{"text html 18", brief("T", "", "Pick <1`b@example.com> <b>one</b> `"), textHTML},
		{"text html 19", brief("T", "", "Pick ftp://example.com/a`b <b>one</b> `"), textHTML},
		{"text html 20", brief("T", "", "Pick a`b@example.com <b>one</b> `"), textHTML},
		{"text html 21", brief("T", "", `Pick ftp://example.com/a\<b>one`), textHTML},
		{"text html 22", brief("T", "", "Pick www.example.com/a`b <b>one</b> `"), textHTML},
		{"text html 23", brief("T", "", `Pick www.example.com/a\<b>one`), textHTML},
		{"title math", brief("Pick $\\text{one}$", "", "Pick."), "title carries a math command"},
		{"synthesized tag", brief("T", "why: Pick <b>one</b>\n", ""), textHTML},

		{"clean", brief("Pick one", "", "Pick."), ""},
		{"clean code", brief("T", "", "Run `up CELL` or &lt;b>, 1 < 2, a[0] = x.\n\n```text\nup <cell>\n[x]: y\n- [ ] [x]: y\n```\n\n- [x] Pick `a|b`."), ""},
		{"clean comment", brief("T", "", "<!-- decision-trigger: creation\n\nfiled as it lands -->\nPick."), ""},
		{"clean card", brief("T", "", rsgCard("2", "")), ""},
		{"clean code span title", brief("Pick `up CELL` or ``a`b``, 1 < 2", "", "Pick."), ""},
		{"clean html shown", brief("Pick &lt;b>", "", "Run cmd &lt;a|b> now.\n\n```text\ncmd <a|b>\n<!--note-->\n```"), ""},
		{"clean CRLF", brief("T", "", "Pick.\r\n\r\n```text\r\nup <cell>\r\n```\r\n"), ""},
		{"clean prose", brief("Ruling subject to change", "", "Ruling subject to change. It costs $5 or $10, 20% more.\n\n```yaml\na: $x\\n\n```"), ""},
		{"clean words", brief("T", "", "Run `a|b` on cell, or `up\ncell`. Set HOME, match `\\d+`.\n\n- One:\n\n  ```text\n  \\text{one}\n  ```"), ""},
		{"clean dollar block", brief("T", "", "```text\n$\\text{one}$\n```\n\nIt costs $5."), ""},
		{"clean mention with version", brief("T", "", mention), ""},
		{"clean mention", brief("The Ruling-Subject: line", "", "Print the `Ruling-Subject:` line in the reply."), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "brief.md"), []byte(tc.brief), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, dryRun := range []bool{true, false} {
				f := newFakeDecisionForge(t, filepath.Join(dir, "forge"))
				run := runDecisionCase(t, dir, f, dryRun)
				if tc.want == "" {
					if run.res.Code != ExitOK {
						t.Errorf("dryRun=%v: refused clean text: %+v\n%s", dryRun, run.res, run.err)
					}
					continue
				}
				if run.res.Code != ExitRefused || len(f.filed) != 0 || !strings.Contains(run.err, tc.want) {
					t.Errorf("dryRun=%v: %+v filed=%d, want a refusal containing %q\n%s", dryRun, run.res, len(f.filed), tc.want, run.err)
				}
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

// Every brief with an issue still reports it: the check runs only before a filing.
//
// regression: F-refuse-reply-line-in-author-text
func TestDecisionAuthorLineExisting(t *testing.T) {
	dir := copyDecisionCase(t, "exists-current")
	p := filepath.Join(dir, "brief.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	const was = "Context: logs grow."
	if !strings.Contains(string(raw), was) {
		t.Fatal("the case no longer carries the text this test replaces")
	}
	text := strings.Replace(string(raw), was, "Ruling-Subject: sdlc/18@2 card=none", 1)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	run := runDecisionCase(t, dir, newFakeDecisionForge(t, filepath.Join(dir, "forge")), false)
	if run.res.State != "exists" {
		t.Errorf("result %+v\n%s", run.res, run.err)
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
// A "refused" card is one the author-text check does not let into a new issue at all.
//
// regression: #9628
func TestDecisionCardBothGates(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "decisioncard", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Card, Desk, Statusgen string
		Refused                     bool
	}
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
			var body string
			if tc.Refused {
				for _, dryRun := range []bool{true, false} {
					f := newFakeDecisionForge(t, filepath.Join(dir, "forge"))
					run := runDecisionCase(t, dir, f, dryRun)
					if run.res.Code != ExitRefused || len(f.filed) != 0 || !strings.Contains(run.err, "decision text carries raw HTML") {
						t.Errorf("dryRun=%v: %+v filed=%d, want a refusal\n%s", dryRun, run.res, len(f.filed), run.err)
					}
				}
				// An issue already on the forge can still hold such a card, so judge the reply too.
				body, _ = decisionReplyHelp([]string{"version: 2"}, "example:ex:sdlc:18", tc.Card, "this issue")
			} else {
				body, _ = composeDecisionBody(t, dir)
			}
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
