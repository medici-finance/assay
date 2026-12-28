package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
)

const repo = "acme/app"

// tfiles is a repository's files by path.
type tfiles map[string]string

// brief2 is the text of a brief as main has them now: the checks and the files list are in the frontmatter.
func brief2(id, extra string, checks ...string) string {
	if !strings.Contains("\n"+extra, "\ngate:") {
		extra = "gate: model\n" + extra
	}
	if !strings.Contains("\n"+extra, "\nrisk:") {
		extra = "risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n" + extra
	}
	if !strings.Contains("\n"+extra, "\ndepends:") {
		extra = "depends: []\n" + extra
	}
	if checks == nil {
		checks = []string{ci("1", "test -e x")}
	}
	return "---\nschema: brief-v2\nbrief: acme:app:" + strings.ReplaceAll(id, "/", ":") + "\ntitle: T " + id + "\nwhy: because\nwave: 1\nunblocks: []\neffort: S\nissues: []\nauthored: 2026-08-01 by kim\nsources: []\n" + extra +
		"files:\n  - x\nchecks:\n" + strings.Join(checks, "") + "---\n# T\n\n## Context\n\nText.\n"
}

func ci(id, run string) string {
	return check(id, "ci", fmt.Sprintf("run: %q\nexpect:\n  - {kind: exit, op: ==, value: \"0\"}", run))
}

func check(id, class, more string) string {
	return "  - id: \"" + id + "\"\n    class: " + class + "\n    " + strings.ReplaceAll(strings.TrimSpace(more), "\n", "\n    ") + "\n"
}

// stated is the record that says how far a brief was when its stream was converted.
func stated(id, status string) string {
	return `{"v":1,"kind":"state","brief":"` + id + `","at":"2026-09-01T00:00:00Z","by":{},"basis":"imported","state":{"to":"` + status + `"}}` + "\n"
}

const stream2 = "---\nstream: %s\nrepo: " + repo + "\nserves: app\nstatus: %s\npriority: P2\nboard: generated\n---\n# S\n"

type git2 struct {
	t   *testing.T
	dir string
}

func (g git2) run(args ...string) string {
	g.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", g.dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		g.t.Fatalf("%v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

// commit adds the files and commits; "" deletes one.
func (g git2) commit(fs tfiles, msg string) string {
	g.t.Helper()
	for p, text := range fs {
		full := filepath.Join(g.dir, p)
		if text == "" {
			_ = os.Remove(full)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			g.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			g.t.Fatal(err)
		}
	}
	g.run("add", "-A")
	g.run("commit", "-q", "--allow-empty", "-m", msg)
	return g.run("rev-parse", "HEAD")
}

func newRepo(t *testing.T) git2 {
	g := git2{t, t.TempDir()}
	g.run("init", "-q", "-b", "main")
	return g
}

func (g git2) read(branches ...string) (*Board, error) {
	return Read(g.t.Context(), g.dir, "HEAD", repo, branches)
}

func (g git2) jobs(mine ...string) map[string]Job {
	g.t.Helper()
	b, err := g.read()
	if err != nil {
		g.t.Fatal(err)
	}
	return byKey(b.Jobs(mine...))
}

func byKey(l []Job) map[string]Job {
	m := map[string]Job{}
	for _, j := range l {
		m[j.Key] = j
	}
	return m
}

func path2(num string) string { return "docs/streams/alpha/brief-" + num + "-x.md" }

// alpha is a converted stream: 01 is done, 02 verified, 03 landed, 04 in progress, 05 withdrawn, the rest still to do.
func alpha(change tfiles) tfiles {
	fs := tfiles{"docs/streams/alpha/README.md": fmt.Sprintf(stream2, "alpha", "active"), "docs/streams/README.md": "# Streams\n"}
	for num, status := range map[string]string{"01": "done", "02": "verified", "03": "implemented", "04": "in-progress", "05": "withdrawn", "06": "", "07": "", "08": ""} {
		fs[path2(num)] = brief2("alpha/"+num, "")
		if status != "" {
			fs["docs/streams/alpha/records/"+num+"/import.jsonl"] = stated("alpha/"+num, status)
		}
	}
	for p, s := range change {
		fs[p] = s
	}
	return fs
}

// How each state on the board becomes a job. A withdrawn brief gets none.
func TestStatesBecomeJobs(t *testing.T) {
	g := newRepo(t)
	first := g.commit(alpha(tfiles{path2("06"): brief2("alpha/06", "depends: [alpha/01, alpha/02]\n"), path2("07"): brief2("alpha/07", "depends: [alpha/03, alpha/06]\n")}), "start")
	show := func(jobs map[string]Job) string {
		var out []string
		for k, j := range jobs {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%s done=%v built=%v waits=%v depends=%v hold=%s", k, j.Done != "", j.Built, j.Waits, j.Depends, j.Hold)))
		}
		slices.Sort(out)
		return strings.Join(out, "\n")
	}
	want := `alpha/01 done=true built=false waits=false depends=[] hold=
alpha/02 done=true built=false waits=false depends=[] hold=
alpha/03 done=false built=true waits=false depends=[] hold=
alpha/04 done=false built=false waits=false depends=[] hold=in progress under the old tools
alpha/06 done=false built=false waits=false depends=[alpha/01 alpha/02] hold=
alpha/07 done=false built=false waits=true depends=[alpha/03 alpha/06] hold=
alpha/08 done=false built=false waits=false depends=[] hold=`
	jobs := g.jobs()
	if got := show(jobs); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if jobs["alpha/01"].Done != first {
		t.Errorf("done at %s, want %s", jobs["alpha/01"].Done, first)
	}
	// What the fleet itself has landed is done before main says so, and what waits for it goes on.
	jobs = g.jobs("alpha/03", "alpha/06")
	if jobs["alpha/03"].Done == "" || jobs["alpha/03"].Built || jobs["alpha/06"].Done == "" || jobs["alpha/07"].Waits || jobs["alpha/07"].Hold != "" {
		t.Errorf("after the fleet's own landings:\n%s", show(jobs))
	}
}

// What an unattended worker cannot settle is held or left to the owner, with the reason. The others are not.
func TestWhatIsHeld(t *testing.T) {
	const more = "docs/streams/more/"
	for name, c := range map[string]struct {
		text  string // of alpha/06
		also  tfiles
		hold  string // part of it; "" for none
		waits bool
		gate  string
	}{
		"plain":                {brief2("alpha/06", ""), nil, "", false, "model"},
		"human gate":           {brief2("alpha/06", "gate: human\ngate-why: it matters\n"), nil, "", false, "human"},
		"risk":                 {brief2("alpha/06", "risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}\n"), nil, "", false, "human"},
		"risk not answered":    {brief2("alpha/06", "risk: {regulatory: no}\n"), nil, "", false, "human"},
		"unknown gate":         {brief2("alpha/06", "gate: robot\n"), nil, "", false, "human"},
		"waits for a brief":    {brief2("alpha/06", "depends: [alpha/07]\n"), nil, "", true, "model"},
		"waits, landed":        {brief2("alpha/06", "depends: [alpha/03]\n"), nil, "", true, "model"},
		"depends on withdrawn": {brief2("alpha/06", "depends: [alpha/05]\n"), nil, "alpha/05", false, "model"},
		"depends on nothing":   {brief2("alpha/06", "depends: [alpha/99]\n"), nil, "alpha/99", false, "model"},
		"ruling owed":          {brief2("alpha/06", "gates:\n  - {on: \"#12\", type: ruling, reason: r}\n"), nil, "#12", false, "model"},
		"blocked":              {brief2("alpha/06", "blocked-by: a vendor\n"), nil, "a vendor", false, "model"},
		"open hold":            {brief2("alpha/06", "holds:\n  - {id: Q1, why: which one, state: open}\n"), nil, "a person must rule on this first: which one", false, "model"},
		"hold on the card":     {brief2("alpha/06", "holds:\n  - {id: Q1, why: which one, state: open, on-card: true}\n"), nil, "a person must rule on this first: which one", false, "model"},
		"hold not looked at":   {brief2("alpha/06", "holds:\n  - {id: Q1, why: which one, state: could-not-check, on-card: true}\n"), nil, "a person must rule on this first: which one", false, "model"},
		"gate unreadable":      {brief2("alpha/06", "gate: [model]\n"), nil, "these fields cannot be read: gate", false, "human"},
		"risk unreadable":      {brief2("alpha/06", "risk: none\n"), nil, "these fields cannot be read: risk", false, "human"},
		"depends unreadable":   {brief2("alpha/06", "depends: {on: alpha/07}\n"), nil, "these fields cannot be read: depends", false, "model"},
		"blocker unreadable":   {brief2("alpha/06", "blocked-by: [a vendor]\n"), nil, "these fields cannot be read: blocked-by", false, "model"},
		"homed elsewhere":      {brief2("alpha/06", "homed-in: acme/other\n"), nil, "acme/other", false, "model"},
		"no checks":            {strings.Replace(brief2("alpha/06", "", ""), "checks:\n", "", 1), nil, "it has no checks", false, "model"},
		"only a person's":      {brief2("alpha/06", "", check("1", "human", "text: is it good?")), nil, "none of its checks can be run", false, "human"},
		"one is a person's":    {brief2("alpha/06", "", ci("1", "test -e x"), check("2", "human", "text: is it good?")), nil, "", false, "human"},
		"one is a model's":     {brief2("alpha/06", "", ci("1", "test -e x"), check("2", "model", "text: read it")), nil, "", false, "human"},
		"one is a service's":   {brief2("alpha/06", "", ci("1", "test -e x"), check("2", "service", "run: ./probe\nexpect:\n  - {kind: exit, op: ==, value: \"0\"}")), nil, "", false, "human"},
		"one has a need":       {brief2("alpha/06", "", ci("1", "test -e x"), ci("2", "gh pr list")), nil, "", false, "human"},
		"one waits": {brief2("alpha/06", "", ci("1", "test -e x"), check("2", "ci", "run: make\nwaits: write the target first\nexpect:\n  - {kind: exit, op: ==, value: \"0\"}")), nil,
			"check 2 waits for a builder: write the target first", false, "human"},
		"paused stream": {brief2("alpha/06", ""), tfiles{"docs/streams/alpha/README.md": fmt.Sprintf(stream2, "alpha", "paused")}, "its stream is paused", false, "model"},
		"finding":       {brief2("alpha/06", ""), tfiles{"docs/streams/findings/F-1.md": "---\nid: F-1\naffects: [alpha/06]\nseverity: high\n---\nx\n"}, "open finding F-1", false, "model"},
		"other stream":  {brief2("alpha/06", "depends: [more/01]\n"), tfiles{more + "README.md": fmt.Sprintf(stream2, "more", "active"), more + "brief-01-x.md": brief2("more/01", "")}, "", true, "model"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newRepo(t)
			fs := alpha(c.also)
			fs[path2("06")] = c.text
			g.commit(fs, "start")
			jobs := g.jobs()
			j := jobs["alpha/06"]
			if (j.Hold == "") != (c.hold == "") || !strings.Contains(j.Hold, c.hold) || j.Waits != c.waits && c.hold == "" || j.Gate != c.gate || j.Done != "" || j.Built {
				t.Errorf("hold %q waits %v gate %s, want %q %v %s", j.Hold, j.Waits, j.Gate, c.hold, c.waits, c.gate)
			}
			if o := jobs["alpha/08"]; name != "paused stream" && (o.Hold != "" || o.Gate != "model" || o.Waits) {
				t.Errorf("another brief is touched too: %+v", o)
			}
		})
	}
}

