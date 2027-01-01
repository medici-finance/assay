package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func board2() *tree.Tree {
	s := &tree.Stream{Name: "alpha", Path: "docs/streams/alpha"}
	o := &tree.Stream{Name: "beta", Path: "docs/streams/beta"}
	t := &tree.Tree{Streams: []*tree.Stream{s, o}, ByID: map[fact.ID]*tree.Brief{}}
	t.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md"}, {ID: "DR-b", Path: "docs/streams/decisions/DR-b.md"}}
	s.Briefs = []*tree.Brief{
		{ID: "alpha/01", UUID: "one", Path: "docs/streams/alpha/brief-01-x.md", Stream: s, Design: "DR-a", Depends: []string{"alpha/02"},
			Files: []string{"docs/guide/", "docs/how.md", "docs/"}},
		{ID: "alpha/02", UUID: "two", Path: "docs/streams/alpha/brief-02-x.md", Stream: s}}
	o.Briefs = []*tree.Brief{{ID: "beta/01", Path: "docs/streams/beta/brief-01-x.md", Stream: o}}
	return t
}

func theBrief(id fact.ID, paths ...string) tree.Subject {
	s := tree.Subject{Paths: paths}
	if id != "" {
		s.Briefs = []fact.ID{id}
	}
	return s
}

func TestWhatStopsABrief(t *testing.T) {
	const dir = "docs/streams/alpha"
	for _, c := range []struct {
		what  string
		about tree.Subject
		stops bool
	}{
		{"itself", theBrief("alpha/01"), true},
		{"itself, spelled otherwise", theBrief("alpha/1"), true},
		{"itself and another", tree.Subject{Briefs: []fact.ID{"beta/01", "alpha/01"}}, true},
		{"its file", theBrief("", dir+"/brief-01-x.md"), true},
		{"a record of it", theBrief("", dir+"/records/01/x.json"), true},
		{"a line of its old records", theBrief("", dir+"/records/01/import.jsonl:3"), true},
		{"its records", theBrief("", dir+"/records/01"), true},
		{"all records of the stream", theBrief("", dir+"/records"), true},
		{"its stream", theBrief("", dir), true},
		{"the table of its stream", theBrief("", dir+"/README.md"), true},
		{"its design", theBrief("", "docs/streams/decisions/DR-a.md"), true},
		{"a file it declares", theBrief("", "docs/how.md"), true},
		{"a file below a directory it declares", theBrief("", "docs/guide/a.md"), true},
		{"nobody knows", tree.Subject{}, true},

		{"the brief it depends on", theBrief("alpha/02"), false},
		{"a brief of another stream", theBrief("beta/01"), false},
		{"the file of another brief", theBrief("", dir+"/brief-02-x.md"), false},
		{"a record of another brief", theBrief("", dir+"/records/02/x.json"), false},
		{"a number that begins alike", theBrief("", dir+"/records/011/x.json"), false},
		{"another stream, though it declares all of docs", theBrief("", "docs/streams/beta/README.md"), false},
		{"another design", theBrief("", "docs/streams/decisions/DR-b.md"), false},
		{"a brief that is gone", theBrief("alpha/09"), false},
		{"a tool", theBrief("", ".assay-versions"), false},
	} {
		fs := []tree.Finding{{Rule: "x", Sev: tree.Problem, About: c.about}}
		stops, rest := Stops(board2(), []fact.ID{"alpha/01"}, fs)
		if got := len(stops["alpha/01"]) == 1; got != c.stops || len(rest) == 1 == c.stops {
			t.Errorf("%s: stops %v, want %v; left over %d", c.what, got, c.stops, len(rest))
		}
	}
}

// Each brief of a batch gets its own answer, and one problem may stop two.
func TestStopsSortsABatch(t *testing.T) {
	fs := []tree.Finding{{Key: "a", About: theBrief("alpha/01")}, {Key: "both", About: theBrief("", "docs/streams/alpha/README.md")}, {Key: "none", About: theBrief("beta/01")}}
	stops, rest := Stops(board2(), []fact.ID{"alpha/01", "alpha/02"}, fs)
	if len(stops["alpha/01"]) != 2 || len(stops["alpha/02"]) != 1 || len(rest) != 1 || rest[0].Key != "none" {
		t.Errorf("%v, left over %v", stops, rest)
	}
}

