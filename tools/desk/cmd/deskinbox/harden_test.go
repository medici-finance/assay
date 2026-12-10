package main

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// hostile is a control sequence plus a bidi override and a zero-width space: the three
// shapes a forge-supplied string can use to rewrite what an operator's terminal shows.
const hostile = "\x1b[31m\u202e\u200b"

func noTerminalHazard(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// regression: #7423
func TestShowTypelessActors(t *testing.T) {
	f := readyDecisionFixture(t)
	a := inboxAction{URL: f.issue.URL}
	stamp := "2026-01-12T10:00:00Z"
	f.issue.Body = "## Options\nA. Only route"
	proposal := deskkit.Comment{Author: deskkit.Account{Login: "example-worker[bot]", ID: 300000006, Type: "Bot"},
		Body: "## Options\nA. Monday\nB. Tuesday", CreatedAt: stamp, UpdatedAt: stamp}
	if got := screenDecision(f.issue, a, []deskkit.Comment{proposal}); got.State != "ready" {
		t.Fatalf("control, typed proposal: %+v", got)
	}
	// The GitLab adapter reports no actor type. A trusted newer fork must not be
	// skipped in favor of the stale single-option body.
	proposal.Author.Type = ""
	if got := screenDecision(f.issue, a, []deskkit.Comment{proposal}); got.State != "unknown" || got.Owner != "desk" {
		t.Fatalf("typeless proposal: %+v", got)
	}
	f.issue.Body = "## Options\nA. Today\nB. Tomorrow"
	ruling := deskkit.Comment{Author: deskkit.Account{Login: "ada", ID: 2001, Type: "User"}, Body: "A.", CreatedAt: stamp, UpdatedAt: stamp}
	if got := screenDecision(f.issue, a, []deskkit.Comment{ruling}); got.State != "screened" {
		t.Fatalf("control, typed ruling: %+v", got)
	}
	// Missing identity evidence never grants ruling authority, and never lets the
	// decision go back to the human as if no reply had been given.
	ruling.Author.Type = ""
	got := screenDecision(f.issue, a, []deskkit.Comment{ruling})
	if got.State != "unknown" || got.Owner != "desk" || got.Evidence != "" {
		t.Fatalf("typeless ruling: %+v", got)
	}
	// An unrelated typeless author changes nothing.
	ruling.Author = deskkit.Account{Login: "stranger", ID: 5}
	if got := screenDecision(f.issue, a, []deskkit.Comment{ruling}); got.State != "ready" {
		t.Fatalf("typeless stranger: %+v", got)
	}
}

// regression: #8629 — the inbox screen reads the same parse as the close: a bare `a` on an
// ask whose numbered options carry `(a)`/`(b)` labels under a bold Options label is a ruling.
func TestShowLetteredLabelRuling(t *testing.T) {
	f := readyDecisionFixture(t)
	a := inboxAction{URL: f.issue.URL}
	stamp := "2026-01-12T10:00:00Z"
	f.issue.Body = "**Options** (recommended default first):\n\n1. **(a) Approve the entry**\n2. **(b) Reject it**\n\n**Reply shape.** `a` or `b`.\n"
	ruling := deskkit.Comment{Author: deskkit.Account{Login: "ada", ID: 2001, Type: "User"}, Body: "a", CreatedAt: stamp, UpdatedAt: stamp}
	if got := screenDecision(f.issue, a, []deskkit.Comment{ruling}); got.State != "screened" {
		t.Fatalf("lettered-label ruling: %+v", got)
	}
}

// regression: #7423
func TestShowStripsFormatChars(t *testing.T) {
	if got := cleanText("caf\u00e9 \u65e5\u672c \U0001F600 a\u202eb\u200bc\u2066d\ufeffe\u00adf\x1b[0m"); got != "caf\u00e9 \u65e5\u672c \U0001F600 abcdef[0m" {
		t.Fatalf("cleanText: %q", got)
	}
	f := readyDecisionFixture(t)
	f.issue.Title = "Select\u202e the\u200b date \u00e9\u65e5"
	f.issue.Body = "## Options\nA. Today\u202e\nB. Tomo\u200brrow (recommended)\u2067"
	got, err := readInboxAction("example-org/tracker", 7)
	if err != nil || got.State != "ready" {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Title != "Select the date \u00e9\u65e5" || !noTerminalHazard(got.Evidence) || !strings.Contains(got.Evidence, "Tomorrow (recommended)") {
		t.Fatalf("title %q evidence %q", got.Title, got.Evidence)
	}
	var out, errb bytes.Buffer
	if rc := run([]string{"show", "example-org/tracker#7"}, &out, &errb, time.Now()); rc != 0 || !noTerminalHazard(strings.ReplaceAll(out.String(), "\n", " ")) {
		t.Fatalf("%d %q %q", rc, out.String(), errb.String())
	}
}

// riskCase is shared by the Go decision reader and the jq skill screen.
type riskCase struct{ name, text string }

var riskSpellings = []riskCase{
	{"plain-class", "class: reserved"},
	{"plain-one-way", "this step is one-way"},
	{"plain-irreversible", "this step is irreversible"},
	{"nbsp-before-colon", "class\u00a0: reserved"},
	{"ideographic-space", "class\u3000: reserved"},
	{"fullwidth-colon", "class\uff1a reserved"},
	{"small-colon", "class\ufe55 reserved"},
	{"fullwidth-word", "\uff43\uff4c\uff41\uff53\uff53: reserved"},
	{"entity-decimal", "Class&#58; reserved"},
	{"entity-hex", "Class&#x3a; reserved"},
	{"entity-named", "Class&colon; reserved"},
	{"zero-width-inside", "cl\u200bass: reserved"},
	{"soft-hyphen-inside", "cl\u00adass: reserved"},
	{"emphasis", "*class*: reserved"},
	{"bold-colon-inside", "**class:** reserved"},
	{"html-tag", "<b>class</b>: reserved"},
	{"html-tag-split", "cl<b>as</b>s: reserved"},
	{"escaped-underscore", "\\_class\\_: reserved"},
	{"table-form", "| Class | reserved |"},
	{"table-no-pipe", "Class | reserved"},
	{"one-way-spaced", "this step is one way"},
	{"one-way-en-dash", "this step is one\u2013way"},
	{"one-way-em-dash", "this step is one\u2014way"},
	{"one-way-nbsp", "this step is one\u00a0way"},
	{"irreversible-zwsp", "this step is irrev\u200bersible"},
	{"comment-seam", "cla<!-- seam -->ss: reserved"},
	// A letter or digit joined to the keyword through a mark the fold drops, or through an
	// entity it decodes, must not lose the boundary the earlier veto read.
	{"glued-emphasis", "k*class: held"},
	{"glued-strike", "k~class: held"},
	{"glued-code", "k`class: held"},
	{"glued-escape", "k\\class: held"},
	{"glued-entity", "&#107;class: held"},
	{"glued-hex-entity", "7&#x2a;class: held"},
	{"glued-zero-width", "k\u200bclass: held"},
	{"glued-irreversible", "go*irreversible* now"},
	{"glued-one-way", "go~one-way now"},
	// The same, with the keyword also split by a bold marker or a backtick, which the
	// earlier veto removed before it matched.
	{"split-glued-emphasis", "q*cl**ass: kept"},
	{"split-glued-zero-width", "q\u200bcl**ass: kept"},
	{"split-glued-code", "q~cl`ass: kept"},
	{"split-glued-entity", "&#113;cl**ass: kept"},
	{"split-glued-irreversible", "up*irrev**ersible later"},
	{"split-glued-double-code", "q~cl``ass: kept"},
	{"split-glued-emphasis-code", "q*cl`ass: kept"},
	{"split-glued-escape", "q\\cl**ass: kept"},
	{"split-glued-return", "q\rcl**ass: kept"},
	{"split-glued-zero-width-code", "up\u200birrev`ersible later"},
	{"split-glued-one-way-code", "up*one-`way later"},
	{"split-glued-one-way-bold", "up~one**-way later"},
	// A format character joins a letter to a keyword that an HTML comment splits. Cutting
	// the comment and dropping the character would erase the boundary, so the spaced views
	// space the character instead.
	{"format-glued-comment-split", "n\u200bcl<!-- aside -->ass: kept"},
	{"format-glued-comment-irreversible", "go\u200birrev<!-- aside -->ersible later"},
	{"soft-hyphen-glued-comment-split", "n\u00adcl<!-- -->ass: kept"},
	{"joiner-glued-comment-one-way", "up\u2060one-<!-- aside -->way later"},
}

var riskControls = []riskCase{
	{"prose", "see the notes below"},
	{"subclass", "subclass is a word, not a field"},
	{"classroom", "classroom: not a risk field"},
	{"one-and-way", "one thing, and a way to do it"},
}

// riskBases carry a line the screen would otherwise act on. %s is the case text.
var riskBases = map[string]string{
	"single-option":    "## Options\nA. Only route\n%s",
	"reversible-class": "default: A\ncaught-by: review\n%s",
}

// regression: #7423
func TestShowRiskVetoParity(t *testing.T) {
	requireJQ(t)
	f := readyDecisionFixture(t)
	t.Setenv("ASSAY_INBOX_TRUSTED_JSON", `["ada"]`)
	t.Setenv("ASSAY_INBOX_RATIFIER", "ada")
	t.Setenv("ASSAY_INBOX_APPS_JSON", `["example-worker"]`)
	prog := extractJQFMTProgram(t)
	item := jqItem{Repo: "example-org/tracker", Number: 7, Title: "Decision", URL: f.issue.URL, Labels: []jqLabel{{Name: "needs-decision"}}}
	stamp := "2026-01-12T10:00:00Z"
	run := func(t *testing.T, issue, proposal string) (goState, jqClass string) {
		t.Helper()
		source := *f.issue
		source.Body = issue
		detail := jqDetail{Body: issue, Author: &jqCommentAuthor{Login: "ada"}}
		var cs []deskkit.Comment
		if proposal != "" {
			cs = []deskkit.Comment{{Author: deskkit.Account{Login: "example-worker[bot]", ID: 300000006, Type: "Bot"}, Body: proposal, CreatedAt: stamp, UpdatedAt: stamp}}
			detail.Comments = []jqComment{{Author: jqCommentAuthor{Login: "example-worker"}, Body: proposal}}
		}
		return screenDecision(&source, inboxAction{URL: f.issue.URL}, cs).State, runOracleFormat(t, prog, item, detail, 0, 1).Class
	}
	for baseName, base := range riskBases {
		for _, c := range riskControls {
			t.Run("control/"+baseName+"/"+c.name, func(t *testing.T) {
				goState, jqClass := run(t, strings.Replace(base, "%s", c.text, 1), "")
				if goState != "screened" || jqClass == "genuine" {
					t.Fatalf("a benign line must still screen: go %s, jq %s", goState, jqClass)
				}
			})
		}
		for _, c := range riskSpellings {
			t.Run("issue/"+baseName+"/"+c.name, func(t *testing.T) {
				goState, jqClass := run(t, strings.Replace(base, "%s", c.text, 1), "")
				if goState == "screened" || jqClass != "genuine" {
					t.Fatalf("an ambiguous risk declaration must go to the desk: go %s, jq %s", goState, jqClass)
				}
			})
		}
	}
	// A trusted revised proposal carries the declaration; the issue itself is clean.
	for _, c := range riskSpellings {
		t.Run("proposal/"+c.name, func(t *testing.T) {
			goState, jqClass := run(t, "## Options\nA. Only route", "## Options\nA. Other route\n"+c.text)
			if goState == "screened" || jqClass != "genuine" {
				t.Fatalf("an ambiguous risk declaration must go to the desk: go %s, jq %s", goState, jqClass)
			}
		})
	}
	// A trusted comment that puts the same options again is not a new proposal, but a risk
	// it declares still vetoes, in both readers.
	for _, c := range riskSpellings {
		t.Run("same-options/"+c.name, func(t *testing.T) {
			goState, jqClass := run(t, "## Options\nA. Only route", "## Options\nA. Only route\n"+c.text)
			if goState == "screened" || jqClass != "genuine" {
				t.Fatalf("a risk declared beside the same options must go to the desk: go %s, jq %s", goState, jqClass)
			}
		})
	}
	// A trusted comment whose options differ from the issue's only by a format character:
	// option cleaning drops the character, so the comment does not move the anchor, and its
	// declaration must still veto in both readers.
	for _, c := range riskSpellings {
		t.Run("format-only-options/"+c.name, func(t *testing.T) {
			goState, jqClass := run(t, "## Options\nA. Only route", "## Options\nA. Only\u200b route\n"+c.text)
			if goState == "screened" || jqClass != "genuine" {
				t.Fatalf("a risk declared beside format-only changed options must go to the desk: go %s, jq %s", goState, jqClass)
			}
		})
	}
	goState, jqClass := run(t, "## Options\nA. Only route", "## Options\nA. Other route\nsee the notes")
	if goState != "screened" || jqClass != "no-fork" {
		t.Fatalf("control proposal: go %s, jq %s", goState, jqClass)
	}
}

// regression: #7423
// A format character before a field key keeps it from reading as that key in both readers,
// so a trusted body screens the same way in each.
func TestShowFormatCharKeysParity(t *testing.T) {
	requireJQ(t)
	f := readyDecisionFixture(t)
	t.Setenv("ASSAY_INBOX_TRUSTED_JSON", `["ada"]`)
	t.Setenv("ASSAY_INBOX_RATIFIER", "ada")
	t.Setenv("ASSAY_INBOX_APPS_JSON", `["example-worker"]`)
	prog := extractJQFMTProgram(t)
	item := jqItem{Repo: "example-org/tracker", Number: 7, Title: "Decision", URL: f.issue.URL, Labels: []jqLabel{{Name: "needs-decision"}}}
	for _, c := range []struct {
		name, body string
		screened   bool
	}{
		{"default-key", "\u2060default: B\ncaught-by: tests", false},
		{"option-key", "\ufeffoption: B", false},
		{"second-option-key", "option: B\n\u2060option: C", true},
		{"class-key-beside-default", "default: B\ncaught-by: tests\n\ufeffclass: kept", false},
		{"control-default", "default: B\ncaught-by: tests", true},
		{"control-option", "option: B", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := *f.issue
			source.Body = c.body
			goState := screenDecision(&source, inboxAction{URL: f.issue.URL}, nil).State
			jqClass := runOracleFormat(t, prog, item, jqDetail{Body: c.body, Author: &jqCommentAuthor{Login: "ada"}}, 0, 1).Class
			jqScreened := jqClass == "no-fork" || jqClass == "reversible-default"
			if (goState == "screened") != c.screened || jqScreened != c.screened {
				t.Fatalf("want screened=%v: go %s, jq %s", c.screened, goState, jqClass)
			}
		})
	}
}

// regression: #7423
// A trusted re-post whose options differ from the anchored ones only by a format
// character is a new proposal, as it was when options were compared after control-only
// cleaning: a ruling given before it does not carry over, and the item is asked again.
// The same re-post with identical options keeps the ruling.
func TestShowFormatOnlyRepostMovesAnchor(t *testing.T) {
	requireJQ(t)
	f := readyDecisionFixture(t)
	t.Setenv("ASSAY_INBOX_TRUSTED_JSON", `["ada"]`)
	t.Setenv("ASSAY_INBOX_RATIFIER", "ada")
	t.Setenv("ASSAY_INBOX_APPS_JSON", `["example-worker"]`)
	prog := extractJQFMTProgram(t)
	item := jqItem{Repo: "example-org/tracker", Number: 7, Title: "Decision", URL: f.issue.URL, Labels: []jqLabel{{Name: "needs-decision"}}}
	stamp, later := "2026-01-12T10:00:00Z", "2026-01-12T11:00:00Z"
	issue := "## Options\nA. Today\nB. Tomorrow"
	bot := deskkit.Account{Login: "example-worker[bot]", ID: 300000006, Type: "Bot"}
	for _, c := range []struct {
		name, repost, edited, goState string
		jqRuled                       bool
	}{
		{"zero-width-space", "## Options\nA. To\u200bday\nB. Tomorrow", stamp, "ready", false},
		{"word-joiner", "## Options\nA. Today\nB. Tomor\u2060row", stamp, "ready", false},
		{"soft-hyphen", "## Options\nA. To\u00adday\nB. Tomorrow", stamp, "ready", false},
		{"edited-repost", "## Options\nA. To\ufeffday\nB. Tomorrow", later, "unknown", false},
		{"identical-repost", issue, stamp, "screened", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := *f.issue
			source.Body = issue
			cs := []deskkit.Comment{
				{Author: f.issue.Author, Body: "A.", CreatedAt: stamp, UpdatedAt: stamp},
				{Author: bot, Body: c.repost, CreatedAt: stamp, UpdatedAt: c.edited},
			}
			if got := screenDecision(&source, inboxAction{URL: f.issue.URL}, cs).State; got != c.goState {
				t.Fatalf("go: want %s, got %s", c.goState, got)
			}
			detail := jqDetail{Body: issue, Author: &jqCommentAuthor{Login: "ada"}, Comments: []jqComment{
				{Author: jqCommentAuthor{Login: "ada"}, Body: "A."},
				{Author: jqCommentAuthor{Login: "example-worker"}, Body: c.repost},
			}}
			if class := runOracleFormat(t, prog, item, detail, 0, 1).Class; (class == "already-ruled") != c.jqRuled {
				t.Fatalf("jq: want already-ruled=%v, got %s", c.jqRuled, class)
			}
		})
	}
}

