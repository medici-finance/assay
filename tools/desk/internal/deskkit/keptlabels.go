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
// of a hundred issues, and only an issue whose time moved is read again. The names of the people in a
// kept history are asked for once more in the same request, because a new name moves no time.

const (
	keptLabelsPage  = 100
	keptLabelsNames = 50
	// keptLabelsFrom is how many issues make asking first worth a request.
	keptLabelsFrom = 3
	// keptLabelsStill is how long an issue must have stood still before its history is kept: another
	// change in the same second would move no time.
	keptLabelsStill = 10 * time.Minute
)

// ghKeptLabelsQuery is one fixed text with a slot for every issue and every name; an unused slot is
// skipped.
var ghKeptLabelsQuery = func() string {
	var vars, issues, names strings.Builder
	for i := range keptLabelsPage {
		_, _ = fmt.Fprintf(&vars, ",$n%d:Int!,$use%d:Boolean!", i, i)
		_, _ = fmt.Fprintf(&issues, " a%d:issue(number:$n%d)@include(if:$use%d){number updatedAt}", i, i, i)
	}
	for i := range keptLabelsNames {
		_, _ = fmt.Fprintf(&vars, ",$l%d:String!,$has%d:Boolean!", i, i)
		_, _ = fmt.Fprintf(&names, " u%d:user(login:$l%d)@include(if:$has%d){databaseId}", i, i, i)
	}
	return `query($owner:String!,$name:String!` + vars.String() + `){repository(owner:$owner,name:$name){nameWithOwner` + issues.String() + `}` + names.String() + `}`
}()

type keptLabelRow struct {
	Number    int          `json:"number"`
	UpdatedAt string       `json:"updatedAt"` // of the issue, before its history was read
	Read      time.Time    `json:"read"`
	History   LabelHistory `json:"history"`
}

// KeptLabels holds the histories that are still what the forge would say. It is safe for several
// goroutines.
type KeptLabels struct {
	mu    sync.Mutex
	list  *keptList[keptLabelRow]
	now   time.Time
	times map[int]string // the update times, where the forge gave them
	still map[int]*LabelHistory
	fresh []keptLabelRow
}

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
	at, err := time.Parse(time.RFC3339, k.times[number])
	if err != nil || h == nil || !h.Complete || k.now.Sub(at) < keptLabelsStill {
		return
	}
	k.fresh = append(k.fresh, keptLabelRow{Number: number, UpdatedAt: k.times[number], Read: k.now, History: *h})
}

// Save writes what was kept. A failure costs the next read its shortcut and nothing else.
func (k *KeptLabels) Save() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.fresh) == 0 {
		return
	}
	was := k.list
	if now := loadKeptFile[keptLabelRow](was); now != nil && now.Home == was.Home { // another run may have kept some meanwhile
		was = now
	}
	rows := map[int]keptLabelRow{}
	for _, r := range slices.Concat(was.Items, k.fresh) {
		if r.lasts(k.now) && !r.Read.Before(rows[r.Number].Read) {
			rows[r.Number] = r
		}
	}
	was.Home, was.Items = k.list.Home, nil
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
	out := &KeptLabels{now: g.clock(), times: map[int]string{}, still: map[int]*LabelHistory{}}
	if !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return &KeptLabels{}
	}
	out.list = loadKept[keptLabelRow](g.baseURL(), repo, "label-histories")
	if out.list == nil {
		return &KeptLabels{}
	}
	numbers = slices.Compact(slices.Sorted(slices.Values(numbers)))
	kept := map[int]keptLabelRow{}
	people := map[string]int64{}
	for _, r := range out.list.Items {
		if _, asked := slices.BinarySearch(numbers, r.Number); asked && r.lasts(out.now) {
			kept[r.Number] = r
			for _, e := range r.History.Events {
				if !strings.HasSuffix(e.AppliedBy, "[bot]") && e.AppliedBy != "" {
					people[e.AppliedBy] = e.AppliedByID
				}
			}
		}
	}
	names := slices.Sorted(maps.Keys(people))
	same := map[string]bool{}
	for at := 0; at < len(numbers) || at/keptLabelsPage*keptLabelsNames < len(names); at += keptLabelsPage {
		n := at / keptLabelsPage * keptLabelsNames
		home, times, ids, ok := g.keptLabelsPage(repo, numbers[min(at, len(numbers)):min(at+keptLabelsPage, len(numbers))],
			names[min(n, len(names)):min(n+keptLabelsNames, len(names))])
		if !ok {
			return &KeptLabels{} // every issue is read by itself, as without a kept list
		}
		if home != out.list.Home {
			out.list.Home, out.list.Items, kept = home, nil, nil
		}
		maps.Copy(out.times, times)
		for name, id := range ids {
			same[name] = id != 0 && id == people[name]
		}
	}
	for n, r := range kept {
		if r.UpdatedAt == out.times[n] && !slices.ContainsFunc(r.History.Events, func(e LabelEvent) bool {
			return e.AppliedBy != "" && !strings.HasSuffix(e.AppliedBy, "[bot]") && (!same[e.AppliedBy] || people[e.AppliedBy] != e.AppliedByID)
		}) {
			out.still[n] = &r.History
		}
	}
	return out
}

func (g *GitHubForge) keptLabelsPage(repo ForgeRepo, numbers []int, names []string) (home string, times map[int]string, ids map[string]int64, ok bool) {
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	for i := range keptLabelsPage {
		n := 0
		if i < len(numbers) {
			n = numbers[i]
		}
		vars[fmt.Sprintf("n%d", i)], vars[fmt.Sprintf("use%d", i)] = n, n > 0
	}
	for i := range keptLabelsNames {
		l := ""
		if i < len(names) {
			l = names[i]
		}
		vars[fmt.Sprintf("l%d", i)], vars[fmt.Sprintf("has%d", i)] = l, l != ""
	}
	var w struct {
		Data   map[string]json.RawMessage
		Errors []struct{ Path []any }
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghKeptLabelsQuery, "variables": vars}, &w); err != nil {
		return "", nil, nil, false
	}
	for _, e := range w.Errors { // an issue or a person that is not there is just missing in the answer
		if len(e.Path) == 0 || len(e.Path) == 1 && e.Path[0] == "repository" || len(e.Path) > 2 {
			return "", nil, nil, false
		}
	}
	var issues map[string]json.RawMessage
	if json.Unmarshal(w.Data["repository"], &issues) != nil || json.Unmarshal(issues["nameWithOwner"], &home) != nil || home == "" {
		return "", nil, nil, false
	}
	times, ids = map[int]string{}, map[string]int64{}
	for i, n := range numbers {
		var is *struct {
			Number    int
			UpdatedAt string
		}
		if json.Unmarshal(issues[fmt.Sprintf("a%d", i)], &is) == nil && is != nil && is.Number == n {
			times[n] = is.UpdatedAt
		}
	}
	for i, l := range names {
		var who *struct{ DatabaseID int64 }
		if json.Unmarshal(w.Data[fmt.Sprintf("u%d", i)], &who) == nil && who != nil {
			ids[l] = who.DatabaseID
		}
	}
	return home, times, ids, true
}
