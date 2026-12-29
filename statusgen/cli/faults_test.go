package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/verifyqueue"
)

func TestWhatOtherToolsReadOfABrief(t *testing.T) {
	r := newRepo(t)
	code, out, errs := r.run("brief", "alpha/01")
	var one briefInfo
	if err := json.Unmarshal([]byte(out), &one); err != nil || code != Yes {
		t.Fatalf("exit %d, %v: %s%s", code, err, out, errs)
	}
	if one.Key != "alpha/01" || one.Gate != "model" || len(one.Risk) != 4 || one.Risk["customer"] != "no" || one.Row == nil || one.Row.Status != fact.Todo || one.Row.Verified != "" || one.Row.Reviewed != "" {
		t.Errorf("%+v, row %+v", one, one.Row)
	}
	var both []briefInfo
	if _, out, _ := r.run("brief", "alpha/01", "alpha/02"); json.Unmarshal([]byte(out), &both) != nil || len(both) != 2 || both[1].Key != "alpha/02" {
		t.Errorf("two briefs: %s", out)
	}
	if code, out, errs := r.run("brief", "alpha/01", "alpha/02", "--check-verified"); code != No || out != "" || !strings.Contains(errs, "alpha/02: it is todo, not verified") {
		t.Errorf("exit %d %s%s", code, out, errs)
	}
	if code, out, errs := r.run("verifyclosure", "--brief", "alpha/01"); code != No || out != "alpha/01: NOT accepted — it is todo, not verified\n" {
		t.Errorf("exit %d %s%s", code, out, errs)
	}
	for _, args := range []string{"brief", "brief alpha/01 --check-attribution", "evidenceverdict --brief-path docs/streams/alpha/brief-01-one.md", "evidenceverdict --brief-path docs/streams/alpha/brief-01-one.md --verdict PASS --after x", "evidenceverdict --verdict PASS"} {
		if code, out, errs := r.run(strings.Fields(args)...); code != Unchecked || out != "" || errs == "" {
			t.Errorf("%s: exit %d %q %q", args, code, out, errs)
		}
	}

	at := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	pass := &fact.Event{Kind: fact.KRun, At: at, By: fact.Actor{Login: "checker[bot]"}, Commit: "abc1234", Run: &fact.Run{Verdict: fact.Pass}}
	yes := &fact.Event{Kind: fact.KReview, At: at, By: fact.Actor{Kind: "human", For: "ann"}}
	b := &tree.Brief{ID: "alpha/01", InTable: true, Events: []fact.Event{*pass}, State: fact.State{Status: fact.Done, Review: yes}}
	if row := infoOf(b).Row; row == nil || row.Verified != "2030-01-02 checker[bot] abc1234" || row.Reviewed != "2030-01-02 human:ann" {
		t.Errorf("%+v", row)
	}
	b.State.Status = fact.Implemented
	if i := infoOf(b); i.Row.Verified != "" || len(i.Risk) != 0 { // a run does not make it verified, and an answer nobody gave is not "no"
		t.Errorf("%+v, row %+v", i, i.Row)
	}
	if b.InTable = false; infoOf(b).Row != nil {
		t.Error("a brief that is in no table has a row")
	}
}

