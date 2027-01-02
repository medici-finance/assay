package adapters_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math/rand/v2"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/forgeread/adapters"
	ghadapter "github.com/medici-finance/assay/forgeread/adapters/github"
	gladapter "github.com/medici-finance/assay/forgeread/adapters/gitlab"
)

// movingList is a listing of open items, newest first, that changes between requests.
type movingList struct {
	gitlab, cursors bool
	open            []int // newest first
	pulls           map[int]bool
	between         func(l *movingList, asked int) // runs before each request but the first
	asked           int
	cutAt           int  // the request whose page is cut off after ten rows
	samePage        bool // pages of one size only, whatever was asked for
	silent          bool // it never says that more follows
}

func (l *movingList) close(n int) {
	l.open = slices.DeleteFunc(l.open, func(x int) bool { return x == n })
}

func (l *movingList) add(n int) {
	at := slices.IndexFunc(l.open, func(x int) bool { return x <= n })
	if at < 0 {
		at = len(l.open)
	}
	if at == len(l.open) || l.open[at] != n {
		l.open = slices.Insert(l.open, at, n)
	}
}

func (l *movingList) GetPage(_ context.Context, _, rel string, q url.Values) (adapters.Page, error) {
	if l.asked++; l.asked > 1 && l.between != nil {
		l.between(l, l.asked)
	}
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if rel != "issues" || page < 1 || per < 1 {
		return adapters.Page{}, errors.New("unexpected request")
	}
	if l.samePage {
		per = 100
	}
	from := min((page-1)*per, len(l.open))
	if after := q.Get("after"); after != "" {
		if !l.cursors {
			return adapters.Page{}, errors.New("a cursor that this provider never gave")
		}
		last, _ := strconv.Atoi(after)
		if from = slices.IndexFunc(l.open, func(n int) bool { return n < last }); from < 0 {
			from = len(l.open)
		}
	}
	to := min(from+per, len(l.open))
	if l.asked == l.cutAt {
		to = min(from+10, to)
	}
	rows := []any{}
	for _, n := range l.open[from:to] {
		row := map[string]any{"number": n, "title": "t", "user": map[string]any{"login": "u", "id": 1}}
		if l.gitlab {
			row = map[string]any{"iid": n, "title": "t", "author": map[string]any{"username": "u", "id": 1}}
		} else if l.pulls[n] {
			row["pull_request"] = map[string]any{}
		}
		rows = append(rows, row)
	}
	raw, err := json.Marshal(rows)
	pg := adapters.Page{Body: raw, More: to < len(l.open) && !l.silent}
	if pg.More && l.cursors {
		pg.Cursor = strconv.Itoa(l.open[to-1])
	}
	return pg, err
}

func newestFirst(n int) []int {
	out := make([]int, 0, n)
	for ; n > 0; n-- {
		out = append(out, n)
	}
	return out
}

func readOpen(l *movingList) ([]forgeread.Issue, error) {
	if l.gitlab {
		return gladapter.New(l, nil).OpenIssues(context.Background(), "o/r")
	}
	return ghadapter.New(l, nil).OpenIssues(context.Background(), "o/r")
}

var walkKinds = map[string]func() *movingList{
	"github by cursor":      func() *movingList { return &movingList{cursors: true} },
	"github by page number": func() *movingList { return &movingList{} },
	"gitlab":                func() *movingList { return &movingList{gitlab: true} },
}

// lost names the first of the issues, open all along, that the list does not have exactly once.
func lost(got []forgeread.Issue, throughout []int) string {
	times := map[int]int{}
	for _, is := range got {
		times[is.Number]++
	}
	for _, n := range throughout {
		if times[n] != 1 {
			return "open issue " + strconv.Itoa(n) + " is in the list " + strconv.Itoa(times[n]) + " times"
		}
	}
	return ""
}

