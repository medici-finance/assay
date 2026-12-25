package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
	"github.com/medici-finance/assay/tools/desk/internal/regression"
)

// associationGit runs fixture Git with every inherited GIT_* variable removed, so a
// caller's GIT_DIR, GIT_WORK_TREE or GIT_INDEX_FILE cannot redirect fixture writes.
// TestAssociationFixtureIsolation pins it.
func associationGit(t testing.TB, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = regression.FixtureEnv("GIT_TEMPLATE_DIR="+gitquiet.TemplateDir(t), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func associationRepo(t testing.TB, repo string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	associationGit(t, root, "init")
	associationGit(t, root, "config", "user.name", "fixture")
	associationGit(t, root, "config", "user.email", "fixture@example.invalid")
	associationGit(t, root, "remote", "add", "origin", "https://github.com/"+repo+".git")
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		associationGit(t, root, "add", name)
	}
	associationGit(t, root, "commit", "-m", "fixture")
	associationGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	associationGit(t, root, "checkout", "--detach")
	return root
}
func associationFixture(t *testing.T) (loopengine.Item, string, string) {
	t.Helper()
	for _, line := range strings.Split(fixtureRoster, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			t.Setenv(k, v)
		}
	}
	deskkit.SetToolClass(deskkit.ClassCI)
	t.Cleanup(func() { deskkit.SetToolClass(deskkit.ClassWrite) })
	source := associationRepo(t, "example-org/agents", map[string]string{"source.txt": "source\n"})
	const brief = "docs/streams/sample/brief-01.md"
	tracking := associationRepo(t, "example-org/tracker", map[string]string{
		brief:                           "---\ndeliverable_repo: source\n---\n# Local tracking context\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | `cat source.txt` | source |\n\n## Evidence\n\nold-evidence-canary\n",
		"docs/streams/graph-repos.yaml": "schema: graph-repos-v1\nrepos:\n  source:\n    repo: example-org/agents\n",
	})
	t.Setenv(deskkit.RootsEnv, "example-org/agents="+source+",example-org/tracker="+tracking)
	it := loopengine.Item{ID: "sample/01", BriefPath: brief, TargetSHA: associationGit(t, tracking, "rev-parse", "HEAD"), Payload: map[string]string{"repo": "example-org/tracker", "root": tracking}}
	got, err := associateVerifierItem(it, tracking)
	if err != nil {
		t.Fatal(err)
	}
	got.Payload[recordsKey] = "yes"
	return got, source, tracking
}

// A hook may export GIT_DIR and related variables while running this suite.
// Association fixture setup (init, config, remote, staging, commit, ref update,
// detach) must write only its own temporary repository. This covers the fixture
// helper only; production association code is exercised by the suites that call it.
// regression: #3750
func TestAssociationFixtureIsolation(t *testing.T) {
	victim := regression.HostileGitDir(t)
	before := regression.SnapshotTree(t, victim)
	// Checked at cleanup too, so a setup step that fails after writing to the
	// caller repository still reports what it changed.
	t.Cleanup(func() {
		if changes := before.Changes(regression.SnapshotTree(t, victim)); changes != "" {
			t.Errorf("association fixture modified caller repository:\n%s", changes)
		}
	})
	fixture := associationRepo(t, "example-org/tracker", map[string]string{"nested/fixture.txt": "fixture\n"})
	head := associationGit(t, fixture, "rev-parse", "HEAD")
	if got := associationGit(t, fixture, "config", "--get", "remote.origin.url"); got != "https://github.com/example-org/tracker.git" {
		t.Fatalf("fixture origin = %q", got)
	}
	if got := associationGit(t, fixture, "rev-parse", "refs/remotes/origin/main"); got != head {
		t.Fatalf("fixture origin/main = %q, want %q", got, head)
	}
	if got := associationGit(t, fixture, "show", "HEAD:nested/fixture.txt"); got != "fixture" {
		t.Fatalf("fixture commit content = %q", got)
	}
}

