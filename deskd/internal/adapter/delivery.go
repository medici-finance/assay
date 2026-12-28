package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// A delivery scan only uses the installed read App and the same read transport
// as the inbox. Repository names come from the authenticated cell.
type DeliveryReader interface {
	Delivery(context.Context, Repo, []int) (DeliverySnapshot, error)
	BoardFiles(context.Context, Repo, string, []string) (map[string]string, error)
}
type DeliveryPR struct {
	Number                          int
	Title, Body, State, BaseRefName string
	IsDraft                         bool
}
type DecisionState struct {
	State     string
	UpdatedAt time.Time
}
type DeliverySnapshot struct {
	Head, Branch      string
	Pulls             []DeliveryPR
	Decisions         map[int]DecisionState
	Partial, NoBranch bool
	// Cut: OpenPRCeiling open pull requests were read, and there are more.
	Cut bool
}

// OpenPRCeiling is how many open pull requests of a repository one scan reads, the oldest first.
// It is the ceiling of the desk tools (deskkit.OpenChangesCeiling), which this module cannot import.
const OpenPRCeiling = 1000
const openPRPage = 100

var errDeliveryUnavailable = errors.New("delivery data unavailable")
var oidPattern = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
var boardPath = regexp.MustCompile(`^docs/streams/(?:graph-repos\.yaml|[A-Za-z0-9][A-Za-z0-9_-]*/(?:README\.md|brief-[0-9]+-[A-Za-z0-9_.-]+\.md))$`)

