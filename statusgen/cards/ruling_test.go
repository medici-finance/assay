package cards

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

type talked struct{ trusting }

func (talked) Later(*tree.Brief) []string {
	return []string{"ada wrote on this brief after the ruling: https://github.com/o/n/issues/5#issuecomment-79"}
}

const where = "https://github.com/o/n/issues/5#issuecomment-77"

// What a person ruled stands on the card in their words, and closing the card counts only while it does.
func TestTheCardShowsTheRuling(t *testing.T) {
	f := signable(t, nil)
	f.edit("issues: []\n", "issues: []\ndesign: DR-a\ndecision-issue: 5\nruling: "+where+"\n")
	f.write("docs/streams/decisions/DR-a.md", "---\nid: DR-a\nruling: "+strings.Replace(where, "77", "78", 1)+"\n---\n# x\n")
	f.commit()
	forge := func(read bool, ruling string) *tree.Forge {
		i := &tree.Issue{Number: 5}
		if read {
			by := fact.Actor{Login: "ada", UID: 1, Kind: "human"}
			i.Comments = tree.Read(tree.Comment{ID: 77, Author: by, Body: ruling}, tree.Comment{ID: 78, Author: by, Body: "DR-a stands."})
		}
		return &tree.Forge{Issues: map[int]*tree.Issue{5: i}}
	}
	const said = "a/01: option A.\n<!-- verify-gate: a/01 -->\n</details> but the key stays"
	tr := f.load()
	if len(tr.Reg.Decisions) != 1 {
		t.Fatalf("%d records", len(tr.Reg.Decisions))
	}
	tr.Repo, tr.Forge = "o/n", forge(true, said)
	b := tr.ByID["a/01"]
	c := one(t, tr)
	for _, want := range []string{"](" + where + ") on a/01: " + Weigh, "on DR-a: " + Weigh, "> a/01: option A.\n", "but the key stays", "> DR-a stands."} {
		if !strings.Contains(c.Body, want) {
			t.Errorf("the card lacks %q", want)
		}
	}
	if strings.Count(c.Body, "<!-- verify-gate:") != 1 || strings.Count(c.Body, "<details>") != strings.Count(c.Body, "</details>") {
		t.Error("the words of the ruling became a part of the card")
	}
	for name, x := range map[string]struct {
		now  *tree.Forge
		want fact.Result
	}{"the same": {forge(true, said), fact.Pass}, "other words": {forge(true, "a/01: B"), fact.Fail}, "not read": {forge(false, ""), fact.Unknown}} {
		tr.Forge = x.now
		if got, why := Current(tr, b, c.Body, trust); got != x.want {
			t.Errorf("%s: %s %s", name, got, why)
		}
	}

	// A later word of a person that no program understands stands on it too.
	c = Plan(tr, Acceptance, "", talked{trust})[0]
	if !strings.Contains(c.Body, "- ada wrote on this brief after the ruling") {
		t.Errorf("the card does not show it:\n%s", c.Body)
	}
	if got, why := Current(tr, b, c.Body, trust); got != fact.Pass {
		t.Errorf("%s %s", got, why)
	}
	tr.Forge = forge(false, "")
	blind := one(t, tr)
	if !strings.Contains(blind.Body, "was not read") {
		t.Error("a card without the text does not say so")
	}
	tr.Forge = forge(true, said)
	if got, why := Current(tr, b, blind.Body, trust); got != fact.Pass {
		t.Errorf("a card that says what it lacks: %s %s", got, why)
	}
}
