package deskkit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// openchangewatch.go — the two halves of a watch over a long queue (#6041).
//
// ReviewQueueSnapshot asks for every change's reviews, labels and checks, and GitHub needs over a
// tenth of a second for each, so a queue of 300 costs most of a minute whenever it is read whole.
// A poller that already knows most of the queue reads the light list instead (OpenChangeRows: to
// its end, a hundred to a page) and then the full record of the changes it picks (QueuedChanges).

type openChangeWatcher interface {
	openChangeRows(ForgeRepo) (*OpenChanges, error)
	queuedChanges(ForgeRepo, []OpenChange) (ChosenChanges, error)
}

// ChosenChanges is the answer of QueuedChanges. A change that is in neither field is no longer open.
type ChosenChanges struct {
	Read   map[int]QueuedChange
	Unread []int // could-not-check: the forge named an error about this change
}

// CanWatchOpenChanges looks only through our own wrappers, as CanBatchItems does: an unknown one
// keeps its own guard on every read.
func CanWatchOpenChanges(f Forge) bool {
	switch v := f.(type) {
	case *GitHubForge, *GitLabForge:
		return true
	case *outboundForge:
		return CanWatchOpenChanges(v.Forge)
	case *readOnlyForge:
		return CanWatchOpenChanges(v.inner)
	}
	return false
}

// OpenChangeRows reads ListOpenChanges' population without what costs a read per change: number,
// title, state, draft flag, head, base and author, and on GitHub the update time. Rollup, merge
// state, body and labels say nothing here. A forge that cannot do that answers ListOpenChanges.
func OpenChangeRows(f Forge, repo ForgeRepo) (*OpenChanges, error) {
	if CanWatchOpenChanges(f) {
		return f.(openChangeWatcher).openChangeRows(repo)
	}
	return f.ListOpenChanges(repo)
}

// QueuedChanges reads for the given open changes (rows of OpenChangeRows) what ReviewQueueSnapshot
// reads for all. Needs CanWatchOpenChanges.
func QueuedChanges(f Forge, repo ForgeRepo, rows []OpenChange) (ChosenChanges, error) {
	if !CanWatchOpenChanges(f) {
		return ChosenChanges{}, Refused("this forge cannot read chosen open changes")
	}
	if !ValidRepoSlug(repo.Slug()) {
		return ChosenChanges{}, Refused(fmt.Sprintf("%q is not one owner/name", repo.Slug()))
	}
	for _, c := range rows {
		if c.Number <= 0 || int64(c.Number) > 1<<31-1 {
			return ChosenChanges{}, Refused("a change number is out of range")
		}
	}
	return f.(openChangeWatcher).queuedChanges(repo, rows)
}

func (o *outboundForge) openChangeRows(repo ForgeRepo) (*OpenChanges, error) {
	return OpenChangeRows(o.Forge, repo)
}

// queuedChanges delegates, then records the finished checks, as ReviewQueueSnapshot does.
func (o *outboundForge) queuedChanges(repo ForgeRepo, rows []OpenChange) (ChosenChanges, error) {
	got, err := QueuedChanges(o.Forge, repo, rows)
	if err == nil {
		recordCIBestEffort(func(now time.Time) []CICheckRecord {
			var out []CICheckRecord
			for _, c := range rows {
				if q, ok := got.Read[c.Number]; ok {
					out = append(out, ciRecordsFromRollup(repo, q.OpenChange, now)...)
				}
			}
			return out
		})
	}
	return got, err
}

func (r *readOnlyForge) openChangeRows(repo ForgeRepo) (*OpenChanges, error) {
	return OpenChangeRows(r.inner, repo)
}

func (r *readOnlyForge) queuedChanges(repo ForgeRepo, rows []OpenChange) (ChosenChanges, error) {
	return QueuedChanges(r.inner, repo, rows)
}