// regression: #2485
func TestCrossRepoQueueAssociation(t *testing.T) {
	it, source, tracking := associationFixture(t)
	if it.Payload["repo"] != "example-org/tracker" || it.Payload["source_repo"] != "example-org/agents" || it.TargetSHA != associationGit(t, source, "rev-parse", "HEAD") || it.Payload["tracking_sha"] != associationGit(t, tracking, "rev-parse", "HEAD") {
		t.Fatalf("wrong association: %+v", it)
	}
	if err := checkQueuedAssociation(it); err != nil {
		t.Fatal(err)
	}
	home, cleanup, err := gitDetachedWorktree(it)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if got := associationGit(t, home, "config", "--get", "remote.origin.url"); !strings.Contains(got, "example-org/agents") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(home, it.BriefPath)); !os.IsNotExist(err) {
		t.Fatal("tracking brief copied into source")
	}
	// Wrong mapping and changed tracking/source refs refuse before allocating a
	// native home or passing a prompt to the interim feeder.
	cases := []string{"repo", "source_repo", "source_root", "tracking_sha", "target", "source-changed", "tracking-changed"}
	for _, tc := range cases {
		t.Run(tc, func(t *testing.T) {
			bad := it
			bad.Payload = map[string]string{}
			for k, v := range it.Payload {
				bad.Payload[k] = v
			}
			switch tc {
			case "target":
				bad.TargetSHA = strings.Repeat("a", 40)
			case "source-changed", "tracking-changed":
				root := source
				if tc == "tracking-changed" {
					root = tracking
				}
				old := associationGit(t, root, "rev-parse", "HEAD")
				associationGit(t, root, "commit", "--allow-empty", "-m", "changed")
				associationGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
				defer associationGit(t, root, "checkout", "--detach", old)
				defer associationGit(t, root, "update-ref", "refs/remotes/origin/main", old)
			default:
				bad.Payload[tc] = "wrong"
			}
			called := false
			v := &VerifyLoop{Root: home, Native: true, RunnerCmd: []string{"unlaunched-fixture"}, MakeWorktree: func(loopengine.Item) (string, func(), error) { called = true; return "", nil, nil }}
			if _, err := v.Dispatch(bad, loopengine.TierSession); err == nil || called {
				t.Fatalf("native launched invalid association: %v %v", err, called)
			}
			v.Native = false
			v.Feeder = func(loopengine.Item, loopengine.Tier, string) (loopengine.Result, error) {
				called = true
				return loopengine.Result{}, nil
			}
			if _, err := v.Dispatch(bad, loopengine.TierSession); err == nil || called {
				t.Fatalf("interim launched invalid association: %v %v", err, called)
			}
		})
	}
}

type associationSink struct {
	*recordingDurable
	item loopengine.Item
}

func (s *associationSink) WriteEvidenceAndFlip(it loopengine.Item, evidence string, flip bool) error {
	s.item = it
	return s.recordingDurable.WriteEvidenceAndFlip(it, evidence, flip)
}

// regression: #2485
func TestCrossRepoAdapterLanding(t *testing.T) {
	it, source, tracking := associationFixture(t)
	receipt := deskkit.VerifierReceipt{Issue: 41, BriefRoot: tracking, Binding: deskkit.VerifierBinding{Version: 2, Repo: it.Payload["repo"], SourceRepo: it.Payload["source_repo"], Source: it.TargetSHA, TrackingSource: it.Payload["tracking_sha"], Brief: it.BriefPath, Run: "fixture-run", Model: "gpt-6-astra", Tier: "strong"}}
	sink := &associationSink{recordingDurable: newRec()}
	var prompt bytes.Buffer
	v := &VerifyLoop{Root: source, Emit: &prompt, DurableSink: sink, Attest: func(loopengine.Item, string, string) (deskkit.VerifierReceipt, error) { return receipt, nil }, Feeder: func(item loopengine.Item, _ loopengine.Tier, p string) (loopengine.Result, error) {
		if !strings.Contains(p, "Local tracking context") || strings.Contains(p, "old-evidence-canary") {
			t.Error("prompt did not use admitted plan only")
		}
		return loopengine.Result{Item: item, Verdict: loopengine.VerdictPass}, nil
	}}
	h, err := v.Dispatch(it, loopengine.TierSession)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Land(<-h.Done()); err != nil {
		t.Fatal(err)
	}
	if sink.item.Payload["root"] != tracking || sink.item.Payload["repo"] != receipt.Binding.Repo || !strings.Contains(sink.evidence[it.ID], receipt.EvidenceBinding()) {
		t.Fatal("landing lost tracking destination or source binding")
	}
	for _, tc := range []string{"source", "brief", "tracking", "repo", "source-repo", "legacy"} {
		t.Run(tc, func(t *testing.T) {
			bad := receipt
			switch tc {
			case "source":
				bad.Binding.Source = "wrong"
			case "brief":
				bad.Binding.Brief = "wrong"
			case "tracking":
				bad.Binding.TrackingSource = "wrong"
			case "repo":
				bad.Binding.Repo = "wrong"
			case "source-repo":
				bad.Binding.SourceRepo = "wrong"
			case "legacy":
				bad.Binding.Version = 1
			}
			v.Attest = func(loopengine.Item, string, string) (deskkit.VerifierReceipt, error) { return bad, nil }
			v.Emit = io.Discard
			if _, err := v.Dispatch(it, loopengine.TierSession); err == nil {
				t.Fatal("admitted mismatched receipt")
			}
			v.rememberRun(it, source, receipt, nil)
			if err := v.Land(loopengine.Result{Item: it, Verdict: loopengine.VerdictPass}); err == nil {
				t.Fatal("landed mismatched receipt")
			}
		})
	}
}

