package convert_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
)

// brought is a repository to which the page of demo/01 came after its work, with a check changed. It was
// on a branch before, and in another repository. The commits are of those, then of a later one on the branch.
// Here are files that the work found, made of the page. They go again before the work, after it, or with
// the change that brings the page ("swap").
func brought(t *testing.T, here map[string]func(string) string, when string) (root, far, branch, there, late string) {
	const file, away = "docs/streams/demo/brief-01-a.md", "docs/streams/old/brief-07-a.md"
	root = demo(t, "\n")
	far = t.TempDir()
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	save := func(dir, path, text, title string) string {
		at = at.Add(time.Minute)
		t.Setenv("GIT_AUTHOR_DATE", at.Format(time.RFC3339))
		t.Setenv("GIT_COMMITTER_DATE", at.Format(time.RFC3339))
		p := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, dir, "git", "add", "-A")
		run(t, dir, "git", "-c", "user.name=w", "-c", "user.email=w@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", title)
		return strings.TrimSpace(run(t, dir, "git", "rev-parse", "HEAD"))
	}
	run(t, root, "git", "remote", "add", "origin", "https://github.com/o/n.git")
	run(t, far, "git", "init", "-q")
	run(t, far, "git", "remote", "add", "origin", "https://github.com/o/far.git")
	there = save(far, away, string(raw), "the page")
	if err := os.Remove(filepath.Join(root, file)); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "checkout", "-q", "--orphan", "fresh")
	save(root, "notes.txt", "x\n", "no page yet")
	run(t, root, "git", "checkout", "-q", "-b", "side")
	branch = save(root, file, string(raw), "the page")
	run(t, root, "git", "checkout", "-q", "-")
	for p, made := range here {
		save(root, p, made(string(raw)), "something of its number")
	}
	clear := func() {
		for p := range here {
			if err := os.Remove(filepath.Join(root, p)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if when == "before" {
		clear()
		save(root, "notes.txt", "y\n", "away with it")
	}
	save(root, "code.go", "package x\n", "the work (#8)\n\nBrief: demo/01")
	run(t, root, "git", "checkout", "-q", "side")
	late = save(root, "later.txt", "x\n", "later")
	run(t, root, "git", "checkout", "-q", "-")
	if when != "before" {
		clear()
	}
	if when == "" {
		save(root, "notes.txt", "y\n", "away with it")
	}
	save(root, file, strings.ReplaceAll(string(raw), demoCommand, demoCommand+" -v"), "the page comes")
	return root, far, branch, there, late
}

func TestEarlierPages(t *testing.T) {
	root, clone, branch, there, late := brought(t, nil, "")
	from := map[string]string{"o/far": clone}
	now := load(t, root).ByID["demo/01"]
	c := now.Checks[0]
	before := c
	before.Run = strings.TrimSuffix(c.Run, " -v")
	here := convert.Earlier{Repo: "n", Brief: "demo/01", From: "o/n", Commit: branch, Page: "docs/streams/demo/brief-01-a.md", Reader: "agent two", Pushed: "2020-01-02T10:00:00Z", Evidence: "it is the branch of the page"}
	far := here
	far.From, far.Commit, far.Page = "o/far", there, "docs/streams/old/brief-07-a.md"
	list := []convert.Compared{{Repo: "n", Brief: "demo/01", Revision: now.Revision, Check: c.ID, Before: before.Asked(), Today: c.Asked(), After: c.Asked()}}
	type doing = func(e *convert.Earlier)
	for name, x := range map[string]struct {
		of    convert.Earlier
		do    doing
		twice bool
		stops bool
	}{
		"on a branch":                  {of: here},
		"in another repository":        {of: far},
		"of another board":             {of: here, do: func(e *convert.Earlier) { e.Repo = "far" }, stops: true}, // then the comparison fits nothing
		"a commit after the work":      {of: here, do: func(e *convert.Earlier) { e.Commit = late }, stops: true},
		"no such commit":               {of: here, do: func(e *convert.Earlier) { e.Commit = strings.Repeat("a", 40) }, stops: true},
		"half a hash":                  {of: here, do: func(e *convert.Earlier) { e.Commit = e.Commit[:12] }, stops: true},
		"the page is not in it":        {of: here, do: func(e *convert.Earlier) { e.Page = "docs/streams/demo/brief-01-b.md" }, stops: true},
		"the page of another brief":    {of: here, do: func(e *convert.Earlier) { e.Page = "docs/streams/demo/brief-02-b.md" }, stops: true},
		"it is in the other one":       {of: far, do: func(e *convert.Earlier) { e.From = "o/n" }, stops: true},
		"which is not in the other":    {of: far, do: func(e *convert.Earlier) { e.Page = "docs/streams/old/brief-08-a.md" }, stops: true},
		"no clone of the other":        {of: far, do: func(e *convert.Earlier) { e.From = "o/gone" }, stops: true},
		"its reader is told freely":    {of: here, do: func(e *convert.Earlier) { e.Reader = "agent two, twice" }, stops: true},
		"nobody asked the forge":       {of: here, do: func(e *convert.Earlier) { e.Pushed = "" }, stops: true},
		"it came there later":          {of: far, do: func(e *convert.Earlier) { e.Pushed = "2999-01-02T10:00:00Z" }, stops: true},
		"read by nobody":               {of: here, do: func(e *convert.Earlier) { e.Reader = " " }, stops: true},
		"its reader tells where":       {of: far, do: func(e *convert.Earlier) { e.Reader = "agent far" }, stops: true},
		"or at which commit":           {of: far, do: func(e *convert.Earlier) { e.Reader = "agent " + there[:7] }, stops: true},
		"without evidence":             {of: here, do: func(e *convert.Earlier) { e.Evidence = "" }, stops: true},
		"of no brief":                  {of: here, do: func(e *convert.Earlier) { e.Brief = "demo/77" }, stops: true},
		"of a brief without such work": {of: here, do: func(e *convert.Earlier) { e.Brief = "demo/02" }, stops: true},
		"twice":                        {of: here, twice: true, stops: true},
	} {
		e := x.of
		if x.do != nil {
			x.do(&e)
		}
		pages := []convert.Earlier{e}
		if x.twice {
			pages = append(pages, e)
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Earlier: pages, From: from, Compared: list})
		if (err != nil) != x.stops {
			t.Errorf("%s: %v", name, err)
		} else if err == nil {
			i := slices.IndexFunc(rep.Altered, func(a convert.Altered) bool { return a.Brief == "demo/01" })
			if i < 0 || rep.Altered[i].Since != 1 || rep.Altered[i].Brought != 0 || rep.Altered[i].Why != "" || len(rep.Accepted) != 1 || len(rep.Earlier) != 1 {
				t.Errorf("%s: %+v %v %v", name, rep.Altered, rep.Accepted, rep.Earlier)
			}
		}
	}

	// What is written of another repository says neither which it is nor where in it the page was.
	rep, err := convert.Run(context.Background(), root, convert.Options{Earlier: []convert.Earlier{far}, From: from, Compared: list})
	if err != nil {
		t.Fatal(err)
	}
	b := load(t, root).ByID["demo/01"]
	var got []*fact.Earlier
	for _, e := range b.Events {
		if e.Approval != nil && e.Approval.Earlier != nil {
			got = append(got, e.Approval.Earlier)
		}
	}
	if len(got) != 1 || got[0].Checks[c.ID] != before.Asked() || got[0].Reader != "agent two" || got[0].Commit+got[0].Page != "" {
		t.Errorf("%+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(root, "docs/streams/demo/records/01/import.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{there, there[:9], "o/far", "streams/old", "brief-07", far.Evidence} {
		if strings.Contains(string(raw), word) || strings.Contains(rep.String(), word) {
			t.Errorf("%q is told", word)
		}
	}
}

// Whatever says that it is the page of the brief, or has its place, was the page if it was here at all.
func TestAnyFormOfThePageHereCounts(t *testing.T) {
	const page = "docs/streams/demo/brief-01-a.md"
	schema := func(s string) string { return strings.Replace(s, "schema: brief-v2\n", "", 1) }
	loose := func(s string) string { return strings.Replace(schema(s), "brief: demo/01", "Brief : 'demo/1'", 1) }
	only := func(s string) func(string) string { return func(string) string { return s } }
	for name, c := range map[string]struct {
		files map[string]func(string) string
		when  string
		stops bool
	}{
		"nothing":                     {},
		"another brief":               {map[string]func(string) string{"docs/streams/demo/brief-011-a.md": only("---\nschema: brief-v2\nbrief: demo/011\n---\n# K\n")}, "", false},
		"no schema":                   {map[string]func(string) string{page: schema}, "", true},
		"two of its number":           {map[string]func(string) string{page: strings.Clone, "docs/streams/demo/brief-01-b.md": strings.Clone}, "", true},
		"no text at all":              {map[string]func(string) string{page: only("x\n")}, "", true},
		"another folder, by its id":   {map[string]func(string) string{"notes/plan.md": strings.Clone}, "", true},
		"another folder, loosely":     {map[string]func(string) string{"notes/plan.MD": loose}, "", true},
		"taken away long before":      {map[string]func(string) string{page: schema}, "before", true},
		"elsewhere and taken away":    {map[string]func(string) string{"notes/plan.md": schema}, "before", true},
		"another stream, and gone":    {map[string]func(string) string{"docs/streams/old/brief-03-a.md": only("---\nschema: brief-v2\nbrief: old/03\n---\n# K\n")}, "", false},
		"its page under another name": {map[string]func(string) string{"docs/streams/old/brief-03-a.md": only("---\nschema: brief-v2\nbrief: old/03\n---\n# K\n")}, "swap", true},
	} {
		root, clone, _, there, _ := brought(t, c.files, c.when)
		_, err := convert.Run(context.Background(), root, convert.Options{Dry: true, From: map[string]string{"o/far": clone}, Earlier: []convert.Earlier{
			{Repo: "n", Brief: "demo/01", From: "o/far", Commit: there, Page: "docs/streams/old/brief-07-a.md", Reader: "agent two", Pushed: "2020-01-02T10:00:00Z", Evidence: "x"}}})
		if (err != nil) != c.stops {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAnEarlierPageNeedsAReview(t *testing.T) {
	dir := t.TempDir()
	e := convert.Earlier{Repo: "n", Brief: "demo/01", From: "o/n", Commit: strings.Repeat("a", 40), Page: "p", Reader: "agent two", Pushed: "2020-01-02T10:00:00Z", Evidence: "x"}
	other := e
	other.Commit = strings.Repeat("b", 40)
	type verdict struct {
		Verdict string          `json:"verdict"`
		Entry   convert.Earlier `json:"entry"`
	}
	save := func(name string, v any) string {
		raw, err := json.Marshal(v)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), raw, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		return filepath.Join(dir, name)
	}
	list := save("list.json", []convert.Earlier{e})
	for name, x := range map[string]struct {
		said []verdict
		ok   bool
	}{
		"let through":        {[]verdict{{"ok", e}}, true},
		"refused":            {[]verdict{{"no", e}}, false},
		"both":               {[]verdict{{"ok", e}, {"no", e}}, false},
		"it was another one": {[]verdict{{"ok", other}}, false},
		"nobody":             {[]verdict{}, false},
	} {
		if out, err := convert.ReadEarlier(list + "=" + save("review.json", x.said)); (err == nil) != x.ok || x.ok && len(out) != 1 {
			t.Errorf("%s: %v %v", name, out, err)
		}
	}
	if _, err := convert.ReadEarlier(list); err == nil {
		t.Error("no review")
	}
}
