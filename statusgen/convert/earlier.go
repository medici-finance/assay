package convert

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Earlier says where the page of a brief was when its work landed, if it was not here yet.
type Earlier struct {
	Repo     string  `json:"repo"` // the name of the repository the brief is in
	Brief    fact.ID `json:"brief"`
	From     string  `json:"from"` // owner/name of the one the page was in
	Commit   string  `json:"commit"`
	Page     string  `json:"page"`
	Reader   string  `json:"reader"` // who read that page and wrote none of the checks
	Pushed   string  `json:"pushed"` // when the forge had that commit at the latest, as he saw there, like 2030-01-02T10:00:00Z
	Evidence string  `json:"evidence"`

	list string
}

// ReadEarlier reads LIST=REVIEW. An entry that no second reader let through is not taken.
func ReadEarlier(arg string) (out []Earlier, err error) {
	file, review, _ := strings.Cut(arg, "=")
	name, err := readJSON(file, &out, true)
	if err != nil {
		return nil, err
	}
	var said []struct {
		Verdict string  `json:"verdict"`
		Entry   Earlier `json:"entry"` // all that he read
	}
	if review != "" {
		if _, err = readJSON(review, &said, false); err != nil {
			return nil, err
		}
	}
	for i, e := range out {
		ok := 0
		for _, v := range said {
			if v.Entry == e && v.Verdict == "ok" {
				ok++
			} else if v.Entry.Repo == e.Repo && v.Entry.Brief == e.Brief {
				return nil, fmt.Errorf("%s: its reader does not let the earlier page of %s through as it is given (%s)", file, e.Brief, v.Verdict)
			}
		}
		if ok == 0 {
			return nil, fmt.Errorf("%s: nobody reviewed the earlier page of %s", file, e.Brief)
		}
		out[i].list = name
	}
	return out, nil
}

// earlier reads those pages before anything asks what changed since the work came. Of another repository
// neither the records nor the report say which one it is, or where in it the page was. It is not looked
// for beside this one, since the conversion of a public repository must not depend on a private clone.
func earlier(t *tree.Tree, list []Earlier, from map[string]string, rep *Report) error {
	if len(list) > 0 && (t.Assumed || t.Repo == "") {
		return errors.New("nothing in this checkout names its repository, so it is not known which earlier pages are of its briefs: add the remote origin")
	}
	g := gate.New(t)
	for _, e := range list {
		if !strings.EqualFold(e.Repo, path.Base(t.Repo)) {
			continue
		}
		x, why := e.read(t, g, from, rep)
		if why != "" {
			return fmt.Errorf("the earlier page of %s: %s", e.Brief, why)
		}
		rep.earlier[e.Brief] = x
		where := "elsewhere in this repository, at " + e.Commit[:9]
		if x.Commit == "" {
			where = "in another repository, where nobody can look it up from here"
		}
		rep.Earlier = append(rep.Earlier, fmt.Sprintf("%s: %d checks, %s; read by %s", e.Brief, len(x.Checks), where, x.Reader))
	}
	return nil
}

func (e Earlier) read(t *tree.Tree, g *gate.Gate, from map[string]string, rep *Report) (x *fact.Earlier, why string) {
	b, clone := t.ByID[e.Brief], ""
	switch {
	case b == nil || b.Stream == nil || b.Stream.Native || b.State.Status != fact.Implemented && b.State.Status != fact.Verified:
		return nil, "there is no delivered brief of this name to convert"
	case rep.earlier[e.Brief] != nil:
		return nil, "it is on the list twice"
	case !hash.MatchString(e.Commit) || e.Page == "" || e.From == "" || strings.TrimSpace(e.Evidence) == "":
		return nil, "give the repository, the whole hash of the commit, the page and the evidence"
	}
	pushed, err := time.Parse(time.RFC3339, e.Pushed)
	if err != nil || !fact.NamesReader(e.Reader) {
		return nil, "say as \"agent\" and his id who read it, and when the forge had the commit at the latest"
	}
	x = &fact.Earlier{Checks: map[string]string{}, List: e.list, Reader: e.Reader, Before: true}
	if strings.EqualFold(e.From, t.Repo) {
		x.Commit, x.Page = e.Commit, e.Page
	} else if clone = from[strings.ToLower(e.From)]; clone == "" {
		return nil, "nothing says where its repository is checked out; give --earlier-from"
	} else if s := strings.ToLower(x.Reader + " " + x.List); slices.ContainsFunc([]string{path.Base(e.From), e.Commit[:7], path.Base(e.Page)}, func(w string) bool { return strings.Contains(s, strings.ToLower(w)) }) {
		return nil, "its reader or the name of the list says where the page was, and both are written into the record"
	}
	landed, why := g.Before(b)
	if why != "" {
		return nil, why
	}
	was, at, err := t.EarlierChecks(b, clone, e.Commit, e.Page)
	switch {
	case err != nil:
		return nil, err.Error()
	case at.After(landed.At) || !pushed.Before(landed.At) || clone == "" && t.LandedWith(e.Commit, landed):
		return nil, "that commit is from after the work, or is part of it"
	case len(was) == 0:
		return nil, "it has no checks there"
	}
	x.Checks = gate.Asked(was)
	return x, ""
}

// earlierPage is the record of it.
func (r *Report) earlierPage(b *tree.Brief) []fact.Event {
	x := r.earlier[b.ID]
	if x == nil {
		return nil
	}
	return []fact.Event{{V: 1, Kind: fact.KApproval, Brief: b.ID, Basis: fact.Imported, Approval: &fact.Approval{Scope: "check-change", Verdict: fact.Pass, Earlier: x}}}
}
