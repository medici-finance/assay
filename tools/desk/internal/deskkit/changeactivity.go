package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// changeactivity.go — when many changes last moved, by whom, and how far they are behind.
//
// One change costs GitHub a commit read, a comment read and a compare, and GetCommit asks again for
// every hundred files of the commit: a head that merges the main branch has thousands. A caller that
// knows its changes beforehand asks for all of them together here. What a shared answer does not
// prove is not in it, and says nothing about the change: the caller then makes that change's own read.

// ChangeHead is the commit at the head of a change. By is the account the forge links its committer
// to, else its author, as the commit's own read names it; empty when it links neither.
type ChangeHead struct{ SHA, CommittedAt, By string }

// errHeadByID stands where a shared answer has no head. By the number of its change a commit could be
// a later one than the caller means, so the caller reads it by its id (ReadCommitInfo).
var errHeadByID = errors.New("the head commit is not in the shared answer")

// ReadChangeActivity reads the head commit and the replies of changes: an ItemChangeActivity for each
// number. The caller compares Head.SHA with the head it means. An error that is not ForgeLimitSpent
// leaves that part to its own read. It is nil where the backend answers no shared query. After a limit
// that the next query would meet too, no further group is asked for; the allowance of REST reads, met
// where the account of a commit is read, is none of these.
func ReadChangeActivity(f Forge, repo ForgeRepo, numbers []int) map[int]ItemRead {
	if !CanBatchItems(f) {
		return nil
	}
	out := map[int]ItemRead{}
	var stop error
	for group := range slices.Chunk(numbers, BatchSize(ItemChangeActivity)) {
		if stop != nil {
			maps.Copy(out, itemFailures(group, stop))
			continue
		}
		for n, read := range ReadItems(f, repo, ItemChangeActivity, group) {
			out[n] = read
			for _, err := range append(slices.Collect(maps.Values(read.Failed)), read.Err) {
				if stopsQueries(err) {
					stop = err
				}
			}
		}
	}
	return out
}

func itemReadHead(_ ForgeRepo, _ int, raw json.RawMessage) (ItemRead, bool) {
	var w struct {
		Head struct{ Nodes []struct{ Commit *gqlCommit } }
	}
	if json.Unmarshal(raw, &w) != nil || len(w.Head.Nodes) != 1 || w.Head.Nodes[0].Commit == nil {
		return ItemRead{}, false
	}
	c := *w.Head.Nodes[0].Commit
	who, _, ok := c.accounts()
	if !ok || c.CommittedDate == "" {
		return ItemRead{}, false
	}
	read := ItemRead{Head: &ChangeHead{SHA: c.Oid, CommittedAt: c.CommittedDate, By: who.Committer.Login}}
	if read.Head.By == "" {
		// The query names people only. An app, or nobody, is for the commit's own read to say.
		read.unnamed = []gqlCommit{c}
	}
	return read, true
}

// forgeCommentsPage is how many comments the shared read asks for.
const forgeCommentsPage = 100

// itemReadReplies takes no page that is longer than the one asked for: what it holds is not known.
func itemReadReplies(repo ForgeRepo, n int, raw json.RawMessage) (ItemRead, bool) {
	read, whole := itemReadComments(repo, n, raw)
	return read, whole && len(read.Comments) <= forgeCommentsPage
}

// waitForAllText is the forge's word to wait with every read, also where the same text names an allowance.
var waitForAllText = lazyRegexp(`(?i)\bsecondary rate limit|\babuse detection`)

// LimitIn reports whether err is a limit of the forge, and whether it is the word to wait with every
// read. That is every limit but an hourly allowance that is used up: GraphQL queries have one and REST
// reads another, so that one is about its own kind alone. The status does not tell them apart, and
// neither do digits in the text: GitHub says either with 403 or 429. An error does not hold the
// headers of its answer; whoever has them goes by Retry-After first.
func LimitIn(err error) (hit, wait bool) {
	if !ForgeLimitSpent(err) {
		return false, false
	}
	words := err.Error()
	var ae *ForgeAPIError
	if errors.As(err, &ae) {
		words = ae.Message
	}
	return true, !graphQLQuotaText.MatchString(words) || waitForAllText.MatchString(words)
}