// riskPositions place a case where each screen reads it: the issue in two shapes the
// screen would otherwise act on, a trusted proposal with changed options, a trusted
// comment that repeats the options, and one whose options differ only by a format
// character. %s is the case text.
var riskPositions = []struct{ name, issue, comment string }{
	{"issue-single-option", "## Options\nA. Only route\n%s", ""},
	{"issue-reversible", "default: A\ncaught-by: review\n%s", ""},
	{"proposal", "## Options\nA. Only route", "## Options\nA. Other route\n%s"},
	{"same-options", "## Options\nA. Only route", "## Options\nA. Only route\n%s"},
	{"format-only-options", "## Options\nA. Only route", "## Options\nA. Only\u200b route\n%s"},
	{"reversible-comment", "default: A\ncaught-by: review", "default: A\ncaught-by: review\n%s"},
}

// baseJQVeto is the jq screen's risk veto as it stood before the normalised reader, as a
// standalone program over {body}: a class line among the body's control-cleaned lines, or
// the one-way / irreversible term in the body.
const baseJQVeto = `
def lines: (. // "") | gsub("\r"; "") | split("\n");
def strip: sub("^[[:space:]]+"; "") | sub("[[:space:]]+$"; "");
def nonblank: map(select(test("[^[:space:]]")));
def demd: gsub("\\*\\*"; "") | gsub("` + "`" + `"; "");
def clean: gsub("\\p{Cc}"; "");
(((.body // "") | lines | map(select(test("^[[:space:]]*<!--") | not)))) as $bl
| ($bl | nonblank | map(strip | demd | clean)) as $blc
| (($blc | map(select(test("^class:"; "i"))) | length) == 0) as $noClassLine
| (($bl | join(" ") | test("\\b(one-way|irreversible)\\b"; "i")) | not) as $noOneWayTerm
| (($noClassLine and $noOneWayTerm) | not)`

