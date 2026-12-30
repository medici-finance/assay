package main

// `deskpost ready`'s post-flip backstop (medici-finance/assay#6242): right after the flip it
// reads the forge's merge state and, when the forge reports DIRTY, returns the PR to draft with
// one comment and a non-zero exit. GitHub computes BLOCKED for the reading identity, so a
// non-draft BLOCKED is judged by the merge requirements every reader sees alike: any unmet or
// unreadable one reverts, and all met stays ready as could-not-check (#6508 option 2). Ruling:
// https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// fakeBackstopClock swaps the backstop's clock and sleep for a fake one that advances only
// when the backstop sleeps, so the 30s bound runs instantly.
func fakeBackstopClock(t *testing.T) {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	oldNow, oldSleep := backstopNow, backstopSleep
	backstopNow = func() time.Time { return now }
	backstopSleep = func(d time.Duration) { now = now.Add(d) }
	t.Cleanup(func() { backstopNow, backstopSleep = oldNow, oldSleep })
}

// readyWith runs a green `ready` whose post-flip reads serve states.
func readyWith(t *testing.T, convertFail bool, states ...string) (*fakeGH, int, *bytes.Buffer) {
	t.Helper()
	fakeBackstopClock(t)
	f, errBuf := setupFake(t)
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.status = greenStatus()
	f.mergeStates = states
	f.convertFail = convertFail
	return f, run(readyArgs(exampleRepo)), errBuf
}

func bodies(f *fakeGH) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.issueComments {
		b, _ := c["body"].(string)
		out = append(out, b)
	}
	return out
}

func assertReadyReverted(t *testing.T, f *fakeGH, code int, errBuf *bytes.Buffer, state string) {
	t.Helper()
	if code != deskkit.ExitRefused {
		t.Fatalf("ready exit = %d, want %d (the flip was reverted)\n%s", code, deskkit.ExitRefused, errBuf)
	}
	if f.flips != 1 || f.converts != 1 {
		t.Fatalf("flips=%d converts=%d, want the flip then exactly ONE convertPullRequestToDraft", f.flips, f.converts)
	}
	cs := bodies(f)
	if len(cs) != 1 || !strings.Contains(cs[0], state) || !strings.Contains(cs[0], testHead) {
		t.Errorf("comments = %q, want ONE naming %s and the head %s", cs, state, testHead)
	}
	if !strings.Contains(errBuf.String(), "reverted because the forge disagrees") {
		t.Errorf("stderr does not say the flip was reverted because the forge disagrees:\n%s", errBuf)
	}
	if e := lastAudit(t); e.Result != deskkit.ResultRefused {
		t.Errorf("audit result = %q, want %q", e.Result, deskkit.ResultRefused)
	}
}

// mergeReqJSON answers the merge-requirement read at head: each check is {name, result}, every
// one required by a ruleset, and a result of "" means no run of it reported.
func mergeReqJSON(t *testing.T, head, mergeable, review string, checks ...[2]string) string {
	t.Helper()
	req, runs := []any{}, []any{}
	for _, c := range checks {
		req = append(req, map[string]any{"context": c[0]})
		if c[1] != "" {
			runs = append(runs, map[string]any{"__typename": "CheckRun", "name": c[0], "status": "COMPLETED",
				"conclusion": c[1], "startedAt": "2026-01-01T00:00:00Z", "isRequired": true})
		}
	}
	var rd any
	if review != "" {
		rd = review
	}
	b, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"mergeable": mergeable, "reviewDecision": rd, "headRefOid": head,
		"baseRef": map[string]any{"branchProtectionRule": nil, "rules": map[string]any{"totalCount": 1, "nodes": []any{
			map[string]any{"type": "REQUIRED_STATUS_CHECKS", "parameters": map[string]any{"requiredStatusChecks": req}}}}},
		"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"oid": head,
			"statusCheckRollup": map[string]any{"contexts": map[string]any{"totalCount": len(runs), "nodes": runs}}}}}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// readyBlocked runs a green `ready` whose post-flip read is a non-draft BLOCKED and whose