// regression: #2485
func TestCrossRepoPromptCutsEvidence(t *testing.T) {
	for _, heading := range []string{"## Evidence", "### Evidence — earlier run", "  ##  Evidence ###", "# EVIDENCE:", "#### Evidence", "## 5. **Evidence**"} {
		if got := verifierPromptPlan("plan\n" + heading + "\nprevious-result\n## More\nsecret"); strings.Contains(got, "previous-result") || strings.Contains(got, "secret") {
			t.Fatal("Evidence leaked into prompt")
		}
	}
}

// associationRoster plants the fixture roster for a direct association call.
func associationRoster(t testing.TB) {
	t.Helper()
	for _, line := range strings.Split(fixtureRoster, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			t.Setenv(k, v)
		}
	}
	deskkit.SetToolClass(deskkit.ClassCI)
	t.Cleanup(func() { deskkit.SetToolClass(deskkit.ClassWrite) })
}

// lagCheckout leaves root's HEAD detached one commit behind fetched main: the
// ordinary state of a shared checkout that has fetched but not pulled.
func lagCheckout(t *testing.T, root string) {
	t.Helper()
	old := associationGit(t, root, "rev-parse", "HEAD")
	associationGit(t, root, "commit", "--allow-empty", "-m", "upstream")
	associationGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	associationGit(t, root, "checkout", "-q", "--detach", old)
}

// regression: #2485 (correctness F2). Whether a brief is cross-repository is
// decided before the fetched-main gate: a same-repository brief carrying an
// alias tag, a homed-in line or a deliverable_repo naming this repository keeps
// its legacy representation in a checkout lagging fetched main. A DISTINCT
// deliverable in that checkout is still refused by the gate, by its reason.
func TestCrossRepoAssociationLaggingCheckout(t *testing.T) {
	const registry = "schema: graph-repos-v1\nself: tracker\nrepos:\n  tracker:\n    repo: example-org/tracker\n  source:\n    repo: example-org/agents\n"
	const brief = "docs/streams/sample/brief-01.md"
	same := map[string]string{
		"files alias": "# Plan\n\nfiles:\n- `[tracker] source.txt`\n\n## Verify\n",
		"homed-in":    "---\nhomed-in: example-org/tracker\n---\n# Plan\n",
		"deliverable": "---\ndeliverable_repo: tracker\n---\n# Plan\n",
	}
	for name, body := range same {
		t.Run("same repository/"+name, func(t *testing.T) {
			associationRoster(t)
			tracking := associationRepo(t, "example-org/tracker", map[string]string{brief: body, "docs/streams/graph-repos.yaml": registry})
			t.Setenv(deskkit.RootsEnv, "example-org/tracker="+tracking)
			lagCheckout(t, tracking)
			it := loopengine.Item{ID: "sample/01", BriefPath: brief, TargetSHA: associationGit(t, tracking, "rev-parse", "HEAD"), Payload: map[string]string{"repo": "example-org/tracker", "root": tracking}}
			got, err := associateVerifierItem(it, tracking)
			if err != nil {
				t.Fatalf("same-repository brief refused in a lagging checkout: %v", err)
			}
			if got.TargetSHA != it.TargetSHA || got.Payload["source_repo"] != "" || got.Payload["tracking_sha"] != "" {
				t.Fatalf("same-repository item gained an association: %+v", got)
			}
		})
	}
	t.Run("distinct deliverable", func(t *testing.T) {
		associationRoster(t)
		source := associationRepo(t, "example-org/agents", map[string]string{"source.txt": "source\n"})
		tracking := associationRepo(t, "example-org/tracker", map[string]string{brief: "---\ndeliverable_repo: source\n---\n# Plan\n", "docs/streams/graph-repos.yaml": registry})
		t.Setenv(deskkit.RootsEnv, "example-org/agents="+source+",example-org/tracker="+tracking)
		lagCheckout(t, tracking)
		it := loopengine.Item{ID: "sample/01", BriefPath: brief, Payload: map[string]string{"repo": "example-org/tracker", "root": tracking}}
		if _, err := associateVerifierItem(it, tracking); err == nil || !strings.Contains(err.Error(), "not fetched origin/main") {
			t.Fatalf("lagging tracking checkout of a cross-repository brief not refused by the fetched-main gate: %v", err)
		}
	})
}

