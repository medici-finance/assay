package brief

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// with gives the briefs of a changed copy of the usual files.
func with(t *testing.T, fixes map[string]fix, change func(fs fstest.MapFS)) ([]Brief, error) {
	t.Helper()
	fs := files(fixes)
	change(fs)
	return Parse(fs)
}

func pick(t *testing.T, all []Brief, num string) Brief {
	t.Helper()
	for _, b := range all {
		if b.ID == "alpha/"+num {
			return b
		}
	}
	t.Fatal("no brief " + num)
	return Brief{}
}

func job(t *testing.T, all []Brief, num string) Job {
	t.Helper()
	for _, j := range Jobs(all, "tip") {
		if j.Key == "alpha/"+num {
			return j
		}
	}
	t.Fatal("no job " + num)
	return Job{}
}

const readme = "docs/streams/alpha/README.md"

func path3(num string) string { return "docs/streams/alpha/brief-" + num + "-x.md" }

// A board that cannot be read is an error for all: a brief that is not seen would look withdrawn.
func TestBadBoardIsAnError(t *testing.T) {
	swap := func(old, new string) func(fstest.MapFS) {
		return func(fs fstest.MapFS) {
			s := string(fs[readme].Data)
			if !strings.Contains(s, old) {
				t.Fatal("nothing to change: " + old)
			}
			fs[readme].Data = []byte(strings.Replace(s, old, new, 1))
		}
	}
	for what, change := range map[string]func(fstest.MapFS){
		"no README":      func(fs fstest.MapFS) { delete(fs, readme); fs["docs/streams/alpha/notes.md"] = &fstest.MapFile{} },
		"no frontmatter": swap("---\nstream: alpha\nstatus: active\n---\n", ""), "not closed": swap("active\n---", "active"), "not YAML": swap("active", "["),
		"no wave column": swap("| Wave |", "| W |"), "no number column": swap("| # |", "| N |"), "a cell too few": swap("| 05 | Five | 2 |", "| 05 | Five |"),
		"the last cell missing": swap("| 05 | Five | 2 | todo | — | — |", "| 05 | Five | 2 | todo | — |"), "a cell at the end": swap("| 05 | Five | 2 | todo | — | — |", "| 05 | Five | 2 | todo | — | — | x |"),
		"a cell too many": swap("| 05 | Five |", "| 05 | Five | x |"), "wave is no number": swap("| Five | 2 |", "| Five | two |"), "on the board twice": swap("| 05 |", "| 04 |"),
		"unreadable finding": func(fs fstest.MapFS) { fs["docs/streams/findings/1.md"] = &fstest.MapFile{Data: []byte("text")} },
		"finding with bad YAML": func(fs fstest.MapFS) {
			fs["docs/streams/findings/1.md"] = &fstest.MapFile{Data: []byte("---\naffects: 5\n---\n")}
		},
	} {
		if all, err := with(t, nil, change); err == nil {
			t.Errorf("%s: %d briefs were read", what, len(all))
		}
	}
	if _, err := with(t, nil, swap("active", "paused")); err != nil {
		t.Error(err)
	}
}

