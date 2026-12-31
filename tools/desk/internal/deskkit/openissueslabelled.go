package deskkit

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/forgeread/adapters"
	ghissues "github.com/medici-finance/assay/forgeread/adapters/github"
)

// openissueslabelled.go — the open issues that carry one of a few labels.
//
// ListOpenIssues reads every open issue and change of a repository, a hundred to a page and one
// page after the other. A caller that wants the few that carry a label pays for all of them. This
// read asks the forge for each label instead, once the listing turns out to be long.

type labelledIssueLister interface {
	openIssuesLabelled(ForgeRepo, []string) ([]IssueSummary, error)
}

// plainListingPages is how many pages of the whole listing are read before the labels are asked
// for one by one: a repository with a short listing costs what it did.
const plainListingPages = 3

// OpenIssuesLabelled is what ListOpenIssues gives, without the issues that carry none of labels
// (names compare without case and surrounding space). It looks only through our own wrappers, as
// CanBatchItems does; any other forge reads ListOpenIssues. An error is about the whole listing.
//
// The labels of a long listing are read apart, so an issue whose label is changed from one to
// another meanwhile can be in none of the answers. A caller to whom an absence matters checks it.
func OpenIssuesLabelled(f Forge, repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	if CanBatchItems(f) {
		return f.(labelledIssueLister).openIssuesLabelled(repo, labels)
	}
	all, err := f.ListOpenIssues(repo)
	if err != nil {
		return nil, err
	}
	return issuesLabelled(all, labels), nil
}

func (o *outboundForge) openIssuesLabelled(repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	return OpenIssuesLabelled(o.Forge, repo, labels)
}

func (r *readOnlyForge) openIssuesLabelled(repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	return OpenIssuesLabelled(r.inner, repo, labels)
}

func issuesLabelled(all []IssueSummary, labels []string) []IssueSummary {
	out := []IssueSummary{}
	for _, is := range all {
		if slices.ContainsFunc(is.Labels, func(have string) bool {
			return slices.ContainsFunc(labels, func(want string) bool { return strings.EqualFold(strings.TrimSpace(have), want) })
		}) {
			out = append(out, is)
		}
	}
	return out
}

func (g *GitHubForge) openIssuesLabelled(repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	a := ghissues.New(g.sharedAccess(), sharedIssueSkip)
	var all []forgeread.Issue
	// walk reads the pages from first to last into all, and says whether the listing ended.
	walk := func(first, last int) (bool, error) {
		for page := first; page <= last; page++ {
			pg, err := a.OpenIssuesPage(context.Background(), repo.Slug(), "", page)
			if err != nil {
				return false, err
			}
			all = append(all, pg.Issues...)
			if !pg.More {
				return true, nil
			}
		}
		return false, nil
	}
	done, err := walk(1, plainListingPages)
	if err == nil && !done {
		// A comma would make the forge ask for several labels at once.
		if !slices.ContainsFunc(labels, func(l string) bool { return l == "" || strings.Contains(l, ",") }) {
			some, filtered, err := g.issuesByLabel(a, repo, labels)
			if err != nil || filtered {
				out, err := sharedIssuesToSummaries(some, err)
				if err != nil {
					return nil, err
				}
				return issuesLabelled(out, labels), nil
			}
		}
		if done, err = walk(plainListingPages+1, ghissues.MaxPages); err == nil && !done {
			err = &adapters.TruncatedError{Repo: repo.Slug(), Pages: ghissues.MaxPages, PageSize: ghissues.PerPage}
		}
	}
	out, err := sharedIssuesToSummaries(all, err)
	if err != nil {
		return nil, err
	}
	return issuesLabelled(out, labels), nil
}

// issuesByLabel walks the listing of every label at the same time. filtered is false when the
// forge answered with issues that do not carry the label: its answer is then of no use.
func (g *GitHubForge) issuesByLabel(a *ghissues.Adapter, repo ForgeRepo, labels []string) (out []forgeread.Issue, filtered bool, err error) {
	type listing struct {
		issues     []forgeread.Issue
		unfiltered bool
		err        error
	}
	got := make([]listing, len(labels))
	var wg sync.WaitGroup
	for i, label := range labels {
		wg.Go(func() {
			for page := 1; ; page++ {
				if page > ghissues.MaxPages {
					got[i].err = &adapters.TruncatedError{Repo: repo.Slug(), Pages: ghissues.MaxPages, PageSize: ghissues.PerPage}
					return
				}
				pg, err := a.OpenIssuesPage(context.Background(), repo.Slug(), label, page)
				got[i].issues = append(got[i].issues, pg.Issues...)
				got[i].unfiltered, got[i].err = pg.Unfiltered, err
				if err != nil || pg.Unfiltered || !pg.More {
					return
				}
			}
		})
	}
	wg.Wait()
	seen := map[int]bool{}
	for _, l := range got {
		if l.unfiltered {
			return nil, false, nil
		}
		err = cmp.Or(err, l.err)
		for _, is := range l.issues {
			if !seen[is.Number] {
				seen[is.Number] = true
				out = append(out, is)
			}
		}
	}
	if err != nil {
		return nil, true, err
	}
	// The order of the whole listing: newest first.
	slices.SortStableFunc(out, func(x, y forgeread.Issue) int {
		return cmp.Or(cmp.Compare(y.CreatedAt, x.CreatedAt), cmp.Compare(y.Number, x.Number))
	})
	return out, true, nil
}
