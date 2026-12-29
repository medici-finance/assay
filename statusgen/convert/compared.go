package convert

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Compared is a check that changed with the work or after it, or went. A second reader found it as
// strict as the one the work started from, or the owner accepted what is no longer asked. He
// approves it by merging the conversion.
type Compared struct {
	Repo     string  `json:"repo"` // the name of the repository the brief is in
	Brief    fact.ID `json:"brief"`
	Revision int     `json:"revision"`
	Check    string  `json:"check"`
	Before   string  `json:"before"` // fact.Check.Asked of what the first delivery found, "" when it found none
	Today    string  `json:"today"`  // the same of what stands there before the conversion, "" when it is gone
	After    string  `json:"after"`  // and of what the conversion makes of it, "" when it takes it out

	// Where it became easier: the number of the owner's answer, what he answered (accept, add or
	// restore), and for the last two the checks that ask the rest, each as "stream/01 check 3a".
	Answer int      `json:"answer,omitempty"`
	Do     string   `json:"do,omitempty"`
	With   []string `json:"with,omitempty"`
	Note   string   `json:"note,omitempty"` // for the report: what went, and what of it he was not told; or, with no answer, why it is as strict though a reader doubted it

	// Of a brief that the owner delivered himself: the agent that compared the check and wrote none of it.
	Reader string `json:"reader,omitempty"`

	list string
}

// ReadCompared reads a JSON list of Compared.
func ReadCompared(file string) (out []Compared, err error) {
	name, err := readJSON(file, &out, true)
	for i := range out {
		out[i].list = name
	}
	return out, err
}