// Each thing that is wrong in a brief is named, keeps it from starting, and leaves it to a person.
func TestBadBriefWaitsForAPerson(t *testing.T) {
	swap := func(old, new string) func(string) string {
		return func(s string) string {
			if !strings.Contains(s, old) {
				t.Fatal("nothing to change: " + old)
			}
			return strings.Replace(s, old, new, 1)
		}
	}
	add := func(line string) func(string) string { return swap("issues: []\n", "issues: []\n"+line+"\n") }
	cases := map[string]func(string) string{
		"unknown schema": swap("brief-v2", "brief-v9"), "is not closed": func(s string) string { return "---\n" + strings.ReplaceAll(s, "---", "") },
		"homed-in": add("homed-in: elsewhere"), "title must be text": swap("title: T03", "title: 5"), "depends must be a list": swap("depends: []", "depends: alpha/01"),
		"depends must be a list of text": swap("depends: []", "depends: [1]"), "gates must be a list": add("gates: x"), "gates has an entry": add("gates:\n  - {on: alpha/01, type: ruling}"),
		"gates has an entry without on": add("gates:\n  - {type: ruling, reason: r}"), "ruling must be text": add("ruling: 5"), "version must be": add("version: x"),
		"unknown question": swap("customer:", "colour: \"no\", customer:"), "risk customer must be": swap("customer: \"no\", ", ""), "says it is brief": swap("brief: alpha/03", "brief: alpha/04"),
		"is not model or human": swap("gate: model", "gate: auto"), "already": add("issues: []"),
	}
	for _, k := range strings.Fields("title depends unblocks effort gate risk issues authored sources") {
		cases[k+" is missing"] = swap("\n"+k+":", "\nx-"+k+":")
	}
	for problem, change := range cases {
		all, err := with(t, nil, func(fs fstest.MapFS) { fs[path3("03")].Data = []byte(change(text("03", fix{}))) })
		if err != nil {
			t.Fatal(problem, err)
		}
		b, j := pick(t, all, "03"), job(t, all, "03")
		if !strings.Contains(b.Problem, problem) || b.Gate != "human" || j.Gate != "human" || j.Hold == "" || Eligible(b, all).State != CouldNotCheck {
			t.Errorf("%s: problem %q, gate %s, job gate %s, hold %q, %+v", problem, b.Problem, b.Gate, j.Gate, j.Hold, Eligible(b, all))
		}
		if o := job(t, all, "05"); o.Hold != "" || o.Gate != "model" {
			t.Errorf("%s: another brief is held too: %+v", problem, o)
		}
	}
	all, err := with(t, nil, func(fs fstest.MapFS) {
		fs["docs/streams/alpha/brief-03-again.md"] = &fstest.MapFile{Data: []byte(text("03", fix{}))}
	})
	if b := pick(t, all, "03"); err != nil || !strings.Contains(b.Problem, "two brief files") {
		t.Errorf("two files: %q %v", b.Problem, err)
	}
	all, err = with(t, nil, func(fs fstest.MapFS) {
		fs[readme].Data = []byte(strings.Replace(string(fs[readme].Data), "stream: alpha", "stream: beta", 1))
	})
	if err != nil || !strings.Contains(all[2].Problem, "sits in alpha") {
		t.Errorf("a stream under another name: %+v %v", all[2], err)
	}
}

// The gate that the brief gives, or a stricter one, is the gate of its job.
func TestGateOfAJob(t *testing.T) {
	all := parseAll(t, map[string]fix{"03": {}, "04": {gate: "human"}, "05": {risk: "yes"}, "06": {rows: "| 1 | check:ci | `true` | it looks right |"}})
	for num, want := range map[string]string{"03": "model", "04": "human", "05": "human", "06": "human"} {
		if got := job(t, all, num).Gate; got != want {
			t.Errorf("%s: gate %s, want %s", num, got, want)
		}
	}
	for _, old := range []string{"no frontmatter at all\n", "---\nschema: legacy\ngate: model\n---\n"} {
		all, err := with(t, nil, func(fs fstest.MapFS) { fs[path3("03")].Data = []byte(old) })
		if err != nil || job(t, all, "03").Gate != "human" {
			t.Errorf("an old brief says nothing the fleet can rely on, and its job has gate %s (%v)", job(t, all, "03").Gate, err)
		}
	}
	all, err := with(t, nil, func(fs fstest.MapFS) { delete(fs, path3("03")) })
	if j := job(t, all, "03"); err != nil || j.Gate != "human" || !strings.Contains(j.Hold, "no brief file") || j.Brief != "Three" {
		t.Errorf("a row without a file: %+v %v", j, err)
	}
}

