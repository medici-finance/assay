package board

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

// Claims are the briefs somebody already has an open branch for.
type Claims struct {
	Known  bool               `json:"known"`
	Why    string             `json:"why,omitempty"`   // why not, when !Known
	Stale  string             `json:"stale,omitempty"` // why dead claims may still be counted
	Branch map[fact.ID]string `json:"branch,omitempty"`
}

func (c Claims) inStream(name string) (n int) {
	for id := range c.Branch {
		if id.Stream() == name {
			n++
		}
	}
	return n
}

// unread says why an area of the forge is not known, or "" when it is.
func unread(t *tree.Tree, area string) string {
	f := cmp.Or(t.Forge, t.Heads)
	if f == nil {
		return "the forge was not read"
	}
	return f.Unread(area)
}

func readClaims(t *tree.Tree) Claims {
	c := Claims{Branch: map[fact.ID]string{}}
	if c.Why = unread(t, "branches"); c.Why != "" {
		return c
	}
	heads, read := cmp.Or(t.Forge, t.Heads).Branches.All()
	if !read {
		c.Why = "the branches were not read"
		return c
	}
	c.Known, c.Stale = true, cmp.Or(unread(t, "prs"), unread(t, tree.OlderPRs))
	issues := map[int][]fact.ID{}
	each(t, func(b *tree.Brief) {
		if b.Placeholder {
			n := issueNumber(b)
			issues[n] = append(issues[n], b.ID)
		}
	})
	for _, name := range heads {
		if ended(t, name) {
			continue
		}
		if n := branchIssue(name); n > 0 {
			for _, id := range issues[n] {
				c.Branch[id] = name
			}
		} else if id := branchBrief(t, name); id != "" {
			c.Branch[id] = name
		}
	}
	return c
}

// ended: this branch only stayed behind after its merge. Its pull request is merged, that merge is in
// this history, and nobody has pushed to the branch since. Where any of it is not known, somebody may
// still be at work.
func ended(t *tree.Tree, branch string) bool {
	f, g := cmp.Or(t.Forge, t.Heads), t.Landed()
	tips, said := f.Tips.All()
	at := slices.IndexFunc(tips, func(x tree.Tip) bool { return x.Branch == branch })
	if !said || at < 0 || g == nil {
		return false
	}
	tip, merged := tips[at].SHA, false
	prs, _ := f.ListPRs() // one that is not here proves no merge, so its branch still counts; Stale says so
	for _, p := range prs {
		if p.Head != branch || p.Fork {
			continue
		}
		if p.MergedAt.IsZero() && !strings.EqualFold(p.State, "closed") {
			return false // another one from this branch is open
		}
		// A merge that wrote no commit of its own put the head itself on the branch.
		merged = merged || !p.MergedAt.IsZero() && p.HeadSHA == tip && (g.ByHash[p.Merge] != nil || g.ByHash[tip] != nil)
	}
	return merged
}

func issueNumber(b *tree.Brief) int {
	id := b.ID.Num()
	n, _ := strconv.Atoi(id[strings.LastIndexByte(id, '-')+1:])
	return n
}

var workPrefixes = []string{"fix/", "feature/", "feat/", "docs/", "chore/"}

func workBranch(name string) (string, bool) {
	for _, p := range workPrefixes {
		if rest, ok := strings.CutPrefix(name, p); ok {
			return rest, true
		}
	}
	return "", false
}

// branchIssue reads fix/issue-<N>[-slug].
func branchIssue(name string) int {
	rest, _ := workBranch(name)
	rest, ok := strings.CutPrefix(rest, "issue-")
	if !ok {
		return 0
	}
	num, _, _ := strings.Cut(rest, "-")
	n, _ := strconv.Atoi(num)
	return n
}

// branchBrief reads fix/<stream>-<NN>[-slug] and <stream>/brief-<NN>[-slug]. Stream names and slugs
// may hold numbers themselves, so it takes the last one that is a brief.
func branchBrief(t *tree.Tree, name string) fact.ID {
	known := func(token, num string) fact.ID {
		id := fact.ID(streamNamed(t, token) + "/" + num)
		if !workref.BriefNumber(num) || t.ByID[id] == nil {
			return ""
		}
		return id
	}
	if s, rest, found := strings.Cut(name, "/brief-"); found {
		n, _, _ := strings.Cut(rest, "-")
		return known(s, n)
	}
	rest, _ := workBranch(name)
	parts := strings.Split(rest, "-")
	for i := len(parts) - 1; i > 0; i-- {
		if id := known(strings.Join(parts[:i], "-"), parts[i]); id != "" {
			return id
		}
	}
	return ""
}

// streamNamed resolves a branch's stream part: the exact name, or the only stream it abbreviates.
func streamNamed(t *tree.Tree, token string) string {
	match, n := "", 0
	for _, s := range t.Streams {
		if s.Name == token {
			return token
		}
		if strings.HasPrefix(s.Name, token+"-") {
			match, n = s.Name, n+1
		}
	}
	if n == 1 {
		return match
	}
	return ""
}
