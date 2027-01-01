package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The example of spec/milestone-v1.md: build m-03 is made of the briefs 11 and 12 and needs stream-y m-01 and
// stream-z m-02 for its own end. Of its briefs only 12 waits for stream-y m-01 before it starts.
const mixedTree = "testdata/milestone-support/13/tree"

// mixedRoot writes the example into dir/tracker. An edit is {file below docs/streams, old, new}.
func mixedRoot(t *testing.T, dir string, edits ...[3]string) string {
	t.Helper()
	root := filepath.Join(dir, "tracker")
	if err := os.CopyFS(root, os.DirFS(mixedTree)); err != nil {
		t.Fatal(err)
	}
	for _, e := range append([][3]string{
		{"build/README.md", "| done | 2026-07-12 | 2026-07-18 |", "| todo | — | — |"},
		{"build/brief-12-gated.md", `depends: ["build/14"]`, "depends: []"},
		{"stream-z/README.md", "status: parked", "status: active"},
		{"stream-z/README.md", "| done | 2026-07-02 | 2026-07-03 |", "| todo | — | — |"},
	}, edits...) {
		p := filepath.Join(root, "docs/streams", e[0])
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), e[1]) != 1 {
			t.Fatalf("%s: %q is not there once", e[0], e[1])
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), e[1], e[2], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// atStatus gives a brief of the example another status.
func atStatus(stream, num, title, from, to string) [3]string {
	file := strings.ToLower(strings.ReplaceAll(title, " ", "-"))
	row := "| " + num + " | [" + title + "](brief-" + num + "-" + file + ".md) | "
	rest := map[string]string{"11": "1 | S | ", "12": "2 | L | ", "01": "1 | S | "}[num]
	return [3]string{stream + "/README.md", row + rest + from + " |", row + rest + to + " |"}
}

func mixedLoad(t *testing.T, root string) *tree.Tree {
	t.Helper()
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Repo: "example-org/tracker", Now: time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC),
		Env: []string{"ASSAY_ALLOWED_REPOS=example-org/tracker:public,example-org/other:public"}})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// heldBy is what the board says of a brief, a line for each reason.
func heldBy(t *testing.T, tr *tree.Tree, id fact.ID) (out []string) {
	t.Helper()
	d := board.Build(tr, board.Options{}).Decision(id)
	if d == nil {
		t.Fatalf("%s is not on the board", id)
	}
	for _, r := range d.Reasons {
		out = append(out, string(r.Code)+" "+r.Ref+" "+r.State.String()+" "+r.Detail)
	}
	if d.Eligible() != (len(out) == 0) {
		t.Errorf("%s: eligible is %v with %q", id, d.Eligible(), out)
	}
	return out
}

func wantHeld(t *testing.T, tr *tree.Tree, id fact.ID, want ...string) {
	t.Helper()
	if got := heldBy(t, tr, id); !slices.Equal(got, want) {
		t.Errorf("%s: %q, want %q", id, got, want)
	}
}

func wantState(t *testing.T, tr *tree.Tree, ref, want string) {
	t.Helper()
	is, why := milestone.NewWaits(tr).State(ref)
	if got := is.String() + " " + why; got != want {
		t.Errorf("%s: %q, want %q", ref, got, want)
	}
}

// milestoneLint is what the lint has against the milestones of a tree, a line for each finding.
func milestoneLint(tr *tree.Tree) (out []string) {
	for _, f := range tree.Run(tr, rules.Table) {
		if strings.Contains(f.Msg, "milestone") {
			at := string(f.Brief)
			if at == "" {
				at = f.Path
			}
			out = append(out, at+": "+f.Msg)
		}
	}
	return out
}

func hasLine(lines []string, parts ...string) bool {
	return slices.ContainsFunc(lines, func(l string) bool {
		return !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(l, p) })
	})
}