func TestABriefIsNamedByOneFile(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/old/README.md", "---\nstream: old\ntitle: Old\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Old\n\n## Briefs\n\n| # | Brief | Wave | Status | Verified | Reviewed |\n|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | done | - | - |\n")
	r.write("docs/streams/old/brief-01-one.md", "# One\n\nIt has no fields.\n")
	r.write("docs/streams/old/brief-02-two.md", strings.Replace(brief("02", "depends: []\n"), "acme:app:alpha:02", "acme:app:old:02", 1))
	r.commit(worker, "add a stream with a table")
	for ref, want := range map[string]string{"old/01": `"schema": "legacy"`, "old/02": `"row": null`, "alpha/01": `"schema": "brief-v2"`} {
		if code, out, errs := r.run("brief", ref); code != Yes || !strings.Contains(out, want) || strings.Contains(out, `"row": null`) != (ref == "old/02") {
			t.Errorf("%s: exit %d\n%s%s", ref, code, out, errs)
		}
	}
	code, out, errs := r.run("brief", "alpha/01", "alpha/77", "old/01")
	if code != Unchecked || out != "" || !strings.Contains(errs, "there is no brief alpha/77") || !strings.Contains(errs, "alpha/01 was found, in docs/streams/alpha/brief-01-one.md") || !strings.Contains(errs, "old/01 was found") {
		t.Errorf("one that is not there: exit %d\n%s%s", code, out, errs)
	}
	r.write("docs/streams/old/brief-01-again.md", "# Again\n")
	r.write("docs/streams/old/brief-012-far.md", "# Another number\n")
	r.write("docs/streams/alpha/brief-01.md", brief("01", "depends: []\n"))
	for ref, want := range map[string]string{"old/01": "docs/streams/old/brief-01-again.md, docs/streams/old/brief-01-one.md", "alpha/01": "docs/streams/alpha/brief-01-one.md, docs/streams/alpha/brief-01.md"} {
		if code, out, errs := r.run("brief", ref); code != Unchecked || out != "" || !strings.Contains(errs, want) {
			t.Errorf("two files are %s: exit %d\n%s%s", ref, code, out, errs)
		}
	}
}