// Work that landed under the old tools and waits there for a person is not taken: what is left of it is that person's word. Its checks have
// passed, so without this it would look as if only a run were owed.
func TestLandedWorkThatWaitsForAPerson(t *testing.T) {
	const at = "docs/streams/alpha/records/03/import.jsonl"
	hash := api.Check{ID: "1", Class: "ci", Run: "test -e x", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}.Hash()
	for name, c := range map[string]struct {
		extra  string
		bucket board.Bucket
	}{
		"nobody":     {"", board.Runner},
		"human gate": {"gate: human\ngate-why: it matters\n", board.HumanGate},
		"a hold":     {"holds:\n  - {id: Q1, why: which one, state: open}\n", board.OnlyYou},
	} {
		g := newRepo(t)
		fs := alpha(tfiles{path2("03"): brief2("alpha/03", c.extra)})
		g.commit(tfiles{path2("03"): fs[path2("03")]}, "the brief")
		work := g.commit(tfiles{"x": "the work\n"}, "the work")
		fs[at] += `{"v":1,"kind":"delivery","brief":"alpha/03","at":"2026-09-01T00:00:00Z","by":{},"commit":"` + work + `","basis":"imported","delivery":{"repo":"` + repo + `","merge":"` + work + `","author":{"login":"kim","uid":1}}}` + "\n" +
			`{"v":1,"kind":"run","brief":"alpha/03","at":"2026-09-02T00:00:00Z","by":{"login":"checker","uid":7},"commit":"` + work + `","basis":"imported",` +
			`"run":{"checks":[{"id":"1","hash":"` + hash + `","result":"pass","exit":0,"output":"sha256:bb","sandbox":"netns","base":"fail"}],"verdict":"pass"}}` + "\n"
		g.commit(fs, "start")
		b, err := g.read()
		if err != nil {
			t.Fatal(err)
		}
		j := byKey(b.Jobs())["alpha/03"]
		for _, w := range b.board.Waiting {
			if w.ID == "alpha/03" && w.Bucket != c.bucket {
				t.Errorf("%s: the fixture waits as %q: %s", name, w.Bucket, w.Act)
			}
		}
		person := c.bucket != board.Runner
		if !j.Built || j.Done != "" || strings.Contains(j.Hold, "it waits for a person under the old tools") != person || (j.Hold != "") != person {
			t.Errorf("%s: built %v hold %q", name, j.Built, j.Hold)
		}
	}
}

// Whatever could start here could start for statusgen, and the other way round but for what the fleet holds on purpose. A branch named
// after a brief is somebody's claim on it.
func TestSameAnswerAsStatusgen(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(tfiles{path2("06"): brief2("alpha/06", "depends: [alpha/02]\n"), path2("07"): brief2("alpha/07", "depends: [alpha/06]\n")}), "start")
	for _, branches := range [][]string{{}, {"feat/alpha-08-something"}} {
		b, err := g.read(branches...)
		if err != nil {
			t.Fatal(err)
		}
		jobs := byKey(b.Jobs())
		n := 0
		for _, d := range b.board.Decisions {
			j, ok := jobs[string(d.ID)]
			start := ok && j.Done == "" && !j.Built && j.Hold == "" && !j.Waits
			if start != d.Eligible() && d.ID != "alpha/04" { // work in progress under the old tools stays theirs
				t.Errorf("%s with branches %v: the fleet starts it: %v (%s), statusgen: %v %+v", d.ID, branches, start, j.Hold, d.Eligible(), d.Reasons)
			}
			if start {
				n++
			}
		}
		if want := 2 - len(branches); n != want {
			t.Errorf("branches %v: %d can start, want %d", branches, n, want)
		}
	}
}

