package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRuleTagFor(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{"PROBLEM: /path/brief.md: Verify row 7 [gnu-only] uses process substitution", "gnu-only"},
		{"NOTICE: some check [budget]: over words", "budget"},
		{"PROBLEM: no bracket tag here at all", "unattributed:no-bracket-tag-here-at-all"},
	}
	for _, c := range cases {
		if got := ruleTagFor(c.line); got != c.want {
			t.Errorf("ruleTagFor(%q) = %q, want %q", c.line, got, c.want)
		}
	}
}

// regression: #9510
func TestLintAuditTalliesPerRuleAndFlagsCold(t *testing.T) {
	var runnerDirs []string
	cfg := lintAuditConfig{
		root: "/fixture",
		logSampler: func(root string) ([]auditSample, error) {
			return []auditSample{
				{sha: "a1", date: "2026-07-25"},
				{sha: "a2", date: "2026-07-26"},
				{sha: "a3", date: "2026-07-27"},
			}, nil
		},
		worktreeFn: func(root, sha string) (string, func(), error) {
			return "tree-" + sha, func() {}, nil
		},
		lintRunner: func(treeDir, executable string) ([]string, error) {
			runnerDirs = append(runnerDirs, treeDir)
			switch treeDir {
			case "/fixture": // HEAD seed run: registers a rule that never fires in history
				return []string{"PROBLEM: x [cold-rule]: never fires"}, nil
			case "tree-a1":
				return []string{
					"PROBLEM: /x/brief.md: [link-refs]: broken",
					"NOTICE: [budget]: over words",
				}, nil
			case "tree-a2":
				return []string{"PROBLEM: [budget]: over words again"}, nil
			default:
				return nil, errors.New("the lint did not complete")
			}
		},
		testGrepper: func(pkgDir, rule string) bool { return rule == "link-refs" },
	}

	out := lintAuditReport(cfg)

	// Every sample tree plus the HEAD seed must have been linted.
	if len(runnerDirs) != 4 {
		t.Fatalf("expected 4 lint runs (3 samples + HEAD seed), got %d: %v", len(runnerDirs), runnerDirs)
	}

	for _, want := range []string{
		"# sample 2026-07-27 (a3): could-not-check lint: the lint did not complete",
		"rule | 30-day firings | gates-a-test?",
		"budget | 2",
		"link-refs | 1",
		"cold-rule | 0",
		"COLD — retirement candidate",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q\nreport:\n%s", want, out)
		}
	}

	// Ascending order by firings: cold-rule(0) before link-refs(1) before budget(2).
	ci := strings.Index(out, "cold-rule")
	li := strings.Index(out, "link-refs")
	bi := strings.Index(out, "budget")
	if !(ci < li && li < bi) {
		t.Errorf("rows not sorted ascending by firings: cold-rule@%d link-refs@%d budget@%d\n%s", ci, li, bi, out)
	}

	// link-refs gates a test and must NOT be flagged COLD; budget fired and must not be.
	coldRow := out[strings.Index(out, "cold-rule"):]
	if strings.Count(coldRow, "COLD — retirement candidate") < 1 {
		t.Errorf("cold-rule row not flagged COLD:\n%s", out)
	}
	linkRow := out[strings.Index(out, "link-refs"):strings.Index(out, "budget")]
	if strings.Contains(linkRow, "COLD — retirement candidate") {
		t.Errorf("link-refs gates a test but is flagged COLD:\n%s", out)
	}
}

func TestLintAuditEmptyWindowReportsNoSamples(t *testing.T) {
	cfg := lintAuditConfig{
		root: "/fixture",
		logSampler: func(root string) ([]auditSample, error) {
			return nil, nil
		},
		worktreeFn: func(root, sha string) (string, func(), error) { return "", func() {}, nil },
		lintRunner: func(treeDir, executable string) ([]string, error) {
			return []string{"PROBLEM: [some-rule]: present today"}, nil
		},
		testGrepper: func(pkgDir, rule string) bool { return false },
	}
	out := lintAuditReport(cfg)
	if !strings.Contains(out, "no sampled commits") {
		t.Errorf("empty window should report no sampled commits:\n%s", out)
	}
}

// A sampled commit's worktree is unregistered when the sample is done.
//
// regression: #9510
func TestAuditSampleWorktreeRemoved(t *testing.T) {
	repo := t.TempDir()
	dhWrite(t, repo, map[string]string{"a.txt": "x\n"})
	gitRun(t, repo, "init", "-q")
	standingCommit(t, repo, "one")
	list := func() int {
		t.Helper()
		out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(out), "worktree ")
	}
	dir, cleanup, err := productionWorktree(repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if n := list(); n != 2 {
		t.Fatalf("%d worktrees during the sample, want 2", n)
	}
	cleanup()
	if n := list(); n != 1 {
		t.Errorf("%d worktrees registered after the sample, want only the main checkout", n)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("sample directory still present: %v", err)
	}
}
