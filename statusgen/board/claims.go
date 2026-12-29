package board

import (
	"cmp"
	"maps"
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
	f := cmp.Or(t.Forge, t.Heads)
	heads, read := f.Branches.All()
	if !read {
		c.Why = "the branches were not read"
		return c
	}
	c.Known = true
	holds, doubts := Holds(t), map[string][]string{}
	for _, name := range heads {
		ids := holds(name)
		if len(ids) == 0 {
			continue
		}
		over, why := finished(t, f, name)
		for _, id := range ids {
			if why != "" {
				doubts[why] = append(doubts[why], string(id))
			}
			if !over {
				c.Branch[id] = name
			}
		}
	}
	var said []string
	for _, why := range slices.Sorted(maps.Keys(doubts)) {
		said = append(said, why+" ("+strings.Join(doubts[why], ", ")+")")
	}
	c.Stale = strings.Join(said, "; ")
	return c
}

// finished says that the work on a branch is over: no pull request made from it is open, the newest
// one was closed or merged into main, that merge is in this history, and nothing was pushed since. What was
// merged into another branch is still under way there. A branch without a pull request is work that has only
// begun. The branch of a fork may have any name, so its pull requests say nothing here, and neither does one
// that was closed unmerged and that nobody of the roster opened. Where something is not known the branch still
// counts, and why says what.
func finished(t *tree.Tree, f *tree.Forge, branch string) (over bool, why string) {
	made, read := f.Made.All()
	if why = f.Unread(tree.BranchPRs); why != "" || !read {
		return false, cmp.Or(why, "the pull requests of the branches were not read")
	}
	var last tree.BranchPR
	for _, p := range made {
		switch {
		case p.Branch != branch || p.From == "fork":
		case p.State != "MERGED" && p.State != "CLOSED":
			return false, ""
		case p.State == "CLOSED" && !t.Config.Lists(p.Author):
		case p.Number > last.Number:
			last = p
		}
	}
	tips, said := f.Tips.All()
	tip := ""
	if at := slices.IndexFunc(tips, func(x tree.Tip) bool { return x.Branch == branch }); said && at >= 0 {
		tip = tips[at].SHA
	}
	switch {
	case last.Number == 0:
		return false, f.Unread(tree.OlderBranchPRs)
	case last.From != "same":
		return false, "the forge does not say whose branch pull request #" + strconv.Itoa(last.Number) + " was made from"
	case tip == "" || last.Commit == "":
		return false, "the commit that the branch or its pull request ends at was not read"
	}
	if !strings.EqualFold(last.Commit, tip) {
		return false, ""
	}
	over = true
	for _, p := range made { // each of them that brought these commits
		if p.Branch != branch || p.From != "same" || p.State != "MERGED" || !strings.EqualFold(p.Commit, tip) {
			continue
		}
		over = false
		at := "pull request #" + strconv.Itoa(p.Number)
		switch into := tree.OnMain(p.Into); {
		case into == fact.Unknown:
			why = "into which branch " + at + " was merged was not read"
		case into == fact.Fail:
		case here(t.Landed(), p):
			return true, ""
		case p.Merge == "":
			why = "the commit that the merge of " + at + " made was not read, and the head of that request is not in this history"
		default:
			why = "the merge of " + at + " is not in this history"
		}
	}
	return over, why
}

// here: the merge of p is in this history. A merge that wrote no commit of its own put the head there.
func here(g *tree.Git, p tree.BranchPR) bool {
	return g != nil && (g.ByHash[p.Merge] != nil || g.ByHash[p.Commit] != nil)
}

// Holds gives a function that names the briefs a branch is for.
func Holds(t *tree.Tree) func(branch string) []fact.ID {
	issues := map[int][]fact.ID{}
	each(t, func(b *tree.Brief) {
		if b.Placeholder {
			n := issueNumber(b)
			issues[n] = append(issues[n], b.ID)
		}
	})
	return func(branch string) []fact.ID {
		if n := branchIssue(branch); n > 0 {
			return issues[n]
		}
		if id := branchBrief(t, branch); id != "" {
			return []fact.ID{id}
		}
		return nil
	}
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
