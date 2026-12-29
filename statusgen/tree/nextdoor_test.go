package tree

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// nextDoors are a repository with the briefs a/01 to a/09 that is private, and a public one beside it.
func nextDoors(t *testing.T, briefs map[string]string) (here, there repo) {
	here = newRepo(t)
	var rows []string
	for id, status := range briefs {
		num := strings.TrimPrefix(id, "a/")
		rows = append(rows, "| "+num+" | [T "+id+"](brief-"+num+".md) | 1 | M | "+status+" | | |")
		here.write("docs/streams/a/brief-"+num+".md", briefText(id, ""))
	}
	slices.Sort(rows)
	here.stream("a", rows...)
	here.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nself: self\nrepos: {self: {repo: o/n}, far: {repo: o/far}}\n")
	here.git("remote", "add", "origin", "https://github.com/o/n.git")
	here.commit("the board")
	there = newRepo(t)
	there.git("remote", "add", "origin", "https://github.com/o/far.git")
	there.write("x", "x")
	there.commit("start")
	t.Setenv("DESK_ROOTS", "o/far="+there.dir)
	return here, there
}

var private = []string{ReposKey + "=o/n:private,o/far:private"}

func nextDoor(r repo, env []string) (ids string, unread []string) {
	found, unread := r.load(Options{Env: env}).NextDoor()
	var out []string
	for _, id := range slices.Sorted(maps.Keys(found)) {
		out = append(out, string(id))
	}
	return strings.Join(out, " "), unread
}

func TestWorkThatLandedNextDoor(t *testing.T) {
	for name, c := range map[string]struct {
		status, message, file, want string
	}{
		"in the title":                      {message: "feat(x): a thing (a/01) (#9)", want: "a/01"},
		"in the title, with the repository": {message: "feat: self:a:01 (#9)", want: "a/01"},
		"in the trailer":                    {message: "feat: a thing (#9)\n\nIt does a thing.\n\nBrief: a/01", want: "a/01"},
		"in the trailer above another":      {message: "feat: a thing\n\nBrief: self:a:01\n\nCo-authored-by: A <a@b.c>", want: "a/01"},
		"in the title of a merge":           {message: "Merge pull request #9 from o/x\n\nfeat: a thing (a/01)", want: "a/01"},
		"in the branch":                     {message: "Merge pull request #9 from o/feat/n--a--01", want: "a/01"},
		"in the branch, another's":          {message: "Merge pull request #9 from o/feat/far--a--01"},
		"only in a sentence":                {message: "feat: a thing (#9)\n\nAs a/01 says, and like a/01."},
		"a longer number":                   {message: "feat: a thing (a/011) (#9)"},
		"another stream":                    {message: "feat: a thing (b-a/01) (#9)"},
		"another repository":                {message: "feat: a thing (#9)\n\nBrief: far:a:01"},
		"it is in work":                     {status: "in-progress", message: "feat: a thing (a/01)", want: "a/01"},
		"it is delivered here too":          {status: "implemented", message: "feat: a thing (a/01)"},
		"it is done":                        {status: "done", message: "feat: a thing (a/01)"},
		"only a board":                      {message: "docs: write a/01", file: "docs/streams/b/README.md"},
		"their own brief":                   {message: "feat: a thing (a/01)\n\nBrief: a/01", file: "docs/streams/a/brief-01-other.md"},
	} {
		here, there := nextDoors(t, map[string]string{"a/01": cmp.Or(c.status, "todo"), "a/02": "todo"})
		there.write("code.go", "package far\n")
		if c.file != "" {
			there.write(c.file, "x")
		}
		if name == "only a board" {
			there.git("clean", "-qf", "code.go")
		}
		there.commit(c.message)
		if got, unread := nextDoor(here, private); got != c.want || len(unread) > 0 {
			t.Errorf("%s: %q, want %q %q", name, got, c.want, unread)
		}
	}
}

// A merge speaks for the commits it holds, and one that has not landed says nothing.
func TestAMergeThatLandedNextDoor(t *testing.T) {
	here, there := nextDoors(t, map[string]string{"a/01": "todo", "a/02": "todo", "a/03": "todo"})
	there.git("checkout", "-q", "-b", "side")
	there.write("code.go", "package far\n")
	there.commit("one part")
	there.write("more.go", "package far\n")
	there.commit("the rest, like a/03 (a/03)")
	there.git("checkout", "-q", "-")
	there.git("merge", "-q", "--no-ff", "-m", "Merge pull request #9 from o/side\n\nfeat: a thing\n\nBrief: a/01", "side")
	there.git("checkout", "-q", "-b", "open")
	there.write("later.go", "package far\n")
	there.commit("feat: a thing (a/02)")
	there.git("checkout", "-q", "-")
	if got, unread := nextDoor(here, private); got != "a/01" || len(unread) > 0 {
		t.Errorf("%q %q", got, unread)
	}
}

