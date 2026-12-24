// Package reviewflow decides what the review desk does with a pull request: the action its state calls for, what the
// desk does with each action, and which of the open ones to take. It reads no forge.
//
// The type names show in decoding errors, so they are part of the output.
package reviewflow

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

type Disposition int

const (
	DispositionUnknown Disposition = iota
	DispositionDispatch
	DispositionFlip
	DispositionSurface
	DispositionWait
	DispositionNoOp
)

func (d Disposition) String() string {
	return [...]string{"UNKNOWN-DISPOSITION", "DISPATCH", "FLIP-VERB", "SURFACE", "WAIT", "NO-OP"}[d]
}

// Rule is what the desk does with an action. Only a rule with a verb leads to anything outward.
type Rule struct {
	Disposition Disposition
	Verb        string
	Why         string
}

var actionTable = map[string]Rule{
	"NEEDS-REVIEW": {DispositionDispatch, "review", "no reviewer verdict at head — fill a reviewer slot at the risk-keyed tier"},
	"RE-REVIEW": {DispositionDispatch, "review", "head advanced past the last review and the PR's own files changed — " +
		"delta re-review; resume the original reviewer where its session survives"},
	"FLIP": {DispositionFlip, "ready", "approved at head and green — the desk's ready-flip verb, " +
		"under deskpost's existing App-identity and dual-verdict-at-head gates"},
	"MERGE-CURR": {DispositionNoOp, "", "keep-current merge; the PR's own files are unchanged since the last review — deliberately NOT a re-review"},
	"BLOCKED":    {DispositionWait, "", "the reviewer bot requested changes at head — the worker must act"},
	"WAIT-CI":    {DispositionWait, "", "CI is still running at head — waiting, not idle"},
	"READY":      {DispositionWait, "", "already flipped ready; waiting on the human's merge — the desk does not merge"},
	"CHECK": {DispositionSurface, "", "the board could not claim this row with any CI/merge arm — " +
		"a deskboard defect signal, surfaced rather than swallowed"},
	"CI-RED":     {DispositionSurface, "", "a check failed at head — red is the worker's; the desk routes it"},
	"CONFLICT":   {DispositionSurface, "", "the PR does not merge cleanly — the worker's to resolve"},
	"MERGE-NOW":  {DispositionSurface, "", "approved, green and mergeable — the MERGE is the human's (standing duty: surface it, never merge it)"},
	"HUMAN-GATE": {DispositionSurface, "", "the PR carries a machine-readable human-gate declaration — terminal for the reactor"},
	"SECURITY-REVIEW-REQUIRED": {DispositionSurface, "", "risk-classed PR without Security-Review:pass — " +
		"routed to the desk's security lane, and never a FLIP signal"},
	"SUSPECT-APPROVAL": {DispositionSurface, "", "an APPROVED at an unchanged head over a standing CHANGES_REQUESTED — " +
		"it cannot be a re-verification, so the board suppressed it (#37); surfaced for a human, never a FLIP and never folded into BLOCKED"},
	"EXTERNAL-PREREQ-REVIEW": {DispositionSurface, "", "a declared external-prerequisite re-review at an unchanged head — " +
		"the ready gate independently verifies every prerequisite from fresh evidence before any flip; surfaced, never a planner FLIP (brief 21)"},
	"CI-UNKNOWN":          {DispositionSurface, "", "the rollup carried entries the board could not interpret — the CI verdict is NOT established"},
	"CI-UNVERIFIED":       {DispositionSurface, "", "no CI entry at all on a repo that runs PR CI — green was never established"},
	"CI-NEVER-RAN":        {DispositionSurface, "", "a workflow that would fire on this diff never ran at head — the PR is UNVALIDATED"},
	"MERGE-STATE-UNKNOWN": {DispositionSurface, "", "GitHub did not report mergeability — could-not-check, never read as mergeable"},
	"MERGE-BEHIND": {DispositionSurface, "", "the base moved since this head was synced — " +
		"the approving review verified a main that is no longer the merge target"},
}

func LookupAction(action string) (Rule, error) {
	r, ok := actionTable[action]
	if !ok {
		return r, invalid("reviewloop: deskboard emitted ACTION "+action+" which this reactor's action table does not know — "+
			"COULD-NOT-CHECK for that row (add it to actionTable; never treat an unknown action as no-op)", nil)
	}
	return r, nil
}

func KnownActions() []string { return kit.SortedKeys(actionTable) }

type CheckFact struct{ Status, Conclusion, State string }

