package deskkit

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// keptlabels.go — the label histories of many issues, kept on this machine.
//
// Only the read of one issue says whether a label was taken off by hand or by an app, so a scan of a
// thousand issues sends a thousand requests, for histories that are nearly all as they were. Putting
// a label on or taking it off moves the issue's update time. So one request asks for the update time
// of a hundred issues, and only an issue whose time moved is read again. A new name moves no time, so
// the same request asks once more what the people, the apps and the labels in a kept history are called.
// Where that cannot be confirmed, as for a label that is gone, the history is read again.
//
// How stale it can be: no more than the forge's own answer to this read. The answer also gives the time
// of the last label event of each issue, and a history that does not end with it is read again, so no
// label that was put on or taken off can be hidden behind an update time that stands. That is why the
// readers that decide by a label may use it.

const (
	keptLabelsPage = 100
	// keptLabelsNames is how many accounts one request checks.
	keptLabelsNames = 100
	// keptLabelsFrom is how many issues make asking first worth a request.
	keptLabelsFrom = 3
	// keptLabelsStill is how long an issue must have stood still before its history is kept: another
	// change in the same second would move no time, and one that the forge serves late would be missing.
	keptLabelsStill = keptOverlap
)

// ghKeptLabelsQuery is one fixed text with a slot for every issue; an unused slot is skipped.
var ghKeptLabelsQuery = func() string {
	var vars, issues strings.Builder
	for i := range keptLabelsPage {
		_, _ = fmt.Fprintf(&vars, ",$n%d:Int!,$use%d:Boolean!", i, i)
		_, _ = fmt.Fprintf(&issues, " a%d:issue(number:$n%d)@include(if:$use%d){number updatedAt marks:timelineItems(last:1,itemTypes:[LABELED_EVENT,UNLABELED_EVENT]){nodes{...on LabeledEvent{createdAt} ...on UnlabeledEvent{createdAt}}}}", i, i, i)
	}
	return `query($owner:String!,$name:String!,$labels:String,$ids:[ID!]!` + vars.String() + `){repository(owner:$owner,name:$name){id nameWithOwner labels(first:100,after:$labels){pageInfo{hasNextPage endCursor} nodes{id name}}` + issues.String() +
		`} names:nodes(ids:$ids){__typename ...on User{login databaseId} ...on Bot{login databaseId} ...on Organization{login databaseId} ...on Mannequin{login databaseId}}}`
}()

type keptLabelRow struct {
	Number    int          `json:"number"`
	UpdatedAt string       `json:"updatedAt"` // of the issue, before its history was read
	Read      time.Time    `json:"read"`
	History   LabelHistory `json:"history"`
	// Labels are the ids of the labels that the history names, from before it was read.
	Labels map[string]string `json:"labels"`
}

// keptIssueMark is what the forge says of an issue without its history.
type keptIssueMark struct {
	updated string
	last    string // when the last label event was; "": there was none
}

// ends says whether h goes up to the last label event that the forge names.
func (m keptIssueMark) ends(h *LabelHistory) bool {
	if len(h.Events) == 0 {
		return m.last == ""
	}
	return h.Events[len(h.Events)-1].CreatedAt == m.last
}

// KeptLabels holds the histories that are still what the forge would say. It is safe for several
// goroutines.
type KeptLabels struct {
	mu     sync.Mutex
	list   *keptList[keptLabelRow]
	now    time.Time
	marks  map[int]keptIssueMark // of the issues that the forge gave
	labels map[string]string     // the id of each label of the repository, by name
	still  map[int]*LabelHistory
	fresh  []keptLabelRow
	limit  error
}

// Limit is not nil where the forge has just said that its limit is used up, for more than this one
// question: then nothing is to be read by itself either.
func (k *KeptLabels) Limit() error { return k.limit }

// KeptLabelHistories looks up what is kept of these issues of one repository. A history that is not
// in the answer is to be read by IssueLabelHistory, and handed to Keep.
func KeptLabelHistories(f Forge, repo ForgeRepo, numbers []int) *KeptLabels {
	if k, ok := keepsLists(f); ok && len(numbers) >= keptLabelsFrom {
		return k.keptLabels(repo, numbers)
	}
	return &KeptLabels{}
}

func (o *outboundForge) keptLabels(repo ForgeRepo, numbers []int) *KeptLabels {
	return KeptLabelHistories(o.Forge, repo, numbers)
}