// ghQueuedChangesQuery is one fixed text with a slot for every change of a page; an unused slot is
// skipped. Each slot asks exactly what the snapshot asks of one change.
var ghQueuedChangesQuery = func() string {
	var vars, fields strings.Builder
	for i := range forgeOpenChangesPage {
		fmt.Fprintf(&vars, ",$n%d:Int!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&fields, "a%d:pullRequest(number:$n%d)@include(if:$use%d){...change} ", i, i, i)
	}
	return `fragment change on PullRequest{` + ghReviewQueueNodeSel + `} query($owner:String!,$name:String!` + vars.String() +
		`){repository(owner:$owner,name:$name){` + fields.String() + `}}`
}()

// queuedChanges walks the given changes with the snapshot's own bounds: pages of
// forgeOpenChangesPage, a page that the forge did not finish asked again at half the size.
func (g *GitHubForge) queuedChanges(repo ForgeRepo, rows []OpenChange) (ChosenChanges, error) {
	out := ChosenChanges{Read: map[int]QueuedChange{}}
	unread, err := g.chosenNodes(repo, rows, func(n ghOpenChangeNode) { out.Read[n.Number] = ghQueuedChange(n) })
	if err != nil {
		return ChosenChanges{}, err
	}
	out.Unread = unread
	return out, nil
}

// chosenNodes hands each of the given changes that is open to found, and returns the ones the
// forge named an error about.
func (g *GitHubForge) chosenNodes(repo ForgeRepo, rows []OpenChange, found func(ghOpenChangeNode)) (unread []int, err error) {
	if len(rows) == 0 {
		return nil, nil
	}
	fetch := func(_ context.Context, req pager.Request) (pager.Page[OpenChange], error) {
		at, _ := strconv.Atoi(req.Cursor)
		page := rows[at:min(at+req.Size, len(rows))]
		if err := g.queuedChangesPage(repo, page, found, &unread); err != nil {
			return pager.Page[OpenChange]{}, err
		}
		next := at + len(page)
		return pager.Page[OpenChange]{Items: page, More: next < len(rows), Next: strconv.Itoa(next)}, nil
	}
	_, err = pager.Walk(context.Background(), pager.Policy{
		PageSize: forgeOpenChangesPage, MinPageSize: forgeOpenChangesMinPage,
		MaxItems: len(rows), MaxRetries: forgeOpenChangesRetries, Classify: ghReadClass,
	}, nil, fetch)
	if err != nil {
		return nil, ghPagedReadErr("queued-changes", err)
	}
	return unread, nil
}

// queuedChangesPage sends one query and hands the open changes of its answer to found. An error
// that names a slot is about that change alone; any other is about all of them.
func (g *GitHubForge) queuedChangesPage(repo ForgeRepo, page []OpenChange, found func(ghOpenChangeNode), unread *[]int) error {
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	at := map[string]bool{}
	for i := range forgeOpenChangesPage {
		n := 0
		if i < len(page) {
			n = page[i].Number
			at[fmt.Sprintf("a%d", i)] = true
		}
		vars[fmt.Sprintf("n%d", i)], vars[fmt.Sprintf("use%d", i)] = n, n > 0
	}
	var wire struct {
		Data struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
		Errors []ghOpenChangesError `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghQueuedChangesQuery, "variables": vars}, &wire); err != nil {
		return err
	}
	broken := map[string]bool{}
	var whole []string
	for _, e := range wire.Errors {
		slot := ""
		if len(e.Path) > 1 && e.Path[0] == "repository" {
			slot, _ = e.Path[1].(string)
		}
		if !at[slot] || rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			whole = append(whole, e.Message)
			continue
		}
		broken[slot] = broken[slot] || !e.about("files")
	}
	if len(whole) > 0 {
		return Unverifiable("queued-changes GraphQL error: "+strings.Join(whole, "; "), nil)
	}
	if wire.Data.Repository == nil {
		return Unverifiable("could-not-check: the forge answered without the repository "+repo.Slug(), nil)
	}
	for i, c := range page {
		n, slot := c.Number, fmt.Sprintf("a%d", i)
		var node *ghOpenChangeNode
		if raw := wire.Data.Repository[slot]; broken[slot] || len(raw) == 0 {
			*unread = append(*unread, n)
			continue
		} else if err := json.Unmarshal(raw, &node); err != nil {
			return Unverifiable(fmt.Sprintf("could-not-check: the answer for %s#%d does not parse", repo.Slug(), n), err)
		}
		if node != nil && node.Number != n {
			return Unverifiable(fmt.Sprintf("could-not-check: the forge answered for #%d where %s#%d was asked", node.Number, repo.Slug(), n), nil)
		}
		if node != nil && node.State == "OPEN" {
			found(*node)
		}
	}
	return nil
}

// queuedChanges on GitLab is ReviewQueueSnapshot's degraded shape for the given rows: the head
// pipeline of each, one read per change, and no reviews.
func (g *GitLabForge) queuedChanges(repo ForgeRepo, rows []OpenChange) (ChosenChanges, error) {
	cl, err := g.client()
	if err != nil {
		return ChosenChanges{}, err
	}
	out := ChosenChanges{Read: map[int]QueuedChange{}}
	for _, c := range rows {
		c.Rollup = gitlabRollupFor(g.headPipelineAt(cl, repo, c.HeadSHA), c.HeadSHA)
		out.Read[c.Number] = gitlabQueuedChange(c)
	}
	return out, nil
}