// What an unattended worker cannot settle is held, with the reason. The others are not.
func TestWhatIsHeld(t *testing.T) {
	for name, c := range map[string]struct {
		fix    fix
		design string // a file that exists
		want   string
	}{
		"plain": {fix{}, "", ""}, "blocked": {fix{extra: "blocked-by: a vendor\n"}, "", "blocked by a vendor"},
		"no rows":       {fix{rows: "nothing"}, "", "it has no Verify rows"},
		"late, model":   {fix{extra: "x: 1\n"}, "late", ""},
		"late, human":   {fix{gate: "human"}, "late", "design record"},
		"design absent": {fix{gate: "human", extra: "design: DR-2\n"}, "late", "design record"},
		"design there":  {fix{gate: "human", extra: "design: DR-1\n"}, "late", ""},
		"no design":     {fix{gate: "human", extra: "design: x\n"}, "late", "design record"},
		"last day":      {fix{gate: "human"}, "2026-09-05", ""},
		"ruled":         {fix{gate: "human", extra: "decision-issue: 4\nruling: yes, do it\n"}, "", ""},
		"not ruled":     {fix{gate: "human", extra: "decision-issue: 4\n"}, "", "#4 has no recorded ruling"},
		"model gate":    {fix{gate: "model", extra: "decision-issue: 4\n"}, "", ""},
	} {
		all, err := with(t, map[string]fix{"03": c.fix}, func(fs fstest.MapFS) {
			for _, d := range []string{"DR-1", "x"} {
				fs["docs/streams/decisions/"+d+".md"] = &fstest.MapFile{Data: []byte("x")}
			}
			at := map[string]string{"": "2026-08-01", "late": "2026-09-06"}[c.design]
			if at == "" {
				at = c.design
			}
			fs[path3("03")].Data = []byte(strings.Replace(string(fs[path3("03")].Data), "2026-08-01", at, 1))
		})
		if err != nil {
			t.Fatal(name, err)
		}
		if got := job(t, all, "03").Hold; c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: hold %q, want %q", name, got, c.want)
		}
	}
	table := func(cols, cells string) string {
		return "\n| # | Class | " + cols + " | Command | Expect |\n|---|---|---|---|---|\n| 2 | check | " + cells + " | exit 0 |\n"
	}
	for rows, want := range map[string]string{
		table("Env", "tree | `true`"): "", table("Env", " | `true`"): "", table("Env", "host:db | `true`"): "runs on a host", table("Env", "service | `true`"): "runs on a service",
		table("Env", "moon | `true`"): "unknown env", table("Shell", "`sh` | `true`"): "", table("Shell", "pwsh | `true`"): "needs shell pwsh",
		table("X", "x | see `docs/x`: `a b`"): "path or reference", table("X", "x | "): "has no command", table("X", "x | `.golangci.yml` is clean"): "dotfile", table("X", "x | `FooBar` works"): "code name",
		table("X", "x | `lint` with `a b`"): "lone word", table("X", "x | `a.go` is there"): "file name", table("X", "x | `make x <name>`"): "placeholder",
	} {
		b := parsed(t, map[string]fix{"03": {rows: "| 1 | check:ci | `true` | exit 0 |\n" + rows}})["03"]
		if want == "" && b.Hold != "" || !strings.Contains(b.Hold, want) || len(b.Rows) != 2 {
			t.Errorf("%s: hold %q, want %q; %d rows", rows, b.Hold, want, len(b.Rows))
		}
	}
}

// Only a marker that a reader of the page sees as a code span of its own makes a command.
func TestMarkedCommands(t *testing.T) {
	for cell, want := range map[string]string{
		"look: `cmd: a b`": "a b", "`cmd: a b`, then `cmd: c d`": "a b", "`cmd: a b`x and `cmd: c d`": "cmd: a b", "x`cmd: a b`": "cmd: a b",
		"<!-- `cmd: rm x` --> `a b`": "cmd: rm x", "[`cmd: rm x`](y)": "cmd: rm x", "`cmd: `": "cmd:",
	} {
		got, _ := liftCommand(cell)
		if got != want {
			t.Errorf("%s: %q, want %q", cell, got, want)
		}
	}
	if s := markedCommand("<!-- `cmd: rm x` -->"); s != "" {
		t.Errorf("text that nobody sees became the command %q", s)
	}
	rows := parsed(t, map[string]fix{"03": {rows: "| 1 | check | `a b` | |\n| | check | `c d` | |\n| - | check | `e f` | |"}})["03"].Rows
	if len(rows) != 3 || rows[1].ID != "2" {
		t.Errorf("a row without a number: %+v", rows)
	}
}

