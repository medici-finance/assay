package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func TestOutcomeRecordHidesReferences(t *testing.T) {
	record := func(repo string) string {
		return jrec(t, map[string]any{
			"blocker_ref": repo + "#9",
			"later_field": []any{"see https://github.com/" + repo + "/issues/9"},
			"attempts": []any{map[string]any{"attempt": 1, "disposition": "discarded", "reason": "env-fault", "cause_ref": repo + "#9",
				"started": "2026-10-06T14:00:00Z", "finished": "2026-10-06T14:10:00Z", "rows_run": 1}},
		})
	}
	for _, c := range []struct {
		register, repo string
		hidden         bool
	}{
		{"public", "private", true},
		{"public", "internal", true},
		{"public", "odd", true},
		{"public", "public", false},
		{"internal", "private", true},
		{"private", "private", false},
	} {
		t.Run(c.register+" register, "+c.repo+" repository", func(t *testing.T) {
			f, _ := joinFake(t)
			f.visibility, f.visibilityByRepo = c.register, map[string]string{jHiddenA: c.repo}
			if code, msg := jland(t, record(jHiddenA)); code != deskkit.ExitOK {
				t.Fatalf("exit %d: %s", code, msg)
			}
			want := 3
			if c.hidden {
				want = 0
			}
			b := landed(t, f)
			if got := strings.Count(b, jHiddenA); got != want || strings.Contains(b, `"blocker_ref":"withheld"`) != c.hidden {
				t.Errorf("named %d times, want %d: %s", got, want, b)
			}
		})
	}
}

func TestRunRecordHidesReferences(t *testing.T) {
	c := runCase{change: func(e *fact.Event) {
		e.Run.Verdict = fact.Unknown
		e.Run.Blocker = &fact.Blocker{Kind: "environment", Ref: "waits for " + jHiddenA + "#9"}
		e.Run.Checks[0].Repos = []fact.Beside{{Repo: jHiddenA, Commit: strings.Repeat("c", 40)}}
	}}
	for visibility, hidden := range map[string]bool{"private": true, "public": false} {
		t.Run(visibility, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.visibility, f.visibilityByRepo = "public", map[string]string{jHiddenA: visibility}
			args, target, raw := c.landing(t, f)
			if got := run(args); got != deskkit.ExitOK {
				t.Fatalf("exit %d: %s", got, errBuf)
			}
			w := f.writes[0]
			if !hidden {
				if w.File != target || string(w.Content) != raw {
					t.Errorf("landed %s, want the same bytes at %s: %s", w.File, target, w.Content)
				}
				return
			}
			e, err := fact.DecodeEvent(w.Content)
			if err != nil || strings.Contains(string(w.Content), jHiddenA) || w.File == target || !strings.HasSuffix(w.File, "/"+e.FileName()) {
				t.Errorf("landed %s (%v): %s", w.File, err, w.Content)
			}
		})
	}
}
