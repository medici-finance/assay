package board

import (
	"regexp"
	"slices"
	"strings"
)

// The JSON form of coverage adds where each witness came from: who committed it and the change request that landed it.

// landingForms are the merge messages a change request's number is read from, each with the parents its commit must have.
type landingForm struct {
	name    string
	re      *regexp.Regexp
	parents int // a merge has two, and the second brought the change
}

var landingForms = []landingForm{
	{"github-merge", regexp.MustCompile(`^Merge pull request #([0-9]+) from \S`), 2},
	{"github-squash", regexp.MustCompile(`^[^\n]*\(#([0-9]+)\)[^\S\n]*(?:\n|$)`), 1},
	{"gitlab-merge", regexp.MustCompile(`(?m)^See merge request \S*!([0-9]+)\s*$`), 2},
}

func (v *View) witnessFields(c *briefCoverage, file string) {
	c.Schema = 1
	var commits map[string]string
	for i := range c.Claims {
		cl := &c.Claims[i]
		w := cl.latest
		if w == nil {
			continue
		}
		if commits == nil {
			commits = v.witnessCommits(file)
		}
		cell := strings.TrimSpace(w.cells[5])
		who, _, _ := strings.Cut(cell, "@")
		who = strings.TrimSpace(who)
		out := &claimWitness{Schema: 1, Judgment: cl.Result, Runner: who}
		if tree := w.tree(); strings.HasPrefix(tree, "[") {
			out.Schema = 0
			if tree == recordedTree {
				at := readRecordCell(cell)
				out.Schema, out.CR, out.Record = 2, at.cr, at.record
			}
		}
		out.Independent = len(w.cells) == 6 && cell != "" && !byImplementer(cell) && v.clearsFloor(who)
		commit := commits[w.text]
		out.EvidenceActor = v.committedBy(commit)
		if out.Schema != 1 {
			if strings.HasPrefix(cl.Reason, "witness-") {
				out.Gap = cl.Reason[:strings.IndexAny(cl.Reason+" ", ": ")]
			}
		} else {
			cr := v.landingRequest(commit)
			out.LandingCR = &cr
		}
		cl.Witness = out
	}
}

// witnessCommits is the commit that wrote each witness line of a brief's Evidence, by the line's text.
func (v *View) witnessCommits(file string) map[string]string {
	out := map[string]string{}
	raw, err := v.read(file)
	if err != nil {
		return out
	}
	start, end, ok := evidenceLines(string(raw))
	if !ok || strings.HasPrefix(v.rel(file), "..") {
		return out
	}
	lines, err := v.blame(v.rel(file), start, end)
	if err != nil || len(lines) != end-start+1 {
		return out
	}
	open := false
	for _, l := range lines {
		if _, err := v.rawAuthor(l.commit); err != nil {
			return map[string]string{}
		}
		var content bool
		if content, open = bearing(l.text, open); content && (EvidenceRow{Text: l.text}).witness() != nil {
			out[l.text] = l.commit
		}
	}
	return out
}

func (v *View) committedBy(commit string) string {
	if strings.Trim(commit, "0") == "" {
		return "unknown"
	}
	verifier, why := v.cfg.actors()
	by, err := v.rawAuthor(commit)
	if why != "" || err != nil || by.email == "" {
		return "unknown"
	}
	verifier.humans = nil
	if kind, _ := verifier.judge(by); kind == actorAccepted {
		return "verifier"
	}
	return "other"
}

func (g *gitReader) mainTip() string {
	for _, ref := range []string{"refs/remotes/origin/HEAD", remoteMain, "refs/heads/main"} {
		if tip := g.line("rev-parse", "--verify", "-q", ref+"^{commit}"); tip != "" {
			return tip
		}
	}
	return ""
}

// landingRequest is the change request whose merge brought a commit to main, or "".
func (v *View) landingRequest(commit string) string {
	if strings.Trim(commit, "0") == "" {
		return ""
	}
	tip := v.strict().mainTip()
	if tip == "" {
		return ""
	}
	return once(v, "landing request "+commit, func() string {
		landing := commit
		if !v.firstParentOf(tip, commit) {
			out, err := v.history("rev-list", "--first-parent", "--ancestry-path", "--reverse", commit+".."+tip)
			if f := strings.Fields(out); err == nil && len(f) > 0 {
				landing = f[0]
			} else {
				return ""
			}
		}
		_, raw, err := v.strict().object(landing)
		if err != nil {
			return ""
		}
		_, text, _ := strings.Cut(string(raw), "\n\n")
		text = strings.ReplaceAll(strings.TrimLeft(text, "\n"), "\r\n", "\n")
		i := slices.IndexFunc(landingForms, func(f landingForm) bool { return f.re.MatchString(text) })
		if i < 0 || len(v.strict().commit(landing).parents) != landingForms[i].parents {
			return ""
		}
		return landingForms[i].re.FindStringSubmatch(text)[1]
	})
}