func TestWhoMayStart(t *testing.T) {
	base := func() []Brief {
		return []Brief{{ID: "a/1", Status: "todo", StreamStatus: "active", Schema: "brief-v2"}, {ID: "a/2", Status: "implemented"}, {ID: "a/3", Status: "verified"}, {ID: "a/4", Status: "withdrawn"}, {ID: "b/1", Status: "todo"}, {ID: "a/5", Status: "implemented", HumanPass: true}}
	}
	for name, c := range map[string]struct {
		set   func(all []Brief)
		state string
		waits bool
		words string
	}{
		"plain":               {func([]Brief) {}, Startable, false, ""},
		"problem":             {func(a []Brief) { a[0].Problem = "broken" }, CouldNotCheck, false, "broken"},
		"paused":              {func(a []Brief) { a[0].StreamStatus = "paused" }, Held, false, "its stream is paused"},
		"finding":             {func(a []Brief) { a[0].Finding = "F-1" }, Held, false, "open finding F-1"},
		"elsewhere":           {func(a []Brief) { a[0].HomedIn = "o/r" }, Held, false, "belongs in o/r"},
		"delivered":           {func(a []Brief) { a[0].Landed.PR = 7 }, Held, false, "PR #7"},
		"implemented":         {func(a []Brief) { a[0].Status = "implemented" }, Held, false, "it is implemented"},
		"depends, done":       {func(a []Brief) { a[0].Depends = []string{"a/3", "a/5"} }, Startable, false, ""},
		"depends, open":       {func(a []Brief) { a[0].Depends = []string{"a/2"} }, Held, true, "a/2 (implemented)"},
		"depends, gone":       {func(a []Brief) { a[0].Depends = []string{"a/4"} }, Held, true, "a/4 (withdrawn)"},
		"open and absent":     {func(a []Brief) { a[0].Depends = []string{"a/2", "a/9"} }, Held, false, "a/9, which is not on this board"},
		"gate, done":          {func(a []Brief) { a[0].Gates = []Edge{{Ref: "a/3"}} }, Startable, false, ""},
		"gate, open":          {func(a []Brief) { a[0].Gates = []Edge{{Ref: "a/2"}} }, Held, true, "a/2"},
		"gate, a pass":        {func(a []Brief) { a[0].Gates = []Edge{{Ref: "a/5"}} }, Held, true, "a/5"},
		"gate, issue":         {func(a []Brief) { a[0].Gates = []Edge{{Ref: "#4"}} }, CouldNotCheck, false, "issue #4"},
		"gate, elsewhere":     {func(a []Brief) { a[0].Gates = []Edge{{Ref: "assay:x/1"}} }, CouldNotCheck, false, "another repository"},
		"gate, unknown":       {func(a []Brief) { a[0].Gates = []Edge{{Ref: "a/9"}} }, CouldNotCheck, false, "cannot be found"},
		"not evaluated":       {func(a []Brief) { a[0].unread = []string{"measures"} }, CouldNotCheck, false, "measures"},
		"old, no wave before": {func(a []Brief) { a[0].Schema = ""; a[0].Wave = 0 }, Startable, false, ""},
		"old, earlier wave":   {func(a []Brief) { a[0].Schema = ""; a[0].Wave = 1; a[5].Wave = 1 }, Held, true, "waits for a/2 (implemented)"},
		"old, own wave":       {func(a []Brief) { a[0].Schema = ""; a[0].Wave = 1; a[1].Wave = 1; a[5].Wave = 1 }, Startable, false, ""},
	} {
		all := base()
		c.set(all)
		v := Eligible(all[0], all)
		if v.State != c.state || v.Waiting != c.waits || !strings.Contains(v.Reason, c.words) {
			t.Errorf("%s: %+v, want %s waiting=%v %q", name, v, c.state, c.waits, c.words)
		}
		if strings.HasPrefix(name, "old, earlier") && !slices.Equal(v.On, []string{"a/2"}) {
			t.Errorf("%s: waits for %v", name, v.On)
		}
	}
}

