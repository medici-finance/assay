package forge

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	FilingKeyPrefix      = "filing-key"
	DecisionGatePrefix   = "decision-gate"
	DecisionLegacyPrefix = "needs-decision"
)

var (
	// FilingKey is the form of a key that marks a filed issue.
	FilingKey = regexp.MustCompile(`^fk1/[0-9a-f]{16}$`)

	errSearchCap        = errors.New("decision-marker search result limit reached")
	errSearchIncomplete = errors.New("decision-marker search response or pagination incomplete")
)

// DecisionSearchUnknown says why a decision search gave no answer.
func DecisionSearchUnknown(repo Repo, id string, err error) string {
	cause := "transport or response unavailable"
	switch {
	case errors.Is(err, errSearchCap):
		cause = "decision-marker result limit reached"
	case errors.Is(err, errSearchIncomplete):
		cause = "decision-marker response or pagination incomplete"
	case kit.ExitCodeOf(err) == kit.ExitRefused:
		cause = "decision query refused locally"
	case TokenMissing(err):
		cause = "minted provider token unavailable"
	case RateLimited(err):
		cause = "provider rate limit"
	case statusOf(err) == http.StatusUnauthorized || Forbidden(err):
		cause = "provider authentication or authorization failed"
	}
	return fmt.Sprintf("the search for %s's decision issue on %s could not run (%s)", id, repo.Slug(), cause)
}

type markerSearch struct {
	text, what              string
	openOnly, rich, changes bool
}

func oneToken(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' || r == '\\' })
}

// marker turns a search for a marker into its exact text; nil means free text.
func (in SearchIssuesInput) marker() (*markerSearch, error) {
	free := strings.TrimSpace(in.Query) != ""
	extra := in.DecisionGateBrief != "" || in.DecisionGateLegacy
	switch {
	case in.FilingKey != "":
		if !FilingKey.MatchString(in.FilingKey) {
			return nil, kit.Refused("filing-key lookup needs a well-formed key")
		}
		if free || in.DecisionGateMarkers || extra {
			return nil, kit.Refused("filing-key lookup does not combine with free text or decision-marker discovery")
		}
		return &markerSearch{text: FilingKeyPrefix + ": " + in.FilingKey, what: "filing-key", openOnly: true, rich: true}, nil
	case !in.DecisionGateMarkers:
		if extra {
			return nil, kit.Refused("decision-marker brief or legacy key requires marker discovery mode")
		}
		return nil, nil
	case free:
		return nil, kit.Refused("decision-marker discovery does not accept free-text qualifiers")
	case !oneToken(in.DecisionGateBrief):
		return nil, kit.Refused("decision-marker brief must be one opaque marker token")
	}
	m := &markerSearch{text: DecisionGatePrefix, what: "decision-marker"}
	if in.DecisionGateLegacy {
		m.text = DecisionLegacyPrefix
	}
	if in.DecisionGateBrief != "" {
		m.text += ": " + in.DecisionGateBrief
	}
	return m, nil
}

func (m markerSearch) incomplete(why string) error {
	return because(errSearchIncomplete, "%s search %s", m.what, why)
}

func (g *GitHub) searchMarkers(repo Repo, m markerSearch) (out []IssueSearchResult, err error) {
	scope := "is:issue"
	if m.changes {
		scope = "is:pr"
	}
	if m.openOnly {
		scope += " is:open"
	}
	q := url.QueryEscape(fmt.Sprintf("repo:%s %s %q in:body", repo.Slug(), scope, m.text))
	seen := map[int]bool{}
	for page := 1; page <= 10; page++ {
		var w struct {
			Total      *int  `json:"total_count"`
			Incomplete *bool `json:"incomplete_results"`
			Items      []struct {
				ghIssueWire
				Body        *string
				PullRequest *struct {
					MergedAt string `json:"merged_at"`
				} `json:"pull_request"`
			}
		}
		h, err := g.send("GET", fmt.Sprintf("/search/issues?q=%s&per_page=100&page=%d&sort=created&order=asc", q, page), nil, &w)
		if err != nil {
			return nil, err
		}
		if w.Total != nil && *w.Total > 1000 {
			return nil, because(errSearchCap, "%s search exceeds 1000 results", m.what)
		}
		if w.Total == nil || w.Incomplete == nil || w.Items == nil || *w.Total < 0 || *w.Incomplete {
			return nil, m.incomplete("is incomplete")
		}
		for _, it := range w.Items {
			if it.Number <= 0 || it.Body == nil || seen[it.Number] || (it.PullRequest != nil) != m.changes {
				return nil, m.incomplete("has invalid or repeated issues")
			}
			seen[it.Number] = true
			hit := IssueSearchResult{Number: it.Number, Body: *it.Body}
			if m.changes {
				if hit.State = it.State; strings.EqualFold(strings.TrimSpace(it.State), "open") || strings.EqualFold(strings.TrimSpace(it.State), "closed") {
					hit.State = strings.ToUpper(strings.TrimSpace(it.State))
				}
				if hit.State == "CLOSED" && it.PullRequest.MergedAt != "" {
					hit.State = "MERGED"
				}
			}
			if m.rich {
				hit.Title, hit.State, hit.URL, hit.Author, hit.AuthorID = it.Title, it.State, it.HTMLURL, it.User.Login, it.User.ID
				for _, l := range it.Labels {
					hit.Labels = append(hit.Labels, l.Name)
				}
			}
			out = append(out, hit)
		}
		if len(out) == *w.Total && !hasNext(h) {
			return out, nil
		}
		if len(out) > *w.Total || len(w.Items) == 0 {
			return nil, m.incomplete("changed or ended before its total")
		}
	}
	return nil, m.incomplete("exceeded its page bound")
}

func (g *GitLab) searchMarkers(repo Repo, m markerSearch) (out []IssueSearchResult, err error) {
	state := "all"
	if m.openOnly {
		state = "opened"
	}
	seen := map[int64]bool{}
	for page := int64(1); page <= glPagesMax; page++ {
		items, resp, err := g.api().Issues.ListProjectIssues(repo.Slug(), &gitlab.ListProjectIssuesOptions{
			Search: &m.text, In: gitlab.Ptr("description"), Scope: gitlab.Ptr("all"), State: &state,
			OrderBy: gitlab.Ptr("created_at"), Sort: gitlab.Ptr("asc"), ListOptions: gitlab.ListOptions{PerPage: perPage, Page: page}})
		if err != nil {
			return nil, g.fail("GET", glPath(repo, "/issues"), err)
		}
		if items == nil {
			return nil, m.incomplete("has no issue page")
		}
		for _, it := range items {
			if it == nil || it.IID <= 0 || seen[it.IID] {
				return nil, m.incomplete("has invalid or repeated issues")
			}
			seen[it.IID] = true
			hit := IssueSearchResult{Number: int(it.IID), Body: it.Description}
			if m.rich {
				hit.Title, hit.State, hit.URL, hit.Labels = it.Title, glState(it.State), it.WebURL, glLabels(it.Labels)
				if it.Author != nil {
					hit.Author, hit.AuthorID = it.Author.Username, it.Author.ID
				}
			}
			out = append(out, hit)
		}
		if resp.NextPage == 0 {
			return out, nil
		}
		if resp.NextPage != page+1 || len(items) == 0 {
			return nil, m.incomplete("has discontinuous pagination")
		}
	}
	return nil, because(errSearchCap, "%s search exceeded its page bound", m.what)
}
