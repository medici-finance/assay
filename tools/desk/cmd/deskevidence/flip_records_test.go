package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	flRecords = "docs/streams/vf/records/01/"
	flOld     = flRecords + "20260101T000000Z-state-aaaaaaaa.json"
	flNew     = flRecords + "20260813T000000Z-state-bbbbbbbb.json"
)

func TestFlipOfRecords(t *testing.T) {
	write := func(root, rel, text string) {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name   string
		before string   // a change that is there before the flip
		writes []string // what statusgen writes
		lint   []string // the problems after the flip
		args   []string
		want   int
		lands  bool
		stays  bool // a change that the flip did not make as it should, and does not take back
	}{
		{name: "one new state record", writes: []string{flNew}, lands: true},
		{name: "dry run", writes: []string{flNew}, args: []string{"--dry-run"}},
		{name: "an edited record", writes: []string{flOld}, want: deskkit.ExitUnverifiable, stays: true},
		{name: "a second file", writes: []string{flNew, flReadme}, want: deskkit.ExitUnverifiable, stays: true},
		{name: "another kind of record", writes: []string{flRecords + "20260813T000000Z-approval-bbbbbbbb.json"}, want: deskkit.ExitRefused},
		{name: "another brief", writes: []string{"docs/streams/vf/records/02/20260813T000000Z-state-bbbbbbbb.json"}, want: deskkit.ExitUnverifiable, stays: true},
		{name: "a dirty board", before: flRecords + "20260812T000000Z-run-cccccccc.json", writes: []string{flNew}, want: deskkit.ExitRefused},
		{name: "a new problem", writes: []string{flNew}, lint: []string{"PROBLEM: [vf/01] new"}, want: deskkit.ExitRefused},
	} {
		t.Run(c.name, func(t *testing.T) {
			flSetup(t)
			root := flRoot(t)
			write(root, flOld, "{}")
			flGit(t, root, "add", ".")
			flGit(t, root, "commit", "-q", "-m", "records")
			flGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
			if c.before != "" {
				write(root, c.before, "{}")
			}
			wrote := false
			verifyFlipFn = func(_, _, _, _ string, dry bool, options childOptions) (string, string, error) {
				if !slices.Contains(options.args(), "--forge") {
					t.Error("statusgen is not told to ask the forge")
				}
				if !dry {
					wrote = true
					for _, f := range c.writes {
						write(root, f, "{\"new\":1}")
					}
				}
				return flReadme, flStamp, nil
			}
			statusgenLintFn = func(string, childOptions) ([]string, error) {
				if wrote {
					return c.lint, nil
				}
				return nil, nil
			}
			if code := flRun(root, c.args...); code != c.want {
				t.Fatalf("exit %d, want %d", code, c.want)
			}
			if said := stderr.(*bytes.Buffer).String(); strings.Contains(said, "this has stayed changed") != c.stays ||
				c.stays && !strings.Contains(said, "is not exactly one new state record") {
				t.Errorf("said %q", said)
			}
			files := flGit(t, root, "diff", "--name-only", "refs/remotes/origin/main..HEAD")
			if want := map[bool]string{true: flNew}[c.lands]; files != want {
				t.Fatalf("committed %q, want %q", files, want)
			}
			if _, err := os.Stat(filepath.Join(root, flNew)); (err == nil) != c.lands {
				t.Errorf("the new record is there: %v", err == nil)
			}
		})
	}
}
