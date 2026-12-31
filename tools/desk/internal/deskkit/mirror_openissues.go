package deskkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters"
	ghupdates "github.com/medici-finance/assay/forgeread/adapters/github"
	"github.com/medici-finance/assay/forgeread/mirror"
)

// MirrorOpenIssuesProvenance names a stored copy whose full walks list open issues
// only. Such a copy knows a closed issue only if it closed while the copy was kept, so
// it cannot answer a question about closed issues, and a reader checks for this name.
const MirrorOpenIssuesProvenance = "postgres-mirror-open-issues-v1"

// mirrorIssueQuery lists issues without bodies. A full walk asks for open issues only.
// A later one asks for issues in either state updated since a bound, which is how a
// close is seen. newest is the last update of any issue at the moment of the request.
const mirrorIssueQuery = `query MirrorOpenIssues($owner: String!, $name: String!, $after: String, $states: [IssueState!], $since: DateTime) {
  repository(owner: $owner, name: $name) {
    nameWithOwner
    newest: issues(first: 1, orderBy: {field: UPDATED_AT, direction: DESC}) { nodes { updatedAt } }
    issues(first: 100, after: $after, states: $states, filterBy: {since: $since}, orderBy: {field: CREATED_AT, direction: ASC}) {
      totalCount
      pageInfo { hasNextPage endCursor }
      nodes {
        number title state createdAt updatedAt
        author {
          login __typename
          ... on User { databaseId }
          ... on Bot { databaseId }
          ... on Mannequin { databaseId }
          ... on Organization { databaseId }
        }
      }
    }
  }
}`

// mirrorIssueWalks bounds how often one refresh starts over because the list changed
// under it.
const mirrorIssueWalks = 3

const mirrorIssuesMoved = "population-changed"

type mirrorIssueRequest struct {
	Query     string `json:"query"`
	Variables struct {
		Owner  string   `json:"owner"`
		Name   string   `json:"name"`
		After  *string  `json:"after,omitempty"`
		States []string `json:"states"`
		Since  *string  `json:"since,omitempty"` // left out of a full walk: no bound
	} `json:"variables"`
}

type metadataIssue struct {
	Number    int
	Title     *string
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
	Author    *metadataActor
}

type mirrorIssueReply struct {
	Data struct {
		Repository *struct {
			NameWithOwner string
			Newest        struct {
				Nodes []struct{ UpdatedAt time.Time }
			}
			Issues metadataConnection[metadataIssue]
		}
	}
	Errors []struct{ Type string }
}

