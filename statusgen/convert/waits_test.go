package convert_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
)

// The list says of a check what a builder has to do first. The check stays as it was, its pass is no
// answer any more, and the brief stays where it is.
func TestAListLetsAnOldCheckWait(t *testing.T) {
	const src = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"
	const mend = "the file moved: name the new one"
	for _, state := range []string{"implemented", "verified", "done", "withdrawn"} {
		for name, c := range map[string]struct {
			waits, src string
			took, left int
		}{
			"nothing listed": {},
			"it waits":       {mend + "\n", src, 1, 0},
			"no word":        {" ", src, 0, 1},
			"another row":    {mend, "| 1 | `true` | exit 0 | check:ci |", 0, 1},
		} {
			root := demo(t, "\n")
			run(t, root, "sed", "-i", "s/| verified |/| "+state+" |/", "docs/streams/demo/README.md")
			var list []convert.Rewrite
			if c.src != "" {
				list = []convert.Rewrite{{Brief: "demo/01", ID: "1", Src: c.src, Do: "waits", Waits: c.waits, Why: "its file is gone"}}
			}
			if state == "withdrawn" {
				c.took, c.left = 0, 0
			}
			before, err := convert.Run(context.Background(), root, convert.Options{Dry: true})
			if err != nil {
				t.Fatal(err)
			}
			rep, err := convert.Run(context.Background(), root, convert.Options{Checks: list})
			if err != nil {
				t.Fatal(err)
			}
			b := load(t, root).ByID["demo/01"]
			is, plain := b.Checks[0], b.Checks[0]
			if plain.Waits = ""; string(b.State.Status) != state || len(rep.Waiting) != c.took || len(rep.Left) != c.left || len(before.Waiting) != 0 {
				t.Errorf("%s, %s: it is %s, waiting %v, left %v", state, name, b.State.Status, rep.Waiting, rep.Left)
			}
			if waits := is.Waits == mend; waits != (c.took == 1) || (b.State.Result["1"].Result == fact.Pass) == waits || waits != (is.Hash() != plain.Hash()) || is.Run != "grep -c 'x: | y' a/b.go" {
				t.Errorf("%s, %s: %+v answered %v", state, name, is, b.State.Result["1"])
			}
			said := 0
			for _, e := range b.Events {
				if x := e.Change; x != nil && x.Check == "1" && x.Old == plain.Hash() && x.New == is.Hash() && strings.Contains(x.Why, "its file is gone") {
					said++
				}
			}
			if said != c.took {
				t.Errorf("%s, %s: %d events say it", state, name, said)
			}
			if c.took == 1 && !strings.Contains(rep.String(), "- waits: demo/01 check 1: "+mend) {
				t.Errorf("the report does not name it:\n%s", rep)
			}
		}
	}
}

func TestTheListsOwnWordForWaiting(t *testing.T) {
	file := filepath.Join(t.TempDir(), "list.json")
	if err := os.WriteFile(file, []byte(`[{"brief": "demo/01", "id": "1", "src": "x", "do": "waits", "waits": "a mend", "why": "w"}, {"brief": "demo/01", "id": "2", "waits_for_owner": true}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if list, err := convert.ReadChecks(file); err != nil || list[0].Waits != "a mend" || list[0].Asks || !list[1].Asks || list[1].Waits != "" {
		t.Errorf("%+v %v", list, err)
	}
}

// A check that waits is the old one, so nothing is lost of what it asks.
func TestNoPlantedFaultIsLostByWaiting(t *testing.T) {
	const row = "| 1 | `make x` | exit 0; the planted fault is caught | check:ci |"
	for do, want := range map[string]int{"waits": 0, "command": 1} {
		root := demo(t, "\n")
		text := "---\nschema: brief-v2\nbrief: demo/02\ngate: model\n---\n# B\n\n## Verify\n\n| # | Command | Expect | Class |\n|---|---|---|---|\n" + row + "\n"
		if err := os.WriteFile(filepath.Join(root, "docs/streams/demo/brief-02-b.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		e := convert.Rewrite{Brief: "demo/02", ID: "1", Do: do, Src: row, Why: "w"}
		if e.Waits = "a mend"; do == "command" {
			e.Waits, e.Class, e.Run, e.Expect = "", "ci", "make y", []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
		}
		if rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Checks: []convert.Rewrite{e}}); err != nil || len(rep.Unplanted) != want {
			t.Errorf("%s: %v %v", do, err, rep.Unplanted)
		}
	}
}

// What an earlier list wanted to withdraw may wait instead.
func TestToWaitTakesTheWithdrawalsPlace(t *testing.T) {
	const src = "| 1 | `grep -c 'x: \\| y' a/b.go` | exit 0; output is `3` or more | check:ci |"
	dir, root := t.TempDir(), demo(t, "\n")
	run(t, root, "sed", "-i", "s/| verified |/| done |/", "docs/streams/demo/README.md")
	var list []convert.Rewrite
	for n, x := range []string{`"do": "withdraw", "decision": 8, "why": "gone"`, `"do": "waits", "waits": "a mend", "why": "w", "repair": "It may stay.", "instead_of": "first"`} {
		file, read := filepath.Join(dir, []string{"first.json", "second.json"}[n]), filepath.Join(dir, "read.json")
		if err := os.WriteFile(file, []byte(`[{"brief": "demo/01", "id": "1", "src": `+strconv.Quote(src)+`, `+x+`}]`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(read, []byte(`[{"brief": "demo/01", "id": "1", "verdict": "ok"}]`), 0o644); err != nil {
			t.Fatal(err)
		}
		more, err := convert.ReadChecks(file + "=" + read)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, more...)
	}
	for n, waits := range map[int]string{1: "", 2: "a mend"} {
		rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true, Checks: list[:n]})
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Dropped) != 2-n || len(rep.Waiting) != n-1 || len(rep.Left) != 0 {
			t.Errorf("%q: withdrawn %v, waiting %v, left %v", waits, rep.Dropped, rep.Waiting, rep.Left)
		}
	}
}
