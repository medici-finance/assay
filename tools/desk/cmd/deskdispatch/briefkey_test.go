package main

// briefkey_test.go — #6173. A brief-shaped item key dispatched with no --brief never read the
// brief it names, so a `gate: human` brief printed "decision-gate SKIPPED: item is not
// human-gated" and dispatched with no decision surface. The key now names the brief for the
// human-gate decision: the gate fires, a recorded ruling is taken, the decision hold reads it, and
// a key whose brief does not resolve is refused before the claim.
//
// Nothing here reaches a forge: every child is answered by the harness's exec seam.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const skippedLine = "SKIPPED: item is not human-gated"

// boardlessKeyBrief is the harness's resolver: the real one, except that a key whose stream has no
// directory under any base uses the fixture's explicit brief as its only record.
// Strict fixtures exercise the production lookup, including missing streams.
func boardlessKeyBrief(o dispatchOpts) (string, string, error) {
	p, shown, err := briefFromItemKey(o)
	if err == nil {
		return p, shown, nil
	}
	stream, _, serr := deskkit.SplitBriefKey(briefIDFromItem(o.item))
	if serr != nil {
		return p, shown, err
	}
	for _, base := range []string{o.root, o.claimRoot} {
		if fi, ferr := os.Stat(filepath.Join(base, "docs", "streams", stream)); base != "" && ferr == nil && fi.IsDir() {
			return p, shown, err
		}
	}
	return o.brief, o.briefShown, nil
}

// strictKeyBrief restores the production resolver for one test.
func strictKeyBrief(t *testing.T) {
	t.Helper()
	old := keyBriefFn
	keyBriefFn = briefFromItemKey
	t.Cleanup(func() { keyBriefFn = old })
}

// bkPlant writes body at rel under root.
func bkPlant(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// bkGated is the fixture gate:human brief with no recorded ruling.
var bkGated = rrBrief("Option 1 or option 2?")

// bkRun dispatches key with no --brief and no --gate-human, returning rc, stderr and the prompt.
func bkRun(t *testing.T, root, key string, extra ...string) (int, string, string) {
	t.Helper()
	promptFile := filepath.Join(t.TempDir(), "p.md")
	args := append([]string{key, "--root", root, "--repo", allowedRepo, "--prompt-file", promptFile}, extra...)
	rc, stderr := runCapturingStderr(t, args)
	body, _ := os.ReadFile(emittedPathFor(promptFile))
	return rc, stderr, string(body)
}

// regression: #6173
func TestBriefKeyGateFires(t *testing.T) {
	for name, key := range map[string]string{
		"claim-key": "assay--example--01",
		"slash-key": "example/01",
	} {
		t.Run(name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			plantScripts(t, root)
			bkPlant(t, root, rrBriefRel, bkGated)
			s.replies = append(happyReplies(filepath.Join(t.TempDir(), "worker-home")),
				reply{match: "decision-issue.sh ensure", stdout: "created: decision issue #7"})
			rc, stderr, prompt := bkRun(t, root, key)
			if rc != deskkit.ExitOK {
				t.Fatalf("rc = %d, want 0:\n%s", rc, stderr)
			}
			if !s.ran("decision-issue.sh ensure " + rrBriefRel) {
				t.Errorf("the gate:human brief the key names did not fire the decision gate: %v", s.calls)
			}
			if strings.Contains(stderr, skippedLine) {
				t.Errorf("a gate:human brief named by the key printed SKIPPED:\n%s", stderr)
			}
			if !strings.Contains(prompt, "Human-gated item") {
				t.Error("the prompt for a key-named gate:human brief omits the human-gated clause")
			}
		})
	}
}

