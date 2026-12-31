package deskkit

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/medici-finance/assay/forgeread"
)

// openissueslabelled.go — the open issues that carry one of a few labels.
//
// ListOpenIssues reads every open issue and change of a repository, a hundred to a page and one
// page after the other. A caller that wants the few that carry a label pays for all of them. This
// read asks GitHub for the issues that carry any of the labels, in one list: an issue whose label
// is changed from one of them to another meanwhile stays in it.

type labelledIssueLister interface {
	openIssuesLabelled(ForgeRepo, []string) ([]IssueSummary, error)
}

// OpenIssuesLabelled is what ListOpenIssues gives, without the issues that carry none of labels
// (names compare without case and surrounding space). It looks only through our own wrappers, as
// CanBatchItems does; any other forge reads ListOpenIssues, and so does GitHub when the shorter
// list is not proven whole. An error is about the whole listing. A repository whose label names go on
// past the page ceiling is an error too: it is not known which labels to ask for.
//
// Author is left empty for an account that is gone, for which ListOpenIssues names a stand-in.
func OpenIssuesLabelled(f Forge, repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	if CanBatchItems(f) {
		return f.(labelledIssueLister).openIssuesLabelled(repo, labels)
	}
	return plainIssuesLabelled(f, repo, labels)
}

func (o *outboundForge) openIssuesLabelled(repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	return OpenIssuesLabelled(o.Forge, repo, labels)
}

func (r *readOnlyForge) openIssuesLabelled(repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	return OpenIssuesLabelled(r.inner, repo, labels)
}

func plainIssuesLabelled(f Forge, repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	all, err := f.ListOpenIssues(repo)
	if err != nil {
		return nil, err
	}
	return issuesLabelled(all, labels), nil
}

func sameLabel(x, y string) bool {
	return strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(y))
}

func issuesLabelled(all []IssueSummary, labels []string) []IssueSummary {
	out := []IssueSummary{}
	for _, is := range all {
		if slices.ContainsFunc(is.Labels, func(have string) bool {
			return slices.ContainsFunc(labels, func(want string) bool { return sameLabel(have, want) })
		}) {
			out = append(out, is)
		}
	}
	return out
}

const (
	labelledSlots = 8 // the most spellings of labels that one query asks for
	labelledWalks = 3 // how often a list that changed while it was read is read again before the plain one
)