// How each state on the board becomes a job.
func TestJobsOfABoard(t *testing.T) {
	b := func(id, status string) Brief {
		return Brief{ID: id, Status: status, StreamStatus: "active", Schema: "brief-v2", Gate: "model", Text: "x", Checks: []api.Check{{ID: "1", Command: "true"}}}
	}
	all := []Brief{b("a/1", "verified"), b("a/2", "implemented"), b("a/3", "in-progress"), b("a/4", "todo"), b("a/5", "todo"), b("a/6", "todo"), b("a/7", "withdrawn"), b("a/8", "implemented"), b("a/9", "todo"), b("a/10", "todo"), b("a/11", "done")}
	all[1].Hold = "blocked by x"
	all[3].Depends, all[3].Gates = []string{"a/1"}, []Edge{{Ref: "a/2"}}
	all[4].Schema, all[4].Wave = "", 1
	all[5].Hold, all[5].StreamStatus = "no checks", "paused"
	all[7].HumanPass = true
	all[8].Gates = []Edge{{Ref: "a/8"}}
	all[9].Finding, all[9].Depends = "F-1", []string{"a/1"}
	all[10].Landed = Delivery{5, "abc"}
	var got []string
	for _, j := range Jobs(all, "tip") {
		got = append(got, strings.TrimSpace(fmt.Sprintf("%s done=%s built=%v waits=%v depends=%v hold=%s", j.Key, j.Done, j.Built, j.Waits, j.Depends, j.Hold)))
	}
	want := `a/1 done=tip built=false waits=false depends=[] hold=
a/2 done= built=true waits=false depends=[] hold=blocked by x
a/3 done= built=false waits=false depends=[] hold=in progress under the old tools
a/4 done= built=false waits=true depends=[a/1 a/2] hold=
a/5 done= built=false waits=true depends=[a/2 a/3 a/4 a/6 a/8 a/9 a/10] hold=
a/6 done= built=false waits=false depends=[] hold=its stream is paused; no checks
a/8 done=tip built=false waits=false depends=[] hold=
a/9 done= built=false waits=true depends=[a/8] hold=waits for the owner's sign-off of a/8
a/10 done= built=false waits=false depends=[a/1] hold=open finding F-1
a/11 done=abc built=false waits=false depends=[] hold=`
	if s := strings.Join(got, "\n"); s != want {
		t.Errorf("got\n%s\nwant\n%s", s, want)
	}
}

// A brief that is not built yet is not signed off by old evidence, and only the brief itself can call a delivery a part.
func TestPassAndPartOfABrief(t *testing.T) {
	b := parsed(t, map[string]fix{"02": {gate: "human", evidence: "**VERIFY: PASS**"}, "03": {gate: "human", evidence: "**VERIFY: PASS**"},
		"04": {extra: "delivery:\n  - {in: \"assay#8\", covers: whole}\n  - {in: \"assay#9\", covers: partial}\n"}})
	if !b["02"].HumanPass || b["03"].HumanPass {
		t.Errorf("implemented: %v, todo: %v", b["02"].HumanPass, b["03"].HumanPass)
	}
	if !slices.Equal(b["04"].partial, []int{9}) {
		t.Errorf("parts: %v", b["04"].partial)
	}
}

func TestFindingsHoldTheirBriefs(t *testing.T) {
	find := func(name, fm string) func(fstest.MapFS) {
		return func(fs fstest.MapFS) {
			fs["docs/streams/findings/"+name] = &fstest.MapFile{Data: []byte("---\nid: F-1\n" + fm + "\n---\n")}
		}
	}
	for what, c := range map[string]struct {
		change func(fstest.MapFS)
		held   bool
	}{
		"open": {find("1.md", "affects: [alpha/03]"), true}, "long name": {find("1.md", "affects: [x/1, alpha/brief-03]"), true}, "resolved": {find("1.md", "affects: [alpha/03]\nresolved: true"), false},
		"stream": {find("1.md", "affects: [alpha]"), false}, "readme": {find("README.md", "affects: [alpha/03]"), false},
	} {
		all, err := with(t, nil, c.change)
		if err != nil {
			t.Fatal(what, err)
		}
		if got := pick(t, all, "03").Finding == "F-1"; got != c.held || strings.Contains(job(t, all, "03").Hold, "F-1") != c.held {
			t.Errorf("%s: held %v", what, got)
		}
	}
}