// regression: #7423
// The veto is the base screen's veto OR the normalised reader's, in both readers. Every
// case, in every position, that the base screen vetoed must still veto at this head: the
// Go reader must not screen it and the jq screen must not class it as a desk-proceeds
// answer.
func TestShowRiskVetoFloor(t *testing.T) {
	requireJQ(t)
	f := readyDecisionFixture(t)
	t.Setenv("ASSAY_INBOX_TRUSTED_JSON", `["ada"]`)
	t.Setenv("ASSAY_INBOX_RATIFIER", "ada")
	t.Setenv("ASSAY_INBOX_APPS_JSON", `["example-worker"]`)
	prog := extractJQFMTProgram(t)
	item := jqItem{Repo: "example-org/tracker", Number: 7, Title: "Decision", URL: f.issue.URL, Labels: []jqLabel{{Name: "needs-decision"}}}
	stamp := "2026-01-12T10:00:00Z"
	cases := append(append([]riskCase{}, riskSpellings...), riskControls...)
	// Generated lines, fixed seed: a letter, keyword pieces, marks, entities, format
	// characters and HTML-comment splits in random order, so the floor is checked beyond
	// the named spellings.
	pieces := []string{"k", "q", " ", "cl", "ass", "class", ":", "&#58;", "one", "-", "way", "irrev", "ersible",
		"*", "**", "`", "~", "\\", "\u200b", "\u00ad", "\u2060", "<!-- x -->", "<b>", "</b>", "|", "&#107;"}
	rng := rand.New(rand.NewPCG(7423, 8073))
	for i := range 48 {
		var b strings.Builder
		for range 3 + rng.IntN(6) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		cases = append(cases, riskCase{fmt.Sprintf("generated-%02d", i), b.String()})
	}
	goFloor, jqFloor, formatOnly := 0, 0, 0
	for _, p := range riskPositions {
		for _, c := range cases {
			t.Run(p.name+"/"+c.name, func(t *testing.T) {
				source := *f.issue
				source.Body = strings.Replace(p.issue, "%s", c.text, 1)
				detail := jqDetail{Body: source.Body, Author: &jqCommentAuthor{Login: "ada"}}
				var cs []deskkit.Comment
				if p.comment != "" {
					body := strings.Replace(p.comment, "%s", c.text, 1)
					cs = []deskkit.Comment{{Author: deskkit.Account{Login: "example-worker[bot]", ID: 300000006, Type: "Bot"}, Body: body, CreatedAt: stamp, UpdatedAt: stamp}}
					detail.Comments = []jqComment{{Author: jqCommentAuthor{Login: "example-worker"}, Body: body}}
				}
				if baseVeto(&source, cs) {
					goFloor++
					if p.name == "format-only-options" {
						formatOnly++
					}
					if got := screenDecision(&source, inboxAction{URL: f.issue.URL}, cs).State; got == "screened" {
						t.Fatalf("the base screen vetoed this case; the head screens it")
					}
				}
				out, err := exec.Command("jq", "-n", "--arg", "body", source.Body, `{body: $body} | `+baseJQVeto).Output()
				if err != nil {
					t.Fatalf("base jq veto: %v", err)
				}
				if strings.TrimSpace(string(out)) == "true" {
					jqFloor++
					if class := runOracleFormat(t, prog, item, detail, 0, 1).Class; class == "no-fork" || class == "reversible-default" {
						t.Fatalf("the base jq screen vetoed this case; the head classes it %s", class)
					}
				}
			})
		}
	}
	// The floor must be exercised in both readers, including the format-only options
	// change, where the base anchored on the comment.
	t.Logf("base vetoes checked: go %d, jq %d, format-only options %d", goFloor, jqFloor, formatOnly)
	if goFloor < len(riskPositions) || jqFloor == 0 || formatOnly == 0 {
		t.Fatalf("floor not exercised: go %d, jq %d, format-only %d", goFloor, jqFloor, formatOnly)
	}
}

