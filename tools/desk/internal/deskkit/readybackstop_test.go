package deskkit

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// backstopRig drives ReadyBackstop with a scripted forge and a fake clock that advances only
// when the backstop sleeps, so the 30s bound runs instantly (#6242).
type backstopRig struct {
	states   []string
	drafts   []bool // the draft flag per read, the last repeating; nil reads "not a draft"
	readErr  error
	convErr  error
	reads    int
	converts int
	comments []string
	now      time.Time
	// req and reqErr answer the Requirements read; noReq leaves the closure nil.
	req      *MergeRequirements
	reqErr   error
	noReq    bool
	reqReads int
}

func (r *backstopRig) run() BackstopOutcome { return r.backstop().Run() }

// backstop builds the rig's ReadyBackstop and starts its clock.
func (r *backstopRig) backstop() ReadyBackstop {
	r.now = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var reqs func() (*MergeRequirements, error)
	if !r.noReq {
		reqs = func() (*MergeRequirements, error) { r.reqReads++; return r.req, r.reqErr }
	}
	return ReadyBackstop{
		Requirements: reqs,
		Repo:         "o/r", Number: 7, HeadSHA: "abc123",
		ReadState: func() (string, bool, error) {
			i := min(r.reads, len(r.states)-1)
			draft := false
			if len(r.drafts) > 0 {
				draft = r.drafts[min(r.reads, len(r.drafts)-1)]
			}
			r.reads++
			return r.states[i], draft, r.readErr
		},
		ConvertToDraft: func() error { r.converts++; return r.convErr },
		Comment:        func(b string) error { r.comments = append(r.comments, b); return nil },
		Deadline:       ReadyBackstopDeadline, Interval: ReadyBackstopInterval,
		Now:   func() time.Time { return r.now },
		Sleep: func(d time.Duration) { r.now = r.now.Add(d) },
	}
}

// regression: #6242
func TestBackstopRevertStates(t *testing.T) {
	for _, st := range []string{"dirty", "DIRTY"} {
		r := &backstopRig{states: []string{st}}
		out := r.run()
		up := strings.ToUpper(st)
		if out.Verdict != BackstopReverted || !IsRefused(out.Err) || r.converts != 1 {
			t.Fatalf("%s: verdict=%s err=%v converts=%d, want reverted/Refused/1", st, out.Verdict, out.Err, r.converts)
		}
		if len(r.comments) != 1 || !strings.Contains(r.comments[0], up) || !strings.Contains(r.comments[0], "abc123") {
			t.Errorf("%s: comments = %q, want ONE naming the state and head", st, r.comments)
		}
		if !strings.Contains(out.Err.Error(), "reverted because the forge disagrees") {
			t.Errorf("%s: err = %v", st, out.Err)
		}
	}
}

// regression: #6242
func TestBackstopPassStates(t *testing.T) {
	for _, st := range ReadyBackstopPasses {
		r := &backstopRig{states: []string{strings.ToLower(st)}}
		out := r.run()
		if out.Verdict != BackstopPass || out.Err != nil || r.converts != 0 || len(r.comments) != 0 || r.reads != 1 {
			t.Errorf("%s: %+v converts=%d comments=%d reads=%d, want a silent pass", st, out, r.converts, len(r.comments), r.reads)
		}
	}
}

// regression: #6242
func TestBackstopUnknownDeadline(t *testing.T) {
	r := &backstopRig{states: []string{"UNKNOWN"}}
	out := r.run()
	if out.Verdict != BackstopUnchecked || out.Err != nil || r.converts != 0 {
		t.Fatalf("%+v converts=%d, want could-not-check, no error, no revert", out, r.converts)
	}
	if len(r.comments) != 1 || !strings.Contains(out.Notice, "could-not-verify") {
		t.Errorf("comments=%q notice=%q", r.comments, out.Notice)
	}
	// 30s at 3s: reads at 0,3,...,30 — the last lands ON the bound, and the next would pass it.
	if r.reads != 11 {
		t.Errorf("reads = %d, want 11 within the 30s bound", r.reads)
	}
}

