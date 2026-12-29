package forge

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReadLanded(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 11, n, 0, 0, 0, 0, time.UTC) }
	list := func(incomplete bool, prs ...string) string {
		return fmt.Sprintf(`{"schema":1,"repos":[{"repo":"acme/app","incomplete":%t,"changes":[%s]}]}`, incomplete, strings.Join(prs, ","))
	}
	pr := func(n, merged int) string {
		at := day(merged).Format(time.RFC3339)
		return fmt.Sprintf(`{"number":%d,"baseRef":"main","mergedAt":%q,"updatedAt":%q}`, n, at, at)
	}
	items := func(of ...string) string {
		return `{"schema":1,"items":[` + strings.Join(of, ",") + `],"partial":[{"repo":"acme/app","number":8,"reason":"gone\nfor good"}]}`
	}
	change := func(n, opened, merged int) string {
		return fmt.Sprintf(`{"repo":"acme/app","number":%d,"change":{"number":%d,"createdAt":%q,"mergedAt":%q,"mergeCommitSha":"m%d"}}`, n, n, day(opened).Format(time.RFC3339), day(merged).Format(time.RFC3339), n)
	}
	commits := func(n int, complete bool, dates ...string) string {
		return fmt.Sprintf(`{"repo":"acme/app","number":%d,"changeCommits":{"complete":%t,"commits":[{"authoredAt":"%s"}]}}`, n, complete, strings.Join(dates, `"},{"authoredAt":"`))
	}
	const early, late = "2026-11-02T00:00:00Z", "2026-11-04T01:00:00+01:00"
	two := list(false, pr(9, 7), pr(7, 6))
	both := items(change(7, 5, 6), change(9, 5, 7))
	seven, nine := Landed{7, "m7", day(4), day(5), day(6), ""}, Landed{9, "m9", day(2), day(5), day(7), ""}
	bare := nine
	bare.Began = time.Time{}
	for name, c := range map[string]struct {
		answers map[string]string
		want    []Landed
		unread  string
	}{
		"both":                   {map[string]string{"changes": two, "change": both, "change-commits": items(commits(7, true, late), commits(9, true, late, early))}, []Landed{seven, nine}, ""},
		"no list":                {map[string]string{"change": both}, nil, "refused"},
		"no pull request":        {map[string]string{"changes": two}, nil, "change: refused"},
		"no commits":             {map[string]string{"changes": two, "change": both}, nil, "change-commits: refused"},
		"too many commits":       {map[string]string{"changes": two, "change": both, "change-commits": items(commits(7, true, late), commits(9, false, early))}, []Landed{seven, bare}, ""},
		"one has no date":        {map[string]string{"changes": two, "change": both, "change-commits": items(commits(7, true, late), commits(9, true, early, ""))}, []Landed{seven, bare}, ""},
		"not the commits of one": {map[string]string{"changes": list(false, pr(8, 7), pr(7, 6)), "change": items(change(7, 5, 6), change(8, 5, 7)), "change-commits": items(commits(7, true, late))}, []Landed{seven, {8, "m8", time.Time{}, day(5), day(7), "gone for good"}}, ""},
		"one is not read":        {map[string]string{"changes": list(false, pr(8, 7), pr(7, 6)), "change": items(change(7, 5, 6)), "change-commits": items(commits(7, true, late))}, []Landed{seven}, "#8: gone for good"},
		"no branch is told":      {map[string]string{"changes": list(false, strings.Replace(pr(8, 7), "main", "", 1), pr(7, 6)), "change": items(change(7, 5, 6)), "change-commits": items(commits(7, true, late))}, []Landed{seven}, "#8: the list does not say when and into which branch it was merged"},
		"the list ends":          {map[string]string{"changes": list(true, pr(5, 5))}, nil, "only the 1 merged pull requests that changed last were read"},
		"it ends far back":       {map[string]string{"changes": list(true, pr(5, 5), pr(3, 2))}, nil, ""},
	} {
		var asked []string
		got, unread := ReadLanded(context.Background(), Need{Repo: "acme/app", Run: fake(&asked, c.answers)}, "main", day(3), func(n int) bool { return n == 5 })
		if !reflect.DeepEqual(got, c.want) || strings.Join(unread, "; ") != c.unread {
			t.Errorf("%s: %+v, unread %q", name, got, unread)
		}
	}
	if got, unread := ReadLanded(context.Background(), Need{}, "main", day(3), nil); got != nil || len(unread) != 1 {
		t.Errorf("without a repository: %v, unread %q", got, unread)
	}
}