// A board that cannot be read is an error for all: a brief that is not seen would look withdrawn.
func TestBadBoardIsAnError(t *testing.T) {
	for what, change := range map[string]tfiles{
		"a stream that is no YAML":            {"docs/streams/alpha/README.md": "---\nstream: [\n---\n"},
		"a finding that is no YAML":           {"docs/streams/findings/F-1.md": "---\nid: [\n---\n"},
		"a file that belongs to no one brief": {"docs/streams/alpha/records/x.txt": "x"},
		"no brief at all":                     nil,
	} {
		g := newRepo(t)
		fs := alpha(change)
		if change == nil {
			fs = tfiles{"a.txt": "x"}
		}
		g.commit(fs, "x")
		if b, err := g.read(); err == nil {
			t.Errorf("%s: %d briefs were read", what, len(b.Jobs()))
		}
	}
	g := newRepo(t)
	g.commit(alpha(nil), "x")
	g.commit(nil, "y")
	if _, err := Read(t.Context(), g.dir, "no-such-commit", repo, nil); err == nil {
		t.Error("a commit that is not there was read")
	}
	if _, err := Read(t.Context(), t.TempDir(), "HEAD", repo, nil); err == nil {
		t.Error("a directory without a repository was read")
	}
	shallow := filepath.Join(t.TempDir(), "s")
	g.run("clone", "-q", "--depth", "1", "file://"+g.dir, shallow)
	if _, err := Read(t.Context(), shallow, "HEAD", repo, nil); err == nil || !strings.Contains(err.Error(), "shallow") {
		t.Errorf("a clone that does not show what has landed was read: %v", err)
	}
	// Git has lost an older commit, so what has landed is not known.
	hole := newRepo(t)
	first := hole.commit(alpha(nil), "x")
	hole.commit(nil, "y")
	if err := os.Remove(filepath.Join(hole.dir, ".git/objects", first[:2], first[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := hole.read(); err == nil {
		t.Error("a history with a hole was read")
	}
	// Git has lost the text of a brief. That says nothing about the brief.
	blob := g.run("rev-parse", "HEAD:"+path2("06"))
	if err := os.Remove(filepath.Join(g.dir, ".git/objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := g.read(); err == nil {
		t.Error("a repository with a hole was read")
	}
}

// A brief file that cannot be read at all is held alone, with its name and the reason, and what depends on it waits. Every other brief
// is read as before.
func TestUnreadableBriefIsHeldAlone(t *testing.T) {
	good := brief2("alpha/06", "")
	for what, c := range map[string]struct{ text, why string }{
		"bad YAML":     {strings.Replace(good, "wave: 1", "wave: [1", 1), "yaml"},
		"CRLF too":     {strings.ReplaceAll(strings.Replace(good, "wave: 1", "wave: [1", 1), "\n", "\r\n"), "yaml"},
		"not closed":   {strings.Replace(good, "\n---\n#", "\n#", 1), "not closed"},
		"a key twice":  {strings.Replace(good, "wave: 1", "wave: 1\nwave: 2", 1), "already defined"},
		"a tab":        {strings.Replace(good, "files:\n  - x", "files:\n\t- x", 1), "yaml"},
		"empty":        {"\n", "no frontmatter"},
		"no bytes":     {"empty", "it is empty"},
		"link":         {"link", "it is a symbolic link"},
		"second file":  {good, "brief-06-y.md: yaml"},
		"records only": {"gone", "no file"},
	} {
		t.Run(what, func(t *testing.T) {
			g := newRepo(t)
			fs := alpha(tfiles{path2("06"): c.text, path2("07"): brief2("alpha/07", "depends: [alpha/06]\n")})
			at := filepath.Join(g.dir, path2("06"))
			_ = os.MkdirAll(filepath.Dir(at), 0o755)
			switch what {
			case "no bytes":
				delete(fs, path2("06"))
				if err := os.WriteFile(at, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			case "link":
				delete(fs, path2("06"))
				if err := os.Symlink("brief-08-x.md", at); err != nil {
					t.Fatal(err)
				}
			case "second file":
				fs["docs/streams/alpha/brief-06-y.md"] = "---\nbrief: [\n---\n"
			case "records only":
				delete(fs, path2("06"))
			}
			if what != "second file" { // its records do not make it another board either
				fs["docs/streams/alpha/records/06/import.jsonl"] = stated("alpha/06", "verified")
			}
			g.commit(fs, "x")
			for _, mine := range [][]string{nil, {"alpha/06"}} { // landed by the fleet or not: it may have been withdrawn since
				jobs := g.jobs(mine...)
				j := jobs["alpha/06"]
				if what == "second file" && (!j.Unread || j.Done != "") || what != "second file" && (!j.Unread || len(Runs(j.Checks)) != 0 || j.Gate != "human" || !strings.HasPrefix(j.Hold, "docs/streams/alpha/")) || !strings.Contains(j.Hold, c.why) && mine == nil || j.Waits || j.Brief == "" {
					t.Errorf("%+v", j)
				}
				if what != "second file" && (j.Done != "" || jobs["alpha/07"].Hold == "" || !strings.Contains(jobs["alpha/07"].Hold, "alpha/06")) {
					t.Errorf("what depends on it: %+v", jobs["alpha/07"])
				}
				if len(jobs) != 7 || jobs["alpha/01"].Done == "" || !jobs["alpha/03"].Built || jobs["alpha/08"].Hold != "" || jobs["alpha/08"].Waits {
					t.Errorf("the others: %+v", jobs)
				}
			}
			if what == "second file" && g.jobs()["alpha/07"].Hold == "" && !g.jobs()["alpha/07"].Waits {
				t.Error("what depends on a brief with two files starts")
			}
			var out, errw bytes.Buffer
			if code := run([]string{"import", "--dir", g.dir, "--repo", repo}, &out, &errw); code != 0 || !strings.Contains(out.String(), c.why) || !strings.Contains(out.String(), "ready unattended: alpha/08") {
				t.Errorf("%d %s %s", code, out.String(), errw.String())
			}
		})
	}
}

// submodule commits a submodule at p, in the place of what was there.
func (g git2) submodule(p string) {
	g.t.Helper()
	g.run("rm", "-rq", "--cached", "--ignore-unmatch", p)
	g.run("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+","+p)
	g.run("commit", "-qm", "a submodule at "+p)
}

// statusgen says nothing about these, or says that git is broken. Each is held under its number, or named where it has none, and nothing
// else on the board changes.
func TestFilesThatAreNearlyBriefs(t *testing.T) {
	const at = "docs/streams/alpha/"
	good := brief2("alpha/06", "")
	utf16 := "\xff\xfe"
	for _, c := range good {
		utf16 += string([]byte{byte(c), 0})
	}
	moved := func(name string) tfiles { return tfiles{path2("06"): "", at + name: good} }
	for what, c := range map[string]struct {
		files tfiles
		sub   string // a submodule, put in last
		why   string // how it is held
		left  string // or by which name it is left out
	}{
		"a submodule":         {sub: path2("06"), why: "brief-06-x.md cannot be read: it is a submodule"},
		"a directory":         {files: tfiles{path2("06"): "", path2("06") + "/a.txt": "x"}, why: "it is a directory"},
		"empty frontmatter":   {files: tfiles{path2("06"): "---\n---\n# T\n"}, why: "names no schema"},
		"no schema":           {files: tfiles{path2("06"): strings.Replace(good, "schema: brief-v2\n", "", 1)}, why: "names no schema"},
		"no frontmatter":      {files: tfiles{path2("06"): "# T\n\nText.\n"}, why: "cannot be read: no frontmatter"},
		"capital B":           {files: moved("Brief-06-x.md"), why: "its name must be brief-06-<words>.md"},
		"one digit":           {files: moved("brief-6-x.md"), why: "its name must be brief-06-<words>.md"},
		"an underscore":       {files: moved("brief_06_x.md"), why: "its name must be brief-06-<words>.md"},
		"byte order mark":     {files: tfiles{path2("06"): "\xef\xbb\xbf" + good}, why: "byte order mark"},
		"UTF-16":              {files: tfiles{path2("06"): utf16}, why: "byte order mark"},
		"CR alone":            {files: tfiles{path2("06"): strings.ReplaceAll(good, "\n", "\r")}, why: "CR alone"},
		"a conflict on top":   {files: tfiles{path2("06"): "<<<<<<< ours\n" + good + "=======\n" + good + ">>>>>>> theirs\n"}, why: "unresolved merge conflict"},
		"a conflict below":    {files: tfiles{path2("06"): good + "\n<<<<<<< ours\na\n=======\nb\n>>>>>>> theirs\n"}, why: "unresolved merge conflict"},
		"a text about one":    {files: tfiles{path2("06"): good + "\n<<<<<<< ours\nis what git writes.\n"}},
		"two, one torn":       {files: tfiles{path2("06"): good + "\n<<<<<<< ours\na\n=======\nb\n>>>>>>> theirs\n", at + "brief-06-y.md": good}, why: inConflict},
		"two files":           {files: tfiles{at + "brief-06-y.md": good}, why: "there is a second file with its number, " + at + "brief-06-y.md"},
		"two, one misnamed":   {files: tfiles{at + "Brief-06-y.md": good}, why: "there is a second file with its number, " + at + "Brief-06-y.md"},
		"two, one no brief":   {files: tfiles{at + "brief-06-y.md": "# Notes\n"}, why: "there is a second file with its number, " + at + "brief-06-y.md"},
		"two, none readable":  {files: tfiles{path2("06"): "# A\n", at + "brief-06-y.md": "# B\n"}, why: "there is a second file with its number, " + at + "brief-06-y.md"},
		"one line":            {files: tfiles{path2("06"): "# T"}, why: "cannot be read: no frontmatter"},
		"a zero too many":     {files: moved("brief-006-x.md"), why: "its file says number 006 and its text 06"},
		"no number":           {files: moved("brief-x.md"), left: at + "brief-x.md"},
		"a number too long":   {files: moved("brief-12345-x.md"), left: at + "brief-12345-x.md"},
		"other notes":         {files: tfiles{at + "briefing.md": "# N\n", at + "notes-06.md": "# N\n", at + "abrief-06-x.md": good, at + "brief-06-x.md.txt": good, "docs/streams/witnesses/brief-06-x.md": good, "docs/archive/old/README.md": fmt.Sprintf(stream2, "old", "done"), "docs/archive/old/brief-x.md": "# N\n", "docs/archive/alpha/README.md": fmt.Sprintf(stream2, "alpha", "done"), "docs/archive/alpha/brief-x.md": "# N\n", at + "torn.md": "<<<<<<< a\nx\n=======\ny\n>>>>>>> b\n"}},
		"below the stream":    {files: tfiles{at + "later/brief-06-x.md": good}, left: at + "later/brief-06-x.md"},
		".markdown":           {files: moved("brief-06-x.markdown"), why: "its name must be brief-06-<words>.md"},
		"two, one done":       {files: tfiles{at + "done/brief-06-y.md": good}, why: "there is a second file with its number, " + at + "done/brief-06-y.md"},
		"two, one archived":   {files: tfiles{"docs/archive/alpha/brief-06-y.md": good}, why: "there is a second file with its number, docs/archive/alpha/brief-06-y.md"},
		"a stream that rests": {files: tfiles{"docs/streams/beta/README.md": fmt.Sprintf(stream2, "beta", "done"), "docs/streams/README.md": "# S\n\n"}},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			for _, records := range []bool{true, false} {
				g := newRepo(t)
				fs := alpha(tfiles{path2("07"): brief2("alpha/07", "depends: [alpha/06]\n")})
				for p, text := range c.files {
					if text == "" {
						delete(fs, p)
					} else {
						fs[p] = text
					}
				}
				if c.files[path2("06")+"/a.txt"] != "" {
					delete(fs, path2("06"))
				}
				if records && c.why != "" {
					fs[at+"records/06/import.jsonl"] = stated("alpha/06", "verified")
				}
				g.commit(fs, "x")
				if c.sub != "" {
					g.submodule(c.sub)
				}
				b, err := g.read()
				if err != nil {
					t.Fatal(err)
				}
				jobs := byKey(b.Jobs())
				for key := range jobs {
					if !fact.BriefNum(fact.ID(key).Num()) {
						t.Errorf("a job without a number: %q", key)
					}
				}
				if len(b.Jobs()) != len(jobs) {
					t.Errorf("a job twice: %+v", b.Jobs())
				}
				if want := slices.DeleteFunc([]string{c.left}, func(s string) bool { return s == "" }); !slices.Equal(b.Unnamed, want) {
					t.Errorf("left out %q, want %q", b.Unnamed, want)
				}
				var out bytes.Buffer
				b.summarize(&out)
				told := out.String() + jobs["alpha/006"].Hold
				if !strings.Contains(told, c.why) || !strings.Contains(out.String(), c.left) || !strings.Contains(out.String(), "ready unattended: alpha/08") {
					t.Errorf("it is not told:\n%s", out.String())
				}
				j, next := jobs["alpha/06"], jobs["alpha/07"]
				if c.why == "" && c.left == "" && len(jobs) != 7 {
					t.Errorf("%d jobs: %+v", len(jobs), jobs)
				}
				if c.why != "" && !strings.Contains(j.Hold+jobs["alpha/006"].Hold, c.why) {
					t.Errorf("held for another reason: %q", j.Hold)
				}
				if strings.Count(j.Hold, inConflict) > 1 {
					t.Errorf("told twice: %q", j.Hold)
				}
				if c.why != "" && what != "a zero too many" && (!j.Unread || j.Hold == "" || j.Done != "" || j.Built) {
					t.Errorf("not held: %+v", j)
				}
				if (c.why != "" || c.left != "") && next.Hold == "" && !next.Waits {
					t.Errorf("what depends on it starts: %+v", next)
				}
				if c.why == "" && c.left == "" && (j.Hold != "" || !next.Waits) {
					t.Errorf("held for nothing: %+v %+v", j, next)
				}
				if jobs["alpha/01"].Done == "" || !jobs["alpha/03"].Built || jobs["alpha/08"].Hold != "" {
					t.Errorf("the others: %+v", jobs)
				}
			}
		})
	}
}

func TestMisnamedBriefIsHeldUnderItsNumber(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(tfiles{"docs/streams/alpha/Brief-12-x.md": brief2("alpha/12", ""), path2("08"): brief2("alpha/08", "depends: [alpha/12]\n")}), "x")
	if j := g.jobs(); !j["alpha/12"].Unread || !strings.Contains(j["alpha/12"].Hold, "its name must be brief-12-<words>.md") || !strings.Contains(j["alpha/08"].Hold, "alpha/12") {
		t.Errorf("%+v", j)
	}
}

// Checks that cannot be read hold a brief that is open. What is finished needs its text no more.
func TestChecksThatCannotBeRead(t *testing.T) {
	g := newRepo(t)
	bad := func(id string) string { return strings.Replace(brief2(id, ""), "checks:\n", "checks: 3\nold:\n", 1) }
	g.commit(alpha(tfiles{path2("06"): bad("alpha/06"), path2("09"): bad("alpha/09"), "docs/streams/alpha/records/09/import.jsonl": stated("alpha/09", "verified")}), "x")
	jobs := g.jobs()
	if j := jobs["alpha/06"]; j.Done != "" || !j.Unread || !strings.Contains(j.Hold, "a part of it cannot be read") {
		t.Errorf("open: %+v", j)
	}
	if j := jobs["alpha/09"]; j.Done == "" || j.Unread {
		t.Errorf("finished: %+v", j)
	}
}

// The brief that a file is about, by its place and name.
func TestWhichBriefAFileIsAbout(t *testing.T) {
	for p, want := range map[string]string{
		"docs/streams/a/brief-01-x.md": "a/01", "docs/streams/a/brief-01b-x-y.md": "a/01b", "docs/streams/a/brief-01.md": "a/01", "docs/archive/a/brief-01-x.md": "a/01", "docs/streams/a/done/brief-01-x.md": "a/01",
		"docs/streams/a/issue-7.md": "a/issue-7", "docs/streams/a/done/app-issue-7.md": "a/app-issue-7", "docs/streams/a/records/01": "a/01", "docs/streams/a/records/01/b/c.jsonl": "a/01", "docs/streams/a/records/issue-7/x": "a/issue-7",
		"docs/streams/a/brief-x.md": "", "docs/streams/a/brief-01-x.md.txt": "", "x/docs/streams/a/brief-01-x.md": "", "docs/streams/a/b/brief-01-x.md": "", "docs/streams/a/records/x.txt": "", "docs/streams/a/README.md": "", "docs/other/a/brief-01-x.md": "", "docs/streams/brief-01-x.md": "",
	} {
		if got := string(idOf(p)); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
	for why, want := range map[string]bool{"git log: exit status 128": true, "x: no such object": true, "it uses git x": false, "no such object x": false} {
		if ofGit(why) != want {
			t.Errorf("%q: %v", why, !want)
		}
	}
}

// Both sides of a merge are there, and not only a text about it. A git that cannot be asked is an error.
func TestTornText(t *testing.T) {
	const whole = "a\n<<<<<<< ours\nb\n=======\nc\n>>>>>>> theirs\n"
	for text, want := range map[string]bool{whole: true, strings.ReplaceAll(whole, "=\n", "=\r\n"): true, strings.ReplaceAll(whole, "<<<<<<<", " <<<<<<<"): false, strings.ReplaceAll(whole, "=======", " ======="): false,
		strings.ReplaceAll(whole, "=======", "======= x"): false, strings.ReplaceAll(whole, ">>>>>>>", " >>>>>>>"): false, "a\n<<<<<<< ours\nb\n": false} {
		if conflict.MatchString(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
	g := newRepo(t)
	g.commit(tfiles{"a": "x"}, "x")
	if l, err := (&Board{Commit: g.run("rev-parse", "HEAD")}).torn(t.Context(), g.dir, nil); err != nil || l != nil {
		t.Errorf("nothing is torn: %v %v", l, err)
	}
	if _, err := (&Board{Commit: "no-such"}).torn(t.Context(), g.dir, nil); err == nil {
		t.Error("no such commit, and no error")
	}
}

// Without these a stream would look empty, or as if nothing in it had ever been done. Then nothing is read at all.
func TestStreamThatIsNoDirectory(t *testing.T) {
	for _, p := range []string{"docs/streams/beta", "docs/streams/alpha/records"} {
		g := newRepo(t)
		g.commit(alpha(nil), "x")
		if _, err := g.read(); err != nil {
			t.Fatal(err)
		}
		g.submodule(p)
		if _, err := g.read(); err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("%s: %v", p, err)
		}
	}
	link := func(p string) git2 {
		g := newRepo(t)
		g.commit(alpha(tfiles{"docs/streams/VERSION": "1"}), "x")
		if err := os.Symlink("alpha", filepath.Join(g.dir, p)); err != nil {
			t.Fatal(err)
		}
		g.commit(nil, "y")
		return g
	}
	if _, err := link("docs/streams/beta").read(); err == nil || !strings.Contains(err.Error(), "docs/streams/beta") {
		t.Error(err)
	}
	for _, p := range []string{"docs/streams/notes.md", "docs/streams/alpha/notes", "beta"} { // these are no streams
		if _, err := link(p).read(); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

// Work that is on main under its brief's name is not built again, though no record says so yet, and the owner is told which commit it was.
func TestLandedWithoutARecord(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(nil), "x")
	sha := g.commit(tfiles{"x": "x"}, "the work\n\nBrief: alpha/06")
	if j := g.jobs()["alpha/06"]; !strings.Contains(j.Hold, sha[:7]) {
		t.Errorf("%+v", j)
	}
}

// What an open brief waits for is in Depends in full, whichever list of the brief names it: the job may be submitted before that is done.
func TestGatesAreDependencies(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(tfiles{path2("08"): brief2("alpha/08", "gates: [alpha/01, alpha/06]\n")}), "x") // 01 is finished
	if j := g.jobs()["alpha/08"]; !slices.Equal(j.Depends, []string{"alpha/01", "alpha/06"}) || !j.Waits || j.Hold != "" {
		t.Errorf("%+v", j)
	}
}

// The same in a repository that is not converted, where the board lists the brief whatever its file says.
func TestUnreadableOldBriefIsHeldAlone(t *testing.T) {
	g := newRepo(t)
	const row = "| %s | X | 1 | todo | — | — |\n"
	old := "---\nschema: brief-v2\nbrief: old/%s\ntitle: T\nwave: 1\ndepends: [%s]\nunblocks: []\neffort: S\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nauthored: 2026-08-01\nsources: []\n---\n# T\n\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 1 | check:ci | `test -e x` | exit 0 |\n"
	g.commit(tfiles{"docs/streams/old/README.md": "---\nstream: old\nstatus: active\n---\n| # | Brief | Wave | Status | Verified | Reviewed |\n|---|---|---|---|---|---|\n" + fmt.Sprintf(row+row+row, "01", "02", "03") + strings.Replace(fmt.Sprintf(row, "04"), "todo", "implemented", 1) + fmt.Sprintf(row, "05"),
		"docs/streams/old/brief-04-x.md": fmt.Sprintf(old, "04", ""), "docs/streams/old/brief-06-x.md": "# T", "docs/streams/old/brief-07-x.md": "# T\n", "docs/streams/old/brief-07-y.md": "# U\n", "docs/streams/old/Brief-05-x.md": fmt.Sprintf(old, "05", ""),
		"docs/streams/old/brief-01-x.md": strings.Replace(fmt.Sprintf(old, "01", ""), "wave: 1", "wave: [1", 1), "docs/streams/old/brief-02-x.md": fmt.Sprintf(old, "02", "old/01"), "docs/streams/old/brief-03-x.md": fmt.Sprintf(old, "03", "")}, "x")
	jobs := g.jobs()
	// 04 landed, and no change of main says so: that is noted, and it can be read all the same. 05 has a row and no file that can be told from notes.
	if j := jobs["old/04"]; !j.Built || strings.Contains(j.Hold, "cannot be read") {
		t.Errorf("%+v", j)
	}
	if j := jobs["old/05"]; !j.Unread || !strings.Contains(j.Hold, "no brief file") {
		t.Errorf("%+v", j)
	}
	if b, err := g.read(); err != nil || !slices.Equal(b.Unnamed, []string{"docs/streams/old/Brief-05-x.md"}) {
		t.Errorf("%+v %v", b, err)
	}
	if j := jobs["old/01"]; !j.Unread || !strings.Contains(j.Hold, "cannot be read: yaml") || jobs["old/02"].Hold == "" && !jobs["old/02"].Waits || jobs["old/03"].Hold != "" || jobs["old/03"].Waits || len(jobs) != 7 || jobs["old/07"].Hold != "docs/streams/old/brief-07-x.md cannot be read: it has no frontmatter; there is a second file with its number, docs/streams/old/brief-07-y.md" || !strings.Contains(jobs["old/06"].Hold, "cannot be read: it has no frontmatter") {
		t.Errorf("%+v", jobs)
	}
}

// A brief whose records cannot be trusted is held, and the others are read. Here somebody wrote into the state that the conversion wrote.
func TestSpoiledRecordHoldsItsBrief(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(nil), "the conversion")
	fs := alpha(nil)
	at := "docs/streams/alpha/records/03/import.jsonl"
	if fs[at] == "" {
		t.Fatal("the fixture has no such file")
	}
	g.commit(tfiles{at: strings.ReplaceAll(fs[at], "implemented", "verified")}, "forged")
	jobs := g.jobs()
	if j := jobs["alpha/03"]; j.Done != "" || !j.Built || j.Unread || strings.Contains(j.Hold, "second file") || !strings.Contains(j.Hold, "a part of it cannot be read") {
		t.Errorf("%+v", j)
	}
	if jobs["alpha/02"].Done == "" || len(jobs) != 7 {
		t.Errorf("the others: %+v", jobs)
	}
}

// Withdrawn stays withdrawn, also when the fleet landed the brief before.
func TestWithdrawnAfterItsLanding(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(tfiles{path2("08"): strings.Replace(alpha(nil)[path2("08")], "depends: [", "depends: [alpha/05, ", 1)}), "x")
	if !strings.Contains(alpha(nil)[path2("08")], "depends: [") {
		t.Fatal("the fixture has no such line")
	}
	jobs := g.jobs("alpha/05")
	if _, ok := jobs["alpha/05"]; ok || jobs["alpha/08"].Hold == "" {
		t.Errorf("%+v", jobs["alpha/08"])
	}
}

// What a worker without logins and without anybody to ask cannot run, or could not judge.
func TestCannot(t *testing.T) {
	ok := []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	c := func(f func(c *api.Check)) api.Check {
		c := api.Check{ID: "1", Class: "ci", Run: "make test", Expect: ok}
		f(&c)
		return c
	}
	run := func(s string) api.Check { return c(func(c *api.Check) { c.Run = s }) }
	for name, x := range map[string]struct {
		c    api.Check
		want string
	}{
		"plain":            {c(func(*api.Check) {}), ""},
		"host":             {c(func(c *api.Check) { c.Class = "host" }), ""},
		"tree":             {c(func(c *api.Check) { c.Env = "tree" }), ""},
		"a tool inside":    {run(`t=$(mktemp) && go test ./... > "$t" && grep -q ok "$t"`), ""},
		"human":            {c(func(c *api.Check) { c.Class = "human" }), "a person answers it"},
		"model":            {c(func(c *api.Check) { c.Class = "model" }), "somebody who reads"},
		"service":          {c(func(c *api.Check) { c.Class = "service" }), "class"},
		"cluster":          {c(func(c *api.Check) { c.Class = "cluster" }), "class"},
		"no class":         {c(func(c *api.Check) { c.Class = "" }), "class"},
		"unknown class":    {c(func(c *api.Check) { c.Class = "moon" }), "class"},
		"waits":            {c(func(c *api.Check) { c.Waits = "do it" }), "waits for a builder"},
		"target elsewhere": {c(func(c *api.Check) { c.Target = "the live site" }), "the live site"},
		"service env":      {c(func(c *api.Check) { c.Env = "service:db" }), "service:db"},
		"named host":       {c(func(c *api.Check) { c.Env = "host:laptop" }), "host:laptop"},
		"unknown env":      {c(func(c *api.Check) { c.Env = "moon" }), "moon"},
		"needs":            {c(func(c *api.Check) { c.Needs = []string{"database"} }), "needs"},
		"another repo":     {c(func(c *api.Check) { c.Repos = []string{"other"} }), "another repository"},
		"no command":       {run(" "), "no command"},
		"no expectation":   {c(func(c *api.Check) { c.Expect = nil }), "no matcher"},
		"only unknown":     {c(func(c *api.Check) { c.Expect = []fact.Expect{{Kind: "exit", Op: "unknown", Value: "4"}} }), "no matcher"},
		"unknown matcher":  {c(func(c *api.Check) { c.Expect = []fact.Expect{{Kind: "smell", Value: "x"}} }), "unknown matcher"},
		"empty contains":   {c(func(c *api.Check) { c.Expect = []fact.Expect{{Kind: "stdout", Op: "contains"}} }), "no value"},
		"any output":       {c(func(c *api.Check) { c.Expect = []fact.Expect{{Kind: "stdout", Op: "regex", Value: ".*"}} }), "any result meets what it expects (stdout regex .*)"},
		"other shell":      {c(func(c *api.Check) { c.Tags = []string{"shell:pwsh"} }), "pwsh"},
		"no-op":            {run(": all good"), "does nothing"},
		"comment":          {run("# go test"), "does nothing"},
		"forge":            {run("gh pr view 1"), "needs"},
		"kubectl":          {run("kubectl get pods"), "needs"},
		"psql":             {run("psql -c 'select 1'"), "needs"},
		"network":          {run("curl -f https://example.com"), "needs"},
		"home":             {run("cat ~/.config/x"), "home directory"},
		"variable":         {run(`test -n "$SOME_SETTING"`), "SOME_SETTING"},
		"delivery":         {run(`git show "${ASSAY_DELIVERY_SHA:-}"`), "delivered"},
	} {
		got := Cannot(x.c)
		if (got == "") != (x.want == "") || !strings.Contains(got, x.want) {
			t.Errorf("%s: %q, want %q", name, got, x.want)
		}
		if n := len(Runs([]api.Check{x.c})); (n == 1) != (x.want == "") {
			t.Errorf("%s: %d are handed to a worker", name, n)
		}
		if u := Unread([]api.Check{x.c}); (u == "") != (x.want == "") {
			t.Errorf("%s: the owner is told %q", name, u)
		}
	}
}

// An expectation that nothing fails, or that a failing command meets, is no statement that a worker could judge.
func TestExpectationsThatSayNothing(t *testing.T) {
	for _, c := range []struct {
		run, expect string // expect: kind op value, several with ";"
		want        string
	}{
		{"x", "lines >= 0", "any result meets"}, {"x", "lines >= -1", "any result meets"}, {"x", "lines >= 1", ""}, {"x", "lines <= 0", ""}, {"x", "lines == 0", ""},
		{"x", "stdout >= 0", "any result meets"}, {"x", "stdout >= 1", ""}, {"x", "stdout <= 1", ""},
		{"x", "stdout regex .*", "any result meets"}, {"x", "output regex (?s)^.*$", "any result meets"}, {"x", "stderr regex x*", "any result meets"}, {"x", "stdout regex (?m)^", "any result meets"},
		{"x", "stdout regex (ok)?", "any result meets"}, {"x", "stdout regex ok|", "any result meets"}, {"x", "stdout regex \\A(?:ok)?", "any result meets"},
		{"x", "stdout regex .+", ""}, {"x", "stdout regex ^$", ""}, {"x", "stdout regex \\A\\z", ""}, {"x", "stdout regex ^[^E]*$", ""}, {"x", "stdout regex ^ok", ""}, {"x", "stdout regex (?m)^\\d*$", ""},
		{"x", "lines excludes a\nb", "any result meets"}, {"x", "lines excludes a", ""}, {"x", "stdout excludes a\nb", ""}, {"x", "compare == ./a", "any result meets"}, {"x", "compare == b", ""},
		{"x", "lines >= 0;stdout regex .*", "lines >= 0, stdout regex .*"}, {"x", "lines >= 0;stdout contains ok", ""}, {"x", "exit == 0;stdout regex .*", ""}, // the exit is a statement
		{"x", "exit == 0", ""}, {"x", "exit == 1", ""}, {"x", "exit <= 0", ""}, {"x", "exit >= 1", ""}, {"x", "exit >= 1;exit unknown 2", ""}, // it must fail, and says so
		{"x", "exit >= 0", "also passes when its command fails (exit >= 0)"}, {"x", "exit <= 1", "also passes when"}, {"x", "exit <= 255", "also passes when"}, {"x", "exit >= 0;stdout contains ok", "also passes when"},
		{"x", "exit unknown 1;exit <= 1", "also passes when"}, {"x", "exit unknown 7;exit <= 7", "also passes when"}, {"x", "exit <= 1;exit == 0", ""},
		{"x", "exit == 300", "no exit meets"}, {"x", "exit <= -1", "no exit meets"}, {"x", "exit unknown 0;exit == 0", "no exit meets"}, {"x", "exit == 0;exit == 1", "no exit meets"},
		// For grep and diff exit 1 is an answer, if something else says which one is wanted.
		{"grep -c x f", "exit <= 1;stdout == 0", ""}, {"git grep -c x", "exit <= 1;stdout <= 3", ""}, {"diff a b", "exit <= 1;stdout excludes FAIL", ""}, {"diff a b", "exit <= 1;exit unknown 2;lines <= 4", ""},
		{"grep -c x f", "exit <= 1", "also passes when"}, {"grep -c x f", "exit <= 1;stdout regex .*", "also passes when"}, {"grep -c x f", "exit <= 2;stdout == 0", "also passes when"},
		{"go test ./... | grep ok", "exit <= 1;stdout contains ok", "also passes when"}, {"grep x f || ./y", "exit <= 1;stdout contains ok", "also passes when"}, {"./grep.sh x", "exit <= 1;stdout contains ok", "also passes when"},
	} {
		k := api.Check{ID: "1", Class: "ci", Run: c.run}
		for _, e := range strings.Split(c.expect, ";") {
			f := strings.SplitN(e, " ", 3)
			x := fact.Expect{Kind: f[0], Op: f[1], Value: f[2]}
			if x.Kind == "compare" {
				x.Path = "a"
			}
			k.Expect = append(k.Expect, x)
		}
		if got := Cannot(k); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %s: %q, want %q", c.run, c.expect, got, c.want)
		}
	}
	// It is the owner's, and with no other check the job does not start.
	g := newRepo(t)
	nothing := check("2", "ci", "run: make\nexpect:\n  - {kind: lines, op: \">=\", value: \"0\"}")
	g.commit(alpha(tfiles{path2("06"): brief2("alpha/06", "", nothing), path2("07"): brief2("alpha/07", "", ci("1", "test -e x"), nothing)}), "x")
	jobs := g.jobs()
	if j := jobs["alpha/06"]; !strings.Contains(j.Hold, "none of its checks can be run by the fleet (2: any result meets what it expects (lines >= 0))") {
		t.Errorf("%q", j.Hold)
	}
	if j := jobs["alpha/07"]; j.Hold != "" || j.Gate != "human" || len(Runs(j.Checks)) != 1 || !strings.Contains(Unread(j.Checks), "2 (any result meets what it expects (lines >= 0))") {
		t.Errorf("%q %s %s", j.Hold, j.Gate, Unread(j.Checks))
	}
}

// What no worker settles is named to the owner, and so is the part of an expectation that no matcher covers.
func TestUnread(t *testing.T) {
	plain := api.Check{ID: "1", Class: "ci", Run: "true x", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	half := plain
	half.ID, half.Unmatched = "2", []string{"and the page\n reads well"}
	person := api.Check{ID: "3", Class: "human", Text: "is it fine?"}
	if got := Unread([]api.Check{plain}); got != "" {
		t.Error(got)
	}
	got := Unread([]api.Check{plain, half, person})
	if !strings.Contains(got, "settle them yourself: 3 (a person answers it: is it fine?)") || !strings.Contains(got, "2 (and the page reads well)") || strings.Contains(got, "1 (") {
		t.Error(got)
	}
	var many []api.Check
	for i := range 20 {
		many = append(many, api.Check{ID: fmt.Sprint(i), Class: "human", Text: strings.Repeat("long ", 200)})
	}
	if got := Unread(many); len(got) > 2500 || !strings.Contains(got, "and 14 more") {
		t.Errorf("%d bytes: %s", len(got), got)
	}
}

// Two checks with one id: evidence of the first must not stand for the second.
func TestSameIDTwice(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(tfiles{path2("06"): brief2("alpha/06", "", ci("1", "test -e x"), ci("1", "test -e y"))}), "start")
	j := g.jobs()["alpha/06"]
	if !strings.Contains(j.Hold, "used twice") || g.jobs()["alpha/07"].Hold != "" {
		t.Errorf("hold %q, %+v", j.Hold, j.Checks)
	}
}

// A repository from before the conversion: a Markdown board, a Verify table, expectations in words.
func TestOldFormat(t *testing.T) {
	const board = "---\nstream: old\nstatus: active\n---\n| # | Brief | Wave | Status | Verified | Reviewed |\n|---|---|---|---|---|---|\n" +
		"| 01 | One | 1 | done | 2026-08-02 x | 2026-08-02 human:kim |\n| 02 | Two | 1 | implemented | — | — |\n| 03 | Three | 1 | in-progress | — | — |\n| 04 | Four | 1 | todo | — | — |\n| 05 | Five | 1 | todo | — | — |\n| 06 | Six | 1 | withdrawn | — | — |\n"
	brief := func(num, depends, rows string) string {
		return "---\nschema: brief-v2\nbrief: old/" + num + "\ntitle: T\nwave: 1\ndepends: [" + depends + "]\nunblocks: []\neffort: S\ngate: model\nrisk: {regulatory: \"no\", customer: \"no\", irreversible: \"no\", sensitive-data: \"no\"}\nissues: []\nauthored: 2026-08-01\nsources: []\n---\n# T\n\n## Context\n\nfiles:\n- `a.go`\n\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n" + rows + "\n\n## Evidence\n"
	}
	rows := strings.Join([]string{"| 1 | check:ci | `test -e a \\| cat` | exit 0; output contains `a` |", "| 2 | check | `true x` | it looks right |", "| 3 | gate:human | look at it | fine |", "| 4 | check | `make y` | output contains `a` or `b` |",
		"| 5 | check | `make z` | exit 0; and the page reads well |"}, "\n")
	g := newRepo(t)
	fs := tfiles{"docs/streams/old/README.md": board}
	for _, n := range []string{"01", "02", "03", "05", "06"} {
		fs["docs/streams/old/brief-"+n+"-x.md"] = brief(n, "", "| 1 | check:ci | `test -e x` | exit 0 |")
	}
	fs["docs/streams/old/brief-04-x.md"] = brief("04", "old/02", rows)
	g.commit(fs, "start")
	jobs := g.jobs()
	if len(jobs) != 5 || jobs["old/01"].Done == "" || !jobs["old/02"].Built || !strings.Contains(jobs["old/03"].Hold, "in progress") || jobs["old/05"].Hold != "" || jobs["old/05"].Gate != "model" {
		t.Errorf("%+v", jobs)
	}
	j := jobs["old/04"]
	var ids []string
	for _, c := range Runs(j.Checks) {
		ids = append(ids, c.ID)
	}
	if !j.Waits || j.Hold != "" || j.Gate != "human" || len(j.Checks) != 5 || j.Checks[0].Run != "test -e a | cat" || !slices.Equal(ids, []string{"1", "5"}) {
		t.Errorf("run %v of %+v", ids, j)
	}
	for _, id := range []string{"2 (", "3 (", "4 (", "5 (and the page reads well)"} { // words that no run settles are the owner's, not a pass
		if !strings.Contains(Unread(j.Checks), id) {
			t.Errorf("the owner is not told of %s in %q", id, Unread(j.Checks))
		}
	}
	if got := Undeclared(j.Brief, []string{"a.go", "b.sh"}, nil); !strings.HasSuffix(got, "does not name: b.sh") {
		t.Errorf("the old files list: %q", got)
	}
}

func TestImport(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(nil), "start")
	g.run("branch", "feat/alpha-08-x")
	g.run("remote", "add", "origin", g.dir)
	for _, c := range []struct {
		args []string
		held bool
	}{{nil, false}, {[]string{"--branches"}, true}} {
		var out, errw bytes.Buffer
		if code := run(append([]string{"import", "--dir", g.dir, "--repo", repo, "--json"}, c.args...), &out, &errw); code != 0 {
			t.Fatal(code, errw.String())
		}
		var jobs []Job
		if err := json.Unmarshal(out.Bytes(), &jobs); err != nil {
			t.Fatal(err)
		}
		if held := byKey(jobs)["alpha/08"].Hold != ""; len(jobs) != 7 || held != c.held {
			t.Errorf("%v: %d jobs, a branch holds its brief: %v", c.args, len(jobs), held)
		}
	}
	var out, errw bytes.Buffer
	if code := run([]string{"import", "--dir", g.dir, "--repo", repo}, &out, &errw); code != 0 || !strings.Contains(out.String(), "7 checks, of which a worker can run and judge 7") {
		t.Errorf("%d %s %s", code, out.String(), errw.String())
	}
	g.commit(alpha(tfiles{path2("06"): brief2("alpha/06", "depends: [alpha/07]\n"), path2("07"): "no text\n", path2("08"): brief2("alpha/08", "gate: human\ngate-why: x\n"), path2("09"): brief2("alpha/09", ""), path2("10"): brief2("alpha/10", "depends: [alpha/09]\n")}), "x")
	out.Reset()
	if code := run([]string{"import", "--dir", g.dir, "--repo", repo}, &out, &errw); code != 0 || !strings.Contains(out.String(), "ready unattended: alpha/09\n") || !strings.HasSuffix(out.String(), "todo: 1 run and land unattended, 1 run and then need the owner's approval, 1 wait for other briefs, 2 need the owner first\n") {
		t.Errorf("%d %s", code, out.String())
	}
	for _, args := range [][]string{nil, {"export", "--dir", g.dir}, {"import"}, {"import", "--dir", g.dir, "more"}, {"import", "--none"}} {
		var out, errw bytes.Buffer
		if code := run(args, &out, &errw); code != 2 || out.Len() != 0 || !strings.Contains(errw.String(), "fleet briefs import --dir D") {
			t.Errorf("%q: %d %q %q", args, code, out.String(), errw.String())
		}
	}
	g.run("remote", "remove", "origin")
	for what, args := range map[string][]string{"no repository": {"import", "--dir", t.TempDir()}, "claims that cannot be asked for": {"import", "--dir", g.dir, "--repo", repo, "--branches"}, "no such commit": {"import", "--dir", g.dir, "--commit", "none"}} {
		var out, errw bytes.Buffer
		if code := run(args, &out, &errw); code != 2 || out.Len() != 0 || !strings.HasPrefix(errw.String(), "fleet briefs: ") {
			t.Errorf("%s: %d %q %q", what, code, out.String(), errw.String())
		}
	}
	shut, err := os.Open(os.DevNull) // it cannot be written to
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = shut.Close() }()
	if code := run([]string{"import", "--dir", g.dir, "--repo", repo, "--json"}, shut, &errw); code != 2 {
		t.Errorf("a list that could not be written: %d", code)
	}
}