// regression: #6242
func TestBackstopUnknownThenClean(t *testing.T) {
	r := &backstopRig{states: []string{"UNKNOWN", "DRAFT", "CLEAN"}}
	out := r.run()
	if out.Verdict != BackstopPass || r.reads != 3 || len(r.comments) != 0 {
		t.Errorf("%+v reads=%d comments=%d, want pass after 3 reads, no comment", out, r.reads, len(r.comments))
	}
}

// regression: #6242
func TestBackstopConvertFails(t *testing.T) {
	r := &backstopRig{states: []string{"DIRTY"}, convErr: errors.New("boom")}
	out := r.run()
	if out.Verdict != BackstopRevertFailed || IsRefused(out.Err) || out.Err == nil || r.converts != 1 {
		t.Fatalf("%+v converts=%d, want revert-failed, Unverifiable, exactly one attempt", out, r.converts)
	}
	if !strings.Contains(out.Err.Error(), "NOT reverted") || len(r.comments) != 0 {
		t.Errorf("err=%v comments=%q", out.Err, r.comments)
	}
}

// A failed read, an empty state and an unrecognised state are could-not-check, never a revert.
func TestBackstopUnreadable(t *testing.T) {
	for name, r := range map[string]*backstopRig{
		"read error": {states: []string{"CLEAN"}, readErr: errors.New("503")},
		"empty":      {states: []string{""}},
		"unknown-to": {states: []string{"SOMETHING_NEW"}},
	} {
		out := r.run()
		if out.Verdict != BackstopUnchecked || r.converts != 0 || len(r.comments) != 1 {
			t.Errorf("%s: %+v converts=%d comments=%d", name, out, r.converts, len(r.comments))
		}
	}
}

// GitHub reports a draft as BLOCKED: a read that still shows the change as a draft is settling,
// so (BLOCKED, draft) then (CLEAN, not draft) stays ready with no comment (#6253 review F1).
//
// regression: #6242
func TestBackstopDraftBlockedSettles(t *testing.T) {
	r := &backstopRig{states: []string{"BLOCKED", "CLEAN"}, drafts: []bool{true, false}}
	out := r.run()
	if out.Verdict != BackstopPass || out.Err != nil || r.converts != 0 || len(r.comments) != 0 || r.reads != 2 {
		t.Errorf("%+v reads=%d converts=%d comments=%d, want a silent pass after 2 reads", out, r.reads, r.converts, len(r.comments))
	}
}

// (BLOCKED, draft) through the whole bound is could-not-check, like UNKNOWN, never a revert.
//
// regression: #6242
func TestBackstopDraftAtDeadline(t *testing.T) {
	r := &backstopRig{states: []string{"BLOCKED"}, drafts: []bool{true}}
	out := r.run()
	if out.Verdict != BackstopUnchecked || out.Err != nil || r.converts != 0 || r.reads != 11 {
		t.Fatalf("%+v reads=%d converts=%d, want could-not-check after 11 reads, no revert", out, r.reads, r.converts)
	}
	if len(r.comments) != 1 || !strings.Contains(r.comments[0], "still read as a draft") {
		t.Errorf("comments = %q, want ONE could-not-check comment naming the draft read", r.comments)
	}
}

// The revert comment carries the hidden marker for its head, matched as an exact line.
//
// regression: #6242
func TestBackstopRevertMarker(t *testing.T) {
	r := &backstopRig{states: []string{"DIRTY"}}
	r.run()
	if len(r.comments) != 1 || !HasReadyBackstopRevert(r.comments[0], "abc123") {
		t.Fatalf("comments = %q, want ONE carrying the marker for abc123", r.comments)
	}
	if HasReadyBackstopRevert(r.comments[0], "def456") || HasReadyBackstopRevert(r.comments[0], "") {
		t.Error("the marker matched another head or an empty head")
	}
	// Both flip verbs read the marker (deskflip since #6253, deskpost ready since #6254, each
	// through NotRevertedHold), so the comment names both as refusing a re-flip.
	body := r.comments[0]
	if !strings.Contains(body, "Neither deskflip nor deskpost ready will flip this head again while that cause holds; "+
		"a fresh read showing it no longer holds, or a new head, clears that.") ||
		strings.Contains(body, "ready verbs") {
		t.Errorf("revert comment = %q, want it to name deskflip and deskpost ready as refusing a re-flip", body)
	}
	inline := "see " + ReadyBackstopRevertMarker("abc123") + " here"
	if HasReadyBackstopRevert(inline, "abc123") {
		t.Error("a marker inside free text matched; only an exact line may")
	}
}

