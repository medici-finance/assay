package main

// issuereads.go — the shared reads behind `changes` and `html`.
//
// Both commands judge many issues of a few repositories. Asked one by one, every issue costs a
// read of itself, of its edit history and of its comments, and often of the default branch and of
// a brief: about 1,900 requests a run on a real queue. Here one query answers for up to a hundred
// issues of a repository, and what all of its issues need is read once.
//
// The rules that judge an issue do not know: issueReads is a deskkit.Forge that answers from what
// was read ahead. Nothing outlives the run, so every run judges what the forge says now. An issue
// that a shared answer did not give is read alone. A forge that has no shared read (GitLab) has none
// of this: each of its issues is judged by its own reads, as `show` judges it.

import (
	"cmp"
	"slices"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A shared query that gives only some of its issues is mostly one that asked for too much. While
// more than lostFew are lost, they are asked for again, lostSize at a time.
const lostFew, lostSize = 3, 20

// issueReads is one repository in one run. It is not safe for use by several goroutines.
type issueReads struct {
	deskkit.Forge
	repo  deskkit.ForgeRepo
	err   error                                 // why the repository has no forge
	alone func(number int) (inboxAction, error) // judges an issue of a forge without a shared read
	items map[int]deskkit.ItemRead

	// GitHub has one limit for queries and another for the plain read of an issue. Each of these says
	// that its limit is used up: no more own reads of that kind are tried, even where the limit was one
	// that soon passes. GitHub may ban an integration that goes on asking while it is limited.
	noQuery, noIssue error

	branch string
	files  map[deskkit.ReadFileInput]*deskkit.FileContent
	head   []deskkit.RepoCommit
	cards  map[string][]byte // by checkout and revision
}

// readAhead reads the numbered issues of every repository, several repositories at once.
func readAhead(numbers map[string][]int, observers ...deskkit.RequestObserver) map[string]*issueReads {
	repos := make([]string, 0, len(numbers))
	for repo := range numbers {
		repos = append(repos, repo)
	}
	got := make([]*issueReads, len(repos))
	eachAtOnce(len(repos), func(i int) { got[i] = readRepoAhead(repos[i], numbers[repos[i]], observers...) })
	out := map[string]*issueReads{}
	for i, repo := range repos {
		out[repo] = got[i]
	}
	return out
}

func readRepoAhead(repo string, numbers []int, observers ...deskkit.RequestObserver) *issueReads {
	f, fr, err := forgeFor(repo, observers...)
	r := &issueReads{Forge: f, repo: fr, err: err,
		files: map[deskkit.ReadFileInput]*deskkit.FileContent{}, cards: map[string][]byte{}}
	if err != nil {
		return r
	}
	if !deskkit.CanBatchItems(f) {
		r.alone = func(number int) (inboxAction, error) {
			return readInboxAction(repo, number, observers...)
		}
		return r
	}
	r.items = readThreads(f, fr, numbers)
	var bodies []string
	for _, read := range r.items {
		if read.Issue != nil {
			bodies = append(bodies, read.Issue.Body)
		}
	}
	for file, content := range deskkit.DecisionBriefFiles(f, fr, func() (string, error) { return r.RepoDefaultBranch(fr) }, bodies) {
		r.files[deskkit.ReadFileInput{File: file, Ref: r.branch}] = content
	}
	return r
}

// readThreads reads the numbered issues in shared queries. Those that it could not get whole say
// why, and held has them read alone when they are judged.
func readThreads(f deskkit.Forge, repo deskkit.ForgeRepo, numbers []int) map[int]deskkit.ItemRead {
	const kind = deskkit.ItemIssueThread
	items := deskkit.ReadManyItems(f, repo, kind, numbers, deskkit.BatchSize(kind))
	whole := func(read deskkit.ItemRead) bool { return read.Err == nil && len(read.Failed) == 0 }
	lost := func() (out []int) {
		for n, read := range items {
			// With the limit used up, asking again only fails again.
			if !whole(read) && !deskkit.ForgeLimitSpent(read.Err) {
				out = append(out, n)
			}
		}
		return out
	}
	// Where no answer gave an issue whole, or asking again gives less than half of them, the own reads
	// are what is left.
	now := lost()
	for more := len(now) < len(items); more && len(now) > lostFew; {
		for n, read := range deskkit.ReadManyItems(f, repo, kind, now, lostSize) {
			if whole(read) {
				items[n] = read
			}
		}
		before := len(now)
		now = lost()
		more = 2*len(now) <= before
	}
	return items
}

// held gives one part of an issue as it was read ahead. It says false when the caller is to read
// the part now: it was not read ahead, or the shared read lost it.
func (r *issueReads) held(repo deskkit.ForgeRepo, n int, part deskkit.ItemKind) (deskkit.ItemRead, error, bool) {
	if repo != r.repo {
		return deskkit.ItemRead{}, nil, false
	}
	if read, ok := r.items[n]; ok {
		err := cmp.Or(read.Err, read.Failed[part])
		if err == nil {
			return read, nil, true
		}
		note(&r.noQuery, err)
		if part == deskkit.ItemIssue {
			// The edit history proves a body only when it is read after the body.
			delete(r.items, n)
		}
	}
	spent := r.noQuery
	if part == deskkit.ItemIssue {
		spent = r.noIssue
	}
	return deskkit.ItemRead{}, spent, spent != nil
}

// note keeps err when it says that the limit is used up. Any other failure is about its own read alone.
func note(spent *error, err error) {
	if deskkit.ForgeLimitSpent(err) {
		*spent = err
	}
}

func (r *issueReads) GetIssueTyped(repo deskkit.ForgeRepo, n int, kind deskkit.TargetKind) (*deskkit.Issue, error) {
	if kind == deskkit.TargetIssue {
		if read, err, ok := r.held(repo, n, deskkit.ItemIssue); ok {
			return read.Issue, err
		}
	}
	iss, err := r.Forge.GetIssueTyped(repo, n, kind)
	note(&r.noIssue, err)
	return iss, err
}

// IssueTrustEvents tells when the body was edited. The events are not in a shared answer, and
// Complete says so.
func (r *issueReads) IssueTrustEvents(repo deskkit.ForgeRepo, n int) (*deskkit.TrustPayload, error) {
	if read, err, ok := r.held(repo, n, deskkit.ItemIssueEdit); ok {
		return read.Trust, err
	}
	trust, err := r.Forge.IssueTrustEvents(repo, n)
	note(&r.noQuery, err)
	return trust, err
}

func (r *issueReads) ListCommentsTyped(repo deskkit.ForgeRepo, n int, kind deskkit.TargetKind) ([]deskkit.Comment, error) {
	if kind == deskkit.TargetIssue {
		if read, err, ok := r.held(repo, n, deskkit.ItemIssueComments); ok {
			return read.Comments, err
		}
	}
	cs, err := r.Forge.ListCommentsTyped(repo, n, kind)
	note(&r.noQuery, err)
	return cs, err
}

func (r *issueReads) RepoDefaultBranch(repo deskkit.ForgeRepo) (string, error) {
	if repo == r.repo && r.branch != "" {
		return r.branch, nil
	}
	branch, err := r.Forge.RepoDefaultBranch(repo)
	if err == nil && repo == r.repo {
		r.branch = branch
	}
	return branch, err
}

// ReadFile keeps every file that was read. A failure is tried again by the next issue that needs
// the file.
func (r *issueReads) ReadFile(repo deskkit.ForgeRepo, in deskkit.ReadFileInput) (*deskkit.FileContent, error) {
	if repo != r.repo {
		return r.Forge.ReadFile(repo, in)
	}
	if fc := r.files[in]; fc != nil {
		return fc, nil
	}
	fc, err := r.Forge.ReadFile(repo, in)
	if err == nil && fc != nil {
		r.files[in] = fc
	}
	return fc, err
}

// ListRecentCommits keeps the newest commit, so that every sign-off card of the repository is
// judged at one revision. confirmHeads asks for it again once all are judged.
func (r *issueReads) ListRecentCommits(repo deskkit.ForgeRepo, limit int) ([]deskkit.RepoCommit, error) {
	if repo != r.repo || limit != 1 {
		return r.Forge.ListRecentCommits(repo, limit)
	}
	if len(r.head) == 1 {
		return r.head, nil
	}
	commits, err := r.Forge.ListRecentCommits(repo, limit)
	if err == nil {
		r.head = commits
	}
	return commits, err
}

// verifyCards runs the generator of the sign-off cards once for a checkout at a revision: it
// writes the cards of the whole repository each time. The caller has checked that the checkout is
// clean at head. keeps says that what came out now is kept for the next cards: the caller then
// looks at the checkout again, and has it forgotten when that is no longer clean. A nil r, for an
// issue that is judged alone, keeps nothing.
func (r *issueReads) verifyCards(bin, root, head string) (out []byte, keeps bool, err error) {
	if r == nil {
		out, err = generateCards(bin, root)
		return out, false, err
	}
	key := root + "\x00" + head
	if out, ok := r.cards[key]; ok {
		return out, false, nil
	}
	if out, err = generateCards(bin, root); err == nil {
		r.cards[key] = out
	}
	return out, err == nil, err
}

// forget drops what was kept of a checkout that turned out to be modified: its first look, and the
// cards that were generated from it. The next card starts from the files as they are then.
func (r *issueReads) forget(root, head string) {
	forgetLook(root, head)
	if r != nil {
		delete(r.cards, root+"\x00"+head)
	}
}

// action judges one issue by what was read ahead.
func (r *issueReads) action(number int) (inboxAction, error) {
	if r.err != nil {
		return inboxAction{}, r.err
	}
	if r.alone != nil {
		return r.alone(number)
	}
	return inspectIssue(r, r.repo, number)
}

// judged is one row of the queue with its verdict.
type judged struct {
	row item
	inboxAction
	err error
}

// confirmHeads makes the last read of a ready sign-off card, once for all cards of a repository:
// the default branch must still be at the revision that they were judged at. When it moved, each
// of them is judged again by its own reads.
func confirmHeads(all []judged, reads map[string]*issueReads) {
	type answer struct {
		commits []deskkit.RepoCommit
		err     error
	}
	now := map[string]answer{}
	for i := range all {
		j := &all[i]
		if j.err != nil || j.State != "ready" || j.head == "" {
			continue
		}
		r := reads[j.row.Repo]
		at, asked := now[j.row.Repo]
		if !asked {
			at.commits, at.err = r.Forge.ListRecentCommits(r.repo, 1)
			now[j.row.Repo] = at
		}
		switch {
		case at.err != nil || len(at.commits) != 1:
			j.inboxAction = j.headUnconfirmed()
		case at.commits[0].SHA != j.head:
			j.inboxAction, j.err = inspectIssue(r.Forge, r.repo, j.row.Number)
		}
	}
}

// readDetails is fetchDetail for many issues, by row of items. An issue that is not in the answer
// is left to fetchDetail: its forge has no shared read, its detail was not whole, or a comment
// has no author, whom only the REST read may name.
func readDetails(items []item, observers ...deskkit.RequestObserver) map[int]issueDetail {
	numbers := map[string][]int{}
	for _, it := range items {
		numbers[it.Repo] = append(numbers[it.Repo], it.Number)
	}
	reads := readAhead(numbers, observers...)
	out := map[int]issueDetail{}
	for i, it := range items {
		r := reads[it.Repo]
		read, ok := r.items[it.Number]
		if !ok || read.Err != nil || read.Failed[deskkit.ItemIssueComments] != nil || read.Issue == nil {
			continue
		}
		if slices.ContainsFunc(read.Comments, func(c deskkit.Comment) bool { return c.Author.Login == "" }) {
			continue
		}
		d := issueDetail{Body: read.Issue.Body, Brief: deskkit.ReadDecisionBrief(r, r.repo, read.Issue.Body)}
		for _, c := range read.Comments {
			d.Comments = append(d.Comments, comment{Author: ghLogin(c.Author.Login), Body: c.Body})
		}
		out[i] = d
	}
	return out
}