// regression: #2485. Queue association refusals, each by its own reason.
func TestCrossRepoAssociationRefusals(t *testing.T) {
	const brief = "docs/streams/sample/brief-01.md"
	t.Run("ambiguous deliverable", func(t *testing.T) {
		associationRoster(t)
		registry := "schema: graph-repos-v1\nrepos:\n  tracker:\n    repo: example-org/tracker\n  source:\n    repo: example-org/agents\n"
		tracking := associationRepo(t, "example-org/tracker", map[string]string{brief: "# Plan\n\nfiles:\n- `[source] source.txt`\n- `[tracker] docs/plan.md`\n", "docs/streams/graph-repos.yaml": registry})
		it := loopengine.Item{ID: "sample/01", BriefPath: brief, Payload: map[string]string{"repo": "example-org/tracker", "root": tracking}}
		if _, err := associateVerifierItem(it, tracking); err == nil || !strings.Contains(err.Error(), "one unambiguous declared deliverable") {
			t.Fatalf("two declared deliverables not refused as ambiguous: %v", err)
		}
	})
	t.Run("deliverable root origin", func(t *testing.T) {
		associationRoster(t)
		registry := "schema: graph-repos-v1\nrepos:\n  source:\n    repo: example-org/agents\n"
		tracking := associationRepo(t, "example-org/tracker", map[string]string{brief: "---\ndeliverable_repo: source\n---\n# Plan\n", "docs/streams/graph-repos.yaml": registry})
		// The roots map sends the deliverable to a checkout of ANOTHER configured
		// repository: its fetched-main snapshot is valid, its origin is not.
		impostor := associationRepo(t, "example-org/tracker", map[string]string{"source.txt": "source\n"})
		t.Setenv(deskkit.RootsEnv, "example-org/agents="+impostor+",example-org/tracker="+tracking)
		it := loopengine.Item{ID: "sample/01", BriefPath: brief, Payload: map[string]string{"repo": "example-org/tracker", "root": tracking}}
		if _, err := associateVerifierItem(it, tracking); err == nil || !strings.Contains(err.Error(), "has the wrong origin") {
			t.Fatalf("deliverable root of another repository not refused by its origin: %v", err)
		}
	})
}

// The 2026-11-18 instance of #6274: a brief homed in a repository that has no docs/streams.
// Such a checkout cannot be a DESK_ROOTS entry (the board refuses a stream-less root), so the
// association could not resolve the deliverable home at all and the item stayed
// could-not-check. The shared resolver answers it from DESK_CHECKOUTS, without asking for
// streams, and an unconfigured deliverable stays could-not-check.
// regression: #6274
func TestCrossRepoAssociationStreamlessDeliverable(t *testing.T) {
	const brief = "docs/streams/sample/brief-01.md"
	associationRoster(t)
	source := associationRepo(t, "example-org/agents", map[string]string{"source.txt": "source\n"}) // no docs/streams
	tracking := associationRepo(t, "example-org/tracker", map[string]string{
		brief:                           "---\nhomed-in: example-org/agents\n---\n# Plan\n",
		"docs/streams/graph-repos.yaml": "schema: graph-repos-v1\nrepos:\n  source:\n    repo: example-org/agents\n",
	})
	t.Setenv(deskkit.RootsEnv, "example-org/tracker="+tracking)
	it := loopengine.Item{ID: "sample/01", BriefPath: brief, Payload: map[string]string{"repo": "example-org/tracker", "root": tracking}}

	t.Setenv(deskkit.CheckoutsEnv, "")
	if _, err := associateVerifierItem(it, tracking); deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable {
		t.Fatalf("an unconfigured deliverable checkout must stay could-not-check, got %v", err)
	}

	t.Setenv(deskkit.CheckoutsEnv, "example-org/agents="+source)
	got, err := associateVerifierItem(it, tracking)
	if err != nil {
		t.Fatalf("a stream-less deliverable named by %s must associate: %v", deskkit.CheckoutsEnv, err)
	}
	if got.Payload["source_repo"] != "example-org/agents" || got.Payload["source_root"] != source ||
		got.TargetSHA != associationGit(t, source, "rev-parse", "HEAD") {
		t.Fatalf("wrong association: %+v", got)
	}
	if err := checkQueuedAssociation(got); err != nil {
		t.Fatalf("the queued association must re-derive identically: %v", err)
	}
}