// CountChecks sorts a head's checks. A skipped or neutral one counts as nothing.
func CountChecks(checks []CheckFact) (pass, pending, fail, unknown int) {
	for _, c := range checks {
		result := strings.ToUpper(c.State)
		switch {
		case c.Status == "COMPLETED" && c.Conclusion == "":
			result = ""
		case c.Status == "COMPLETED" && slices.Contains([]string{"SKIPPED", "NEUTRAL"}, c.Conclusion):
			continue
		case c.Status == "COMPLETED" && c.Conclusion == "SUCCESS":
			result = "SUCCESS"
		case c.Status == "COMPLETED":
			result = "FAILURE"
		case c.Status != "":
			result = "PENDING"
		}
		switch result {
		case "SUCCESS":
			pass++
		case "PENDING", "EXPECTED":
			pending++
		case "FAILURE", "ERROR":
			fail++
		default:
			unknown++
		}
	}
	return pass, pending, fail, unknown
}

type ChangeFact struct {
	Title, Body, MergeStateStatus string
	Mergeable                     string `json:",omitempty"`
	IsDraft                       bool
	Labels                        []string
	Checks                        []CheckFact
}

// ReviewState is what the reviewer's reviews add up to at the head.
type ReviewState struct {
	Ever         bool
	AtHead       bool
	Blocking     bool
	Approved     bool
	LastSHA      string
	SecurityPass bool
	ApprovedAt   time.Time
	LastReviewAt time.Time
	// SuspectNoOp is an approval right after the same reviewer's block, with no commit between.
	SuspectNoOp            bool
	ExternalPrereqDeclared bool
	BodyEditReverified     bool
}

func SameHead(a, b string) bool { return a != "" && a == b }

type ClassificationFacts struct {
	Change                  ChangeFact  `json:"change"`
	Reviews                 ReviewState `json:"reviews"`
	CIRequired              bool        `json:"ciRequired"`
	ZeroCI                  string      `json:"zeroCI"`
	OwnFilesChanged         bool        `json:"ownFilesChanged"`
	RiskClassed             bool        `json:"riskClassed"`
	RiskReason              string      `json:"riskReason"`
	NonCommitResolution     bool        `json:"nonCommitResolution"`
	NonCommitResolutionNote string      `json:"nonCommitResolutionNote"`
	DeclarationHold         string      `json:"declarationHold,omitempty"`
}

// ZeroCI says why a head has no checks.
const (
	ZeroCINoChecks   = "no-checks"
	ZeroCINeverRan   = "checks-never-ran"
	ZeroCIUnverified = "unverified"

	SecurityPassMarker = "Security-Review: pass"
	GuardArmMarker     = "NO CI/merge arm of the classifier claimed this row"
)