// stopsQueries reports whether err is a limit that the next GraphQL query would meet: any but the
// allowance of the reads that are no queries.
func stopsQueries(err error) bool {
	hit, wait := LimitIn(err)
	var ae *ForgeAPIError
	return wait || hit && (!errors.As(err, &ae) || ae.Path == "/graphql")
}

// waitFirst are the errors of a GraphQL answer, the forge's word to wait with everything before all
// others. An answer can name an allowance that is used up too, in any order, and who reads the first
// limit alone must not take it for the allowance, which leaves REST reads to go on.
type waitFirst []answerProblem

type answerProblem struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Path    []any  `json:"path"`
}

func (l *waitFirst) UnmarshalJSON(raw []byte) error {
	var errs []answerProblem
	if err := json.Unmarshal(raw, &errs); err != nil {
		return err
	}
	rank := func(e answerProblem) int {
		if _, wait := LimitIn(errors.New(strings.TrimSpace(e.Type + " " + e.Message))); wait {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(errs, func(a, b answerProblem) int { return rank(a) - rank(b) })
	*l = errs
	return nil
}

// nameHead fills in who committed Head, or takes Head out when that was not found.
func (r *ItemRead) nameHead(by map[string]CommitAccounts, spent error) {
	r.unnamed = nil
	if who, ok := by[strings.ToLower(r.Head.SHA)]; ok {
		r.Head.By = who.Committer.Login
		if r.Head.By == "" {
			r.Head.By = who.Author.Login
		}
		return
	}
	err := errHeadByID
	if spent != nil {
		err = Unverifiable("could-not-check: the accounts of a head commit: "+ForgeLimitSpentText, spent)
	}
	r.Head = nil
	r.take(ItemChangeHead, ItemRead{Err: err})
}

// ReadCommitInfo is GetCommit for a caller that needs no files: Files is empty and FilesComplete
// false. GitHub answers it with one request, however many files the commit has.
func ReadCommitInfo(f Forge, repo ForgeRepo, sha string) (*RepoCommit, error) {
	switch v := f.(type) {
	case *outboundForge:
		return ReadCommitInfo(v.Forge, repo, sha)
	case *readOnlyForge:
		return ReadCommitInfo(v.inner, repo, sha)
	case *GitHubForge:
		if strings.TrimSpace(sha) == "" {
			break
		}
		var w ghCommitWire
		if err := v.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/commits/%s?per_page=1", repo.Owner, repo.Name, sha), nil, &w); err != nil {
			return nil, err
		}
		if immutableCommitRef(sha) && !strings.EqualFold(w.SHA, sha) {
			return nil, Unverifiable("commit response does not match pinned reference", nil)
		}
		c := w.toRepoCommit()
		c.Files, c.FilesComplete = nil, false
		return &c, nil
	}
	return f.GetCommit(repo, sha)
}

// BranchHead is the head of a change: its branch, and the commit that the caller saw there.
type BranchHead struct{ Branch, SHA string }

// compareHeadsPage is how many compares one query asks for. The forge works each one out.
const compareHeadsPage = 25

var compareHeadsQuery = func() string {
	var vars, fields strings.Builder
	for i := range compareHeadsPage {
		fmt.Fprintf(&vars, ",$h%d:String!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&fields, "a%d:compare(headRef:$h%d)@include(if:$use%d){status aheadBy behindBy headTarget{oid}} ", i, i, i)
	}
	return `query($owner:String!,$name:String!,$base:String!` + vars.String() + `){repository(owner:$owner,name:$name){nameWithOwner ref(qualifiedName:$base){` + fields.String() + `}}}`
}()

// CompareHeads is CompareRefs of the branch base with each head, without commits and files, by the
// head's SHA. The forge compares branches here and says which commit it found at each: one that is
// not the caller's (a push since, a branch of the same name in a fork) is not in the answer, and
// neither is anything else that is not certain. For those the caller asks CompareRefs, but not after
// an error: that is the forge's word to wait, which is for those reads as well.
func CompareHeads(f Forge, repo ForgeRepo, base string, heads []BranchHead) (map[string]RefComparison, error) {
	switch v := f.(type) {
	case *outboundForge:
		return CompareHeads(v.Forge, repo, base, heads)
	case *readOnlyForge:
		return CompareHeads(v.inner, repo, base, heads)
	case *GitHubForge:
		if ValidRepoSlug(repo.Slug()) && (v.onlyRepo == "" || strings.EqualFold(v.onlyRepo, repo.Slug())) {
			return v.compareHeads(repo, base, heads)
		}
	}
	return nil, nil
}

func (g *GitHubForge) compareHeads(repo ForgeRepo, base string, heads []BranchHead) (map[string]RefComparison, error) {
	out := map[string]RefComparison{}
	if len(heads) < 2 {
		return out, nil // its own read costs the same and is certain
	}
	for group := range slices.Chunk(heads, compareHeadsPage) {
		answered := false
		for queue := [][]BranchHead{group}; len(queue) > 0; {
			next := queue[0]
			queue = queue[1:]
			err := g.compareHeadsGroup(repo, base, next, out)
			hit, wait := LimitIn(err)
			var again errAsk
			switch {
			case err == nil:
				answered = true
			case wait:
				return out, err
			case hit:
				return out, nil // CompareRefs has an allowance of its own
			case errors.As(err, &again) && len(next) > compareHeadsPage/4:
				queue = append(queue, next[:len(next)/2], next[len(next)/2:])
			}
		}
		if !answered {
			break // a forge that answers no such query is not asked for the rest
		}
	}
	return out, nil
}

// compareHeadsGroup sends one query and puts what it proves into into. An error is about all of it.
func (g *GitHubForge) compareHeadsGroup(repo ForgeRepo, base string, heads []BranchHead, into map[string]RefComparison) error {
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "base": "refs/heads/" + base}
	for i := range compareHeadsPage {
		branch := ""
		if i < len(heads) {
			branch = heads[i].Branch
		}
		vars[fmt.Sprintf("h%d", i)], vars[fmt.Sprintf("use%d", i)] = branch, branch != ""
	}
	var wire struct {
		Data struct {
			Repository *struct {
				NameWithOwner string
				Ref           map[string]*struct {
					Status            string
					AheadBy, BehindBy *int
					HeadTarget        *struct{ Oid string }
				}
			} `json:"repository"`
		} `json:"data"`
		Errors waitFirst `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": compareHeadsQuery, "variables": vars}, &wire); err != nil {
		if !ForgeLimitSpent(err) && (ghReadClass(err) == pager.Transient || IsForgeBodyOverCap(err)) {
			err = errAsk{err}
		}
		return err
	}
	for _, e := range wire.Errors {
		if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			return Unverifiable(ForgeLimitSpentText+": "+StripControl(e.Message), nil)
		}
	}
	broken := map[string]bool{}
	for _, e := range wire.Errors {
		if len(e.Path) < 3 {
			return errAsk{Unverifiable("the forge answered with an error: "+StripControl(e.Message), nil)}
		}
		slot, _ := e.Path[2].(string)
		broken[slot] = true
	}
	if wire.Data.Repository == nil || !strings.EqualFold(wire.Data.Repository.NameWithOwner, repo.Slug()) {
		return Unverifiable("the forge did not answer for "+repo.Slug(), nil)
	}
	for i, h := range heads {
		slot := fmt.Sprintf("a%d", i)
		c := wire.Data.Repository.Ref[slot]
		if broken[slot] || c == nil || c.AheadBy == nil || c.BehindBy == nil || c.HeadTarget == nil ||
			!fullSHARe.MatchString(h.SHA) || c.HeadTarget.Oid != h.SHA || !compareAddsUp(c.Status, *c.AheadBy, *c.BehindBy) {
			continue
		}
		into[h.SHA] = RefComparison{Status: strings.ToLower(c.Status), AheadBy: *c.AheadBy, BehindBy: *c.BehindBy}
	}
	return nil
}

// compareAddsUp reports whether the forge's word for a comparison and its two counts say the same.
func compareAddsUp(status string, ahead, behind int) bool {
	switch status {
	case "IDENTICAL":
		return ahead == 0 && behind == 0
	case "AHEAD":
		return ahead > 0 && behind == 0
	case "BEHIND":
		return ahead == 0 && behind > 0
	case "DIVERGED":
		return ahead > 0 && behind > 0
	}
	return false
}
