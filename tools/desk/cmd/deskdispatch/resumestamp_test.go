package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// #8122. A resume dispatch (a worker kit with --pr: a fix round on an open change) re-stamped
// the change's authoring pair with the fix-round selection. On a change that names a
// Worker-Attestation: record the pair then disagreed with the record, and the ready flip
// refused it until a coordinator re-ran --stamp-only. Authorship is the attested original:
// the resume dispatch leaves the pair alone, on every authoring kit.

const (
	rsAuthorModel = "authored-model:gpt-6.2-astra"
	rsAuthorTier  = "authored-tier:strong"
)

// plantAttestedAuthor puts the original author's dispatcher-applied pair and the change's
// attestation line on the fixture change.
func plantAttestedAuthor(t *testing.T, gh *ghStampServer, body string) {
	t.Helper()
	d := dispatcherAppLogin(t)
	gh.labels = []string{rsAuthorModel, rsAuthorTier}
	gh.timeline = []ghStampEvt{labeled(rsAuthorModel, d), labeled(rsAuthorTier, d)}
	gh.prBody = body
}

// regression: #8122
// regression: #9174
func TestResumeKeepsAttestedAuthor(t *testing.T) {
	line := "Worker-Attestation: " + allowedRepo + "#41 run=" + workerRun
	for name, tc := range map[string]struct {
		body  string
		extra []string
	}{
		"worker":                 {body: "Summary\n\n" + line},
		"worker-objective":       {body: line, extra: []string{"--kit", "worker-objective"}},
		"unreadable attestation": {body: line + "\n" + line},
	} {
		t.Run(name, func(t *testing.T) {
			s := &stub{}
			_, root := s.installGitHub(t)
			plantScripts(t, root)
			s.replies = happyReplies(t.TempDir())
			gh := installGHStamp(t)
			plantAttestedAuthor(t, gh, tc.body)
			reads := stubWorkerRead(t, workerReceiptFixture("gpt-6.2-astra"), nil)

			if rc := run(stampArgs(t, root, tc.extra...)); rc != deskkit.ExitOK {
				t.Fatalf("resume dispatch rc=%d, want 0", rc)
			}
			if gh.wrote() {
				t.Errorf("the resume dispatch wrote labels on an attested change: %+v", gh.requests)
			}
			for _, l := range []string{rsAuthorModel, rsAuthorTier} {
				if gh.removed(l) {
					t.Errorf("the resume dispatch removed the attested %s: %+v", l, gh.requests)
				}
			}
			for _, l := range gh.labels {
				if strings.HasPrefix(l, deskkit.AuthoredModelPrefix) && l != rsAuthorModel {
					t.Errorf("a fix-round authored-model label is on the change: %v", gh.labels)
				}
			}
			if *reads != 0 {
				t.Errorf("the resume hold read the attestation record %d times; it never needs to", *reads)
			}
		})
	}
}

// The hold is scoped to attested changes: a resume onto a change that names no record keeps
// the existing re-stamp (#2760 pins it too), so the hold cannot hide a missing stamp.
//
// regression: #8122
// regression: #9174
func TestResumeStampsUnattested(t *testing.T) {
	s := &stub{}
	_, root := s.installGitHub(t)
	plantScripts(t, root)
	s.replies = happyReplies(t.TempDir())
	gh := installGHStamp(t)
	gh.prBody = "Summary"

	if rc := run(stampArgs(t, root)); rc != deskkit.ExitOK {
		t.Fatalf("resume dispatch rc=%d, want 0", rc)
	}
	if !labelsPresent(gh.labels, []string{"authored-model:example-model-1", "authored-tier:strong"}) {
		t.Errorf("an unattested change was left unstamped: %v", gh.labels)
	}
}

// The unit seam: --stamp-only and the dispatch-pair kits never take the hold.
func TestResumeHoldScope(t *testing.T) {
	ch := &deskkit.PullRequest{Body: "Worker-Attestation: " + allowedRepo + "#41 run=" + workerRun}
	base := dispatchOpts{kit: "worker", pr: 77, model: "example-model-1", tier: "strong"}
	if _, ok := attestedResumeHold(base, allowedRepo, ch); !ok {
		t.Errorf("a worker resume onto an attested change was not held")
	}
	only := base
	only.stampOnly = true
	if _, ok := attestedResumeHold(only, allowedRepo, ch); ok {
		t.Errorf("--stamp-only was held; it is the bound writer and must reach the record check")
	}
	for _, kit := range []string{"review", "verifier"} {
		k := base
		k.kit = kit
		if _, ok := attestedResumeHold(k, allowedRepo, ch); ok {
			t.Errorf("kit %s was held; its dispatched-* pair is not the authoring pair", kit)
		}
	}
}
