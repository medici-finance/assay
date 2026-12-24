package forge

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const maxEventPages = 20

const trustNodes = `(first:100){pageInfo{hasNextPage} nodes{createdAt lastEditedAt author{login __typename ...on User{databaseId} ...on Bot{databaseId}}}}`

const itemHead = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){`

const (
	issueTrustFields = `lastEditedAt comments` + trustNodes
	issueTrustQuery  = itemHead + `issue(number:$number){` + issueTrustFields + `}}}`
)

const issueEventsQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){issue(number:$number)` +
	`{comments(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{createdAt author{` + actorFields + `}}}}}}`

const pullTrustQuery = itemHead + `pullRequest(number:$number){lastEditedAt comments` + trustNodes +
	` reviews(first:100){pageInfo{hasNextPage} nodes{submittedAt lastEditedAt author{` + actorFields + `}}}` +
	` reviewThreads(first:100){pageInfo{hasNextPage} nodes{comments` + trustNodes + `}}}}}`

type writing struct {
	CreatedAt, SubmittedAt, LastEditedAt string
	Author                               *actor
}

// trustItem is an issue or a change with everything written on it.
type trustItem struct {
	LastEditedAt      edit
	Comments, Reviews conn[writing]
	ReviewThreads     conn[struct{ Comments conn[writing] }]
}

// edit is known when the forge says when, or that there was none.
type edit struct {
	known bool
	at    string
}

func (e *edit) UnmarshalJSON(raw []byte) error {
	err := json.Unmarshal(raw, &e.at)
	e.known = string(raw) == "null" || e.at != ""
	return err
}

func (it trustItem) payload() (*TrustPayload, error) {
	p := &TrustPayload{Complete: !it.Reviews.PageInfo.HasNextPage && !it.ReviewThreads.PageInfo.HasNextPage,
		BodyHistoryKnown: it.LastEditedAt.known}
	var err error
	if p.BodyEdited, err = parseTime(it.LastEditedAt.at); err != nil {
		return nil, fmt.Errorf("bad lastEditedAt: %w", err)
	}
	lists := []conn[writing]{it.Comments, it.Reviews}
	for _, th := range it.ReviewThreads.Nodes {
		lists = append(lists, th.Comments)
	}
	for _, l := range lists {
		p.Complete = p.Complete && !l.PageInfo.HasNextPage
		for _, n := range l.Nodes {
			created := cmp.Or(n.CreatedAt, n.SubmittedAt)
			if created == "" {
				continue
			}
			who := n.Author.account()
			e := ContentEvent{Author: who.Login, AuthorID: who.ID, ForgeBot: slices.Contains([]string{"bot", "gitlabbot"}, strings.ToLower(strings.TrimSpace(who.Type)))}
			if e.CreatedAt, err = parseTime(created); err != nil {
				return nil, fmt.Errorf("bad event createdAt: %w", err)
			}
			if e.EditedAt, err = parseTime(n.LastEditedAt); err != nil {
				return nil, fmt.Errorf("bad event lastEditedAt: %w", err)
			}
			p.Events = append(p.Events, e)
		}
	}
	return p, nil
}

func (g *GitHub) trust(repo Repo, number int, query string) (*TrustPayload, error) {
	type gqlEnvelope struct {
		Data struct {
			Repository struct{ Issue, PullRequest *trustItem }
		}
		Errors gqlErrors
	}
	var out gqlEnvelope
	if err := g.graphql(query, repoVars(repo, "number", number), &out); err != nil {
		return nil, err
	}
	p, err := (*TrustPayload)(nil), error(nil)
	switch it := cmp.Or(out.Data.Repository.Issue, out.Data.Repository.PullRequest); {
	case len(out.Errors) > 0:
		err = fmt.Errorf("trust query returned GraphQL errors: %s", out.Errors.text())
	case it == nil:
		err = errors.New("trust query returned no item (wrong number, or no access)")
	default:
		p, err = it.payload()
	}
	if err != nil {
		return nil, because(err, "cannot read trust events for %s#%d", repo.Slug(), number)
	}
	return p, nil
}

func (g *GitHub) PRTrustEvents(repo Repo, number int) (*TrustPayload, error) {
	return g.trust(repo, number, pullTrustQuery)
}

func (g *GitHub) IssueTrustEvents(repo Repo, number int) (*TrustPayload, error) {
	return g.trust(repo, number, issueTrustQuery)
}

func (g *GitHub) IssueContentEvents(repo Repo, number int) (*TrustPayload, error) {
	out, after := &TrustPayload{}, ""
	for range maxEventPages {
		v := repoVars(repo, "number", number)
		if after != "" {
			v["after"] = after
		}
		r, err := ask[struct {
			Issue *struct{ Comments conn[writing] }
		}](g, "issue-events", issueEventsQuery, v)
		if err != nil {
			return nil, err
		}
		if r.Issue == nil {
			return nil, unknown("could-not-check: %s carries no issue at number %d, so its comment thread could not be read", repo.Slug(), number)
		}
		events, err := contentEvents(r.Issue.Comments.Nodes, repo, number)
		if err != nil {
			return nil, err
		}
		out.Events = append(out.Events, events...)
		if out.Complete = !r.Issue.Comments.PageInfo.HasNextPage; out.Complete {
			break
		}
		if after = r.Issue.Comments.PageInfo.EndCursor; after == "" {
			break
		}
	}
	return out, nil
}

func contentEvents(nodes []writing, repo Repo, number int) (events []ContentEvent, err error) {
	for _, n := range nodes {
		if n.CreatedAt == "" {
			continue
		}
		at, err := parseTime(n.CreatedAt)
		if err != nil {
			return nil, because(err, "cannot read issue-event createdAt for %s#%d", repo.Slug(), number)
		}
		by := n.Author.account()
		events = append(events, ContentEvent{Author: by.Login, AuthorID: by.ID, CreatedAt: at})
	}
	return events, nil
}