func (p *metadataIssue) observation(repo string) (adapters.IssueUpdate, bool) {
	if p == nil || p.Number <= 0 || p.Title == nil || p.CreatedAt.IsZero() || p.UpdatedAt.Before(p.CreatedAt) ||
		(p.State != "OPEN" && p.State != "CLOSED") {
		return adapters.IssueUpdate{}, false
	}
	row := adapters.IssueUpdate{Provider: "github", Repository: repo, Number: p.Number, Title: *p.Title,
		State: strings.ToLower(p.State), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	if p.Author != nil {
		// Some account kinds have no database id. The id then stays unknown.
		if p.Author.Login == "" || p.Author.ID < 0 {
			return adapters.IssueUpdate{}, false
		}
		row.Author = p.Author.update()
	}
	return row, true
}

// NewGitHubOpenIssueMirrorIngestSource selects the open-issue listing for a
// repository-scoped read-only GitHub backend. Attempts, admission and retry evidence
// go through the same native fence as every other mirror read.
func NewGitHubOpenIssueMirrorIngestSource(source *MirrorReadSource, admissionID, sourceID string, now func() time.Time, authority mirror.AttemptAuthority) (mirror.Source, error) {
	joined, err := newMirrorIngestSource(source, admissionID, sourceID, now, authority)
	if err != nil {
		return nil, err
	}
	joined.metadataBackend, joined.openIssues = source.githubMetadataBackend(), true
	if joined.metadataBackend == nil {
		return nil, Refused("the open-issue listing requires a repo-scoped read-only GitHub backend")
	}
	return joined, nil
}

// errMirrorPaused ends a walk that met a limit with a known end: the forge's own quota
// reset, or this source's budget for the window. Every request made so far is accounted
// for, so it is a rate limit to wait out and not a doubt about the accounting, which
// would hold the source for good.
var errMirrorPaused = errors.New("the open-issue listing met a request limit")

// ErrMirrorClockBehind marks an answer whose newest update is later than this machine's
// clock. The copy never stores a time it has not reached, so the read fails.
var ErrMirrorClockBehind = fmt.Errorf("%w: an update is later than this machine's clock", mirror.ErrInvalid)

// readOpenIssues proves a walk complete by accounting for the population the forge
// reports: the total stays the same on every page, no issue repeats, creation order
// holds and the rows add up to the total. An issue opened, closed or deleted during the
// walk breaks that, so the walk starts over, at most mirrorIssueWalks times and within
// the refresh's own request budget. A walk that never settles is incomplete.
//
// Those counts cannot see one issue close while another reopens. So a walk of more than
// one page then asks for every issue updated since it began, in either state, and puts
// the answer over its rows: a close, a reopening and an edit all move that stamp. If that
// answer takes more than one page it is asked for twice and must not differ. The result
// must still add up to the walk's total, or the walk starts over.
//
// ObservedUpTo is the newest update when the walk began, not the newest row seen: rows
// arrive in creation order, so an issue on an early page may change after it was read
// while a later page already carries a newer stamp.
func (s *mirrorIngestSource) readOpenIssues(ctx context.Context, attempt *mirrorAttemptState) (MirrorReadResult, error) {
	repo := s.source.repo
	cp := WithForgeReadContext(s.metadataBackend, ctx).(*GitHubForge)
	cp.Client = mirrorResponseClient(cp.Client)
	cp.Observer.Sink = nil // the fence admits the exact document only; see readMetadata
	out := MirrorReadResult{Kind: MirrorIssues, Instance: s.repository.Host,
		UpdateCoverage: adapters.UpdateCoverage{Provider: "github", Repository: repo.Slug(), Since: attempt.since}}
	budget := min(attempt.grant.MaxHTTPAttempts, int64(ghupdates.MaxPages))
	for range mirrorIssueWalks {
		rows, newest, settled, err := s.settledOpenIssues(cp, attempt, repo, budget, &out.PageCount)
		if err != nil {
			if attempt.paused() {
				err = errMirrorPaused
			}
			return MirrorReadResult{}, err
		}
		if settled {
			out.Issues, out.ObservedUpTo = rows, newest
			return out, nil
		}
		if int64(out.PageCount) >= budget {
			out.MarkIncomplete(adapters.UpdatePageLimit)
			return out, nil
		}
	}
	out.MarkIncomplete(mirrorIssuesMoved)
	return out, nil
}

func (s *mirrorIngestSource) settledOpenIssues(cp *GitHubForge, attempt *mirrorAttemptState, repo ForgeRepo, budget int64, pages *int) ([]adapters.IssueUpdate, time.Time, bool, error) {
	full := attempt.since.IsZero()
	walk, err := walkOpenIssues(cp, attempt, repo, attempt.since, budget, pages)
	if err != nil || !walk.whole || walk.pages == 1 { // one page is one moment
		return walk.rows, walk.first, walk.whole, err
	}
	// Stamps are whole seconds, so a change can carry the newest stamp from before the
	// walk. Not if that is an hour old, whatever this clock's small error; leaving it out
	// then keeps a past bulk edit from costing a second walk.
	since := walk.first
	if s.now().Sub(since) > time.Hour {
		since = since.Add(time.Second)
	}
	changed, err := walkOpenIssues(cp, attempt, repo, since, budget, pages)
	if err != nil || !changed.whole {
		return nil, time.Time{}, false, err
	}
	// A check of more than one page has the walk's own gap, and a stamp cannot close it for a
	// change in the newest stamp's second. Two checks with the same rows do: those rows all
	// held at the moment between the two.
	if changed.pages > 1 {
		again, err := walkOpenIssues(cp, attempt, repo, since, budget, pages)
		if err != nil || !again.whole || !reflect.DeepEqual(again.rows, changed.rows) {
			return nil, time.Time{}, false, err
		}
	}
	latest := map[int]adapters.IssueUpdate{}
	for _, row := range changed.rows {
		latest[row.Number] = row
	}
	rows := changed.rows
	for _, row := range walk.rows {
		if _, moved := latest[row.Number]; !moved {
			rows = append(rows, row)
		}
	}
	if full { // which lists open issues only
		rows = slices.DeleteFunc(rows, func(r adapters.IssueUpdate) bool { return r.State != "open" })
	}
	return rows, walk.first, len(rows) == len(walk.rows), nil
}

// paused reports, and clears, a hold on the source alone. The gate still checks every
// reservation for itself when the refresh closes, so an unreported request or unknown
// retry timing stays held whatever this says.
func (s *mirrorAttemptState) paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.receipt.Held != mirror.AttemptSourceHeld || s.pending != nil || s.receipt.Retry.Knowledge == mirror.RetryUnknown {
		return false
	}
	s.receipt.Held = ""
	return true
}

