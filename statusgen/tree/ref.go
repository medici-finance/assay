package tree

import (
	"regexp"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Ref is a reference as people write it, taken apart. Repo and Cell are "" when left out.
type Ref struct {
	Cell, Repo string
	ID         fact.ID // "" for an issue or milestone reference
	Issue      int
	Milestone  string // "<stream>:m-<NN>"
	Rev        int    // 0 = not pinned
}

// ParseRef reads the spellings in use:
// stream/NN, stream:NN, repo:stream/NN, cell:repo:stream:NN, any of them with b-NN, @rev;
// #N, repo#N, owner/name#N; [cell:repo:]stream:m-NN@rev.
func ParseRef(s string) (r Ref, ok bool) {
	if repo, n, issue := strings.Cut(s, "#"); issue {
		r.Repo, r.Issue = repo, atoi(n)
		return r, r.Issue > 0
	}
	s, rev, pinned := strings.Cut(s, "@")
	if r.Rev = atoi(rev); pinned && r.Rev <= 0 {
		return r, false
	}
	p := strings.Split(s, ":")
	if last := p[len(p)-1]; strings.Contains(last, "/") {
		stream, num, _ := strings.Cut(last, "/")
		p = append(p[:len(p)-1:len(p)-1], stream, num)
	}
	n := len(p)
	if n < 2 || n > 4 {
		return r, false
	}
	stream, num := p[n-2], strings.TrimPrefix(p[n-1], "b-")
	if !slug(stream) {
		return r, false
	}
	if n > 2 {
		r.Repo = p[n-3]
	}
	if n > 3 {
		r.Cell = p[0]
	}
	if strings.HasPrefix(num, "m-") {
		r.Milestone = stream + ":" + num
		return r, true
	}
	r.ID = fact.ID(stream + "/" + num)
	return r, fact.BriefNum(num)
}

func atoi(s string) int {
	n := 0
	for _, c := range []byte(s) {
		if c < '0' || c > '9' || n > 1<<40 {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func slug(s string) bool {
	for i, c := range []byte(s) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && (c != '-' || i == 0) {
			return false
		}
	}
	return s != ""
}

// Foreign: a reference names a cell, and this repository is not known to be in that one.
func (t *Tree) Foreign(r Ref) bool { return r.Cell != "" && r.Cell != t.Reg.Cell }

// Local reports the brief here that ref names, or false when it names another repository or
// something that is not a brief.
func (t *Tree) Local(ref string) (fact.ID, bool) {
	r, ok := ParseRef(ref)
	if !ok || r.ID == "" || !t.Mine(r) {
		return "", false
	}
	return r.ID, true
}

// Mine reports whether what r names is in this repository.
func (t *Tree) Mine(r Ref) bool { return !t.Foreign(r) && (r.Repo == "" || t.ownAlias(r.Repo)) }

// Issue is the number of the issue or pull request here that ref names, or 0.
func (t *Tree) Issue(ref string) int {
	r, ok := ParseRef(ref)
	if !ok || r.Repo != "" && !t.ownAlias(r.Repo) && !strings.EqualFold(r.Repo, t.Repo) {
		return 0
	}
	return r.Issue
}

// Elsewhere is the other repository, in lower case, and the number in it that ref names, or "" and 0.
// One that this tree does not name in public is none. Neither is one that readers of this repository may not
// know of, where they read the answer: the board would tell them how things stand there.
func (t *Tree) Elsewhere(ref string) (repo string, n int) {
	r, ok := ParseRef(ref)
	if !ok || r.Issue == 0 || t.Issue(ref) > 0 {
		return "", 0
	}
	repo = r.Repo
	if a, known := t.Reg.Aliases[repo]; known {
		if repo = a.Repo; a.Unpublished {
			return "", 0
		}
	}
	if !repoRe.MatchString(repo) || t.keeps(repo) {
		return "", 0
	}
	return strings.ToLower(repo), r.Issue
}

var repoRe = regexp.MustCompile(`^\w[\w.-]*/\w[\w.-]*$`)

// Where is what the forge said about the repository of the issue that ref names, or nil, and its number there.
func (t *Tree) Where(ref string) (*Forge, int) {
	if t.Forge == nil {
		return nil, 0
	}
	if n := t.Issue(ref); n > 0 {
		return t.Forge, n
	}
	repo, n := t.Elsewhere(ref)
	return t.Forge.Elsewhere[repo], n
}

// own: a word for a repository means this one, by its name or by an alias.
func (t *Tree) own(word string) bool {
	owner, name, _ := strings.Cut(t.Repo, "/")
	return t.ownAlias(word) || name != "" && (strings.EqualFold(word, name) || strings.EqualFold(word, owner+"-"+name))
}

func (t *Tree) ownAlias(a string) bool {
	if a == t.Reg.Self {
		return true
	}
	e, ok := t.Reg.Aliases[a]
	return ok && e.Repo != "" && strings.EqualFold(e.Repo, t.Repo)
}
