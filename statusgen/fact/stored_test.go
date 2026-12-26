package fact

import (
	"encoding/json"
	"testing"
)

// Written by the first version of the format. A field added since must not change how such
// records and checks read, how they are written back, or what they hash to.
const (
	storedRun = `{"v":1,"kind":"run","brief":"alpha/01","at":"2026-01-02T03:04:05Z","by":{"login":"checker","uid":7},"commit":"0123456789abcdef0123456789abcdef01234567","basis":"recorded",` +
		`"run":{"tree":"89abcdef0123456789abcdef0123456789abcdef","checks":[{"id":"1","hash":"aa","result":"pass","exit":0,"output":"sha256:bb","sandbox":"netns","base":"fail"},{"id":"2","result":"held"}],` +
		`"verdict":"held","blocker":{"kind":"human-action","ref":"2: a human answers this check"},"tool":"statusgen v9"}}`
	storedRunFile = "20260102T030405Z-run-1bc82e42e360fb424fe40b5d515d052a4e85044e.json"

	storedCheck       = `{"id":"1","class":"ci","tags":["risk-bearing"],"env":"tree","run":"go test ./...","expect":[{"kind":"exit","op":"==","value":"0"},{"kind":"stdout","op":"contains","value":"ok"}],"target":"t","text":"words"}`
	storedCheckHash   = "458b41d1bc63c0832589123f241065581294c8d0"
	storedCheckDigest = "0599a4fbb3bc68c70ca931010667686ffc1ca016"
)

func TestStoredRecordsKeepTheirMeaning(t *testing.T) {
	e, err := DecodeEvent([]byte(storedRun))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := json.Marshal(e); err != nil || string(b) != storedRun {
		t.Errorf("written back as %s (%v)", b, err)
	}
	if got := e.FileName(); got != storedRunFile {
		t.Errorf("stored as %s", got)
	}
	var c Check
	if err := Strict([]byte(storedCheck), &c); err != nil {
		t.Fatal(err)
	}
	if b, err := json.Marshal(c); err != nil || string(b) != storedCheck {
		t.Errorf("written back as %s (%v)", b, err)
	}
	if got := c.Hash(); got != storedCheckHash {
		t.Errorf("hash %s", got)
	}
	if got := ChecksDigest([]Check{c, {ID: "2", Class: "human", Text: "is it?"}}); got != storedCheckDigest {
		t.Errorf("list digest %s", got)
	}
}

func TestParseRepo(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for in, want := range map[string][2]string{"lib": {"lib"}, "a-b.c_D1": {"a-b.c_D1"}, "lib@" + sha: {"lib", sha}, "o-w/lib": {"lib"}, "o/lib@" + sha: {"lib", sha}} {
		if name, commit, ok := ParseRepo(in); !ok || name != want[0] || commit != want[1] {
			t.Errorf("%q: %q %q %v", in, name, commit, ok)
		}
	}
	for _, in := range []string{"", ".", "..", "../lib", "../o/lib", "o/p/lib", "o/", "o.x/lib", "o/../lib", "o/.git", "/lib", "-lib", ".git", "https://x.test/lib", "lib@", "lib@main", "lib@" + sha[:12], "@" + sha, "a b"} {
		if _, _, ok := ParseRepo(in); ok {
			t.Errorf("%q was accepted", in)
		}
	}
}

func TestRepoSlug(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for in, want := range map[string]string{"lib": "", "o/lib": "o/lib", "o/lib@" + sha: "o/lib", "../lib": "", "o/lib@main": ""} {
		if got := RepoSlug(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestReposAreHashed(t *testing.T) {
	c := Check{ID: "1", Class: "ci", Run: "cat ../lib/v"}
	with := c
	with.Repos = []string{"lib"}
	if c.Hash() == with.Hash() {
		t.Error("naming a repository does not change the check")
	}
}

func TestMoreTimeAsksNothingElse(t *testing.T) {
	c := Check{ID: "1", Class: "host", Run: "make", Expect: []Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	long := c
	long.Timeout = "35m"
	if c.Hash() != long.Hash() || ChecksDigest([]Check{c}) != ChecksDigest([]Check{long}) {
		t.Error("a check with more time counts as another check")
	}
}