// Classify names the action a pull request's state calls for. The first arm that applies wins.
func (f ClassificationFacts) Classify(reviewer string) (action, note string) {
	rs, approved := f.Reviews, reviewer+" APPROVED at head"
	pass, pending, fail, unknown := CountChecks(f.Change.Checks)
	green := unknown == 0 && pending == 0 && fail == 0
	if green && pass == 0 {
		green = !f.CIRequired && f.ZeroCI != ZeroCINeverRan && f.ZeroCI != ZeroCIUnverified
	}
	merge := strings.ToUpper(strings.TrimSpace(f.Change.MergeStateStatus))
	conflict := merge == "DIRTY" || f.mergeable() == "CONFLICTING"
	entries := fmt.Sprintf("%d rollup entries", unknown)
	if unknown == 1 {
		entries = "1 rollup entry"
	}
	switch {
	case !rs.Ever:
		return "NEEDS-REVIEW", "no bot APPROVED/CHANGES_REQUESTED at head — dispatch a reviewer"
	case !rs.AtHead && !f.OwnFilesChanged:
		return "MERGE-CURR", "keep-current merge; PR's own files unchanged since last review — no re-review"
	case !rs.AtHead:
		return "RE-REVIEW", "head advanced past last review (PR's own files changed) — delta re-review"
	case rs.Blocking && rs.SuspectNoOp && rs.ExternalPrereqDeclared:
		return "EXTERNAL-PREREQ-REVIEW", reviewer + " cleared a standing CHANGES_REQUESTED at the " +
			"unchanged head that DECLARED itself external-prereq-only — a declared external-prerequisite " +
			"re-review, not a no-op forgery. The ready gate independently verifies every prerequisite from " +
			"fresh evidence before any flip; surfaced here, never auto-flipped (brief 21)"
	case rs.Blocking && rs.SuspectNoOp:
		return "SUSPECT-APPROVAL", reviewer + " posted APPROVED at head immediately after its " +
			"own CHANGES_REQUESTED at the SAME head, with no intervening push — that cannot be a " +
			"re-verification (#37); treating as a suspected forged/no-op flip attempt, never FLIP-eligible, " +
			"until a new commit lands"
	case rs.Blocking && f.NonCommitResolution:
		return "RE-REVIEW", cmp.Or(f.NonCommitResolutionNote, "standing CHANGES_REQUESTED at head, but a finding-relevant non-commit change "+
			"(resolution label or body edit) landed after the last review") + " — re-flag for re-review (the head-sha trigger cannot see " +
			"a non-commit fix); the reviewer must verify the check state at head, since a label/body " +
			"edit does not re-run CI"
	case rs.Blocking:
		return "BLOCKED", reviewer + " requested changes at head — worker must act"
	case fail > 0 && unknown > 0:
		return "CI-RED", fmt.Sprintf("a check FAILED (%d) — that is a definite work item; %s ALSO could not be interpreted, "+
			"so the REST of CI is not established either", fail, entries)
	case unknown > 0:
		return "CI-UNKNOWN", strings.Replace(entries, " rollup", " check-rollup", 1) + " could not be interpreted — " +
			"CI state is NOT established (not green, not merely pending); inspect the checks before any flip"
	case rs.Approved && !green && fail == 0 && pending == 0:
		return f.noVerdict(reviewer)
	case rs.Approved && green && !conflict:
		return f.approvedGreen(reviewer, merge, pass)
	case !f.Change.IsDraft && f.DeclarationHold != "":
		return f.held()
	case !f.Change.IsDraft:
		return "READY", "already ready — awaiting human/merge"
	case fail > 0:
		return "CI-RED", "bot APPROVED but a check failed/cancelled"
	case pending > 0:
		return "WAIT-CI", "bot APPROVED, CI still pending"
	case conflict:
		return "CONFLICT", "merge conflicts reported by DIRTY or CONFLICTING — PR cannot be merged; flip is unsafe"
	case rs.Approved:
		return "CHECK", approved + ", but " + GuardArmMarker +
			" — deskboard cannot state a verdict for it. This is a deskboard bug, not a PR state: " +
			"inspect, and do not read it as a flip"
	}
	return "CHECK", "bot review at head is neither APPROVED nor CHANGES_REQUESTED — inspect"
}

func (f ClassificationFacts) mergeable() string {
	return strings.ToUpper(strings.TrimSpace(f.Change.Mergeable))
}

func (f ClassificationFacts) held() (action, note string) {
	return "BLOCKED", "declaration hold — the ready gate will refuse this PR, so neither a flip nor a merge is recommended: " + f.DeclarationHold
}

func (f ClassificationFacts) needsSecurity(reviewer string) (action, note string, needed bool) {
	reason := f.RiskReason
	if strings.TrimSpace(reason) == "" {
		reason = "touches a security path"
	}
	return "SECURITY-REVIEW-REQUIRED", "risk-classed (" + reason + ") and no '" + SecurityPassMarker + "' from " + reviewer +
		" at head — security review required before FLIP or merge", f.RiskClassed && !f.Reviews.SecurityPass
}

// noVerdict is an approved head on which no check passed, failed or is running.
func (f ClassificationFacts) noVerdict(reviewer string) (action, note string) {
	if action, note, needed := f.needsSecurity(reviewer); needed {
		return action, note
	}
	switch f.ZeroCI {
	case ZeroCINeverRan:
		return "CI-NEVER-RAN", "workflow(s) exist that would fire on this diff but NO check ran at head — " +
			"the PR is UNVALIDATED (0 checks is absence of evidence, not green); retrigger/investigate CI " +
			"before any flip"
	case ZeroCIUnverified:
		return "CHECK", "check rollup is empty and the board could NOT verify why — could-not-check is " +
			"not green; do not flip on an unverified zero"
	case ZeroCINoChecks:
		return "CHECK", "approved at head and verified NO workflow fires on this diff, but repo CI policy " +
			"treats an empty rollup as unverifiable at the deskpost gate — human call, not a routine flip"
	}
	return "CI-UNVERIFIED", reviewer + " APPROVED at head, but NO check reported a verdict there — " +
		"the rollup was empty/absent (or carried only skipped/neutral entries) on a repo that runs PR CI, " +
		"so CI green is NOT established; deskpost `ready` refuses this same state (exit 6). Confirm the " +
		"checks actually ran before any flip"
}

