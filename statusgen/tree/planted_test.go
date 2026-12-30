package tree

import (
	"context"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Each test here holds a condition that could be dropped from the reader without any other test
// noticing.

const mail = "@users.noreply." + "github.com"

func TestOneAccountPerLogin(t *testing.T) {
	for name, c := range map[string]struct {
		env  []string
		good bool
	}{
		"named with and without its id":     {[]string{"ASSAY_TRUSTED_LOGINS=ann:5,ann"}, true},
		"without and with":                  {[]string{"ASSAY_TRUSTED_LOGINS=ann,ann:5"}, true},
		"two ids, and none between them":    {[]string{"ASSAY_TRUSTED_LOGINS=ann:5,ann,ann:6"}, false},
		"the home repository":               {[]string{"ASSAY_HOME_REPO=o/n"}, true},
		"no home repository":                {[]string{"ASSAY_HOME_REPO="}, true},
		"a home repository without owner":   {[]string{"ASSAY_HOME_REPO=n"}, false},
		"a repository to scan":              {[]string{"ASSAY_SCAN_REPOS=o/n"}, true},
		"every repository of an owner":      {[]string{"ASSAY_SCAN_REPOS=o/*"}, false},
		"a repository to scan, no owner":    {[]string{"ASSAY_SCAN_REPOS=n"}, false},
		"a waiver for a name that needs it": {[]string{"ASSAY_TRUSTED_LOGINS=ann-bot:5", "ASSAY_ASSERTED_HUMANS=ann-bot:5"}, true},
		"a waiver that nothing needs":       {[]string{"ASSAY_TRUSTED_LOGINS=ann:5", "ASSAY_ASSERTED_HUMANS=ann:5"}, false},
	} {
		if c0, bad := readConfig(c.env); (bad == nil) != c.good || c0.Bad == c.good {
			t.Errorf("%s: %v", name, bad)
		}
	}
	known := fact.Actor{Login: "ann", UID: 5, Kind: "human"}
	cs := []*Commit{{Email: "ann@o", Author: fact.Actor{Login: "ann@o"}}, {Email: "ann@o", Author: fact.Actor{Login: "bob", UID: 6}}, {Email: "x@o", Author: fact.Actor{Login: "x@o"}}}
	(&Config{emails: map[string]fact.Actor{"ann@o": known}}).names(cs)
	if cs[0].Author != known || cs[1].Author.UID != 6 || cs[2].Author != (fact.Actor{Login: "x@o"}) {
		t.Errorf("%v %v %v", cs[0].Author, cs[1].Author, cs[2].Author)
	}
}

func TestWhoWroteACommit(t *testing.T) {
	for _, c := range []struct{ email, name, login, kind string }{
		{"5+ann" + mail, "Ann", "ann", "human"},
		{"7+desk[bot]" + mail, "desk", "desk[bot]", "app"},
		{"desk@o", "desk[bot]", "desk@o", "app"},
		{"ann@o", "Ann", "ann@o", "unknown"},
	} {
		if a := actorOf(c.email, c.name); a.Login != c.login || a.Kind != c.kind {
			t.Errorf("%s: %+v", c.email, a)
		}
	}
}

func TestOwnerTakesALabelOff(t *testing.T) {
	owner := fact.Actor{Login: "ann", UID: 5}
	c := &Config{Bless: owner}
	off := func(label string) LabelEvent {
		return LabelEvent{Label: label, By: owner, Removed: true, Via: ByHand}
	}
	for name, x := range map[string]struct {
		log []LabelEvent
		on  bool
	}{
		"he did":                               {[]LabelEvent{off("risk:high")}, false},
		"he put it on, and it is gone":         {[]LabelEvent{{Label: "risk:high", By: owner, Via: ByHand}}, true},
		"by a way nobody names":                {[]LabelEvent{{Label: "risk:high", By: owner, Removed: true}}, true},
		"a label without a name came before":   {[]LabelEvent{{}, off("risk:high")}, false},
		"a label without a name came after":    {[]LabelEvent{off("risk:high"), {}}, true},
		"he took another one off after that":   {[]LabelEvent{{}, off("security")}, true},
		"somebody else took it off after that": {[]LabelEvent{{}, {Label: "risk:high", By: fact.Actor{Login: "bob", UID: 6}, Removed: true, Via: ByHand}}, true},
	} {
		i := &Issue{LabelLog: Read(x.log...)}
		if l, why := i.OwnerLabel(c); (l != "") != x.on || (why != "") != x.on {
			t.Errorf("%s: %q %q", name, l, why)
		}
	}
}

func TestRiskPathBesideThisRepository(t *testing.T) {
	tr := &Tree{Repo: "o/n", RiskPaths: map[string][]string{"o/n": {"mine/"}, "o/next": {"pay/"}}}
	for file, want := range map[string]string{"../next/pay/x": "pay/", "../next/mine/x": "", "mine/x": "mine/", "pay/x": "", "next/pay/x": "", "../far/pay/x": ""} {
		if got := tr.RiskPath("o/n", file); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		glob, name string
		is, bad    bool
	}{
		{glob: "", name: "a", bad: true},
		{glob: "a/[", name: "a/b", bad: true},
		{glob: "a/{b,c}", name: "a/b", bad: true},
		{glob: ".", name: "a/b", is: true},
		{glob: "./", name: "a/b", is: true},
		{glob: "a/", name: "a/b/c", is: true},
		{glob: "a/", name: "ab/c"},
		{glob: "a", name: "a/b"},
		{glob: "a/b", name: "a"},
		{glob: "**", name: "a/b", is: true},
		{glob: "**/c", name: "c", is: true},
		{glob: "**/c", name: "a/b/c", is: true},
		{glob: "**/c", name: "a/b/d"},
		{glob: "a/**/c", name: "a/c", is: true},
		{glob: "a/**/c", name: "a/b/b/c", is: true},
		{glob: "a/**/c", name: "b/c"},
		{glob: "a/*.go", name: "a/x.go", is: true},
		{glob: "a/*.go", name: "a/b/x.go"},
	} {
		is, err := Match(c.glob, c.name)
		if is != c.is || (err != nil) != c.bad {
			t.Errorf("%q, %q: %v %v", c.glob, c.name, is, err)
		}
	}
}

func TestNames(t *testing.T) {
	for s, want := range map[string]bool{"a": true, "a-1": true, "9a": true, "": false, "-a": false, "a.b": false, "a/b": false, "a_b": false, "aB": false, "a~": false} {
		if slug(s) != want {
			t.Errorf("%q: not %v", s, want)
		}
	}
	for id, want := range map[string]bool{"A5": true, "a-1": true, "": false, "A:1": false, "A 1": false, "A.1": false, "A_1": false, "A~": false, "A@": false} {
		if (Hold{ID: id}).Answerable() != want {
			t.Errorf("hold %q: not %v", id, want)
		}
	}
}

// What a merge next door says of itself. There a brief without a repository is one of its own.
func TestALandingNextDoor(t *testing.T) {
	tr := &Tree{Repo: "o/n"}
	tr.Reg.Self = "me"
	brief := func(v string) map[string][]string { return map[string][]string{"brief": {v}} }
	for name, c := range map[string]struct {
		m    Commit
		want []fact.ID
		work bool
	}{
		"ours by name":           {Commit{Trailers: brief("me:a/01, far:a/02")}, []fact.ID{"a/01"}, false},
		"one of its own":         {Commit{Trailers: brief("a/01")}, nil, false},
		"by its branch":          {Commit{Subject: "Merge pull request #4 from o/feat/n--a--01"}, []fact.ID{"a/01"}, false},
		"by a branch of its own": {Commit{Subject: "Merge pull request #4 from o/feat/far--a--01"}, nil, false},
		"with code":              {Commit{Code: true}, nil, true},
		"with a file":            {Commit{Files: []string{"docs/guide.md"}}, nil, true},
		"with words on briefs":   {Commit{Files: []string{"docs/streams/a/brief-01.md"}}, nil, false},
	} {
		if x := tr.landing(&Git{Commits: []*Commit{&c.m}}, Cite{"o/far", 4}, false); !slices.Equal(x.Briefs, c.want) || x.Work != c.work || len(x.Authors) != 1 {
			t.Errorf("%s: %+v", name, x)
		}
	}
	// Who pressed the button of a merge wrote none of it, unless the merge holds something of its own.
	for wrote, want := range map[bool][]int64{false: {2}, true: {1, 2}} {
		x := tr.landing(&Git{Commits: []*Commit{{Hash: "m", Author: fact.Actor{UID: 1}, Parents: []string{"a", "c"}, Net: []string{"docs/a.md", "main.go"}}, {Hash: "c", Author: fact.Actor{UID: 2}, Files: []string{"docs/a.md"}}}}, Cite{}, wrote)
		var by []int64
		for _, a := range x.Authors {
			by = append(by, a.UID)
		}
		if !slices.Equal(by, want) || !x.Work || !slices.Contains(x.Files, "main.go") {
			t.Errorf("%+v", x)
		}
	}
}

func TestWhoTouchedTheScripts(t *testing.T) {
	run := func(script string) *Brief { return &Brief{Checks: []fact.Check{{ID: "1", Script: script}}} }
	old := &Commit{Hash: "old", Files: []string{"docs/streams/a/verify.d/01.sh"}}
	edit, other := &Commit{Hash: "edit", Files: old.Files}, &Commit{Hash: "other", Files: []string{"a.md"}}
	base := &Tree{Git: &Git{ByHash: map[string]*Commit{"old": old}, Commits: []*Commit{old}}}
	tr := &Tree{Base: base, Git: &Git{Commits: []*Commit{edit, other, old}}}
	if got := tr.ScriptEdits(run("x"), run("y")); len(got) != 1 || got[0] != edit {
		t.Errorf("%v", got)
	}
	if got := tr.ScriptEdits(run("x"), run("x")); got != nil {
		t.Errorf("the script is the same: %v", got)
	}
	if got := tr.ScriptEdits(run("x"), &Brief{}); got != nil {
		t.Errorf("the check is new: %v", got)
	}

	// A merge that wrote a script did so as well.
	merge := &Commit{Hash: "merge", Parents: []string{"other", "old"}, Files: []string{"b.md"}}
	tr.Git.Commits = []*Commit{merge, other, old}
	tr.Git.ByHash = map[string]*Commit{"other": other, "old": old}
	for _, own := range [][]string{nil, {"b.md"}, old.Files} {
		tr.works = nil
		tr.RemadeBy(func(string) (sides, files []string, err error) {
			if own == nil {
				return merge.Parents, nil, nil
			}
			return nil, own, errWrote
		})
		if got := tr.ScriptEdits(run("x"), run("y")); (len(got) == 1 && got[0].Hash == "merge") != slices.Equal(own, old.Files) || len(got) > 1 {
			t.Errorf("a merge that wrote %q: %v", own, got)
		}
	}
}

// Of a record that two people of the change wrote nobody can tell whose word it is.
func TestWhoAddsARecord(t *testing.T) {
	e := &fact.Event{Src: "docs/streams/a/records/01/x.json", Blob: "b"}
	w := []Written{{e.Src, e.Blob}}
	old, one, two := &Commit{Hash: "1", Email: "a", Wrote: w}, &Commit{Hash: "2", Email: "b", Wrote: w}, &Commit{Hash: "3", Email: "c", Wrote: w}
	base := &Tree{Git: &Git{ByHash: map[string]*Commit{"1": old}, Commits: []*Commit{old}, Records: map[Written]*Commit{w[0]: old}}}
	for _, c := range []struct {
		here []*Commit
		want *Commit
	}{{[]*Commit{one, old}, one}, {[]*Commit{two, one, old}, nil}, {[]*Commit{old}, nil}, {[]*Commit{one, one}, one}} {
		tr := &Tree{Base: base, Git: &Git{Commits: c.here}}
		if got := tr.Adder(e); got != c.want {
			t.Errorf("%v, want %v", got, c.want)
		}
	}
}

// What each merge did to the rows of a board.
func TestMoves(t *testing.T) {
	r := newRepo(t)
	board := func(status ...string) string {
		var rows []string
		for i, s := range status {
			n := "0" + string(rune('1'+i))
			rows = append(rows, "| "+n+" | [T](brief-"+n+".md) | 1 | M | "+s+" | | |")
		}
		r.stream("a", rows...)
		return r.commit("move")
	}
	board("todo", "todo", "todo", "implemented")
	one := board("in-progress", "implemented", "implemented", "verified")
	two := board("in-progress", "todo", "blocked", "verified")
	found, back, err := moves(context.Background(), r.dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[fact.ID]string{"a/02": two}; !maps.Equal(back, want) {
		t.Errorf("taken back: %v, want %v", back, want)
	}
	for id, want := range map[fact.ID]string{"a/01": "", "a/02": one, "a/03": one, "a/04": ""} {
		got := ""
		for _, m := range found[id] {
			got += m.hash
		}
		if got != want {
			t.Errorf("%s moved in %q, want %q", id, got, want)
		}
	}
}

// A line that was taken out and written again is by whoever wrote it last.
func TestALineWrittenTwice(t *testing.T) {
	r := newRepo(t)
	const p, line = "docs/streams/a/brief-01.md", "| 1 | true | pass |"
	for _, text := range []string{"x\n" + line + "\n", "x\n", "x\n" + line + "\n"} {
		r.write(p, text)
		r.commit("edit")
	}
	last := r.git("rev-parse", "HEAD")
	r.write(p, "y\n"+line+"\n")
	r.commit("another line")
	if c, err := r.load(Options{Repo: "o/n"}).LineOwner(p, line); err != nil || c == nil || c.Hash != last {
		t.Errorf("%v %v, want %s", c, err, last)
	}
}

func TestFilesNotWrittenYet(t *testing.T) {
	r := newRepo(t)
	for _, p := range []string{"d/a.md", "d/sub/x.md", "d/sub/y.md", "gone.md"} {
		r.write(p, "old")
	}
	r.commit("one")
	s := &proposed{&disk{root: r.dir}, Files{"d/a.md": []byte("new"), "d/b.md": []byte("new"), "d/sub/x.md": nil, "d/more/z.md": []byte("new"), "gone.md": nil}}
	es, err := s.list("d")
	if want := []entry{{"a.md", false}, {"b.md", false}, {"more", true}, {"sub", true}}; err != nil || !slices.Equal(es, want) {
		t.Errorf("%v %v, want %v", es, err, want)
	}
	all, err := s.paths()
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]PathKind{"gone.md": Absent, "d/sub/x.md": Absent, "d/a.md": File, "d/b.md": File, "d/more": Dir, "d/sub/y.md": File} {
		if all[p] != want {
			t.Errorf("%s is %v, want %v", p, all[p], want)
		}
	}
	if s.exists("gone.md") || !s.exists("d/b.md") || !s.exists("d/sub/y.md") || s.exists("nowhere") {
		t.Error("what is there")
	}
}

// Only git's settings are dropped, and of those only what could show it something else.
func TestTheEnvironmentOfGit(t *testing.T) {
	want := map[string]bool{"HOME=/h": true, "PATH=/p": true, "GIT_DIR=/x": false, "GIT_WORK_TREE=/x": false, "GIT_INDEX_FILE=/x": false, "GIT_AUTHOR_NAME=a": true, "GIT_SSH_COMMAND=ssh": true}
	got := GitEnv(slices.Sorted(maps.Keys(want)))
	for kv, kept := range want {
		if slices.Contains(got, kv) != kept {
			t.Errorf("%s: not %v", kv, kept)
		}
	}
}

func TestCommentAddress(t *testing.T) {
	for url, want := range map[string]bool{
		"https://h/o/n/issues/4#issuecomment-7":                    true,
		"https://h/o/n/pull/4#issuecomment-7":                      true,
		"https://h/g/o/n/-/merge_requests/4#note_7":                true,
		"https://h/o/n/issues/4#issuecomment-x":                    false,
		"https://h/o/n/issues/x#issuecomment-7":                    false,
		"https://h/o/n/issues/0#issuecomment-7":                    false,
		"https://h/o/n/issues/4#issuecomment-0":                    false,
		"https://h/o/n/issues/4":                                   false,
		"https://h/o/n/commit/4#issuecomment-7":                    false,
		"http://h/o/n/issues/4#issuecomment-7":                     false,
		"https://h/issues/4#issuecomment-7":                        false,
		"https://h/o/n/issues/4#issuecomment-99999999999999999999": false,
	} {
		if repo, n, c, ok := CommentRef(url); ok != want || ok && (n != 4 || c != 7 || !strings.HasSuffix(repo, "o/n")) {
			t.Errorf("%s: %s %d %d %v", url, repo, n, c, ok)
		}
	}
}

// What stands where records belong and is none is said, not passed over.
func TestAStrayFileAmongTheRecords(t *testing.T) {
	r := newRepo(t)
	const dir = "docs/streams/a/records/"
	for _, p := range []string{"stray.json", Keep, "01/note.txt"} {
		r.write(dir+p, "{}")
	}
	l := newLoader(&disk{root: r.dir}, newTree(r.dir, time.Now()))
	l.native(&Stream{Name: "a", Path: path.Clean(dir + "..")})
	got := gapPaths(l.t)
	slices.Sort(got)
	if want := []string{dir + "01/note.txt", dir + "stray.json"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// Which paths and links of a page are checked, and on which line they stand.
func TestWhatAPagePointsAt(t *testing.T) {
	brief := streamsDir + "/a/brief-01.md"
	for name, c := range map[string]struct{ at, text, want string }{
		"a link":                          {"docs/a.md", "x\n[b](c.md) and [d](e.md#f)", "2:c.md 2:e.md#f"},
		"after a bracket that is none":    {"docs/a.md", "](x) [b](c.md)\n[d](e.md)", "1:c.md 2:e.md"},
		"one that never ends":             {"docs/a.md", "[b](c.md) [d](e.md", "1:c.md"},
		"in code":                         {"docs/a.md", "`[b](c.md)` ``[b`](c.md)`` ` [d](e.md)", "1:e.md"},
		"in a fence":                      {"docs/a.md", "```\n[b](c.md)\n```\n[d](e.md)", "4:e.md"},
		"a longer mark ends a fence":      {"docs/a.md", "```\n[b](c.md)\n````\n[d](e.md)", "4:e.md"},
		"a shorter one does not":          {"docs/a.md", "````\n[b](c.md)\n```\n[d](e.md)", ""},
		"nor one with words behind":       {"docs/a.md", "~~~\n[b](c.md)\n~~~ x\n[d](e.md)", ""},
		"nor the other kind":              {"docs/a.md", "~~~\n[b](c.md)\n```\n[d](e.md)\n~~~\n[f](g.md)", "6:g.md"},
		"no address, place or pattern":    {"docs/a.md", "[a](https://h) [b](#c) [d](/e) [f](g*.md) [h]( )", ""},
		"a path, where none is promised":  {"docs/a.md", "`docs/b.md`", ""},
		"a path in a brief":               {brief, "`docs/b.md` and `lib/C_1-2.go`", "1:docs/b.md 1:lib/C_1-2.go"},
		"for the agents":                  {"CLAUDE.md", "`docs/b.md`", "1:docs/b.md"},
		"a name, a command, no extension": {brief, "`b.md` `cat docs/b.md` `docs/b` `docs/b.zip`", ""},
		"a hidden file by its name only":  {brief, "`.md` `.x/a.md`", "1:.x/a.md"},
		"above this repository":           {brief, "`../x/b.md` `docs/b.md`", "1:docs/b.md"},
		"one that never closes":           {brief, "`docs/b.md` `docs/c.md", "1:docs/b.md"},
		"not there yet":                   {brief, "`docs/b.md` (planned) `docs/c.md` (new) `docs/d.md` (future work) `docs/e.md` (old) `docs/f.md` (new", "1:docs/e.md 1:docs/f.md"},
		"in what reports the past":        {brief, "## Evidence\n`docs/b.md`\n## Work\n`docs/c.md`\n## Evidence\n`docs/d.md`", "4:docs/c.md 6:docs/d.md"},
		"and in the proof":                {brief, "## Proof it can fail (old)\n`docs/b.md`\n### More\n`docs/c.md`", ""},
		"in the frontmatter":              {brief, "---\nfiles:\n  - `docs/b.md`\nchecks:\n  - `docs/c.md` [d](e.md)\n# x\nrisk: `docs/f.md`\n---\n`docs/g.md`", "3:docs/b.md 7:docs/f.md 9:docs/g.md"},
		"with another line end":           {brief, "x\r\n`docs/b.md`\r\n[c](d.md)\r\n", "2:docs/b.md 3:d.md"},
	} {
		d := &Doc{Path: c.at}
		d.scan(c.text)
		var got []string
		for _, k := range d.Links {
			got = append(got, strconv.Itoa(k.Line)+":"+k.Target)
			if k.Tick == strings.Contains(c.text, "]("+k.Target+")") {
				t.Errorf("%s: %+v", name, k)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	for text, want := range map[string]int{"": 0, " \t\r": 0, "a": 1, "a b": 2, " a\tb\r": 2, "a  b": 2} {
		if got := countWords(text); got != want {
			t.Errorf("%q: %d words, want %d", text, got, want)
		}
	}
}

// Which pages are read: those a person writes.
func TestWhichPagesPeopleWrite(t *testing.T) {
	l := newLoader(nil, newTree("", time.Now()))
	l.t.Reg.Findings = []Record{{ID: "F-1"}}
	l.t.Paths = map[string]PathKind{"CLAUDE.md": File, "README.md": File, "docs/a.md": File, "docs/b.md": Exec, "docs/c.txt": File, "docs/d.md": Dir,
		streamsDir + "/e/" + ExamplesFile: File, streamsDir + "/e/f/g.md": File, streamsDir + "/FINDINGS.md": File, streamsDir + "/findings": Dir,
		streamsDir + "/INTAKE.md": File, streamsDir + "/intake": Dir}
	want := []string{"CLAUDE.md", "docs/a.md", "docs/b.md", streamsDir + "/INTAKE.md"}
	if got := l.docPaths(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	delete(l.t.Paths, streamsDir+"/findings")
	if got := l.docPaths(); !slices.Contains(got, streamsDir+"/FINDINGS.md") {
		t.Errorf("without a register a person writes that page: %q", got)
	}
}

// A row taken back after it was finished is on record then, on both sides of a comparison.
func TestARowThatWasTakenBack(t *testing.T) {
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		do   func(b *Brief)
		want time.Time
	}{
		"to do":            {func(*Brief) {}, at},
		"in progress":      {func(b *Brief) { b.State.Status = fact.InProgress }, at},
		"finished again":   {func(b *Brief) { b.State.Status = fact.Implemented }, time.Time{}},
		"it keeps records": {func(b *Brief) { b.Stream = &Stream{Native: true} }, time.Time{}},
		"without a stream": {func(b *Brief) { b.Stream = nil }, time.Time{}},
		"moved since":      {func(b *Brief) { b.State.Since = &fact.Event{At: at.Add(time.Hour)} }, at.Add(time.Hour)},
		"moved before":     {func(b *Brief) { b.State.Since = &fact.Event{At: at.Add(-time.Hour)} }, at},
	} {
		tree := func() *Tree {
			b := &Brief{ID: "a/1", Stream: &Stream{}, State: fact.State{Status: fact.Todo}}
			c.do(b)
			return &Tree{ByID: map[fact.ID]*Brief{b.ID: b}}
		}
		l := &loader{t: tree()}
		l.t.Base = tree()
		l.setBack(&Git{ByHash: map[string]*Commit{"h": {Hash: "h", At: at}}}, map[fact.ID]string{"a/1": "h", "a/2": "h", "a/3": "gone"})
		for _, x := range []*Tree{l.t, l.t.Base} {
			es := x.ByID["a/1"].Events
			if c.want.IsZero() != (len(es) == 0) || len(es) == 1 && !es[0].At.Equal(c.want) {
				t.Errorf("%s: %+v", name, es)
			}
		}
	}
}

// Names of files that hold briefs.
func TestFilesOfBriefs(t *testing.T) {
	for name, want := range map[string]string{"brief-01.md": "01", "brief-12a-more.md": "12a", "brief-01.txt": "", "x-01.md": "", "brief-.md": "", "brief-ab.md": "",
		"brief-01-a.md.md": "01"} {
		if num, ok := briefFileNum(name); ok != (want != "") || ok && num != want {
			t.Errorf("%s: %s %t", name, num, ok)
		}
	}
	for name, want := range map[string]bool{"issue-4.md": true, "other-issue-4.md": true, "issue-4.txt": false, "brief-4.md": false, "a b-issue-4.md": false, "issue-x.md": false} {
		if num, ok := issueFileNum(name); ok != want || ok && num+".md" != name {
			t.Errorf("%s: %s %t", name, num, ok)
		}
	}
}

// A brief may name a file that is gone since, when history shows that it was there. A history that
// was cut off cannot say that it never was.
func TestAFileThatMayBeGone(t *testing.T) {
	brief, page := streamsDir+"/a/brief-01.md", "docs/a.md"
	for name, c := range map[string]struct {
		doc  string
		link Link
		do   func(g *Git)
		want fact.Result
	}{
		"it is there":                 {page, Link{Target: "b.md#c"}, nil, fact.Pass},
		"it never was":                {page, Link{Target: "none.md"}, nil, fact.Fail},
		"outside the repository":      {page, Link{Target: "../../x.md"}, nil, fact.Pass},
		"its parent":                  {page, Link{Target: "../.."}, nil, fact.Pass},
		"a path is never outside":     {page, Link{Target: "../../x.md", Tick: true}, nil, fact.Fail},
		"gone, from a page":           {page, Link{Target: "gone.md"}, nil, fact.Fail},
		"gone, from a brief":          {brief, Link{Target: "docs/gone.md", Tick: true}, nil, fact.Pass},
		"never, from a brief":         {brief, Link{Target: "docs/none.md", Tick: true}, nil, fact.Fail},
		"history was cut off":         {brief, Link{Target: "docs/none.md", Tick: true}, func(g *Git) { g.Shallow = true }, fact.Unknown},
		"history was not read":        {brief, Link{Target: "docs/none.md", Tick: true}, func(g *Git) { g.Err = context.Canceled }, fact.Unknown},
		"and it is a page's":          {page, Link{Target: "none.md"}, func(g *Git) { g.Shallow = true }, fact.Fail},
		"another page of the board":   {brief, Link{Target: "brief-02.md"}, func(g *Git) { g.Shallow = true }, fact.Fail},
		"a stream that is put away":   {brief, Link{Target: "../old/README.md"}, nil, fact.Pass},
		"beside the brief":            {brief, Link{Target: "note.md", Tick: true}, nil, fact.Pass},
		"in an example that is whole": {"docs/ex/docs/x.md", Link{Target: "lib/a.go", Tick: true}, nil, fact.Pass},
	} {
		r := newRepo(t)
		for _, p := range []string{page, "docs/b.md", brief, streamsDir + "/a/note.md", archiveDir + "/old/README.md", "docs/ex/STATUS.md", "docs/ex/lib/a.go"} {
			r.write(p, "x")
		}
		l := newLoader(&disk{root: r.dir}, newTree(r.dir, time.Now()))
		l.t.Git = &Git{Touched: map[string]*Commit{"docs/gone.md": {}}}
		l.t.Paths = map[string]PathKind{"docs/ex/STATUS.md": File}
		if c.do != nil {
			c.do(l.t.Git)
		}
		if got := l.resolve(c.doc, &c.link); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
