package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureVerifierBinding is the fixture roster's verifier= entry, which these tests remove or
// rebind.
const fixtureVerifierBinding = ",verifier=assay-verifier-app:300000005"

// rosterWithVerifier installs the fixture roster with its verifier= binding replaced by entry
// (an empty entry removes it).
func rosterWithVerifier(t *testing.T, entry string) {
	t.Helper()
	if !strings.Contains(fixtureRoster, fixtureVerifierBinding) {
		t.Fatal("fixture roster no longer carries the verifier binding this test replaces")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	roster := strings.Replace(fixtureRoster, fixtureVerifierBinding, entry, 1) + darFixtureExtra()
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	scanReloadConfig()
	t.Cleanup(scanReloadConfig)
}

// unboundVerifierRoster installs the fixture roster minus its verifier= binding: the state a
// fork pull_request run is in, where ASSAY_TRUSTED_BOT_SLUGS carries no verifier entry.
func unboundVerifierRoster(t *testing.T) {
	t.Helper()
	rosterWithVerifier(t, "")
	if p := evidenceActorPolicyFromRoster(); !p.VerifierUnbound {
		t.Fatalf("roster without verifier= must be the unbound state, got %+v", p)
	}
}

// unknownForgeRoster binds the verifier on a forge this build does not recognise: a
// could-not-check whose reason is NOT the unbound one.
func unknownForgeRoster(t *testing.T) {
	t.Helper()
	rosterWithVerifier(t, ",verifier=bitbucket:assay-verifier-app:300000005")
	if p := evidenceActorPolicyFromRoster(); p.VerifierUnbound || !strings.Contains(p.Unavailable, "does not understand") {
		t.Fatalf("unknown-forge roster must be a non-unbound could-not-check, got %+v", p)
	}
}

// pullRequestEvent writes a pull_request payload naming the head and base repositories and
// points the runner variables at it. An empty head omits the head repository.
func pullRequestEvent(t *testing.T, head, base string) {
	t.Helper()
	runnerEvent(t, "pull_request", head, base)
}

// runnerEvent is pullRequestEvent under any event name: the payload always carries a
// pull_request object, so only the event name can keep a non-pull_request run strict.
func runnerEvent(t *testing.T, event, head, base string) {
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
	t.Setenv("GITHUB_EVENT_NAME", event)
	t.Setenv("GITHUB_EVENT_PATH", path)
}

const (
	forkUpstream = "example-org/example-repo"
	forkHead     = "contributor/example-repo"
)

// regression: #8726
func TestForkScopeProvenance(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, f transitionFixture)
		head    string
		notice  bool
		problem bool
	}{
		// The pull request changes an unrelated file only.
		{"fork-untouched", untouchedDiff, forkHead, true, false},
		// The pull request adds the brief's Evidence (the brief file differs from the base).
		{"fork-brief-edit", briefFileDiff, forkHead, false, true},
		// The pull request edits only the brief's row in the stream's Briefs table.
		{"fork-row-edit", rowOnlyDiff, forkHead, false, true},
		// The pull request deletes a second file of the brief's number, which changes the
		// file the brief is read from while leaving that file's bytes as they were.
		{"fork-dup-deleted", dupDeletedDiff, forkHead, false, true},
		// A same-repository pull request is given the binding; unbound is a real gap there.
		{"same-repo", untouchedDiff, forkUpstream, false, true},
		// A payload that cannot name the head repository keeps today's behaviour.
		{"no-head-repo", untouchedDiff, "", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			c.setup(t, f)
			unboundVerifierRoster(t)
			pullRequestEvent(t, c.head, forkUpstream)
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
func TestForkScopeNarrowKey(t *testing.T) {
	// Both cases are fork pull_request runs on an UNTOUCHED brief, the only place the
	// downgrade applies. Each must stay a PROBLEM: the first because its refusal is not the
	// unbound one (the refusal-suffix key), the second because its could-not-check reason is
	// not the unbound one (the VerifierUnbound key).
	cases := []struct {
		name     string
		roster   func(t *testing.T)
		evidence func(f transitionFixture) func(string) string
		want     string
	}{
		// Verifier unbound, and the Evidence carries a second Verification-Table marker.
		{"unbound-other-refusal", unboundVerifierRoster,
			func(f transitionFixture) func(string) string {
				return func(ev string) string { return f.descriptor + "\n" + ev }
			}, "Verification-Table"},
		// Verifier bound on a forge this build does not recognise.
		{"unknown-forge", unknownForgeRoster, nil, "does not understand"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := transitionFixtureAt(t)
			var mutate func(string) string
			if c.evidence != nil {
				mutate = c.evidence(f)
			}
			f.evidence(t, mutate)
			untouchedDiff(t, f)
			c.roster(t)
			pullRequestEvent(t, forkHead, forkUpstream)
			problems, notices := forkScopeLint(t, f.root)
			if !hasBriefLine(problems, c.want) {
				t.Errorf("want a vf/01 PROBLEM naming %q, got problems=%v notices=%v", c.want, problems, notices)
			}
			if hasUnbound(problems) {
				t.Errorf("the refusal must not be the unbound one in this case: %v", problems)
			}
			for _, n := range notices {
				if strings.Contains(n, "fork pull request") {
					t.Errorf("nothing may be downgraded or scoped here: %v", notices)
				}
			}
		})
	}
}

// regression: #8726
func TestForkScopeEventGate(t *testing.T) {
	// A fork-shaped payload under a non-pull_request event keeps every refusal a PROBLEM.
	for _, event := range []string{"pull_request_target", "push"} {
		t.Run(event, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			untouchedDiff(t, f)
			unboundVerifierRoster(t)
			runnerEvent(t, event, forkHead, forkUpstream)
			problems, notices := forkScopeLint(t, f.root)
			if !hasUnbound(problems) || hasUnbound(notices) {
				t.Fatalf("%s must leave the unbound refusal a PROBLEM: problems=%v notices=%v", event, problems, notices)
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
	pullRequestEvent(t, forkHead, forkUpstream)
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
	return hasBriefLine(lines, "no verifier role is bound")
}

func hasBriefLine(lines []string, want string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "vf/01: ") && strings.Contains(l, want) {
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

// dupDeletedDiff: the base carries a second brief-01 file that sorts ahead of the brief; the
// pull request deletes it and nothing else, so the surviving file is byte-identical to the base.
func dupDeletedDiff(t *testing.T, f transitionFixture) {
	t.Helper()
	dup := filepath.Join(f.root, "docs", "streams", "vf", "brief-01-aaa.md")
	if err := os.WriteFile(dup, []byte("# dup\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, f.root, vfMailHuman)
	vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", vfRev(t, f.root, "HEAD"))
	if err := os.Remove(dup); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, f.root, vfMailHuman)
}