// labelledIssuesQuery is one fixed text with a slot for the count of every label. names are the
// labels of the repository, asked for with the first page.
var labelledIssuesQuery = func() string {
	var vars, counts strings.Builder
	for i := range labelledSlots {
		fmt.Fprintf(&vars, ",$l%d:String!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&counts, "c%d:issues(states:OPEN,labels:[$l%d])@include(if:$use%d){totalCount} ", i, i, i)
	}
	return `query($owner:String!,$name:String!,$labels:[String!],$after:String,$names:String,$opening:Boolean!` + vars.String() +
		`){repository(owner:$owner,name:$name){names:labels(first:100,after:$names)@include(if:$opening){pageInfo{hasNextPage endCursor} nodes{name}} ` + counts.String() +
		`issues(states:OPEN,labels:$labels,first:100,after:$after,orderBy:{field:CREATED_AT,direction:DESC}){totalCount pageInfo{hasNextPage endCursor} nodes{number title url createdAt updatedAt labels(first:100){` + itemPage + ` nodes{name}} author{` + itemActor + `}}}}}`
}()

type gqlCursorPage struct {
	HasNextPage *bool
	EndCursor   string
}

// labelledPage is one answer to labelledIssuesQuery.
type labelledPage struct {
	total    int
	counts   []int // by label, on the opening page
	issues   []IssueSummary
	next     string
	names    []string
	nameNext string
}

func (g *GitHubForge) openIssuesLabelled(repo ForgeRepo, labels []string) ([]IssueSummary, error) {
	if g.onlyRepo == "" || strings.EqualFold(g.onlyRepo, repo.Slug()) {
		for range labelledWalks {
			out, whole, again, err := g.walkLabelled(repo, labels)
			if err != nil {
				return nil, err
			}
			if whole {
				return issuesLabelled(out, labels), nil
			}
			if !again {
				break
			}
		}
	}
	return plainIssuesLabelled(g, repo, labels)
}

// walkLabelled reads the list once. whole is false when the answers do not prove that the list
// holds every issue that carries one of labels; again says that another walk may. err ends the read.
//
// The proof does not rest on how the forge reads the filter with several labels: every spelling
// that the repository has of a label is asked for by name, the forge counts the issues of each one
// by itself, and the list is whole only when as many of its issues carry that label. The
// first check is the cheap one, before the rest of the pages: a list of the issues that carry any of
// the labels is no shorter than that of one label and no longer than all of them together.
func (g *GitHubForge) walkLabelled(repo ForgeRepo, labels []string) (out []IssueSummary, whole, again bool, err error) {
	asked := slices.Clone(labels)
	known := map[string]bool{} // the labels of the repository
	var page labelledPage
	for names, pages := "", 1; ; pages++ {
		before := len(asked)
		var ok bool
		if page, ok = g.labelledPage(repo, asked, "", names, true); !ok {
			return nil, false, false, nil
		}
		for _, have := range page.names {
			known[have] = true
			if !slices.Contains(asked, have) && slices.ContainsFunc(labels, func(want string) bool { return sameLabel(have, want) }) {
				asked = append(asked, have)
			}
		}
		if page.nameNext == "" && len(asked) == before {
			break
		}
		if pages == forgeMaxIssuePages {
			de := Unverifiable(fmt.Sprintf("could-not-check: %s still reports more label names after %d pages of 100, "+
				"so which of its open issues carry a label is not known", repo.Slug(), pages), nil)
			de.ReadClass = string(forgeread.ClassTruncated)
			return nil, false, false, de
		}
		names = cmp.Or(page.nameNext, names)
	}
	most, sum := 0, 0
	for _, n := range page.counts {
		most, sum = max(most, n), sum+n
	}
	if page.total < most || page.total > sum {
		return nil, false, false, nil
	}
	counts, seen, carry := page.counts, map[int]bool{}, make([]int, len(asked))
	for total, pages := page.total, 1; ; pages++ {
		for _, is := range page.issues {
			if !seen[is.Number] {
				seen[is.Number] = true
				out = append(out, is)
				for i, l := range asked {
					// A name that the repository does not have can only be another spelling of one that it has.
					if slices.ContainsFunc(is.Labels, func(have string) bool { return have == l || !known[l] && sameLabel(have, l) }) {
						carry[i]++
					}
				}
			}
		}
		if page.next == "" {
			// Whatever opened or closed meanwhile: with as many as there were at first, none was passed over.
			if len(out) < total {
				return nil, false, true, nil
			}
			for i, n := range counts {
				if carry[i] < n {
					return nil, false, pages > 1, nil // a label that was taken off between two pages is right in the next walk
				}
			}
			break
		}
		if pages == forgeMaxIssuePages {
			return nil, false, false, nil
		}
		var ok bool
		if page, ok = g.labelledPage(repo, asked, page.next, "", false); !ok {
			return nil, false, false, nil
		}
	}
	out = slices.DeleteFunc(out, func(is IssueSummary) bool { return sharedIssueSkip(is.Title, is.Author.Login) })
	// Issues of the same second stand as in the whole listing: the later number first.
	slices.SortStableFunc(out, func(x, y IssueSummary) int {
		return cmp.Or(cmp.Compare(y.CreatedAt, x.CreatedAt), cmp.Compare(y.Number, x.Number))
	})
	return out, true, false, nil
}

// labelledPage sends one query. ok is false when any part of the answer is missing or in doubt.
func (g *GitHubForge) labelledPage(repo ForgeRepo, asked []string, after, names string, opening bool) (page labelledPage, ok bool) {
	if len(asked) == 0 || len(asked) > labelledSlots {
		return page, false
	}
	cursor := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "labels": asked, "after": cursor(after), "names": cursor(names), "opening": opening}
	for i := range labelledSlots {
		l, use := "", opening && i < len(asked)
		if use {
			l = asked[i]
		}
		vars[fmt.Sprintf("l%d", i)], vars[fmt.Sprintf("use%d", i)] = l, use
	}
	type list struct {
		TotalCount *int
		PageInfo   gqlCursorPage
		Nodes      []*struct {
			Name, Title, URL, CreatedAt, UpdatedAt string
			Number                                 int
			Author                                 *gqlActor
			Labels                                 *struct {
				PageInfo gqlCursorPage
				Nodes    []*struct{ Name string }
			}
		}
	}
	var wire struct {
		Data   struct{ Repository map[string]*list }
		Errors []any
	}
	if g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": labelledIssuesQuery, "variables": vars}, &wire) != nil || len(wire.Errors) > 0 {
		return page, false
	}
	next := func(l *list) (string, bool) {
		switch {
		case l == nil || l.PageInfo.HasNextPage == nil || l.Nodes == nil || slices.Contains(l.Nodes, nil):
			return "", false
		case !*l.PageInfo.HasNextPage:
			return "", true
		}
		return l.PageInfo.EndCursor, l.PageInfo.EndCursor != ""
	}
	got := wire.Data.Repository["issues"]
	if page.next, ok = next(got); !ok || got.TotalCount == nil {
		return page, false
	}
	page.total = *got.TotalCount
	for _, n := range got.Nodes {
		if n.Number <= 0 || n.Labels == nil || n.Labels.Nodes == nil || n.Labels.PageInfo.HasNextPage == nil || *n.Labels.PageInfo.HasNextPage || slices.Contains(n.Labels.Nodes, nil) {
			return page, false
		}
		is := IssueSummary{Number: n.Number, Title: n.Title, URL: n.URL, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt, Labels: []string{}}
		if n.Author != nil {
			is.Author = Account{Login: n.Author.renderedLogin(), ID: n.Author.DatabaseID}
		}
		for _, l := range n.Labels.Nodes {
			is.Labels = append(is.Labels, l.Name)
		}
		page.issues = append(page.issues, is)
	}
	if !opening {
		return page, true
	}
	for i := range asked {
		c := wire.Data.Repository[fmt.Sprintf("c%d", i)]
		if c == nil || c.TotalCount == nil {
			return page, false
		}
		page.counts = append(page.counts, *c.TotalCount)
	}
	labels := wire.Data.Repository["names"]
	if page.nameNext, ok = next(labels); !ok {
		return page, false
	}
	for _, n := range labels.Nodes {
		page.names = append(page.names, n.Name)
	}
	return page, true
}
