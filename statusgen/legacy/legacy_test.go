package legacy

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestMatchers(t *testing.T) {
	for cell, want := range map[string]string{
		"exit 0":                              "exit == 0",
		"exit 1; output 0":                    "exit == 1|stdout == 0",
		"non-zero exit":                       "exit >= 1",
		"output is `ok`":                      "lines contains ok",
		"output is `3` or more":               "stdout >= 3",
		"exit 0; output contains `a` and `b`": "stdout contains a|stdout contains b|exit == 0",
		"exit 0; output does not contain `a`": "stdout excludes a|exit == 0",
		"exit 0; exit 4 (could-not-check) when signed out": "exit unknown 4|exit == 0",
		"exit 0; caught by rows 5 and 6":                   "exit == 0",
		"prints 1, 2":                                      "",
		"the page reads well":                              "",
		"`a` or `b` appears":                               "",
		"output contains `ok`, though it may exit 3":       "",
	} {
		xs, _ := matchers(cell)
		var got []string
		for _, x := range xs {
			got = append(got, strings.TrimSpace(x.Kind+" "+x.Op+" "+x.Value))
		}
		slices.Sort(got)
		w := strings.Split(want, "|")
		slices.Sort(w)
		if strings.Join(got, "|") != strings.Join(w, "|") {
			t.Errorf("%q: %q, want %q", cell, got, w)
		}
	}
}

func TestFiles(t *testing.T) {
	for _, c := range []struct{ in, paths, prob string }{
		{"files: `a/b.go`, `a/{c,d}.go` (new), c/d.md", "a/b.go a/c.go a/d.go c/d.md", ""},
		{"files:\n- `a/b.go:12-30` — beside `x/y.go`\n- a/dir/ (planned)\n  and a/e.go\nfacts: `no/way.go`", "a/b.go a/dir/ a/e.go", "files-mention"},
		{"files: `a/b.go`,\n`a/c.go`\n\n`z/z.go`", "a/b.go a/c.go", ""},
		{"files: `a/b.go`\nmore words", "a/b.go", "files-cut-short"},
		{"files: `README.md`", "README.md", ""},
		{"files: `a/b.go`, `b_test.go`", "a/b.go", "files-no-directory"},
		{"files: `a/*.go`, `~" + "/x.go`, `demo/02`, the usual ones", "", "files-pattern files-outside files-two-words files-word"},
		{"files: `a/b.go", "", "files-unclosed"},
		{"files: none (a decision)", "", ""},
		{"nothing: here", "", ""},
	} {
		paths, prob := Files("## Context\n" + c.in + "\n\n## Task\nfiles: `t/t.go`\n")
		for i := range prob {
			prob[i], _, _ = strings.Cut(prob[i], ":")
		}
		if got := strings.Join(paths, " "); got != c.paths {
			t.Errorf("%q: paths %q, want %q", c.in, got, c.paths)
		}
		if got := strings.Join(prob, " "); got != c.prob {
			t.Errorf("%q: prob %q, want %q", c.in, got, c.prob)
		}
	}
}

