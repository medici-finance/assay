package convert

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	planted = regexp.MustCompile(`(?i)\bmutat(?:ions?|e[ds]?|ing)\b|\bmutants?\b|\bplanted\b|\bperturb\w*|\bredden\w*|(?:->|→|\b(?:must|goes|go|turns?|is|be|guard)) red\b|\bmust fail\b|` +
		`\bfailing control\b|\bmakes? the \w+(?: \w+)? fail\b|\b(?:remov|dropp|bypass|accept|omitt)ing\b[^.;|]*\bfails?\b`)
	failing = regexp.MustCompile(`(?:rc|exit)=\[?[1-9]|FAIL|\bRED\b|(?i)\ball ?red\b|\b(?:caught|killed|mutat\w*|mutants?|planted)\b`)
	breaks  = regexp.MustCompile(`\s-overlay\s`)
	// muhar's control is caught also when a fault is not, and before exit code 3 it ended with 0: only its count tells
	none    = regexp.MustCompile(`(?i)\bpositive control caught\b|\bnot red\b|\b0 (?:fail\w*|mutants?|planted|killed|caught)\b|\b(?:mutants?|planted|killed|caught)\W{1,3}0\b|\bok\|FAIL|\bFAIL\|ok\b`)
	comment = regexp.MustCompile(`(?m)(?:^|\s)#.*$`)
)

// asked: a check that a list adds asks a reader for the planted faults of one of these, or runs one itself.
func (d *draft) asked(ids ...string) bool {
	asks := func(e Rewrite, c fact.Check) bool {
		reader := c.Class == "human" || c.Class == "model"
		return e.Do == "add" && (reader || strings.TrimSpace(e.Planted) != "" || sawFailing(c)) && slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(e.Faults, id) })
	}
	return slices.ContainsFunc(d.now, func(c fact.Check) bool { return asks(d.by[c.ID], c) }) || slices.ContainsFunc(d.next, func(e Rewrite) bool {
		return e.Do != "add" && slices.Contains(ids, e.ID) || asks(e, fact.Check{Class: e.Class, Run: e.Run, Expect: e.Expect})
	})
}

// unplanted names the rewritten checks whose old words ask that a planted fault is caught, while
// nothing in the result asks for a run that fails. A test that passes does not show that it can fail.
func (d *draft) unplanted() (out []string) {
	for _, old := range d.was {
		made := d.made(old.ID)
		if len(made) == 0 {
			continue
		}
		by, ids := d.by[made[0].ID], []string{old.ID}
		for _, c := range made {
			ids = append(ids, c.ID)
		}
		machine := func(c fact.Check) bool { return c.Class != "human" && c.Class != "model" }
		if !planted.MatchString(old.Text) || !slices.ContainsFunc(made, machine) || by.By > 0 || by.Do == "waits" || strings.TrimSpace(by.Planted) != "" || d.asked(ids...) || slices.ContainsFunc(made, sawFailing) {
			continue
		}
		list, _, _ := strings.Cut(by.list, " ")
		out = append(out, fmt.Sprintf("%s check %s, from %s: it asks for %q", d.ID, old.ID, list, strings.ToLower(planted.FindString(old.Text))))
	}
	return out
}

// Reading says who looked whether a check that speaks of a planted fault needs a question of its own.
type Reading struct {
	Repo   string  `json:"repo"`
	Brief  fact.ID `json:"brief"`
	Check  string  `json:"check"`
	Asked  string  `json:"asked"` // the check he read, by the digest of its text
	Reader string  `json:"reader"`
	How    string  `json:"how"` // full: he read the test or script that the command runs; wording: the check alone
}

// ReadReadings reads a list of them.
func ReadReadings(file string) (out []Reading, err error) {
	if _, err = readJSON(file, &out, true); err != nil {
		return nil, err
	}
	for _, r := range out {
		if !fact.NamesReader(r.Reader) || r.Asked == "" || r.How != "full" && r.How != "wording" {
			return nil, fmt.Errorf("%s: %s check %s needs the text that was read, a reader like \"agent two\", and full or wording", file, r.Brief, r.Check)
		}
	}
	return out, nil
}

// onlyWords names the checks of open briefs that no list wrote and that ask for a planted fault in
// words alone, as they did before, each with who read it. Nothing runs that fault; the words stay in
// the check.
func onlyWords(t *tree.Tree, work map[*tree.Brief]*draft, readings []Reading) (delivered, coming []string) {
	read := map[string]string{}
	for _, r := range readings {
		k := fmt.Sprintf("%s check %s %s", r.Brief, r.Check, r.Asked)
		if strings.EqualFold(r.Repo, path.Base(t.Repo)) && !strings.HasPrefix(read[k], inFull) {
			read[k] = map[string]string{"full": inFull, "wording": byWords}[r.How] + r.Reader
		}
	}
	for _, b := range t.ByID {
		if b.Archived {
			continue
		}
		into := &coming
		switch b.State.Status {
		case fact.Done, fact.Withdrawn, fact.Verified:
			continue
		case fact.Implemented:
			into = &delivered
		}
		for _, c := range b.Checks {
			if d := work[b]; d != nil && (d.by[c.ID].Brief != "" || d.asked(c.ID)) {
				continue
			}
			if c.Class != "human" && c.Class != "model" && len(c.Expect) > 0 && planted.MatchString(c.Text) && !sawFailing(c) {
				k := fmt.Sprintf("%s check %s", b.ID, c.ID)
				*into = append(*into, k+": "+cmp.Or(read[k+" "+c.Asked()], unread))
			}
		}
	}
	slices.Sort(delivered)
	slices.Sort(coming)
	return delivered, coming
}

const inFull, byWords, unread = "the test itself was read, by ", "only its text and command were read, by ", "read by nobody"

func sawFailing(c fact.Check) bool {
	run := comment.ReplaceAllString(c.Run+"\n"+c.Script, "")
	return breaks.MatchString(run) || strings.Contains(run, "0 NOT CAUGHT") || slices.ContainsFunc(c.Expect, func(x fact.Expect) bool {
		if x.Kind == "exit" {
			return x.Op == "==" && x.Value != "0" || x.Op == "!=" && x.Value == "0"
		}
		return x.Op != "excludes" && x.Op != "!=" && failing.MatchString(none.ReplaceAllString(x.Value, ""))
	})
}