// Of is the kept history of an issue, or nil.
func (k *KeptLabels) Of(number int) *LabelHistory {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.still[number]
}

// Keep takes a history that was read after KeptLabelHistories.
func (k *KeptLabels) Keep(number int, h *LabelHistory) {
	k.mu.Lock()
	defer k.mu.Unlock()
	mark := k.marks[number]
	at, err := time.Parse(time.RFC3339, mark.updated)
	if err != nil || h == nil || !h.Complete || k.now.Sub(at) < keptLabelsStill || !mark.ends(h) {
		return
	}
	row := keptLabelRow{Number: number, UpdatedAt: mark.updated, Read: k.now, History: *h, Labels: map[string]string{}}
	for _, e := range h.Events {
		if e.Name != "" {
			row.Labels[e.Name] = k.labels[e.Name]
		}
	}
	if row.named(k.labels) {
		k.fresh = append(k.fresh, row)
	}
}

// named says whether every label that the row names is still the one of that name.
func (r keptLabelRow) named(labels map[string]string) bool {
	return !slices.ContainsFunc(r.History.Events, func(e LabelEvent) bool {
		return e.Name != "" && (r.Labels[e.Name] == "" || r.Labels[e.Name] != labels[e.Name])
	})
}

// Save writes what was kept. A failure costs the next read its shortcut and nothing else.
func (k *KeptLabels) Save() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.fresh) == 0 {
		return
	}
	was := k.list
	if now := loadKeptFile[keptLabelRow](was); now != nil && now.Home == was.Home && now.RepoID == was.RepoID { // another run may have kept some meanwhile
		was = now
	}
	rows := map[int]keptLabelRow{}
	for _, r := range slices.Concat(was.Items, k.fresh) {
		if r.lasts(k.now) && !r.Read.Before(rows[r.Number].Read) {
			rows[r.Number] = r
		}
	}
	was.Home, was.RepoID, was.Items = k.list.Home, k.list.RepoID, nil
	for _, n := range slices.Sorted(maps.Keys(rows)) {
		was.Items = append(was.Items, rows[n])
	}
	_ = was.save()
}

func (r keptLabelRow) lasts(now time.Time) bool {
	age := now.Sub(r.Read)
	return age >= 0 && age < keptWalkAgain
}

func (g *GitHubForge) keptLabels(repo ForgeRepo, numbers []int) *KeptLabels {
	out := &KeptLabels{now: g.clock(), marks: map[int]keptIssueMark{}, labels: map[string]string{}, still: map[int]*LabelHistory{}}
	if !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return &KeptLabels{}
	}
	out.list = loadKept[keptLabelRow](g, repo, "label-histories")
	if out.list == nil {
		return &KeptLabels{}
	}
	numbers = slices.Compact(slices.Sorted(slices.Values(numbers)))
	kept := map[int]keptLabelRow{}
	accounts := map[string]bool{}
	for _, r := range out.list.Items {
		if _, asked := slices.BinarySearch(numbers, r.Number); asked && r.lasts(out.now) {
			kept[r.Number] = r
			for _, e := range r.History.Events {
				if e.AppliedByNode != "" {
					accounts[e.AppliedByNode] = true
				}
			}
		}
	}
	ids := slices.Sorted(maps.Keys(accounts))
	called := map[string]Account{}
	home, repoID, more, after := "", "", true, ""
	// A repository of many labels may have more pages of them than there are of issues. The rest is
	// worth asking for only while it can save more reads than it takes.
	for page := 0; page*keptLabelsPage < len(numbers) || page*keptLabelsNames < len(ids) || more && page < len(numbers)/keptLabelsFrom; page++ {
		at, n := min(page*keptLabelsPage, len(numbers)), min(page*keptLabelsNames, len(ids))
		a, err := g.keptLabelsPage(repo, numbers[at:min(at+keptLabelsPage, len(numbers))], ids[n:min(n+keptLabelsNames, len(ids))], after)
		if err != nil {
			if keptRefusal(err) {
				dropKept(g, repo)
			}
			if ForgeLimitSpent(err) && !GraphQLQuotaSpent(err) {
				return &KeptLabels{limit: err}
			}
		}
		if err != nil || page > 0 && (a.home != home || a.repoID != repoID) {
			return &KeptLabels{} // every issue is read by itself, as without a kept list
		}
		home, repoID, more = a.home, a.repoID, a.more
		if more {
			after = a.after
		}
		maps.Copy(out.marks, a.marks)
		maps.Copy(out.labels, a.labels)
		maps.Copy(called, a.called)
	}
	if out.list.RepoID == "" || repoID != out.list.RepoID || home != out.list.Home {
		out.list.Home, out.list.RepoID, out.list.Items, kept = home, repoID, nil, nil
	}
	for n, r := range kept {
		mark := out.marks[n]
		if r.UpdatedAt == mark.updated && mark.ends(&r.History) && r.named(out.labels) && !slices.ContainsFunc(r.History.Events, func(e LabelEvent) bool {
			return e.AppliedBy != "" && (e.AppliedByNode == "" || called[e.AppliedByNode] != Account{Login: e.AppliedBy, ID: e.AppliedByID})
		}) {
			out.still[n] = &r.History
		}
	}
	return out
}

