package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const typedHead = `---
brief: "s/01"
title: "One"
gate: "model"
schema: "brief-v2"
risk: {regulatory: "no", customer: "no", irreversible: "no", sensitive-data: "no"}
checks:
  - id: "1"
    class: ci
`

const typedTail = `  - id: "2"   # stays
    class: ci
    run: 'true'
    expect:
      - {kind: exit, op: ==, value: "0"}
wave: 1
---

# One
`

// typedRepo has a brief with check 1 as given, a pass of it on record, and then what change does.
func typedRepo(t *testing.T, check string, result fact.Result, change func(root string)) string {
	t.Helper()
	root := gitRepo(t)
	brief := typedHead + check + typedTail
	writeFile(t, root, confineBriefRel, brief)
	writeFile(t, root, "docs/streams/s/README.md", "---\nstream: s\nstatus: active\n---\n\n# S\n")
	writeFile(t, root, "data/list.txt", "item a\nitem b\nother\n")
	writeFile(t, root, "tools/old/widget.go", "package old\n")
	writeFile(t, root, "docs/streams/s/verify.d/01.sh", "grep -c item data/list.txt\n")
	gitCommit(t, root, "brief and data")
	checks, native, err := briefstore.Checks(brief)
	if err != nil || !native {
		t.Fatalf("%v, %v", native, err)
	}
	exit := 0
	e := fact.Event{V: 1, Kind: fact.KRun, Brief: "s/01", At: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), Basis: fact.Recorded,
		By: fact.Actor{Login: "ada", UID: 1}, Commit: gitRun(t, root, "rev-parse", "HEAD"),
		Run: &fact.Run{Verdict: result, Checks: []fact.CheckResult{{ID: "1", Hash: checks[0].Hash(), Result: result, Exit: &exit}}}}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "docs/streams/s/records/01/"+e.FileName(), string(raw))
	gitCommit(t, root, "a run")
	if change != nil {
		change(root)
		gitCommit(t, root, "change")
	}
	gitRun(t, root, "update-ref", baseRef, "HEAD")
	return root
}

func typedCheck(run, expect string) string {
	return "    run: '" + run + "'\n    expect:\n      - " + expect + "\n"
}