// A brief found only under --claim-root (the tracking checkout) gates too, and the decision tool
// is handed its absolute path — the same file the detection read.
// regression: #6173
func TestBriefKeyClaimRootGates(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	claimRoot := t.TempDir()
	plantScripts(t, claimRoot)
	bkPlant(t, claimRoot, rrBriefRel, bkGated)
	s.replies = append(happyReplies(filepath.Join(t.TempDir(), "worker-home")),
		reply{match: "decision-issue.sh ensure", stdout: "created: decision issue #7"})
	rc, stderr, _ := bkRun(t, root, "assay--example--01", "--claim-root", claimRoot)
	if rc != deskkit.ExitOK {
		t.Fatalf("rc = %d, want 0:\n%s", rc, stderr)
	}
	want := filepath.Join(claimRoot, filepath.FromSlash(rrBriefRel))
	if abs, err := filepath.EvalSymlinks(claimRoot); err == nil && !s.ran(want) {
		want = filepath.Join(abs, filepath.FromSlash(rrBriefRel))
	}
	if !s.ran("decision-issue.sh ensure " + want) {
		t.Errorf("the claim-root brief did not fire the gate by its absolute path %s: %v", want, s.calls)
	}
}

// regression: #6173
func TestBriefKeyRecordedRuling(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	rrTree(t, root, rrBrief(rrGoodLine))
	s.replies = append([]reply{{match: "--ruling-record", stdout: rrRecordRel + ": CORROBORATED — example"}},
		happyReplies(filepath.Join(t.TempDir(), "worker-home"))...)
	lookPath = func(name string) (string, error) {
		if name == statusgenBinary {
			return "/example/bin/statusgen", nil
		}
		return "", exec.ErrNotFound
	}
	rc, stderr, _ := bkRun(t, root, "assay--example--01")
	if rc != deskkit.ExitOK {
		t.Fatalf("rc = %d, want 0:\n%s", rc, stderr)
	}
	if !s.ran("--ruling-record " + rrRecordRel + " --ruling-brief " + rrBriefRel) {
		t.Fatalf("the key-named brief's recorded ruling was not corroborated: %v", s.calls)
	}
	if s.ran("decision-issue.sh") {
		t.Fatalf("a decision issue was ensured although the ruling is recorded: %v", s.calls)
	}
}

// The pre-claim decision hold reads the key-named brief too: an unruled open decision holds.
// regression: #6173
func TestBriefKeyDecisionHolds(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	bkPlant(t, root, "docs/streams/example-stream/brief-07-example.md",
		"---\nbrief: example-stream/07\ngate: human\ndecision-issue: 41\n---\n\n# Brief\n")
	useRatifier(t, true)
	useDecisionForge(t, openDecision(41, "", "someone-else"))
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	err := cmdDispatch([]string{"example-stream--07", "--root", root, "--repo", allowedRepo,
		"--prompt-file", filepath.Join(t.TempDir(), "p.md")})
	if err == nil || !strings.Contains(err.Error(), decisionHeldMarker) {
		t.Fatalf("the key-named brief's open decision did not hold the dispatch: %v", err)
	}
	if len(s.calls) != 0 {
		t.Fatalf("the hold came after %d child process(es): %v", len(s.calls), s.calls)
	}
}

// regression: #6173
func TestBriefKeyUnresolvedRefused(t *testing.T) {
	for name, files := range map[string][]string{
		"none":      nil,
		"ambiguous": {"docs/streams/example/brief-09-a.md", "docs/streams/example/brief-09-b.md"},
	} {
		t.Run(name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			strictKeyBrief(t)
			plantScripts(t, root)
			for _, f := range files {
				bkPlant(t, root, f, bkGated)
			}
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			err := cmdDispatch([]string{"assay--example--09", "--root", root, "--repo", allowedRepo,
				"--prompt-file", filepath.Join(t.TempDir(), "p.md")})
			if deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
				t.Fatalf("rc = %d, want %d (refused): %v", deskkit.ExitCodeOf(err), deskkit.ExitRefused, err)
			}
			for _, want := range []string{"could-not-check", "assay--example--09", filepath.Join("docs", "streams", "example")} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal does not name %q: %v", want, err)
				}
			}
			if len(s.calls) != 0 {
				t.Fatalf("the refusal came after %d child process(es): %v", len(s.calls), s.calls)
			}
		})
	}
}