// What the brief says itself of a change next door settles it, unless it says that this was all.
func TestWorkNextDoorThatTheBriefNames(t *testing.T) {
	for said, want := range map[string]string{
		`{in: "far#9", covers: partial}`:                                 "",
		`{in: "far#8", covers: partial}`:                                 "a/01",
		`{in: "far#9", covers: full}`:                                    "a/01",
		`{in: "far#9", covers: partial}, {in: "far#8", covers: partial}`: "",
	} {
		here, there := nextDoors(t, map[string]string{"a/01": "todo"})
		here.write("docs/streams/a/brief-01.md", briefText("a/01", "delivery: ["+said+"]\n"))
		there.write("code.go", "package far\n")
		there.commit("feat: a thing (a/01) (#9)")
		if got, _ := nextDoor(here, private); got != want {
			t.Errorf("%s: %q, want %q", said, got, want)
		}
	}
	here, there := nextDoors(t, map[string]string{"a/01": "todo"})
	there.write("code.go", "package far\n")
	merge := there.commit("feat: a thing (a/01) (#9)")
	for _, d := range []fact.Delivery{{Repo: "O/Far", PR: 9}, {Repo: "o/far", Merge: merge}} {
		tr := here.load(Options{Env: private})
		tr.ByID["a/01"].Tell(fact.Event{Kind: fact.KDelivery, Delivery: &d})
		if found, _ := tr.NextDoor(); len(found) > 0 {
			t.Errorf("it is on record as %+v: %v", d, found)
		}
	}
}

// Whatever an entry says beside it: one that is unpublished is not opened.
func TestAnUnpublishedNeighbourIsNotOpened(t *testing.T) {
	r := newRepo(t)
	for name, c := range map[string]struct{ entry, why string }{
		"published":   {"{repo: o/far}", "no checkout of it could be read next to this one"},
		"unpublished": {"{repo: o/far, unpublished: true}", "does not publish which repository it is"},
		"no name":     {"{unpublished: true}", "does not publish which repository it is"},
	} {
		r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nself: self\nrepos: {self: {repo: o/n}, far: "+c.entry+"}\n")
		if got, why := r.load(Options{Env: private}).NextTo("far"); got != nil || !strings.Contains(why, c.why) {
			t.Errorf("%s: %v %q", name, got, why)
		}
	}
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nself: self\nrepos: {self: {repo: o/n}, far: {repo: o/far}}\n")
	for here, want := range map[bool]string{false: notShown, true: "no checkout of it could be read next to this one"} {
		if _, why := r.load(Options{Here: here, Env: []string{ReposKey + "=o/n:public,o/far:private"}}).NextTo("far"); !strings.Contains(why, want) {
			t.Errorf("the answer stays here is %v: %q, want %q", here, why, want)
		}
	}
}

func TestWhatNobodyCouldReadNextDoor(t *testing.T) {
	here, there := nextDoors(t, map[string]string{"a/01": "todo"})
	there.write("code.go", "package far\n")
	there.commit("feat: a thing (a/01) (#9)")
	shallow, empty := filepath.Join(t.TempDir(), "far"), newRepo(t)
	there.git("clone", "-q", "--depth", "1", "file://"+there.dir, shallow)
	there.git("-C", shallow, "remote", "set-url", "origin", "https://github.com/o/far.git")
	empty.git("remote", "add", "origin", "https://github.com/o/far.git")
	for name, c := range map[string]struct {
		dir     string
		env     []string
		missing string // what the line has to say, or not to say
	}{
		"no clone":               {t.TempDir(), private, "o/far"},
		"a shallow clone":        {shallow, private, "o/far"},
		"a clone without a main": {empty.dir, private, "o/far"},
		"hidden":                 {there.dir, []string{ReposKey + "=o/n:public,o/far:private"}, ""},
		"nobody says":            {there.dir, nil, ""},
	} {
		t.Setenv("DESK_ROOTS", "o/far="+c.dir)
		got, unread := nextDoor(here, c.env)
		if got != "" || len(unread) != 1 || strings.Contains(unread[0], "o/far") != (c.missing != "") || strings.Contains(unread[0], c.dir) {
			t.Errorf("%s: %q %q", name, got, unread)
		}
	}

	// A change whose files are not there may hold work or not.
	gone := strings.TrimSpace(there.git("rev-parse", "HEAD^{tree}"))
	there.write("code.go", "package other\n")
	there.commit("feat: more")
	if err := os.Remove(filepath.Join(there.dir, ".git/objects", gone[:2], gone[2:])); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESK_ROOTS", "o/far="+there.dir)
	if got, unread := nextDoor(here, private); got != "" || len(unread) != 1 || !strings.Contains(unread[0], "o/far#9") {
		t.Errorf("without its files: %q %q", got, unread)
	}

	// With nothing left to do nobody looks next door.
	here, _ = nextDoors(t, map[string]string{"a/01": "done"})
	t.Setenv("DESK_ROOTS", "o/far="+shallow)
	if got, unread := nextDoor(here, private); got != "" || len(unread) > 0 {
		t.Errorf("all is done: %q %q", got, unread)
	}
	if found, unread := (&Tree{}).NextDoor(); found != nil || unread != nil {
		t.Error("a tree that nobody loaded has neighbours")
	}
}