// regression: milestone-support/05
func TestMilestoneMixedGraph(t *testing.T) {
	const needsY = "milestone stream-y:m-01@1 "
	yDone, zDone := atStatus("stream-y", "01", "Y work", "todo", "done"), atStatus("stream-z", "01", "Z work", "todo", "done")
	mine := [][3]string{atStatus("build", "11", "Independent", "todo", "done"), atStatus("build", "12", "Gated", "todo", "done")}

	t.Run("11 starts, 12 waits for Y, nobody waits for Z", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir()))
		if got := milestoneLint(tr); len(got) > 0 {
			t.Errorf("the lint refuses the example: %q", got)
		}
		wantHeld(t, tr, "build/11")
		wantHeld(t, tr, "build/12", needsY+"fail stream-y/01 is todo")
		wantHeld(t, tr, "stream-y/01")
		wantHeld(t, tr, "stream-z/01")
	})
	t.Run("the wait comes from the brief and from nothing else", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), [3]string{"build/brief-12-gated.md", "requires-milestones: [\"stream-y:m-01@1\"]\n", ""}))
		wantHeld(t, tr, "build/12")
	})
	t.Run("Y's work is done, and nobody can say that it was accepted", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), yDone))
		wantHeld(t, tr, "build/12", needsY+"unknown whether stream-y:m-01@1 was accepted could not be checked")
	})
	t.Run("verified is not done", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), atStatus("stream-y", "01", "Y work", "todo", "verified")))
		wantHeld(t, tr, "build/12", needsY+"fail stream-y/01 is verified")
	})
	t.Run("m-03 itself needs its own briefs, Y and Z", func(t *testing.T) {
		const m3 = "build:m-03@1"
		for _, c := range []struct {
			edits [][3]string
			want  string
		}{
			{nil, "fail build/11 is todo"},
			{mine[:1], "fail build/12 is todo"},
			{mine, "fail stream-y/01 is todo"},
			{append(slices.Clone(mine), yDone), "fail stream-z/01 is todo"},
			{append(slices.Clone(mine), zDone), "fail stream-y/01 is todo"},
		} {
			wantState(t, mixedLoad(t, mixedRoot(t, t.TempDir(), c.edits...)), m3, c.want)
		}
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), append(slices.Clone(mine), yDone, zDone)...))
		if is, why := milestone.NewWaits(tr).State(m3); is != fact.Unknown {
			t.Errorf("all work is done and no acceptance was read: %s %q", is, why)
		}
	})
	t.Run("records that the stream does not ask for are unknown, not absent work", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), [3]string{"stream-y/README.md", "schemas: [milestone-v1]", "schemas: [brief-v4]"}))
		if got := heldBy(t, tr, "build/12"); len(got) != 1 || !strings.HasPrefix(got[0], needsY+"unknown there is no record of stream-y:m-01@1") {
			t.Errorf("%q", got)
		}
		wantHeld(t, tr, "build/11")
	})
}