// A key-named brief that does not gate on a human still SKIPS — and the SKIPPED line says the
// brief was read, so a skip can no longer mean "nothing was read".
// regression: #6173
func TestBriefKeyNonGatedSkips(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	bkPlant(t, root, rrBriefRel, "---\nbrief: example/01\ngate: model\n---\n\n# Example\n")
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	rc, stderr, _ := bkRun(t, root, "assay--example--01")
	if rc != deskkit.ExitOK {
		t.Fatalf("rc = %d, want 0:\n%s", rc, stderr)
	}
	if s.ran("decision-issue.sh") {
		t.Errorf("a gate:model brief fired the decision gate: %v", s.calls)
	}
	if !strings.Contains(stderr, skippedLine) || !strings.Contains(stderr, rrBriefRel) {
		t.Errorf("the SKIPPED line does not name the brief it read (%s):\n%s", rrBriefRel, stderr)
	}
}

// An issue-<N> item names no brief: it SKIPS exactly as before.
func TestIssueKeyStillSkips(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	rc, stderr, _ := bkRun(t, root, "assay--issue-77")
	if rc != deskkit.ExitOK {
		t.Fatalf("rc = %d, want 0:\n%s", rc, stderr)
	}
	if s.ran("decision-issue.sh") || !strings.Contains(stderr, stepDecisionGate+" "+skippedLine+"\n") {
		t.Errorf("an issue item did not SKIP the decision gate unchanged:\n%s", stderr)
	}
}

func bkSpec(t *testing.T, root, id string) {
	t.Helper()
	bkPlant(t, root, "spec.md", "---\nbrief: "+id+"\n---\n# example spec\n")
}

// A matching copy can supply the prompt, but the decision helper must read
// the record the key names, including when it lives under --claim-root.
// regression: #8844
func TestExplicitBriefUnchanged(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	strictKeyBrief(t)
	tracking := t.TempDir()
	plantScripts(t, tracking)
	bkPlant(t, tracking, rrBriefRel, bkGated)
	bkPlant(t, root, "explicit.md", "---\nbrief: example/01\ngate: human\nexec-tier: any\n---\n# Copy\n")
	s.replies = append(happyReplies(filepath.Join(t.TempDir(), "worker-home")),
		reply{match: "decision-issue.sh ensure", stdout: "created: decision issue #7"})
	rc, stderr, prompt := bkRun(t, root, "assay--example--01", "--brief", "explicit.md", "--claim-root", tracking)
	if rc != deskkit.ExitOK || !strings.Contains(prompt, "explicit.md") || !s.ran("decision-issue.sh ensure "+filepath.Join(tracking, rrBriefRel)) {
		t.Fatalf("expected the copy in the prompt and the tracking brief at the gate, rc %d, calls %v: %s", rc, s.calls, stderr)
	}
}

// regression: #8844
func TestBriefKeyExplicitSettings(t *testing.T) {
	const spec = "---\nbrief: example/01\ngate: model\n"
	for _, tc := range []struct{ name, canonical, want string }{
		{"key-names-gated", bkGated, "gate"},
		{"key-unresolved", "", "no file matches"},
		{"tier", spec + "exec-tier: strong\n---\n", "exec-tier"},
		{"wrong ID", "---\nbrief: example/02\ngate: model\n---\n", "canonical"},
		{"unreadable metadata", spec + "bad: [\n---\n", "canonical"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			strictKeyBrief(t)
			plantScripts(t, root)
			if tc.canonical != "" {
				bkPlant(t, root, rrBriefRel, tc.canonical)
			}
			bkPlant(t, root, "explicit.md", spec+"---\n# Copy\n")
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			rc, stderr, prompt := bkRun(t, root, "assay--example--01", "--brief", "explicit.md", "--tier", "strong")
			if rc != deskkit.ExitRefused || !strings.Contains(stderr, tc.want) || len(s.calls) != 0 || prompt != "" {
				t.Fatalf("want pre-claim refusal naming %q, got rc %d, calls %v: %s", tc.want, rc, s.calls, stderr)
			}
		})
	}
}

