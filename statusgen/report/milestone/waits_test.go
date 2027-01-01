package milestone

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	names = "schema: graph-repos-v1\ncell: c\nself: %s\nrepos:\n  one: {repo: o/one}\n  uno: {repo: o/one}\n  two: {repo: o/two}\n  dos: {repo: o/two}\n  three: {repo: o/three}\n  lost: {repo: o/lost}\n  veiled: {repo: null, unpublished: true}\n"
	asks  = "reader-requirements: {schema: reader-requirements-v1, required: [{operation: syntax, schemas: [milestone-v1], semantics: []}]}\n"
	open  = "o/one:public,o/two:public,o/three:public,o/lost:public"
)

// place writes a repository into dir. Each line of streams is "s/01 todo < what it waits for", "s:m-01@1 < what
// it waits for", "s", a stream that keeps no milestones, or "=x=>y", which changes the register.
func place(t *testing.T, dir, self string, lines ...string) {
	t.Helper()
	pages, rows := map[string]string{"docs/streams/graph-repos.yaml": fmt.Sprintf(names, self)}, map[string]string{}
	silent := map[string]bool{}
	for _, l := range lines {
		if edit, is := strings.CutPrefix(l, "="); is {
			from, to, _ := strings.Cut(edit, "=>")
			pages["docs/streams/graph-repos.yaml"] = strings.Replace(pages["docs/streams/graph-repos.yaml"], from, to, 1)
			continue
		}
		head, tail, _ := strings.Cut(l, " <")
		var works, miles []string
		for _, x := range strings.Fields(tail) {
			if strings.Contains(x, "m-") {
				miles = append(miles, fmt.Sprintf("%q", x))
			} else {
				works = append(works, fmt.Sprintf("%q", x))
			}
		}
		work, mile := strings.Join(works, ", "), strings.Join(miles, ", ")
		covers := strings.NewReplacer(`"`, "", "[]", "").Replace(work)
		if covers == "" {
			covers = "—"
		}
		if at, status, isBrief := strings.Cut(head, " "); isBrief {
			stream, num, _ := strings.Cut(at, "/")
			rows[stream] += fmt.Sprintf("| %s | x | 1 | M | %s | | |\n", num, status)
			pages["docs/streams/"+stream+"/brief-"+num+"-x.md"] = "---\nschema: brief-v4\nversion: 2\nbrief: c:" + self + ":" + stream + ":b-" + num + "\ntitle: T\ndepends: [" + work + "]\nrequires-milestones: [" + mile + "]\n---\n# x\n"
		} else if stream, id, isMile := strings.Cut(head, ":"); isMile {
			num, version, _ := strings.Cut(id, "@")
			rows[stream] += ""
			pages["docs/streams/"+stream+"/milestones/"+num+"-v"+version+".md"] = "---\nschema: milestone-v1\nmilestone: c:" + self + ":" + stream + ":" + num + "\ncontract-version: " + version +
				"\ntitle: It works\nowner: ann\nsources: [docs/spec.md]\ncontributes: [" + work + "]\nrequires-milestones: [" + mile + "]\n---\n" +
				"## Outcome\nx\n## Supported scope\nx\n## Acceptance\n| ID | Condition |\n|---|---|\n| C01 | x |\n## Coverage\n| Criterion | Contributors | Evidence |\n|---|---|---|\n| C01 | " + covers + " | — |\n## Prerequisites\nx\n## Acceptance authority\nx\n## Change and open decisions\nx\n"
		} else {
			rows[head], silent[head] = "", true
		}
	}
	for s, table := range rows {
		opt := asks
		if silent[s] {
			opt = ""
		}
		pages["docs/streams/"+s+"/README.md"] = "---\nstream: " + s + "\nstatus: active\npriority: P1\n" + opt + "---\n# s\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n" + table
	}
	for p, text := range pages {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func waitsOf(t *testing.T, dir, roster string) *Waits {
	t.Helper()
	tr, err := tree.Load(context.Background(), tree.Options{Root: dir, Repo: "o/one", Env: []string{"ASSAY_ALLOWED_REPOS=" + roster}})
	if err != nil {
		t.Fatal(err)
	}
	return NewWaits(tr)
}

// What a brief waits for is looked up in the repository that owns it. What waits for itself is refused, on
// whatever way it comes back, and what cannot be read is unknown: neither ever lets work start.
func TestMilestonesNextDoor(t *testing.T) {
	type repos = map[string][]string
	accepted := func(m string) string { return "unknown whether " + m + " was accepted could not be checked" }
	for name, c := range map[string]struct {
		repos       repos
		ref         string
		roster      string
		board, lint string
	}{
		"all is done here":                {repos{"one": {"a/01 done", "a:m-01@1 < a:b-01@2"}}, "a:m-01@1", open, accepted("a:m-01@1"), "pass "},
		"a brief is left here":            {repos{"one": {"a/01 todo", "a:m-01@1 < a:01"}}, "one:a:m-01@1", open, "fail a/01 is todo", "pass "},
		"all is done there":               {repos{"two": {"b/01 done", "b:m-01@1 < b:01"}}, "two:b:m-01@1", open, accepted("two:b:m-01@1"), "pass "},
		"a brief is left there":           {repos{"two": {"b/01 verified", "b:m-01@1 < b:01"}}, "two:b:m-01@1", open, "fail two:b/01 is verified", "pass "},
		"under its other name":            {repos{"two": {"b/01 todo", "b:m-01@1 < b:01"}}, "c:dos:b:m-01@1", open, "fail two:b/01 is todo", "pass "},
		"one that it needs is not":        {repos{"two": {"b/01 todo", "b:m-01@1 < b:m-02@1", "b:m-02@1 < b:01"}}, "two:b:m-01@1", open, "fail two:b/01 is todo", "pass "},
		"another version":                 {repos{"two": {"b:m-01@1", "b:m-01@3"}}, "two:b:m-01@2", open, "unknown there is no record of two:b:m-01@2: no m-01-<name>.md with contract-version 2 in docs/streams/b/milestones", "fail there is no record of two:b:m-01@2: no m-01-<name>.md with contract-version 2 in docs/streams/b/milestones"},
		"another version of a brief":      {repos{"two": {"b/01 done", "b:m-01@1 < b:b-01@1"}}, "two:b:m-01@1", open, "unknown version 1 of two:b/01 is asked for, and it has version 2", "unknown version 1 of two:b/01 is asked for, and it has version 2"},
		"a needed version is missing":     {repos{"one": {"a:m-01@1 < two:b:m-01@2"}, "two": {"b:m-01@1"}}, "a:m-01@1", open, "unknown there is no record of two:b:m-01@2: no m-01-<name>.md with contract-version 2 in docs/streams/b/milestones", "unknown there is no record of two:b:m-01@2: no m-01-<name>.md with contract-version 2 in docs/streams/b/milestones"},
		"a stream without milestones":     {repos{"two": {"b"}}, "two:b:m-01@1", open, "unknown there is no record of two:b:m-01@1: the README of its stream does not ask for milestone-v1 under reader-requirements, so no record there counts", "fail there is no record of two:b:m-01@1: the README of its stream does not ask for milestone-v1 under reader-requirements, so no record there counts"},
		"no such stream":                  {repos{"two": {"b"}}, "two:z:m-01@1", open, "unknown there is no record of two:z:m-01@1: no such stream", "fail there is no record of two:z:m-01@1: no such stream"},
		"no checkout":                     {nil, "lost:b:m-01@1", open, "unknown alias lost could not be followed: no checkout of it could be read next to this one", ""},
		"it is another's checkout":        {repos{"two": {"b:m-01@1", "=self: two=>self: three"}}, "two:b:m-01@1", open, "unknown alias two could not be followed: its own docs/streams/graph-repos.yaml calls it something else", ""},
		"its checkout is of another cell": {repos{"two": {"b/01 todo", "b:m-01@1 < b:01", "=cell: c=>cell: d"}}, "two:b:m-01@1", open, "unknown alias two could not be followed: its own docs/streams/graph-repos.yaml calls it something else", ""},
		"an alias that means two things": {repos{"one": {"=o/three=>o/drei"}, "two": {"b/01 todo < three:c:m-01@1", "b:m-01@1 < b:01"}, "drei": {"c:m-01@1"}}, "two:b:m-01@1", open, "fail two:b/01 is todo",
			"unknown alias three does not mean one repository everywhere"},
		"an alias that they don't list": {repos{"two": {"b/01 todo < three:c:m-01@1", "b:m-01@1 < b:01", "=  three: {repo: o/three}\n=>"}, "three": {"c:m-01@1"}}, "two:b:m-01@1", open, "fail two:b/01 is todo",
			"unknown alias three is not in docs/streams/graph-repos.yaml"},
		"a brief that waits for an issue": {repos{"two": {"b/01 todo < #4", "b:m-01@1 < b:01"}}, "two:b:m-01@1", open, "fail two:b/01 is todo", "unknown #4 is not a brief or a milestone"},
		"nobody publishes its name":       {nil, "veiled:b:m-01@1", open, "unknown alias veiled could not be followed: docs/streams/graph-repos.yaml does not publish which repository it is", ""},
		"nobody says that it may be seen": {repos{"two": {"b/01 todo", "b:m-01@1 < b:01"}}, "two:b:m-01@1", "o/one:public,o/two:private",
			"unknown alias two could not be followed: nothing here says that readers of this repository may see it", ""},
		"seen from a private one": {repos{"two": {"b/01 todo", "b:m-01@1 < b:01"}}, "two:b:m-01@1", "o/one:private,o/two:private", "fail two:b/01 is todo", "pass "},
		"a hidden one between": {repos{"one": {"a:m-01@1 < two:b:m-01@1"}, "two": {"b:m-01@1 < one:a:m-01@1"}}, "a:m-01@1", "o/one:public,o/two:private",
			"unknown alias two could not be followed: nothing here says that readers of this repository may see it", ""},
		"another cell": {nil, "d:two:b:m-01@1", open, "unknown it is in another cell", ""},

		"two wait for each other":             {repos{"one": {"a:m-01@1 < two:b:m-01@1"}, "two": {"b:m-01@1 < one:a:m-01@1"}}, "a:m-01@1", open, "fail a:m-01@1 waits for itself", ""},
		"the same under other names":          {repos{"one": {"a:m-01@1 < dos:b:m-01@1"}, "two": {"b:m-01@1 < uno:a:m-01@1"}}, "two:b:m-01@1", open, "fail two:b:m-01@1 waits for itself", ""},
		"three in a circle":                   {repos{"one": {"a:m-01@1 < two:b:m-01@1"}, "two": {"b:m-01@1 < three:c:m-01@1"}, "three": {"c:m-01@1 < one:a:m-01@1"}}, "a:m-01@1", open, "fail a:m-01@1 waits for itself", ""},
		"through the briefs":                  {repos{"one": {"a/01 todo < two:b:m-01@1", "a:m-01@1 < a:01"}, "two": {"b/01 todo < b/02", "b/02 todo < one:a:m-01@1", "b:m-01@1 < b:01"}}, "a:m-01@1", open, "fail a:m-01@1 waits for itself", ""},
		"the same, and that work is done":     {repos{"one": {"a/01 todo < two:b:m-01@1", "a:m-01@1 < a:01"}, "two": {"b/01 todo < b/02", "b/02 done < one:a:m-01@1", "b:m-01@1 < b:01"}}, "a:m-01@1", open, "fail a/01 is todo", "pass "},
		"two of theirs":                       {repos{"two": {"b:m-01@1 < b:m-02@1", "b:m-02@1 < three:c:m-01@1"}, "three": {"c:m-01@1 < two:b:m-02@1"}}, "two:b:m-01@1", open, "fail two:b:m-02@1 waits for itself", ""},
		"the same numbers in two that do not": {repos{"one": {"a/01 todo < two:a:m-01@1", "a:m-01@1 < a:01"}, "two": {"a/01 todo", "a:m-01@1 < a:01"}}, "a:m-01@1", open, "fail a/01 is todo", "pass "},
		"another version is no circle":        {repos{"one": {"a:m-01@1", "a:m-01@2 < two:b:m-01@1"}, "two": {"b:m-01@1 < one:a:m-01@1"}}, "a:m-01@2", open, accepted("a:m-01@1"), "pass "},
	} {
		dir := t.TempDir()
		place(t, filepath.Join(dir, "one"), "one", c.repos["one"]...)
		for r, lines := range c.repos {
			place(t, filepath.Join(dir, r), r, lines...)
		}
		if c.lint == "" {
			c.lint = c.board
		}
		w := waitsOf(t, filepath.Join(dir, "one"), c.roster)
		is, why := w.State(c.ref)
		if got := is.String() + " " + why; got != c.board {
			t.Errorf("%s: the board says %q, want %q", name, got, c.board)
		}
		is, why = w.Look(c.ref)
		if got := is.String() + " " + why; got != c.lint {
			t.Errorf("%s: the lint says %q, want %q", name, got, c.lint)
		}
	}
}

// An acceptance counts for the full reference alone. Next door it does not let work start yet: that repository is
// read without the list of its files, so nobody knows whether the sources of its milestone are there.
// regression: #6114
func TestAcceptedNextDoor(t *testing.T) {
	const two = "c:two:b:m-01@1"
	for name, c := range map[string]struct {
		one, two       []string
		accepted, want string
	}{
		"accepted":                {nil, []string{"b/01 done", "b:m-01@1 < b:01"}, two, `unknown the records of two:b:m-01@1 could not all be read: milestones/m-01-v1.md: source "docs/spec.md": repository tree unavailable; provenance unknown`},
		"and its work is open":    {nil, []string{"b/01 todo", "b:m-01@1 < b:01"}, two, "fail two:b/01 is todo"},
		"only the one here was":   {[]string{"b:m-01@1"}, []string{"b:m-01@1"}, "c:one:b:m-01@1", "unknown whether two:b:m-01@1 was accepted could not be checked"},
		"it needs one that isn't": {[]string{"a:m-01@1"}, []string{"b:m-01@1 < one:a:m-01@1"}, two, "unknown whether a:m-01@1 was accepted could not be checked"},
	} {
		dir := t.TempDir()
		place(t, filepath.Join(dir, "one"), "one", c.one...)
		place(t, filepath.Join(dir, "two"), "two", c.two...)
		w := waitsOf(t, filepath.Join(dir, "one"), open)
		w.Accepted = map[string]Acceptance{c.accepted: {State: "accepted"}}
		is, why := w.State("two:b:m-01@1")
		if got := is.String() + " " + why; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestMilestonesHere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "one")
	place(t, dir, "one", "a:m-01@1 < a:m-02@1", "a:m-02@1 < a:m-01@1", "a:m-03@1 < a:m-01@1", "b")
	w := waitsOf(t, dir, open)
	var got []string
	for _, s := range w.own.t.Streams {
		got = append(got, w.Circles(s)...)
	}
	if want := []string{"a:m-01@1", "a:m-02@1"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	for ref, want := range map[string]string{"a:m-01": "not a versioned milestone reference", "a/01": "not a versioned milestone reference", "nobody:a:m-01@1": "alias nobody is not in docs/streams/graph-repos.yaml"} {
		if is, why := w.State(ref); is.String() != "unknown" || why != want {
			t.Errorf("%s: %s %q, want %q", ref, is, why, want)
		}
	}
	// a page that is refused is named, and one that cannot be read leaves it open whether there is a record
	for file, want := range map[string]string{"m-04-x.md": "fail there is no record of a:m-04@1: no m-04-<name>.md with contract-version 1 in docs/streams/a/milestones; milestones/m-04-x.md: ", "M4.md": "unknown the records of a:m-04@1 could not be read: milestones/M4.md: "} {
		p := filepath.Join(dir, "docs/streams/a/milestones", file)
		if err := os.WriteFile(p, []byte("---\nschema: milestone-v1\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		is, why := waitsOf(t, dir, open).Look("a:m-04@1")
		if got := is.String() + " " + why; !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(dir, "docs/streams/graph-repos.yaml")); err != nil {
		t.Fatal(err)
	}
	w = waitsOf(t, dir, open)
	if is, why := w.Look("a:m-01@1"); is.String() != "unknown" || !strings.Contains(why, "no docs/streams/graph-repos.yaml") || len(w.Circles(w.own.t.Streams[0])) > 0 {
		t.Errorf("without the register: %s %q", is, why)
	}
}