// merge-requirement read answers reqJSON ("" answers 502).
func readyBlocked(t *testing.T, reqJSON string) (*fakeGH, int, *bytes.Buffer) {
	t.Helper()
	fakeBackstopClock(t)
	f, errBuf := setupFake(t)
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.status = greenStatus()
	f.mergeStates = []string{"blocked"}
	f.mergeReqJSON = reqJSON
	return f, run(readyArgs(exampleRepo)), errBuf
}

func assertReadyBlockedReverted(t *testing.T, f *fakeGH, code int, errBuf *bytes.Buffer, want string) {
	t.Helper()
	assertReadyReverted(t, f, code, errBuf, "BLOCKED")
	if cs := bodies(f); len(cs) == 1 && (!strings.Contains(cs[0], "Requirement not met: ") || !strings.Contains(cs[0], want)) {
		t.Errorf("comment = %q, want it to name the unmet requirement %q", cs[0], want)
	}
	if f.mergeReqReads != 1 {
		t.Errorf("merge requirements read %d time(s), want 1", f.mergeReqReads)
	}
}

// A non-draft BLOCKED read with a requirement unmet still reverts (#6242): here the review the
// base branch requires is missing. GitHub computes BLOCKED for the reading identity, so
// `ready` judges it by the requirements every reader sees alike (#6508 option 2).
//
// regression: #6242
func TestReadyBackstopBlocked(t *testing.T) {
	f, code, errBuf := readyBlocked(t, mergeReqJSON(t, testHead, "MERGEABLE", "REVIEW_REQUIRED", [2]string{"build-test", "SUCCESS"}))
	assertReadyBlockedReverted(t, f, code, errBuf, "REVIEW_REQUIRED")
}

// regression: #6508
func TestReadyBlockedCheckUnmet(t *testing.T) {
	for want, check := range map[string][2]string{
		"build-test is FAILURE":       {"build-test", "FAILURE"},
		"build-test has not reported": {"build-test", ""},
	} {
		t.Run(want, func(t *testing.T) {
			f, code, errBuf := readyBlocked(t, mergeReqJSON(t, testHead, "MERGEABLE", "APPROVED", check))
			assertReadyBlockedReverted(t, f, code, errBuf, want)
		})
	}
}

// regression: #6508
func TestReadyBlockedConflict(t *testing.T) {
	f, code, errBuf := readyBlocked(t, mergeReqJSON(t, testHead, "CONFLICTING", "APPROVED", [2]string{"build-test", "SUCCESS"}))
	assertReadyBlockedReverted(t, f, code, errBuf, "merge conflict")
}

// An unreadable requirement reverts: `ready` never fails open (#6508).
//
// regression: #6508
func TestReadyBlockedReqUnread(t *testing.T) {
	f, code, errBuf := readyBlocked(t, "")
	assertReadyBlockedReverted(t, f, code, errBuf, "could not be read")
}

// pushClosedJSON answers the push-restriction read: a list of who may push that does not name
// the reading App.
const pushClosedJSON = `{"data":{"viewer":{"login":"assay-reviewer-app[bot]"},"repository":{"pullRequest":{"baseRef":` +
	`{"branchProtectionRule":{"restrictsPushes":true,"pushAllowances":{"totalCount":1,"nodes":[{"actor":` +
	`{"__typename":"User"}}]}}}}}}}`

// Every requirement met and the list of who may push read without this App on it: the PR stays
// ready, stderr says why the forge reports BLOCKED, and nothing is posted.
func TestReadyBlockedExplained(t *testing.T) {
	fakeBackstopClock(t)
	f, errBuf := setupFake(t)
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.status = greenStatus()
	f.mergeStates = []string{"blocked"}
	f.mergeReqJSON = mergeReqJSON(t, testHead, "MERGEABLE", "APPROVED", [2]string{"build-test", "SUCCESS"})
	f.pushJSON = pushClosedJSON
	code := run(readyArgs(exampleRepo))
	if code != 0 || f.flips != 1 || f.converts != 0 || len(bodies(f)) != 0 {
		t.Fatalf("exit=%d flips=%d converts=%d comments=%q, want 0/1/0/none\n%s", code, f.flips, f.converts, bodies(f), errBuf)
	}
	if !strings.Contains(errBuf.String(), "not on the base branch's list of who may push") {
		t.Errorf("stderr does not say why the forge reports BLOCKED:\n%s", errBuf)
	}
}