func moveWidget(t *testing.T) func(string) {
	return func(root string) {
		if err := os.MkdirAll(filepath.Join(root, "tools/new"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitRun(t, root, "mv", "tools/old/widget.go", "tools/new/widget.go")
	}
}

func TestTypedChecks(t *testing.T) {
	const exit0, two = `{kind: exit, op: ==, value: "0"}`, `{kind: stdout, op: ==, value: "2"}`
	count := typedCheck("grep -c item data/list.txt", two)
	grow := func(root string) { appendTo(t, root, "data/list.txt", "item c\n") }
	for name, c := range map[string]struct {
		check  string
		last   fact.Result
		change func(string)
		want   Verdict
		now    string // what stands in the check afterwards
	}{
		"moved":                {typedCheck("test -f tools/old/widget.go", exit0), fact.Pass, moveWidget(t), SafeRename, "run: 'test -f tools/new/widget.go'"},
		"moved, not passing":   {typedCheck("test ! -f tools/old/widget.go", exit0), fact.Pass, moveWidget(t), RefusedBehaviourChanged, ""},
		"grown":                {count, fact.Pass, grow, SafeCount, `value: "3"`},
		"grown, lines":         {typedCheck("grep item data/list.txt", `{kind: lines, op: ==, value: "2"}`), fact.Pass, grow, SafeCount, `value: "3"`},
		"grown, text repeats":  {count + "    text: 'finds 2 items'\n", fact.Pass, grow, RefusedBehaviourChanged, ""},
		"grown, last run red":  {count, fact.Fail, grow, RefusedBehaviourChanged, ""},
		"grown, line replaced": {count, fact.Pass, func(root string) { writeFile(t, root, "data/list.txt", "item a\nitem b\nitem c\n") }, RefusedBehaviourChanged, ""},
		"shrunk":               {count, fact.Pass, func(root string) { writeFile(t, root, "data/list.txt", "item a\n") }, RefusedBehaviourChanged, ""},
		"grown, in a script": {typedCheck("sh docs/streams/s/verify.d/01.sh", two), fact.Pass, func(root string) {
			grow(root)
			appendTo(t, root, "docs/streams/s/verify.d/01.sh", "# a line more\n")
		}, RefusedBehaviourChanged, ""},
		"still passes":  {count, fact.Pass, nil, RefusedUnclassified, ""},
		"needs a forge": {count + "    needs: [forge]\n", fact.Pass, grow, RefusedUnclassified, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := typedRepo(t, c.check, c.last, c.change)
			lb, err := loadBrief("", root, "s/01")
			if err != nil {
				t.Fatal(err)
			}
			row, ok := lb.row(1)
			if !ok || row.Check == nil {
				t.Fatalf("%+v", lb.Rows)
			}
			f := gatherRowFacts(root, row, lb.RiskBearing, lb.RiskReason)
			cls := Classify(f)
			if cls.Verdict != c.want {
				t.Fatalf("got %s (%s), want %s; %+v", cls.Verdict, cls.Reason, c.want, f)
			}
			if !cls.Verdict.IsSafe() {
				return
			}
			calls := stubDeskpr(t)
			for _, refused := range []bool{true, false} {
				stubCheckChange(t, refused)
				code := openRebaselinePR(root, "", lb, row, f, cls)
				status := gitRun(t, root, "status", "--porcelain", "--untracked-files=all")
				if refused {
					if code == deskkit.ExitOK || *calls != 0 || status != "" || rebaselineBranches(t, root) != "" {
						t.Fatalf("refused: exit %d, %d pull requests, status %q", code, *calls, status)
					}
					continue
				}
				files := strings.Fields(gitRun(t, root, "show", "--name-only", "--format=", "HEAD"))
				if code != deskkit.ExitOK || *calls != 1 || status != "" || !slices.Equal(files, []string{confineBriefRel, stubRecord}) {
					t.Fatalf("exit %d, %d pull requests, status %q, commit %v", code, *calls, status, files)
				}
			}
			got, err := os.ReadFile(filepath.Join(root, confineBriefRel))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), c.now) || !strings.HasSuffix(string(got), typedTail) || !strings.HasPrefix(string(got), typedHead) {
				t.Errorf("%s", got)
			}
		})
	}
}

const stubRecord = "docs/streams/s/records/01/20260902T000000Z-check-change-0123.json"

func stubCheckChange(t *testing.T, refuse bool) {
	t.Helper()
	was := recordCheckChange
	t.Cleanup(func() { recordCheckChange = was })
	recordCheckChange = func(root, brief string, row int, why string) (checkChange, error) {
		if brief != "s/01" || row != 1 || why == "" {
			t.Errorf("%s, %d, %q", brief, row, why)
		}
		if refuse {
			return checkChange{}, errors.New("no")
		}
		writeFile(t, root, stubRecord, "{}")
		return checkChange{Files: []string{stubRecord}, Approve: "approve this"}, nil
	}
}

func TestEditCheckKeepsTheRest(t *testing.T) {
	now := fact.Check{ID: "1", Class: "ci", Run: "echo b", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	for name, c := range map[string]struct{ in, want string }{
		"quoted": {typedHead + typedCheck("echo a", `{kind: exit, op: ==, value: "0"}`) + typedTail,
			typedHead + typedCheck("echo b", `{kind: exit, op: ==, value: "0"}`) + typedTail},
		"last, not indented": {"---\nchecks:\n- id: \"1\"\n  class: ci\n  run: echo a\n  expect:\n  - {kind: exit, op: ==, value: \"0\"}\nwave: 1\n---\nx\n",
			"---\nchecks:\n- id: \"1\"\n  class: ci\n  run: echo b\n  expect:\n    - {kind: exit, op: ==, value: \"0\"}\nwave: 1\n---\nx\n"},
		"on one line": {"---\nchecks: [{id: \"1\", class: ci, run: echo a, expect: [{kind: exit, op: ==, value: \"0\"}]}]\n---\nx\n", ""},
	} {
		if got, err := editCheck(c.in, now); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
	}
}
