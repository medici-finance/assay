package main

import (
	"github.com/medici-finance/assay/deskcore/issueflow"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/streamview"
)

type Stream struct {
	Name string
	Dir  string // absolute path to the stream directory
	// Root is the --root this stream was discovered under.
	// In a single-root run every stream carries the same value; in a multi-root run
	// it is what routes a stream to its own STATUS.md and its own registers.
	Root string
	// Repo is the optional `repo:` frontmatter field — the owning repo in
	// <owner>/<name> form, "" when absent. A stream lives in exactly ONE repo:
	// statusgen validates the form, requires every stream under one root to agree,
	// hard-errors when two roots claim the same repo, and surfaces the value in
	// STATUS.md and `--gate-scores` output.
	Repo   string
	Status string // active | paused | parked | done
	// Spec is the optional `spec:` frontmatter key — the repo-relative scoping doc
	// this stream was scaffolded FROM (attention-budget/04). An active stream must
	// cite one whose §8.1 header is approved or routed (the `stream-source`
	// lint); a parked stream may cite a `draft`. "" when absent.
	Spec     string
	Priority string // P0 | P1 | P2
	Track    string // product | platform | ecosystem | ""
	Issues   []int
	External string
	// Tiering: free-text dispatcher guidance (e.g. "implement=sonnet verify=fable"),
	// nil when the frontmatter field is absent, non-nil (incl. "") when present.
	// Never enforced, never a Next-up score input (F-09 scope note).
	Tiering *string
	// MaxConcurrent: per-stream cap overrides the global perStreamCap. Optional;
	// nil when absent (uses perStreamCap). When present, 1 <= value <= perStreamCap
	// — it restricts the cap, never widens it.
	MaxConcurrent *int
	// Serves: the business goal this stream serves — example-app | example-service |
	// assay | platform | "" (untagged, roadmap deck).
	Serves string
	// Theme: optional stream README `theme:` frontmatter key — a render-style
	// selector for the cadenced roadmap artifacts (statusgen/13). "" when absent
	// (no marker). A value outside the mapped render-style set is NOT dropped: it
	// renders as a VISIBLE "unmapped theme: <value>" marker on the deck, the same
	// untagged-renders-visibly philosophy as the Serves handling.
	Theme string
	// Owner: optional stream owner, from the README frontmatter; "" when absent.
	Owner string
	// Board: optional `board:` frontmatter key. "generated" opts the stream
	// README's Briefs table into the marker-wrapped generated region
	// (derived-board/04): the authoring columns (#, title, wave, effort) are
	// written from brief frontmatter by `statusgen regen --readmes` and a hand
	// edit to them is a `statusgen --lint` PROBLEM (rule 47). "" (absent) leaves
	// the table hand-maintained, as today. Trimmed at parse.
	Board string
	// Traced opts this stream into the untraced-brief traceability check
	// (registers-v1 §6.5, sdlc/02): when true, a brief in this stream that is
	// in-progress or later and names no `satisfies:` raises the untraced-brief
	// NOTICE. false (the default, from an absent `traced:` frontmatter key) holds
	// the whole stream out of that check — a corpus-wide untraced sweep over legacy
	// briefs that predate the requirement register is noise, and §4.5 says a new
	// check lands opt-in, advisory-first.
	Traced bool
	// Mission is the optional authored `mission:` frontmatter block — outcome,
	// success criteria with evidence references, commitments and exclusions —
	// parsed by parseMissionBlock. nil when the block is absent (every legacy
	// stream: no migration is required) AND when it is present but invalid;
	// the two are told apart by MissionDiagnostics, which is non-empty exactly
	// when the block is present and invalid. An invalid block is never
	// replaced by legacy README prose: precedence is authored > legacy prose >
	// absent, and a broken authored block is diagnosed, not substituted
	// (docs/stream-view-contract.md). Path evidence refs are stored with an
	// empty Repo; the stream-view identity qualifies them.
	Mission            *streamview.Mission
	MissionDiagnostics []string
	Briefs             []Brief
	// Placeholders are the issue-loop placeholder rows (schema: placeholder-v1)
	// parsed from this stream's issue-<NN>.md files. Each is also appended to
	// Briefs as a synthetic row so the whole Next-up pipeline treats it as a
	// first-class candidate; the separate slice is retained for
	// placeholder-specific machinery — claim-awareness keyed on the issue number.
	// nil when the stream has no placeholders.
	Placeholders []Placeholder
	LastTouch    time.Time
	// Archived is true for a stream loaded from docs/archive/<stream> rather than
	// docs/streams/<stream> — a whole, completed stream moved off the active board
	// (streamarchive.go). An archived stream is NEVER part of the active stream set
	// that drives the board, the per-stream checks, or the history append; it joins
	// ONLY the edge-resolution universe so a depends:/unblocks:/affects: reference
	// into completed work still resolves (loadArchivedStreams). false for every
	// active stream.
	Archived bool
	// MilestoneOptIn is true when the README's top-level reader-requirements
	// envelope names the milestone-v1 schema (spec/milestone-v1.md, stream
	// opt-in); MilestoneOptInErr is set when that envelope is unreadable. A
	// legacy stream has neither, and its milestones/ directory is never read.
	// MilestoneReqs is that envelope, assessed against this reader's
	// advertisement before any record is read.
	MilestoneOptIn    bool
	MilestoneOptInErr error
	MilestoneReqs     readercaps.Requirements
	// Milestones is the milestone-v1 plan for an active stream that opted in or
	// whose envelope is unreadable (coverage unknown) (milestones.go); nil for
	// every legacy, non-opted-in or archived stream.
	Milestones *MilestonePlan
	// MilestoneReadiness is the canonical post-scan result, including coverage
	// gaps and required parked work; it grants no dispatch admission.
	MilestoneReadiness *evaluation.ReadinessResult
	// MilestoneGraph is the combined graph that result was evaluated over, kept
	// so a report walks the canonical edges instead of parsing them again. nil
	// when the scan had no milestone record and no start requirement.
	MilestoneGraph *retainedMilestoneGraph `json:"-"`
}

