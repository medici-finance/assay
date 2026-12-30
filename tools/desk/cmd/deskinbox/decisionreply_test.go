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

// gateBriefFile is the brief of gateMarker as its repository holds it.
func gateBriefFile(version string) string {
	return "---\nbrief: example:ex:sdlc:18\ntitle: T\nversion: " + version + "\ngate: human\n---\n\n# T\n"
}

func gateItem() jqItem {
	return jqItem{Repo: "example-org/example-repo", Number: 41, Title: "Decision",
		URL: "https://example.invalid/issues/41", CreatedAt: "2026-12-02T09:00:00Z", Labels: []jqLabel{{Name: "needs-decision"}}}
}

// gateOracle renders one body through the script's program and checks that the port prints
// the same reply text. brief is the brief's file, "" when it could not be read.
func gateOracle(t *testing.T, body, author, brief string) jqRenderedOut {
	t.Helper()
	requireJQ(t)
	t.Setenv("ASSAY_INBOX_TRUSTED_JSON", `["ada"]`)
	t.Setenv("ASSAY_INBOX_RATIFIER", "ada")
	t.Setenv("ASSAY_INBOX_APPS_JSON", `[]`)
	t.Setenv("DRIVER_LOGIN", "example-human")
	got := runOracleFormat(t, extractJQFMTProgram(t), gateItem(), jqDetail{Body: body, BriefFile: brief, Author: &jqCommentAuthor{Login: author}}, 0, 1)
	if port := buildRendered(toGoItem(gateItem()), issueDetail{Body: body, Brief: brief}, 0, 1, time.Now()); port.Reply != got.Reply {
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
			dir := filepath.Join("..", "..", "internal", "deskkit", "testdata", "decisionreply", tc.name)
			raw, err := os.ReadFile(filepath.Join(dir, "body.golden"))
			if err != nil {
				t.Fatal(err)
			}
			brief, err := os.ReadFile(filepath.Join(dir, "brief.md"))
			if err != nil {
				t.Fatal(err)
			}
			// The author's section with a recommended option takes the place of synth's own.
			filed, _, _ := strings.Cut(string(raw), "\n## Options\n")
			body := filed + gateAsk
			got := gateOracle(t, body, "ada", string(brief))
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
			got := gateOracle(t, tc.body+gateAsk, tc.author, gateBriefFile("2"))
			if got.Command != commandNotDerivable {
				t.Errorf("command: %s", got.Command)
			}
			if !strings.Contains(got.Reply, tc.want) {
				t.Errorf("reply %q lacks %q", got.Reply, tc.want)
			}
		})
	}
}

// Bodies the checks before a reply refuse: no usable pair and no command.
//
// regression: #9628
func TestGateReplyRefused(t *testing.T) {
	const missing = "Ask the desk for the two-line reply"
	second := func(line string) string {
		return gateMarker + gatePair + "\n" + line + ": example:ex:sdlc:b-19@2 card=none\n"
	}
	for _, tc := range []struct{ name, body string }{
		{"refused 1", gateMarker + "<details>\n<summary>More</summary>\n\n" + gatePair + "\n</details>\n"},
		{"refused 2", gateMarker + "Notes. <div hidden>\n\n" + gatePair},
		{"refused 3", gateMarker + "Notes. <details\nclass=x>\n\n" + gatePair},
		{"refused 4", gateMarker + "Open `\n` <details> ` mark.\n\n" + gatePair},
		{"refused 5", gateMarker + "<!-- a ` --><details><!-- ` -->\n\n" + gatePair},
		{"refused 6", second("Ruling-Subj\u0435ct")},
		{"refused 7", second("\u03a1uling-Subject")},
		{"refused 8", second("\uff32\uff55\uff4c\uff49\uff4e\uff47-Subject")},
		{"refused 9", second("Ruling-Su\u0301bject")},
		{"refused 10", second("&#82;uling-Subject")},
		{"refused 11", second("<b class=\"x\">Ruling-Subject")},
		{"refused 12", second("Ruling<i>-Sub</i>ject")},
		{"refused 22", gateMarker + gatePair + "\n<details>\n\nMore.\n\n</details>\n"},
		{"refused 23", second("Text `<!--` here.\n\nRuling-Subject")},
		{"refused 24", second("```text\n<!--\n```\n\nRuling-Subject")},
		{"refused 25", second("Text <!-- here.\n\nRuling-Subject")},
		{"refused 26", second("[Ruling-](/u)Subject")},
		{"refused 27", "[x]: /u\n\n" + second("[Ruling-][x]Subject")},
		{"refused 28", second("[Ruling-](/u(x) \"y)\")Subject")},
		{"refused 29", second("[Ruling-](/u\n\"x\")Subject")},
		{"refused 30", second("&#82;ul**ing**-Subject")},
		{"refused 31", second(":memo: Ruling-Subject")},
		{"refused 32", second("Rul\u2170ng-Subject")},
		{"refused 33", second("\u24c7uling-Subject")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gateOracle(t, tc.body+gateAsk, "ada", gateBriefFile("2"))
			if got.Command != commandNotDerivable || !strings.Contains(got.Reply, missing) {
				t.Errorf("reply %q\ncommand %s", got.Reply, got.Command)
			}
		})
	}
}

