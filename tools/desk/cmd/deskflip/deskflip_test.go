package main

// deskflip_test.go — the verb's behavioural suite, driven through the RECORDING HTTP
// TRANSPORT in harness_test.go.
//
// THE 1:1 MAP from the retired `gh`-argv assertions to their successors on the recorder.
// Every argv assertion this file used to make has a named successor below; none was dropped,
// and each successor checks at least as much as its predecessor did:
//
//	ran("pr ready 7")                → flipped()           — POST /graphql whose BODY carries
//	                                                         markPullRequestReadyForReview
//	                                                         (the argv form could not see a body)
//	ran("--remove-label X")          → saw(DELETE, "/labels/X")
//	ran("--add-label Y")             → sawBody(POST, "/labels", "Y")
//	ran("/reviews")                  → saw(GET, "/reviews")
//	ran("-q .headRefOid")            → count(GET, "/pulls/7") >= 2 (the re-read is a SECOND
//	                                                         change read on the seam)
//	ran("/files") + "--paginate"     → saw(GET, "/files") with per_page=100&page=N on the query
//	fileReads                        → count(GET, "/files")
//	mutated() over 5 argv verbs      → mutated() over EVERY non-GET request — broader, since it
//	                                                         needs no verb list to keep current
//	GH_TOKEN reaches the child       → every recorded request carries the minted token in its
//	                                                         Authorization header (identity_test.go)
//	gh refuses with no minted token  → the backend refuses to build a client without one, and
//	                                                         issues zero requests (identity_test.go)
//	flipPRGraphQL brace balance      → TestPRStateReadNeedsNoActionsRead (workflowrun_test.go):
//	                                                         the constant is gone, and what it
//	                                                         existed to protect — a PR-state read
//	                                                         that does not need `actions:read` —
//	                                                         is asserted directly

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func TestFlipsWhenEveryConditionHolds(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("flip rc = %d, want 0", rc)
	}
	if !s.flipped() {
		t.Errorf("the ready mutation never ran: %v", s.requests)
	}
	if !s.saw(http.MethodDelete, "/labels/"+labelBeforeFlip) ||
		!s.sawBody(http.MethodPost, "/labels", labelAfterFlip) {
		t.Errorf("the queue labels were not swapped: %v", s.requests)
	}
	// The TOCTOU re-read must happen, and it must happen BEFORE the mutation. On the seam the
	// re-read is a SECOND change read, so the assertion is "at least two change reads precede
	// the mutation". Reads AFTER it are the post-flip backstop's merge-verdict read (#6242).
	flipIdx := -1
	for i, r := range s.requests {
		if r.Method == http.MethodPost && strings.Contains(r.Body, "markPullRequestReadyForReview") {
			flipIdx = i
			break
		}
	}
	reads := 0
	for i := 0; i < flipIdx; i++ {
		if s.requests[i].Method == http.MethodGet && strings.HasSuffix(s.requests[i].Path, "/pulls/7") {
			reads++
		}
	}
	if flipIdx < 0 || reads < 2 {
		t.Errorf("the change was read %d time(s) before the flip at %d — the pre-mutation head re-read is a "+
			"second read", reads, flipIdx)
	}
	if len(s.comments) != 0 {
		t.Errorf("a CLEAN merge state posted a comment: %q", s.comments)
	}
}

// The flip belongs to the role that watched the review.
func TestWrongCallerRoleRefusesBeforeReadingAnything(t *testing.T) {
	s := newStub()
	s.install(t)
	t.Setenv("DESK_LOOP", "worker-desk")

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("wrong role rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if len(s.requests) != 0 {
		t.Errorf("the role gate read forge state before refusing: %v", s.requests)
	}
}

func TestUnsetCallerRoleRefuses(t *testing.T) {
	s := newStub()
	s.install(t)
	t.Setenv("DESK_LOOP", "")
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("unset role rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

// An unrecognised loop name is could-not-check, not "some other role".
func TestUnknownCallerRoleIsUnverifiable(t *testing.T) {
	s := newStub()
	s.install(t)
	t.Setenv("DESK_LOOP", "pr-reveiw-desk")
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unknown role rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
}

// An approval at a DIFFERENT head is STALE — a distinct answer from "no verdict", and the
// refusal must say so.
func TestStaleApprovalRefused(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, "0000000011111111222222223333333344444444")

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("stale approval rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a stale approval still produced mutations: %v", m)
	}
}

func TestNoVerdictRefused(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = nil
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("no verdict rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

// THE FORGERY GUARD. An APPROVED that immediately follows a CHANGES_REQUESTED at the SAME
// head verifies nothing new — there is no new code to verify — so it must not clear the
// standing block. The forge's self-approval block only keys on the PR AUTHOR account and has
// nothing to say about a third-party App re-posting a verdict at an unchanged head.
func TestApprovalOverAStandingBlockAtTheSameHeadIsRefused(t *testing.T) {
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	blocked := reviewInfo{State: "CHANGES_REQUESTED", CommitID: headSHA, Body: "findings", SubmittedAt: "2026-01-01T00:00:00Z"}
	blocked.User.Login = bot
	approved := reviewInfo{State: "APPROVED", CommitID: headSHA, Body: "ok now", SubmittedAt: "2026-01-01T00:00:30Z"}
	approved.User.Login = bot
	s.reviews = []reviewInfo{blocked, approved}

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("same-head re-approval rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a same-head re-approval produced mutations: %v", m)
	}
}

// A SECURITY pass must never satisfy the CORRECTNESS gate. That confusion has exactly one
// fail-open direction, and this is it.
func TestSecurityPassDoesNotSatisfyTheCorrectnessGate(t *testing.T) {
	s := newStub()
	s.install(t)
	sec := reviewInfo{State: "APPROVED", CommitID: headSHA, Body: "Security-Review: pass", SubmittedAt: "2026-01-01T00:00:00Z"}
	sec.User.Login = reviewerBot(t)
	s.reviews = []reviewInfo{sec}

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("security-only verdict rc = %d, want %d — a security pass is not a correctness approval",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations on a security-only verdict: %v", m)
	}
}

func TestRedCheckRefusedAndNamed(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{
		{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
	}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("red check rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations over red CI: %v", m)
	}
}

// Not-yet-green is could-not-verify, never green.
func TestPendingCheckIsUnverifiable(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Name: "test", Status: "IN_PROGRESS"}}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("pending check rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
}

// An EMPTY rollup when the base branch REQUIRES status checks means those checks have not
// reported — not green. The gate keys on the ACTUAL required set (branch protection), not the
// roster ci-tag, so this holds even on a ci-tagged repo: a non-empty required set + absent
// rollup is could-not-verify.
func TestEmptyRollupWithRequiredChecksIsUnverifiable(t *testing.T) {
	s := newStub()
	s.rollup = nil
	s.requiredChecks = []string{"lint", "go-test"} // branch protection requires these
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("empty rollup + required checks rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped with required checks unreported: %v", m)
	}
	if s.reqCheckReads == 0 {
		t.Errorf("the required-status-checks endpoint was never read — the gate did not key on the actual "+
			"required set: %v", s.requests)
	}
}

// The defect fix: a ci-tagged repo whose base branch requires NO status checks (App-authored
// PRs run no CI, nothing is required to merge) must be FLIPPABLE on an absent rollup — the
// absent rollup is everything there will ever be, and GitHub itself would merge it. Before the
// fix this was unflippable forever because the roster ci-tag alone decided "CI required".
func TestEmptyRollupWithNoRequiredChecksIsFlippable(t *testing.T) {
	s := newStub()
	s.rollup = nil
	s.requiredChecks = nil // branch protection requires nothing → endpoint 404s
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("empty rollup + no required checks rc = %d, want %d (the flip must be allowed)",
			rc, deskkit.ExitOK)
	}
	if !s.flipped() {
		t.Errorf("the ready mutation never ran on a repo with no required checks: %v", s.requests)
	}
	if s.reqCheckReads == 0 {
		t.Errorf("the required-status-checks endpoint was never read: %v", s.requests)
	}
}

