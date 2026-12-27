package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// change says which files alpha/01 declares and which paths the change touches.
func change(files []string, paths ...string) func(*tree.Tree) {
	return func(t *tree.Tree) { t.ByID["alpha/01"].Files, t.Changed = files, paths }
}

func unseen(tr *tree.Tree) (out []tree.Finding) {
	for _, f := range tree.Run(tr, Table) {
		if f.Rule == "guard-unproven" {
			out = append(out, f)
		}
	}
	return out
}

func TestAGuardIsSeenToFail(t *testing.T) {
	const own, code = "docs/streams/alpha/brief-01-x.md", "statusgen/rules/new.go"
	tagged := func(tags ...string) []fact.Check {
		return []fact.Check{{ID: "c1", Class: "ci", Run: "go test ./x", Text: "the mutation is caught", Tags: tags, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}}
	}
	for name, c := range map[string]struct {
		files, changed []string
		checks         []fact.Check
		want           bool
	}{
		"added, nothing breaks it":          {[]string{"statusgen/"}, []string{own, code}, nil, true},
		"added, a check breaks it":          {[]string{"statusgen/"}, []string{own, code}, tagged("mutation"), false},
		"only words say that it is broken":  {[]string{"statusgen/"}, []string{own, code}, tagged(), true},
		"another tag":                       {[]string{"statusgen/"}, []string{own, code}, tagged("flow", "neighbour"), true},
		"named itself":                      {[]string{code}, []string{own, code}, nil, true},
		"named without the slash":           {[]string{"statusgen/rules"}, []string{own, code}, nil, true},
		"another directory with that start": {[]string{"statusgen/rule"}, []string{own, code}, nil, false},
		"no guard in the change":            {[]string{"alpha/one.txt"}, []string{own, "alpha/one.txt"}, nil, false},
		"a guard the brief does not name":   {[]string{"alpha/one.txt"}, []string{own, code}, nil, false},
		"names nothing":                     {nil, []string{own, code}, nil, false},
		"the brief was there before":        {[]string{"statusgen/"}, []string{code}, nil, false},
		"a test":                            {[]string{"statusgen/"}, []string{own, "statusgen/rules/new_test.go"}, nil, false},
		"what a test reads":                 {[]string{"statusgen/"}, []string{own, "statusgen/testdata/x/new.go"}, nil, false},
		"a desk tool":                       {[]string{"tools/desk/internal/"}, []string{own, "tools/desk/internal/kit/a.go"}, nil, true},
		"another tool":                      {[]string{"tools/other/"}, []string{own, "tools/other/a.go"}, nil, false},
		"a workflow":                        {[]string{".github/workflows/ci.yml"}, []string{own, ".github/workflows/ci.yml"}, nil, true},
		"a script that decides a verdict":   {[]string{"docs/streams/alpha/"}, []string{own, "docs/streams/alpha/verify.d/01/a.sh"}, nil, true},
		"another script":                    {[]string{"docs/streams/alpha/"}, []string{own, "docs/streams/alpha/a.sh"}, nil, false},
	} {
		tr := clean()
		change(c.files, c.changed...)(tr)
		if c.checks != nil {
			tr.ByID["alpha/01"].Checks = c.checks
		}
		if got := unseen(tr); len(got) != 0 {
			t.Errorf("%s: judged a change without a base: %v", name, got)
		}
		tr.Base = clean()
		got := unseen(tr)
		if (len(got) == 1) != c.want || len(got) > 1 {
			t.Errorf("%s: %v, want a refusal: %v", name, got, c.want)
			continue
		}
		if !c.want {
			continue
		}
		f := got[0]
		if f.Sev != tree.Problem || f.Brief != "alpha/01" {
			t.Errorf("%s: %+v", name, f)
		}
		for _, says := range []string{c.changed[1], "mutation", "cmd/muhar", "for the reviewer"} {
			if !strings.Contains(f.Msg, says) {
				t.Errorf("%s: %q does not say %q", name, f.Msg, says)
			}
		}
	}
}

// Work from before stays as it is: the same brief is asked only by a change that edits its file.
func TestAnOldGuardIsLeftAlone(t *testing.T) {
	tr := clean()
	tr.Base = clean()
	tr.Base.ByID["alpha/01"].Files = []string{"statusgen/"}
	change([]string{"statusgen/"}, "statusgen/new.go")(tr)
	if got := unseen(tr); len(got) != 0 {
		t.Errorf("asked of a brief that this change does not touch: %v", got)
	}
	tr.Changed = append(tr.Changed, "docs/streams/alpha/brief-01-x.md")
	if got := unseen(tr); len(got) != 1 {
		t.Errorf("a change that edits the brief is not asked: %v", got)
	}
}

func TestGuardRuleIsAboutAChange(t *testing.T) {
	if i := slices.IndexFunc(Table, func(r tree.Rule) bool { return r.ID == "guard-unproven" }); i < 0 || !Table[i].Change {
		t.Error("a run without a base must be able to say that it did not judge this")
	}
}
