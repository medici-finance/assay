package tree

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func readFields(t *testing.T, text string) (*Brief, front) {
	t.Helper()
	f, _, err := parseFront([]byte("---\n" + text + "\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	b := &Brief{}
	b.fields(&f)
	return b, f
}

// What a brief says in capitals asks for no less.
func TestTheSpellingOfAWordDoesNotMatter(t *testing.T) {
	text := "gate: human\nrisk: {regulatory: 'yes', customer: 'no', irreversible: 'yes', sensitive-data: 'yes'}\nblocked-by: env\nexec-tier: strong\n" +
		"delivery: [{in: 'o/n#4', covers: partial}]\nholds: [{id: A, why: B, state: unchecked, on-card: 'true', typed: 'true'}]\ngates: [{on: A, type: human-gate}]"
	want, _ := readFields(t, text)
	if want.Gate != "human" || !want.Risk.Irreversible || !want.RiskSet || !want.Holds[0].Typed {
		t.Fatalf("%+v", want)
	}
	for _, write := range []func(string) string{strings.ToUpper, func(s string) string { return strings.ToUpper(s[:1]) + s[1:] }} {
		loud := text
		for _, w := range []string{"human", "yes", "no", "env", "strong", "partial", "unchecked", "true", "human-gate"} {
			for _, end := range []string{"\n", "'", "}", ","} {
				loud = strings.ReplaceAll(strings.ReplaceAll(loud, " "+w+end, " "+write(w)+end), "'"+w+end, "'"+write(w)+end)
			}
		}
		got, _ := readFields(t, loud)
		got.Meta, want.Meta = nil, nil
		if loud == text || !reflect.DeepEqual(got, want) {
			t.Errorf("%s\nreads as %+v\nand not %+v", loud, got, want)
		}
	}
	for gate, want := range map[string]string{"model": "model", " Model ": "model", "a human": "human", "humen": "human", "": ""} {
		if b, _ := readFields(t, "gate: '"+gate+"'"); b.Gate != want {
			t.Errorf("gate %q reads as %q", gate, b.Gate)
		}
	}
	for v, want := range map[string]string{"Decision-Needed": "decision-needed", "SCOPED → A/01": "scoped → A/01", "": "new"} {
		if got := registerStatus("disposition", v); got != want {
			t.Errorf("disposition %q reads as %q", v, got)
		}
	}
}

// What a brief says of its own risk and holds, where it says too little.
func TestABriefThatSaysTooLittle(t *testing.T) {
	for text, want := range map[string]bool{
		"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}":  true,
		"risk: {regulatory: no, customer: no, irreversible: yes, sensitive-data: no}": true,
		"risk: {regulatory: no, customer: no, irreversible: no}":                      false,
		"risk: {}": false, "title: x": false,
	} {
		if b, _ := readFields(t, text); b.RiskSet != want {
			t.Errorf("%s: answered %v", text, b.RiskSet)
		}
	}
	for text, want := range map[string]int{
		"holds: [{why: a}]": 1, "holds: [{why: a}, b]": 2, "holds: b": 1, "holds: []": 0, "holds:": 0, "title: x": 0,
	} {
		if b, _ := readFields(t, text); len(b.Holds) != want {
			t.Errorf("%s: %+v", text, b.Holds)
		}
	}
	if b, _ := readFields(t, "holds: [{why: a, on-card: true}]"); b.Holds[0].OnCard {
		t.Error("a card cannot list a hold without a name")
	}
	if b, f := readFields(t, "consumers: nobody yet"); len(b.Consumers) != 0 || len(f.bad) != 0 {
		t.Errorf("prose is no list, and no mistake: %q %q", b.Consumers, f.bad)
	}
	for ref, want := range map[string]string{"a:01": "a/01", "a/01": "a/01", "c:other:a:01": "c:other:a:01", "o/n#4": "o/n#4", "words": "words"} {
		if got := plainRef(ref); got != want {
			t.Errorf("%s: %s, want %s", ref, got, want)
		}
	}
}

func TestWordsThatAskAPerson(t *testing.T) {
	c := &Config{RiskWords: []string{"ledger"}}
	for text, want := range map[string]bool{
		"risk:high": true, "Security": true, "the auth flow": true, "auth": true, "ledger, again": true, "(funds)": true,
		"authority": false, "reauth": false, "auth2": false, "2auth": false, "auth_x": false, "x_auth": false, "authZ": false, "ledgers": false, "": false,
		"reauth and auth": true,
	} {
		if c.AsksPerson(text) != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
	paths, words := riskPathsOf(map[string]string{"ASSAY_RISK_PATH_TRIGGERS_EXTRA": "/Pay/x/,**/y,2fa/"})
	if len(paths) != 3 || !slices.Equal(words, []string{"pay", "2fa"}) {
		t.Errorf("%q %q", paths, words)
	}
}

func TestSettingsOfTheRoster(t *testing.T) {
	for entry, good := range map[string]bool{
		"ASSAY_ROSTER_SCHEMA=1": true, "ASSAY_ROSTER_SCHEMA=2": false,
		"ASSAY_STREAM_CAP=1": true, "ASSAY_STREAM_CAP=0": false, "ASSAY_STREAM_CAP=x": false,
		"ASSAY_HUMAN_LOGIN_MAP=ann:ann": true, "ASSAY_HUMAN_LOGIN_MAP=:ann": false, "ASSAY_HUMAN_LOGIN_MAP=ann:": false, "ASSAY_HUMAN_LOGIN_MAP=ann": false,
	} {
		c, bad := readConfig([]string{"ASSAY_TRUSTED_LOGINS=ann:5", "ASSAY_BLESS_LOGIN=ann:5", entry})
		if (bad == nil) != good {
			t.Errorf("%s: %q", entry, bad)
		}
		if !good && c.Owner() != "" {
			t.Errorf("%s: a roster that does not read names an owner", entry)
		}
	}
	c, _ := readConfig([]string{"ASSAY_TRUSTED_LOGINS=ann:5,bob:6", "ASSAY_BLESS_LOGIN=bob:6", "ASSAY_HUMAN_LOGIN_MAP=a:ann,b:bob", "ASSAY_TRUSTED_BOT_SLUGS=desk-app:9,Verifier=check-app:8"})
	if c.Owner() != "b" {
		t.Errorf("the owner is %q", c.Owner())
	}
	for name, want := range map[string]string{"a": "a", "ANN": "a", " bob ": "b", "": "", "eve": ""} {
		if got, ok := c.Person(name); got != want || ok != (want != "") {
			t.Errorf("%q: %q", name, got)
		}
	}
	if c.Bots["desk-app"].UID != 9 || c.Bots["verifier"].UID != 8 {
		t.Errorf("an app without a role goes by its own name: %+v", c.Bots)
	}
	c.Bad = true
	if got, _ := c.Person("a"); got != "" {
		t.Errorf("a roster that does not read names %q", got)
	}
	tr := &Tree{Gaps: []Gap{{Path: rosterFile, Why: "x"}, {Path: "a", Why: "y"}}}
	if got := tr.RosterProblems(); !slices.Equal(got, []string{"x"}) {
		t.Errorf("%q", got)
	}
}

func TestARosterOfSomebodyElse(t *testing.T) {
	p := filepath.Join(t.TempDir(), "roster.env")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ownFile(p); err != nil {
		t.Fatal(err)
	}
	if os.Chown(p, 1, -1) != nil {
		t.Skip("only root can give a file away")
	}
	if ownFile(p) == nil {
		t.Error("it belongs to somebody else")
	}
}

// Who can write the roster or its folder can say whom the gate trusts.
// regression: #322
func TestARosterOthersMayWrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file has no such mode there; TestWhoMayWriteAFileOnWindows asks the same")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GITHUB_ACTIONS", "")
	file := filepath.Join(home, rosterFile)
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("ASSAY_TRUSTED_LOGINS=ann:5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path       string
		mode, back os.FileMode
	}{{file, 0o660, 0o600}, {file, 0o606, 0o600}, {dir, 0o770, 0o700}, {dir, 0o707, 0o700}} {
		if c, bad := readConfig(nil); bad != nil || len(c.Trusted) != 1 {
			t.Fatalf("its owner's roster was refused: %v", bad)
		}
		if err := os.Chmod(c.path, c.mode); err != nil {
			t.Fatal(err)
		}
		if got, bad := readConfig(nil); bad == nil || got.Trusted != nil || !strings.Contains(strings.Join(bad, " "), "can be written by others") {
			t.Errorf("%s with mode %04o: %v", c.path, c.mode, bad)
		}
		if err := os.Chmod(c.path, c.back); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMergesOfTheJob(t *testing.T) {
	two := []string{"1", "2"}
	for name, c := range map[string]struct {
		repo string
		c    Commit
		is   bool
	}{
		"its own":            {"o/n", Commit{PR: 3, Parents: two, Subject: "Merge pull request #3 from o/" + jobBranch}, true},
		"of a fork":          {"o/n", Commit{PR: 3, Parents: two, Subject: "Merge pull request #3 from eve/" + jobBranch}, false},
		"no pull request":    {"o/n", Commit{Parents: two, Subject: "Merge branch from o/" + jobBranch}, false},
		"no merge":           {"o/n", Commit{PR: 3, Parents: two[:1], Subject: "x (#3) from o/" + jobBranch}, false},
		"nobody knows whose": {"", Commit{PR: 3, Parents: two, Subject: "Merge pull request #3 from /" + jobBranch}, false},
		"of another branch":  {"o/n", Commit{PR: 3, Parents: two, Subject: "Merge pull request #3 from o/x"}, false},
	} {
		l := &loader{t: &Tree{Repo: c.repo}}
		if l.jobMerge(&c.c) != c.is {
			t.Errorf("%s: not %v", name, c.is)
		}
	}
}

func TestTheListOfRepositories(t *testing.T) {
	const at = streamsDir + "/graph-repos.yaml"
	for text, c := range map[string]struct {
		self string
		bad  bool
	}{
		"schema: graph-repos-v1\ncell: c\nrepos: {a: {repo: o/a}}\n":                                    {self: "a"},
		"schema: graph-repos-v1\ncell: c\nself: x\nrepos: {a: {repo: o/a}}\n":                           {self: "x"},
		"schema: graph-repos-v1\ncell: c\nrepos: {a: {repo: o/a}, b: {repo: o/b}}\n":                    {},
		"schema: graph-repos-v1\ncell: c\nrepos: {a: {repo: o/a}, b: {}}\n":                             {self: "a"},
		"schema: graph-repos-v1\ncell: c\nrepos: {a: {repo: o/a}, b: {repo: o/b, unpublished: true}}\n": {self: "a"},
		"schema: graph-repos-v2\ncell: c\nrepos: {a: {repo: o/a}}\n":                                    {bad: true},
		"schema: graph-repos-v1\nrepos: {a: {repo: o/a}}\n":                                             {bad: true},
	} {
		r := repo{t, t.TempDir()}
		r.write(at, text)
		tr := &Tree{}
		l := &loader{t: tr, src: &disk{root: r.dir}}
		l.aliases()
		if tr.Reg.Self != c.self || (len(tr.Gaps) > 0) != c.bad {
			t.Errorf("%s: %q %+v", text, tr.Reg.Self, tr.Gaps)
		}
	}
}

func TestWhatALandingElsewhereNames(t *testing.T) {
	tr := &Tree{Repo: "o/n", Reg: Registers{Cell: "c", Self: "here", Aliases: map[string]Alias{"here": {Repo: "o/n"}, "far": {Repo: "o/far"}}}}
	for value, want := range map[string]fact.ID{"c:here:a:01": "a/01", "here:a:01": "a/01", "else:here:a:01": "", "c:far:a:01": "", "a/01": "", "words": ""} {
		g := &Git{Commits: []*Commit{{Subject: "x", Trailers: map[string][]string{"brief": {value}}}}}
		got := tr.landing(g, Cite{"o/far", 3}, false).Briefs
		if want == "" && len(got) != 0 || want != "" && !slices.Equal(got, []fact.ID{want}) {
			t.Errorf("%s: %q", value, got)
		}
	}
	for entry, want := range map[string]bool{"o/n": true, "O/N": true, "p/n": true, "o/x": false, "n": false} {
		if tr.InPlaceOf(entry) != want {
			t.Errorf("%s: not %v", entry, want)
		}
	}
	if (&Tree{}).InPlaceOf("o/n") {
		t.Error("nobody knows which repository this is")
	}
}

// Every page of a register is read or named, and one that is only a view or hidden is neither.
func TestPagesOfARegister(t *testing.T) {
	r := repo{t, t.TempDir()}
	at := streamsDir + "/"
	entry := "---\nid: x\ntitle: x\n---\n"
	for _, p := range []string{"findings/F-1.md", "findings/README.md", "findings/.draft.md", "findings/deep/F-2.md", "findings/F-3.txt", "intake/open/I-1.md", "intake/I-2.md", "intake/.x/I-3.md"} {
		r.write(at+p, entry)
	}
	r.write("docs/roadmap/drives/d-1.yaml", "state: open\n")
	r.write("docs/roadmap/drives/d-1.md", "a page beside it\n")
	r.write("docs/roadmap/drives/d-2.json", "{}")
	tr := &Tree{}
	l := &loader{t: tr, src: &disk{root: r.dir}}
	l.registers()
	var ids, gaps []string
	for _, rs := range [][]Record{tr.Reg.Findings, tr.Reg.Intake, tr.Reg.Drives} {
		for _, x := range rs {
			ids = append(ids, x.Path)
		}
	}
	for _, g := range tr.Gaps {
		gaps = append(gaps, g.Path)
	}
	slices.Sort(ids)
	slices.Sort(gaps)
	if want := []string{"docs/roadmap/drives/d-1.yaml", at + "findings/F-1.md", at + "intake/I-2.md", at + "intake/open/I-1.md"}; !slices.Equal(ids, want) {
		t.Errorf("read %q", ids)
	}
	if want := []string{"docs/roadmap/drives/d-2.json", at + "findings/F-3.txt", at + "findings/deep"}; !slices.Equal(gaps, want) {
		t.Errorf("gaps %q", gaps)
	}
}

// A page in done/ is filed by what it says.
func TestAPlaceholderAmongTheFinished(t *testing.T) {
	r := newRepo(t)
	page := func(n, status string) string {
		return "---\nschema: placeholder-v1\nbrief: a/issue-" + n + "\nissue: " + n + "\nrepo: o/n\nstatus: " + status + "\nchecks: [x]\n---\n## Files\n- `a.go`\n"
	}
	r.stream("a", "| 01 | T | 1 | M | todo | | |")
	for n, status := range map[string]string{"1": "done", "2": "withdrawn", "3": "todo"} {
		r.write("docs/streams/a/done/issue-"+n+".md", page(n, status))
		r.write("docs/archive/old/done/issue-"+n+".md", page(n, status))
	}
	r.write("docs/archive/old/README.md", "---\nstream: old\nstatus: done\n---\n| # | Brief | Wave | Status | Verified | Reviewed |\n|-|-|-|-|-|-|\n| 01 | O | 0 | done | | |\n")
	r.commit("x")
	tr := r.load(Options{})
	var rows []string
	for b := range tr.Rows() {
		rows = append(rows, string(b.ID)+" "+string(b.State.Status))
	}
	if want := []string{"a/01 todo", "a/issue-3 todo"}; !slices.Equal(rows, want) {
		t.Errorf("%q", rows)
	}
	for _, g := range tr.Gaps {
		if g.Path != "" && filepath.Base(g.Path) != "INTAKE.md" {
			t.Errorf("%+v", g)
		}
	}
	if b := tr.ByID["a/issue-1"]; b == nil || len(b.Checks) != 0 || len(b.Files) != 0 || b.State.Status != fact.Done {
		t.Errorf("a placeholder has no checks and no files of its own: %+v", b)
	}
}

func TestSmallReadersOfHistory(t *testing.T) {
	for subject, want := range map[string]int{
		"x (#3)": 3, "x (#3) (#4)": 4, "x (#3) y": 0, "x #3)": 0, "x": 0, "Merge pull request #5 from o/x": 5, "Merge branch x": 0,
	} {
		if got := subjectPR(subject); got != want {
			t.Errorf("%s: %d", subject, got)
		}
	}
	for p, want := range map[string]bool{
		"docs/streams/a/records/01/x.json": true, "src/a/records/01/x.json": false, "docs/streams/a/x.json": false, "docs/streams/a/records/01/import.jsonl": false,
	} {
		if isRecord(p) != want {
			t.Errorf("%s: not %v", p, want)
		}
	}
	c := &Commit{Gone: []Written{{"docs/streams/a/records/01/x.json", "b1"}}}
	for to, want := range map[Written]bool{
		{"docs/archive/a/records/01/x.json", "b1"}: true, {"docs/archive/a/records/01/x.json", "b2"}: false, {"docs/archive/a/records/01/y.json", "b1"}: false,
	} {
		if _, moved := c.moved(to); moved != want {
			t.Errorf("%v: not %v", to, want)
		}
	}
	w := Written{"docs/streams/a/records/01/x.json", "b1"}
	ann, again, bob := &Commit{Email: "ann@o", Wrote: []Written{w}}, &Commit{Email: "ann@o", Wrote: []Written{w}}, &Commit{Email: "bob@o", Wrote: []Written{w}}
	for name, x := range map[string]struct {
		in   []*Commit
		want bool
	}{"one person twice": {[]*Commit{ann, again}, true}, "two people": {[]*Commit{ann, bob}, false}, "and one of them again": {[]*Commit{ann, bob, again}, false}} {
		g := &Git{}
		g.record([]landing{{commits: x.in}})
		if (g.Records[w] != nil) != x.want {
			t.Errorf("%s: %+v", name, g.Records[w])
		}
	}
}

// A clone that was cut off says so in a file, which a worktree finds through two others.
func TestAHistoryCutOffBesideAWorktree(t *testing.T) {
	r := repo{t, t.TempDir()}
	at := func(p string) string { return filepath.Join(r.dir, p) }
	r.write("main/.git/worktrees/w/commondir", "../..\n")
	r.write("main/.git/shallow", "")
	r.write("w1/.git", "gitdir: "+at("main/.git/worktrees/w")+"\n")
	r.write("w2/.git", "gitdir: ../main/.git/worktrees/w\n")
	r.write("main/.git/worktrees/v/commondir", at("main/.git")+"\n")
	r.write("w3/.git", "gitdir: "+at("main/.git/worktrees/v")+"\n")
	r.write("whole/.git/HEAD", "")
	all := []string{"main", "main/docs/x", "w1", "w2", "w3"}
	for _, d := range append(all, "whole") {
		if isShallow(at(d)) {
			t.Errorf("%s: an empty list cuts nothing off", d)
		}
	}
	r.write("main/.git/shallow", "abc\n")
	for _, d := range all {
		if !isShallow(at(d)) {
			t.Errorf("%s: it is cut off", d)
		}
	}
	if isShallow(at("whole")) || isShallow(at("nowhere")) {
		t.Error("another clone is not")
	}
}

// The folder on disk and the same folder in a commit show the same kinds of files.
func TestKindsOfFiles(t *testing.T) {
	r := newRepo(t)
	r.write("a/run.sh", "x")
	r.write("a/page.md", "x")
	if err := os.Chmod(filepath.Join(r.dir, "a/run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("run.sh", filepath.Join(r.dir, "a/link")); err != nil {
		t.Fatal(err)
	}
	head := r.commit("x")
	want := map[string]PathKind{".": Dir, "a": Dir, "a/run.sh": Exec, "a/page.md": File, "a/link": File}
	c, err := openCommit(context.Background(), r.dir, head, nil) // no file of it is read
	if err != nil {
		t.Fatal(err)
	}
	r.write("next/.git/HEAD", "x")
	r.write("next/inside.md", "x")
	for name, src := range map[string]source{"disk": &disk{root: r.dir}, "commit": c} {
		got, err := src.paths()
		if err != nil {
			t.Fatal(err)
		}
		for p, k := range want {
			if got[p] != k && (p != "." || name != "disk") {
				t.Errorf("%s: %s is %v, want %v", name, p, got[p], k)
			}
		}
		if got["next/inside.md"] != Absent || got[".git"] != Absent {
			t.Errorf("%s: another repository, or git's own folder, is read", name)
		}
	}
}

func TestVersionsOfAFolder(t *testing.T) {
	r := newRepo(t)
	r.write("d/a.txt", "one")
	r.write("d/deep/b.txt", "x")
	if err := os.Symlink("a.txt", filepath.Join(r.dir, "d/link")); err != nil {
		t.Fatal(err)
	}
	first := r.commit("1")
	r.write("d/a.txt", "two")
	r.commit("2")
	r.write("other", "x")
	r.commit("3")
	for rev, n := range map[string]int{"": 2, first: 1} {
		vs, err := (&Tree{Root: r.dir, Rev: rev}).Versions(context.Background(), "d")
		if err != nil || len(vs) != n {
			t.Fatalf("%q: %v %+v", rev, err, vs)
		}
		v := vs[0]
		link, there := v.Files["link"]
		if _, deep := v.Files["deep"]; v.Commit != first || string(v.Files["a.txt"]) != "one" || !there || link != nil || deep || len(v.Files) != 2 {
			t.Errorf("%q: %+v", rev, v)
		}
		if n == 2 && string(vs[1].Files["a.txt"]) != "two" {
			t.Errorf("%+v", vs[1])
		}
	}
}

func TestTextThatOpensNothing(t *testing.T) {
	for in, want := range map[string]string{
		"a_b": "a_b", "a_1": "a_1", "_a": `\_a`, "a_": `a\_`, "a_ b": `a\_ b`, "(_b": `(\_b`, "a  b\nc": "a b c", "a\u2800b": "a(U+2800)b", "a\u200bb": "a(U+200B)b", "é_é": "é_é",
	} {
		if got := Plain(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for h, want := range map[string]string{
		"## Evidence": "## Evidence", "## Evidence of it": "", "## Proof it can fail": "## Proof it can fail", "## Proof it can fail (twice)": "## Proof it can fail", "## Proof it can failover": "",
	} {
		if got := recordHeading(h); got != want {
			t.Errorf("%q: %q", h, got)
		}
	}
}

func TestWhatAGapIsAbout(t *testing.T) {
	for p, want := range map[string]bool{
		streamsDir + "/a/brief-01.md": true, archiveDir + "/a/brief-01.md": true, streamsDir + "/FINDINGS.md": false, streamsDir + "/findings/F-1.md": false,
		archiveDir + "/v1.0/README.md": true, "docs/roadmap/drives/d.yaml": true, pinFile: true, publicationFile: true, rosterFile: false, "": false, "src/x": false,
	} {
		if got := (Gap{Path: p}).About().Paths; (len(got) == 1 && got[0] == p) != want {
			t.Errorf("%s: %q", p, got)
		}
	}
	for name, c := range map[string]struct {
		f     *Forge
		asked bool
	}{"nobody asked": {nil, false}, "not this": {&Forge{Missing: map[string]string{"issues": NotAsked}}, false}, "in vain": {&Forge{Missing: map[string]string{"issues": "down"}}, true}, "read": {&Forge{}, true}} {
		if c.f.Asked("issues") != c.asked {
			t.Errorf("%s: not %v", name, c.asked)
		}
	}
}

// Folders that have the name of a page, and pages next to a brief, are neither briefs nor streams.
func TestFoldersThatLookLikePages(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | T | 1 | M | todo | | |")
	r.write(streamsDir+"/a/brief-02.md/x", "x")
	r.write(streamsDir+"/a/done/issue-4.md/x", "x")
	r.write(streamsDir+"/.hidden/README.md", "---\nstream: hidden\n---\n")
	r.write(archiveDir+"/notes/x.md", "x")
	r.commit("x")
	tr := r.load(Options{})
	if len(tr.Streams) != 1 || len(tr.Streams[0].Briefs) != 1 || len(gapPaths(tr)) != 0 {
		t.Errorf("%+v %q", tr.Streams, gapPaths(tr))
	}
}

// A reference to an issue elsewhere is followed only where readers of this board may know of that repository.
func TestWhichIssueElsewhereIsAsked(t *testing.T) {
	tr := &Tree{Repo: "o/n", Config: &Config{Repos: map[string]string{"o/n": "public", "o/far": "public", "o/hid": "public", "o/dark": "private"}},
		Reg: Registers{Self: "me", Aliases: map[string]Alias{"me": {Repo: "o/n"}, "far": {Repo: "O/Far"}, "hid": {Repo: "o/hid", Unpublished: true}, "none": {Unpublished: true}, "dark": {Repo: "o/dark"}}}}
	for ref, want := range map[string]string{
		"far#3": "o/far 3", "O/Far#3": "o/far 3", "hid#3": " 0", "none#3": " 0", "dark#3": " 0", "o/dark#3": " 0", "o/new#3": " 0", "nobody#3": " 0",
		"#3": " 0", "me#3": " 0", "o/n#3": " 0", "far:s/02": " 0", "far#0": " 0", "o/far/x#3": " 0",
	} {
		repo, n := tr.Elsewhere(ref)
		if got := repo + " " + strconv.Itoa(n); got != want {
			t.Errorf("%s: %q, want %q", ref, got, want)
		}
	}
	tr.Here = true
	if repo, _ := tr.Elsewhere("dark#3"); repo != "o/dark" {
		t.Errorf("the answer stays here: %q", repo)
	}
	for _, ref := range []string{"hid#3", "none#3", "nobody#3", "o/far/x#3"} { // not published, and no name of a repository
		if repo, n := tr.Elsewhere(ref); repo != "" || n != 0 {
			t.Errorf("%s: %q %d", ref, repo, n)
		}
	}
}

// The register names a repository that it does not publish, and its board is not read for that name either.
func TestTheBoardOfAnUnpublishedRepositoryIsNotRead(t *testing.T) {
	r := newRepo(t)
	r.dir = filepath.Join(r.dir, "here")
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nself: me\nrepos:\n  me: {repo: o/here}\n  hid: {repo: o/there, unpublished: true}\n")
	r.git("init", "-q", "-b", "main")
	r.stream("a", "| 01 | x | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "gates:\n- {on: \"hid:s/02\", type: build-dep, reason: r}\n"))
	r.commit("x")
	repo{t, filepath.Join(filepath.Dir(r.dir), "there")}.stream("s", "| 02 | y | 1 | M | done | | |")
	for _, here := range []bool{false, true} {
		if a := r.load(Options{Here: here, Env: []string{ReposKey + "=o/here:public,o/there:public"}}).Reg.Aliases["hid"]; a.ByID != nil || a.Why != notShown {
			t.Errorf("the answer stays here is %t: %+v", here, a)
		}
	}
}

func TestARegisterThatCannotBeRead(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | x | 1 | M | todo | | |")
	gap := func(name string) (blocks, there bool) {
		for _, g := range r.load(Options{}).Gaps {
			if g.Path == "docs/streams/"+name && !strings.Contains(g.Why, "README.md") { // that is asked of every folder
				return g.Blocks, true
			}
		}
		return false, false
	}
	if _, there := gap("FINDINGS.md"); there {
		t.Error("nobody has to have findings")
	}
	if blocks, there := gap("INTAKE.md"); blocks || !there {
		t.Errorf("no intake: blocks %t, said %t", blocks, there)
	}
	for _, name := range []string{"FINDINGS.md", "INTAKE.md"} {
		r.write("docs/streams/"+name+"/x", "a folder in its place\n")
		if blocks, there := gap(name); !blocks || !there {
			t.Errorf("%s is no page: blocks %t, said %t", name, blocks, there)
		}
	}
}

// What a merge next door changed may be gone from its clone, and then the board says so.
func TestAMergeNextDoorThatCannotBeRead(t *testing.T) {
	up := t.TempDir()
	at := func(name string) repo {
		r := repo{t, filepath.Join(up, name)}
		r.write("x", name)
		r.git("init", "-q", "-b", "main")
		return r
	}
	here, far := at("here"), at("far")
	far.commit("first (#1)")
	far.write("src/a.go", "package a\n")
	far.commit("work (#2)")
	here.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	here.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: h\ncell: c\nrepos:\n  h: {repo: o/n}\n  f: {repo: o/far}\n")
	here.write("docs/streams/a/brief-01.md", briefText("a/01", "delivery: [{in: f#2, covers: full}]\n"))
	here.commit("the plan")
	said := func() (there int, gap string) {
		tr := here.load(Options{Repo: "o/n"})
		for _, g := range tr.Gaps {
			if g.Path == "" {
				gap += g.Why
			}
		}
		return len(tr.There), gap
	}
	if there, gap := said(); there != 1 || gap != "" {
		t.Fatalf("%d there, %q", there, gap)
	}
	tree := far.git("rev-parse", "HEAD^{tree}")
	if err := os.Remove(filepath.Join(far.dir, ".git", "objects", tree[:2], tree[2:])); err != nil {
		t.Fatal(err)
	}
	if there, gap := said(); there != 0 || !strings.HasPrefix(gap, "#2 of ") {
		t.Errorf("%d there, %q", there, gap)
	}
}

// What of the board cannot be read holds every brief, other than an old stream whose table says too little.
func TestWhichUnreadPageHoldsTheBoard(t *testing.T) {
	for at, want := range map[string]struct {
		gap    string
		blocks bool
	}{
		"docs/streams/.history.jsonl/x": {"docs/streams/.history.jsonl", true},
		"docs/streams/b/README.md@":     {"docs/streams/b/README.md", true},
		"docs/streams/b/README.md":      {"docs/streams/b/README.md", true},
		"docs/archive/b/README.md@":     {"docs/archive/b/README.md", true},
		"docs/archive/b/README.md":      {"docs/archive/b/README.md", false},
		"docs/archive":                  {"docs/archive", true},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | x | 1 | M | todo | | |")
		r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
		if at, link := strings.CutSuffix(at, "@"); link { // it points at itself
			r.write(filepath.Dir(at)+"/brief-01.md", briefText("b/01", ""))
			if err := os.Symlink("README.md", filepath.Join(r.dir, at)); err != nil {
				t.Fatal(err)
			}
		} else {
			r.write(at, "---\nstatus: [\n---\n# no table\n")
		}
		blocks, there := false, false
		for _, g := range r.load(Options{}).Gaps {
			if g.Path == want.gap {
				blocks, there = blocks || g.Blocks, true
			}
		}
		if !there || blocks != want.blocks {
			t.Errorf("%s: said %t, holds %t, want %t", at, there, blocks, want.blocks)
		}
	}
}
