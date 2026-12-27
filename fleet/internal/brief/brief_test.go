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
		"a brief that is no YAML": {path2("06"): "---\nbrief: [\n---\n"},
		"no brief at all":         nil,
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
	if _, err := Read(t.Context(), g.dir, "no-such-commit", repo, nil); err == nil {
		t.Error("a commit that is not there was read")
	}
	if _, err := Read(t.Context(), t.TempDir(), "HEAD", repo, nil); err == nil {
		t.Error("a directory without a repository was read")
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
	if j := jobs["alpha/03"]; j.Done != "" || !j.Built || !strings.Contains(j.Hold, "a part of it cannot be read") {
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
	if code := run([]string{"import", "--dir", t.TempDir()}, &out, &errw); code == 0 {
		t.Error("a directory without a repository was imported")
	}
}

func TestNamed(t *testing.T) {
	got := Named("Brief: a/01\n```\nBrief: a/02\n```\nBrief: cell:App:Beta:05.\nAuthors: a/03\n text Brief: a/04\r\n  Brief: A/06\r\n")
	if !slices.Equal(got, []string{"a/01", "beta/05", "a/06"}) {
		t.Error(got)
	}
}

func TestCheckPaths(t *testing.T) {
	own := "docs/streams/alpha/brief-03-x.md"
	for _, p := range []string{own, "docs/streams/b/brief-01.md", ".github/workflows/ci.yml", "/.github/x", "./.github/x", "a/../.github/x", ".GitHub/x", ".claude/guardrails/x", "tools/skillslint/main.go",
		"docs/verify.d/x.sh", "a/testdata/b/c", "STATUS.md", "docs/protected-paths.md", "docs/streams/.history.jsonl", "docs/streams/verify-outcomes.jsonl", "docs/streams/verify-outcomes/x.json", "docs/streams/a/records/01/x.jsonl", "docs/streams/a/README.md", ""} {
		if CheckPaths([]string{"main.go", p}, own) == "" {
			t.Errorf("%q is not protected", p)
		}
	}
	if got := CheckPaths([]string{"main.go", "docs/README.md", "x/briefs.md", "github/x", "testdata.go"}, own); got != "" {
		t.Error(got)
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
	checks := []api.Check{{Run: "bash ci/run.sh"}, {Run: "./tools/x/new.sh && go test ./a"}}
	for _, c := range []struct {
		file          string
		old           bool
		restore, drop bool
	}{
		{"a/a.go", true, false, false}, {"a/a_test.go", true, true, false}, {"a/a_test.go", false, false, false}, {"Makefile", true, true, false}, {"ci/lib.sh", true, true, false},
		{"ci/lib.sh", false, false, true}, {"other/lib.sh", false, false, false}, {"tools/x/new.sh", false, false, false}, {"tools/x/more.sh", false, false, true},
		{"y/conftest.py", false, false, true}, {"tests/data.txt", true, true, false}, {"tests/data.txt", false, false, true}, {"tests/test_a.py", false, false, false}, {"docs/a.md", true, false, false}, {"go.mod", true, false, false},
	} {
		var existing []string
		if c.old {
			existing = []string{c.file}
		}
		restore, drop := Judges("## Context\nfiles:\n- `"+c.file+"`\n", []string{c.file}, existing, checks)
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
		"changelog/new.md": {run: "drop"}, "changelog/old.md": {run: "restore"}, "lib.go": {run: "restore"}, "other/new.go": {run: "drop"}, "other/new_test.go": {run: "drop"},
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
	if got := Undeclared("---\nbrief: a/1\nfiles: []\n---\n# B\n", []string{"a.go"}, nil); !strings.Contains(got, "no files list") {
		t.Error(got)
	}
}
