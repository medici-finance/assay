package rules

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// An accepted requirement that no work names is pointed out by its id, from the first day, with its
// impact and its age. A proposed one is not, and neither is one that a brief names.
func TestARequirementNobodyWorksOn(t *testing.T) {
	const id = "REQ-read-it-aloud"
	for name, c := range map[string]struct {
		status string
		days   int
		named  string
		want   bool
	}{
		"accepted, and nobody works on it": {"accepted", 30, "", true},
		"accepted today":                   {"accepted", 0, "", true},
		"proposed":                         {"proposed", 30, "", false},
		"a brief names it":                 {"accepted", 30, id, false},
		"a brief names it by the alias":    {"accepted", 30, "here:" + id, false},
		"a brief names another":            {"accepted", 30, "REQ-keep-it-whole", true},
	} {
		tr := clean()
		tr.Reg.Requirements = append(tr.Reg.Requirements, requirement(id, c.status, "major", c.days))
		if c.named != "" {
			tr.ByID["alpha/01"].Satisfies = []string{c.named}
		}
		got := waiting(tr)
		if (len(got) == 1) != c.want || len(got) > 1 {
			t.Errorf("%s: %v", name, got)
		} else if c.want && (!strings.Contains(got[0].Path, id) || !strings.Contains(got[0].Msg, "major") || got[0].Sev != tree.Notice || c.days == 30 && !strings.Contains(got[0].Msg, "30 days")) {
			t.Errorf("%s: %+v", name, got[0])
		}
	}
}

// The gravest comes first, and requirements of one impact go by their ids.
func TestTheGravestRequirementFirst(t *testing.T) {
	tr := clean()
	for _, r := range [][2]string{{"REQ-a", "minor"}, {"REQ-d", "critical"}, {"REQ-c", "major"}, {"REQ-b", "critical"}} {
		tr.Reg.Requirements = append(tr.Reg.Requirements, requirement(r[0], "accepted", r[1], 30))
	}
	var got []string
	for _, f := range waiting(tr) {
		got = append(got, f.Path[strings.LastIndex(f.Path, "REQ-"):][:5])
	}
	if s := strings.Join(got, " "); s != "REQ-b REQ-d REQ-c REQ-a" {
		t.Errorf("the order is %q", s)
	}
}

func requirement(id, status, impact string, days int) tree.Record {
	return entry("requirements", id, days, m{"asked-by": "ann", "impact": impact, "status": status, "acceptance": []any{"it was read"}})
}

func waiting(tr *tree.Tree) (out []tree.Finding) {
	for _, f := range tree.Run(tr, Table) {
		if f.Rule == "requirement-waits" {
			out = append(out, f)
		}
	}
	return out
}

// A word that the list does not have is a problem. One that it has is none.
func TestWordsForWhatHoldsABrief(t *testing.T) {
	for _, c := range []struct {
		key, word string
		ok        bool
	}{{"blocked-by", "env", true}, {"blocked-by", "network", false}, {"measures", "verification-debt", true}, {"measures", "lint-debt", false}} {
		tr := clean()
		tr.ByID["alpha/01"].Meta[c.key] = c.word
		n := 0
		for _, f := range tree.Run(tr, Table) {
			if f.Rule == "brief-schema" && f.Brief == fact.ID("alpha/01") && f.Key == c.key && f.Sev == tree.Problem {
				n++
			}
		}
		if (n == 0) != c.ok {
			t.Errorf("%s: %s: %d problems", c.key, c.word, n)
		}
	}
}
