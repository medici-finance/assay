package deskkit

import (
	"strings"
	"testing"
)

// shapeRules returns the rule ids OutboundCheck's personal-data pass reports for text.
func shapeRules(text string) string {
	var out []string
	for _, f := range personalDataScan(text) {
		out = append(out, f.rule)
	}
	return strings.Join(out, ",")
}

// An address is exempt as a git remote only when what follows it looks like a repository.
//
// regression: #1989
func TestFalseGitRemoteIsAnEmail(t *testing.T) {
	obRoster(t)
	SetOutboundContext(OutboundContext{}) // an override reason another test left would pass every write
	at := "@" + "corp-mail.dev"
	person := "person" + at
	for _, text := range []string{
		// The scp form.
		person + ":hello", person + ":call-me", person + ":8080", person + ":/", person + ":~",
		person + ":yes/no", person + ":notes/today.md", person + ":.git", person + ":see.github",
		person + ":second" + at + ":x.git", person + ":git" + at + ":x.git",
		"git@github.com:example-org/" + person + ":x.git",
		// The URL form.
		"https://" + person, "https://" + person + "/", "https://" + person + ":443/", "https://" + person + "/welcome",
		"https://" + person + "/a/b", "https://" + person + "?next=/x.git", "https://" + person + "#x.git",
		"ssh://" + person, "ssh://" + person + ":22", "contact://" + person + "/a/b.git",
		"https://git:" + person + "/a/b", "https://git" + at,
	} {
		t.Run(text, func(t *testing.T) {
			if got := shapeRules(text); !strings.Contains(got, RulePIIEmail) {
				t.Errorf("rules = %q, want %s", got, RulePIIEmail)
			}
			if err := outboundCheckHinted(obPublic, obNumber, "reach "+text+" today"); !IsRefused(err) {
				t.Errorf("a public write carrying it was not refused: %v", err)
			}
		})
	}
}

// The clone addresses people paste, on a host outside the e-mail allow-list.
//
// regression: #1989
func TestUsualCloneAddressPasses(t *testing.T) {
	// Invented, and assembled from fragments: a tree sweep reads a whole remote as a real one.
	host, ssh := "@"+"corp-mail.dev", "ssh"+"://"
	for _, text := range []string{
		"git" + host + ":team/project.git", "git" + host + ":team/project", "GIT" + host + ":project",
		"git" + host + ":~" + "me/project.git", "git" + host + ":/srv/git/project.git",
		"deploy" + host + ":team/project.git", "deploy" + host + ":project.git.", "deploy" + host + ":/srv/project.git/",
		"org-1234567@github.com:example-org/project",
		ssh + "git" + host + ":2222/team/project.git", ssh + "git" + host + "/team/project",
		"git+" + ssh + "deploy" + host + "/team/project.git", "HTTPS://deploy" + host + "/team/project.git",
		"https://oauth2" + host + "/group/sub/project", "https://x-access-token@github.com/example-org/project",
		"https://fixture-user@github.com/example-org/project", "https://fixture-user@bitbucket.org/example-org/project.git",
		"https://example-org@dev.azure.com/example-org/project/_git/repo",
		"https://deploy" + host + "/<owner>/<repo>.git", "https://deploy" + host + "/team/project.git#main",
		"<https://deploy" + host + "/team/project.git>",
		"url = git" + host + ":team/project.git", "origin=git" + host + ":team/project",
	} {
		t.Run(text, func(t *testing.T) {
			if got := shapeRules("clone " + text + " first"); got != "" {
				t.Errorf("rules = %q, want none", got)
			}
		})
	}
}

// A parenthesised area code puts two separators in one gap, which the one-separator
// pattern could not cross: the number was neither refused nor noticed.
//
// regression: #1989
func TestPhoneAreaCodeParens(t *testing.T) {
	last := "555 " + "0100"
	for _, tc := range []struct{ text, want string }{
		{"+1 (415) " + last, RulePIIPhone},
		{"call +1 (415) " + last + ", after hours", RulePIIPhone},
		{"+1 (415) 555-" + "0100", RulePIIPhone},
		{"+1  (415)  " + last, RulePIIPhone},
		{"+1-(415)-" + last, RulePIIPhone},
		{"+1 ( 415 ) " + last, RulePIIPhone},
		{"+44 (0) 20 7946 " + "0958", RulePIIPhone},
		{"+44 (0)20 7946 " + "0958", RulePIIPhone},
		{"+1(415)" + last, RulePIIPhone},
		{"+1 (415) " + last + " 2026-12-30", RulePIIPhone},
		{"+1 (415) " + last + "x42", RulePIIPhone},
		// Not dialling prefixes.
		{"lines +1200 (1350 before)", ""},
		{"lines +120 (135) in 4 files", ""},
		{"+1 (2) 34", ""},
		{"1+1 (415) 5550" + "100", ""},
		{"+1 (see 415) 12345678", ""},
	} {
		t.Run(tc.text, func(t *testing.T) {
			if got := shapeRules(tc.text); got != tc.want {
				t.Errorf("rules = %q, want %q", got, tc.want)
			}
		})
	}
}