// Branch protection UNREADABLE (a permission/transport failure) is could-not-check, never
// "nothing required": the flip stays refused. Fail-closed is the whole point of reading the
// real required set rather than assuming.
func TestEmptyRollupWithUnreadableProtectionIsUnverifiable(t *testing.T) {
	s := newStub()
	s.rollup = nil
	s.requiredChecksErr = true // the required-status-checks read 500s
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("empty rollup + unreadable protection rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped despite an unreadable required-check set: %v", m)
	}
}

// The leak-gate three-state contract on the ready-flip decision
// (the forge-neutral leak-gate-shape reference doc): a change whose leak-gate verdict is ABSENT
// is could-not-check, never a pass. The leak-sweep disclosure gate is a required status posted
// OUT OF BAND (a control-based sweep on its own schedule), so a head can carry a fully GREEN
// rollup of every check that ran while the leak-sweep verdict simply never reported. Before the
// fix, evalRollup — which reads only the entries that ARE present — called that rollup green and
// the flip proceeded with the disclosure gate never having run. The flip now cross-checks that
// every branch-protection-required context is PRESENT in the rollup and refuses could-not-check
// when one is missing, extending the empty-rollup arm's three-state contract to a rollup that
// is non-empty but incomplete.
func TestMissingLeakGateIsCouldNotCheck(t *testing.T) {
	s := newStub()
	// Every check that reported is green — but the required leak-sweep verdict is absent.
	s.rollup = []rollupEntry{
		{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		{Context: "changelog-check", State: "SUCCESS"},
	}
	s.requiredChecks = []string{"test", "changelog-check", "leak-sweep"} // branch protection requires the sweep
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("absent leak-gate verdict rc = %d, want %d (could-not-check, never a pass)",
			rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped with the leak-sweep verdict absent from the rollup: %v", m)
	}
	if s.reqCheckReads == 0 {
		t.Errorf("the required-status-checks endpoint was never read on the green path — a green rollup "+
			"missing a required verdict was not cross-checked against the required set: %v", s.requests)
	}
}

// regression: #6198
// The reported head, in the shape the forge actually serves: the legacy required-checks
// endpoint answers 404 because classic protection requires nothing, a RULESET requires
// leak-sweep, build-test and changelog, and the head's workflows were never allowed to run, so
// the rollup holds the one leak-sweep status. Reading the 404 as "nothing required" made
// checks-green pass 1/1 on a head whose build and tests never ran.
func TestLegacy404RulesetMissing(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Context: "leak-sweep", State: "SUCCESS"}}
	s.requiredChecks = nil // legacy endpoint 404s: classic protection requires nothing
	s.rulesBody = `[{"type":"deletion"},{"type":"required_status_checks","parameters":{"required_status_checks":[
		{"context":"leak-sweep"},{"context":"build-test"},{"context":"changelog"}]}}]`
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("ruleset checks never reported rc = %d, want %d (not green)", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped though build-test and changelog never reported: %v", m)
	}
}

// regression: #6198
// The same head when the ruleset half cannot be read: a legacy 404 says only that classic
// protection requires nothing, so the set is of unknown completeness — could-not-check,
// never "nothing required".
func TestRulesReadFailRefuses(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Context: "leak-sweep", State: "SUCCESS"}}
	s.requiredChecks = nil
	s.rulesErr = true
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unreadable rulesets rc = %d, want %d (could-not-check)", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped on a required set whose ruleset half was unread: %v", m)
	}
}

// regression: F-2
// The reported head again, with the ruleset half truncated instead of missing: the legacy
// endpoint 404s, the branch-rules listing is paginated, thirty non-status rules fill page 1
// (with `Link: rel="next"`), and the required_status_checks rule naming build-test and
// changelog is on page 2. A one-page read saw no required context, read that as "nothing
// required", and checks-green passed a head carrying only leak-sweep.
func TestRulesPageTwoMissing(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Context: "leak-sweep", State: "SUCCESS"}}
	s.requiredChecks = nil
	s.rulesPages = []string{
		"[" + strings.TrimSuffix(strings.Repeat(`{"type":"deletion"},`, 30), ",") + "]",
		`[{"type":"required_status_checks","parameters":{"required_status_checks":[
			{"context":"build-test"},{"context":"changelog"}]}}]`,
	}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("page-2 ruleset checks never reported rc = %d, want %d (not green)", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped though build-test and changelog never reported: %v", m)
	}
}

// regression: #6198
// The same class on the 403 (no `administration`) path: rulesets name the out-of-band
// leak-sweep verdict, classic protection requires build and changelog, and only the branch
// read's protection summary shows the classic half. The union catches the absent ones.
func TestClassicChecksMissing(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Context: "leak-sweep", State: "SUCCESS"}}
	s.adminFreeBranch = `{"name":"main","protected":true,"protection":{"enabled":true,
		"required_status_checks":{"enforcement_level":"everyone","contexts":["build-test","changelog"]}}}`
	s.rulesBody = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"leak-sweep"}]}}]`
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("required checks never reported rc = %d, want %d (not green)", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped though build-test and changelog never reported: %v", m)
	}
}

// regression: #6198
// The 403 path when the classic protection's required list cannot be seen at all: the
// branch read carries no protection summary, so the set the rules read gave is a lower bound
// of unknown completeness. That is could-not-check, never a pass.
func TestRulesNoSummaryRefuses(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Context: "leak-sweep", State: "SUCCESS"}}
	s.adminFreeBranch = `{"name":"main","protected":true}`
	s.rulesBody = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"leak-sweep"}]}}]`
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unseen classic protection rc = %d, want %d (could-not-check)", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("flipped on a required set of unknown completeness: %v", m)
	}
}