func TestWhichChangeTheConsumersAreAskedOf(t *testing.T) {
	r := newRepo(t)
	page, before := "docs/streams/alpha/brief-01-one.md", r.git("rev-parse", "HEAD")
	r.write(page, brief("01", "depends: []\nconsumers:\n  - \"src/01.txt: fixed-here\"\n"))
	written := r.commit(worker, "write it down")
	r.write("src/01.txt", "x")
	landed := r.commit(worker, "the work")
	r.write("docs/spec.md", "# Spec\n\nMore.\n")
	last := r.commit(worker, "something else")
	r.write("src/01.txt", "z")
	aside := r.commit(worker, "never merged")
	r.git("reset", "-q", "--hard", last)
	r.git("-c", "user.name=w", "-c", "user.email=w@example.com", "commit", "-q", "--allow-empty", "-m", "nothing")
	empty := r.git("rev-parse", "HEAD")
	for args, want := range map[string]struct {
		code      int
		out, errs string
	}{
		"--delivery " + landed:                         {Unchecked, "", "--delivery goes with --brief"},
		"--brief alpha/01 --base " + landed:            {Unchecked, "", "is not in this change and no delivery is on record"},
		"--brief alpha/09 --base " + landed:            {Unchecked, "", "alpha/09"},
		"--brief alpha/01 --delivery " + landed:        {Yes, "", ""}, // compared with its parent
		"--brief alpha/02 --delivery " + landed:        {Unchecked, "which is NOT a clean check:\n  NO-CLAIM       acme:app:alpha:02\n\nsummary: 0 corroborated, 0 disproved, 0 unchecked, 1 brief(s) claiming nothing\nLIMIT", "names no consumers"},
		"--json --brief alpha/01 --delivery " + landed: {Yes, `"result":"CORROBORATED"`, ""},
		"--base " + landed:                             {Yes, "summary: 0 corroborated, 0 disproved, 0 unchecked", ""},
		"--base " + written + "^":                      {Yes, "consumers corroboration — base " + before + " (committed diff + uncommitted working tree), 1 brief(s)\n", ""},
		"--brief alpha/01 --base " + written + "^":     {Yes, "summary: 1 corroborated", ""},
		"--brief alpha/01 --delivery " + written:       {No, "there is no src/01.txt", ""},

		// one commit against its first parent, in this history, that changes something
		"--brief alpha/01 --delivery " + landed + " --base " + written:                {Yes, "", ""},
		"--brief alpha/01 --delivery " + landed + " --base " + landed + "^1":          {Yes, "", ""},
		"--brief alpha/01 --delivery " + landed + " --base " + before:                 {Unchecked, "", "is not the first parent"},
		"--brief alpha/01 --delivery " + landed + " --base " + landed:                 {Unchecked, "", "is not the first parent"},
		"--brief alpha/01 --delivery " + landed + " --base nothing":                   {Unchecked, "", "is not the first parent"},
		"--brief alpha/01 --delivery HEAD^":                                           {Unchecked, "", "is not the id of a commit"},
		"--brief alpha/01 --delivery " + strings.Repeat("a", 40):                      {Unchecked, "", "is not in the history of this checkout"},
		"--brief alpha/01 --delivery " + aside:                                        {Unchecked, "", "not in the history of this checkout"},
		"--brief alpha/01 --delivery " + empty:                                        {Unchecked, "", "changes no file"},
		"--brief alpha/01 --delivery " + r.git("rev-list", "--max-parents=0", "HEAD"): {Unchecked, "", "cannot be read"},
	} {
		code, out, errs := r.run(append([]string{"--consumers"}, strings.Fields(args)...)...)
		if code != want.code || !strings.Contains(out, want.out) || !strings.Contains(errs, want.errs) || want.code == Unchecked && want.out == "" && out != "" {
			t.Errorf("%s: exit %d, want %+v\n%s%s", args, code, want, out, errs)
		}
	}
	// Some eighty checks of delivered briefs match these lines, so every word and space of them stays.
	r.write(page, strings.Replace(r.read(page), "fixed-here\"\n", "fixed-here\"\n  - \"src/02.txt: fixed-here\"\n  - \"the board: out-of-scope (it reads nothing)\"\n", 1))
	r.write("src/01.txt", "y")
	three := r.commit(worker, "three lines")
	want := `consumers corroboration — base ` + three + `^..` + three + ` (immutable delivered snapshot), 1 brief(s)

acme:app:alpha:01
  CORROBORATED  src/01.txt: fixed-here
                  ↳ the change touches src/01.txt
  DISPROVED     src/02.txt: fixed-here
                  ↳ there is no src/02.txt, and the change did not remove it
  UNCHECKED     the board: out-of-scope (it reads nothing)
                  ↳ whether it is out of scope is for a reviewer to say

summary: 1 corroborated, 1 disproved, 1 unchecked, 0 brief(s) claiming nothing
UNCHECKED entries are NOT passes — each one's truth is the reviewer's call, stated in the brief's Verify Expect column (brief-rule 9).
LIMIT: only the entries written above were judged — an OMITTED consumer is invisible to this gate.
`
	if _, out, _ := r.run("--consumers", "--brief", "alpha/01", "--delivery", three); out != want {
		t.Errorf("the lines changed:\n%s\nwant:\n%s", out, want)
	}
	r.git("reset", "-q", "--hard", "HEAD^")
	// once the delivery is on record, the brief alone says which commit to ask
	r.record(`{"v":1,"kind":"delivery","brief":"alpha/01","at":"2030-01-01T00:00:00Z","by":{"login":"worker[bot]","uid":11,"kind":"app"},"basis":"recorded","commit":"` + landed + `","delivery":{"pr":7,"merge":"` + landed + `"}}`)
	r.commit(worker, "record the delivery")
	if code, out, errs := r.run("--consumers", "--brief", "alpha/01", "--base", "HEAD^"); code != Unchecked || out != "" || !strings.Contains(errs, "does not show it as landed") {
		t.Errorf("a delivery that nobody saw land: exit %d\n%s%s", code, out, errs)
	}
	r.git("update-ref", "refs/remotes/origin/main", landed)
	if code, out, errs := r.run("--consumers", "--brief", "alpha/01", "--base", "HEAD^"); code != Yes || !strings.Contains(out, "  CORROBORATED  ") {
		t.Errorf("a delivery on record: exit %d\n%s%s", code, out, errs)
	}
	// a delivery elsewhere, and a list that only says it landed, are none of this repository
	other := func(at, basis, repo, merge string) string {
		return `{"v":1,"kind":"delivery","brief":"alpha/01","at":"` + at + `T00:00:00Z","by":{"login":"worker[bot]","uid":11,"kind":"app"},"basis":"` + basis + `","commit":"` + merge + `","delivery":{"repo":"` + repo + `","pr":8,"merge":"` + merge + `"}}`
	}
	r.record(other("2030-01-02", "recorded", "acme/lib", strings.Repeat("a", 40)))
	r.record(other("2030-01-03", "recorded", "acme/app", landed))
	r.commit(worker, "record the same again")
	if code, out, errs := r.run("--consumers", "--brief", "alpha/01", "--base", "HEAD^"); code != Yes || !strings.Contains(out, landed) {
		t.Errorf("one delivery here: exit %d\n%s%s", code, out, errs)
	}
	// with two, a person says which one is meant
	r.record(other("2030-01-04", "recorded", "acme/app", written))
	r.commit(worker, "record another")
	if code, out, errs := r.run("--consumers", "--brief", "alpha/01", "--base", "HEAD^"); code != Unchecked || out != "" || !strings.Contains(errs, landed+", "+written) || !strings.Contains(errs, "pass --delivery") {
		t.Errorf("two deliveries: exit %d\n%s%s", code, out, errs)
	}
	if code, out, errs := r.run("--consumers", "--brief", "alpha/01", "--delivery", landed); code != Yes {
		t.Errorf("two deliveries, one named: exit %d\n%s%s", code, out, errs)
	}
	// a page that an earlier change wrote a line of is only asked about the new line
	r.write(page, strings.Replace(r.read(page), "fixed-here\"\n", "fixed-here\"\n  - \"docs/none.md: fixed-here\"\n", 1))
	r.commit(worker, "one more line")
	if code, out, _ := r.run("--consumers", "--base", "HEAD^"); code != No || !strings.Contains(out, "\n  UNCHECKED     src/01.txt: fixed-here\n") || !strings.Contains(out, "summary: 0 corroborated, 1 disproved, 1 unchecked") {
		t.Errorf("exit %d %s", code, out)
	}
}