func (r *ReloadingRouter) deliveryClient(repo Repo) (DeliveryReader, error) {
	route, _ := r.snapshot()
	c, ok := route.byOwner[repo.Owner].(DeliveryReader)
	if !ok {
		return nil, errDeliveryUnavailable
	}
	return c, nil
}
func (r *ReloadingRouter) Delivery(ctx context.Context, repo Repo, n []int) (DeliverySnapshot, error) {
	c, err := r.deliveryClient(repo)
	if err != nil {
		return DeliverySnapshot{}, err
	}
	return c.Delivery(ctx, repo, n)
}
func (r *ReloadingRouter) BoardFiles(ctx context.Context, repo Repo, sha string, paths []string) (map[string]string, error) {
	c, err := r.deliveryClient(repo)
	if err != nil {
		return nil, err
	}
	return c.BoardFiles(ctx, repo, sha, paths)
}
func (c *Client) deliveryQuery(ctx context.Context, repo Repo, selection string) (map[string]json.RawMessage, error) {
	literal := func(s string) string { v, _ := json.Marshal(s); return string(v) }
	b, err := c.graphQL(ctx, fmt.Sprintf("query { repository(owner:%s,name:%s){ nameWithOwner %s } }", literal(repo.Owner), literal(repo.Name), selection))
	if err != nil {
		return nil, errDeliveryUnavailable
	}
	var env struct {
		Errors []json.RawMessage
		Data   struct{ Repository map[string]json.RawMessage }
	}
	if json.Unmarshal(b, &env) != nil || len(env.Errors) > 0 {
		return nil, errDeliveryUnavailable
	}
	data := env.Data.Repository
	var name string
	if json.Unmarshal(data["nameWithOwner"], &name) != nil || !strings.EqualFold(name, repo.String()) {
		return nil, errDeliveryUnavailable
	}
	return data, nil
}
func (c *Client) Delivery(ctx context.Context, repo Repo, numbers []int) (DeliverySnapshot, error) {
	d := DeliverySnapshot{Decisions: map[int]DecisionState{}}
	var q strings.Builder
	q.WriteString("defaultBranchRef { name target { oid } } ")
	if len(numbers) > 75 {
		numbers = numbers[:75]
		d.Partial = true
	}
	for _, n := range numbers {
		if n <= 0 {
			return d, errDeliveryUnavailable
		}
		fmt.Fprintf(&q, "i%d:issue(number:%d){state updatedAt} ", n, n)
	}
	cursor := "null"
	seen := map[int]bool{}
	for page := range OpenPRCeiling / openPRPage {
		fields := q.String() + fmt.Sprintf(`pullRequests(states: OPEN, first: %d, after: %s, orderBy: {field: CREATED_AT, direction: ASC}){
    pageInfo{hasNextPage endCursor} totalCount nodes{number title state body baseRefName isDraft}
  }`, openPRPage, cursor)
		data, err := c.deliveryQuery(ctx, repo, fields)
		if err != nil && page > 0 {
			d.Partial = true // the pages before it stand
			return d, nil
		}
		if err != nil {
			return d, err
		}
		if page == 0 {
			if string(data["defaultBranchRef"]) == "null" {
				// PR dependencies can be checked even without a stream board.
				d.NoBranch = true
				d.Partial = len(numbers) > 0
			} else {
				var ref struct {
					Name   string
					Target struct{ OID string }
				}
				if json.Unmarshal(data["defaultBranchRef"], &ref) != nil || !oidPattern.MatchString(ref.Target.OID) || ref.Name == "" {
					return d, errDeliveryUnavailable
				}
				d.Branch, d.Head = ref.Name, ref.Target.OID
			}
			for _, n := range numbers {
				var state DecisionState
				if json.Unmarshal(data[fmt.Sprintf("i%d", n)], &state) != nil || state.State == "" || state.UpdatedAt.IsZero() {
					d.Partial = true
					continue
				}
				d.Decisions[n] = state
			}
			q.Reset()
		}
		var pulls struct {
			TotalCount int
			Nodes      []DeliveryPR
			PageInfo   *struct {
				HasNextPage bool
				EndCursor   string
			}
		}
		if json.Unmarshal(data["pullRequests"], &pulls) != nil || pulls.PageInfo == nil || pulls.Nodes == nil {
			return d, errDeliveryUnavailable
		}
		for _, p := range pulls.Nodes {
			if p.Number <= 0 || seen[p.Number] || p.State != "OPEN" {
				d.Partial = true
				continue
			}
			seen[p.Number] = true
			d.Pulls = append(d.Pulls, p)
		}
		if !pulls.PageInfo.HasNextPage {
			d.Partial = d.Partial || pulls.TotalCount != len(d.Pulls)
			return d, nil
		}
		b, _ := json.Marshal(pulls.PageInfo.EndCursor)
		if pulls.PageInfo.EndCursor == "" || string(b) == cursor {
			d.Partial = true
			return d, nil
		}
		cursor = string(b)
	}
	d.Partial, d.Cut = true, true
	return d, nil
}

// Pin every read to the same default-branch commit. Paths are limited to
// stream boards, their brief files and the repo alias registry.
func (c *Client) BoardFiles(ctx context.Context, repo Repo, sha string, paths []string) (map[string]string, error) {
	result := map[string]string{}
	if !oidPattern.MatchString(sha) || len(paths) > 96 {
		return result, errDeliveryUnavailable
	}
	for len(paths) > 0 {
		batch := paths[:min(12, len(paths))]
		paths = paths[len(batch):]
		var q strings.Builder
		for i, path := range batch {
			if !boardPath.MatchString(path) {
				return result, errDeliveryUnavailable
			}
			fmt.Fprintf(&q, "b%d:object(expression:%q){... on Blob{byteSize text}} ", i, sha+":"+path)
		}
		data, err := c.deliveryQuery(ctx, repo, q.String())
		if err != nil {
			return result, err
		}
		for i, path := range batch {
			var blob struct {
				Text     *string
				ByteSize int
			}
			raw, ok := data[fmt.Sprintf("b%d", i)]
			if !ok {
				return result, errDeliveryUnavailable
			}
			if string(raw) == "null" {
				continue
			}
			if json.Unmarshal(raw, &blob) != nil || blob.Text == nil || len(*blob.Text) != blob.ByteSize {
				return result, errDeliveryUnavailable
			}
			result[path] = *blob.Text
		}
	}
	return result, nil
}
