package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/cli"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

var nextUpEnv = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "ASSAY_ALLOWED_REPOS=example-org/tracker:public"}

// nextUpRoot is the example of spec/milestone-v1.md with work left to do. An edit is {file below docs/streams, old, new}.
func nextUpRoot(t *testing.T, edits ...[3]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/milestone-support/13/tree")); err != nil {
		t.Fatal(err)
	}
	for _, e := range append([][3]string{
		{"build/README.md", "| S | done | 2026-07-12 | 2026-07-18 |", "| S | todo | — | — |"},
		{"build/brief-12-gated.md", `depends: ["build/14"]`, "depends: []"},
		{"build/README.md", "| M | in-progress | — | — |", "| M | done | 2026-07-02 | 2026-07-03 |"},
	}, edits...) {
		p := filepath.Join(root, "docs/streams", e[0])
		raw, err := os.ReadFile(p)
		if err != nil || strings.Count(string(raw), e[1]) != 1 {
			t.Fatalf("%s: %q is not there once: %v", e[0], e[1], err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), e[1], e[2], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "docs"},
		{"-c", "user.name=sample", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "sample"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = root, nextUpEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return root
}

// nextUpRows is what `statusgen --next-up --json` hands out.
func nextUpRows(t *testing.T, root string) (ids []string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &cli.Call{Version: "test", Ctx: t.Context(), In: strings.NewReader(""), Out: &out, Err: &errs, Env: nextUpEnv, Now: time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC)}
	code := c.Do([]string{"--next-up", "--json", "--root", root, "--repo", "example-org/tracker"})
	var view struct {
		Rows []struct{ Brief string }
	}
	if err := json.Unmarshal(out.Bytes(), &view); err != nil || code != cli.Yes {
		t.Fatalf("exit %d, %v: %s%s", code, err, &out, &errs)
	}
	for _, r := range view.Rows {
		ids = append(ids, r.Brief)
	}
	slices.Sort(ids)
	return ids
}

// queued is the same queue for a caller that read the acceptances.
func queued(t *testing.T, root string, accepted map[string]milestone.Acceptance) (ids []string) {
	t.Helper()
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Repo: "example-org/tracker", Now: time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC), Env: nextUpEnv})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range board.Build(tr, board.Options{Accepted: accepted}).Queue {
		ids = append(ids, string(d.ID))
	}
	slices.Sort(ids)
	return ids
}

// regression: #6114
func TestNextupMilestoneCoverage(t *testing.T) {
	yDone := [3]string{"stream-y/README.md", "| S | todo |", "| S | done |"}
	y := map[string]milestone.Acceptance{"assay:assay:stream-y:m-01@1": {State: "accepted"}}
	for name, c := range map[string]struct {
		edits    [][3]string
		command  []string // what the command hands out
		accepted []string // and the board, once stream-y's capability was accepted
	}{
		"its work is open":         {nil, []string{"build/11", "stream-y/01"}, []string{"build/11", "stream-y/01"}},
		"its work is done":         {[][3]string{yDone}, []string{"build/11"}, []string{"build/11", "build/12"}},
		"its work was withdrawn":   {[][3]string{{yDone[0], yDone[1], "| S | withdrawn |"}}, []string{"build/11"}, []string{"build/11"}},
		"its work is verified":     {[][3]string{{yDone[0], yDone[1], "| S | verified |"}}, []string{"build/11"}, []string{"build/11"}},
		"its stream is parked":     {[][3]string{{"stream-y/README.md", "status: active", "status: parked"}}, []string{"build/11"}, []string{"build/11"}},
		"its records are not read": {[][3]string{yDone, {"stream-y/README.md", "schemas: [milestone-v1]", "schemas: [brief-v4]"}}, []string{"build/11"}, []string{"build/11"}},
		"some of its work is in a repository that is not here": {[][3]string{yDone, {"stream-y/milestones/m-01-y-capability.md", `"assay:assay:stream-y:b-01"]`, `"assay:assay:stream-y:b-01", "assay:other:remote:b-07"]`}},
			[]string{"build/11"}, []string{"build/11"}},
		"the whole capability is in a repository that is not here": {[][3]string{yDone, {"build/brief-12-gated.md", `["stream-y:m-01@1"]`, `["other:stream-y:m-01@1"]`}}, []string{"build/11"}, []string{"build/11"}},
		"nobody waits for it": {[][3]string{{"build/brief-12-gated.md", "requires-milestones: [\"stream-y:m-01@1\"]\n", ""}},
			[]string{"build/11", "build/12", "stream-y/01"}, []string{"build/11", "build/12", "stream-y/01"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := nextUpRoot(t, c.edits...)
			if got := nextUpRows(t, root); !slices.Equal(got, c.command) {
				t.Errorf("the command hands out %q, want %q", got, c.command)
			}
			if got := queued(t, root, nil); !slices.Equal(got, c.command) {
				t.Errorf("without an acceptance the board hands out %q, want %q", got, c.command)
			}
			if got := queued(t, root, y); !slices.Equal(got, c.accepted) {
				t.Errorf("with the acceptance the board hands out %q, want %q", got, c.accepted)
			}
		})
	}
	for _, state := range []string{"outstanding", "revoked", "superseded"} {
		if got := queued(t, nextUpRoot(t, yDone), map[string]milestone.Acceptance{"assay:assay:stream-y:m-01@1": {State: state}}); !slices.Equal(got, []string{"build/11"}) {
			t.Errorf("%s: the board hands out %q", state, got)
		}
	}
}