// The ruleset-only repo still flips on the 403 path: the branch read's required-checks summary
// is present and empty (the observed shape of a ruleset-governed branch: `enabled: true`,
// `enforcement_level: "off"`), so classic protection adds nothing, the rules read IS the whole
// required set, and a present leak-sweep verdict satisfies it.
func TestRulesetOnlyStillFlips(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{{Context: "leak-sweep", State: "SUCCESS"}}
	s.adminFreeBranch = `{"name":"main","protected":true,"protection":{"enabled":true,
		"required_status_checks":{"enforcement_level":"off","contexts":[],"checks":[]}}}`
	s.rulesBody = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"leak-sweep"}]}}]`
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("ruleset-only repo with its verdict present rc = %d, want %d", rc, deskkit.ExitOK)
	}
}

// The legacy-404 ruleset repo flips once every ruleset-required context has reported green:
// the union only refuses an ABSENT required check, never a present one.
func TestLegacy404RulesetFlips(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{
		{Context: "leak-sweep", State: "SUCCESS"},
		{Name: "build-test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		{Name: "changelog", Status: "COMPLETED", Conclusion: "SUCCESS"},
	}
	s.requiredChecks = nil
	s.rulesBody = `[{"type":"required_status_checks","parameters":{"required_status_checks":[
		{"context":"leak-sweep"},{"context":"build-test"},{"context":"changelog"}]}}]`
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("legacy-404 ruleset repo with every check green rc = %d, want %d", rc, deskkit.ExitOK)
	}
}

// The other side of the same contract: a green rollup that DOES carry the leak-sweep verdict
// (and every other required context) still flips — the cross-check refuses only an ABSENT
// required verdict, never a present one, so it does not brick the normal green path.
func TestPresentLeakGateFlips(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{
		{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		{Context: "leak-sweep", State: "SUCCESS"},
	}
	s.requiredChecks = []string{"test", "leak-sweep"}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("green rollup carrying the leak-sweep verdict rc = %d, want %d (the flip must be allowed)",
			rc, deskkit.ExitOK)
	}
	if !s.flipped() {
		t.Errorf("the ready mutation never ran on a PR whose required leak-sweep verdict is present: %v",
			s.requests)
	}
}

// NEW, and a strengthening the transport swap made possible: each CI rollup now carries the
// forge's OWN asserted total, so a rollup that serves fewer entries than the head claims is a
// rollup nobody read in full. That is could-not-check, never green — the same fail-closed
// shape the changed-files reconcile has always had, which the `gh pr view` rollup could not
// express at all.
func TestRollupServingLessThanItAssertsIsUnverifiable(t *testing.T) {
	s := newStub()
	s.checkTotalOverride = 5 // asserts 5 check runs, serves 1
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("truncating rollup rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations over a rollup that was not read in full: %v", m)
	}
}

// The two RFC3339 stamps every latest-run-per-name fixture below is built from. tOld sorts
// before tNew lexicographically, which is also chronologically — the property recencyKey
// relies on.
const (
	tOld = "2026-01-01T00:00:00Z"
	tNew = "2026-01-01T01:00:00Z"
)

// TestSupersededRunDoesNotJamACleanFlip: a check NAME carrying a superseded older run PLUS a
// green LATEST run must not jam the flip. Both live jams observed on this public repo are
// reproduced as table rows — a CANCELLED predecessor (a `changelog` run cancelled by the push
// + pull_request double-trigger) and a stale QUEUED orphan (a `control-sweep` run the same
// double-trigger left queued).
func TestSupersededRunDoesNotJamACleanFlip(t *testing.T) {
	cases := map[string][]rollupEntry{
		// A cancelled predecessor + the re-triggered success, same NAME. The success is newer
		// (later CompletedAt), so it is the latest run and the flip is clean.
		"cancelled-predecessor": {
			{Name: "changelog", Status: "COMPLETED", Conclusion: "CANCELLED", StartedAt: tOld, CompletedAt: tOld},
			{Name: "changelog", Status: "COMPLETED", Conclusion: "SUCCESS", StartedAt: tNew, CompletedAt: tNew},
		},
		// An orphaned queued run carries NO timestamps, so recencyKey sorts it oldest and the
		// completed success is the latest run.
		"stale-queued-orphan": {
			{Name: "control-sweep", Status: "QUEUED"},
			{Name: "control-sweep", Status: "COMPLETED", Conclusion: "SUCCESS", StartedAt: tNew, CompletedAt: tNew},
		},
	}
	for name, rollup := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub()
			s.rollup = rollup
			s.install(t)
			s.reviews = approvalAtHead(t, headSHA)

			if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
				t.Fatalf("superseded run jammed the flip: rc = %d, want 0 — only the LATEST run per name counts", rc)
			}
			if !s.flipped() {
				t.Errorf("the ready mutation never ran: %v", s.requests)
			}
		})
	}
}

// TestLatestRedRunStillRefuses: the reduction must NEVER relax the gate. When the LATEST run
// of a name is red — an older SUCCESS superseded by a newer FAILURE — the flip must still
// refuse.
func TestLatestRedRunStillRefuses(t *testing.T) {
	s := newStub()
	s.rollup = []rollupEntry{
		{Name: "build", Status: "COMPLETED", Conclusion: "SUCCESS", StartedAt: tOld, CompletedAt: tOld},
		{Name: "build", Status: "COMPLETED", Conclusion: "FAILURE", StartedAt: tNew, CompletedAt: tNew},
	}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("a red LATEST run did not refuse: rc = %d, want %d — the reduction must not weaken the gate",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations over a red latest run: %v", m)
	}
}

// TestLatestPerRollupNameReducesByRecency exercises the reducer directly: newest-per-name
// wins, both forge shapes are keyed by their own identity, a stampless run loses, nameless
// entries are never collapsed, and a genuine multi-name set is preserved.
func TestLatestPerRollupNameReducesByRecency(t *testing.T) {
	in := []rollupEntry{
		{Name: "a", Status: "COMPLETED", Conclusion: "FAILURE", CompletedAt: tOld},
		{Name: "a", Status: "COMPLETED", Conclusion: "SUCCESS", CompletedAt: tNew},
		{Name: "b", Status: "QUEUED"}, // stampless
		{Name: "b", Status: "COMPLETED", Conclusion: "SUCCESS", CompletedAt: tNew},
		{Context: "legacy", State: "PENDING", CreatedAt: tOld},
		{Context: "legacy", State: "SUCCESS", CreatedAt: tNew},
		{Status: "COMPLETED", Conclusion: "SUCCESS"}, // nameless
		{Status: "COMPLETED", Conclusion: "FAILURE"}, // nameless — must NOT merge with the above
	}
	got := latestPerRollupName(in)
	// a, b, legacy reduced to one each; the two nameless entries kept standalone → 5.
	if len(got) != 5 {
		t.Fatalf("reduced to %d entries, want 5: %+v", len(got), got)
	}
	byName := map[string]rollupEntry{}
	nameless := 0
	for _, e := range got {
		if e.groupKey() == "" {
			nameless++
			continue
		}
		byName[e.groupKey()] = e
	}
	if byName["a"].Conclusion != "SUCCESS" {
		t.Errorf("name a kept %q, want the newer SUCCESS", byName["a"].Conclusion)
	}
	if byName["b"].Status != "COMPLETED" || byName["b"].Conclusion != "SUCCESS" {
		t.Errorf("name b kept %+v, want the completed SUCCESS over the stampless QUEUED", byName["b"])
	}
	if byName["legacy"].State != "SUCCESS" {
		t.Errorf("context legacy kept %q, want the newer SUCCESS", byName["legacy"].State)
	}
	if nameless != 2 {
		t.Errorf("nameless entries collapsed to %d, want 2 (no identity to reduce by)", nameless)
	}
	// The reduced set is what evalRollup then judges — and it evaluates it UNCHANGED. The set
	// here still carries the standalone nameless FAILURE, so the reduction has not swallowed a
	// real red: the judgement stays ciFail.
	if st := evalRollup(got); st != ciFail {
		t.Errorf("reduced set evaluated to %v, want ciFail — the standalone nameless FAILURE must survive", st)
	}
}

func TestConflictingPRRefused(t *testing.T) {
	s := newStub()
	s.pr.Mergeable = deskkit.MergeableConflicting
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("conflicting rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations on a conflicting PR: %v", m)
	}
}

// UNKNOWN mergeability is the forge saying "not computed yet". Unknown is not mergeable.
func TestUnknownMergeabilityIsUnverifiable(t *testing.T) {
	s := newStub()
	s.pr.Mergeable = deskkit.MergeableUnknown
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unknown mergeability rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
}

// A PUBLIC repo is risk-classed unconditionally — no diff reading required, and no quiet path
// out of the security gate.
func TestPublicRepoNeedsASecurityPassAtHead(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", publicRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("public repo without a security pass rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations on a risk-classed PR with no security verdict: %v", m)
	}
}

func TestPublicRepoFlipsWithASecurityPassAtHead(t *testing.T) {
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	sec := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: pass", SubmittedAt: "2026-01-01T00:01:00Z"}
	sec.User.Login = bot
	s.reviews = append(approvalAtHead(t, headSHA), sec)

	if rc := run([]string{"7", "--repo", publicRepo}); rc != deskkit.ExitOK {
		t.Fatalf("public repo with both artifacts rc = %d, want 0", rc)
	}
	if !s.flipped() {
		t.Error("the flip did not happen with both artifacts at head")
	}
}

// A security pass counts only in a state that stands (deskkit.SecurityPassStateStands).
func TestADismissedSecurityPassIsNone(t *testing.T) {
	s := newStub()
	s.install(t)
	sec := reviewInfo{State: "DISMISSED", CommitID: headSHA, Body: "Security-Review: pass", SubmittedAt: "2026-01-01T00:01:00Z"}
	sec.User.Login = reviewerBot(t)
	s.reviews = append(approvalAtHead(t, headSHA), sec)
	if rc := run([]string{"7", "--repo", publicRepo}); rc != deskkit.ExitRefused || s.flipped() {
		t.Errorf("rc = %d, flipped %v", rc, s.flipped())
	}
}

// A `Security-Review: fail` at head is a deliberate RETRACTION. It blocks EVERY flip,
// risk-classed or not — whether the diff happens to trigger risk classification has nothing to
// do with whether the retraction was made.
func TestSecurityFailAtHeadBlocksEvenOnANonRiskClassedPR(t *testing.T) {
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	fail := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: fail", SubmittedAt: "2026-01-01T00:01:00Z"}
	fail.User.Login = bot
	s.reviews = append(approvalAtHead(t, headSHA), fail)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("security fail rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations over a standing security retraction: %v", m)
	}
}

// #361 factor 1 — THE BUG THIS BRANCH EXISTS FOR. A `Security-Review: fail` is posted at
// head A. A resync (a merge-from-main / any content-preserving re-trigger) then moves the
// head to B while the flagged code is byte-identical — the fail's commit_id still reads A.
// The fail is a retraction of the CODE, not of a commit sha, so it must STILL BLOCK at head
// B: a bare head-sha change must not launder it. Before the fix, securityVerdictAtHead
// skipped the fail on `r.CommitID != head` and the standing retraction flipped past.
//
// This runs on the NON-risk-classed private repo, so the ONLY thing that can block the flip
// is the standing fail itself (rule 1) — the risk-classed pass requirement (rule 2) never
// fires here, which is exactly what makes this a clean test of factor 1.
func TestSecurityFailStandsAcrossAContentPreservingHeadMove(t *testing.T) {
	const headA = "1111111122222222333333334444444455555555" // where the fail was posted
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	// The correctness approval is at the CURRENT head (headSHA = head B): a resync re-runs the
	// reviewer, so the approval is current — only the security fail predates the move.
	approve := approvalAtHead(t, headSHA)
	fail := reviewInfo{State: "COMMENTED", CommitID: headA, Body: "Security-Review: fail",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	fail.User.Login = bot
	s.reviews = append(approve, fail)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("standing fail after a content-preserving resync rc = %d, want %d — a head move that did "+
			"not touch the flagged code must not launder the fail", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a resync flipped a PR over a standing Security-Review: fail: %v", m)
	}
}

// #361 — the clearing side: a GENUINE new `Security-Review: pass` AT THE CURRENT head clears
// a standing fail, so the flip proceeds. This is the property that keeps the standing-fail
// rule from being a one-way trap: a fail blocks until a reviewer re-reviews the current code
// and passes it. A fail at an old head PLUS a pass at the current head reduces to a pass.
func TestGenuineNewPassAtHeadClearsAStandingFail(t *testing.T) {
	const headA = "1111111122222222333333334444444455555555"
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	fail := reviewInfo{State: "COMMENTED", CommitID: headA, Body: "Security-Review: fail",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	fail.User.Login = bot
	pass := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:02:00Z"} // the fresh pass at the CURRENT head
	pass.User.Login = bot
	// publicRepo is risk-classed, so this also exercises rule 2: the pass at head satisfies it.
	s.reviews = append(approvalAtHead(t, headSHA), fail, pass)

	if rc := run([]string{"7", "--repo", publicRepo}); rc != deskkit.ExitOK {
		t.Fatalf("a fresh pass at head did not clear the standing fail: rc = %d, want 0", rc)
	}
	if !s.flipped() {
		t.Error("the flip did not happen after a genuine new pass at head cleared the fail")
	}
}

// #361 — a STALE pass does NOT clear a fail. A pass whose commit_id predates the current head
// is not a re-review of the current code, so it neither stands as a pass nor clears a
// standing fail. fail@A then pass@A, then a resync to head B: at B the pass is stale and the
// fail still stands.
func TestStalePassDoesNotClearAStandingFailAfterAResync(t *testing.T) {
	const headA = "1111111122222222333333334444444455555555" // both verdicts posted here; head is now B
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	fail := reviewInfo{State: "COMMENTED", CommitID: headA, Body: "Security-Review: fail",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	fail.User.Login = bot
	pass := reviewInfo{State: "COMMENTED", CommitID: headA, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:02:00Z"} // a pass, but at the OLD head — stale after the resync
	pass.User.Login = bot
	s.reviews = append(approvalAtHead(t, headSHA), fail, pass)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("a stale pass cleared a standing fail across a resync: rc = %d, want %d",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("the PR flipped over a fail that only a STALE pass tried to clear: %v", m)
	}
}

// #361 item 3 — risk classification by the security-surface LABEL, not path alone. A PR
// carrying surface:core is risk-classed even when none of its changed paths hit the compiled
// trigger set, so it needs a `Security-Review: pass` at head before it can flip. The private
// repo here is not risk-classed on visibility, and greenFiles touches no trigger path — so
// without the label term this PR would flip on the correctness review alone.
func TestSurfaceCoreLabelRiskClassesEvenWithoutAPathTrigger(t *testing.T) {
	// The label is ADDITIVE: with it and no security pass, the flip is refused.
	s := newStub()
	s.pr.Labels = []string{labelBeforeFlip, deskkit.SurfaceCoreLabel}
	s.files = greenFiles()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("surface:core PR without a security pass rc = %d, want %d — the label risk-classes it",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a surface:core PR flipped with no security verdict: %v", m)
	}

	// The SAME PR with a pass at head flips — proving the label path demands exactly a pass,
	// and does not simply brick a labelled PR.
	s2 := newStub()
	s2.pr.Labels = []string{labelBeforeFlip, deskkit.SurfaceCoreLabel}
	s2.files = greenFiles()
	s2.install(t)
	bot := reviewerBot(t)
	pass := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	pass.User.Login = bot
	s2.reviews = append(approvalAtHead(t, headSHA), pass)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("surface:core PR WITH a security pass rc = %d, want 0", rc)
	}
	if !s2.flipped() {
		t.Error("a surface:core PR with a security pass at head did not flip")
	}
}

// plantBriefRoot writes a brief file under a temp stream root and points DESK_ROOTS at it
// for the repo, so BriefRiskFromBody resolves the PR's Brief: trailer to it.
func plantBriefRoot(t *testing.T, repo, stream, nn, content string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", stream)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "brief-"+nn+"-thing.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(deskkit.RootsEnv, repo+"="+root)
}

// The owning brief's OWN declaration risk-classes the PR: a PR delivering a `gate: human`
// brief, on a repo NOT risk-classed on visibility and touching NO trigger path, still needs
// a `Security-Review: pass` at head. Before the fix the brief was never consulted, so the
// PR flipped on the correctness review alone — the false negative this branch exists for.
func TestOwningBriefGateHumanRiskClassesWithoutAPathTrigger(t *testing.T) {
	humanGated := "---\ngate: human\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}\n---\nbody"

	// Without a security pass: the brief risk-classes it, so the flip is REFUSED.
	s := newStub()
	s.pr.Body = "Delivers the leaksweep predicate change.\n\nBrief: example-stream/15\n"
	s.files = greenFiles() // touches no trigger path
	s.install(t)
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", humanGated)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("gate:human brief PR without a security pass rc = %d, want %d — the brief risk-classes it",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a gate:human brief PR flipped with no security verdict: %v", m)
	}

	// The SAME PR WITH a Security-Review: pass at head flips — proving the brief term
	// demands exactly a pass and does not simply brick a brief-carrying PR.
	s2 := newStub()
	s2.pr.Body = "Delivers the leaksweep predicate change.\n\nBrief: example-stream/15\n"
	s2.files = greenFiles()
	s2.install(t)
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", humanGated)
	bot := reviewerBot(t)
	pass := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	pass.User.Login = bot
	s2.reviews = append(approvalAtHead(t, headSHA), pass)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("gate:human brief PR WITH a security pass rc = %d, want 0", rc)
	}
	if !s2.flipped() {
		t.Error("a gate:human brief PR with a security pass at head did not flip")
	}
}

// The colon trailer form resolves the same brief, and a `risk: … yes` brief (without
// gate:human) risk-classes just as a gate:human one does.
func TestOwningBriefColonFormAndRiskYesRiskClasses(t *testing.T) {
	riskYes := "---\ngate: model\nrisk: {regulatory: yes, customer: no, irreversible: no, sensitive-data: no}\n---\nbody"

	s := newStub()
	s.pr.Body = "Brief: example-stream:15\n"
	s.files = greenFiles()
	s.install(t)
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", riskYes)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("risk:yes brief (colon trailer) without a security pass rc = %d, want %d",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a risk:yes brief PR flipped with no security verdict: %v", m)
	}
}

// A NON-risk brief (gate:model, every risk flag no) does NOT risk-class on the brief term:
// with nothing else risk-classing it, the PR flips on the correctness review alone. This is
// the counterpart that proves the brief term only WIDENS — it does not brick every
// brief-carrying PR.
func TestNonRiskBriefDoesNotRequireASecurityPass(t *testing.T) {
	nonRisk := "---\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\nbody"

	s := newStub()
	s.pr.Body = "Brief: example-stream/15\n"
	s.files = greenFiles()
	s.install(t)
	plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("non-risk brief PR rc = %d, want 0 — the brief term only widens", rc)
	}
	if !s.flipped() {
		t.Error("a non-risk brief PR with a clean correctness review did not flip")
	}
}

// TestAuthorsTrailerOnNonAuthoringDiffRiskClasses is the fail-first proof of the deskflip
// half of #1339 review F1: an `Authors:` PR whose diff is NOT provably authoring-only must
// be risk-classed even on a repo not risk-classed on visibility and touching no compiled
// trigger path — because `Authors:` switches off BriefRiskFromBody's Brief:-only read of the
// owning brief's own gate/risk declaration, and the writer-side gate in `deskpr create` is
// not the only thing standing between the diff and that claim (a PR opened before the gate
// existed, or one whose body was edited another way, must still be caught here).
func TestAuthorsTrailerOnNonAuthoringDiffRiskClasses(t *testing.T) {
	// Without a security pass: greenFiles() ("README.md") is not an authoring path (it is
	// not docs/streams/<stream>/README.md, a brief file, or a changelog fragment), so the
	// diff is not authoring-only for example-stream/15 — REFUSED.
	s := newStub()
	s.pr.Body = "Authors two briefs, but this diff is not actually authoring-only.\n\nAuthors: example-stream/15\n"
	s.files = greenFiles()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("Authors: PR whose diff is not authoring-only, without a security pass, rc = %d, want %d",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("an Authors: PR on a non-authoring diff flipped with no security verdict: %v", m)
	}

	// The SAME PR WITH a Security-Review: pass at head flips — proving the term demands
	// exactly a pass and does not simply brick every Authors: PR.
	s2 := newStub()
	s2.pr.Body = "Authors two briefs, but this diff is not actually authoring-only.\n\nAuthors: example-stream/15\n"
	s2.files = greenFiles()
	s2.install(t)
	bot := reviewerBot(t)
	pass := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	pass.User.Login = bot
	s2.reviews = append(approvalAtHead(t, headSHA), pass)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("Authors: PR on a non-authoring diff WITH a security pass rc = %d, want 0", rc)
	}
	if !s2.flipped() {
		t.Error("an Authors: PR on a non-authoring diff with a security pass at head did not flip")
	}
}

// TestAuthorsTrailerOnAuthoringDiffFlipsWithoutPass is the pass-path control for the
// Authors: term: a real briefs-authoring PR (it adds the listed brief's file and touches only
// its stream board README) on a private repo flips on the correctness review alone. It needs
// the per-file status the forge serves: if readChangedFiles stopped carrying Status, the
// added brief would read as modified, the diff would not be authoring-only, and this fails.
func TestAuthorsTrailerOnAuthoringDiffFlipsWithoutPass(t *testing.T) {
	brief := "docs/streams/example-stream/brief-15-new-thing.md"
	s := newStub()
	s.pr.Body = "Authors one brief.\n\nAuthors: example-stream/15\n"
	s.files = []string{brief, "docs/streams/example-stream/README.md"}
	s.fileStatus = map[string]string{brief: "added"}
	s.pr.ChangedFiles = len(s.files)
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("authoring-only Authors: PR without a security pass rc = %d, want 0", rc)
	}
	if !s.flipped() {
		t.Error("an authoring-only Authors: PR with a clean correctness review did not flip")
	}
}

// A DECLARED brief (a `Brief:` trailer is present) that cannot be resolved or read is
// UNVERIFIABLE, not clean — deskflip must REFUSE the flip on every such error path rather
// than let it flip on the correctness review alone. Against the pre-fix code each of these
// FLIPPED (fail-open); each must refuse now. The setup func prepares the filesystem +
// DESK_ROOTS for the case; the PR touches no trigger path and has a clean correctness
// approval at head, so the ONLY thing that can refuse it is the brief term.
func TestDeclaredButUnresolvableBriefRefusesTheFlip(t *testing.T) {
	humanGated := "---\ngate: human\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}\n---\nbody"
	cases := []struct {
		name  string
		body  string
		setup func(t *testing.T) // sets DESK_ROOTS and any fixture files
	}{
		{
			name: "glob no-match (declared brief has no file)",
			body: "Brief: example-stream/99\n",
			setup: func(t *testing.T) {
				root := t.TempDir()
				if err := os.MkdirAll(filepath.Join(root, "docs", "streams", "example-stream"), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv(deskkit.RootsEnv, privateCIRepo+"="+root)
			},
		},
		{
			name: "no configured root for the repo",
			body: "Brief: example-stream/15\n",
			setup: func(t *testing.T) {
				// A malformed DESK_ROOTS makes ConfiguredRoots refuse, so RootForRepo yields ""
				// for the target repo — the "no configured root" path — without this test having
				// to name another repo.
				t.Setenv(deskkit.RootsEnv, "this-is-not-a-valid-roots-spec")
			},
		},
		{
			name: "unreadable brief file (path is a directory)",
			body: "Brief: example-stream/15\n",
			setup: func(t *testing.T) {
				root := t.TempDir()
				if err := os.MkdirAll(filepath.Join(root, "docs", "streams", "example-stream", "brief-15-thing.md"), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv(deskkit.RootsEnv, privateCIRepo+"="+root)
			},
		},
		{
			name: "malformed Brief: trailer value",
			body: "Brief: not-a-valid-ref\n",
			setup: func(t *testing.T) {
				plantBriefRoot(t, privateCIRepo, "example-stream", "15", humanGated)
			},
		},
		{
			name: "resolved brief has no parseable frontmatter",
			body: "Brief: example-stream/15\n",
			setup: func(t *testing.T) {
				plantBriefRoot(t, privateCIRepo, "example-stream", "15", "no frontmatter here\ngate: human\n")
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStub()
			s.pr.Body = c.body
			s.files = greenFiles()
			s.install(t)
			c.setup(t)
			s.reviews = approvalAtHead(t, headSHA)

			if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
				t.Fatalf("declared-but-unresolvable brief rc = %d, want %d — an unverifiable brief must refuse",
					rc, deskkit.ExitRefused)
			}
			if m := s.mutated(); len(m) != 0 {
				t.Fatalf("a declared-but-unresolvable brief flipped with no security verdict: %v", m)
			}
		})
	}
}

// #988 — the reviewer's finding on this PR. securityVerdictStanding and
// lastSecurityVerdictCommit must reduce to the SAME decisive review, not merely walk the
// same review list. A standing `Security-Review: fail` is posted at commit A. A LATER
// `Security-Review: pass` from the same App arrives pinned at an off-head commit B (GitHub
// allows a review's commit_id to lag a fast push — the pass never re-reviewed the current
// head). securityVerdictStanding correctly says FAIL, driven by A, because a fail stands
// whatever commit it names. Before this fix, lastSecurityVerdictCommit tracked the last
// review carrying EITHER marker with no head-equality filter on the pass case, so the later
// off-head pass silently overwrote the tracked commit and the function reported B — naming a
// review that never actually governed the verdict — instead of A, the commit the standing
// fail (the real reason to refuse) is pinned at.
func TestLastSecurityVerdictCommitNamesTheStandingFailNotALaterOffHeadPass(t *testing.T) {
	const commitA = "1111111122222222333333334444444455555555" // where the standing fail was posted
	const commitB = "2222222233333333444444445555555566666666" // a LATER pass, but off-head
	bot := reviewerBot(t)

	fail := reviewInfo{State: "COMMENTED", CommitID: commitA, Body: "Security-Review: fail",
		SubmittedAt: "2026-01-01T00:01:00Z"}
	fail.User.Login = bot
	// Submitted AFTER the fail, but pinned at an off-head commit: it never satisfies
	// securityVerdictStanding's r.CommitID == head requirement for a pass to govern.
	pass := reviewInfo{State: "COMMENTED", CommitID: commitB, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:02:00Z"}
	pass.User.Login = bot
	reviews := []reviewInfo{fail, pass}

	if v := securityVerdictStanding(reviews, bot, headSHA); v != secFail {
		t.Fatalf("securityVerdictStanding = %v, want secFail — the standing fail must govern "+
			"regardless of the later off-head pass", v)
	}
	last, ok := lastSecurityVerdictCommit(reviews, bot, headSHA)
	if !ok {
		t.Fatal("lastSecurityVerdictCommit reported not-found, but a standing fail governs")
	}
	if last != commitA {
		t.Fatalf("lastSecurityVerdictCommit = %s, want %s (the standing fail's commit) — naming "+
			"%s (the later off-head pass that never governed anything) defeats the precision the "+
			"stale-verdict refusal is built to add", last, commitA, commitB)
	}
}

// A pass RETRACTED by a later fail at the same head is not green. The reduction is
// order-sensitive on purpose.
func TestLaterFailRetractsAnEarlierPassAtTheSameHead(t *testing.T) {
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	pass := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: pass", SubmittedAt: "2026-01-01T00:01:00Z"}
	pass.User.Login = bot
	fail := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: fail", SubmittedAt: "2026-01-01T00:02:00Z"}
	fail.User.Login = bot
	s.reviews = append(approvalAtHead(t, headSHA), pass, fail)

	if rc := run([]string{"7", "--repo", publicRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("retracted pass rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

// A short files read makes the risk-class determination unverifiable, not clean: pad a PR with
// enough files ahead of the risky one and a gate that trusted a truncated walk would waive
// itself.
func TestShortFilesReadIsUnverifiable(t *testing.T) {
	s := newStub()
	s.pr.ChangedFiles = 300
	s.files = greenFiles()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("short files read rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
}

// The regression this file exists for. A 163-file PR is served across two pages, and the gate
// has to reach its risk-class determination on all 163 — not refuse at the page boundary.
func TestWalksEveryPageOfTheDiff(t *testing.T) {
	const total = 163
	s := newStub()
	s.pr.ChangedFiles = total
	s.files = paddingFiles(total)
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("163-file risk-clear PR rc = %d, want 0 — the walk did not read past page one", rc)
	}
	if !s.flipped() {
		t.Error("the ready mutation never ran")
	}
	// The list really did span pages: the backend asks for 100 per page, so 163 cannot fit in
	// one, and the recorder must show more than one changed-files request.
	if s.count(http.MethodGet, "/files") < 2 {
		t.Fatalf("the changed-files endpoint was read %d time(s) — a 163-entry list spans pages",
			s.count(http.MethodGet, "/files"))
	}
}

// The other half, and the one that matters more: a risky path sitting PAST the page boundary
// must still risk-class the PR. A reader that stops at page one sees only quiet docs paths —
// so with the reconcile removed it would have called this diff clean and flipped a workflow
// change on a correctness review alone.
func TestRiskPathPastPageOneIsSeen(t *testing.T) {
	const total = 163
	files := append(paddingFiles(total-1), riskyPath)
	if !deskkit.RiskPathTriggered(privateCIRepo, []string{riskyPath}) {
		t.Fatalf("%s is no longer a risk-classed path — this test's premise is gone", riskyPath)
	}
	s := newStub()
	s.pr.ChangedFiles = total
	s.files = files
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("risk path on page two rc = %d, want %d (refused for want of a security pass)",
			rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) > 0 {
		t.Errorf("a refused flip still mutated: %v", m)
	}
}

// Walking the pages does NOT relax the fail-closed branch. A forge that asserts 163 and serves
// 100 with no second page is a diff nobody read in full, and the refusal keeps its existing
// shape: read N but the forge reports M.
func TestForgeServesLessThanItAsserts(t *testing.T) {
	s := newStub()
	s.pr.ChangedFiles = 163
	s.files = paddingFiles(100)
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("truncating forge rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) > 0 {
		t.Errorf("an unverifiable flip still mutated: %v", m)
	}
}

// The changed-file list comes from the PAGINATED changed-files endpoint, asking for the
// maximum page size — never from a single unpaginated field on the change document, which was
// the truncating source this walk replaced.
func TestChangedFilesReadPaginates(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("flip rc = %d, want 0", rc)
	}
	if s.fileReads == 0 {
		t.Fatal("the changed-files endpoint was never read")
	}
	// The paging parameters must be on the CHANGED-FILES call. Asserting they appear somewhere
	// in the log would be satisfied by the reviews read, which also paginates — the assertion
	// has to name the call it is about.
	var fileCalls int
	for _, r := range s.requests {
		if !strings.Contains(r.Path, "/files") {
			continue
		}
		fileCalls++
		if !strings.Contains(r.Query, "per_page=100") || !strings.Contains(r.Query, "page=") {
			t.Errorf("the changed-files read does not paginate: %s", r)
		}
	}
	if fileCalls == 0 {
		t.Error("no call to the changed-files endpoint was logged")
	}
}

// An unreadable changed-file list is could-not-check, never a clean classification, and the
// read is what must say so. Asserting only the exit code would not pin this: an empty list
// reaches the same fail-closed exit through the reconcile below, so a read that swallowed the
// error and returned nothing would look identical from outside.
func TestUnreadableChangedFilesRefuses(t *testing.T) {
	s := newStub()
	s.failPath = "/files"
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	fg := &deskkit.GitHubForge{Token: stubToken, BaseURL: s.srv.URL, Client: s.srv.Client()}
	fr := deskkit.ForgeRepo{Owner: "medici-finance", Name: "assay"}
	if _, err := readChangedFiles(flipOpts{pr: 7}, fg, fr); err == nil {
		t.Fatal("a failed changed-files read returned no error — could-not-check was rounded to an empty diff")
	} else if !strings.Contains(err.Error(), "changed files") {
		t.Errorf("the refusal does not name the read that failed: %v", err)
	}

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unreadable changed files rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) > 0 {
		t.Errorf("an unverifiable flip still mutated: %v", m)
	}
}

// TOCTOU: a head that moved during the checks means every verdict above was read against code
// that is no longer what would flip.
func TestHeadMovedDuringChecksRefuses(t *testing.T) {
	s := newStub()
	s.head2 = "9999999988888888777777776666666655555555"
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("moved head rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if s.flipped() {
		t.Fatal("the flip happened after the head moved")
	}
}

// An already-ready PR whose label is ALREADY correct AND whose verdicts are all still current
// at head is a no-op: exit 0 and not a single write. This is the common re-run case — a loop
// re-running its Land step over a landed item — and it must stay non-failing.
//
// #987: it is NO LONGER cheap in the sense of skipping the re-read. Before the fix, an
// already-ready PR with a correct label returned "nothing to do" on the change read alone,
// never re-checking whether a lane's last-seen verdict was still current with the PR's actual
// head. That let a PR sit ready-for-human-merge indefinitely while new, unreviewed commits
// landed on it. So this case now proves the OPPOSITE of the old assertion: the full gate,
// including the reviewer and check reads, runs even though the label needed no write — and
// still lands on a true no-op (no mutation) when every lane's verdict is genuinely current.
func TestAlreadyReadyWithCorrectLabelAndCurrentVerdictsWritesNothing(t *testing.T) {
	s := newStub()
	s.pr.IsDraft = false
	s.pr.Labels = []string{labelAfterFlip}
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("already-ready, label correct, verdicts current: rc = %d, want 0 (idempotent no-op)", rc)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a no-op re-run wrote: %v", m)
	}
	// The re-gate REALLY ran: it read the reviews (and the diff, since the security lane always
	// reads the changed-file list) before deciding there was nothing to do.
	if !s.saw(http.MethodGet, "/reviews") {
		t.Error("the already-ready fast path decided 'nothing to do' without ever reading the review " +
			"lanes — that is the bug #987 reports")
	}
}

// THE GAP #987 CLOSES. An already-ready PR whose queue label is ALREADY correct used to
// short-circuit to "nothing to do" without ever re-reading the review lanes, so a lane's
// verdict could sit pinned at a stale commit — behind the PR's actual head — indefinitely,
// with the queue reading "ready to merge" the whole time.
//
// This reproduces that shape (the pattern reported against a real PR: a security pass pinned
// to an old commit, with a later, unrelated correctness re-review landing at a new head that
// the security lane never saw): a risk-classed repo, a correctness APPROVED at the CURRENT
// head (a re-review genuinely happened), but the only `Security-Review: pass` pinned at an
// OLDER commit the PR has since moved past. The already-ready fast path must re-run the full
// gate and refuse — naming the stale lane and both commits — rather than reading
// "isDraft=false + label correct" as proof the verdicts are current.
func TestAlreadyReadyStaleSecurityVerdictBehindHeadRefuses(t *testing.T) {
	const staleSecurityHead = "1111111122222222333333334444444455555555"
	s := newStub()
	s.pr.IsDraft = false
	s.pr.Labels = []string{labelAfterFlip} // already ready AND the queue label is already correct
	s.install(t)
	bot := reviewerBot(t)
	// Correctness lane re-reviewed at the CURRENT head — this lane alone is current.
	approve := approvalAtHead(t, headSHA)
	// Security lane's only pass is pinned at an OLDER commit the PR has since moved past.
	stalePass := reviewInfo{State: "COMMENTED", CommitID: staleSecurityHead, Body: "Security-Review: pass",
		SubmittedAt: "2026-01-01T00:00:00Z"}
	stalePass.User.Login = bot
	s.reviews = append(approve, stalePass)

	var rc int
	out := captureStderr(t, func() { rc = run([]string{"7", "--repo", publicRepo}) })

	if rc != deskkit.ExitRefused {
		t.Fatalf("already-ready with a stale security verdict behind head: rc = %d, want %d (refused) — "+
			"the fast path must not read 'already ready' as 'verdicts current'", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("a stale-verdict PR was mutated (label swap or ready flip): %v", m)
	}
	// The re-gate really ran: it had to read the reviews to discover the staleness.
	if !s.saw(http.MethodGet, "/reviews") {
		t.Error("the already-ready fast path exited without ever reading the review lanes — " +
			"that is the bug #987 reports")
	}
	// The refusal names the stale lane and BOTH commits, unambiguously.
	if !strings.Contains(out, condSecurityVerdict) {
		t.Errorf("the refusal does not name the security-verdict condition: %q", out)
	}
	if !strings.Contains(out, short(staleSecurityHead)) {
		t.Errorf("the refusal does not name the stale verdict's commit %s: %q", short(staleSecurityHead), out)
	}
	if !strings.Contains(out, short(headSHA)) {
		t.Errorf("the refusal does not name the PR's current head %s: %q", short(headSHA), out)
	}
}

// An already-ready PR whose label is STALE needs a WRITE, and the write asserts that the review
// lane is done — so it runs the same gate. When the conditions hold, the label is reconciled
// and the ready mutation is NOT re-issued.
func TestAlreadyReadyWithStaleLabelRelabelsAfterGating(t *testing.T) {
	s := newStub()
	s.pr.IsDraft = false // labels still carry the pre-flip label, from greenPR()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("already-ready, stale label, conditions hold: rc = %d, want 0", rc)
	}
	if s.flipped() {
		t.Error("the ready mutation was re-issued on a PR that is not a draft")
	}
	if !s.sawBody(http.MethodPost, "/labels", labelAfterFlip) {
		t.Error("the queue label was not reconciled")
	}
	// The re-gate really ran: the reviews were read.
	if !s.saw(http.MethodGet, "/reviews") {
		t.Error("the label was written without re-reading the verdicts — that is the ungated relabel")
	}
}

// THE FINDING. An already-ready PR whose label is stale and whose conditions DO NOT hold must
// not be relabelled. Writing `approval-needed` there tells every human reading the queue that
// the review lane is finished when it is not — and nobody re-checks a PR that claims to be
// done. The refusal names the condition and leaves the labels alone.
func TestAlreadyReadyWithStaleLabelRefusesWhenTheGateFails(t *testing.T) {
	s := newStub()
	s.pr.IsDraft = false
	s.install(t)
	s.reviews = nil // no approval at head: the gate must fail

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("already-ready, stale label, gate fails: rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("the label was written over a failed gate: %v — a queue that misreports who is blocked "+
			"is worse than one that says nothing", m)
	}
}

// A STABLE HEAD IS NOT A STABLE VERDICT.
//
// A `Security-Review: fail` is a retraction posted at the SAME head — no commit, so the head
// does not move. A head-only re-read therefore reports "still current" and the flip proceeds
// over a live withdrawal. This drives exactly that race: the first reviews read is clean, and a
// retraction lands before the mutation.
func TestSecurityRetractionPostedDuringTheChecksIsCaught(t *testing.T) {
	s := newStub()
	s.install(t)
	bot := reviewerBot(t)
	s.reviews = approvalAtHead(t, headSHA)

	// After the FIRST reviews read, a retraction at the same head appears.
	fail := reviewInfo{State: "COMMENTED", CommitID: headSHA, Body: "Security-Review: fail",
		SubmittedAt: "2026-01-01T00:05:00Z"}
	fail.User.Login = bot
	s.reviewsAfterFirstRead = append(append([]reviewInfo{}, s.reviews...), fail)

	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("retraction during the checks: rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("the PR was flipped over a retraction posted at the same head: %v — the head never moved, "+
			"so only a verdict re-read can see this", m)
	}
	// The re-read really happened: the reviews endpoint was hit more than once.
	if reads := s.count(http.MethodGet, "/reviews"); reads < 2 {
		t.Errorf("the reviews were read %d time(s) — the pre-mutation re-read is what closes this race", reads)
	}
}

// NEGATIVE CONTROL on the identity filter: an APPROVED at the current head from a login that is
// NOT the reviewer App must not satisfy the correctness gate. Human reviews do not govern this
// loop, and neither does any other bot: if the filter regressed to "somebody approved", every
// gate below it would be reachable by anyone who can press the button.
func TestNonReviewerApprovalAtHeadDoesNotSatisfyTheGate(t *testing.T) {
	for _, login := range []string{
		"a-human",             // a person
		"some-other-app[bot]", // a different App
		"app/some-other-app",  // the same other App in the CLI rendering
		"",                    // a review whose author the forge did not state
		"reviewer-typo",       // a near-miss on the reviewer's own name
	} {
		s := newStub()
		s.install(t)
		r := reviewInfo{State: "APPROVED", CommitID: headSHA, Body: "looks fine",
			SubmittedAt: "2026-01-01T00:00:00Z"}
		if login == "reviewer-typo" {
			login = reviewerBot(t) + "-typo"
		}
		r.User.Login = login
		s.reviews = []reviewInfo{r}

		if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
			t.Errorf("an APPROVED from %q gave rc = %d, want %d — only the reviewer App's verdict counts",
				login, rc, deskkit.ExitRefused)
		}
		if m := s.mutated(); len(m) != 0 {
			t.Errorf("an APPROVED from %q produced mutations: %v", login, m)
		}
	}
}

func TestClosedPRRefused(t *testing.T) {
	s := newStub()
	s.pr.State = "CLOSED"
	s.install(t)
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitRefused {
		t.Fatalf("closed PR rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

// An unreadable PR is could-not-check. A PR whose state could not be read is not a PR that may
// be flipped.
func TestUnreadablePRIsUnverifiable(t *testing.T) {
	s := newStub()
	s.failPR = true
	s.install(t)
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unreadable PR rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
}

// An unreadable review list is could-not-check, and could-not-check is never an approval.
func TestUnreadableReviewsIsUnverifiable(t *testing.T) {
	s := newStub()
	s.failPath = "/reviews"
	s.install(t)
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unreadable reviews rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations with an unreadable review list: %v", m)
	}
}

// --dry-run checks everything and stops before the mutation.
func TestDryRunChecksButNeverMutates(t *testing.T) {
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)

	if rc := run([]string{"7", "--repo", privateCIRepo, "--dry-run"}); rc != deskkit.ExitOK {
		t.Fatalf("dry-run rc = %d, want 0", rc)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("--dry-run mutated: %v", m)
	}
	if s.count(http.MethodGet, "/pulls/7") < 2 {
		t.Error("--dry-run skipped the head re-read — it must exercise every condition")
	}
}

// There is deliberately no override, no un-ready, and no merge verb: a gate a caller can wave
// past is not a gate.
func TestThereIsNoOverrideOrMergeVerb(t *testing.T) {
	// Read the USAGE block itself rather than the whole help text: the prose deliberately SAYS
	// "the merge is the human's", and a naive substring search over the prose would flag the
	// very sentence that states the boundary.
	for _, line := range strings.Split(usage, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "deskflip ") {
			continue
		}
		for _, forbidden := range []string{"--force", "--override", "--no-verify", "unready", "merge", "draft"} {
			if strings.Contains(trimmed, forbidden) {
				t.Errorf("the USAGE block advertises %q in %q — this verb has no override, no un-ready, "+
					"and no merge path", forbidden, trimmed)
			}
		}
	}
	s := newStub()
	s.install(t)
	s.reviews = approvalAtHead(t, headSHA)
	if rc := run([]string{"7", "--repo", privateCIRepo, "--force"}); rc != deskkit.ExitRefused {
		t.Fatalf("--force rc = %d, want %d (an unknown flag is refused)", rc, deskkit.ExitRefused)
	}
}

// A repo outside the desk set is not one this verb flips in.
func TestForeignRepoRefused(t *testing.T) {
	s := newStub()
	s.install(t)
	if rc := run([]string{"7", "--repo", "someone-else/thing"}); rc != deskkit.ExitRefused {
		t.Fatalf("foreign repo rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if m := s.mutated(); len(m) != 0 {
		t.Fatalf("mutations in a repo outside the desk set: %v", m)
	}
}

// The condition list is PINNED so a reorder is a deliberate, reviewed edit of this test and
// not a silent drift. This expectation was edited once, for the cost-ordering pass: `mergeable`
// moved from seventh to fourth because it costs NO forge read at all (it reads pr.Mergeable,
// a field the pr-open-draft read already populated), and `model-floor` moved from fourth to
// seventh because it buys a PAGINATED label-event timeline. Nothing else moved — in particular
// checks-green still sits BEHIND reviewer-approved, because checkonlycr_test.go records the
// rule that the check-only-CR exemption must decide first, so an operator rejected for a
// non-CI reason is not sent to the CI gate. It was edited again to ADD not-reverted (#6253
// review F2) right before head-stable, which stays last. And again to ADD authoring-stamp
// (#6855) right after model-floor, whose label timeline it shares. And to ADD hold-until (#8391)
// right after pr-open-draft, whose body read answers it before anything else is bought.
func TestConditionListIsTheDocumentedContract(t *testing.T) {
	want := []string{"caller-role", "app-token", "pr-open-draft", "hold-until", "mergeable", "reviewer-approved",
		"checks-green", "desk-decided", "model-floor", "authoring-stamp", "security-verdict", "not-reverted", "head-stable"}
	if len(flipConditions) != len(want) {
		t.Fatalf("flipConditions has %d entries, want %d", len(flipConditions), len(want))
	}
	for i := range want {
		if flipConditions[i] != want[i] {
			t.Errorf("flipConditions[%d] = %q, want %q", i, flipConditions[i], want[i])
		}
		if !strings.Contains(usage, want[i]) {
			t.Errorf("condition %q is not documented in --help", want[i])
		}
	}
	// head-stable is LAST: its whole purpose is to be the final check before the mutation.
	if flipConditions[len(flipConditions)-1] != condHeadStable {
		t.Error("head-stable is not the last condition — the TOCTOU re-read must be the final one")
	}
}

func TestHelpNamesTheEngineSeam(t *testing.T) {
	if !strings.Contains(usage, "engine seam: LAND") {
		t.Error("deskflip --help does not name its engine seam")
	}
}

func TestVersionAndHelpAreUnguardedReads(t *testing.T) {
	s := newStub()
	s.install(t)
	if rc := run([]string{"--version"}); rc != deskkit.ExitOK {
		t.Fatalf("--version rc = %d, want 0", rc)
	}
	if rc := run([]string{"help"}); rc != deskkit.ExitOK {
		t.Fatalf("help rc = %d, want 0", rc)
	}
	if rc := run(nil); rc != deskkit.ExitRefused {
		t.Fatalf("no-args rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

func TestKillSwitchIsHonoured(t *testing.T) {
	s := newStub()
	s.install(t)
	t.Setenv("DESK_TOOLS_DISABLED", "1")
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitDisabled {
		t.Fatalf("disabled rc = %d, want %d", rc, deskkit.ExitDisabled)
	}
	if len(s.requests) != 0 {
		t.Error("a disabled deskflip still read forge state")
	}
}

func TestEvalRollupTreatsAnUnknownConclusionAsNotGreen(t *testing.T) {
	if got := evalRollup([]rollupEntry{{Name: "x", Status: "COMPLETED", Conclusion: "ACTION_REQUIRED"}}); got != ciFail {
		t.Errorf("an unrecognised conclusion reduced to %v, want ciFail — an unverified check is never green", got)
	}
	if got := evalRollup(nil); got != ciEmpty {
		t.Errorf("an empty rollup reduced to %v, want ciEmpty", got)
	}
	if got := evalRollup([]rollupEntry{{Context: "legacy", State: "SUCCESS"}}); got != ciGreen {
		t.Errorf("a status-context rollup reduced to %v, want ciGreen — both forge shapes must be read", got)
	}
	if got := evalRollup([]rollupEntry{{Context: "legacy", State: "PENDING"}}); got != ciPending {
		t.Errorf("a pending status context reduced to %v, want ciPending", got)
	}
}