// Every requirement met and the push restriction unread: the PR stays ready with one plain
// comment (#6508).
//
// regression: #6508
func TestReadyBlockedAllMet(t *testing.T) {
	f, code, errBuf := readyBlocked(t, mergeReqJSON(t, testHead, "MERGEABLE", "APPROVED", [2]string{"build-test", "SUCCESS"}))
	if code != 0 || f.converts != 0 || f.mergeReads != 1 || f.mergeReqReads != 1 {
		t.Fatalf("exit=%d converts=%d reads=%d reqReads=%d, want 0/0/1/1: every requirement is met\n%s",
			code, f.converts, f.mergeReads, f.mergeReqReads, errBuf)
	}
	cs := bodies(f)
	if len(cs) != 1 || !strings.HasPrefix(cs[0], "Ready to merge at head ") {
		t.Errorf("comments = %q, want ONE plain ready comment", cs)
	}
	if !strings.Contains(errBuf.String(), "could-not-verify") {
		t.Errorf("no could-not-verify notice on stderr:\n%s", errBuf)
	}
}

// regression: #6242
func TestReadyBackstopDirty(t *testing.T) {
	f, code, errBuf := readyWith(t, false, "dirty")
	assertReadyReverted(t, f, code, errBuf, "DIRTY")
}

// regression: #6242
func TestReadyBackstopClean(t *testing.T) {
	f, code, errBuf := readyWith(t, false, "clean")
	if code != 0 || f.converts != 0 || len(bodies(f)) != 0 {
		t.Fatalf("exit=%d converts=%d comments=%q, want 0/0/none\n%s", code, f.converts, bodies(f), errBuf)
	}
	if f.mergeReads != 1 {
		t.Errorf("merge state read %d time(s) after the flip, want 1", f.mergeReads)
	}
}

// Every pass state leaves the PR ready.
func TestReadyBackstopPassStates(t *testing.T) {
	for _, st := range []string{"has_hooks", "unstable", "behind"} {
		t.Run(st, func(t *testing.T) {
			f, code, errBuf := readyWith(t, false, st)
			if code != 0 || f.converts != 0 || len(bodies(f)) != 0 {
				t.Fatalf("exit=%d converts=%d comments=%q, want 0/0/none\n%s", code, f.converts, bodies(f), errBuf)
			}
		})
	}
}

// regression: #6242
func TestReadyBackstopUnknown(t *testing.T) {
	f, code, errBuf := readyWith(t, false, "unknown")
	if code != 0 || f.converts != 0 {
		t.Fatalf("exit=%d converts=%d, want 0/0: UNKNOWN at the deadline leaves the PR ready\n%s",
			code, f.converts, errBuf)
	}
	cs := bodies(f)
	if len(cs) != 1 || !strings.Contains(cs[0], "Could not check") {
		t.Errorf("comments = %q, want ONE could-not-check comment", cs)
	}
	if !strings.Contains(errBuf.String(), "could-not-verify") {
		t.Errorf("no could-not-verify notice on stderr:\n%s", errBuf)
	}
	if f.mergeReads != 11 {
		t.Errorf("merge state read %d times inside the 30s bound, want 11", f.mergeReads)
	}
}

// regression: #6242
func TestReadyBackstopUnknownClean(t *testing.T) {
	f, code, errBuf := readyWith(t, false, "unknown", "unknown", "clean")
	if code != 0 || f.converts != 0 || len(bodies(f)) != 0 {
		t.Fatalf("exit=%d converts=%d comments=%q, want 0/0/none\n%s", code, f.converts, bodies(f), errBuf)
	}
	if f.mergeReads != 3 {
		t.Errorf("merge state read %d times, want 3 (re-read while UNKNOWN)", f.mergeReads)
	}
}

// regression: #6242
func TestReadyBackstopConvertFail(t *testing.T) {
	f, code, errBuf := readyWith(t, true, "dirty")
	if code != deskkit.ExitUnverifiable {
		t.Fatalf("ready exit = %d, want %d: a failed revert is loud and non-zero\n%s",
			code, deskkit.ExitUnverifiable, errBuf)
	}
	if f.converts != 1 {
		t.Errorf("convertPullRequestToDraft sent %d time(s), want exactly 1 — never retried", f.converts)
	}
	if !strings.Contains(errBuf.String(), "NOT reverted") {
		t.Errorf("stderr does not say the flip was NOT reverted:\n%s", errBuf)
	}
}