func TestNamed(t *testing.T) {
	got := Named("Brief: a/01\n```\nBrief: a/02\n```\nBrief: cell:App:Beta:05.\nAuthors: a/03\n text Brief: a/04\r\n  Brief: A/06\r\n")
	if !slices.Equal(got, []string{"a/01", "beta/05", "a/06"}) {
		t.Error(got)
	}
	for body, want := range map[string]int{
		"Brief: a/01,": 1, "Brief: a/01;": 1, "Brief: a/01:": 1, "Brief: a/01 .": 1,
		"````\n```\nBrief: a/01\n```\n````\n": 0, "```\n````\nBrief: a/01": 1, // only a fence as long as the first ends a block
		"~~~\n```\nBrief: a/01\n~~~": 0, "~~~\nBrief: a/01\n~~~": 0, "~~~ x`y\nBrief: a/01\n~~~": 0, "Brief: a:01": 1, "```\n``` x\nBrief: a/01\n```": 0, "```x``` y\nBrief: a/01": 1, "``\nBrief: a/01": 1,
	} {
		if got := Named(body); len(got) != want || want == 1 && got[0] != "a/01" {
			t.Errorf("%q: %q", body, got)
		}
	}
}

func TestCheckPaths(t *testing.T) {
	own := "docs/streams/alpha/brief-03-x.md"
	for _, p := range []string{own, "docs/streams/b/brief-01.md", ".github/workflows/ci.yml", "/.github/x", "./.github/x", "a/../.github/x", ".GitHub/x", ".claude/guardrails/x", "tools/skillslint/main.go",
		"docs/verify.d/x.sh", "a/testdata/b/c", "STATUS.md", "docs/protected-paths.md", "docs/streams/.history.jsonl", "docs/streams/verify-outcomes.jsonl", "docs/streams/verify-outcomes/x.json", "docs/streams/a/records/01/x.jsonl", "docs/streams/a/README.md", "docs/streams/a/brief-01.md", "docs/streams/witnesses/a.json", "a\\.github\\..\\..\\status.md", ""} {
		if CheckPaths([]string{"main.go", p}, own) == "" {
			t.Errorf("%q is not protected", p)
		}
	}
	five := "1/.gitignore 2/.gitignore 3/.gitignore 4/.gitignore 5/.gitignore"
	for more, want := range map[string]string{"": "5/.gitignore (it can switch a check off)", " 6/.gitignore": "5/.gitignore (it can switch a check off), and more", " 6/.gitignore 7/.gitignore": "5/.gitignore (it can switch a check off), and more"} {
		if got := CheckPaths(strings.Fields(five+more), ""); !strings.HasSuffix(got, want) {
			t.Errorf("%s: %q", more, got)
		}
	}
	if got := CheckPaths([]string{"main.go", "docs/README.md", "x/briefs.md", "github/x", "testdata.go", "docs/streams/README.md", "docs/streams/a/notes.md", "docs/streams/a/brief-01.txt", "docs/streams/a/abrief-01.md", "docs/status.md", "docs/streams2/a/README.md", "a/docs/streams/a/README.md"}, own); got != "" {
		t.Error(got)
	}
}