type keptLabelsAnswer struct {
	home, repoID string
	marks        map[int]keptIssueMark
	labels       map[string]string
	more         bool   // there are more labels
	after        string // where they go on
	called       map[string]Account
}

func (g *GitHubForge) keptLabelsPage(repo ForgeRepo, numbers []int, ids []string, after string) (out *keptLabelsAnswer, err error) {
	if ids == nil {
		ids = []string{}
	}
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "ids": ids, "labels": nil}
	if after != "" {
		vars["labels"] = after
	}
	for i := range keptLabelsPage {
		n := 0
		if i < len(numbers) {
			n = numbers[i]
		}
		vars[fmt.Sprintf("n%d", i)], vars[fmt.Sprintf("use%d", i)] = n, n > 0
	}
	var w struct {
		Data struct {
			Repository map[string]json.RawMessage
			Names      []*gqlActor
		}
		Errors []struct {
			Type, Message string
			Path          []any
		}
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghKeptLabelsQuery, "variables": vars}, &w); err != nil {
		return nil, err
	}
	for _, e := range w.Errors { // what could not be read of one issue, label or account is just missing in the answer
		if len(e.Path) < 2 || (answerError{e.Type, e.Message}).limit() {
			err := Unverifiable("label-histories GraphQL error: "+e.Message, nil)
			if e.Type == "NOT_FOUND" && len(e.Path) == 1 && e.Path[0] == "repository" {
				return nil, errKeptRefused{err}
			}
			return nil, err
		}
	}
	out = &keptLabelsAnswer{marks: map[int]keptIssueMark{}, labels: map[string]string{}, called: map[string]Account{}}
	var labels *struct {
		PageInfo gqlCursorInfo
		Nodes    []*struct{ ID, Name string }
	}
	r := w.Data.Repository
	if json.Unmarshal(r["nameWithOwner"], &out.home) != nil || json.Unmarshal(r["id"], &out.repoID) != nil || json.Unmarshal(r["labels"], &labels) != nil ||
		out.home == "" || out.repoID == "" || labels == nil || labels.PageInfo.HasNextPage == nil || len(w.Data.Names) != len(ids) {
		return nil, Unverifiable("the label-histories answer for "+repo.Slug()+" is incomplete", nil)
	}
	for _, l := range labels.Nodes {
		if l != nil && l.ID != "" {
			out.labels[l.Name] = l.ID
		}
	}
	out.more, out.after = *labels.PageInfo.HasNextPage && labels.PageInfo.EndCursor != "", labels.PageInfo.EndCursor
	for i, n := range numbers {
		var is *struct {
			Number    int
			UpdatedAt string
			Marks     *struct{ Nodes []*struct{ CreatedAt string } }
		}
		if json.Unmarshal(r[fmt.Sprintf("a%d", i)], &is) != nil || is == nil || is.Number != n || is.Marks == nil || is.Marks.Nodes == nil {
			continue
		}
		mark := keptIssueMark{updated: is.UpdatedAt}
		if last := len(is.Marks.Nodes) - 1; last >= 0 {
			if is.Marks.Nodes[last] == nil || is.Marks.Nodes[last].CreatedAt == "" {
				continue
			}
			mark.last = is.Marks.Nodes[last].CreatedAt
		}
		out.marks[n] = mark
	}
	for i, who := range w.Data.Names {
		if who != nil {
			out.called[ids[i]] = Account{Login: who.renderedLogin(), ID: who.DatabaseID}
		}
	}
	return out, nil
}