// An unreadable --root stream directory is could-not-check: it is refused, and a --claim-root copy
// that does not gate never decides in its place.
// regression: #6173
func TestBriefKeyUnreadableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode-000 directory")
	}
	s := &stub{}
	_, root := s.install(t)
	strictKeyBrief(t)
	plantScripts(t, root)
	claimRoot := t.TempDir()
	plantScripts(t, claimRoot)
	bkPlant(t, root, "docs/streams/example/brief-09-a.md", bkGated)
	bkPlant(t, claimRoot, "docs/streams/example/brief-09-a.md", "---\nbrief: example/09\ngate: model\n---\n")
	dir := filepath.Join(root, "docs", "streams", "example")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	err := cmdDispatch([]string{"assay--example--09", "--root", root, "--claim-root", claimRoot,
		"--repo", allowedRepo, "--prompt-file", filepath.Join(t.TempDir(), "p.md")})
	if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("an unreadable stream directory was not refused as could-not-check: %v", err)
	}
	if len(s.calls) != 0 {
		t.Fatalf("the refusal came after %d child process(es): %v", len(s.calls), s.calls)
	}
}

// A key-named brief that is a symlink is refused, never followed out of the stream directory.
// regression: #6173
func TestBriefKeySymlinkRefused(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	strictKeyBrief(t)
	plantScripts(t, root)
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("---\ngate: model\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "docs", "streams", "example")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "brief-09-a.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	err := cmdDispatch([]string{"assay--example--09", "--root", root, "--repo", allowedRepo,
		"--prompt-file", filepath.Join(t.TempDir(), "p.md")})
	if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("a symlinked key-named brief was not refused: %v", err)
	}
	if len(s.calls) != 0 {
		t.Fatalf("the refusal came after %d child process(es): %v", len(s.calls), s.calls)
	}
}

// regression: #8804
func TestBriefKeyExplicitIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, item, fields string
		accept             bool
	}{
		{"claim mismatch", "assay--example--01", "brief: example/02", false},
		{"stream mismatch", "example/01", "brief: another/01", false},
		{"alias mismatch", "example-tool:example/01", "brief: example/12", false},
		{"missing", "example/01", "title: No ID", false},
		{"malformed", "example/01", "brief: example/01\nbad: [", false},
		{"matching alias", "example-tool:example/01", "brief: example/01", true},
		{"issue", "issue-42", "title: Issue context", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			plantScripts(t, root)
			bkPlant(t, root, registryRel, exampleRegistry)
			bkPlant(t, root, rrBriefRel, "---\nbrief: example/01\ngate: model\n---\n")
			bkPlant(t, root, "explicit.md", "---\n"+tc.fields+"\ngate: model\n---\n# Spec\n")
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			rc, stderr, prompt := bkRun(t, root, tc.item, "--brief", "explicit.md", "--tier", "strong")
			if tc.accept {
				if rc != deskkit.ExitOK || prompt == "" {
					t.Fatalf("expected dispatch, rc %d: %s", rc, stderr)
				}
				return
			}
			if rc != deskkit.ExitRefused || !strings.Contains(stderr, "matching example/01") || len(claimCalls(s)) != 0 || s.ran("deskwt add") || s.ran("decision-issue.sh") || prompt != "" {
				t.Fatalf("expected identity refusal before claim, got rc %d, calls %v: %s", rc, s.calls, stderr)
			}
		})
	}
}