// What can switch a check off needs the owner in any directory, whether the brief names the directory, the file itself or nothing, and is
// undone for the second run.
func TestFilesThatSwitchACheckOff(t *testing.T) {
	for _, p := range []string{".gitattributes", ".gitignore", "pytest.ini", ".pytest.ini", "pytest.toml", "conftest.py", "tox.ini", "setup.cfg", "pyproject.toml", "package.json", "jest.config.js", "jest.config.json", "vitest.config.ts",
		"vitest.workspace.ts", "vite.config.mts", ".golangci.yml", ".golangci.yaml", "golangci.toml", ".mocharc.cjs", ".eslintrc.json", "eslint.config.mjs", ".coveragerc", ".flake8", "ruff.toml", "mypy.ini", ".shellcheckrc", ".gitleaks.toml", ".yamllint"} {
		for _, at := range []string{p, "a/b/" + p, "a/" + strings.ToUpper(p)} {
			if got := CheckPaths([]string{"main.go", at}, ""); got != "the change touches "+at+" (it can switch a check off)" {
				t.Errorf("%s: %q", at, got)
			}
			for _, text := range []string{"## Context\nfiles:\n- `" + at + "`\n", "## Context\nfiles:\n- `a/**`, `*`\n"} {
				if restore, drop := Judges(text, []string{at}, nil, []api.Check{{Run: "make"}}); len(restore) != 0 || !slices.Equal(drop, []string{at}) {
					t.Errorf("new %s: restore %v drop %v", at, restore, drop)
				}
				if restore, drop := Judges(text, []string{at}, []string{at}, []api.Check{{Run: "make"}}); len(drop) != 0 || !slices.Equal(restore, []string{at}) {
					t.Errorf("changed %s: restore %v drop %v", at, restore, drop)
				}
			}
		}
	}
	for _, p := range []string{"a/gitignore.go", "docs/conftest.md", "a/my-package.json", "jest.go", "a/pytest.ini/x.go", ".github.txt", "a/setup.cfg.md"} {
		if got := CheckPaths([]string{p}, ""); got != "" {
			t.Errorf("%s: %q", p, got)
		}
	}
}

