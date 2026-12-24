package main

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// kind is one thing deskread reads, for whole repositories or for single items.
type kind struct {
	short         string
	issue, change bool // what an item kind reads
	ci            bool // served with the CI job's own token
	states        []string
	repo          func(f forge.Forge, repo forge.Repo, o *options, r *repoResult) error
	item          func(f forge.Forge, repo forge.Repo, o *options, r *itemResult) error
}

func kindNames(want func(kind) bool) (names []string) {
	for _, n := range slices.Sorted(maps.Keys(kinds)) {
		if want == nil || want(kinds[n]) {
			names = append(names, n)
		}
	}
	return names
}

type repoResult struct {
	Repo          string    `json:"repo"`
	Issues        *[]issue  `json:"issues,omitempty"`
	Incomplete    *bool     `json:"incomplete,omitempty"`
	PageCap       int       `json:"pageCap,omitempty"`
	Changes       *[]change `json:"changes,omitempty"`
	DefaultBranch string    `json:"defaultBranch,omitempty"`
	CommitChanges *[]int    `json:"commitChanges,omitempty"`
}

type itemResult struct {
	target
	Trust         *trust        `json:"trust,omitempty"`
	Comments      *[]comment    `json:"comments,omitempty"`
	Issue         *issueDetail  `json:"issue,omitempty"`
	IssueStates   *issueStates  `json:"issueStates,omitempty"`
	LabelEvents   *labelEvents  `json:"labelEvents,omitempty"`
	Change        *changeDetail `json:"change,omitempty"`
	ChangeCommits *commits      `json:"changeCommits,omitempty"`
	ChangeFiles   *files        `json:"changeFiles,omitempty"`
	Reviews       *[]review     `json:"reviews,omitempty"`
}

type account struct {
	Login string `json:"login,omitempty"`
	ID    int64  `json:"id,omitempty"`
	Type  string `json:"type,omitempty"`
}

func accountOf(a forge.Account) *account {
	if a.Login == "" && a.ID == 0 && a.Type == "" {
		return nil
	}
	return &account{a.Login, a.ID, a.Type}
}

type issue struct {
	Number      int      `json:"number"`
	Title       string   `json:"title,omitempty"`
	State       string   `json:"state"`
	AuthorLogin string   `json:"authorLogin,omitempty"`
	AuthorID    int64    `json:"authorId,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	CreatedAt   string   `json:"createdAt,omitempty"`
	URL         string   `json:"url,omitempty"`
	ClosedAt    string   `json:"closedAt,omitempty"`
	AuthorType  string   `json:"authorType,omitempty"`
}

type change struct {
	Number    int      `json:"number"`
	State     string   `json:"state"`
	HeadSHA   string   `json:"headSha,omitempty"`
	HeadRef   string   `json:"headRef,omitempty"`
	Title     string   `json:"title,omitempty"`
	Body      string   `json:"body,omitempty"`
	MergedAt  string   `json:"mergedAt,omitempty"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
	Author    *account `json:"author,omitempty"`
	BaseRef   string   `json:"baseRef,omitempty"`
	CrossRepo string   `json:"crossRepo,omitempty"`
	HeadRepo  string   `json:"headRepo,omitempty"`
}

type trust struct {
	BodyEditedAt     string  `json:"bodyEditedAt,omitempty"`
	Complete         bool    `json:"complete"`
	BodyHistoryKnown bool    `json:"bodyHistoryKnown"`
	Events           []event `json:"events"`
}

type event struct {
	AuthorLogin string `json:"authorLogin,omitempty"`
	AuthorID    int64  `json:"authorId,omitempty"`
	AuthorBot   bool   `json:"authorBot,omitempty"`
	CreatedAt   string `json:"createdAt"`
	EditedAt    string `json:"editedAt,omitempty"`
}