// regression: milestone-support/05
func TestMilestoneGraphUnknowns(t *testing.T) {
	asks := func(ref string) [3]string {
		return [3]string{"build/brief-12-gated.md", `requires-milestones: ["stream-y:m-01@1"]`, `requires-milestones: [` + ref + `]`}
	}
	t.Run("a brief that waits for its own milestone", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), asks(`"build:m-03@1"`)))
		wantHeld(t, tr, "build/12", "milestone build:m-03@1 fail build:m-03@1 waits for itself")
		got := milestoneLint(tr)
		if !hasLine(got, "build/12: ", "build:m-03@1 can't be reached", "waits for itself") || !hasLine(got, "build/README.md: ", "milestone build:m-03@1 waits for itself") {
			t.Errorf("the lint lets it pass: %q", got)
		}
	})
	t.Run("a circle through another repository", func(t *testing.T) {
		dir := t.TempDir()
		// 12 waits for m-01 of the other repository, which needs m-03 here, which is made of 12.
		root := mixedRoot(t, dir, asks(`"other:stream-y:m-01@1"`))
		next := mixedRoot(t, t.TempDir(), [3]string{"stream-y/milestones/m-01-y-capability.md", "requires-milestones: []", `requires-milestones: ["assay:assay:build:m-03@1"]`})
		for _, p := range []string{"graph-repos.yaml", "stream-y/README.md", "stream-y/brief-01-y-work.md", "stream-y/milestones/m-01-y-capability.md"} {
			raw, err := os.ReadFile(filepath.Join(next, "docs/streams", p))
			if err != nil {
				t.Fatal(err)
			}
			text := strings.NewReplacer("self: assay", "self: other", "assay:assay:stream-y", "assay:other:stream-y", "repo: example-org/tracker\nstatus", "repo: example-org/other\nstatus").Replace(string(raw))
			to := filepath.Join(dir, "other/docs/streams", p)
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(to, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		tr := mixedLoad(t, root)
		wantHeld(t, tr, "build/12", "milestone other:stream-y:m-01@1 fail other:stream-y:m-01@1 waits for itself")
		if got := milestoneLint(tr); !hasLine(got, "build/12: ", "other:stream-y:m-01@1 can't be reached", "waits for itself") || !hasLine(got, "build/README.md: ", "milestone build:m-03@1 waits for itself") {
			t.Errorf("the lint lets it pass: %q", got)
		}
	})
	t.Run("two names of one thing", func(t *testing.T) {
		// the short and the long name of Y and of brief 12 mean the same
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), asks(`"stream-y:m-01@1", "assay:assay:stream-y:m-01@1"`)))
		if got := milestoneLint(tr); !hasLine(got, "build/12: ", "stream-y:m-01@1 and assay:assay:stream-y:m-01@1 are one milestone") {
			t.Errorf("the lint takes them for two: %q", got)
		}
		tr = mixedLoad(t, mixedRoot(t, t.TempDir(), asks(`"assay:assay:build:m-03@1"`),
			[3]string{"build/milestones/m-03-build-less-brittle.md", `contributes: ["assay:assay:build:b-11", "assay:assay:build:b-12@2"]`, `contributes: ["build:b-11", "build:b-12@2"]`}))
		wantHeld(t, tr, "build/12", "milestone assay:assay:build:m-03@1 fail build:m-03@1 waits for itself")
	})
	t.Run("a brief that two milestones share counts once", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), [3]string{"stream-z/milestones/m-02-z-capability.md", `contributes: ["assay:assay:stream-z:b-01"]`, `contributes: ["assay:assay:stream-z:b-01", "build:b-11"]`}))
		tr.Git = &tree.Git{Head: strings.Repeat("a", 40)}
		r, err := milestone.Report(context.Background(), tr, milestone.Request{Milestone: "build:m-03@1", Zone: "UTC", AsOf: tr.Now, Reads: milestone.Reads})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, h := range r.Milestone.Holds {
			if h.Kind == "work" && h.Ref == "assay:assay:build:b-11" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("11 is counted %d times: %+v", n, r.Milestone.Holds)
		}
	})
	t.Run("a pinned version that is gone", func(t *testing.T) {
		const why = "version 2 of build/12 is asked for, and it has version 3"
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), [3]string{"build/brief-12-gated.md", "\nversion: 2\n", "\nversion: 3\n"},
			atStatus("build", "11", "Independent", "todo", "done"), atStatus("build", "12", "Gated", "todo", "done"),
			atStatus("stream-y", "01", "Y work", "todo", "done"), atStatus("stream-z", "01", "Z work", "todo", "done")))
		if is, got := milestone.NewWaits(tr).State("build:m-03@1"); is != fact.Unknown {
			t.Errorf("%s %q", is, got)
		}
		if is, got := milestone.NewWaits(tr).Look("build:m-03@1"); is != fact.Unknown || got != why {
			t.Errorf("%s %q, want %q", is, got, why)
		}
		tr = mixedLoad(t, mixedRoot(t, t.TempDir(), asks(`"stream-y:m-01@2"`)))
		if got := heldBy(t, tr, "build/12"); len(got) != 1 || !strings.HasPrefix(got[0], "milestone stream-y:m-01@2 unknown there is no record of stream-y:m-01@2") {
			t.Errorf("another version took its place: %q", got)
		}
	})
	t.Run("work in a repository that is not here, and work that was given up", func(t *testing.T) {
		tr := mixedLoad(t, mixedRoot(t, t.TempDir(), atStatus("stream-y", "01", "Y work", "todo", "done"),
			[3]string{"stream-y/milestones/m-01-y-capability.md", `contributes: ["assay:assay:stream-y:b-01"]`, `contributes: ["assay:assay:stream-y:b-01", "assay:other:remote:b-07"]`}))
		wantHeld(t, tr, "build/12", "milestone stream-y:m-01@1 unknown alias other could not be followed: no checkout of it could be read next to this one")
		tr = mixedLoad(t, mixedRoot(t, t.TempDir(), atStatus("stream-y", "01", "Y work", "todo", "withdrawn")))
		wantHeld(t, tr, "build/12", "milestone stream-y:m-01@1 fail stream-y/01 is withdrawn")
	})
}