// A bracketed placeholder within a line does not block the reply; a markup element does. The
// script and the port must agree on every item (gateOracle compares them).
//
// regression: #9628
func TestGateReplyBracketed(t *testing.T) {
	for text, want := range map[string]bool{
		"Use the <repo> root.":                 true,
		"Use <tracking checkout> and <NN>.":    true,
		"End of </repo> here.":                 true,
		"Use the <details> root.":              false,
		"Use the <DeTails> root.":              false,
		"End of </TITLE> here.":                false,
		"Use the <Script> root.":               false,
		"Use the <xmp > root.":                 false,
		"Use the <svg/> root.":                 false,
		"Use the <option> root.":               false,
		"Use the <repo name=x> root.":          false,
		"Use the <repo 'x'> root.":             false,
		"Use the <repo \"x\"> root.":           false,
		"Use the <!repo> root.":                false,
		"Use the <?repo?> root.":               false,
		"Use the <repo\nname> root.":           false,
		"Use the <<repo>details> root.":        false,
		"<repo>":                               false,
		"Use the <repo\u00e9> root.":           false,
		"See <https://example.invalid/\u00a0>": false,
		"Use the <repo> root.\n\n<summary>\n":  false,
	} {
		got := gateOracle(t, gateMarker+text+"\n\n"+gatePair+gateAsk, "ada", gateBriefFile("2"))
		if pair, command := strings.Contains(got.Reply, "both lines"), got.Command != commandNotDerivable; pair != want || command != want {
			t.Errorf("%q: pair %v, command %v, want %v", text, pair, command, want)
		}
	}
}

// A phrase taken from the `default:` line gets the same checks.
//
// regression: #9628
func TestGateReplyDefaultLine(t *testing.T) {
	const fork = "option: A — keep\noption: B — drop\n"
	const line = "default: B — drop\n"
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"accepted 1", fork + line, true},
		{"accepted 2", fork + line + "\n## Notes\n\nSee [x](/u).\n", true},
		{"accepted 3", "The <repo> root.\n\n" + fork + line, true},
		{"refused 1", "<details>\n\n" + fork + line + "\n</details>\n", false},
		{"refused 2", "Notes. <Template>\n\n" + fork + line, false},
		{"refused 3", fork + "<!-- <details> -->\n" + line, false},
		{"refused 4", fork + "<b hidden>" + line, false},
		{"refused 5", fork + line + "\n<details>\n\nMore.\n\n</details>\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gateOracle(t, tc.body, "ada", gateBriefFile("2"))
			if printed := strings.Contains(got.Command, "B — drop"); printed != tc.want || (!tc.want && got.Command != commandNotDerivable) {
				t.Errorf("printed %v, want %v: %s", printed, tc.want, got.Command)
			}
		})
	}
}

// The checks on the ruling phrase; the pair itself stays usable in every case.
//
// regression: #9628
func TestGateReplyPhrase(t *testing.T) {
	const say = "Reply \"1 — keep\" to accept.\n"
	for _, tc := range []struct {
		name, answer string
		want         bool
	}{
		{"refused 13", "[x]: /u\n\"1 — keep\"\n", false},
		{"refused 14", "[x]:\n/u\n'see\n\"1 — keep\"\nend'\n", false},
		{"refused 15", "[x\n\"1 — keep\"\ny]: /u\n", false},
		{"refused 16", "> [x]: /u\n> \"1 — keep\"\n", false},
		{"refused 17", "1. [x]: /u\n   \"1 — keep\"\n", false},
		{"refused 18", "[^x]: Note.\n\n    \"1 — keep\"\n", false},
		{"refused 19", "See [x](/u\n\"1 — keep\").\n", false},
		{"refused 20", "![\"1 — keep\"](/u)\n", false},
		{"accepted 1", say, true},
		{"accepted 2", "[x]: /u\n\"title\"\n\n" + say, true},
		{"accepted 3", "Reply \"1 — keep\", see [x](/u).\n", true},
		{"accepted 4", "The `<details>` tag stays. " + say, true},
		{"accepted 5", say + "\n## Notes\n\n```text\nMore.\n```\n\n<!-- note -->\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options, _, _ := strings.Cut(gateAsk, "Reply ")
			got := gateOracle(t, gateMarker+gatePair+options+tc.answer, "ada", gateBriefFile("2"))
			if !strings.Contains(got.Reply, "both lines") {
				t.Errorf("reply %q", got.Reply)
			}
			if printed := strings.Contains(got.Command, "1 — keep"); printed != tc.want || (!tc.want && got.Command != commandNotDerivable) {
				t.Errorf("printed %v, want %v: %s", printed, tc.want, got.Command)
			}
		})
	}
}

