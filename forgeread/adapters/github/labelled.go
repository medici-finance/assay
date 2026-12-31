package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/forgeread"
)

// OpenIssuePage is one page of a repository's open issues.
type OpenIssuePage struct {
	Issues []forgeread.Issue
	More   bool // the page came back full, or the provider names a next one
	// Unfiltered says that a row does not carry the label that was asked for: the provider did
	// not apply the filter, and the page is one of the whole listing.
	Unfiltered bool
}

// OpenIssuesPage reads page number page (from 1) of the open issues, of those that carry label
// when it is not empty. Pull requests, which the same route serves, are dropped. The provider
// reads a comma in label as a list of labels that must all be there.
func (a *Adapter) OpenIssuesPage(ctx context.Context, repo, label string, page int) (OpenIssuePage, error) {
	q := url.Values{}
	q.Set("state", "open")
	q.Set("per_page", strconv.Itoa(PerPage))
	q.Set("page", strconv.Itoa(page))
	if label != "" {
		q.Set("labels", label)
	}
	pg, err := a.access.GetPage(ctx, repo, "issues", q)
	if err != nil {
		return OpenIssuePage{}, err
	}
	var chunk []wireIssue
	if err := json.Unmarshal(pg.Body, &chunk); err != nil {
		return OpenIssuePage{}, fmt.Errorf("could-not-check: cannot parse the open-issue page %d of %s: %w", page, repo, err)
	}
	out := OpenIssuePage{Issues: []forgeread.Issue{}, More: len(chunk) >= PerPage || pg.More}
	for _, is := range chunk {
		labels := make([]string, 0, len(is.Labels))
		carries := label == ""
		for _, l := range is.Labels {
			labels = append(labels, l.Name)
			carries = carries || strings.EqualFold(strings.TrimSpace(l.Name), label)
		}
		out.Unfiltered = out.Unfiltered || !carries
		if is.PullRequest != nil || (a.skip != nil && a.skip(is.Title, is.User.Login)) {
			continue
		}
		out.Issues = append(out.Issues, forgeread.Issue{
			Number: is.Number, Title: is.Title, State: "open",
			AuthorLogin: is.User.Login, AuthorID: is.User.ID,
			Labels: labels, CreatedAt: is.CreatedAt, UpdatedAt: is.UpdatedAt, URL: is.HTMLURL,
		})
	}
	return out, nil
}
