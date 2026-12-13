package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// lpAdopted / lpNotAdopted are the two server answers the adoption predicate reads: the
// base branch's required status checks with and without lifecycle-preflight.
func lpAdopted() ([]string, error)    { return []string{"build", condLifecyclePreflight}, nil }
func lpNotAdopted() ([]string, error) { return []string{"build"}, nil }

func lpRun(c rollupEntry) rollupEntry {
	c.Name = condLifecyclePreflight
	if c.AppSlug == "" {
		c.AppSlug = lifecycleProducerApp
	}
	if c.RunID == "" {
		c.RunID = "9001"
	}
	return c
}

// lpSubj is the unit tests' subject read: every run is the lifecycle workflow's pull_request
// run at headSHA titled for PR #7 unless other names it, in which case it is titled for #8.
func lpSubj(other ...string) lifecycleSubjectRead {
	return func(runID string) (*deskkit.WorkflowRunSubject, error) {
		pr := 7
		for _, o := range other {
			if o == runID {
				pr = 8
			}
		}
		return &deskkit.WorkflowRunSubject{Event: "pull_request", Path: lifecycleWorkflowFile,
			DisplayTitle: lifecycleRunTitle(pr), HeadSHA: headSHA}, nil
	}
}

func TestLifecyclePreflightDeliveryRequiresPositiveSuccess(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		check      []rollupEntry
		pass       bool
	}{
		{name: "absent", want: "no successful"},
		{name: "pending", check: []rollupEntry{lpRun(rollupEntry{Status: "in_progress"})}, want: "not completed"},
		{name: "failed", check: []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "failure"})}, want: "not completed"},
		{name: "skipped", check: []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "skipped"})}, want: "not completed"},
		{name: "neutral", check: []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "neutral"})}, want: "not completed"},
		{name: "current success", check: []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "success"})}, pass: true},
		// S1: a commit status records no producer App, so it is never evidence.
		{name: "forge status success", check: []rollupEntry{{Context: condLifecyclePreflight, State: "success"}}, want: "commit status"},
		// S1: a check run from any other App, or one whose producer the forge did not
		// report, is not the lifecycle verdict.
		{name: "other app", check: []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "success", AppSlug: "some-bot"})}, want: `"some-bot"`},
		{name: "unreported app", check: []rollupEntry{{Name: condLifecyclePreflight, Status: "completed", Conclusion: "success"}}, want: `""`},
		{name: "later run from other app", check: []rollupEntry{
			lpRun(rollupEntry{Status: "completed", Conclusion: "success", CompletedAt: "2026-01-01T00:00:00Z"}),
			lpRun(rollupEntry{Status: "completed", Conclusion: "success", CompletedAt: "2026-01-02T00:00:00Z", AppSlug: "some-bot"}),
		}, want: `"some-bot"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adopted, err := checkLifecyclePreflight("Brief: example/01\n", []fileInfo{{Path: "src/code.go"}}, tc.check, headSHA, 7, lpSubj(), lpAdopted, nil)
			if (err == nil) != tc.pass || adopted != tc.pass {
				t.Fatalf("adopted=%v error=%v, pass=%v", adopted, err, tc.pass)
			}
			if err != nil && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not name %q", err, tc.want)
			}
		})
	}
}

// F8: every Brief:/Cross-repo-brief: declaration is a delivery; statusgen alone decides the
// authoring-only exemption, so deskflip no longer exempts an authoring-shaped diff.
func TestLifecyclePreflightExemptsOnlyNonDeliveries(t *testing.T) {
	for _, body := range []string{"Issue: #7\n", "Authors: example/01\n", ""} {
		if adopted, err := checkLifecyclePreflight(body, []fileInfo{{Path: "code.go"}}, nil, headSHA, 7, lpSubj(), lpAdopted, nil); err != nil || adopted {
			t.Fatalf("%q: adopted=%v err=%v", body, adopted, err)
		}
	}
	authoring := []fileInfo{{Path: "docs/streams/example/brief-01-new.md", Status: "added"}}
	if _, err := checkLifecyclePreflight("Brief: example/01\n", authoring, nil, headSHA, 7, lpSubj(), lpAdopted, nil); err == nil {
		t.Fatal("an authoring-shaped Brief: diff was exempted by deskflip; statusgen owns that exemption")
	}
	for _, delivery := range []string{"Brief: example/01\n", "Cross-repo-brief: sibling:example:01\n", "Brief: example/01\nIssue: #7\n", "Partial delivery.\n\nBrief: example/01\n"} {
		if _, err := checkLifecyclePreflight(delivery, []fileInfo{{Path: "code.go"}}, nil, headSHA, 7, lpSubj(), lpAdopted, nil); err == nil {
			t.Fatalf("delivery declaration incorrectly exempted: %q", delivery)
		}
	}
}

// F3: the condition binds only where the base branch requires lifecycle-preflight.
func TestLifecyclePreflightAdoptionPredicate(t *testing.T) {
	success := []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "success"})}
	for _, tc := range []struct {
		name     string
		required func() ([]string, error)
		checks   []rollupEntry
		adopted  bool
		refuse   bool
	}{
		{name: "not adopted, check absent: today's behaviour", required: lpNotAdopted},
		{name: "no required checks at all", required: func() ([]string, error) { return nil, nil }},
		{name: "adopted, check absent: refuse", required: lpAdopted, refuse: true},
		{name: "adopted, check succeeded", required: lpAdopted, checks: success, adopted: true},
		{name: "required set unreadable: refuse", required: func() ([]string, error) { return nil, fmt.Errorf("offline fixture") }, checks: success, refuse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adopted, err := checkLifecyclePreflight("Brief: example/01\n", []fileInfo{{Path: "code.go"}}, tc.checks, headSHA, 7, lpSubj(), tc.required, nil)
			if (err != nil) != tc.refuse || adopted != tc.adopted {
				t.Fatalf("adopted=%v err=%v, want adopted=%v refuse=%v", adopted, err, tc.adopted, tc.refuse)
			}
		})
	}
}

// S1: a PR that edits a workflow or action definition can run its own job named
// lifecycle-preflight under the expected App, so its success cannot vouch for that PR.
func TestLifecyclePreflightWorkflowDiffCannotVouch(t *testing.T) {
	success := []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "success"})}
	for _, f := range []fileInfo{
		{Path: ".github/workflows/lifecycle-preflight.yml", Status: "added"},
		{Path: ".github/actions/setup/action.yml", Status: "modified"},
		{Path: "ci/moved.yml", Status: "renamed", PreviousFilename: ".github/workflows/old.yml"},
	} {
		files := []fileInfo{{Path: "code.go"}, f}
		if _, err := checkLifecyclePreflight("Brief: example/01\n", files, success, headSHA, 7, lpSubj(), lpAdopted, nil); err == nil || !strings.Contains(err.Error(), "workflow or action definition") {
			t.Fatalf("%+v: err=%v, want a workflow-diff refusal", f, err)
		}
		if adopted, err := checkLifecyclePreflight("Brief: example/01\n", files, nil, headSHA, 7, lpSubj(), lpNotAdopted, nil); err != nil || adopted {
			t.Fatalf("%+v not adopted: adopted=%v err=%v", f, adopted, err)
		}
	}
}

func TestDeliveryCannotFlipWithGreenApprovedButMissingLifecycleCheck(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Brief: example-stream/15\n"
	s.requiredChecks = []string{condLifecyclePreflight}
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	out := captureStderr(t, func() {
		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
			t.Fatalf("rc=%d", rc)
		}
	})
	if !strings.Contains(out, condLifecyclePreflight) || len(s.mutated()) > 0 {
		t.Fatalf("out=%s mutated=%v", out, s.mutated())
	}
}

const nonRisk = "---\nstatus: todo\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n"

func TestDeliveryFlipsOnlyWithCurrentHeadLifecycleSuccess(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Brief: example-stream/15\n"
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	s.requiredChecks = []string{condLifecyclePreflight}
	s.rollup = append(s.rollup, lpRun(rollupEntry{Status: "completed", Conclusion: "success"}))
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("rc=%d", rc)
	}
	if !s.flipped() {
		t.Fatal("did not flip")
	}
	if !s.saw("GET", "/commits/"+headSHA+"/check-runs") {
		t.Fatal("check was not read at current head")
	}
}

func TestLifecyclePreflightBodyEditInvalidatesOldSuccess(t *testing.T) {
	for _, tc := range []struct {
		name, started, edited string
		unreadable, pass      bool
	}{
		{name: "older result", started: "2026-01-01T00:00:00Z", edited: "2026-01-02T00:00:00Z"},
		{name: "current declaration", started: "2026-01-03T00:00:00Z", edited: "2026-01-02T00:00:00Z", pass: true},
		{name: "missing run time", edited: "2026-01-02T00:00:00Z"},
		{name: "malformed edit time", started: "2026-01-03T00:00:00Z", edited: "unknown"},
		{name: "unreadable edit time", unreadable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := func() (string, error) {
				if tc.unreadable {
					return "", fmt.Errorf("offline fixture")
				}
				return tc.edited, nil
			}
			checks := []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "success", StartedAt: tc.started})}
			_, err := checkLifecyclePreflight("Brief: example/01\n", []fileInfo{{Path: "code.go"}}, checks, headSHA, 7, lpSubj(), lpAdopted, read)
			if (err == nil) != tc.pass {
				t.Fatalf("error=%v, pass=%v", err, tc.pass)
			}
		})
	}
}

func TestDeliveryDeclarationIntroducedDuringGatingRefuses(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Issue: #7\n"
	s.body2 = "Brief: example-stream/15\n"
	s.requiredChecks = []string{condLifecyclePreflight}
	s.rollup = append(s.rollup, lpRun(rollupEntry{Status: "completed", Conclusion: "success"}))
	out := captureStderr(t, func() {
		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
			t.Fatalf("rc=%d", rc)
		}
	})
	if !strings.Contains(out, condLifecyclePreflight) || len(s.mutated()) > 0 {
		t.Fatalf("out=%s mutated=%v", out, s.mutated())
	}
}

// S1, end to end: a successful lifecycle-preflight check run from another App satisfies
// checks-green's presence test but is not the lifecycle verdict.
func TestDeliveryCannotFlipOnForeignProducerLifecycleRun(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Brief: example-stream/15\n"
	s.requiredChecks = []string{condLifecyclePreflight}
	s.rollup = append(s.rollup, lpRun(rollupEntry{Status: "completed", Conclusion: "success", AppSlug: "some-bot"}))
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	out := captureStderr(t, func() {
		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
			t.Fatalf("rc=%d", rc)
		}
	})
	if !strings.Contains(out, `created by App "some-bot"`) || len(s.mutated()) > 0 {
		t.Fatalf("out=%s mutated=%v", out, s.mutated())
	}
}

// F3, end to end: a base branch that does not require lifecycle-preflight keeps today's
// behaviour — a delivery flips with no lifecycle check at all, and says why.
func TestDeliveryFlipsWhenLifecycleNotAdopted(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Brief: example-stream/15\n"
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	out := captureStderr(t, func() {
		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
			t.Fatalf("rc=%d", rc)
		}
	})
	if !s.flipped() || !strings.Contains(out, "(not adopted)") {
		t.Fatalf("flipped=%v out=%s", s.flipped(), out)
	}
}

// F6: the observed success judged the FIRST body. A delivery body that changes between the
// two reads is unjudged even though a current-head success is present, so the flip refuses.
func TestDeliveryBodyChangedDuringGatingRefusesDespiteSuccess(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Brief: example-stream/15\n"
	s.body2 = "Brief: example-stream/16\n"
	s.requiredChecks = []string{condLifecyclePreflight}
	s.rollup = append(s.rollup, lpRun(rollupEntry{Status: "completed", Conclusion: "success"}))
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	out := captureStderr(t, func() {
		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
			t.Fatalf("rc=%d", rc)
		}
	})
	if !strings.Contains(out, "changed during gating") || len(s.mutated()) > 0 {
		t.Fatalf("out=%s mutated=%v", out, s.mutated())
	}
}

// N1: a Cross-repo-brief: delivery (alone or beside a Brief:) is never judged by this
// repository's lifecycle check, so deskflip refuses it with the maintainer lane named,
// even when a current-head success is present. regression: #4139
func TestLifecycleCrossRepoMaintainerLane(t *testing.T) {
	for _, body := range []string{
		"Cross-repo-brief: other/repo#dg/05\n",
		"Brief: example/01\nCross-repo-brief: other/repo#dg/05\n",
	} {
		checks := []rollupEntry{lpRun(rollupEntry{Status: "completed", Conclusion: "success"})}
		_, err := checkLifecyclePreflight(body, []fileInfo{{Path: "code.go"}}, checks, headSHA, 7, lpSubj(), lpAdopted, nil)
		if err == nil || !strings.Contains(err.Error(), "maintainer lane") {
			t.Fatalf("body=%q err=%v", body, err)
		}
	}
}

// A4: a required-set read made for the lifecycle adoption predicate names that condition in
// its refusal, not checks-green. regression: #4139
func TestLifecycleRequiredReadLabel(t *testing.T) {
	_, err := readRequiredChecks(flipOpts{pr: 7}, nil, deskkit.ForgeRepo{}, condLifecyclePreflight, "", headSHA)
	if err == nil || !strings.HasPrefix(err.Error(), "condition "+condLifecyclePreflight+":") {
		t.Fatalf("err=%v", err)
	}
}

// regression: #4139
// S6: the rollup is read by commit, so a success for ANOTHER PR at the same head is in it.
// Only a run bound to this PR (its workflow, event, head and run title) is the verdict.
func TestLifecycleOtherPRRunRefused(t *testing.T) {
	ok := rollupEntry{Status: "completed", Conclusion: "success", StartedAt: "2026-01-02T00:00:00Z"}
	other := lpRun(ok)
	other.RunID = "9002"
	mine := lpRun(rollupEntry{Status: "completed", Conclusion: "failure", StartedAt: "2026-01-01T00:00:00Z"})
	body, files := "Brief: example/01\n", []fileInfo{{Path: "code.go"}}
	_, err := checkLifecyclePreflight(body, files, []rollupEntry{other}, headSHA, 7, lpSubj("9002"), lpAdopted, nil)
	if err == nil || !strings.Contains(err.Error(), "judged another PR") {
		t.Fatalf("another PR's success accepted: %v", err)
	}
	// A newer other-PR success never masks this PR's own failure.
	if _, err := checkLifecyclePreflight(body, files, []rollupEntry{mine, other}, headSHA, 7, lpSubj("9002"), lpAdopted, nil); err == nil {
		t.Fatal("this PR's failed run was masked by another PR's success")
	}
	// The same success, bound to this PR, passes.
	if a, err := checkLifecyclePreflight(body, files, []rollupEntry{lpRun(ok)}, headSHA, 7, lpSubj(), lpAdopted, nil); err != nil || !a {
		t.Fatalf("bound success refused: %v", err)
	}
}

// regression: #4139
// S6: a run whose subject cannot be proven is could-not-check, never skipped into a pass.
func TestLifecycleUnboundRunRefused(t *testing.T) {
	ok := lpRun(rollupEntry{Status: "completed", Conclusion: "success"})
	noID := ok
	noID.RunID = ""
	sub := func(s deskkit.WorkflowRunSubject, err error) lifecycleSubjectRead {
		return func(string) (*deskkit.WorkflowRunSubject, error) { return &s, err }
	}
	good := deskkit.WorkflowRunSubject{Event: "pull_request", Path: lifecycleWorkflowFile, DisplayTitle: lifecycleRunTitle(7), HeadSHA: headSHA}
	other := good
	other.Path = ".github/workflows/other.yml"
	push := good
	push.Event = "push"
	moved := good
	moved.HeadSHA = "b" + headSHA[1:]
	for _, tc := range []struct {
		name  string
		c     rollupEntry
		subj  lifecycleSubjectRead
		wants string
	}{
		{"no run id", noID, lpSubj(), "no workflow run"},
		{"no subject read", ok, nil, "cannot read which change"},
		{"read fails", ok, sub(good, fmt.Errorf("offline")), "could not be read"},
		{"other workflow", ok, sub(other, nil), "not " + lifecycleWorkflowFile},
		{"push event", ok, sub(push, nil), "on pull_request"},
		{"other head", ok, sub(moved, nil), "not at the head"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkLifecyclePreflight("Brief: example/01\n", []fileInfo{{Path: "code.go"}}, []rollupEntry{tc.c}, headSHA, 7, tc.subj, lpAdopted, nil)
			if err == nil || !strings.Contains(err.Error(), tc.wants) {
				t.Fatalf("err=%v, want %q", err, tc.wants)
			}
		})
	}
}

// regression: #4139
// S6, end to end: the forge serves a success at this head whose workflow run is titled for
// another PR; the flip refuses and mutates nothing.
func TestDeliveryOtherPRRunNoFlip(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	s.pr.Body = "Brief: example-stream/15\n"
	s.requiredChecks = []string{condLifecyclePreflight}
	s.rollup = append(s.rollup, lpRun(rollupEntry{Status: "completed", Conclusion: "success"}))
	s.runSubjects = map[string]deskkit.WorkflowRunSubject{"9001": {Event: "pull_request",
		Path: lifecycleWorkflowFile, DisplayTitle: lifecycleRunTitle(8), HeadSHA: headSHA}}
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	out := captureStderr(t, func() {
		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
			t.Fatalf("rc=%d", rc)
		}
	})
	if !strings.Contains(out, "judged another PR") || len(s.mutated()) > 0 || !s.saw("GET", "/actions/runs/9001") {
		t.Fatalf("out=%s mutated=%v", out, s.mutated())
	}
}