func TestInputs(t *testing.T) {
	for in, want := range map[string][]string{
		"files: `a/b.go`": nil,
		"inputs:":         {},
		"inputs: `a/b.go`, ./c/ — and `d/e.go`": {"a/b.go", "c/"},
		"inputs:\n- a/b.go\n- `a/*.go`\nfacts:": {"a/b.go", "a/*.go"},
		"inputs: `a/b.go":                       {"`a/b.go"},
	} {
		got := Inputs("## Context\n" + in + "\n\n## Task\ninputs: t/t.go\n")
		if (got == nil) != (want == nil) || !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestTags(t *testing.T) {
	for cell, want := range map[string]string{
		"check:ci +mutation": "ci mutation ",
		"check +banana flow": "host banana flow ",
		"+banana":            "host banana ",
		"vibes +banana":      "vibes banana vibes",
	} {
		var v verifyRow
		bad := v.setClass(cell, "")
		if got := v.Class + " " + strings.Join(v.Tags, " ") + " " + bad; got != want {
			t.Errorf("%q: %q, want %q", cell, got, want)
		}
	}
}

func TestDrillRows(t *testing.T) {
	got := DrillRows("## Steps\n| # | Evidence |\n|---|---|\n| 9 | x |\n## Drill rows\n| # | Action | Evidence |\n|---|---|---|\n| 1 | go | |\n| 2 | `a \\| b` | seen |\n")
	want := []map[string]string{{"#": "1", "action": "go", "evidence": ""}, {"#": "2", "action": "`a | b`", "evidence": "seen"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

const verify = "## Verify\n| # | Command | Expect | Class |\n|---|---|---|---|\n| 1 | `make one` | exit 0 | check:ci |\n| 2 | `make two` | exit 0 | check:ci |\n\n## Evidence\n"

// runs renders the run events as "day who verdict id=result...", with * on a row bound to the current check.
func runs(events []fact.Event) string {
	var out []string
	for _, e := range events {
		if e.Kind != fact.KRun {
			continue
		}
		s := e.At.Format("01-02") + " " + e.By.Login + e.By.For + e.Run.Model + " " + e.Run.Verdict.String()
		for _, r := range e.Run.Checks {
			mark := ""
			if r.Hash != "" {
				mark = "*"
			}
			s += " " + r.ID + mark + "=" + r.Result.String()
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func TestEvidenceShapes(t *testing.T) {
	const w = "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n"
	row := func(id, cmd, res string) string {
		return "| " + id + " | `" + cmd + "` | " + res + " | sha256:0123456789ab | 2030-01-02 | v[bot] @ 0123456 |\n"
	}
	for name, c := range map[string]struct{ in, want, prob string }{
		"witness":          {w + row("1", "make one", "pass exit=0") + row("2", "make two", "fail exit=2") + "\n**VERIFY: FAIL**\n", "01-02 v[bot] fail 1*=pass 2*=fail", ""},
		"changed command":  {w + row("1", "make won", "pass exit=0") + "\n**VERIFY: PASS**\n", "01-02 v[bot] pass 1=pass", ""},
		"no verdict":       {w + row("1", "make one", "pass exit=0"), "01-02 v[bot] unknown 1*=pass", ""},
		"quoted verdict":   {w + row("1", "make one", "pass exit=0") + "\nwrite `**VERIFY: PASS**`\n> **VERIFY: PASS**\n", "01-02 v[bot] unknown 1*=pass", ""},
		"struck verdict":   {w + row("1", "make one", "pass exit=0") + "\n~~**VERIFY: PASS**~~\n", "01-02 v[bot] unknown 1*=pass", ""},
		"a pass after it":  {w + row("1", "make one", "fail exit=2") + "\n**VERIFY: FAIL**\n\n**VERIFY: PASS**\n", "01-02 v[bot] fail 1*=fail", ""},
		"held after it":    {w + row("1", "make one", "fail exit=2") + "\n**VERIFY: FAIL**\n\n**VERIFY: BLOCKED**\n", "01-02 v[bot] fail 1*=fail", ""},
		"a pass, held":     {w + row("1", "make one", "pass exit=0") + "\n**VERIFY: PASS**\n\n**VERIFY: BLOCKED**\n", "01-02 v[bot] held 1*=pass", ""},
		"other word":       {w + row("1", "make one", "pass exit=0") + "\n**VERIFY: BLOCKED** until June\n", "01-02 v[bot] held 1*=pass", ""},
		"prose result":     {w + row("1", "make one", "all good, exit 0"), "01-02 v[bot] unknown 1*=unknown", "result-prose"},
		"exit only":        {"| # | Command | Exit |\n|---|---|---|\n| 1 | `make one` | 0 |\n\n### x\n", "01-01  unknown 1*=pass", "run-undated"},
		"heading date":     {"### Run 2030-01-03\n| Row | Result |\n|---|---|\n| 1 | PASS |\n", "01-03  unknown 1=pass", ""},
		"two runs, a pass": {w + row("1", "make one", "pass") + strings.ReplaceAll(row("1", "make one", "pass"), "0123456 ", "abcdef0 ") + "\n**VERIFY: PASS**\n", "01-02 v[bot] unknown 1*=pass; 01-02 v[bot] unknown 1*=pass", "verdict-over-several-runs"},
		"held beats pass":  {w + row("1", "make one", "held") + row("1", "make one", "pass exit=0"), "01-02 v[bot] unknown 1*=held", ""},
		"no header":        {strings.SplitAfterN(w, "\n", 2)[1] + row("1", "make one", "pass") + "\n**VERIFY: PASS**\n", "01-02 v[bot] pass 1*=pass", ""},
		"no separator":     {strings.SplitAfterN(w, "\n", 2)[0] + row("1", "make one", "pass") + "\n**VERIFY: PASS**\n", "01-02 v[bot] pass 1*=pass", ""},
		"unclear rows":     {"|---|---|\n" + row("1", "make one", "pass") + "| 2 | `make two` | works | none | 2030-01-02 | me |\n", "", "evidence-headless"},
		"qualified pass":   {w + row("1", "make one", "pass") + "\n**VERIFY: PASS-with-notes**\n", "01-02 v[bot] unknown 1*=pass", "verdict-word"},
		"table over its heading": {strings.ReplaceAll(w+row("1", "make one", "fail"), "0123456 ", "abcdef0 ") + "### Run A at abcdef0\nwords\n**VERIFY: FAIL**\n" +
			w + row("1", "make one", "pass") + "### Run B at 0123456\nwords\n**VERIFY: PASS**\n", "01-02 v[bot] fail 1*=fail; 01-02 v[bot] pass 1*=pass", ""},
		"human": {strings.ReplaceAll(w+row("1", "make one", "pass"), "v[bot] @ 0123456", "human:ann"), "01-02 ann unknown 1*=pass", ""},
	} {
		_, events, prob := Facts(Input{ID: "demo/01", Body: verify + c.in})
		if got := runs(events); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		for i := range prob {
			prob[i], _, _ = strings.Cut(prob[i], ":")
		}
		if got := strings.Join(prob, " "); got != c.prob {
			t.Errorf("%s: prob %q, want %q", name, got, c.prob)
		}
	}
}

func TestOutcomes(t *testing.T) {
	body := verify + "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `make one` | pass exit=0 | sha256:0123456789ab | 2030-01-02 | v[bot] @ 0123456 |\n\n**VERIFY: PASS**\n"
	rec := func(rest string) []Outcome {
		return []Outcome{{Src: "o.jsonl:1", Raw: json.RawMessage(`{"ts":"2030-01-02T10:00:00Z","verifier":"v[bot]",` + rest + `}`)}}
	}
	for name, c := range map[string]struct {
		out                 []Outcome
		want, prob, blocker string
	}{
		"same run":        {rec(`"outcome":"verified","sha":"0123456789"`), "01-02 v[bot] pass 1*=pass", "", ""},
		"pass that waits": {rec(`"outcome":"blocked","sha":"0123456789","blocker_kind":"human-action"`), "01-02 v[bot] pass 1*=pass", "", "human-action"},
		"disagrees":       {rec(`"outcome":"verify-fail","sha":"0123456789","row_results":[{"row":1,"result":"fail"}]`), "01-02 v[bot] fail 1*=fail", "outcome-disagrees outcome-disagrees", ""},
		"another commit":  {rec(`"outcome":"verify-fail","sha":"abcdef0123"`), "01-02 v[bot] pass 1*=pass; 01-02 v[bot] fail", "", ""},
		"unknown word":    {rec(`"outcome":"probably","sha":"abcdef0123"`), "01-02 v[bot] pass 1*=pass; 01-02 v[bot] unknown", "outcome-word", ""},
		"not a record":    {[]Outcome{{Raw: json.RawMessage(`{}`)}}, "01-02 v[bot] pass 1*=pass", "outcome-unreadable", ""},
	} {
		_, events, prob := Facts(Input{ID: "demo/01", Body: body, Outcomes: c.out})
		if got := runs(events); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		for i := range prob {
			prob[i], _, _ = strings.Cut(prob[i], ":")
		}
		if got := strings.Join(prob, " "); got != c.prob {
			t.Errorf("%s: prob %q, want %q", name, got, c.prob)
		}
		if b := events[0].Run.Blocker; c.blocker != "" && (b == nil || b.Kind != c.blocker) {
			t.Errorf("%s: blocker %v, want %s", name, b, c.blocker)
		}
	}
}

func TestStateAndApproval(t *testing.T) {
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	hist := []Transition{{At: at, From: "todo", To: "implemented"}}
	link := map[string]any{"ruling": "https://example.com/o/r/issues/7#issuecomment-42"}
	for name, c := range map[string]struct {
		in    Input
		want  fact.Status
		basis fact.Basis
		kinds string
	}{
		"todo":            {Input{Status: "todo"}, fact.Todo, "", ""},
		"history agrees":  {Input{Status: "implemented", History: hist}, fact.Implemented, fact.Imported, "state"},
		"board moved on":  {Input{Status: "verified", History: hist}, fact.Verified, fact.Inferred, "state state"},
		"no history":      {Input{Status: "done"}, fact.Done, fact.Inferred, "state"},
		"stamps":          {Input{Status: "done", Verified: "2030-01-02 v[bot] @ 0123456", Reviewed: "2030-01-03 r[bot] (approved PR #5 @ 0123456)"}, fact.Done, fact.Inferred, "run review state"},
		"unreadable cell": {Input{Status: "done", Reviewed: "yes"}, fact.Done, fact.Inferred, "state"},
		"ruling link":     {Input{Status: "todo", Meta: link}, fact.Todo, "", "approval"},
		"ruling prose":    {Input{Status: "todo", Meta: map[string]any{"ruling": "approved by ann"}}, fact.Todo, "", ""},
		"withdrawn": {Input{Status: "withdrawn", Meta: map[string]any{"withdrawn-reason": "moot", "withdrawn-date": "2030-01-05"}},
			fact.Withdrawn, fact.Imported, "state"},
	} {
		c.in.ID = "demo/01"
		checks, events, _ := Facts(c.in)
		s := fact.Reduce(checks, events)
		var kinds []string
		for _, e := range events {
			kinds = append(kinds, string(e.Kind))
			if a := e.Approval; e.Kind == fact.KApproval && (a.Comment != 42 || a.Issue != 7 || a.Repo != "o/r" || a.Verdict != fact.Unknown) {
				t.Errorf("%s: approval %+v", name, a)
			}
		}
		if s.Status != c.want || strings.Join(kinds, " ") != c.kinds {
			t.Errorf("%s: %s with %v, want %s with %s", name, s.Status, kinds, c.want, c.kinds)
		}
		if s.Since != nil && s.Since.Basis != c.basis {
			t.Errorf("%s: basis %s, want %s", name, s.Since.Basis, c.basis)
		}
	}
}

// A row that says exit 0 and no more passes only a check that asks for exit 0 and no more.
func TestExitOnlyRows(t *testing.T) {
	const hand = "| # | Command | Result | Runner |\n|---|---|---|---|\n"
	const columns = "| # | Command | Exit | Output |\n|---|---|---|---|\n"
	for name, c := range map[string]struct{ cmd, expect, class, table, row, want string }{
		"plain":             {"`make`", "exit 0", "check", hand, "| 1 | `make` | exit 0 | me |", "pass"},
		"other words":       {"`make`", "Exit code: `0`.", "check:ci", hand, "| 1 | `make` | **exit 0** | me |", "pass"},
		"own column":        {"`make`", "exits 0", "check", columns, "| 1 | `make` | 0 | sha256:0123456789ab |", "pass"},
		"prose in expect":   {"`make`", "exit 0; every test ran", "check", hand, "| 1 | `make` | exit 0 | me |", "unknown result-exit-only"},
		"gloss in expect":   {"`make`", "exit 0 (all tests)", "check", hand, "| 1 | `make` | exit 0 | me |", "unknown result-exit-only"},
		"matcher in expect": {"`make`", "exit 0, no output", "check", hand, "| 1 | `make` | exit 0 | me |", "unknown result-exit-only"},
		"prose at command":  {"`make a` leaves the tree clean", "exit 0", "check", hand, "| 1 | `make a` | exit 0 | me |", "unknown result-exit-only"},
		"asks for another":  {"`make`", "exit 1", "check", hand, "| 1 | `make` | exit 0 | me |", "unknown result-exit-only"},
		"a person's":        {"`make`", "exit 0", "gate:human", hand, "| 1 | `make` | exit 0 | me |", "unknown result-exit-only"},
		"a model's":         {"`make`", "exit 0", "gate:model", hand, "| 1 | `make` | exit 0 | me |", "unknown result-exit-only"},
		"row says more":     {"`make`", "exit 0", "check", hand, "| 1 | `make` | exit 0, but two were skipped | me |", "unknown result-exit-only"},
		"failed":            {"`make`", "exit 0", "check", hand, "| 1 | `make` | exit 2 | me |", "unknown result-exit-only"},
		"a bare number":     {"`make`", "exit 0", "check", hand, "| 1 | `make` | 0 | me |", "unknown result-exit-only"},
		"output says more":  {"`make`", "exit 0", "check", columns, "| 1 | `make` | 0 | two were skipped |", "unknown result-exit-only"},
		"verdict in output": {"`make`", "exit 0; quick", "check", columns, "| 1 | `make` | 0 | **PASS** — took a second |", "pass"},
		"fail in output":    {"`make`", "exit 0; quick", "check", columns, "| 1 | `make` | 0 | FAIL as written: took a day |", "fail"},
		"a tool's PASS":     {"`make`", "exit 0; quick", "check", columns, "| 1 | `make` | 0 | PASS ok demo 0.1s |", "unknown result-exit-only"},
		"PASS in the text":  {"`make`", "exit 0; quick", "check", columns, "| 1 | `make` | 0 | LINT: PASS |", "unknown result-exit-only"},
		"code then verdict": {"`make`", "exit 0; quick", "check", hand, "| 1 | `make` | 0. PASS: took a second | me |", "pass"},
		"its own number":    {"`make`", "exit 0; quick", "check", hand, "| 1 | `make` | Verify row 1: passed, in a second | me |", "pass"},
		"another number":    {"`make`", "exit 0; quick", "check", hand, "| 1 | `make` | Verify row 2: passed, in a second | me |", "unknown result-prose"},
		"another command":   {"`make`", "exit 0", "check", hand, "| 1 | `make all` | exit 0 | me |", "unknown result-exit-only"},
	} {
		body := "## Verify\n| # | Command | Expect | Class |\n|---|---|---|---|\n| 1 | " + c.cmd + " | " + c.expect + " | " + c.class + " |\n\n## Evidence\n### 2030-01-02\n" + c.table + c.row + "\n"
		_, evs, prob := Facts(Input{ID: "s/01", Body: body})
		got := evs[0].Run.Checks[0].Result.String()
		if len(prob) > 0 {
			got += " " + strings.SplitN(prob[0], ":", 2)[0]
		}
		if got != c.want || evs[0].Basis == fact.Recorded {
			t.Errorf("%s: %s (%s), want %s", name, got, evs[0].Basis, c.want)
		}
	}
}

// An answer carries the hash of the check it answered, not of what the check became.
func TestAnswersKeepTheirQuestion(t *testing.T) {
	const evidence = "\n## Evidence\n### x\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n"
	const row1 = "| 1 | `make a` | pass exit=0 | sha256:0123456789ab | 2030-01-02 | v[bot] @ 0123456 |\n"
	const row2 = "| 1 | `make a` | pass exit=0 | sha256:0123456789ab | 2030-01-05 | v[bot] @ abcdef0 |\n"
	const plain = "| 1 | `make a` | exit 0 | none | 2030-01-02 | v[bot] @ 0123456 |\n"
	ask := func(cmd, expect string) string {
		return "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | " + cmd + " | " + expect + " |\n"
	}
	hash := func(verify string) string {
		c, _, _ := Facts(Input{ID: "s/01", Body: verify})
		return c[0].Hash()
	}
	wide := func(verify string) string {
		c, _, _ := Facts(Input{ID: "s/01", Body: verify})
		return fact.Digest(c[0])
	}
	was, now := ask("`make a`", "exit 0"), ask("`make a`", "exit 0, no output")
	loose, tight := ask("`make a`", "exit 0, and it is quick"), ask("`make a`", "exit 0, and it is quick and quiet")
	for name, c := range map[string]struct {
		body    string
		earlier []string
		want    []string
	}{
		"no history":              {now + evidence + row1, nil, []string{hash(now)}},
		"never reworded":          {now + evidence + row1, []string{now, now + evidence + row1}, []string{hash(now)}},
		"reworded before the run": {now + evidence + row1, []string{was, now, now + evidence + row1}, []string{hash(now)}},
		"reworded with the run":   {now + evidence + row1, []string{was, now + evidence + row1}, []string{hash(now)}},
		"reworded after the run":  {now + evidence + row1, []string{was, was + evidence + row1, now + evidence + row1}, []string{hash(was)}},
		"changed and changed back": {now + evidence + row1, []string{now + evidence + row1, was + evidence + row1, now + evidence + row1},
			[]string{hash(now)}},
		"run again since":   {now + evidence + row1 + row2, []string{was + evidence + row1, now + evidence + row1}, []string{hash(was), hash(now)}},
		"not committed yet": {now + evidence + row1, []string{was + evidence + row1}, []string{hash(was)}},
		"a new command":     {ask("`make b`", "exit 0") + evidence + row1, []string{was + evidence + row1}, []string{hash(was)}},
		"only its words":    {tight + evidence + row1, []string{loose + evidence + row1}, []string{wide(loose)}},
		"other quotes": {ask("`make \"a b\"`", "exit 0") + evidence + strings.Replace(row1, "make a", "make \"a b\"", 1),
			[]string{ask("`make  'a b'`", "exit 0") + evidence + strings.Replace(row1, "make a", "make 'a b'", 1)}, []string{hash(ask("`make \"a b\"`", "exit 0"))}},
		"quotes that matter": {ask("`make \"$a\"`", "exit 0") + evidence + strings.Replace(row1, "make a", "make \"$a\"", 1),
			[]string{ask("`make '$a'`", "exit 0") + evidence + strings.Replace(row1, "make a", "make '$a'", 1)}, []string{hash(ask("`make '$a'`", "exit 0"))}},
		"only its class": {strings.ReplaceAll(strings.ReplaceAll(now, "Expect |", "Expect | Class |"), "no output |", "no output | check:ci |") + evidence + row1,
			[]string{now + evidence + row1}, []string{hash(strings.ReplaceAll(strings.ReplaceAll(now, "Expect |", "Expect | Class |"), "no output |", "no output | check:ci |"))}},
		"only spaces":           {tight + evidence + row1, []string{strings.Replace(tight, "quick and", "quick  and", 1) + evidence + row1}, []string{hash(tight)}},
		"it asked for the exit": {was + evidence + plain, []string{now + evidence + plain}, []string{hash(now) + " unknown"}},
	} {
		_, evs, _ := Facts(Input{ID: "s/01", Body: c.body, Earlier: versions(c.earlier)})
		var got []string
		for _, e := range evs {
			for _, r := range e.Run.Checks {
				if r.Result != fact.Pass {
					r.Hash += " " + r.Result.String()
				}
				got = append(got, r.Hash)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// versions are committed a day apart, from the first of January.
func versions(bodies []string) (out []Version) {
	for i, b := range bodies {
		out = append(out, Version{time.Date(2026, 1, 1+i, 12, 0, 0, 0, time.UTC), "", b})
	}
	return out
}

// A row that words its command another way speaks for the check its number names, unless the
// history or the row itself says otherwise.
func TestRowsBoundByNumber(t *testing.T) {
	verify := func(cmd string) string {
		return "## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | " + cmd + " | exit 0, no output |\n"
	}
	row := func(cmd, result string) string {
		return "| 1 | " + cmd + " | " + result + " | 2026-01-03 | verifier @ abcdef1 |\n"
	}
	evidence := "\n## Evidence\n\n| # | Command | Result | Date | Runner |\n|---|---|---|---|---|\n"
	const check = "`make a` in a clean tree, then `make b`"
	good := row("row 1 as written", "pass")
	for name, c := range map[string]struct {
		check string
		rows  string
		older []string // the file before the rows came, oldest first; committed a day apart from 1 January
		want  bool
	}{
		"as written":               {check, good, []string{verify(check)}, true},
		"a failure too":            {check, row("row 1 as written", "fail"), []string{verify(check)}, true},
		"both commands named":      {check, row("`make a`, `make b`, by hand", "pass"), []string{verify(check)}, true},
		"edited since":             {check, good, []string{verify("`make b` in a clean tree")}, false},
		"edited before the run":    {check, good, []string{verify("`make b` in a clean tree"), verify(check), verify(check)}, true},
		"edited before the row":    {check, good, []string{verify(check), verify(check), verify("`make c` in a tree"), verify(check)}, false},
		"no such number then":      {check, good, []string{strings.Replace(verify(check), "| 1 |", "| 2 |", 1)}, false},
		"came with the brief":      {check, good, nil, false},
		"one of two":               {check, row("`make a`", "pass"), []string{verify(check)}, false},
		"another command":          {check, row("`go test ./...` instead of make", "pass"), []string{verify(check)}, false},
		"another program":          {"look at the page", row("curl -s localhost", "pass"), []string{verify("look at the page")}, false},
		"twice in one run":         {check, good + row("again, by hand", "pass"), []string{verify(check)}, false},
		"vacuous":                  {check, row("row 1 as written", "pass, but vacuous"), []string{verify(check)}, false},
		"not vacuous":              {check, row("row 1 as written", "pass, not vacuous"), []string{verify(check)}, true},
		"explained, not extended":  {"`make a` — builds the tree at `HEAD of main`", row("`make a`", "pass"), []string{verify("`make a` — builds the tree at `HEAD of main`")}, true},
		"extended by a second one": {"`make a` — then `make b --all`", row("`make a`", "pass"), []string{verify("`make a` — then `make b --all`")}, false},
	} {
		body := verify(c.check) + evidence + c.rows
		cs, evs, prob := Facts(Input{ID: "s/01", Body: body, Earlier: versions(append(slices.Clone(c.older), body))})
		for _, e := range evs {
			for _, r := range e.Run.Checks {
				if got := r.Hash == cs[0].Hash() && r.ByNumber; got != c.want || !c.want && r.Hash != "" {
					t.Errorf("%s: %+v, %q", name, r, prob)
				}
			}
		}
	}
	_, evs, _ := Facts(Input{ID: "s/01", Body: verify(check) + evidence + good, Earlier: versions([]string{verify(check)})})
	if r := evs[0].Run.Checks[0]; r.Hash != "" {
		t.Errorf("a row no commit holds: %+v", r)
	}
}

// Two runs of one day: which came last, and whether a record is about a run in the file.
func TestRunsOfOneDay(t *testing.T) {
	const verify = "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make a` | exit 0 |\n"
	const evidence = "\n## Evidence\n"
	table := func(result, verdict, runner string) string {
		return "\n### run\n| # | Command | Result | Date | Runner |\n|---|---|---|---|---|\n| 1 | `make a` | " + result + " | 2030-01-02 | " + runner + " |\n\n**VERIFY: " + verdict + "**\n"
	}
	at := func(day, hour int) time.Time { return time.Date(2030, 1, day, hour, 0, 0, 0, time.UTC) }
	held := func(field, sha string) []Outcome {
		return []Outcome{{Src: "o.json", Raw: []byte(`{"ts":"2030-01-02T12:00:00Z","outcome":"blocked","` + field + `":"` + sha + `"}`)}}
	}
	v := func(day, hour int, commit, body string) Version {
		return Version{at(day, hour), commit, verify + evidence + body}
	}
	pass, stop, again := table("pass", "PASS", "v[bot] @ 0123456"), table("held", "HELD", "w[bot]"), table("held", "HELD", "x[bot]")
	for name, c := range map[string]struct {
		body     string
		earlier  []Version
		outcomes []Outcome
		want     string
	}{
		"nothing tells":          {pass, nil, held("source_sha", "fffffff"), "pass 00 imported, held 12 imported"},
		"written down after it":  {pass, []Version{v(1, 1, "aaaaaaa", ""), v(2, 15, "bbbbbbb", pass)}, held("source_sha", "fffffff"), "held 12 imported, pass 15 imported"},
		"written down before it": {pass, []Version{v(1, 1, "aaaaaaa", ""), v(2, 9, "bbbbbbb", pass)}, held("source_sha", "fffffff"), "pass 09 imported, held 12 imported"},
		"landed the day after":   {pass, []Version{v(1, 1, "aaaaaaa", ""), v(3, 8, "bbbbbbb", pass)}, held("source_sha", "fffffff"), "held 12 imported, pass 23 imported"},
		"no record that day":     {pass, []Version{v(1, 1, "aaaaaaa", ""), v(2, 15, "bbbbbbb", pass)}, nil, "pass 00 imported"},
		"two could be it":        {stop + again, nil, held("sha", "bbbbbbb"), "held 00 imported, held 00 imported, held 12 imported, unplaced"},
		"its commit wrote one": {stop + again, []Version{v(1, 1, "aaaaaaa", ""), v(2, 9, "ccccccc", again), v(2, 13, "bbbbbbb", stop+again)}, held("sha", "bbbbbbb"),
			"held 09 imported, held 12 imported"},
	} {
		_, evs, prob := Facts(Input{ID: "s/01", Body: verify + evidence + c.body, Earlier: c.earlier, Outcomes: c.outcomes})
		var got []string
		for _, e := range evs {
			if e.Kind == fact.KRun {
				got = append(got, e.Run.Verdict.String()+e.At.Format(" 15 ")+string(e.Basis))
			}
		}
		for _, p := range prob {
			if strings.HasPrefix(p, "outcome-unplaced") {
				got = append(got, "unplaced")
			}
		}
		if got := strings.Join(got, ", "); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestForHuman(t *testing.T) {
	for cell, want := range map[string]bool{
		"**gate:human — not by a model.** (a) mint the key":  true,
		"gate:human bootstrap":                               true,
		"**Live (human, drill).** `kubectl get x`":           true,
		"**Live negative (human).** push a red commit":       true,
		"(offline, gate:human) look at the page":             true,
		"**(gate: human, live cluster)** open it":            true,
		"on a pull request that moves a `gate: human` brief": false,
		"**Human acts are recorded.** `grep x y`":            false,
		"`test -f x` (human reads it)":                       false,
		"**A route typed as (human-written).** `go test`":    false,
	} {
		if forHuman(cell) != want {
			t.Errorf("%s: %v", cell, !want)
		}
	}
}

// A record names its checks by number: it speaks for one when history shows it unedited.
func TestRecordsBoundByNumber(t *testing.T) {
	check := func(cmd string) string {
		return "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `" + cmd + "` | exit 0 |\n"
	}
	version := func(day, hour int, body string) Version {
		return Version{time.Date(2030, 1, day, hour, 0, 0, 0, time.UTC), "", body}
	}
	prose := "\n## Evidence\n### x\n| # | Command | Result | Date | Runner |\n|---|---|---|---|---|\n| 1 | %s | looks fine | 2030-01-02 | v[bot] @ 0123456 |\n"
	const rows = `{"row":1,"result":"pass"}`
	for name, c := range map[string]struct {
		body    string
		earlier []Version
		rows    string
		want    string
	}{
		"no history":             {check("make a"), nil, rows, "pass"},
		"never edited":           {check("make a"), []Version{version(1, 1, check("make a"))}, rows, "pass linked"},
		"a fail counts the same": {check("make a"), []Version{version(1, 1, check("make a"))}, `{"row":1,"result":"fail"}`, "fail linked"},
		"edited before the run":  {check("make a"), []Version{version(1, 1, check("make b")), version(1, 9, check("make a"))}, rows, "pass linked"},
		"edited that day":        {check("make a"), []Version{version(1, 1, check("make b")), version(2, 9, check("make a"))}, rows, "pass, told"},
		"edited since":           {check("make a"), []Version{version(1, 1, check("make b")), version(3, 1, check("make a"))}, rows, "pass, told"},
		"written later":          {check("make a"), []Version{version(3, 1, check("make a"))}, rows, "pass, told"},
		"two rows":               {check("make a"), []Version{version(1, 1, check("make a"))}, rows + "," + rows, "pass pass, told"},
		"with a row nobody can read": {check("make a") + strings.Replace(prose, "%s", "as written", 1), []Version{version(1, 1, check("make a"))}, rows,
			"pass linked"},
		"with a row of another command": {check("make a") + strings.Replace(prose, "%s", "`make c`", 1), []Version{version(1, 1, check("make a"))}, rows, "pass, told"},
	} {
		out := []Outcome{{Src: "o.json", Raw: []byte(`{"ts":"2030-01-02T12:00:00Z","outcome":"verified","source_sha":"0123456","row_results":[` + c.rows + `]}`)}}
		_, evs, prob := Facts(Input{ID: "s/01", Body: c.body, Earlier: c.earlier, Outcomes: out})
		var got []string
		for _, e := range evs {
			if e.Kind == fact.KRun {
				for _, r := range e.Run.Checks {
					if got = append(got, r.Result.String()); r.Hash != "" && r.ByNumber {
						got = append(got, "linked")
					}
				}
			}
		}
		s := strings.Join(got, " ")
		if slices.ContainsFunc(prob, func(p string) bool { return strings.HasPrefix(p, Unlinked) }) {
			s += ", told"
		}
		if s != c.want {
			t.Errorf("%s: %s, want %s", name, s, c.want)
		}
	}
}

// A script that ends in an echo of the exit code exits 0 whatever happened.
func TestEchoedCode(t *testing.T) {
	const tool = "| 1 | `%s` | pass exit=0 | sha256:%s | 2030-01-02 | v[bot] @ 0123456 |"
	const shown, other = "93ff7811a209", "0123456789ab" // the digest of "rc=0\n", and one of something else
	const head = "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n"
	const hand = "| # | Command | Observed | Date | Runner |\n|---|---|---|---|---|\n"
	for name, c := range map[string]struct{ cmd, expect, run, matcher, rows, want string }{
		"output shows it":       {"make x; echo rc=$?", "rc=0", "make x", "exit == 0", head + fmt.Sprintf(tool, "make x; echo rc=$?", shown), "pass linked"},
		"output is another":     {"make x; echo rc=$?", "rc=0", "make x", "exit == 0", head + fmt.Sprintf(tool, "make x; echo rc=$?", other), "pass"},
		"ran without the echo":  {"make x; echo rc=$?", "rc=0", "make x", "exit == 0", head + fmt.Sprintf(tool, "make x", other), "pass linked"},
		"a person wrote it":     {"make x; echo rc=$?", "rc=0", "make x", "exit == 0", hand + "| 1 | `make x; echo rc=$?` | PASS, rc=0 | 2030-01-02 | me |", "pass linked"},
		"a person did not":      {"make x; echo rc=$?", "rc=0", "make x", "exit == 0", hand + "| 1 | `make x; echo rc=$?` | PASS | 2030-01-02 | me |", "pass"},
		"another code":          {"make x; echo $?", "`4`", "make x", "exit == 4", hand + "| 1 | `make x; echo $?` | PASS, printed 4 | 2030-01-02 | me |", "pass linked"},
		"a code that is wrong":  {"make x; echo $?", "`4`", "make x", "exit == 4", hand + "| 1 | `make x; echo $?` | PASS, exit 0 | 2030-01-02 | me |", "pass"},
		"a fail needs no proof": {"make x; echo rc=$?", "rc=0", "make x", "exit == 0", hand + "| 1 | `make x; echo rc=$?` | FAIL | 2030-01-02 | me |", "fail linked"},
		"a matcher reads it":    {"make x; echo rc=$?", "output contains `rc=0`", "make x; echo rc=$?", "stdout contains rc=0", hand, ""},
		"a count beside it":     {"make x; echo $?", "`0` — of ≥ 5 files", "make x", "exit == 0", hand, ""},
		"nothing can fail it":   {"make x; echo done", "exit 0", "make x; echo done", "", hand, ""},
		"two counts, one pipe":  {"grep a f \\| wc -l", "`0` — was ≥ 5", "grep a f | wc -l", "stdout == 0", hand, ""},
		"two counts, two greps": {"grep -c a f; grep -c b f", "`1`, then ≥ 5", "grep -c a f; grep -c b f", "", hand, ""},
	} {
		body := "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `" + c.cmd + "` | " + c.expect + " |\n\n## Evidence\n### x\n" + c.rows + "\n"
		checks, evs, _ := Facts(Input{ID: "s/01", Body: body})
		matcher, got := "", ""
		for _, x := range checks[0].Expect {
			matcher = strings.TrimSpace(matcher + " " + x.Kind + " " + x.Op + " " + x.Value)
		}
		for _, e := range evs {
			for _, r := range e.Run.Checks {
				if got = r.Result.String(); r.Hash == checks[0].Hash() {
					got += " linked"
				}
			}
		}
		if checks[0].Run != c.run || matcher != c.matcher || got != c.want {
			t.Errorf("%s: %q, %q, %q; want %q, %q, %q", name, checks[0].Run, matcher, got, c.run, c.matcher, c.want)
		}
	}
}

// A table nobody can read does not undo what a tool recorded, unless it says something against it.
func TestUnreadAfterRecorded(t *testing.T) {
	const verify = "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make x` | exit 0; quick |\n\n## Evidence\n### a\n"
	const tool = "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `make x` | pass exit=0 | sha256:0123456789ab | 2030-01-02 | v[bot] @ 0123456 |\n\n**VERIFY: PASS**\n"
	hand := func(day int, cell, verdict string) string {
		return fmt.Sprintf("\n### b\n| # | Command | Observed | Date | Runner |\n|---|---|---|---|---|\n| 1 | `make x` | %s | 2030-01-%02d | me |\n%s", cell, day, verdict)
	}
	for name, c := range map[string]struct{ body, want string }{
		"nothing against it":  {tool + hand(3, "as written, 4 lines", ""), "pass kept"},
		"exit 0 and words":    {tool + hand(3, "exit 0; as written", "\n**VERIFY: BLOCKED**\n"), "pass kept"},
		"a word of refusal":   {tool + hand(3, "as written, but not run whole: skipped", ""), "unknown"},
		"another exit code":   {tool + hand(3, "exit 2; as written", ""), "unknown"},
		"the run failed":      {tool + hand(3, "as written, 4 lines", "\n**VERIFY: FAIL**\n"), "unknown"},
		"a hand-written pass": {hand(2, "PASS", "") + hand(3, "as written, 4 lines", ""), "unknown"},
	} {
		checks, evs, prob := Facts(Input{ID: "s/01", Body: verify + c.body})
		got := fact.Reduce(checks, evs).Result["1"].Result.String()
		if slices.ContainsFunc(prob, func(p string) bool { return strings.HasPrefix(p, "answer-kept: ") }) {
			got += " kept"
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// A check that is not read must not look like fewer checks.
func TestHiddenChecks(t *testing.T) {
	const head, one, two = "## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n", "| 1 | check:ci | `true x` | exit 0 |\n", "| 2 | check:ci | `make` | exit 0 |\n"
	for body, want := range map[string]bool{
		head + one + "\n<!-- never closed\n\n" + two + "\n## Evidence\n":            true,
		head + one + "\n```\n" + two + "\n## Evidence\n":                            true,
		head + one + "\n<!-- closed -->\n\n```\nx <!--\n```\n\n## Evidence\n\n<!--": false,
		head + one + "\nWrite `<!--` for a comment.\n":                              false,

		head + one + "\nA line between.\n\n" + two + "\n## Evidence\n":                              true,
		head + one + "\n2 | check:ci | `make` | exit 0\n":                                           true,
		head + one + "\n| # | Check | Expect |\n|---|---|---|\n| 2 | `make` | exit 0 |\n":           true,
		head + one + "\n| # | Command |\n|---|---|\n| 2 | `make` |\n":                               true,
		head + one + "| 1 | check:ci | `make` | exit 0 |\n":                                         true,
		head + one + "\n| 2 | check:ci | `make` | exit 0 |\n|---|---|---|---|\n":                    true,
		head + one + "\n| Failure mode of the work | Caught by |\n|---|---|\n| it is empty | 1 |\n": false,
		head + one + "\n| Row | The mutation that must redden it |\n|---|---|\n| 1 | drop x |\n":    false,
		head + one + "\n## Evidence\n\n| 2 | loose |\n":                                             false,
		head + one + two + "\nIt reads `a | b` and 2 of 3 | 4.\n":                                   false,
	} {
		_, _, prob := Facts(Input{ID: "a/01", Body: body})
		if got := slices.ContainsFunc(prob, func(p string) bool { return strings.HasPrefix(p, Hidden+":") }); got != want {
			t.Errorf("%q: %v", body, prob)
		}
	}
}

func TestStartOfAnOutcome(t *testing.T) {
	for said, want := range map[string]string{"": "", "soon": "", "2030-01-02T03:04:05.6+01:00": "2030-01-02T02:04:05Z", "2030-01-02T04:00:01Z": ""} {
		o := outcome{TS: time.Date(2030, 1, 2, 4, 0, 0, 0, time.UTC), Outcome: "verified", Started: said}
		got := ""
		if at := o.event("x/01").Run.Started; !at.IsZero() {
			got = at.Format(time.RFC3339Nano)
		}
		if got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}

// Every line that made a run what it is stands beside it: who wrote one of them had a hand in it.
func TestLinesOfARun(t *testing.T) {
	const head, sep = "| # | Command | Result | Output | Date | Runner |", "|---|---|---|---|---|---|"
	const row, two = "| 1 | `make one` | pass exit=0 | sha256:0123456789ab | 2030-01-02 | v[bot] @ 0123456 |", "| 2 | `make two` | pass exit=0 | sha256:0123456789ab | 2030-01-02 | v[bot] @ 0123456 |"
	const bare, day, pass = "| 1 | PASS |", "### Run 2030-01-03", "**VERIFY: PASS**"
	for name, c := range map[string][2][]string{
		"rows and verdict":   {{"words", head, sep, row, two, "", pass}, {head, row, two, pass}},
		"a day in a heading": {{day, "| Row | Result |", "|---|---|", bare}, {day, "| Row | Result |", bare}},
		"a verdict first":    {{day, pass, "", head, sep, row}, {pass, head, row}},
		"only a verdict":     {{day, pass}, {day, pass}},
	} {
		_, events, _ := Facts(Input{ID: "demo/01", Body: verify + strings.Join(c[0], "\n") + "\n"})
		if len(events) != 1 || !slices.Equal(events[0].Lines, c[1]) {
			t.Errorf("%s: %+v, want the lines %q", name, events, c[1])
		}
	}
}

// A row's prose may name could-not-check beside a code span. Only its result cell says that
// the check was not run.
// regression: #9458
func TestOnlyTheResultCellSaysCouldNotCheck(t *testing.T) {
	const prose = "exit 0; with no network `make two` reports could-not-check"
	const head = "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make one` | " + prose + " |\n| 2 | `make two` | " + prose + " |\n\n" +
		"## Evidence\n| # | Command | Expect | Result | Date | Runner |\n|---|---|---|---|---|---|\n"
	row := func(id, cmd, result string) string {
		return "| " + id + " | `" + cmd + "` | " + prose + " | " + result + " | 2030-01-02 | v[bot] @ 0123456 |\n"
	}
	for name, c := range map[string]struct{ two, verdict, want string }{
		"both passed":       {"PASS", "PASS", "01-02 v[bot] pass 1*=pass 2*=pass"},
		"one could not run": {"could-not-check: `make two` exit 1", "BLOCKED", "01-02 v[bot] held 1*=pass 2*=held"},
	} {
		_, events, prob := Facts(Input{ID: "demo/01", Body: head + row("1", "make one", "PASS") + row("2", "make two", c.two) + "\n**VERIFY: " + c.verdict + "**\n"})
		if got := runs(events); got != c.want || len(prob) != 0 {
			t.Errorf("%s: %q %q, want %q", name, got, prob, c.want)
		}
	}
}