// An item that closes between two pages moves the first item of the next page onto the page already
// read. Reading the list a second time shows nothing when that item is open again by then, or was open
// for two pages only: each such change is made here at every request, so in every pass over the list.
// regression: class open-walk
func TestOpenWalkKeepsEveryOpenIssue(t *testing.T) {
	const size = 250
	closes := func(l *movingList, asked int) {
		if asked == 2 {
			l.close(240)
		}
	}
	for what, c := range map[string]struct {
		between func(*movingList, int)
		moved   []int // not open all along
		most    int   // requests, by page number
	}{
		"another closes":                    {closes, []int{240}, 4},
		"another opens":                     {func(l *movingList, asked int) { l.add(size + asked) }, nil, 4},
		"ninety close":                      {func(l *movingList, asked int) { l.close(size + 2 - asked); closeFrom(l, asked, 90) }, newestFirst(size)[:91], 6},
		"another closes and reopens":        {turns(3, func(l *movingList) { l.close(240) }, func(l *movingList) { l.add(240) }), []int{240}, 7},
		"another opens and closes":          {turns(3, func(l *movingList) { l.add(size + 1) }, func(l *movingList) { l.close(size + 1) }), nil, 7},
		"another closes, reopens, closes":   {turns(2, func(l *movingList) { l.close(240) }, func(l *movingList) { l.add(240) }), []int{240}, 7},
		"the last item read before closes":  {func(l *movingList, asked int) { l.close(map[int]int{2: 151, 3: 52}[asked]) }, []int{151, 52}, 7},
		"a page's worth closes in one step": {func(l *movingList, asked int) { closeFrom(l, asked, 100) }, newestFirst(size)[:100], 6},
	} {
		for name, list := range walkKinds {
			t.Run(name+"/"+what, func(t *testing.T) {
				l := list()
				l.open, l.between = newestFirst(size), c.between
				got, err := readOpen(l)
				if err != nil {
					t.Fatal(err)
				}
				all := slices.DeleteFunc(newestFirst(size), func(n int) bool { return slices.Contains(c.moved, n) })
				if why := lost(got, all); why != "" {
					t.Error(why)
				}
				if most := map[bool]int{true: 3, false: c.most}[l.cursors]; l.asked > most {
					t.Errorf("%d requests, want at most %d", l.asked, most)
				}
			})
		}
	}
}

// turns makes the first change before the second request of each round, and the other before the next.
func turns(round int, first, then func(*movingList)) func(*movingList, int) {
	return func(l *movingList, asked int) {
		switch asked % round {
		case 2 % round:
			first(l)
		case 3 % round:
			then(l)
		}
	}
}

func closeFrom(l *movingList, asked, n int) {
	if asked == 2 {
		l.open = l.open[n:]
	}
}

// A pull request is in the same list on GitHub, and moves the issues as they move each other.
// regression: class open-walk
func TestOpenWalkCountsThePullRequestsThatLeave(t *testing.T) {
	for name, list := range walkKinds {
		l := list()
		if l.gitlab {
			continue // its changes are another listing
		}
		l.open, l.pulls = newestFirst(250), map[int]bool{240: true, 151: true}
		l.between = func(l *movingList, asked int) {
			if asked == 2 {
				l.close(240)
			}
		}
		got, err := readOpen(l)
		if err != nil {
			t.Fatal(err)
		}
		all := slices.DeleteFunc(newestFirst(250), func(n int) bool { return l.pulls[n] })
		if why := lost(got, all); why != "" || len(got) != len(all) {
			t.Errorf("%s: %d issues, want %d: %s", name, len(got), len(all), why)
		}
	}
}

// Whatever closes, opens and reopens between the requests, no issue that was open all along is lost.
// regression: class open-walk
func TestOpenWalkKeepsEveryOpenIssueInAnyMove(t *testing.T) {
	for name, list := range walkKinds {
		for seed := range uint64(300) {
			r := rand.New(rand.NewPCG(seed, 1))
			size := 101 + r.IntN(500)
			l := list()
			l.open = newestFirst(size)
			top, still := size, map[int]bool{}
			for _, n := range l.open {
				still[n] = true
			}
			var gone []int
			l.between = func(l *movingList, _ int) {
				for range r.IntN(4) {
					switch r.IntN(3) {
					case 0:
						n := l.open[r.IntN(len(l.open))]
						l.close(n)
						delete(still, n)
						gone = append(gone, n)
					case 1:
						top++
						l.add(top)
					case 2:
						if len(gone) > 0 {
							l.add(gone[r.IntN(len(gone))])
						}
					}
				}
			}
			got, err := readOpen(l)
			if err != nil {
				t.Fatalf("%s, seed %d: %v", name, seed, err)
			}
			if why := lost(got, slices.Collect(maps.Keys(still))); why != "" {
				t.Fatalf("%s, seed %d, %d open at first: %s", name, seed, size, why)
			}
		}
	}
}