// GitHub reports a draft as BLOCKED, so a post-flip read that still shows the PR as a draft is
// settling: (BLOCKED, draft) then (CLEAN, not draft) stays ready, silently (#6253 review F1).
//
// regression: #6242
func TestReadyDraftBlockedSettles(t *testing.T) {
	fakeBackstopClock(t)
	f, errBuf := setupFake(t)
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.status = greenStatus()
	f.mergeStates = []string{"blocked", "clean"}
	f.mergeDrafts = []bool{true, false}
	code := run(readyArgs(exampleRepo))
	if code != 0 || f.converts != 0 || len(bodies(f)) != 0 {
		t.Fatalf("exit=%d converts=%d comments=%q, want 0/0/none: a draft read is not a revert\n%s",
			code, f.converts, bodies(f), errBuf)
	}
	if f.mergeReads != 2 {
		t.Errorf("merge state read %d times, want 2 (re-read while still a draft)", f.mergeReads)
	}
}

// (BLOCKED, draft) through the whole bound ends could-not-check, like UNKNOWN: never a revert.
//
// regression: #6242
func TestReadyDraftAtDeadline(t *testing.T) {
	fakeBackstopClock(t)
	f, errBuf := setupFake(t)
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.status = greenStatus()
	f.mergeStates = []string{"blocked"}
	f.mergeDrafts = []bool{true}
	code := run(readyArgs(exampleRepo))
	if code != 0 || f.converts != 0 {
		t.Fatalf("exit=%d converts=%d, want 0/0: still a draft at the deadline is not a revert\n%s",
			code, f.converts, errBuf)
	}
	cs := bodies(f)
	if len(cs) != 1 || !strings.Contains(cs[0], "Could not check") || f.mergeReads != 11 {
		t.Errorf("comments=%q reads=%d, want ONE could-not-check comment after 11 reads", cs, f.mergeReads)
	}
	if !strings.Contains(errBuf.String(), "could-not-verify") {
		t.Errorf("no could-not-verify notice on stderr:\n%s", errBuf)
	}
}

// withBaseRule adds base-branch rules to a mergeReqJSON answer: classic replaces the classic
// protection rule when non-nil, and each rule is appended to the ruleset rule nodes.
func withBaseRule(t *testing.T, raw string, classic map[string]any, rules ...any) string {
	t.Helper()
	var w map[string]any
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatal(err)
	}
	base := w["data"].(map[string]any)["repository"].(map[string]any)["pullRequest"].(map[string]any)["baseRef"].(map[string]any)
	if classic != nil {
		base["branchProtectionRule"] = classic
	}
	rs := base["rules"].(map[string]any)
	nodes := append(rs["nodes"].([]any), rules...)
	rs["nodes"], rs["totalCount"] = nodes, len(nodes)
	b, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// unevaluatedCases are base-branch rules the requirement read sees but does not evaluate, one
// from each source, keyed by the text the revert comment must carry.
func unevaluatedCases(t *testing.T, met string) map[string]string {
	return map[string]string{
		"a ruleset rule of type MERGE_QUEUE": withBaseRule(t, met, nil,
			map[string]any{"type": "MERGE_QUEUE", "parameters": map[string]any{}}),
		"branch protection's conversation resolution": withBaseRule(t, met,
			map[string]any{"requiredStatusCheckContexts": []string{}, "requiresConversationResolution": true}),
	}
}

// A BLOCKED read whose base branch carries a rule the requirement read sees but does not
// evaluate reverts, from a ruleset and from classic protection alike.
//
// regression: #6509
func TestReadyBlockedRuleUneval(t *testing.T) {
	met := mergeReqJSON(t, testHead, "MERGEABLE", "APPROVED", [2]string{"build-test", "SUCCESS"})
	for want, raw := range unevaluatedCases(t, met) {
		t.Run(want, func(t *testing.T) {
			f, code, errBuf := readyBlocked(t, raw)
			assertReadyBlockedReverted(t, f, code, errBuf, want)
		})
	}
}
