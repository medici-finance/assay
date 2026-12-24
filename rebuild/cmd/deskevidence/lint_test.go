package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScopeOf(t *testing.T) {
	for target, want := range map[string]scope{
		"docs/streams/x/brief-03-a.md": {"x/3"},
		"docs/streams/x/README.md":     {"x"},
		"docs/streams/verify-outcomes/x/03-20261224T100000Z-aaaaaaaaaaaa.json": {"x/3"},
		"docs/streams/x/notes.md":                                                  nil,
		"docs/other/x/brief-03-a.md":                                               nil,
		"docs/streams/verify-outcomes/README.md":                                   nil,
		"docs/streams/x/../y/brief-10a-a.md":                                       {"y/10a"},
		"docs/streams/verify-outcomes/x/sub/03-20261224T100000Z-aaaaaaaaaaaa.json": nil,
	} {
		if got := scopeOf(target); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", target, got, want)
		}
	}
}

func TestIntroduced(t *testing.T) {
	const old, own = "PROBLEM: x/3: old", "PROBLEM: x/3: new"
	unread := "PROBLEM: y/4: acceptance transition: link 1: could-not-check human authority: gone"
	odd := `PROBLEM: z: frontmatter stream "a" != directory name "z"`
	for name, test := range map[string]struct {
		after []string
		scope scope
		want  []string
	}{
		"nothing new":           {[]string{old}, scope{"x/3"}, nil},
		"its own":               {[]string{old, own}, scope{"x/3"}, []string{own}},
		"undecided elsewhere":   {[]string{old, unread}, scope{"x/3"}, nil},
		"undecided, no scope":   {[]string{old, unread}, nil, []string{unread}},
		"undecided, its stream": {[]string{old, unread}, scope{"y"}, []string{unread}},
		"undecided, odd stream": {[]string{old, unread, odd}, scope{"x/3"}, []string{unread, odd}},
	} {
		if got := introduced("t", []string{old}, test.after, test.scope); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}

func TestWithin(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Skip(err)
	}
	for p, want := range map[string]bool{home: true, home + "/a": true, link + "/a": true, link: true, dir: false, dir + "/homes": false, home + "/../b": false} {
		if within(home, p) != want {
			t.Errorf("%s: want %v", p, want)
		}
	}
}