// A check may withdraw a command, never change it: where the first answer, option or default line
// of the issue is in doubt, no later one takes its place.
//
// regression: #9628
func TestGateReplyWithdrawn(t *testing.T) {
	const options = "## Options\n\n1. Keep (recommended)\n2. Drop\n\n"
	const answer = "## How to answer\n\nReply \"1 — keep\" to accept.\n"
	const either = "## How to answer\n\nReply \"1 — keep\" or \"2 — drop\".\n"
	const head = "## How to answer\n\n"
	const fork = "option: A — keep\noption: B — drop\n"
	for _, tc := range []struct{ name, body, want string }{
		{"accepted 1", options + answer, "1 — keep"},
		{"accepted 2", options + either, "1 — keep"},
		{"accepted 3", fork + "default: A — keep\n\ndefault: B — drop\n", "A — keep"},
		{"accepted 4", "See [x](/u \"y\").\n\n" + options + answer, "1 — keep"},
		{"refused 1", options + head + "Per the [guide](https://example.invalid/g), reply \"1 — keep\".\n\nA draft said \"1 — keep, and close\".\n", ""},
		{"refused 2", fork + "\n[Note]: agreed on Monday\ndefault: A — keep\n\ndefault: B — drop\n", ""},
		{"refused 3", fork + "\n[^1]: agreed on Monday\ndefault: A — keep\n\ndefault: B — drop\n", ""},
		{"refused 4", options + head + "``` \"1 — keep\"\nText.\n```\n", ""},
		{"refused 5", options + head + "~~~ \"1 — keep\"\nText.\n~~~\n", ""},
		{"refused 6", options + head + "| a |\n| --- |\n| b | \"1 — keep\" |\n", ""},
		{"refused 7", "## Options\n\n1. Keep\n1. Drop (recommended)\n\n" + either, ""},
		{"refused 8", either + "\n## Notes\n\n<details>\n\n" + options + "</details>\n", ""},
		{"refused 9", "## Options\n\n1. Keep (recommended)\n2. Drop `<!--` (recommended) `-->`\n\n" + either, ""},
		{"refused 10", "## Options\n\n1. Keep ![x (recommended) y](/u)\n2. Drop\n\n" + either, ""},
		{"refused 11", "## Options\n\n1. Keep [x](/u \"y (recommended) z\")\n2. Drop\n\n" + either, ""},
		{"refused 12", fork + "\nWe choose A, see [notes](/u \"x\ndefault: B — drop\ny\").\n", ""},
		{"refused 13", fork + "\nWe choose A. ![x\ndefault: B — drop\ny](/u)\n", ""},
		{"refused 14", fork + "\nWe choose A. ![x\ndefault: B — drop\ny][z]\n\n[z]: /u\n", ""},
		{"refused 15", fork + "\n```math\ndefault: B — drop\n```\n", ""},
		{"refused 16", fork + "\n```mermaid\ndefault: B — drop\n```\n", ""},
		{"refused 17", options + head + "```mermaid\n%% \"1 — keep\"\n```\n", ""},
		{"refused 18", fork + "default: B — drop\n\n<!--\noption: C — wait\n-->\n<details>\n\noption: D — stop\n\n</details>\n", ""},
		{"refused 19", options + head + "[x](/u 'y\n* \n\"1 — keep\"\nz')\n", ""},
		{"refused 20", fork + "\n$$\ndefault: B — drop\n$$\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gateOracle(t, tc.body, "ada", gateBriefFile("2"))
			if tc.want == "" && got.Command != commandNotDerivable || !strings.HasSuffix(got.Command, tc.want+"'") && tc.want != "" {
				t.Errorf("want %q: %s", tc.want, got.Command)
			}
		})
	}
}

// An issue with no brief marker, or one that gates a decision record, keeps the short reply.
//
// regression: #9628
func TestGateReplyOtherIssues(t *testing.T) {
	for _, marker := range []string{"", "<!-- decision-gate: DR-example -->\n"} {
		got := gateOracle(t, marker+gateAsk, "ada", "")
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
		act := screenDecision(f.issue, inboxAction{URL: f.issue.URL, brief: gateBriefFile("2")}, nil).Act
		if !strings.HasPrefix(act, "Reply on "+f.issue.URL) || !strings.Contains(act, want) {
			t.Errorf("act %q lacks %q", act, want)
		}
	}
}