type comment struct {
	AuthorLogin string `json:"authorLogin,omitempty"`
	AuthorID    int64  `json:"authorId,omitempty"`
	CreatedAt   string `json:"createdAt"`
	Body        string `json:"body"`
	DatabaseID  int64  `json:"databaseId,omitempty"`
	AuthorType  string `json:"authorType,omitempty"`
	URL         string `json:"url,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type review struct {
	SubmissionID int64  `json:"submissionId,omitempty"`
	URL          string `json:"url,omitempty"`
	AuthorLogin  string `json:"authorLogin,omitempty"`
	AuthorID     int64  `json:"authorId,omitempty"`
	State        string `json:"state"`
	CommitID     string `json:"commitId,omitempty"`
	SubmittedAt  string `json:"submittedAt,omitempty"`
	Body         string `json:"body,omitempty"`
}

type issueDetail struct {
	State    string   `json:"state"`
	Title    string   `json:"title,omitempty"`
	Body     string   `json:"body,omitempty"`
	URL      string   `json:"url,omitempty"`
	Labels   []string `json:"labels,omitempty"`
	Author   *account `json:"author,omitempty"`
	ClosedBy *account `json:"closedBy,omitempty"`
}

type stateEvent struct {
	Kind      string   `json:"kind"`
	Actor     *account `json:"actor,omitempty"`
	CreatedAt string   `json:"createdAt,omitempty"`
}

type closingChange struct {
	Repo   string   `json:"repo,omitempty"`
	Number int      `json:"number"`
	Merged bool     `json:"merged"`
	Author *account `json:"author,omitempty"`
}

type issueStates struct {
	Complete       bool            `json:"complete"`
	Events         []stateEvent    `json:"events"`
	ClosingChanges []closingChange `json:"closingChanges"`
}

type labelEvent struct {
	Label      string `json:"label"`
	Removed    bool   `json:"removed"`
	CreatedAt  string `json:"createdAt,omitempty"`
	ActorLogin string `json:"actorLogin,omitempty"`
	ActorID    int64  `json:"actorId,omitempty"`
}

type labelEvents struct {
	Complete bool         `json:"complete"`
	Events   []labelEvent `json:"events"`
}

type changeDetail struct {
	State          string   `json:"state"`
	Draft          bool     `json:"draft,omitempty"`
	Merged         bool     `json:"merged,omitempty"`
	MergedAt       string   `json:"mergedAt,omitempty"`
	MergeCommitSHA string   `json:"mergeCommitSha,omitempty"`
	HeadSHA        string   `json:"headSha,omitempty"`
	HeadRef        string   `json:"headRef,omitempty"`
	BaseRef        string   `json:"baseRef,omitempty"`
	CrossRepo      string   `json:"crossRepo,omitempty"`
	ChangedFiles   int      `json:"changedFiles"`
	Title          string   `json:"title,omitempty"`
	Body           string   `json:"body,omitempty"`
	URL            string   `json:"url,omitempty"`
	Author         *account `json:"author,omitempty"`
}

type commits struct {
	Complete bool     `json:"complete"`
	SHAs     []string `json:"shas"`
}

type files struct {
	Complete     bool   `json:"complete"`
	ChangedFiles int    `json:"changedFiles"`
	Files        []file `json:"files"`
}

type file struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previousFilename,omitempty"`
	Status           string `json:"status,omitempty"`
	Patch            string `json:"patch,omitempty"`
	PatchAbsent      bool   `json:"patchAbsent"`
}

// each converts a list and never gives a nil one.
func each[A, B any](in []A, f func(A) B) []B {
	out := make([]B, 0, len(in))
	for _, x := range in {
		out = append(out, f(x))
	}
	return out
}

