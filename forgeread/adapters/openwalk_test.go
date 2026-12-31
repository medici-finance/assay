package adapters_test

import (
	"context"
	"encoding/json"
	"errors"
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
}

func (l *movingList) close(n int) {
	l.open = slices.DeleteFunc(l.open, func(x int) bool { return x == n })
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
	pg := adapters.Page{Body: raw, More: to < len(l.open)}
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

// An item that closes between two pages moves the first item of the next page onto the page already read.
// regression: class open-walk
func TestOpenWalkKeepsAnIssueWhenAnotherClosesMidWalk(t *testing.T) {
	for name, list := range walkKinds {
		for _, closed := range []struct {
			what string
			pull bool
		}{{"an issue", false}, {"a pull request", true}} {
			if closed.pull && name == "gitlab" {
				continue // its changes are another listing
			}
			t.Run(name+"/"+closed.what, func(t *testing.T) {
				l := list()
				l.open = newestFirst(250)
				l.pulls = map[int]bool{240: closed.pull}
				l.between = func(l *movingList, asked int) {
					if asked == 2 {
						l.close(240)
					}
				}
				got, err := readOpen(l)
				if err != nil {
					t.Fatal(err)
				}
				times := map[int]int{}
				for _, is := range got {
					times[is.Number]++
				}
				for n := 1; n <= 250; n++ {
					if n != 240 && times[n] != 1 {
						t.Errorf("open issue %d is in the listing %d times", n, times[n])
					}
				}
				want := map[bool]int{true: 3, false: 9}[l.cursors] // the pass that lost 240, and two that agree
				if l.asked != want {
					t.Errorf("%d requests, want %d", l.asked, want)
				}
			})
		}
	}
}

// A new issue moves the others the other way: one is sent twice.
// regression: class open-walk
func TestOpenWalkGivesAnIssueOnceWhenAnotherOpensMidWalk(t *testing.T) {
	for name, list := range walkKinds {
		t.Run(name, func(t *testing.T) {
			l := list()
			l.open = newestFirst(250)
			l.between = func(l *movingList, asked int) {
				if asked == 2 {
					l.open = append([]int{251}, l.open...)
				}
			}
			got, err := readOpen(l)
			if err != nil {
				t.Fatal(err)
			}
			times := map[int]int{}
			for _, is := range got {
				times[is.Number]++
			}
			for n := 1; n <= 250; n++ {
				if times[n] != 1 {
					t.Errorf("open issue %d is in the listing %d times", n, times[n])
				}
			}
		})
	}
}

// regression: class open-walk
func TestOpenWalkCost(t *testing.T) {
	for name, list := range walkKinds {
		for size, pages := range map[int]int{0: 1, 99: 1, 250: 3, 1751: 18} {
			l := list()
			l.open = newestFirst(size)
			got, err := readOpen(l)
			want := pages
			if pages > 1 && !l.cursors {
				want = 2 * pages
			}
			if err != nil || len(got) != size || l.asked != want {
				t.Errorf("%s: %d open: %d issues in %d requests (%v), want %d requests", name, size, len(got), l.asked, err, want)
			}
		}
	}
}

// regression: class open-walk
func TestOpenWalkThatNeverSettlesIsAnError(t *testing.T) {
	for name, list := range walkKinds {
		t.Run(name, func(t *testing.T) {
			l := list()
			l.open = newestFirst(250)
			l.between = func(l *movingList, _ int) { l.close(l.open[0]) }
			got, err := readOpen(l)
			if l.cursors {
				if err != nil || len(got) < 247 {
					t.Fatalf("a walk by cursor needs no second pass: %d issues, %v", len(got), err)
				}
				return
			}
			var moved *adapters.MovedError
			if got != nil || !errors.As(err, &moved) || !strings.Contains(err.Error(), "could-not-check") {
				t.Fatalf("got %d issues and %v, want no list and a could-not-check", len(got), err)
			}
		})
	}
}