func TestPathsThatNeedTheOwner(t *testing.T) {
	own := "docs/streams/alpha/brief-03-x.md"
	if got := CheckPaths([]string{own}, own); !strings.Contains(got, "its own brief") {
		t.Error(got)
	}
	if got := CheckPaths([]string{"notes/plan.md"}, "notes/plan.md"); got == "" { // wherever the brief is
		t.Error("a change of its own brief")
	}
	for _, p := range []string{"a/../b", "../b", ".."} {
		if Protected(p) == "" {
			t.Errorf("%q can be read as another path", p)
		}
	}
}

func TestJudgesOfAChange(t *testing.T) {
	checks := []api.Check{{Run: "bash ci/run.sh"}, {Run: "./tools/x/new.sh && go test ./a"}, {Run: "cd tools/z/ && bash there.sh"}}
	for _, c := range []struct {
		file          string
		old           bool
		restore, drop bool
	}{
		{"a/a.go", true, false, false}, {"a/a_test.go", true, true, false}, {"a/a_test.go", false, false, false}, {"Makefile", true, true, false}, {"ci/lib.sh", true, true, false},
		{"ci/lib.sh", false, false, true}, {"other/lib.sh", false, false, false}, {"tools/x/new.sh", false, false, false}, {"tools/x/data.txt", false, false, false}, {"tools/z/there.sh", false, false, false}, {"tools/x/more.sh", false, false, true},
		{"y/conftest.py", false, false, true}, {"tests/data.txt", true, true, false}, {"tests/data.txt", false, false, true}, {"tests/test_a.py", false, false, false}, {"docs/a.md", true, false, false}, {"go.mod", true, false, false},
		{"p/known-failures.json", true, true, false}, {"p/ignore.txt", true, true, false}, {"p/cases.yaml", true, true, false}, {"p/cases.yaml", false, false, false}, {"p/limits.json", true, false, false}, {"p/showcases.txt", true, false, false},
	} {
		var existing []string
		if c.old {
			existing = []string{c.file}
		}
		restore, drop := Judges("## Context\nfiles:\n- `"+c.file+"`\n- `other.go`\n", []string{c.file}, existing, checks)
		if (len(restore) == 1) != c.restore || (len(drop) == 1) != c.drop {
			t.Errorf("%s (there before: %v): restore %v drop %v", c.file, c.old, restore, drop)
		}
	}
}