// got refuses an answer that is missing altogether, which a forge can give without an error.
func got[T any](v *T, err error, what, where string) (*T, error) {
	if err == nil && v == nil {
		err = kit.Unverifiable("the forge returned no "+what+" for "+where, nil)
	}
	return v, err
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func trustOf(p *forge.TrustPayload, err error, r *itemResult) error {
	p, err = got(p, err, "trust payload", r.String())
	if err == nil {
		r.Trust = &trust{stamp(p.BodyEdited), p.Complete, p.BodyHistoryKnown, each(p.Events, func(e forge.ContentEvent) event {
			return event{e.Author, e.AuthorID, e.ForgeBot, stamp(e.CreatedAt), stamp(e.EditedAt)}
		})}
	}
	return err
}

var kinds map[string]kind

func init() {
	kinds = map[string]kind{
		"issues": {short: "open issues per repo (deskkit.Forge.ListOpenIssues)", ci: true,
			repo: func(f forge.Forge, repo forge.Repo, _ *options, r *repoResult) error {
				list, err := f.ListOpenIssues(repo)
				out := each(list, func(s forge.IssueSummary) issue {
					return issue{Number: s.Number, Title: s.Title, State: "open", AuthorLogin: s.Author.Login, AuthorID: s.Author.ID,
						Labels: s.Labels, CreatedAt: s.CreatedAt, URL: s.URL}
				})
				r.Issues = &out
				return err
			}},
		"issue-list": {short: "issues of a stated state, optionally one label, with Incomplete on overflow (deskkit.Forge.ListIssues)",
			states: []string{"open", "closed", "all"},
			repo: func(f forge.Forge, repo forge.Repo, o *options, r *repoResult) error {
				q := forge.IssueListQuery{State: *o.state}
				if o.label != nil {
					q.Label = *o.label
				}
				list, err := f.ListIssues(repo, q)
				list, err = got(list, err, "issue list", r.Repo)
				if err != nil {
					return err
				}
				out := each(list.Issues, func(s forge.IssueSummary) issue {
					return issue{s.Number, s.Title, s.State, s.Author.Login, s.Author.ID, s.Labels, s.CreatedAt, s.URL, s.ClosedAt, s.Author.Type}
				})
				r.Issues, r.Incomplete, r.PageCap = &out, &list.Incomplete, list.PageCap
				return nil
			}},
		"changes": {short: "changes of a stated state with author, base, fork facts (deskkit.Forge.ListChanges)",
			states: []string{"merged", "closed", "all"},
			repo: func(f forge.Forge, repo forge.Repo, o *options, r *repoResult) error {
				all := *o.state == "all"
				list, err := f.ListChanges(repo, forge.ChangeStates{Open: all, Merged: all || *o.state == "merged", Closed: all || *o.state == "closed"})
				list, err = got(list, err, "change list", r.Repo)
				if err != nil {
					return err
				}
				out := each(list.Changes, func(c forge.ChangeRef) change {
					return change{c.Number, c.State, c.HeadSHA, c.HeadRef, c.Title, c.Body, c.MergedAt, c.UpdatedAt, accountOf(c.Author),
						c.BaseRef, c.CrossRepo, c.HeadRepo}
				})
				r.Changes, r.Incomplete, r.PageCap = &out, &list.Incomplete, list.PageCap
				return nil
			}},
		"default-branch": {short: "a repository's default branch (deskkit.Forge.RepoDefaultBranch)",
			repo: func(f forge.Forge, repo forge.Repo, _ *options, r *repoResult) (err error) {
				r.DefaultBranch, err = f.RepoDefaultBranch(repo)
				if err == nil && r.DefaultBranch == "" {
					err = kit.Unverifiable("the forge reported no default branch for "+repo.Slug(), nil)
				}
				return err
			}},
		"commit-changes": {short: "the numbers of the changes the forge associates with one commit, any state (deskkit.Forge.ListCommitChanges)",
			repo: func(f forge.Forge, repo forge.Repo, o *options, r *repoResult) error {
				list, err := f.ListCommitChanges(repo, *o.sha)
				list = append([]int{}, list...)
				r.CommitChanges = &list
				return err
			}},

		"trust": {short: "an issue's trust-gate content events, one bounded page (deskkit.Forge.IssueTrustEvents)", issue: true, ci: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				p, err := f.IssueTrustEvents(repo, r.Number)
				return trustOf(p, err, r)
			}},
		"change-trust": {short: "a change's trust-gate content events, its body-edit time included (deskkit.Forge.PRTrustEvents)", change: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				p, err := f.PRTrustEvents(repo, r.Number)
				return trustOf(p, err, r)
			}},
		"comments": {short: "an issue's or a change's whole comment thread, oldest first (deskkit.Forge.ListCommentsTyped, on the target the address flag names)",
			issue: true, change: true, ci: true,
			item: func(f forge.Forge, repo forge.Repo, o *options, r *itemResult) error {
				on := forge.TargetIssue
				if o.onChange {
					on = forge.TargetChange
				}
				list, err := f.ListCommentsTyped(repo, r.Number, on)
				out := each(list, func(c forge.Comment) comment {
					return comment{c.Author.Login, c.Author.ID, c.CreatedAt, c.Body, c.DatabaseID, c.Author.Type, c.URL, c.UpdatedAt}
				})
				r.Comments = &out
				return err
			}},
		"issue": {short: "one issue: state, body, author with type, closer (deskkit.Forge.GetIssueTyped, issue kind)", issue: true, ci: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				i, err := f.GetIssueTyped(repo, r.Number, forge.TargetIssue)
				i, err = got(i, err, "issue", r.String())
				if err != nil {
					return err
				}
				if i.IsPullRequest {
					return kit.Unverifiable(fmt.Sprintf("could-not-check: %s#%d is a change, not an issue", r.Repo, r.Number), nil)
				}
				r.Issue = &issueDetail{i.State, i.Title, i.Body, i.URL, i.Labels, accountOf(i.Author), accountOf(i.ClosedBy)}
				return nil
			}},
		"issue-states": {short: "an issue's close/reopen events and closing changes (deskkit.Forge.IssueStateEvents)", issue: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				h, err := f.IssueStateEvents(repo, r.Number)
				h, err = got(h, err, "state history", r.String())
				if err != nil {
					return err
				}
				r.IssueStates = &issueStates{h.Complete,
					each(h.Events, func(e forge.IssueStateEvent) stateEvent { return stateEvent{e.Kind, accountOf(e.Actor), e.CreatedAt} }),
					each(h.ClosingChanges, func(c forge.ClosingChange) closingChange {
						return closingChange{c.Repo, c.Number, c.Merged, accountOf(c.Author)}
					})}
				return nil
			}},
		"label-events": {short: "an issue's whole label history, unnamed events kept, with Complete (deskkit.Forge.IssueLabelHistory)", issue: true, ci: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				h, err := f.IssueLabelHistory(repo, r.Number)
				h, err = got(h, err, "label history", r.String())
				if err != nil {
					return err
				}
				r.LabelEvents = &labelEvents{h.Complete, each(h.Events, func(e forge.LabelEvent) labelEvent {
					return labelEvent{e.Name, e.Removed, e.CreatedAt, e.AppliedBy, e.AppliedByID}
				})}
				return nil
			}},
		"change": {short: "one change, with its merge-commit SHA (deskkit.Forge.GetPullRequest)", change: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				p, err := f.GetPullRequest(repo, r.Number)
				p, err = got(p, err, "change", r.String())
				if err != nil {
					return err
				}
				r.Change = &changeDetail{p.State, p.Draft, p.Merged, p.MergedAt, p.MergeCommitSHA, p.HeadSHA, p.HeadRef, p.BaseRef, p.CrossRepo,
					p.ChangedFiles, p.Title, p.Body, p.URL, accountOf(p.Author)}
				return nil
			}},
		"change-commits": {short: "a change's own commit SHAs, with Complete (deskkit.Forge.ListChangeCommits)", change: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				c, err := f.ListChangeCommits(repo, r.Number)
				c, err = got(c, err, "commit list", r.String())
				if err != nil {
					return err
				}
				r.ChangeCommits = &commits{c.Complete, append([]string{}, c.SHAs...)}
				return nil
			}},
		"change-files": {short: "a change's file list with patches, reconciled against its file count (deskkit.Forge.ListChangedFiles + GetPullRequest)",
			change: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				p, err := f.GetPullRequest(repo, r.Number)
				p, err = got(p, err, "change", r.String())
				if err != nil {
					return err
				}
				list, err := f.ListChangedFiles(repo, r.Number)
				if err != nil {
					return err
				}
				r.ChangeFiles = &files{len(list) == p.ChangedFiles, p.ChangedFiles, each(list, func(c forge.ChangedFile) file {
					return file{c.Filename, c.PreviousFilename, c.Status, c.Patch, c.PatchAbsent}
				})}
				return nil
			}},
		"reviews": {short: "a change's whole review array, oldest first, one row per submission (deskkit.Forge.ReviewsAtHead)", change: true,
			item: func(f forge.Forge, repo forge.Repo, _ *options, r *itemResult) error {
				list, err := f.ReviewsAtHead(repo, r.Number)
				out := each(list, func(v forge.Review) review {
					return review{v.SubmissionID(), v.URL, v.Author.Login, v.Author.ID, v.State, v.CommitID, v.SubmittedAt, v.Body}
				})
				r.Reviews = &out
				return err
			}},
	}
}
