package briefstore

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestHoldReason(t *testing.T) {
	brief := func(front string) string { return "---\nbrief: a:b:c:01\n" + front + "---\n\n# One\n" }
	const plain = "holds:\n  - {id: A5, why: \"two\\nlines\"}\n"
	const card = "holds:\n  - {id: A6, why: shown, on-card: true}\n"
	for _, c := range []struct {
		name, front       string
		waiting, finished bool // held before the checks passed, and after
	}{
		{"none", "", false, false},
		{"empty list", "holds: []\n", false, false},
		{"lifted by itself", plain, true, true},
		{"ruled on by the card", card, false, true},
		{"on a card without a name", "holds:\n  - {why: x, on-card: true}\n", true, true},
		{"not a list", "holds: yes please\n", true, true},
		{"bad card word", "holds:\n  - {id: A, why: x, on-card: perhaps}\n", true, true},
	} {
		h := Holds(brief(c.front))
		if got := HoldReason(h, false) != ""; got != c.waiting {
			t.Errorf("%s: waiting %v", c.name, got)
		}
		if got := HoldReason(h, true) != ""; got != c.finished {
			t.Errorf("%s: finished %v", c.name, got)
		}
	}
}

func TestParseDecisions(t *testing.T) {
	for _, c := range []struct {
		out  string
		want int
		bad  bool
	}{
		{"{\"id\":\"a/01\",\"nextUp\":1}\n\n{\"id\":\"a/02\"}\n", 2, false},
		{"", 0, false},
		{"statusgen: hello\n", 0, true},
		{"{\"other\":1}\n", 0, true},
	} {
		if ds, err := parseDecisions([]byte(c.out)); len(ds) != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %d, %v", c.out, len(ds), err)
		}
	}
}

// One call answers everything, and work that somebody may have begun is not handed out.
func TestAskBoard(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const all = `"decisions":[{"id":"a/01"},{"id":"a/02"}]`
	for name, c := range map[string]struct {
		does           string
		want           []string
		unqueued, says string
	}{
		"read":                      {`[ "$*" = "queue --root r --json --role-claims --decisions --rev v" ] && echo '{"claimsKnown":true,"rows":[{"brief":"a/02"},{"brief":"a/01"}],` + all + `}'`, []string{"a/02", "a/01"}, "", ""},
		"not read":                  {`echo '{"claimsKnown":false,"claimsReason":"no role","rows":[{"brief":"a/02"}],` + all + `}'`, nil, "nothing is handed out: no role", ""},
		"it fails":                  {`echo why >&2; exit 2`, nil, "", "why"},
		"a decision about nothing":  {`echo '{"claimsKnown":true,"rows":[],"decisions":[{"title":"x"}]}'`, nil, "", "names no brief"},
		"it knows no such question": {`echo '{"claimsKnown":true,"rows":[{"brief":"a/02"}]}'`, nil, "", "left out the decisions"},
	} {
		if err := os.WriteFile(filepath.Join(bin, "statusgen"), []byte("#!/bin/sh\n"+c.does+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		got, err := AskBoard("r", "v")
		if c.says != "" {
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err != nil || len(got.Decisions) != 2 || !slices.Equal(got.Queue, c.want) || (got.Unqueued != "") != (c.unqueued != "") || !strings.Contains(got.Unqueued, c.unqueued) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
