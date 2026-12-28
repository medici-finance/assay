package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Discussion is deliberately separate from the poller's bounded answer-marker
// scan. One page is fetched only when somebody reads an individual issue.
type Discussion struct {
	Total int `json:"totalCount"`
	Page  struct {
		Earlier bool   `json:"hasPreviousPage"`
		Cursor  string `json:"startCursor"`
	} `json:"pageInfo"`
	Comments []DiscussionComment `json:"nodes"`
}
type DiscussionComment struct {
	URL    string `json:"url"`
	Author *struct {
		Login string `json:"login"`
		Kind  string `json:"__typename"`
	} `json:"author"`
	Body      string     `json:"body"`
	Created   time.Time  `json:"createdAt"`
	Edited    *time.Time `json:"lastEditedAt"`
	Minimized bool       `json:"isMinimized"`
}
type DiscussionReader interface {
	ReadDiscussion(context.Context, Repo, int, string) (Discussion, error)
}

var errDiscussion = errors.New("discussion unavailable")

func (r *ReloadingRouter) ReadDiscussion(ctx context.Context, repo Repo, n int, before string) (Discussion, error) {
	routing, _ := r.snapshot()
	reader, ok := routing.byOwner[repo.Owner].(DiscussionReader)
	if !ok {
		return Discussion{}, errDiscussion
	}
	return reader.ReadDiscussion(ctx, repo, n, before)
}

func (c *Client) ReadDiscussion(ctx context.Context, repo Repo, n int, before string) (Discussion, error) {
	if n < 1 || len(before) > 1024 || repo.Owner == "" || repo.Name == "" {
		return Discussion{}, errDiscussion
	}
	// Use JSON string literals for the GraphQL string arguments, including
	// the opaque pagination cursor. No external URL is followed.
	literal := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	cursor := "null"
	if before != "" {
		cursor = literal(before)
	}
	q := fmt.Sprintf(`query { repository(owner:%s,name:%s) { issue(number:%d) {
        comments(last:25,before:%s) { totalCount pageInfo { hasPreviousPage startCursor }
        nodes { url author { login __typename } body createdAt lastEditedAt isMinimized } }
    } } }`, literal(repo.Owner), literal(repo.Name), n, cursor)
	raw, err := c.graphQL(ctx, q)
	if err != nil {
		return Discussion{}, errDiscussion
	}
	var env struct {
		Errors []json.RawMessage
		Data   struct {
			Repository struct {
				Issue struct{ Comments *Discussion }
			}
		}
	}
	if json.Unmarshal(raw, &env) != nil || len(env.Errors) > 0 {
		return Discussion{}, errDiscussion
	}
	d := env.Data.Repository.Issue.Comments
	if d == nil || d.Comments == nil || d.Total < len(d.Comments) || (d.Total > 0 && len(d.Comments) == 0) ||
		(d.Page.Earlier && (d.Page.Cursor == "" || d.Page.Cursor == before)) {
		return Discussion{}, errDiscussion
	}
	for i, c := range d.Comments {
		if c.Created.IsZero() || c.URL == "" {
			return Discussion{}, errDiscussion
		}
		if c.Minimized {
			d.Comments[i].Body = ""
		}
	}
	return *d, nil
}
