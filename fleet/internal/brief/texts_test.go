package brief

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// How a shell text falls into commands and words, as far as the rules need it.
func TestWordsOfACommand(t *testing.T) {
	for run, want := range map[string]string{ // words between |, commands between /
		`a "b"  c`: "a|b|c", `a ""  c`: "a||c", `a '' c`: "a||c", `a "b c"'d e' f`: "a|b cd e|f", `a\;b c\ d`: "a;b|c d", "a b\\\nc": "a|bc", `a\`: `a\`,
		"a $(b (c) d) e": "b/c/d/a|$()|e", "a `b (c` d": "b/c/a|$()|d", `a $(b\`: `b\/a|$()`, `a $(b \) c) d`: "b|)|c/a|$()|d", "a $((1 + 2))b c": "a|$(())b|c", "a $((1": "a|$(())",
		"a # b\nc": "a/c", `a ""#b c`: "a|#b|c", "a#b": "a#b", "a 2>&1 b": "a|2>&1|b", "a &>f": "a|&>f", "a & b": "a/b", "a >|f b": "a|>|f|b", "a | b": "a/b", "a && b || c": "a//b//c", "a;b": "a/b", "(a)": "/a/",
	} {
		var got []string
		for _, w := range commands(run) {
			got = append(got, strings.Join(w, "|"))
		}
		if s := strings.Join(got, "/"); strings.TrimRight(s, "/") != strings.TrimRight(want, "/") {
			t.Errorf("%q: %s, want %s", run, s, want)
		}
	}
}

// The words for the owner: each reason with what it is about, and no list or text longer than can be read.
func TestWordsForTheOwner(t *testing.T) {
	ok := []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	c := func(f func(c *api.Check)) api.Check {
		c := api.Check{ID: "1", Class: "ci", Run: "make test", Expect: ok}
		f(&c)
		return c
	}
	plain := c(func(*api.Check) {})
	for _, x := range []struct{ got, want string }{
		{Cannot(c(func(c *api.Check) { c.Env = "host" })), ""},
		{Cannot(c(func(c *api.Check) { c.In = "../other" })), "it reads another repository: "},
		{Cannot(c(func(c *api.Check) { c.Run = "gh pr view 1 && kubectl get pods" })), "it needs " + things([]string{"cluster", "forge"})},
		{strings.Join(cannotStart(nil), "; "), "it has no checks"},
		{strings.Join(cannotStart([]api.Check{plain, c(func(c *api.Check) { c.ID, c.Waits = "2", "do it" })}), "; "), "check 2 waits for a builder: do it"},
		{strings.Join(cannotStart([]api.Check{plain}), "; "), ""},
		{Unread([]api.Check{c(func(c *api.Check) { c.Class, c.Target, c.Text = "model", "a.go", "is it clear?" })}), "The fleet did not run these checks, so settle them yourself: 1 (it is a question to somebody who reads the code: a.go is it clear?)."},
		{Unread([]api.Check{c(func(c *api.Check) { c.Class, c.Text = "moon", "is it clear?" })}), `The fleet did not run these checks, so settle them yourself: 1 (it is of class "moon").`},
		{Idle([]api.Check{plain, c(func(c *api.Check) { c.ID = "2" }), c(func(c *api.Check) { c.ID, c.Class = "3", "human" })}, []string{"2", "3", "4"}), "When the checks last ran, these passed without the change too, so they say nothing about this work: 2."},
		{Idle([]api.Check{plain}, []string{"4"}), ""},
		{list(strings.Fields("1 2 3 4 5 6")), "1, 2, 3, 4, 5, 6"}, {list(strings.Fields("1 2 3 4 5 6 7 8")), "1, 2, 3, 4, 5, 6, and 2 more"},
		{first(" a\n b ", 3), "a b"}, {first("é b c", 3), "é b..."},
	} {
		if x.got != x.want {
			t.Errorf("%q, want %q", x.got, x.want)
		}
	}
	if s := things([]string{"forge"}); s == "forge" || s == "" {
		t.Errorf("a thing by its short name: %q", s)
	}
	if s := things([]string{"moon"}); s != "moon" {
		t.Errorf("%q", s)
	}
	if _, err := git(t.Context(), t.TempDir(), "log"); err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("git's own words are lost: %v", err)
	}
	// What cannot be read as a number or a pattern is not "always true".
	for _, x := range []fact.Expect{{Kind: "stdout", Op: ">=", Value: "x"}, {Kind: "stdout", Op: "regex", Value: "("}, {Kind: "stdout", Op: "==", Value: "."}} {
		if alwaysTrue(x) {
			t.Errorf("%+v", x)
		}
	}
	if s := saysNothing(c(func(c *api.Check) {
		c.Expect = []fact.Expect{{Kind: "exit", Op: "unknown", Value: "2"}, {Kind: "lines", Op: ">=", Value: "0"}}
	})); !strings.Contains(s, "any result meets") {
		t.Errorf("%q", s)
	}
}

// Two sides of a comparison, when one of them is not the change's own.
func TestBothSidesOfAComparison(t *testing.T) {
	own := []string{"a", "b"}
	for run, want := range map[string]bool{"diff a b": true, "cmp ./a b": true, "diff a": false, "cat c | diff a -": false, "diff a b c": false, "sha256sum --check a": true, "sha1sum -c a": true, "md5sum -c a": true, "shasum -c a": true, "cat a | sha256sum -c": false, "sha256sum -c a c": false, "sha256sum a": false, "x -c a": false} {
		if got := bothSides(api.Check{Run: run}, own); got != want {
			t.Errorf("%s: %v", run, got)
		}
	}
	for _, x := range []struct {
		kind, p, v string
		want       bool
	}{{"compare", "a", "b", true}, {"compare", "c", "b", false}, {"compare", "a", "c", false}, {"digest", "a", "b", false}} {
		if got := bothSides(api.Check{Expect: []fact.Expect{{Kind: x.kind, Path: x.p, Value: x.v}}}, own); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
	}
}