// A walk by page number costs about a seventh more than one by cursor, and never twice as much. A list
// that ends with a full page may need one more request to show that, and no second pass.
// regression: class open-walk
func TestOpenWalkCost(t *testing.T) {
	for name, list := range walkKinds {
		for size, want := range map[int]struct{ cursor, number int }{0: {1, 1}, 99: {1, 1}, 100: {2, 2}, 200: {3, 3}, 250: {3, 3}, 1600: {17, 19}, 1751: {18, 20}} {
			l := list()
			l.open = newestFirst(size)
			got, err := readOpen(l)
			most := want.number
			if l.cursors {
				most = want.cursor
			}
			if err != nil || len(got) != size || l.asked > most {
				t.Errorf("%s: %d open: %d issues in %d requests (%v), want at most %d requests", name, size, len(got), l.asked, err, most)
			}
		}
	}
}

// A list over the ceiling is refused, also where the last of the overlapping pages would end past it. One
// that just fills it is whole on GitLab, and refused on GitHub, whose full last page may not be the last.
// regression: class open-walk
func TestOpenWalkCeiling(t *testing.T) {
	for name, list := range walkKinds {
		l := list()
		most := ghadapter.MaxPages*ghadapter.PerPage - 1
		if l.gitlab {
			most = gladapter.MaxPages * gladapter.PerPage
		}
		for over, whole := range map[int]bool{-1: true, 0: true, 1: false, 20: false, 100: false, 500: false} {
			size := most + over
			l = list()
			l.open = newestFirst(size)
			got, err := readOpen(l)
			if whole && (err != nil || len(got) != size) || !whole && (got != nil || !adapters.IsTruncated(err)) {
				t.Errorf("%s: %d open: %d issues and %v, want the whole list: %v", name, size, len(got), err, whole)
			}
		}
	}
}

// A page that was cut off and says that more follows is read on from where its rows ended.
// regression: class open-walk
func TestOpenWalkReadsOnAfterAPageThatWasCutOff(t *testing.T) {
	for name, list := range walkKinds {
		l := list()
		l.open, l.cutAt = newestFirst(450), 2
		got, err := readOpen(l)
		if err != nil {
			t.Fatal(err)
		}
		if why := lost(got, newestFirst(450)); why != "" {
			t.Errorf("%s: %s", name, why)
		}
	}
}

// A list whose pages never join on to each other is an error, soon, and no shorter list.
// regression: class open-walk
func TestOpenWalkThatNeverJoinsIsAnError(t *testing.T) {
	for name, list := range walkKinds {
		t.Run(name, func(t *testing.T) {
			l := list()
			l.open = newestFirst(250)
			next := 250
			l.between = func(l *movingList, _ int) { // a wholly different list each time
				for range l.open {
					next++
				}
				for i := range l.open {
					l.open[i] = next - i
				}
			}
			got, err := readOpen(l)
			if l.cursors {
				return // a cursor needs no join
			}
			// Each time the walk is back at the start of the list, a page counts and the next does not.
			if err == nil || got != nil || !strings.Contains(err.Error(), "could-not-check") {
				t.Fatalf("got %d issues and %v in %d requests, want no list and a could-not-check", len(got), err, l.asked)
			}
		})
	}
	l := &movingList{gitlab: true, open: newestFirst(250), samePage: true}
	var moved *adapters.MovedError
	if got, err := readOpen(l); got != nil || !errors.As(err, &moved) || l.asked > 20 {
		t.Fatalf("got %d issues and %v in %d requests, want no list and a MovedError within 20", len(got), err, l.asked)
	}
}