// regression: #8844
func TestBriefKeyCopyDecision(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	strictKeyBrief(t)
	plantScripts(t, root)
	bkPlant(t, root, rrBriefRel, "---\nbrief: example/01\ngate: human\ndecision-issue: 41\n---\n")
	bkPlant(t, root, "copy.md", bkGated)
	useRatifier(t, true)
	useDecisionForge(t, openDecision(41, "", "someone-else"))
	rc, stderr, _ := bkRun(t, root, "example/01", "--brief", "copy.md", "--gate-human")
	if rc != deskkit.ExitRefused || !strings.Contains(stderr, decisionHeldMarker) || len(s.calls) != 0 {
		t.Fatalf("expected the canonical decision to hold before claim, rc %d: %s", rc, stderr)
	}
}

// A copy may agree on the gate and tier but still differ from the path
// enrolled for this OpenShell observation.
// regression: #8844
func TestBriefKeyOpenShellInput(t *testing.T) {
	s := &stub{}
	s.install(t)
	strictKeyBrief(t)
	o, _ := openShellFixture(t)
	plantScripts(t, o.root)
	s.replies = happyReplies(t.TempDir())
	bkPlant(t, o.root, registryRel, strings.ReplaceAll(exampleRegistry, "example-tool", "project"))
	bkPlant(t, o.root, "copy.md", testOpenShellConsumer)
	run := func(path string) (int, string, string) {
		return bkRun(t, o.root, o.item, "--brief", path, "--dry-run",
			"--openshell-proof", o.openShellProof, "--openshell-bundle-sha256", o.openShellBundle)
	}
	if rc, stderr, _ := run(o.brief); rc != deskkit.ExitOK {
		t.Fatalf("enrolled path refused, rc %d: %s", rc, stderr)
	}
	if rc, stderr, _ := run("copy.md"); rc != deskkit.ExitRefused || !strings.Contains(stderr, "OpenShell enrollment") || len(claimCalls(s)) != 0 {
		t.Fatalf("expected pickup to check the actual source, rc %d: %s", rc, stderr)
	}
}

// regression: #8844. A split delivery can have an unrelated brief with
// the same stream and number. Only the tracking checkout sets the gate.
func TestBriefKeySplitTracking(t *testing.T) {
	const copyText = "---\nbrief: example-stream/05\ndeliverable_repo: example-tool\ngate: model\n---\n"
	for _, tc := range []struct{ name, tracking, delivery, refusal string }{
		{"unrelated delivery file", copyText, "# Unrelated\n", ""},
		{"different tracking gate", strings.Replace(copyText, "gate: model", "gate: human", 1), copyText, "canonical gate"},
		{"different tracking tier", strings.Replace(copyText, "gate: model", "gate: model\nexec-tier: strong", 1), copyText, "exec-tier"},
		{"missing tracking brief", "", copyText, "no file matches"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			strictKeyBrief(t)
			tracking := t.TempDir()
			plantScripts(t, tracking)
			bkPlant(t, tracking, registryRel, exampleRegistry)
			if tc.tracking != "" {
				bkPlant(t, tracking, exampleBriefRel, tc.tracking)
			}
			bkPlant(t, root, exampleBriefRel, tc.delivery)
			bkPlant(t, tracking, "copy.md", copyText)
			s.replies = happyReplies(t.TempDir())
			rc, stderr, _ := bkRun(t, root, "example-stream/05", "--brief", filepath.Join(tracking, "copy.md"), "--claim-root", tracking, "--tier", "strong", "--dry-run")
			if tc.refusal == "" {
				if rc != deskkit.ExitOK {
					t.Fatalf("tracking brief must admit the copy, rc %d: %s", rc, stderr)
				}
			} else if rc != deskkit.ExitRefused || !strings.Contains(stderr, tc.refusal) {
				t.Fatalf("expected %q from the tracking brief, rc %d: %s", tc.refusal, rc, stderr)
			}
		})
	}
}