// approvedGreen is an approved, green head without a conflict.
func (f ClassificationFacts) approvedGreen(reviewer, merge string, pass int) (action, note string) {
	if action, note, needed := f.needsSecurity(reviewer); needed {
		return action, note
	}
	if f.DeclarationHold != "" {
		return f.held()
	}
	ci, zero := "CI green", ""
	if pass == 0 {
		ci = "no PR CI configured for this repo and nothing ran (not a green verdict)"
	}
	if f.ZeroCI == ZeroCINoChecks {
		zero = " (CI is a CHECKED zero: verified no workflow fires on this diff, #1652)"
	}
	approved, state := reviewer+" APPROVED at head", fieldState("mergeStateStatus", f.Change.MergeStateStatus)
	const flipSafe = ", draft — the ready-flip is safe (it does not depend on mergeability). MERGE-NOW is WITHHELD: mergeStateStatus "
	if human, reason := HumanGateDeclared(f.Change.Title, f.Change.Body, f.Change.Labels); human {
		next := ": the desk may flip it ready, then STOP. "
		if !f.Change.IsDraft {
			next = ", already ready: awaiting the HUMAN. "
		}
		return "HUMAN-GATE", "HUMAN GATE declared (" + reason + ") — " + approved + ", " + ci + zero + next +
			"The MERGE is the human's — never merge on an App approve alone (#241)."
	}
	draft := f.Change.IsDraft
	switch merge {
	case "BLOCKED":
		switch {
		case f.mergeable() != "MERGEABLE":
			return "MERGE-STATE-UNKNOWN", "mergeStateStatus is BLOCKED and the separate mergeable verdict is " +
				fieldState("mergeable", f.mergeable()) + "; conflict freedom is not established — re-read before any ready evaluation"
		case draft:
			return "FLIP", approved + ", " + ci + zero + ", draft, mergeable is MERGEABLE — review-desk may evaluate the normal ready gates. " +
				"MERGE-NOW is WITHHELD: mergeStateStatus is BLOCKED (forge policy hold, not a merge conflict)"
		}
		return "CHECK", "mergeable is MERGEABLE, but mergeStateStatus is BLOCKED — inspect the forge policy hold; " +
			"no merge conflict was reported and MERGE-NOW is WITHHELD"
	case "BEHIND":
		if draft {
			return "FLIP", approved + ", " + ci + zero + flipSafe + "is " + state + " — main has moved since this head was last synced, so " +
				"the review did not verify against the CURRENT base (#54). Sync with main and get a fresh review before merging"
		}
		return "MERGE-BEHIND", approved + " and " + ci + zero + ", but mergeStateStatus is " + state +
			" — main has moved since this head was last synced. The " +
			"review verified this diff against a base that is no longer current (#54). MERGE-NOW is NOT " +
			"established; sync with main and get a fresh review before merging"
	case "CLEAN", "HAS_HOOKS", "UNSTABLE", "DRAFT":
		if draft {
			return "MERGE-NOW", approved + ", " + ci + ", draft — desk flips, then merge now" + zero
		}
		return "MERGE-NOW", approved + ", " + ci + ", ready — merge now" + zero
	}
	if draft {
		return "FLIP", approved + ", " + ci + zero + flipSafe + "came back " + state + ", so mergeability was NOT established — re-read " +
			"the PR before merging"
	}
	return "MERGE-STATE-UNKNOWN", approved + " and " + ci + zero + ", but mergeStateStatus came back " + state +
		" — GitHub had not finished computing mergeability, or the field could not be read. MERGE-NOW is NOT established; re-read the PR " +
		"before merging"
}

func fieldState(field, raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "ABSENT (no " + field + " in the payload)"
	}
	return strconv.Quote(raw)
}

// HumanGateDeclared says whether a label, the title or a line of the body keeps the merge for a human.
func HumanGateDeclared(title, body string, labels []string) (declared bool, where string) {
	for _, l := range labels {
		switch l = strings.TrimSpace(l); strings.ToLower(l) {
		case "human-gate", "human gate", "gate:human", "gate: human":
			return true, "label " + l
		}
	}
	for _, m := range []string{"[human gate]", "[human-gate]"} {
		if strings.Contains(strings.ToLower(title), m) {
			return true, "title marker " + m
		}
	}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(line)), ">"))
		if line == "gate: human" || line == "gate:human" {
			return true, "body line 'Gate: human'"
		}
	}
	return false, ""
}