// metRequirements is a read showing every requirement met at the rig's head.
func metRequirements() *MergeRequirements {
	return &MergeRequirements{HeadSHA: "abc123", Mergeable: "MERGEABLE", ReviewDecision: "APPROVED", Complete: true,
		Required: []RequiredContext{{Name: "build-test", State: "SUCCESS"}}}
}

// A non-draft BLOCKED is judged by the requirements every reader sees alike. Each unmet one
// reverts, exactly as DIRTY does, and the comment names it (#6508 option 2).
//
// regression: #6508
func TestBackstopBlockedReqUnmet(t *testing.T) {
	// "mergeable unset" is a verdict the forge does not serve: UNKNOWN is re-read, never judged at
	// once (#7096, readybackstop_latch_test.go).
	cases := map[string]struct {
		edit func(*MergeRequirements)
		want string
	}{
		"conflicting":     {func(m *MergeRequirements) { m.Mergeable = "CONFLICTING" }, "merge conflict"},
		"mergeable unset": {func(m *MergeRequirements) { m.Mergeable = "" }, "has not computed"},
		"no approval":     {func(m *MergeRequirements) { m.ReviewDecision = "REVIEW_REQUIRED" }, "REVIEW_REQUIRED"},
		"changes asked":   {func(m *MergeRequirements) { m.ReviewDecision = "CHANGES_REQUESTED" }, "CHANGES_REQUESTED"},
		"check failed":    {func(m *MergeRequirements) { m.Required[0].State = "FAILURE" }, "build-test is FAILURE"},
		"check pending":   {func(m *MergeRequirements) { m.Required[0].State = "IN_PROGRESS" }, "build-test is IN_PROGRESS"},
		"check absent":    {func(m *MergeRequirements) { m.Required[0].State = "ABSENT" }, "build-test has not reported"},
		"rollup partial":  {func(m *MergeRequirements) { m.Complete = false }, "may be missing"},
		"other head":      {func(m *MergeRequirements) { m.HeadSHA = "fff999" }, "fff999"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := metRequirements()
			c.edit(m)
			r := &backstopRig{states: []string{"blocked"}, req: m}
			out := r.run()
			if out.Verdict != BackstopReverted || !IsRefused(out.Err) || r.converts != 1 || r.reqReads != 1 {
				t.Fatalf("%+v converts=%d reqReads=%d, want reverted/Refused after ONE requirement read", out, r.converts, r.reqReads)
			}
			if len(r.comments) != 1 || !strings.Contains(r.comments[0], "BLOCKED") ||
				!strings.Contains(r.comments[0], readyBackstopUnmetLead) || !strings.Contains(r.comments[0], c.want) ||
				!HasReadyBackstopRevert(r.comments[0], "abc123") {
				t.Errorf("comments = %q, want ONE revert naming BLOCKED and %q", r.comments, c.want)
			}
			if !strings.Contains(out.Err.Error(), c.want) {
				t.Errorf("err = %v, want it to name %q", out.Err, c.want)
			}
		})
	}
}

// A requirement read that fails, or a backend that serves none, reverts: never fails open.
//
// regression: #6508
func TestBackstopBlockedReqUnread(t *testing.T) {
	for name, r := range map[string]*backstopRig{
		"read error":              {states: []string{"blocked"}, reqErr: errors.New("graphql 502")},
		"nil read":                {states: []string{"blocked"}},
		"no requirements closure": {states: []string{"blocked"}, noReq: true},
	} {
		t.Run(name, func(t *testing.T) {
			out := r.run()
			if out.Verdict != BackstopReverted || r.converts != 1 {
				t.Fatalf("%+v converts=%d, want reverted: an unreadable requirement is unmet", out, r.converts)
			}
			if len(r.comments) != 1 || !strings.Contains(r.comments[0], "could not be read") {
				t.Errorf("comments = %q, want ONE revert saying the requirements could not be read", r.comments)
			}
		})
	}
}