// A change cannot shake a problem off by editing what the brief names, or by a new number.
func TestStopsLooksAtTheBaseToo(t *testing.T) {
	now := board2()
	now.Base = board2()
	b := now.Streams[0].Briefs[0]
	b.ID, b.Design, b.Files, b.Path = "alpha/07", "", nil, "docs/streams/alpha/brief-07-x.md"
	for _, on := range []tree.Subject{theBrief("alpha/01"), theBrief("", "docs/streams/decisions/DR-a.md"), theBrief("", "docs/how.md"), theBrief("", "docs/streams/alpha/records/01/x.json")} {
		if stops, _ := Stops(now, []fact.ID{"alpha/07"}, []tree.Finding{{About: on}}); len(stops) != 1 {
			t.Errorf("a problem about %v no longer stops it", on)
		}
	}
	twin := board2()
	twin.Streams[1].Briefs[0].UUID = "ONE"
	if stops, _ := Stops(twin, []fact.ID{"beta/01"}, []tree.Finding{{About: theBrief("alpha/01")}}); len(stops) != 1 {
		t.Error("a brief that shares its identity is not stopped")
	}
}

func TestDeclaredFilesStop(t *testing.T) {
	for _, c := range []struct {
		files, at string
		stops     bool
	}{
		{"docs/*.md", "docs/how.md", true},
		{"docs/*.md", "docs/deep/how.md", false},
		{"docs/*.md", "docs/how.txt", false},
		{"docs/**/how.md", "docs/a/b/how.md", true},
		{"docs/**/how.md", "docs/a/b/other.md", false},
		{"docs/guide/", "docs/guide/a/b.md", true},
		{"docs/guide", "docs/guide/a/b.md", true},
		{"./docs/guide/", "docs/guide/a.md", true},
		{"docs/guide/", "docs/guidelines.md", false},
		{"docs/guide/", "docs/how.md", false},
		{"docs/guide/a.md", "docs/guide", true}, // the folder could not be read
		{"docs/*/a.md", "docs/guide", true},
		{"docs/guide/a.md", "docs/other", false},
		{"docs/how.md", "docs/how.md", true},
		{"docs/how.md", "docs/what.md", false},
		{"../other/docs/how.md", "docs/how.md", false},
		{"docs/", "docs/streams/beta/README.md", false}, // every brief has its files there
		{"docs", "docs/streams/beta/spec.md", false},
		{"docs/**", "docs/streams/beta/README.md", false},
		{".", "docs/streams/beta/README.md", false},
		{"docs/streams", "docs/streams/beta/README.md", false},
		{"docs/streams/**", "docs/streams/beta/README.md", false},
		{"docs/", "docs/streams/beta", false},
		{"docs/streams/beta/**", "docs/streams/beta/spec.md", true},
		{"docs/streams/beta/", "docs/streams/beta/spec.md", true},
		{"docs/streams/beta/*", "docs/streams/beta/spec.md", true},
		{"docs/streams/beta/", "docs/streams/gamma/spec.md", false},
		{"docs/streams/beta/spec.md", "docs/streams/beta", true},
		{"docs/streams/beta/spec.md", "docs/streams/gamma", false},
		{"docs/streams/beta/note-*.md", "docs/streams/beta/note-1.md", true},
		{"docs/streams/beta/README.md", "docs/streams/beta/README.md", true},
		{"docs/[a.md", "docs/streams/beta/README.md", true},
		{"docs/[a/b].md", "src/x.go", true},
		{"docs/[a.md", "src/x.go", true}, // nobody can read these
		{"docs/{a,b}.md", "src/x.go", true},
		{"", "src/x.go", true},
	} {
		tr := board2()
		tr.Paths = map[string]tree.PathKind{"docs/guide": tree.Dir, "docs/other": tree.Dir, "docs/a/b/other.md": tree.File}
		tr.Streams[0].Briefs[0].Files = []string{c.files}
		stops, _ := Stops(tr, []fact.ID{"alpha/01"}, []tree.Finding{{About: theBrief("", c.at)}})
		if got := len(stops) == 1; got != c.stops {
			t.Errorf("files %q, a problem in %s: stops %v, want %v", c.files, c.at, got, c.stops)
		}
		if stops, _ := Stops(tr, []fact.ID{"alpha/01"}, []tree.Finding{{About: theBrief("beta/01")}}); len(stops) != 0 {
			t.Errorf("files %q: a problem of another brief stops it", c.files)
		}
	}
}