// regression: #7423
func TestChangesErrorText(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	const repo = "example/repo"
	withForge(t, map[string]*fakeForge{repo: {issues: []deskkit.IssueSummary{{Number: 7, Labels: []string{"needs-decision"}}}}})
	save := readChangeAction
	t.Cleanup(func() { readChangeAction = save })
	readChangeAction = func(string, int, ...deskkit.RequestObserver) (inboxAction, error) {
		return inboxAction{}, errors.New("forge said" + hostile + " no")
	}
	// One unreadable issue is a per-item could-not-check (#8158): the poll exits 0 and the
	// item is named on stderr and in the batch, with the forge text rendered terminal-safe.
	var out, errb bytes.Buffer
	if rc := run([]string{"changes", repo}, &out, &errb, time.Now()); rc != 0 || !strings.Contains(errb.String(), "forge said[31m no") || !noTerminalHazard(strings.TrimSuffix(errb.String(), "\n")) {
		t.Fatalf("%d %q", rc, errb.String())
	}
	if got := out.String(); !strings.Contains(got, `"could_not_check"`) || !strings.Contains(got, "forge said[31m no") || !noTerminalHazard(strings.TrimSuffix(got, "\n")) {
		t.Fatalf("batch: %q", got)
	}
}

// regression: #7423
func TestListFailureLinesClean(t *testing.T) {
	const repo = "example-org/bad"
	stubStatusgenDeskboard(t)
	withForge(t, map[string]*fakeForge{repo: {err: errors.New("denied" + hostile + "now")}})
	for _, args := range [][]string{{repo}, {"walk", repo}, {"html", filepath.Join(t.TempDir(), "o.html"), repo}, {"discovery", repo}} {
		var out, errb bytes.Buffer
		run(args, &out, &errb, time.Now())
		if got := errb.String(); !strings.Contains(got, "QUERY FAILED") || !strings.Contains(got, "denied[31mnow") || !noTerminalHazard(strings.ReplaceAll(got, "\n", " ")) {
			t.Errorf("%v: %q", args, got)
		}
	}
}