// With every requirement met and the base branch's push restriction unread, a non-draft BLOCKED
// leaves the change ready with one short comment a person can act on, never a revert marker. The
// comment carries none of the check's own words; the notice keeps the detail (#6508).
//
// regression: #6508
func TestBackstopBlockedAllMet(t *testing.T) {
	refused := metRequirements()
	refused.PushUnread = "Resource not accessible"
	for _, m := range []*MergeRequirements{metRequirements(), refused,
		{HeadSHA: "abc123", Mergeable: "MERGEABLE", Complete: true}} {
		r := &backstopRig{states: []string{"blocked"}, req: m}
		out := r.run()
		if out.Verdict != BackstopUnchecked || out.Err != nil || r.converts != 0 || r.reads != 1 || r.reqReads != 1 {
			t.Fatalf("%+v converts=%d reads=%d, want could-not-check, no revert", out, r.converts, r.reads)
		}
		const want = "Ready to merge at head `abc123`: there is no merge conflict, and the required reviews and checks " +
			"have passed. GitHub shows it as blocked to this app, most likely because the app itself may not merge " +
			"here. If GitHub shows it as blocked to you too, the merge box says why."
		if len(r.comments) != 1 || r.comments[0] != want {
			t.Errorf("comments = %q, want ONE: %q", r.comments, want)
		}
		if !strings.Contains(out.Notice, "could-not-verify") || !strings.Contains(out.Notice, "BLOCKED") ||
			!strings.Contains(out.Notice, m.PushUnread) {
			t.Errorf("notice = %q, want could-not-verify naming BLOCKED and %q", out.Notice, m.PushUnread)
		}
	}
}

// A base branch whose list of who may push does not name this App explains BLOCKED: nothing is
// posted, and the outcome is otherwise the one of an unread list.
func TestBackstopBlockedExplained(t *testing.T) {
	m := metRequirements()
	m.Push = ReaderPushClosed
	r := &backstopRig{states: []string{"blocked"}, req: m}
	out := r.run()
	if out.Verdict != BackstopUnchecked || out.Err != nil || r.converts != 0 || r.reads != 1 || r.reqReads != 1 {
		t.Fatalf("%+v converts=%d reads=%d, want could-not-check, no revert", out, r.converts, r.reads)
	}
	if len(r.comments) != 0 {
		t.Errorf("comments = %q, want none: the App's own missing push right explains BLOCKED", r.comments)
	}
	if !strings.Contains(out.Notice, "o/r#7 stays ready") || !strings.Contains(out.Notice, "BLOCKED") ||
		!strings.Contains(out.Notice, "not on the base branch's list") {
		t.Errorf("notice = %q, want it to name the change, the state and the explanation", out.Notice)
	}
}

// A base branch that lets this App push leaves BLOCKED unexplained: the comment says so and never
// calls the change ready to merge.
func TestBackstopBlockedUnexplained(t *testing.T) {
	m := metRequirements()
	m.Push = ReaderPushOpen
	r := &backstopRig{states: []string{"blocked"}, req: m}
	out := r.run()
	if out.Verdict != BackstopUnchecked || out.Err != nil || r.converts != 0 {
		t.Fatalf("%+v converts=%d, want could-not-check, no revert", out, r.converts)
	}
	if len(r.comments) != 1 || !strings.Contains(r.comments[0], "nothing the check reads explains it") ||
		strings.Contains(r.comments[0], "Ready to merge") || HasReadyBackstopRevert(r.comments[0], "abc123") {
		t.Errorf("comments = %q, want ONE saying that nothing explains BLOCKED", r.comments)
	}
}