// The brief says what a job may touch. Everything else is for the owner, or, for source, new tests and documents, is undone for one more
// run of the checks.
func TestScopeOfAChange(t *testing.T) {
	list := "# B\n\n## Context\n\nfiles:\n- `a/x.go`, `a/run.sh`\n- `b/**` (planned)\n- `c/*_test.go` — tests\n- `d`\n\n## Verify\n"
	existing := []string{"a/x.go", "a/run.sh", "c/a_test.go", "lib.go", "want.txt", "c/b.sh", "old_test.go", "changelog/old.md"}
	checks := []api.Check{{ID: "1", Run: "bash b/new.sh && bash a/run.sh"}}
	front := "---\nbrief: a/1\nfiles:\n  - a/x.go\n  - a/run.sh\n  - b/**\n  - c/*_test.go\n  - d/\n---\n# B\n\n## Context\n\nfiles:\n- `lib.go`, `want.txt`\n" // the page may say what it likes
	for p, want := range map[string]struct {
		asks bool
		run  string
	}{
		"a/x.go": {}, "a/run.sh": {run: "restore"}, "b/deep/new.txt": {}, "b/new.sh": {}, "b/lib.sh": {run: "drop"}, "c/a_test.go": {run: "restore"}, "d/e.txt": {}, "a/x_test.go": {run: "drop"}, "a/test_x.sh": {run: "drop"},
		"changelog/new.md": {run: "drop"}, "changelog/old.md": {run: "restore"}, "lib.go": {run: "restore"}, "other/new.go": {run: "drop"}, "other/new_test.go": {run: "drop"}, "tests/new.go": {run: "drop"},
		"old_test.go": {true, "restore"}, "want.txt": {true, "restore"}, "c/b.sh": {true, "restore"}, ".gitattributes": {true, "drop"}, "json.py": {true, "drop"}, "GNUmakefile": {true, "drop"}, "dx": {true, "drop"},
	} {
		for _, text := range []string{list, front} {
			got := Undeclared(text, []string{p}, existing)
			if (got != "") != want.asks || want.asks && !strings.HasSuffix(got, "does not name: "+p) {
				t.Errorf("%s: %q", p, got)
			}
			restore, drop := Judges(text, []string{p}, existing, checks)
			run := strings.Repeat("restore", len(restore)) + strings.Repeat("drop", len(drop))
			if run != want.run {
				t.Errorf("%s: %q, want %q", p, run, want.run)
			}
		}
	}
	if got := Undeclared("no list", []string{"a.go"}, nil); !strings.Contains(got, "no files list") {
		t.Error(got)
	}
	if got := Undeclared("## Context\nfiles:\n- see the plan for these\n", []string{"a.go"}, nil); !strings.Contains(got, "cannot be read") {
		t.Error(got)
	}
	if got := Undeclared(front, []string{"1.txt", "2.txt", "3.txt", "4.txt", "5.txt", "6.txt", "7.txt"}, nil); !strings.HasSuffix(got, "5.txt, 2 more") {
		t.Error(got)
	}
	for _, bad := range []string{"files: a.go", "files: [1]", "files: [/]", "files: [.]", "files: [\"**\"]", "files: [\"\"]", "files: ["} { // none of these allows everything
		if got := Undeclared("---\nbrief: a/1\n"+bad+"\n---\n# B\n", []string{"a.go"}, []string{"a.go"}); !strings.Contains(got, "cannot be read") {
			t.Errorf("%s: %q", bad, got)
		}
	}
	for _, bad := range []string{"[a.go, 1]", "[1, a.go]", "[a.go, .]", "[., a.go]"} { // one bad line spoils the list
		if _, err := files("---\nfiles: " + bad + "\n---\n"); err == nil {
			t.Error(bad)
		}
	}
	if got := Undeclared(front, []string{"1.txt", "2.txt", "3.txt", "4.txt", "5.txt"}, nil); !strings.HasSuffix(got, "4.txt, 5.txt") {
		t.Error(got)
	}
	if got := Undeclared(front, []string{"1.txt", "2.txt", "3.txt", "4.txt", "5.txt", "6.txt"}, nil); !strings.HasSuffix(got, "5.txt, 1 more") {
		t.Error(got)
	}
	if got := Undeclared("---\nbrief: a/1\n---\n# B\n\n## Context\n\nfiles:\n- `a.sh`\n", []string{"a.sh"}, nil); got != "" { // an older one
		t.Error(got)
	}
	if got := Undeclared("---\nbrief: a/1\nfiles: []\n---\n# B\n", []string{"a.go"}, nil); !strings.Contains(got, "no files list") {
		t.Error(got)
	}
}