func TestJudgesOfAChange(t *testing.T) {
	checks := []api.Check{{Command: "bash ci/run.sh"}, {Command: "./tools/x/new.sh && go test ./a"}}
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

// Text that no run can settle is never read as something it does not say.
func TestExpectationsThatCannotBeRead(t *testing.T) {
	for _, e := range []string{"its output contains `a`", "the tool's output contains `a`", "no output contains `a`", "nothing in the output contains `a`", "if it exits early, output contains `a`",
		"output contains it", "output contains no errors", "output contains `a`/`b`", "output contains all rows", "output contains ``", "output is ``"} {
		if pass, settled, _ := Judge(e, 0, []byte("a")); pass || settled {
			t.Errorf("%s: pass %v, settled %v", e, pass, settled)
		}
	}
	if pass, settled, _ := Judge("output contains `exit 3`", 0, []byte("exit 3")); !pass || !settled {
		t.Error("a quoted exit is text, not the status")
	}
}

func TestSameChecksWordForWord(t *testing.T) {
	read := func(rows string) Brief {
		b, err := Read("alpha/03", text("03", fix{rows: rows}))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	one, more := "| 1 | check:ci | `true` | exit 0 |", "| 2 | check:ci | `false` | exit 1 |"
	for rows, want := range map[string]bool{one: true, one + "\n" + more: false, "nothing": false, strings.Replace(one, "0", "1", 1): false, strings.Replace(one, "true", "yes", 1): false, strings.Replace(one, ":ci", "", 1): false} {
		if SameChecks(read(one), read(rows)) != want || SameChecks(read(rows), read(one)) != want {
			t.Errorf("%s: want same=%v", rows, want)
		}
	}
	if s, _, err := BoardRow(strings.Replace(board, "| 03 | Three | 2 | todo | — | — |", "| 03 | Three | todo |", 1), "03"); err == nil {
		t.Errorf("a row with too few cells was read as %q", s)
	}
	if s, _, err := BoardRow(board, "99"); err == nil {
		t.Errorf("a row that is not there was read as %q", s)
	}
}

// What the history of main says about a brief.
func TestDeliveriesInTheHistory(t *testing.T) {
	dir := t.TempDir()
	run := func(stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("", "init", "-q", "-b", "main")
	empty := run("", "hash-object", "-t", "tree", "-w", "--stdin")
	commit := func(text string, parents ...string) string {
		args := []string{"commit-tree", empty, "-m", text}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		return run("", args...)
	}
	old := commit("old (#1)\n\nBrief: a/01")
	tip := commit("new (#2)\n\nBrief: a/01\nBrief: A/02", old)
	tip = commit("direct work\n\nBrief: a/03", tip)
	side := commit("side\n\nBrief: a/04", old)
	tip = commit("Merge pull request #3 from o/side\n\nBrief: a/05", tip, side)
	again := commit("more\n\nBrief: a/06", side)
	tip = commit("Merge pull request #4 from o/again", tip, again)
	tip = commit("write it (#5)\n\nAuthors: a/07", tip)
	got, err := Delivered(dir, tip)
	if err != nil {
		t.Fatal(err)
	}
	s := ""
	for _, id := range sorted(got) {
		s += id
		for _, d := range got[id] {
			s += fmt.Sprint(" ", d.PR)
		}
		s += ";"
	}
	if s != "a/01 2 1;a/02 2;a/05 3;a/06 4;" {
		t.Error(s)
	}
	if _, err := ParseCommit(dir, tip); err == nil || !strings.Contains(err.Error(), "no docs/streams") {
		t.Errorf("a commit without briefs: %v", err)
	}
	if _, err := objects(dir, []string{old, strings.Repeat("0", 40)}); err == nil {
		t.Error("an object that is not there was read")
	}
	// The newest delivery counts, a link is no brief, and what lies 400 commits back is still seen.
	at := filepath.Join(dir, "docs/streams/alpha")
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	for p, f := range files(map[string]fix{"03": {}}) {
		if strings.HasPrefix(p, "docs/streams/alpha") {
			if err := os.WriteFile(filepath.Join(dir, p), f.Data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Remove(filepath.Join(at, "brief-04-x.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("brief-03-x.md", filepath.Join(at, "brief-04-x.md")); err != nil {
		t.Fatal(err)
	}
	run("", "add", ".")
	run("", "commit", "-qm", "one (#8)\n\nBrief: alpha/03")
	run("", "commit", "-q", "--allow-empty", "-m", "two (#9)\n\nBrief: alpha/03")
	var in strings.Builder
	for i := range 398 {
		fmt.Fprintf(&in, "commit refs/heads/main\ncommitter t <t@t> 1700000000 +0000\ndata 2\nx\n")
		if i == 0 {
			in.WriteString("from refs/heads/main^0\n")
		}
	}
	run(in.String(), "fast-import", "--quiet")
	all, err := ParseCommit(dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if b := pick(t, all, "03"); b.Landed.PR != 9 {
		t.Errorf("delivered by #%d, want the newest, #9", b.Landed.PR)
	}
	if b := pick(t, all, "04"); b.Path != "" {
		t.Error("a link was read as a brief")
	}
	if _, err := Parse(os.DirFS(dir)); err != nil {
		t.Error(err)
	} else if all, _ := Parse(os.DirFS(dir)); pick(t, all, "04").Path != "" {
		t.Error("a link in a checkout was read as a brief")
	}
}

// An object is what was asked for, or an error: never the next one in its place.
func TestObjectsAreTheOnesAskedFor(t *testing.T) {
	dir := t.TempDir()
	hash := func(text string) string {
		b, err := git(dir, []byte(text), "hash-object", "-w", "--stdin")
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	if _, err := git(dir, nil, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	a, b := hash("a\n"), hash("b\n\n")
	if got, err := objects(dir, []string{a, b}); err != nil || got[a] != "a\n" || got[b] != "b\n\n" {
		t.Errorf("%q %v", got, err)
	}
	for _, ids := range [][]string{{a[:12]}, {a, strings.Repeat("0", 40), b}, {a, ""}} { // the short name is answered with the full one
		if got, err := objects(dir, ids); err == nil {
			t.Errorf("%q: %q", ids, got)
		}
	}
}

// The brief says what a job may touch. Everything else is for the owner, or, for source, new tests and documents, is undone for one more
// run of the checks.
func TestScopeOfAChange(t *testing.T) {
	text := "# B\n\n## Context\n\nfiles:\n- `a/x.go`, `a/run.sh`\n- `b/**` (planned)\n- `c/*_test.go` — tests\n- `d`\n\n## Verify\n"
	existing := []string{"a/x.go", "a/run.sh", "c/a_test.go", "lib.go", "want.txt", "c/b.sh", "old_test.go", "changelog/old.md"}
	checks := []api.Check{{ID: "1", Command: "bash b/new.sh && bash a/run.sh"}}
	for p, want := range map[string]struct {
		asks bool
		run  string
	}{
		"a/x.go": {}, "a/run.sh": {run: "restore"}, "b/deep/new.txt": {}, "b/new.sh": {}, "b/lib.sh": {run: "drop"}, "c/a_test.go": {run: "restore"}, "d/e.txt": {}, "a/x_test.go": {run: "drop"}, "a/test_x.sh": {run: "drop"},
		"changelog/new.md": {run: "drop"}, "changelog/old.md": {run: "restore"}, "lib.go": {run: "restore"}, "other/new.go": {run: "drop"}, "other/new_test.go": {run: "drop"},
		"old_test.go": {true, "restore"}, "want.txt": {true, "restore"}, "c/b.sh": {true, "restore"}, ".gitattributes": {true, "drop"}, "json.py": {true, "drop"}, "GNUmakefile": {true, "drop"}, "dx": {true, "drop"},
	} {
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
	if got := Undeclared("no list", []string{"a.go"}, nil); !strings.Contains(got, "no files list") {
		t.Error(got)
	}
	if got := Undeclared("## Context\nfiles:\n- see the plan for these\n", []string{"a.go"}, nil); !strings.Contains(got, "cannot be read") {
		t.Error(got)
	}
	if got := Undeclared(text, []string{"1.txt", "2.txt", "3.txt", "4.txt", "5.txt", "6.txt", "7.txt"}, nil); !strings.HasSuffix(got, "5.txt, 2 more") {
		t.Error(got)
	}
}
