package ruling

import (
	"strings"
	"testing"
)

func TestReplyShape(t *testing.T) {
	const issue = "<!-- decision-gate: made-up/01 -->\n```text\nmade-up/01: <option>\nRuling-Subject: made-up/01@3 card=none\n```\n"
	brief := func(version string) string { return "---\nbrief: made-up/01\nversion: " + version + "\n---\n" }
	for _, c := range []struct{ body, brief, want string }{
		{issue, brief("3"), "a bare letter is not accepted"},
		{issue, brief("9"), "now at version 9"},
		{strings.ReplaceAll(issue, "Ruling-Subject", "Subject"), brief("3"), "prints no usable"},
	} {
		if got := ReplyShape(c.body, c.brief); !strings.Contains(got, c.want) {
			t.Errorf("want %q in %q", c.want, got)
		}
	}
}