type Brief struct {
	IntakeAssessment issueflow.IntakeAssessment
	Num              string // "01", "12a"
	Title            string
	// RawCell is the raw, un-unwrapped text of the `Brief` column cell as read
	// from the stream README table (before unwrapTitleLink strips a `[text](url)`
	// link to its text). It preserves a ROW-level re-home marker — the rendered
	// `[homed→<owner>/<repo>]` marker (emit.go) or explicit retirement wording a
	// human wrote into that one cell — so the board-honesty re-homed class can key
	// on the ROW's own marker instead of a stream-level README inference
	// (statusgen #709). "" for a legacy/unparsed row; never a Next-up input.
	RawCell  string
	Wave     int
	Effort   string
	Status   string // todo | in-progress | implemented | verified | done | blocked | withdrawn
	Verified string // "" = unset
	Reviewed string // "" = unset
	// StaleRef is the finding ID when THIS brief is named by an unresolved
	// finding's affects: entry (`<stream>/<NN>` or `<stream>/brief-<NN>`). It is
	// both a display marker (`⚠ <id>` in the Incomplete-briefs listing) and a
	// hard Next-up exclusion, so only a brief-SPECIFIC affects entry may set it:
	// a bare-stream entry (`affects: <stream>`) is a stream-level annotation and
	// must never be broadcast to every brief in the stream — it would
	// silently lock the whole stream out of dispatch. Stream-level findings are
	// surfaced by their own machinery instead (Unresolved-findings table, the
	// roadmap top-blocker cell and health rules, DORA findings-per-group).
	StaleRef string
	Depends  []string // typed deps from brief-v1 frontmatter ("<stream>/<NN>"); nil for legacy
	// Unblocks is the typed `unblocks:` list from brief-v1 frontmatter, wired the
	// same way as Depends; nil for legacy. It is read ONLY by the critical tier's
	// reciprocated dependency graph (buildReciprocatedRevDeps): an edge A→B counts
	// toward B's high-unblocks arm only when B lists A here. Never a score input.
	Unblocks []string
	Schema   string // "brief-v1" from frontmatter; "" for legacy (non-brief-v1)
	// Gates are the brief-v2 `gates:` reserved edges, wired from BriefFile
	// (graph-execution/01) for the eligibility evaluator (eligibility.go) — nil
	// for a brief-v1/legacy brief. GATING: an unsatisfied or could-not-check
	// gates: edge HOLDS the brief (evaluateEligibility), consumed by
	// eligibleBase (nextup.go) and briefFrontierState (drivefrontier.go)
	// instead of either walking Depends alone.
	Gates []GraphEdge
	// Feathers are the brief-v2 `feathers:` reserved edges, wired the same way.
	// NEVER a hold: an unsatisfied or could-not-check feathers: edge is
	// reported as a NOTICE only (verdict eligible-with-notice).
	Feathers []GraphEdge
	// Handoffs are the producer's `handoffs:` entries (graph-execution/45),
	// wired from BriefFile for the eligibility evaluator; nil without the key.
	Handoffs []BriefHandoff
	// Value is the optional brief-v1 `value:` field — low | med | high, "" when
	// absent (treated as med). A Next-up score input:
	// the explicit worth of a brief, separate from priority and staleness.
	Value string
	// Blocked is the optional await/unblock state for placeholder-v1 briefs.
	// "" = not blocked; "awaiting-issue-response" = worker
	// has a blocking question posted on the GitHub issue. statusgen excludes
	// blocked placeholders from Next-up; the scanner (brief 02, wired in 04)
	// clears the field when a non-bot comment answers the question.
	Blocked string
	// ExecTier is the optional brief-v1 `exec-tier:` field — "any" or
	// "strong"; "" when absent (treated as "any"). A Next-up marker, NEVER a
	// score input (F-09 scope note). Wired from the brief
	// file's frontmatter into the README row by checkBriefFiles, same pattern
	// as Value/Depends/Schema.
	ExecTier string
	// Gate is the brief-v1 `gate:` field — "model" or "human"; "" for legacy
	// (no brief-v1 frontmatter). Wired from the brief file's frontmatter into
	// the README row by checkBriefFiles (needed at
	// render time for Awaiting-board segmentation by blocker owner).
	Gate string
	// BlockedBy is the optional brief-v1 `blocked-by:` field — "env" when the
	// brief is blocked on infrastructure/environment; "" otherwise or for
	// legacy (marks the env-blocked segment in the
	// segmented Awaiting board).
	BlockedBy string
	// HomedIn is the optional brief-v1 `homed-in:` field — "<owner>/<repo>" when
	// the brief's deliverable was re-homed to another repo than this board;
	// "" = local (the default) or legacy. Wired from the brief file's frontmatter
	// into the README row by checkBriefFiles, same pattern as Value/ExecTier, and
	// only when the shape is valid. A non-empty value is an eligibility exclusion
	// (held out of THIS board's Next-up) + a display marker carrying the target
	// repo — NEVER a Next-up score input (F-09 scope note).
	HomedIn string
	// IssueRefs are the FULL `owner/repo#N` refs of the issues this row addresses:
	// an issue-loop placeholder's own issue, or a brief's `issues:` entries resolved
	// against the stream's declared `repo:` (a stream with no repo resolves none).
	// Read ONLY by the critical tier's main-red arm, to recognise a main-red FIX
	// against the tracking issues the --main-health input names. Never a score input.
	IssueRefs []string
	// Measures is the optional brief-v1 `measures:` field — the name of the
	// process queue this brief instruments (a metric, alarm or report ABOUT that
	// queue). nil when the field is absent, which is the neutral default: an
	// ordinary brief is not an instrumentation brief and this field never
	// touches it. Present (incl. "") means the drain-before-instrument gate
	// applies — see eligible()/queueBlocks in nextup.go. An eligibility
	// exclusion only: NEVER a Next-up score input (F-09 scope note).
	Measures *string
	// Evidence is the body of the `## Evidence` section from the brief file;
	// "" when absent or legacy. Wired from BriefFile into the README row by
	// checkBriefFiles (read at render time to
	// classify VERIFY:PASS / VERIFY:FAIL for Awaiting-board segmentation).
	Evidence string
	// DeliverableRepo is the optional brief-v1 `deliverable_repo:` field — an
	// ALIAS (a key in docs/streams/graph-repos.yaml's `repos:` map) naming the
	// repo this brief's deliverable actually lands in, when that differs from
	// the repo the brief FILE itself lives in (a multi-repo convention: code
	// briefs land via sibling PRs). "" when absent. Read by
	// the sibling-merge-unreconciled detector (siblingmerge.go) as one of the
	// three sibling-set derivation sources; NEVER a Next-up score input.
	DeliverableRepo string
	// TrackedIn is the optional brief-v1 `tracked-in:` list — `<alias>#<N>`
	// refs (§3.3 grammar) naming a SIBLING ISSUE this brief is tracked by. It
	// exists for the withheld-identifier shape: a
	// PUBLIC sibling PR that deliberately omits the private brief id carries
	// an `Issue: #<N>` trailer instead, and a plain id match false-negatives on
	// exactly the PRs the self-containment rule is working correctly on. nil
	// when absent.
	TrackedIn []string
	// Delivery is the optional brief-v1 `delivery:` list of structured
	// delivery claims — what merged
	// WHERE and how much of the brief it covers, e.g.
	// `{in: "sib#136", covers: full}`. nil when absent. Read by the
	// sibling-merge-unreconciled detector as the one acknowledgement that can
	// release its hold, and by reconcile (briefdelivery.go, #2703): a
	// `covers: partial` entry naming the reconciled repo marks that merged PR
	// as work in progress, never the implementation. It can only REMOVE a
	// witness — it is never a witness itself.
	Delivery []DeliveryClaim
	// MergedInSibling is set by the sibling-merge-unreconciled detector
	// (siblingmerge.go), NOT from frontmatter: the
	// display target ("<owner>/<repo>" or, when withheld, the alias) of a
	// SIBLING repo whose history names this TODO row and whose merge is
	// neither covered by an acknowledged `delivery: covers: partial` claim
	// nor merely claimed-full-but-unlanded. "" otherwise, including for
	// in-progress rows — an in-progress row
	// is surfaced (via a NOTICE) but never excluded. Read by eligibleBase
	// (nextup.go) as an eligibility exclusion in the same shape as HomedIn;
	// NEVER a Next-up score input.
	MergedInSibling string
	// PhantomHeld is set by applyPhantomHolds (boardhonesty.go), NOT from
	// frontmatter: "<class> (<evidence>)" for a TODO row the board-honesty
	// classifier caught on STRONG evidence only — a merge whose `Brief:` trailer
	// names this brief, or a pointer row whose own cell carries a re-home marker
	// and whose brief file is gone. A text mention in a brief body (de-housed,
	// deliverable lands in, deferred) is never strong. "" otherwise. Read by
	// eligibleBase (nextup.go) in the same shape as HomedIn/MergedInSibling and
	// NAMED in NextUp.PhantomElsewhere; NEVER a score input.
	PhantomHeld string
	// PhantomFlip is set with PhantomHeld for an already-merged-unflipped hold:
	// phantomFlipHeld when the reconcile's own lint hold refuses to write the row,
	// phantomFlipUnchecked when it could not evaluate it (PhantomHeld then names which).
	// Neither is cleared by reconciling, so the board names each apart
	// (NextUp.PhantomFlip) with its own fix.
	PhantomFlip phantomFlipState
	// RecordOwed is set by applyRecordOwed (recordowed.go), NOT from frontmatter,
	// on a todo|in-progress row a merged PR delivered but the reconcile holds:
	// writing it to implemented would add a lint PROBLEM (§4.4 design record,
	// §4.5 decision issue or ruling). It names the delivery PR, what is missing
	// and the next act with its owner. Read by eligibleBase (nextup.go) as an
	// eligibility exclusion and rendered as "delivered, record owed"; NEVER a
	// score input, and nothing writes the row from it (#8008).
	RecordOwed *recordOwed
	// WithdrawnDate, WithdrawnReason and SupersededBy are the brief-v3
	// `withdrawn-date:` / `withdrawn-reason:` / `superseded-by:` frontmatter keys,
	// wired from BriefFile by checkBriefFiles (withdrawn.go). They describe a
	// brief whose README Status cell is the off-path `withdrawn` token: the date
	// it was withdrawn, why, and the successor brief id(s) the work moved to
	// (`<stream>/<NN>` in this repo, or a global `<cell>:<alias>:<stream>:<NN>`
	// id; empty = won't-fix, no successor). Display and lint inputs only —
	// NEVER a Next-up score input.
	WithdrawnDate   string
	WithdrawnReason string
	SupersededBy    []string
}