// regression: #8908
func TestBriefKeySplitWithoutPath(t *testing.T) {
	const key = "example-trk:example-stream/05"
	const model = "---\nbrief: example-stream/05\ngate: model\n---\n"
	const human = "---\nbrief: example-stream/05\ngate: human\n---\n"
	const strong = "---\nbrief: example-stream/05\ngate: model\nexec-tier: strong\n---\n"
	for _, tc := range []struct{ name, tracking, delivery, refusal string }{
		{"tracking gate", human, model, ""},
		{"tracking tier", strong, model, "exec-tier: strong"},
		{"unrelated delivery tier", model, strong, ""},
		{"unrelated delivery gate", model, human, ""},
		{"missing record", "", model, "no file matches"},
		{"wrong record", strings.Replace(model, "/05", "/06", 1), model, "cannot verify the canonical brief"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			home, root := s.install(t)
			strictKeyBrief(t)
			tracking := t.TempDir()
			plantScripts(t, tracking)
			bkPlant(t, tracking, registryRel, exampleRegistry)
			if tc.tracking != "" {
				bkPlant(t, tracking, exampleBriefRel, tc.tracking)
			}
			bkPlant(t, root, exampleBriefRel, tc.delivery)
			withPortsOnPath(t, goClaimBinary, goDecisionBinary)
			recordMint(t, home, nil)
			s.replies = append(happyReplies(filepath.Join(t.TempDir(), "worker-home")),
				reply{match: goDecisionBinary + " ensure", stdout: "exists: decision issue #4"})
			rc, stderr, _ := bkRun(t, root, key, "--cross-repo", "--claim-root", tracking, "--tier", "any")
			if tc.refusal != "" {
				if rc != deskkit.ExitRefused || !strings.Contains(stderr, tc.refusal) || len(claimCalls(s)) != 0 {
					t.Fatalf("expected %q before claim, rc %d: %s", tc.refusal, rc, stderr)
				}
				return
			}
			if rc != deskkit.ExitOK {
				t.Fatalf("tracking brief should admit, rc %d: %s", rc, stderr)
			}
			path := filepath.Join(tracking, exampleBriefRel)
			if tc.tracking == human {
				if !s.ran("ensure " + path) {
					t.Fatalf("expected tracking path at the gate: %v", s.calls)
				}
			} else if s.ran(goDecisionBinary+" ensure") || !strings.Contains(stderr, path) {
				t.Fatalf("expected a skip naming the tracking brief: %s", stderr)
			}
		})
	}
}

// regression: #8908
func TestBriefKeySplitRequiresTrackingRoot(t *testing.T) {
	for _, tc := range []struct{ name, alias string }{
		{"omitted", "example-trk"},
		{"same", "example-trk"},
		{"linked", "example-trk"},
		{"unpublished", "example-hidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			home, root := s.install(t)
			strictKeyBrief(t)
			plantScripts(t, root)
			bkPlant(t, root, registryRel, exampleRegistry)
			bkPlant(t, root, exampleBriefRel, "---\nbrief: example-stream/05\ngate: model\n---\n")
			withPortsOnPath(t, goClaimBinary, goDecisionBinary)
			mints := recordMint(t, home, nil)
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			args := []string{"--cross-repo"}
			switch tc.name {
			case "same":
				args = append(args, "--claim-root", root)
			case "linked":
				link := filepath.Join(t.TempDir(), "also-delivery")
				if err := os.Symlink(root, link); err != nil {
					t.Skipf("directory links unavailable: %v", err)
				}
				args = append(args, "--claim-root", link)
			}
			rc, stderr, _ := bkRun(t, root, tc.alias+":example-stream/05", args...)
			if rc != deskkit.ExitRefused || !strings.Contains(stderr, "--claim-root") || len(claimCalls(s)) != 0 || len(*mints) != 0 {
				t.Fatalf("expected a tracking checkout refusal before claim and mint, rc %d: %s", rc, stderr)
			}
		})
	}
}
