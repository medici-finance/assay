package ruling_test

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

const id = "assay:assay:alpha:03"

var front = ruling.Frontmatter(ruling.Lines("---\nbrief: " + id + "\nversion: 4\nwhy: >-\n  one\n  two # three\n---\n"))

func TestScalar(t *testing.T) {
	if got := front.Scalar("why"); got != "one two # three" {
		t.Errorf("why = %q", got)
	}
}

func TestReplyIsReadBack(t *testing.T) {
	help, problem := ruling.ReplyHelp(front, id, "Go or stop.", "this issue")
	if problem != "" || !strings.Contains(help, "\nalpha/03: <option>\nRuling-Subject: assay:assay:alpha:b-03@4 card=none\n") {
		t.Fatalf("%q, %q", help, problem)
	}
	if v, ok := ruling.PrintedVersion(help, id); !ok || v != "4" {
		t.Errorf("read back %q, %v", v, ok)
	}
	for _, hides := range []string{"Ruling-Subject: x", "R&#117;ling subject", "<div>", "a <!-- b", "``` go", "$a$ \\b"} {
		if v, ok := ruling.PrintedVersion(help+"\n\n"+hides, id); ok {
			t.Errorf("with %q still read back %q", hides, v)
		}
	}
}

func TestCardMustNameTheBrief(t *testing.T) {
	card := func(brief, local, version string) string {
		return `<!-- assay-card: {"schema":"gate-card/v1","purpose":"decision","brief":"` + brief + `","local":"` + local + `","version":` + version + `} -->`
	}
	for text, usable := range map[string]bool{
		card(id, "alpha/03", "4"):                                    true,
		card(id, "alpha/03", "3"):                                    false,
		card("assay:assay:beta:03", "beta/03", "4"):                  false,
		card(id, "beta/03", "4"):                                     false,
		card(id, "alpha/03", "4") + "\n" + card(id, "alpha/03", "4"): false,
		"`" + card(id, "alpha/03", "4") + "`":                        false,
	} {
		if _, problem := ruling.ReplyHelp(front, id, text, "x"); (problem == "") != usable {
			t.Errorf("%s: %q", text, problem)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	for block, want := range map[string]bool{
		"<!-- later -->":                     true,
		"<!-- a -->\nDecision-trigger: spec": true,
		"Decision-trigger: special":          false,
		"<!-- open":                          false,
		"1. Go":                              false,
	} {
		if ruling.Placeholder(block) != want {
			t.Errorf("%q: %v", block, !want)
		}
	}
}

func TestPlaceholderComments(t *testing.T) {
	for block, want := range map[string]bool{
		"## Human decision\n":                     false,
		"<!-- to write -->\n":                     true,
		"Decision-trigger: spec":                  true,
		"Decision-trigger: spec <!<!-- x -->-- y": true, // what is left only looks like a comment
		"<!-- a --> <!-- never closed":            false,
		"Decision-trigger: spec\nPick one.":       false,
	} {
		if got := ruling.Placeholder(block); got != want {
			t.Errorf("%q: %v; want %v", block, got, want)
		}
	}
}