// accept finds each entry in the report's altered briefs. One that does not fit exactly stops the
// conversion: the owner would approve something that nobody compared.
func (r *Report) accept(t *tree.Tree, g *gate.Gate, list []Compared, own []string) error {
	if len(list) > 0 && (t.Assumed || t.Repo == "") {
		return errors.New("nothing in this checkout names its repository, so it is not known which compared checks are in it: add the remote origin")
	}
	var bad []string
	for _, e := range list {
		if !strings.EqualFold(e.Repo, path.Base(t.Repo)) {
			continue
		}
		why := r.fits(g, t.ByID[e.Brief], e)
		if named := slices.Contains(own, string(e.Brief)); why == "" && named != (e.Reader != "") {
			why = "a reader is named exactly for the briefs that the owner delivered himself, and those are given with the conversion"
		}
		if why != "" {
			bad = append(bad, fmt.Sprintf("%s check %s: %s", e.Brief, e.Check, why))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("%d compared checks are not what the readers saw; compare them again or take them off the list: %s", len(bad), strings.Join(bad, "; "))
	}
	return nil
}

func (r *Report) fits(g *gate.Gate, b *tree.Brief, e Compared) string {
	i := slices.IndexFunc(r.Altered, func(a Altered) bool { return a.Brief == e.Brief })
	switch {
	case b == nil || i < 0:
		return "no open brief of this name has a changed check"
	case r.Altered[i].Why != "":
		return r.Altered[i].Why
	case b.Revision != e.Revision:
		return fmt.Sprintf("the brief has version %d, not %d", b.Revision, e.Revision)
	case e.Today != "" && !slices.Contains(r.Altered[i].checks, e.Check):
		return "it did not change, or somebody has approved it"
	case e.Before == "" && e.Today == "":
		return "it was not there before and is not there today"
	case r.Altered[i].compared[e.Check].Check != "":
		return "it is on the list twice"
	}
	before, err := g.Found(b)
	if err != nil {
		return err.Error()
	}
	if before[e.Check] != e.Before {
		return "the delivery found another check there"
	}
	if asked(b.Checks, e.Check) != e.Today {
		return "it reads differently today"
	}
	if r.Altered[i].compared == nil {
		r.Altered[i].compared = map[string]Compared{}
	}
	r.Altered[i].compared[e.Check] = e
	return ""
}

// together: what the owner accepted only with another check beside it needs that one after the
// conversion. It is asked when the lists are in.
func (r *Report) together(t *tree.Tree) error {
	for _, a := range r.Altered {
		for _, id := range slices.Sorted(maps.Keys(a.compared)) {
			e := a.compared[id]
			if known := slices.Contains([]string{"accept", "add", "restore"}, e.Do); known != (e.Answer > 0) || !known && e.Do != "" || (len(e.With) > 0) != (known && e.Do != "accept") || known && e.Reader != "" {
				return fmt.Errorf("%s check %s: give the number of the answer, accept, add or restore, and for the last two the checks that ask the rest; what the owner answered names no reader", e.Brief, id)
			}
			for _, w := range e.With {
				of, check, _ := strings.Cut(w, " check ")
				b, itself := t.ByID[fact.ID(of)], fact.ID(of) == e.Brief && check == id
				if b == nil || asked(b.Checks, check) == "" || itself && e.After == e.Today || !wrote(b, check, e.Do == "add" && !itself) {
					return fmt.Errorf("%s check %s was accepted together with %s, which no list brings", e.Brief, id, w)
				}
			}
		}
	}
	return nil
}

// wrote: a list of this conversion made the check what it is, or added it.
func wrote(b *tree.Brief, id string, added bool) bool {
	return slices.ContainsFunc(b.Events, func(e fact.Event) bool {
		return e.Kind == fact.KCheckChange && e.Change != nil && e.Change.Check == id && e.Change.List != "" && e.Change.New != "" && (!added || e.Change.Old == "")
	})
}

func asked(cs []fact.Check, id string) string {
	i := slices.IndexFunc(cs, func(c fact.Check) bool { return c.ID == id })
	if i < 0 {
		return ""
	}
	return cs[i].Asked()
}

// comparison is the approval of the compared checks as the conversion leaves them. A reader saw that
// text too: anything else that a list makes of one stops the conversion.
func (r *Report) comparison(b *tree.Brief) ([]fact.Event, error) {
	i := slices.IndexFunc(r.Altered, func(a Altered) bool { return a.Brief == b.ID })
	if i < 0 {
		return nil, nil
	}
	marks := map[string]*fact.Compared{} // by reader
	for _, id := range slices.Sorted(maps.Keys(r.Altered[i].compared)) {
		e := r.Altered[i].compared[id]
		line := fmt.Sprintf("%s version %d check %s: %s", b.ID, e.Revision, id, cmp.Or(e.Today, "is gone"))
		now := asked(b.Checks, id)
		switch {
		case now != e.After:
			return nil, fmt.Errorf("check %s was compared, and the conversion makes another check of it than its reader saw; compare it again or take it off the list", id)
		case now == e.Today:
		case now == "":
			line += ", which the conversion takes out"
		default:
			line += ", which the conversion turns into " + now
		}
		if e.Answer > 0 {
			line += fmt.Sprintf(" (answer %d: %s)", e.Answer, strings.Join(append([]string{e.Do}, e.With...), ", "))
		}
		if e.Note != "" {
			line += ". " + e.Note
		}
		reader, group := e.Reader, e.Do
		if e.Note != "" && group == "" {
			group = "disputed"
		}
		if now != "" || e.Today == "" { // what the conversion takes out has its own record
			if marks[reader] == nil {
				marks[reader] = &fact.Compared{Checks: map[string]string{}, Reader: reader}
			}
			marks[reader].Checks[id], marks[reader].List = now, e.list
		}
		if reader != "" {
			group, line = "own", line+", compared by "+reader
		}
		r.Accepted[group] = append(r.Accepted[group], line)
	}
	var out []fact.Event
	for _, reader := range slices.Sorted(maps.Keys(marks)) {
		out = append(out, fact.Event{V: 1, Kind: fact.KApproval, Brief: b.ID, Basis: fact.Imported,
			Approval: &fact.Approval{Scope: "check-change", Verdict: fact.Pass, Compared: marks[reader]}})
	}
	return out, nil
}
