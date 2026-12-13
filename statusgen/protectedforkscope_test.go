package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unboundVerifierRoster installs the fixture roster minus its verifier= binding: the state a
// fork pull_request run is in, where ASSAY_TRUSTED_BOT_SLUGS carries no verifier entry.
func unboundVerifierRoster(t *testing.T) {
	t.Helper()
	const binding = ",verifier=assay-verifier-app:300000005"
	if !strings.Contains(fixtureRoster, binding) {
		t.Fatal("fixture roster no longer carries the verifier binding this test removes")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	roster := strings.Replace(fixtureRoster, binding, "", 1) + darFixtureExtra()
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	scanReloadConfig()
	t.Cleanup(scanReloadConfig)
	if p := evidenceActorPolicyFromRoster(); !p.VerifierUnbound {
		t.Fatalf("roster without verifier= must be the unbound state, got %+v", p)
	}
}

// pullRequestEvent writes a pull_request payload naming the head and base repositories and
// points the runner variables at it. An empty head omits the head repository.
func pullRequestEvent(t *testing.T, head, base string) {
	t.Helper()
	side := func(name string) any {
		if name == "" {
			return map[string]any{"repo": nil}
		}
		return map[string]any{"repo": map[string]any{"full_name": name}}
	}
	raw, err := json.Marshal(map[string]any{"pull_request": map[string]any{"number": 7, "head": side(head), "base": side(base)}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	t.Setenv("GITHUB_EVENT_PATH", path)
}

// regression: #8726
func TestForkScopeProvenance(t *testing.T) {
	const upstream, fork = "example-org/example-repo", "contributor/example-repo"
	cases := []struct {
		name    string
		setup   func(t *testing.T, f transitionFixture)
		head    string
		notice  bool
		problem bool
	}{
		// The pull request changes an unrelated file only.
		{"fork-untouched", untouchedDiff, fork, true, false},
		// The pull request adds the brief's Evidence (the brief file differs from the base).
		{"fork-brief-edit", briefFileDiff, fork, false, true},
		// The pull request edits only the brief's row in the stream's Briefs table.
		{"fork-row-edit", rowOnlyDiff, fork, false, true},
		// A same-repository pull request is given the binding; unbound is a real gap there.
		{"same-repo", untouchedDiff, upstream, false, true},
		// A payload that cannot name the head repository keeps today's behaviour.
		{"no-head-repo", untouchedDiff, "", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			c.setup(t, f)
			unboundVerifierRoster(t)
			pullRequestEvent(t, c.head, upstream)
			problems, notices := forkScopeLint(t, f.root)
			if got := hasUnbound(notices); got != c.notice {
				t.Errorf("unbound refusal as NOTICE = %v, want %v: %v", got, c.notice, notices)
			}
			if got := hasUnbound(problems); got != c.problem {
				t.Errorf("unbound refusal as PROBLEM = %v, want %v: %v", got, c.problem, problems)
			}
		})
	}
}

// regression: #8726
func TestForkScopeKeepsRealRefusal(t *testing.T) {
	// A readable roster that binds the verifier: an Evidence commit by another identity is
	// a real provenance refusal, and a fork run leaves it a PROBLEM.
	f := transitionFixtureAt(t)
	f.evidence(t, nil)
	vfGit(t, f.root, vfMailWorker, "commit", "-q", "--amend", "--no-edit", "--reset-author")
	untouchedDiff(t, f)
	pullRequestEvent(t, "contributor/example-repo", "example-org/example-repo")
	problems, notices := forkScopeLint(t, f.root)
	if len(problems) == 0 || hasUnbound(problems) {
		t.Fatalf("want the real provenance refusal as a PROBLEM, got problems=%v notices=%v", problems, notices)
	}
	for _, n := range notices {
		if strings.Contains(n, "fork pull request") {
			t.Fatalf("a bound-verifier refusal must not be downgraded: %v", notices)
		}
	}
}

func forkScopeLint(t *testing.T, root string) (problems, notices []string) {
	t.Helper()
	resetReadMemo()
	streams, _, err := loadStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	return scopedClosureProblems(root, streams)
}

func hasUnbound(lines []string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "vf/01: ") && strings.Contains(l, "no verifier role is bound") {
			return true
		}
	}
	return false
}

// untouchedDiff: the base is the closed brief; the pull request adds an unrelated file.
func untouchedDiff(t *testing.T, f transitionFixture) {
	t.Helper()
	vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", vfRev(t, f.root, "HEAD"))
	if err := os.WriteFile(filepath.Join(f.root, "notes.txt"), []byte("unrelated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, f.root, vfMailHuman)
}

// briefFileDiff: the base precedes the Evidence commit, so the brief file differs.
func briefFileDiff(t *testing.T, f transitionFixture) {
	t.Helper()
	vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", vfRev(t, f.root, "HEAD~1"))
}

// rowOnlyDiff: the base is the closed brief; the pull request edits only its Briefs-table row.
func rowOnlyDiff(t *testing.T, f transitionFixture) {
	t.Helper()
	vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", vfRev(t, f.root, "HEAD"))
	readme := filepath.Join(f.root, "docs", "streams", "vf", "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "| 01 | [t](./brief-01-flip.md) |", "| 01 | [t-renamed](./brief-01-flip.md) |", 1)
	if edited == string(raw) {
		t.Fatal("row edit did not apply")
	}
	if err := os.WriteFile(readme, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, f.root, vfMailHuman)
}
