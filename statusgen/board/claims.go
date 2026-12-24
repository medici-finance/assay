package board

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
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
	if t.Forge == nil {
		return "the forge was not read"
	}
	return cmp.Or(t.Forge.Missing["all"], t.Forge.Missing[area])
}

func readClaims(t *tree.Tree) Claims {
	c := Claims{Branch: map[fact.ID]string{}}
	if c.Why = unread(t, "branches"); c.Why != "" {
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
	for _, name := range t.Forge.Branches {
		if n := branchIssue(name); n > 0 {
			for _, id := range issues[n] {
				c.Branch[id] = name
			}
		} else if token, num, ok := branchBrief(name); ok {
			if s := streamNamed(t, token); s != "" {
				c.Branch[fact.ID(s+"/"+num)] = name
			}
		}
	}
	return c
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

// branchBrief reads fix/<stream>-<NN>[-slug] and <stream>/brief-<NN>[-slug]. The number is the
// last two-digit part, because stream names may end in digits themselves.
func branchBrief(name string) (stream, num string, ok bool) {
	if s, rest, found := strings.Cut(name, "/brief-"); found {
		n, _, _ := strings.Cut(rest, "-")
		return s, n, s != "" && twoDigit(n)
	}
	rest, found := workBranch(name)
	if !found {
		return "", "", false
	}
	parts := strings.Split(rest, "-")
	for i := len(parts) - 1; i > 0; i-- {
		if s := strings.Join(parts[:i], "-"); twoDigit(parts[i]) {
			return s, parts[i], true
		}
	}
	return "", "", false
}

func twoDigit(s string) bool {
	return len(s) >= 2 && len(s) <= 3 && digit(s[0]) && digit(s[1]) && (len(s) == 2 || s[2] >= 'a' && s[2] <= 'z')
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