// Whatever the push restriction says, a requirement that is unmet, unknown or unread is named in
// a comment, and no comment calls the change ready to merge.
func TestBackstopNeverReadyOnUnmet(t *testing.T) {
	cases := map[string]struct {
		edit func(*MergeRequirements)
		want string
	}{
		"conflict":        {func(m *MergeRequirements) { m.Mergeable = "CONFLICTING" }, "merge conflict"},
		"conflict unread": {func(m *MergeRequirements) { m.Mergeable = "UNKNOWN" }, "merge conflict (mergeable UNKNOWN)"},
		"no review":       {func(m *MergeRequirements) { m.ReviewDecision = "REVIEW_REQUIRED" }, "REVIEW_REQUIRED"},
		"check red":       {func(m *MergeRequirements) { m.Required[0].State = "FAILURE" }, "build-test is FAILURE"},
		"check pending":   {func(m *MergeRequirements) { m.Required[0].State = "QUEUED" }, "build-test is QUEUED"},
		"check absent":    {func(m *MergeRequirements) { m.Required[0].State = "ABSENT" }, "build-test has not reported"},
		"partial read":    {func(m *MergeRequirements) { m.Complete = false }, "may be missing"},
		"unjudged rule":   {func(m *MergeRequirements) { m.Unevaluated = []string{"a ruleset rule of type MERGE_QUEUE"} }, "MERGE_QUEUE"},
	}
	for name, c := range cases {
		for _, push := range []ReaderPush{ReaderPushUnread, ReaderPushClosed, ReaderPushOpen} {
			m := metRequirements()
			m.Push = push
			c.edit(m)
			r := &backstopRig{states: []string{"blocked"}, req: m}
			r.run()
			if len(r.comments) != 1 || !strings.Contains(r.comments[0], c.want) || strings.Contains(r.comments[0], "Ready to merge") {
				t.Errorf("%s, push %q: comments = %q, want ONE naming %q and not calling it ready", name, push, r.comments, c.want)
			}
		}
	}
}

// The requirement read serves BLOCKED alone: a DIRTY, CLEAN or draft read never makes it.
func TestBackstopReqReadOnBlocked(t *testing.T) {
	for _, r := range []*backstopRig{{states: []string{"dirty"}}, {states: []string{"clean"}},
		{states: []string{"blocked"}, drafts: []bool{true}}} {
		r.run()
		if r.reqReads != 0 {
			t.Errorf("states=%v drafts=%v: requirements read %d time(s), want 0", r.states, r.drafts, r.reqReads)
		}
	}
}

// A revert comment an earlier release posted on a BLOCKED read alone records a viewer-relative
// state, so it never holds its head out of ready (the next flip judges the requirements); a
// BLOCKED revert naming an unmet requirement, a DIRTY one, or one naming no state does.
//
// regression: #6508
func TestRevertMarkerBlockedLapses(t *testing.T) {
	withRoster(t, forgeRoster("reviewer=github:assay-reviewer-app:300000004", nil))
	bot := "assay-reviewer-app[bot]"
	legacy := func(state string) Comment {
		c := Comment{Body: "Returned to draft by the post-flip check: right after this change was marked ready, " +
			"the forge reported its merge state as `" + state + "` at head `abc123`.\n\n" + ReadyBackstopRevertMarker("abc123")}
		c.Author.Login = bot
		return c
	}
	if c, ok := FindReadyBackstopRevert([]Comment{legacy("BLOCKED")}, "abc123"); ok {
		t.Errorf("a BLOCKED revert held the head: %q", c.Body)
	}
	if _, ok := FindReadyBackstopRevert([]Comment{legacy("BLOCKED"), legacy("DIRTY")}, "abc123"); !ok {
		t.Error("a DIRTY revert did not hold the head")
	}
	named := Comment{Body: readyBackstopRevertBody("BLOCKED", "abc123", []string{"the review decision is REVIEW_REQUIRED"}, []string{RevertCauseReview})}
	named.Author.Login = bot
	if _, ok := FindReadyBackstopRevert([]Comment{named}, "abc123"); !ok {
		t.Error("a BLOCKED revert naming an unmet requirement did not hold the head")
	}
	bare := Comment{Body: ReadyBackstopRevertMarker("abc123")}
	bare.Author.Login = bot
	if _, ok := FindReadyBackstopRevert([]Comment{bare}, "abc123"); !ok {
		t.Error("a revert naming no state did not hold the head")
	}
}