func refuseOpenIssues(why string) error { return Unverifiable("open-issue listing "+why, nil) }

// askOpenIssues makes one request and checks that its page is whole.
func askOpenIssues(cp *GitHubForge, attempt *mirrorAttemptState, repo ForgeRepo, req mirrorIssueRequest) (page metadataConnection[metadataIssue], newest time.Time, err error) {
	body, err := json.Marshal(req)
	if err != nil {
		return page, newest, err
	}
	attempt.mu.Lock()
	attempt.metadataBody = body
	attempt.mu.Unlock()
	var reply mirrorIssueReply
	if err := cp.doJSON(http.MethodPost, "/graphql", req, &reply); err != nil {
		return page, newest, err
	}
	r := reply.Data.Repository
	if len(reply.Errors) != 0 || r == nil || !strings.EqualFold(r.NameWithOwner, repo.Slug()) {
		return page, newest, refuseOpenIssues("response refused")
	}
	page = r.Issues
	if page.Total == nil || *page.Total < 0 || page.Nodes == nil || len(page.Nodes) > 100 || page.Page.More == nil ||
		len(r.Newest.Nodes) > 1 || (len(r.Newest.Nodes) == 0 && *page.Total > 0) {
		return page, newest, refuseOpenIssues("page was not whole")
	}
	if len(r.Newest.Nodes) == 1 {
		newest = r.Newest.Nodes[0].UpdatedAt
	}
	return page, newest, nil
}

// openIssueWalk is the rows of one listing. whole means that they add up. first is the
// repository's newest update as the first page gave it.
type openIssueWalk struct {
	rows  []adapters.IssueUpdate
	first time.Time
	pages int
	whole bool
}

// walkOpenIssues lists open issues, or with a bound the issues in either state updated at
// or after it.
func walkOpenIssues(cp *GitHubForge, attempt *mirrorAttemptState, repo ForgeRepo, bound time.Time, budget int64, pages *int) (w openIssueWalk, err error) {
	req := mirrorIssueRequest{Query: mirrorIssueQuery}
	req.Variables.Owner, req.Variables.Name, req.Variables.States = repo.Owner, repo.Name, []string{"OPEN"}
	if !bound.IsZero() {
		since := bound.UTC().Format(time.RFC3339Nano)
		req.Variables.States, req.Variables.Since = []string{"OPEN", "CLOSED"}, &since
	}
	seen, cursors := map[int]bool{}, map[string]bool{}
	var created time.Time
	total := -1
	for int64(*pages) < budget {
		page, newest, err := askOpenIssues(cp, attempt, repo, req)
		if err != nil {
			return openIssueWalk{}, err
		}
		*pages++
		w.pages++
		if total < 0 {
			total, w.first = *page.Total, newest
		}
		if total != *page.Total {
			return openIssueWalk{}, nil
		}
		for _, node := range page.Nodes {
			row, valid := node.observation(repo.Slug())
			if !valid || (bound.IsZero() && row.State != "open") {
				return openIssueWalk{}, refuseOpenIssues("contains an invalid issue")
			}
			if seen[row.Number] || row.CreatedAt.Before(created) {
				return openIssueWalk{}, nil
			}
			created, seen[row.Number] = row.CreatedAt, true
			w.rows = append(w.rows, row)
		}
		if !*page.Page.More {
			w.whole = len(w.rows) == total
			return w, nil
		}
		next := page.Page.Next
		if len(page.Nodes) == 0 || next == nil || *next == "" || len(*next) > 4096 || cursors[*next] {
			return openIssueWalk{}, refuseOpenIssues("pagination refused")
		}
		cursors[*next] = true
		req.Variables.After = next
	}
	return openIssueWalk{}, nil
}