func TestHelpNamesOnlyWhatIsThere(t *testing.T) {
	r := newRepo(t)
	_, out, _ := r.run("help")
	list, rest, _ := strings.Cut(out, "\nThe same commands as flags")
	flags, _, _ := strings.Cut(rest, "\nFlags:\n")
	for _, x := range commands() {
		inList := regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(x.Name) + ` +\S`).MatchString(list)
		if want := x.Gone == "" && x.Doc != ""; inList != want {
			t.Errorf("%s: in the list of commands %v, want %v", x.Name, inList, want)
		}
		if x.Flag != "" && strings.Contains(flags, "  --"+x.Flag+" ") != (x.Gone == "") {
			t.Errorf("--%s: gone %q", x.Flag, x.Gone)
		}
	}
	if strings.Contains(out, "  --  ") || regexp.MustCompile(`(?m)^  --\S+ *$`).MatchString(rest) {
		t.Error("it lists a flag without a name or without a use")
	}
	if _, out, _ := r.run("init", "--help"); !strings.Contains(out, "github or gitlab") {
		t.Errorf("init asks which forge: %s", out)
	}
	if _, out, _ = r.run("rowread", "--help"); !strings.HasPrefix(out, "statusgen rowread: ") || strings.Contains(out, "Commands:") {
		t.Errorf("one command: %s", out)
	}
}

func TestWhatACommandIsNotToldTwice(t *testing.T) {
	r := newRepo(t)
	if code, _, errs := r.run("--sha", "abc"); code != Unchecked || !strings.Contains(errs, "without a command statusgen writes STATUS.md; it does not take --sha") || r.read("STATUS.md") != "old\n" {
		t.Errorf("exit %d %s", code, errs)
	}
	if code, _, errs := r.run("--write-and-record", "--sha", "abc"); code != Unchecked || !strings.Contains(errs, "--write-and-record does not take --sha") || r.read("STATUS.md") != "old\n" {
		t.Errorf("exit %d %s", code, errs)
	}
	name := ""
	for _, x := range replaced {
		if x.in == onEnv {
			name = strings.Fields(x.names)[0]
		}
	}
	if name == "" {
		t.Fatal("the table names no variable")
	}
	for value, want := range map[string]bool{"x": true, "": false} {
		if _, out := r.under([]string{name + "=" + value}, "rules"); strings.Contains(out, name+" is set and nothing reads it") != want {
			t.Errorf("%s=%q: %s", name, value, out)
		}
	}
}