// The gate judges the brief's current version. When the brief has moved past the version the
// issue prints, or its version is not known, neither printer offers the reply.
//
// regression: #9628
func TestGateReplyStaleBrief(t *testing.T) {
	const moved, unknown = "which is now at version 3, so a reply with that line is refused. ", "could not be confirmed. "
	now := gateBriefFile("2")
	for _, tc := range []struct{ name, brief, want string }{
		{"same version", now, ""},
		{"same version, comment, CRLF", strings.ReplaceAll(gateBriefFile("2 # note"), "\n", "\r\n"), ""},
		{"same version, board id", strings.Replace(now, "example:ex:sdlc:18", "\"sdlc/18\"", 1), ""},
		{"newer version", gateBriefFile("3"), moved},
		{"brief not read", "", unknown},
		{"no version", strings.Replace(now, "version: 2\n", "", 1), unknown},
		{"version only in the text", strings.Replace(now, "version: 2\n", "", 1) + "version: 2\n", unknown},
		{"two versions", strings.Replace(now, "version: 2\n", "version: 2\nversion: 3\n", 1), unknown},
		{"quoted version", gateBriefFile("\"2\""), unknown},
		{"zero-led version", gateBriefFile("02"), unknown},
		{"another brief", strings.Replace(now, ":18", ":19", 1), unknown},
		{"no brief id", strings.Replace(now, "brief: example:ex:sdlc:18\n", "", 1), unknown},
		{"open frontmatter", "---\nbrief: example:ex:sdlc:18\nversion: 2\n", unknown},
		{"no frontmatter", "version: 2\n" + now, unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gateOracle(t, gateMarker+gatePair+gateAsk, "ada", tc.brief)
			if tc.want == "" {
				if got.Command == commandNotDerivable || !strings.Contains(got.Reply, "both lines") {
					t.Errorf("command %s\nreply %q", got.Command, got.Reply)
				}
				return
			}
			if got.Command != commandNotDerivable {
				t.Errorf("command: %s", got.Command)
			}
			if !strings.Contains(got.Reply, "do not use the reply this issue prints") ||
				!strings.Contains(got.Reply, tc.want+"Ask the desk for the two-line reply") || strings.Contains(got.Reply, "both lines") {
				t.Errorf("reply %q lacks %q", got.Reply, tc.want)
			}
		})
	}
}

// briefForge serves the files of the tracker repository by path.
type briefForge struct {
	*showForge
	files map[string]string
}

func (f *briefForge) ReadFile(_ deskkit.ForgeRepo, in deskkit.ReadFileInput) (*deskkit.FileContent, error) {
	text, ok := f.files[in.File]
	return &deskkit.FileContent{Content: []byte(text), Exists: ok && in.Ref == "main"}, nil
}

// --show and the walk read the brief from the tracker's default branch, by its README link.
//
// regression: #9628
func TestGateReplyReadsBrief(t *testing.T) {
	const dir = "docs/streams/sdlc/"
	const readme = "| 18 | [T](brief-18-t.md) |\n| 19 | [U](brief-19-u.md) |\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"same version", map[string]string{dir + "README.md": readme, dir + "brief-18-t.md": gateBriefFile("2")}, "both lines"},
		{"newer version", map[string]string{dir + "README.md": readme, dir + "brief-18-t.md": gateBriefFile("3")}, "now at version 3"},
		{"no README", map[string]string{dir + "brief-18-t.md": gateBriefFile("2")}, "could not be confirmed"},
		{"two candidates", map[string]string{dir + "README.md": readme + "[V](brief-18-v.md)", dir + "brief-18-t.md": gateBriefFile("2"), dir + "brief-18-v.md": gateBriefFile("2")}, "could not be confirmed"},
		{"no file", map[string]string{dir + "README.md": readme}, "could not be confirmed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			show := readyDecisionFixture(t)
			show.issue.Body = gateMarker + gatePair + "\n## Options\nA. Today\nB. Tomorrow"
			f := &briefForge{show, tc.files}
			forgeFor = func(string, ...deskkit.RequestObserver) (deskkit.Forge, deskkit.ForgeRepo, error) {
				return f, deskkit.ForgeRepo{Owner: "example-org", Name: "tracker"}, nil
			}
			a, err := readInboxAction("example-org/tracker", 7)
			if err != nil || !strings.Contains(a.Act, tc.want) {
				t.Errorf("act %q lacks %q (%v)", a.Act, tc.want, err)
			}
		})
	}
}