// DeliveryClaim is one entry of a brief's `delivery:` frontmatter list: a
// structured, human-authored record
// of a merged sibling PR and how much of the brief it covers. Entries are
// append-only history — a later `full` supersedes an earlier `partial`, and
// nothing is deleted.
type DeliveryClaim struct {
	// In is a "<repo-alias>#<N>" ref (§3.3 grammar) naming a MERGED pull
	// request; the alias resolves through graph-repos.yaml, never a bare
	// "#N", never a URL.
	In string
	// Covers is "full" or "partial". "partial" REQUIRES Note to name what is
	// still owed (shape only enforced here; the full delivery-claim lint is a
	// separate, not-yet-shipped follow-up).
	Covers string
	Note   string
}

type Finding struct {
	ID       string // "F-01" (legacy numeric) or "F-ws-token-expiry" (slug)
	Date     string // "2026-07-08"
	Title    string
	Affects  []string // "stream" or "stream/brief-01"
	Ack      string   // "" = unacked; else "YYYY-MM-DD <who>" (desk acknowledgement, F-09)
	Resolved bool

	// Bounded shelving (statusgen/06 — ISA-18.2 / EEMUA-191 alarm
	// rationalization). A park is a snooze, not a mute: it suppresses the
	// standing alarm for a BOUNDED window and then re-annunciates, louder. The
	// three fields are REQUIRED together when a finding is parked; a park missing
	// any one is a --lint PROBLEM (parkFieldProblems). All three empty = the
	// finding is not parked (its state is open, or resolved via Resolved). A park
	// never overrides Resolved: a resolved finding is resolved regardless of any
	// stale park fields.
	ParkedUntil  string // "YYYY-MM-DD" — REQUIRED bounded expiry; no open-ended parks (an unbounded park is a disguised resolve).
	ParkedBy     string // REQUIRED authorizing party, "human:<name>" vocabulary (same as lifecycle stamps); an agent cannot self-park.
	ParkedReason string // REQUIRED prose — why the finding is accepted-deferred.

	// Finding→control closure (coder-skills-review/03). Two OPTIONAL fields that
	// adapt procoder's blocking lessons-loop: a recurring bug class must land a
	// permanent adaptation before it counts closed.
	Class string // "recurring" | "one-off"; "" (absent) reads as one-off. Only a recurring-class finding is expected to name a control.
	// Control is a typed reference to the LANDED adaptation that closes the class —
	// a brief ID ("<stream>/<NN>"), a lint/check name, or a pinned-test path. ""
	// (absent) = no control named. A control naming a brief keeps the advisory
	// finding-without-control NOTICE listing the finding until that brief is done
	// (the brief is the tracked closure vehicle, read from the same board data); a
	// control naming a check/test/rubric is trusted as already landed. Advisory
	// only this phase — see findingcontrol.go and spec/registers-v1.md § FINDINGS.
	Control string

	// Corrective-action effectiveness record (iso-9001/03). REQUIRED TOGETHER, or
	// none: the command that re-establishes the failure mode is gone, the date it
	// was run (YYYY-MM-DD), and who ran it. See effectiveness.go.
	Effectiveness     string
	EffectivenessDate string
	EffectivenessBy   string
}