// The files that are the work itself stay when the checks run with the old scripts: the module whose new tests are all that the checks
// run, and the one file that a brief is about. Nothing that could steer a script which was there before is among them.
func TestTheWorkItselfIsNotUndone(t *testing.T) {
	const both, more = "p/a.py p/test_a.py", "p/a.py p/test_a.py p/c.py"
	for _, c := range []struct {
		names, changed, old string
		checks              []string
		undone              string
	}{
		{both, both, "p/a.py", []string{"python3 p/run.py"}, ""}, // the one file beside its new test
		{more, both, "p/a.py", []string{"cd p && python3 -m unittest test_a"}, ""},
		{more, both, "p/a.py", []string{"cd p && python3 -m unittest test_a.T.test_x", "grep -c def p/a.py"}, ""},
		{more, both, "p/a.py", []string{"python3 -B -m pytest -q p/test_a.py"}, ""},
		{both, both, "p/a.py p/test_a.py", []string{"pytest p/test_a.py"}, "p/test_a.py"},
		{more, both, "p/a.py", []string{"cd p && python3 -m unittest"}, "p/a.py"}, // whatever is there
		{more, both, "p/a.py", []string{"cd p && python3 -m unittest discover"}, "p/a.py"},
		{more, both, "p/a.py", []string{"pytest p/test_a.py p/other.py"}, "p/a.py"},          // an old test too
		{more, both, "p/a.py", []string{"pytest p/test_a.py", "python3 p/run.py"}, "p/a.py"}, // an old script that may import it
		{more, both, "p/a.py", []string{"pytest p/test_a.py", "make lint"}, "p/a.py"},
		{more, both, "p/a.py", []string{"grep -c def p/a.py"}, "p/a.py"},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/b.js p/a.test.js", "p/a.js p/b.js", []string{"node --test p/a.test.js"}, ""},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/b.js p/a.test.js", "p/a.js p/b.js", []string{"node --require ./p/b.js --test p/a.test.js"}, "p/a.js p/b.js"},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/b.js p/a.test.js", "p/a.js p/b.js", []string{"node --test p/a.test.js p/b.js"}, "p/a.js p/b.js"},
		{both + " p/conftest.py", both + " p/conftest.py", "p/a.py p/conftest.py", []string{"pytest p/test_a.py"}, "p/conftest.py"},
		{both + " Makefile", both + " Makefile", "p/a.py Makefile", []string{"pytest p/test_a.py"}, "Makefile"},
		{more, both, "p/a.py", []string{"make test_a"}, "p/a.py"},
		{more, both, "p/a.py", []string{"./wrap pytest p/test_a.py"}, "p/a.py"},
		{more, both, "p/a.py", []string{"cd p && python3 -m unittest discover -p test_a.py"}, "p/a.py"},
		{more, both, "p/a.py", []string{"pytest p/test_a.py /old"}, "p/a.py"},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/a.test.js", "p/a.js", []string{"cd p && node --test a.test.js"}, ""},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/a.test.js", "p/a.js", []string{"node --test --import x p/a.test.js"}, "p/a.js"},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/a.test.js", "p/a.js", []string{"node --test --require x p/a.test.js"}, "p/a.js"},
		{"p/a.js p/b.js p/a.test.js", "p/a.js p/a.test.js", "p/a.js", []string{"node --test -r x p/a.test.js"}, "p/a.js"},
		{both + " package.json", "p/a.py p/test_a.py package.json", "p/a.py package.json", []string{"pytest p/test_a.py"}, "package.json"},
		{both, both + " p/b.py", "p/a.py p/b.py", []string{"pytest p/test_a.py"}, "p/b.py"}, // the brief does not name it
		{"p/a.sh", "p/a.sh", "p/a.sh", []string{"bash p/a.sh"}, ""},
		{"./p/a.sh", "p/a.sh", "p/a.sh", []string{"bash p/a.sh"}, ""},
		{"Makefile", "Makefile", "Makefile", []string{"make x"}, ""},
		{"p/a.sh p/a_test.go", "p/a.sh p/a_test.go", "p/a.sh", []string{"go test ./p"}, ""},
		{"p/a.sh p/a_test.go", "p/a.sh", "p/a.sh p/a_test.go", []string{"go test ./p"}, "p/a.sh"}, // the test was there and is not the change
		{"p/a.sh p/b.go", "p/a.sh p/b.go", "p/a.sh p/b.go", []string{"bash p/a.sh"}, "p/a.sh"},    // the check is changed beside the work
		{"p/*.sh", "p/a.sh", "p/a.sh", []string{"bash p/a.sh"}, "p/a.sh"},
		{"p", "p/a.sh", "p/a.sh", []string{"bash p/a.sh"}, "p/a.sh"},
		{"p/a.sh", "p/a.sh p/b.sh", "p/a.sh p/b.sh", []string{"bash p/a.sh"}, "p/a.sh p/b.sh"},
		{"package.json", "package.json", "package.json", []string{"npm test"}, "package.json"}, // it decides which tests run
		{"p/a_test.go", "p/a_test.go", "p/a_test.go", []string{"go test ./p"}, "p/a_test.go"},
	} {
		var checks []api.Check
		for i, r := range c.checks {
			checks = append(checks, api.Check{ID: fmt.Sprint(i), Run: r})
		}
		text := "---\nfiles: [\"" + strings.Join(strings.Fields(c.names), "\", \"") + "\"]\n---\n"
		restore, drop := Judges(text, strings.Fields(c.changed), strings.Fields(c.old), checks)
		if got := strings.Join(slices.Concat(restore, drop), " "); got != c.undone {
			t.Errorf("%s with %q: undone %q, want %q", c.changed, c.checks, got, c.undone)
		}
	}
}

// Every check may pass and still none of them has run the work. One that does is enough, and a command that is not known counts as one.
func TestNothingRun(t *testing.T) {
	const looks, own, fails = "only read, list, format or compile files", "compare only files with each other that this change wrote", "also met when the tests fail"
	exit := []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	is := func(kind, op, p, v string) []fact.Expect {
		return []fact.Expect{{Kind: kind, Op: op, Path: p, Value: v}}
	}
	for _, c := range []struct {
		run     string
		expect  []fact.Expect
		changed string // new ones with a +
		want    string
	}{
		{"cat a.go | wc -l", exit, "a.go", looks},
		{"test -s a.py && grep -q 'def x' a.py", exit, "+a.py", looks},
		{"gofmt -l . ; go vet ./... ; go build ./...", exit, "a.go", looks},
		{"go -C sub vet ./...", exit, "a.go", looks},
		{"python3 -m py_compile a.py", exit, "a.py", looks},
		{"node --check a.js; bash -n b.sh", exit, "a.js", looks},
		{"git -C . ls-files | xargs -n1 ls", exit, "a.sh", looks},
		{"if ! grep -q x a.go; then echo no; exit 1; fi", exit, "a.go", looks},
		{"X=1 LANG=C sort a.sql", exit, "a.sql", looks},
		{"n=$(grep -c x a.go); [ \"$n\" -gt 0 ]", exit, "a.go", looks},
		{"grep -c \"a; ./run\" a.go # ./run", exit, "a.go", looks}, // words, no commands
		{"cat a.go 2>&1 >/dev/null", exit, "a.go", looks},
		{"cat a.md", exit, "a.md", ""}, // a text is what it says
		{"", exit, "a.go", ""},
		{"go test ./...", exit, "a.go", ""},
		{"go run .", exit, "a.go", ""},
		{"git bisect run ./x", exit, "a.go", ""},
		{"cat a.go; ./run", exit, "a.go", ""},
		{"cat a.go | ./run", exit, "a.go", ""},
		{"test \"$(./run)\" = x", exit, "a.go", ""},
		{"test \"`./run`\" = x", exit, "a.go", ""},
		{"test \"$(cat $(./run))\" = x", exit, "a.go", ""},
		{"ls | xargs ./run", exit, "a.go", ""},
		{"find . -name '*.sh' -exec sh {} +", exit, "a.sh", ""},
		{"X=1 ./run", exit, "a.go", ""},
		{"bash a.sh", exit, "a.sh", ""},
		{"cat out.txt", is("compare", "==", "./out.txt", "want.txt"), "+out.txt +want.txt", own},
		{"cat out.txt", is("compare", "==", "out.txt", "want.txt"), "+out.txt want.txt", ""},
		{"diff -u a.txt b.txt", exit, "+a.txt +b.txt", own},
		{"diff -u a.txt b.txt", exit, "+a.txt b.txt", ""},
		{"cmp a.txt b.txt", exit, "a.txt b.txt", ""},
		{"sha256sum -c sums", exit, "+sums +data", own},
		{"sha256sum --check sums", exit, "sums data", ""},
		{"sha256sum sums", exit, "+sums", ""},
		{"./run 2>&1 || true", is("stdout", "regex", "", "(?m)^(OK|FAILED)"), "a.py", fails},
		{"./run; echo", is("stdout", "regex", "", "ok|FAIL"), "a.txt", fails},
		{"./run", is("stdout", "regex", "", "(?m)^(OK|FAILED)"), "a.py", ""}, // its exit tells
		{"./run || true", is("stdout", "regex", "", "^OK"), "a.py", ""},
		{"./run || true", is("stdout", "regex", "", "FAILED"), "a.py", ""}, // the failure is what is wanted
		{"./run || true", append(is("stdout", "regex", "", "OK|FAILED"), is("stdout", "contains", "", "3 cases")...), "a.py", ""},
	} {
		var changed, added []string
		for _, p := range strings.Fields(c.changed) {
			n, isNew := strings.CutPrefix(p, "+")
			if changed = append(changed, n); isNew {
				added = append(added, n)
			}
		}
		one := []api.Check{{ID: "1", Run: c.run, Expect: c.expect}}
		got := NothingRun(one, changed, added)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) || got != "" && !strings.Contains(got, "(1)") {
			t.Errorf("%q: %q, want %q", c.run, got, c.want)
		}
		if got := NothingRun(append(one, api.Check{ID: "2", Run: "./run", Expect: exit}), changed, added); got != "" {
			t.Errorf("%q beside a check that runs the work: %q", c.run, got)
		}
	}
	if got := NothingRun(nil, []string{"a.go"}, nil); got != "" {
		t.Error("a job without checks: ", got)
	}
	if got := NothingRun([]api.Check{{ID: "1", Run: "diff a b"}, {ID: "2", Run: "cat c"}}, []string{"a", "b", "c"}, []string{"a", "b"}); got != "" {
		t.Error("one of the two looks at more: ", got)
	}
}

// Briefs that wait for each other in a circle are held and say so; what only waits for one of them waits.
func TestCircleIsTold(t *testing.T) {
	g := newRepo(t)
	g.commit(alpha(tfiles{
		path2("06"): brief2("alpha/06", "depends: [alpha/09]\n"),
		path2("07"): brief2("alpha/07", "depends: [alpha/06]\n"),
		path2("09"): brief2("alpha/09", "depends: [alpha/07]\n"),
		path2("10"): brief2("alpha/10", "depends: [alpha/07]\n"),
	}), "x")
	jobs := g.jobs()
	for _, k := range []string{"alpha/06", "alpha/07", "alpha/09"} {
		if j := jobs[k]; j.Waits || !strings.HasPrefix(j.Hold, "it waits for itself: alpha/") || strings.Count(j.Hold, "->") != 3 {
			t.Errorf("%s: waits %v, %q", k, j.Waits, j.Hold)
		}
	}
	if j := jobs["alpha/10"]; !j.Waits || j.Hold != "" {
		t.Errorf("%+v", j)
	}
	if j := jobs["alpha/08"]; j.Waits || j.Hold != "" {
		t.Errorf("%+v", j)
	}
}
