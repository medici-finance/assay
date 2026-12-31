package deskkit

import (
	"context"
	"encoding/json"
	"net/http"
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

// readOpenIssues proves a walk complete by accounting for the population the forge
// reports: the total stays the same on every page, no issue repeats, creation order
// holds and the rows add up to the total. An issue opened, closed or deleted during the
// walk breaks that, so the walk starts over, at most mirrorIssueWalks times and within
// the refresh's own request budget. A walk that never settles is incomplete.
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
		rows, newest, settled, err := s.walkOpenIssues(cp, attempt, repo, budget, &out.PageCount)
		if err != nil {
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

func (s *mirrorIngestSource) walkOpenIssues(cp *GitHubForge, attempt *mirrorAttemptState, repo ForgeRepo, budget int64, pages *int) (rows []adapters.IssueUpdate, newest time.Time, settled bool, err error) {
	req := mirrorIssueRequest{Query: mirrorIssueQuery}
	req.Variables.Owner, req.Variables.Name, req.Variables.States = repo.Owner, repo.Name, []string{"OPEN"}
	if !attempt.since.IsZero() {
		since := attempt.since.UTC().Format(time.RFC3339Nano)
		req.Variables.States, req.Variables.Since = []string{"OPEN", "CLOSED"}, &since
	}
	refuse := func(why string) ([]adapters.IssueUpdate, time.Time, bool, error) {
		return nil, time.Time{}, false, Unverifiable("open-issue listing "+why, nil)
	}
	seen, cursors := map[int]bool{}, map[string]bool{}
	var last time.Time
	total := -1
	for int64(*pages) < budget {
		body, err := json.Marshal(req)
		if err != nil {
			return nil, time.Time{}, false, err
		}
		attempt.mu.Lock()
		attempt.metadataBody = body
		attempt.mu.Unlock()
		var reply mirrorIssueReply
		if err := cp.doJSON(http.MethodPost, "/graphql", req, &reply); err != nil {
			return nil, time.Time{}, false, err
		}
		*pages++
		r := reply.Data.Repository
		if len(reply.Errors) != 0 || r == nil || !strings.EqualFold(r.NameWithOwner, repo.Slug()) {
			return refuse("response refused")
		}
		page := r.Issues
		if page.Total == nil || *page.Total < 0 || page.Nodes == nil || len(page.Nodes) > 100 || page.Page.More == nil ||
			len(r.Newest.Nodes) > 1 || (len(r.Newest.Nodes) == 0 && *page.Total > 0) {
			return refuse("page was not whole")
		}
		if total < 0 {
			total = *page.Total
			if len(r.Newest.Nodes) == 1 {
				newest = r.Newest.Nodes[0].UpdatedAt
			}
		}
		if total != *page.Total {
			return nil, time.Time{}, false, nil
		}
		for _, node := range page.Nodes {
			row, valid := node.observation(repo.Slug())
			if !valid || (attempt.since.IsZero() && row.State != "open") {
				return refuse("contains an invalid issue")
			}
			if seen[row.Number] || row.CreatedAt.Before(last) {
				return nil, time.Time{}, false, nil
			}
			last, seen[row.Number] = row.CreatedAt, true
			rows = append(rows, row)
		}
		if !*page.Page.More {
			return rows, newest, len(seen) == total, nil
		}
		next := page.Page.Next
		if len(page.Nodes) == 0 || next == nil || *next == "" || len(*next) > 4096 || cursors[*next] {
			return refuse("pagination refused")
		}
		cursors[*next] = true
		req.Variables.After = next
	}
	return nil, time.Time{}, false, nil
}