// regression: #7423
func TestChangesStateRefusesLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("owner-only mode bits are synthetic on windows; links are covered by the reparse refusal")
	}
	// never fails the subtest that passes its own t, so one failing case leaves its
	// siblings running.
	never := func(t *testing.T) func(string, *changeState) error {
		return func(string, *changeState) error { t.Fatal("state was used"); return nil }
	}
	// t.TempDir is created with the umask's mode. Each case starts from an owner-only
	// directory, so a refusal is caused by the one thing the case plants.
	ownerDir := func(t *testing.T) string {
		t.Helper()
		d := t.TempDir()
		if err := os.Chmod(d, 0o700); err != nil {
			t.Fatal(err)
		}
		return d
	}
	link := func(t *testing.T, dir, name string) string {
		t.Helper()
		target := filepath.Join(t.TempDir(), "target")
		if err := os.WriteFile(target, []byte(`{"Version":1,"Delivered":{}}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		return target
	}
	t.Run("cursor", func(t *testing.T) {
		dir := ownerDir(t)
		link(t, dir, "cursor.json")
		if err := withChangesState(dir, never(t)); err == nil {
			t.Fatal("followed a cursor link")
		}
	})
	t.Run("lock", func(t *testing.T) {
		dir := ownerDir(t)
		target := link(t, dir, "lock")
		if err := withChangesState(dir, never(t)); err == nil {
			t.Fatal("followed a lock link")
		}
		if b, _ := os.ReadFile(target); string(b) != `{"Version":1,"Delivered":{}}` {
			t.Fatalf("the link target was written: %q", b)
		}
	})
	t.Run("wide-directory", func(t *testing.T) {
		for _, mode := range []os.FileMode{0o750, 0o705, 0o770, 0o777} {
			dir := filepath.Join(ownerDir(t), "scope")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(dir, mode); err != nil {
				t.Fatal(err)
			}
			if err := withChangesState(dir, never(t)); err == nil {
				t.Fatalf("accepted a scope directory with mode %o", mode)
			}
		}
	})
	t.Run("wide-parent", func(t *testing.T) {
		for _, mode := range []os.FileMode{0o750, 0o705, 0o770, 0o777} {
			parent := filepath.Join(ownerDir(t), "inbox-changes")
			dir := filepath.Join(parent, "scope")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(parent, mode); err != nil {
				t.Fatal(err)
			}
			if err := withChangesState(dir, never(t)); err == nil {
				t.Fatalf("accepted a scope whose parent has mode %o", mode)
			}
		}
	})
	t.Run("linked-parent", func(t *testing.T) {
		real := filepath.Join(ownerDir(t), "real")
		if err := os.MkdirAll(filepath.Join(real, "scope"), 0o700); err != nil {
			t.Fatal(err)
		}
		parent := filepath.Join(ownerDir(t), "inbox-changes")
		if err := os.Symlink(real, parent); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		if err := withChangesState(filepath.Join(parent, "scope"), never(t)); err == nil {
			t.Fatal("accepted a scope reached through a linked parent")
		}
	})
	t.Run("owner-only-directory", func(t *testing.T) {
		dir := filepath.Join(ownerDir(t), "scope")
		if err := withChangesState(dir, func(string, *changeState) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if err := withChangesState(dir, func(string, *changeState) error { return nil }); err != nil {
			t.Fatalf("reopening an owner-only scope: %v", err)
		}
	})
}