// The verify queue publishes a word for every turn a brief can wait for; a turn without a word would
// be published as unreadable.
func TestEveryTurnHasItsWord(t *testing.T) {
	for _, c := range []struct {
		bucket board.Bucket
		act    string
		status string
		want   string
	}{
		{board.Desk, "gather-witness", "", verifyqueue.Evidence}, {board.Desk, "judge", "", verifyqueue.Judgment},
		{board.Runner, "verify-run", "", verifyqueue.Runner}, {board.Runner, "next-flip", "", verifyqueue.Continuation}, {board.Rework, "", "", verifyqueue.Continuation},
		{board.HumanGate, "", "", verifyqueue.Human}, {board.OnlyYou, "", "", verifyqueue.Human}, {board.EnvBlocked, "", "", verifyqueue.Human},
		{board.Shelved, "", "parked", verifyqueue.Parked}, {board.Shelved, "", "paused", verifyqueue.Paused}, {board.Unchecked, "", "", verifyqueue.Unreadable},
	} {
		w := board.Wait{Bucket: c.bucket}
		w.Act.Kind = c.act
		if got := queueClass(w, &tree.Stream{Status: c.status}); got != c.want {
			t.Errorf("%s %s %s: %s, want %s", c.bucket, c.act, c.status, got, c.want)
		}
	}
}

func TestTheBoardIsOnlyCompared(t *testing.T) {
	r := newRepo(t)
	for _, flag := range strings.Fields(strings.Repeat("--check --dry-run ", 8)) { // the README is out of date too, and comes after it
		if code, out, errs := r.run(flag); code != No || out != "" || !strings.Contains(errs, "STATUS.md is out of date") || r.read("STATUS.md") != "old\n" {
			t.Errorf("%s: exit %d %s%s", flag, code, out, errs)
		}
	}
	if err := os.Remove(filepath.Join(r.dir, "STATUS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(r.dir, "STATUS.md"), 0o755); err != nil { // there, and not a file
		t.Fatal(err)
	}
	if code, _, errs := r.run("--check"); code != Unchecked || !strings.Contains(errs, "STATUS.md") {
		t.Errorf("a board that cannot be read: exit %d %s", code, errs)
	}
}

func TestLaunchFollowsEveryStep(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/alpha/brief-03-three.md", brief("03", "depends: [alpha/02, alpha/77]\n"))
	code, out, errs := r.run("--launch", "--launch-target", "alpha/03")
	if code != Yes || !regexp.MustCompile(`(?m)^alpha/01 +todo +Part 01$`).MatchString(out) || !regexp.MustCompile(`(?m)^alpha/77 +unknown `).MatchString(out) || !strings.Contains(out, "BLOCKED: 3 of 3") {
		t.Errorf("exit %d %s%s", code, out, errs)
	}
}

func TestCheckChangeInWords(t *testing.T) {
	r := edited(t, true)
	r.edit("test -f src/01.txt", "test -s src/01.txt")
	r.edit("id: c2", "id: c3")
	say := func(want int, args ...string) string {
		t.Helper()
		code, out, errs := r.run(append([]string{"check-change", "alpha/01"}, args...)...)
		if code != want {
			t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errs)
		}
		return out + errs
	}
	all := []string{"--reason", "c1=x", "--reason", "c2=x", "--reason", "c3=x"}
	if s := say(Unchecked, append(all, "--reason", "c1=y")...); !strings.Contains(s, "--reason c1=y is not one reason for one check") {
		t.Error(s)
	}
	if s := say(Unchecked, append(all, "--for", "nobody")...); !strings.Contains(s, "--for nobody is nobody in the roster") {
		t.Error(s)
	}
	for _, c := range []struct {
		args       []string
		want, none string
	}{{append(all, "--dry-run"), "dry-run: nothing written", "\nrecord: "}, {all, "\nrecord: ", "would record"}, {nil, "on record already", "record: "}} {
		s := say(Yes, c.args...)
		for _, want := range []string{c.want, "check c2: ", " → dropped\n", "check c3: new → ", "held until an account of the roster that neither made this change nor wrote the delivery comments on #4, the sign-off card or the pull request that delivered it:\n"} {
			if !strings.Contains(s, want) {
				t.Errorf("%v lacks %q: %s", c.args, want, s)
			}
		}
		if strings.Contains(s, c.none) {
			t.Errorf("%v says %q: %s", c.args, c.none, s)
		}
	}
	page := "docs/streams/alpha/brief-02-two.md" // nobody delivered this one
	r.write(page, strings.Replace(r.read(page), "test -f src/02.txt", "test -s src/02.txt", 1))
	if _, s, _ := r.run("check-change", "alpha/02"); !strings.Contains(s, "is not delivered at the base, and nobody has to decide on it") {
		t.Error(s)
	}
}
