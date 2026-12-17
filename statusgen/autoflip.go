package main

// Model-path verified → done auto-flip (methodology-metrics/39).
//
// WHAT THIS REMOVES FROM A HUMAN'S DAY, AND WHAT IT DOES NOT.
// A `gate: model` brief that reaches `verified` still needs its Reviewed cell
// stamped before it can read `done`. That stamp was being transcribed by hand
// from a review that already exists on GitHub — the reviewer App's APPROVED
// review on the PR that merged the work. Transcription is not judgement, and
// the lag was measured in days. This file derives the stamp instead.
//
// It does NOT weaken any gate:
//
//   - `gate: human` briefs are not candidates. They are filtered out before any
//     review is fetched, so the human path cannot be reached from here at all.
//     (verify-gate-close.yml remains the sole writer of a human:<name> stamp.)
//   - The evidence is a REVIEW OBJECT, not text. Not a comment, not a body
//     string, not a marker someone can type into a brief. A forged text marker
//     is precisely how a brief was once closed on a review that never happened.
//   - The approval must REPORT itself at the PR's MERGED HEAD. A review whose
//     `commit_id` names an earlier commit does not flip anything. State the
//     strength of that correctly: `commit_id` is not an established staleness
//     signal (rule 40 in docs/brief-rules.md — one observed disagreement with
//     the head named in a review body, direction and frequency unmeasured), so
//     this comparison is a best-effort filter that is trustworthy in the
//     REFUSING direction and proves nothing in the passing one. A matching SHA
//     does not establish that the approval is current; it only fails to
//     contradict it.
//   - Every failure is a NON-FLIP. A refusal (no App approval / a stale one)
//     and a could-not-check (no reviewer App configured, no merged PR resolves,
//     gh unreadable) both leave the brief at `verified` and both are reported.
//     "Could not confirm" is never recorded as "confirmed".
//   - There is no override. No flag, no environment variable, no fixture path
//     skips the corroboration — TestAutoFlipNoOverride pins it.
//
// What a human still signs off after this lands is unchanged: every
// `gate: human` brief, every irreversible brief, and the reviewer App's review
// itself — which is a review of the CODE, made before the merge, by a
// participant this brief does not touch. This step only transcribes a verdict
// that was already rendered.
//
// WHAT THE FLIP DEPENDS ON, AND WHAT IT DOES NOT RE-CHECK.
// The precondition is exactly three facts: the README row currently reads
// `verified`; the brief's evidence COVERAGE is `released` (graph-execution/03,
// coverage.go) — every mandatory claim resolves `pass` at the item's revision;
// and the merge PR carries an APPROVED review OBJECT from the roster's
// `reviewer=` App reporting itself at that PR's merged head. Nothing else is
// consulted.
//
// THE COVERAGE PRECONDITION (graph-execution/03) IS THE ONE PLACE THE
// `verified` STAMP THIS FLIP PROMOTES IS RE-CHECKED. Every other sentence in
// this header describing what the flip does NOT re-check about `verified`
// predates that brief and is otherwise still true: this flip still does not ask
// who ran the Verify table, whether that identity differs from the
// implementer, or whether the Evidence names a real run — evidenceactor.go's
// attribution stays advisory, unchanged by this brief (it is explicitly
// out-of-scope there). What changed is narrower and specific: the flip now
// refuses — reported, never silent, and the dry-run prints the claim(s) — when
// coverage computes `released: false` for the brief, i.e. when a mandatory
// claim is missing, errored, could-not-check, wrong-revision, or an outright
// fail. That is a DETERMINISTIC, offline re-check of the record the `verified`
// cell rests on, not a re-litigation of who wrote it.
//
// What the flip still does NOT re-check, even after graph-execution/03: WHO ran
// the Verify table, or whether that identity differs from the implementer —
// coverage establishes THAT every mandatory claim resolved `pass`, never WHO
// produced the witness behind it. That gap matters concretely rather than
// theoretically: a corpus sweep on 2026-08-13 measured
// 141 README rows at `verified`/`done` and flagged 92 of them (65%) as resting
// on text the implementing identity wrote about itself, with 1 more of
// unresolved identity — the standing `F-verify-self-attest` finding.
//
// So state the trade rather than implying it away: this flip WILL promote an
// unbacked `verified` to `done` whenever the merge PR carries the App
// approval. What it adds to such a row is real and tamper-evident — an App
// review OBJECT of the code, which no free-text stamp provides — but it is a
// review of the CODE, not of the verification. `done` after this change means
// "someone stamped verified, AND the reviewer App approved the merge PR", not
// "the verification was independent". Closing the self-attestation gap is
// F-verify-self-attest's job and is not attempted here.
//
// ROW CLASSES THIS FLIP DOES NOT COVER (no silent caps — each stays put and is
// reported, none is silently skipped):
//
//   - `gate: human` briefs — filtered before any fetch, by design.
//   - briefs with no `gate:` at all (legacy, no brief-v1 frontmatter) — not
//     `model`, so not candidates.
//   - rows at any status other than exactly `verified` — `implemented`,
//     `in-progress`, `todo` and already-`done` rows are never touched.
//   - briefs whose stream resolves no owning repo (`repo:` frontmatter or
//     ASSAY_HOME_REPO) — COULD-NOT-CHECK.
//   - briefs whose last commitScanDepth commits resolve no merged PR — the
//     desk commits Evidence straight to main, so a brief closed that way may
//     have no merge PR within the window at all. COULD-NOT-CHECK.
//   - PRs whose reviews cannot be read, or that report no head commit —
//     COULD-NOT-CHECK.
//   - approvals whose `commit_id` does not match the merged head — REFUSED,
//     with the caveat about that signal's strength recorded above.
//   - candidate PRs that are not THIS brief's delivering PR — a bulk
//     brief-migration/reformat shape (bulkMigrationReason), a `Brief:` trailer
//     naming a DIFFERENT brief, or an `Authors:`-only authoring PR — are not
//     credited; the resolver walks past them to older commits
//     (attributeCandidate). Walking past NEVER removes the approval
//     requirement: every candidate the walk reaches must itself carry the App
//     APPROVED at its own merged head, or the brief is refused exactly as it
//     would have been had that candidate been credited.
//   - a candidate PR with no `Brief:` trailer, or several — COULD-NOT-CHECK
//     (which brief it delivered is not a readable fact).
//   - a candidate PR whose changed-file list cannot be read in full —
//     COULD-NOT-CHECK, never a guess from a truncated list.
//
// HOW THE DELIVERING PR IS FOUND (#1838). Two resolvers, in this order:
//
//  1. BY TRAILER. The forge is asked for merged PRs whose body names this brief
//     in a `Brief:` trailer (PRsNamingBrief). Each hit is re-read and judged by
//     the same attributeCandidate rule the history walk uses, so the search is
//     only ever a hint: a PR is credited only when its own single `Brief:`
//     trailer names THIS brief. EVERY credited PR must carry the App approval
//     at its own merged head, or the brief is refused naming it. The newest
//     credited PR is the one the stamp cites. This is the resolver that finds
//     a delivering PR which never touched the brief FILE: the usual case, since
//     a delivery changes code and the board row, not the brief text.
//     Only a PR merged into the repo's default branch is a delivery; a hit
//     merged into any other branch is walked past (its code may never have
//     reached the default branch).
//     A PR body stays editable after merge, and the App's approval binds the
//     head commit, not the body. So a hit is credited only when its body was
//     last edited at or before its merge (trailerBodyProblem): the trailer it
//     merged with. A hit edited later, or whose edit time cannot be read or
//     ordered, is COULD-NOT-CHECK naming it. It is never credited, and it never
//     ends the guard below.
//  2. BY THE BRIEF FILE'S HISTORY (the walk above). With a trailer-resolved
//     delivery in hand, the walk is the GUARD over later changes: every PR that
//     touched the brief file after that delivery merged must itself be
//     App-approved at its head, exactly as before. The guard passes over the
//     delivery itself and each change whose merge time is known to predate it,
//     and keeps walking: log order is commit order, not merge order. An
//     unknown merge time is never "before". With no delivery in hand, the walk
//     is also the resolver, exactly as before.
//
// In both resolvers an EVIDENCE-ONLY or STATUS-ONLY PR is not a candidate: a PR
// whose diff touches only `## Evidence` sections, verify-outcome records, stream
// README status cells and STATUS.md (evidenceOnlyReason, evidenceshape.go). It
// is the PR form of the verifier's own direct-to-main Evidence commit, and that
// commit already resolves no PR and asks for no approval. Before #1838 the walk
// met such a PR first (it is the newest change to the brief file) and demanded
// the reviewer App's approval of it. Evidence PRs merge on a human approval, so
// every PR-landed PASS was refused. #1838 keyed the exclusion to the author
// (the roster's verifier App), so the same diff from any other author was still
// a candidate and still stalled the flip; verify-reset/07 keys it to the diff
// shape alone, and never to an author, a branch name or other free text. A
// diff the forge did not fully report is never Evidence-only.
// candidateGate is the one place that exclusion is applied, and
// TestApprovalOnlyViaCandidateGate pins that approvalAtHead has no other caller.

import (
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/workref/trailers"

	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ---- the seam ----------------------------------------------------------------------

// prReviewState is one pull request reduced to the facts the flip judges: was
// it merged, what commit was its head when it merged, and what reviews does it
// carry (each with the commit it was submitted against).
type prReviewState struct {
	Merged  bool
	HeadSHA string
	Reviews []ghReview
	// GitLab-only (forge-neutral/02's corroboration rule). On GitLab CE approvals
	// do NOT reset on push, so the approval flag alone is not proof of an at-head
	// verdict — the desk writes the head SHA into a verdict NOTE, and that pinned
	// SHA read back is what carries the at-head property (identity.md §corroboration;
	// pilot steps A9/B4). Approvals lists the logins that approved the MR; Notes
	// carries the MR discussion notes scanned for a reviewer-authored head-pin. Both
	// are empty on the GitHub path, where CommitOID on a review carries the head tie.
	Approvals []string
	Notes     []glNote
	// MergedAt is when the PR merged; zero when the source does not report it.
	// It orders a trailer-resolved delivery against the brief file's later
	// changes (the history walk's guard stops at changes that predate the
	// delivery). Zero never ends the guard early: an unordered PR is judged.
	MergedAt time.Time
}

// glNote is one GitLab merge-request note reduced to what corroboration reads: who
// authored it and its body (scanned for the pinned head SHA).
type glNote struct {
	Author string
	Body   string
}

// modelFlipSource supplies those facts. The live implementations shell out to
// git and gh (ghModelFlipSource below) or, for a GitLab reviewer, to git and
// deskread (deskreadModelFlipSource, autoflip_gitlab.go); tests substitute a
// fake or a stub deskread, so no test ever touches the network or a real brief.
type modelFlipSource interface {
	// CommitsTouching returns commit SHAs that touched relPath, newest first,
	// at most limit of them.
	CommitsTouching(root, relPath string, limit int) ([]string, error)
	// MergedPRForCommit returns the merged pull request that sha BELONGS TO —
	// i.e. whose merge commit or head commit IS sha, OR that genuinely
	// INTRODUCED sha as one of its own branch commits (the merge-committed
	// intermediate-commit case; see mergedPRForCommit). ok is false when none is.
	MergedPRForCommit(repo, sha string) (int, bool, error)
	// PRShape returns the diff/body shape of a candidate PR — its COMPLETE
	// changed-file list, its Brief:/Authors: trailer count and its Brief:
	// trailer values — the facts attributeCandidate judges to tell this brief's
	// delivering PR from any other PR that touched the brief file. It errors
	// rather than return a truncated file list.
	PRShape(repo string, pr int) (prShape, error)
	// ReviewState returns the PR's merge state, merged head and reviews.
	ReviewState(repo string, pr int) (prReviewState, error)
	// PRsNamingBrief returns merged PRs whose body the forge reports as naming
	// briefKey (the canonical "<stream>/<NN>") in a `Brief:` trailer. It is a
	// HINT (a full-text search can over-match); every hit is re-read with
	// PRShape and credited only by attributeCandidate.
	PRsNamingBrief(repo, briefKey string) ([]int, error)
	// PRBodyEditedAt returns when pr's body was last edited; zero when it never
	// was. A trailer-resolved credit rests on the body, and a body edited after
	// merge was never reviewed (trailerBodyProblem).
	PRBodyEditedAt(repo string, pr int) (time.Time, error)
}

// ---- outcomes ----------------------------------------------------------------------

type flipOutcome int

const (
	// flipUnchecked — the corroboration could not be MADE (no reviewer App in
	// the roster, no merged PR resolves, gh/git unreadable). Not a flip, and
	// deliberately distinct from flipRefused: an unanswered question must never
	// be filed as an answered one.
	flipUnchecked flipOutcome = iota
	// flipRefused — the corroboration was made and FAILED. Not a flip.
	flipRefused
	// flipDone — an App APPROVED review exists at the merged head. Flipped.
	flipDone
)

func (o flipOutcome) String() string {
	switch o {
	case flipDone:
		return "FLIPPED"
	case flipRefused:
		return "REFUSED"
	default:
		return "COULD-NOT-CHECK"
	}
}

// modelFlipResult is the per-candidate record. One line of the run's report.
type modelFlipResult struct {
	Brief   string
	Outcome flipOutcome
	PR      int
	SHA     string
	Stamp   string
	Reason  string
	// Misconfig marks a COULD-NOT-CHECK that a human can FIX by correcting the
	// setup (no `reviewer=` App bound / no owning repo resolves), as opposed to a
	// structurally-unresolvable one (no merge PR in the window, a transient read).
	// Only the former keeps the run fatal — see reportAutoFlipModel (Fix B).
	Misconfig bool
}

// ---- the stamp ---------------------------------------------------------------------

// modelReviewedStamp renders the Reviewed cell. Date first (the repo-wide
// Reviewed-cell convention, and what the `done`-shape lint requires), then the
// reviewing App, then the PR number and the FULL head SHA the approval was
// submitted against — so any auto-flip is auditable back to the exact review
// object, not merely to "an approval on that PR". The SHA is not abbreviated:
// this cell is the audit record, and a short SHA is a lookup, not a fact.
func modelReviewedStamp(now time.Time, reviewer string, pr int, sha string) string {
	return fmt.Sprintf("%s %s (approved PR #%d @ %s)", now.Format("2006-01-02"), reviewer, pr, sha)
}

// reviewerIdentity is the accepted reviewer, resolved forge-aware from the trust
// roster's `reviewer=` role binding (forge-neutral/02, /07). Logins is the set of
// login renderings the reviewer is recognised under ON ITS FORGE — the GitHub
// `<slug>[bot]` / `app/<slug>` pair, or the bare GitLab service-account username —
// derived from the forge-qualified roster entry rather than by appending a literal
// `[bot]` regardless of forge. That literal was the #349 defect: on GitLab no
// `<slug>[bot]` account exists, so the flip could never match and silently never
// fired. Forge selects which corroboration rule decideModelFlip applies.
type reviewerIdentity struct {
	Logins  []string
	Forge   forgeKind
	Display string // the primary accepted login — the Reviewed stamp and report header
	// Unresolved, when non-empty, is a could-not-check reason: the reviewer role is
	// bound but to a forge this build does not understand, so no approval can be
	// matched. It is a MISCONFIGURATION (a human fixes the roster), distinct from
	// "no reviewer bound at all" (Logins empty AND Unresolved "").
	Unresolved string
}

// configured reports whether an accepted reviewer identity was resolved. A false
// return with Unresolved set is the unrecognised-forge could-not-check; with
// Unresolved empty it is "no reviewer= App bound".
func (r reviewerIdentity) configured() bool { return len(r.Logins) > 0 }

// modelReviewer resolves the accepted reviewer identity from the effective roster,
// forge-aware. It mirrors evidenceactor.go's verifier resolution: the reviewer's
// forge comes from ITS roster entry (BotIdents), the accepted login renderings from
// that entry's acceptedLogins(). A legacy roster with no forge-qualified ident for
// the slug defaults to a GitHub entry (the backward-compatibility rule). A reviewer
// bound to a forge this build does not understand is could-not-check naming the
// forge, never a pass (forge-neutral/07) — nothing flips.
func modelReviewer() reviewerIdentity {
	cfg := scanEffectiveConfig()
	slug := strings.TrimSpace(cfg.RoleBots["reviewer"])
	if slug == "" {
		return reviewerIdentity{}
	}
	// Default to a GitHub entry when the roster carries no forge-qualified ident for
	// the slug (a legacy roster), mirroring evidenceActorPolicyFromRoster.
	ident := scanBotIdentity{Forge: forgeGitHub, Slug: strings.ToLower(slug)}
	if got, ok := cfg.BotIdents[strings.ToLower(slug)]; ok {
		ident = got
	}
	if ident.Forge == forgeUnknown {
		return reviewerIdentity{Unresolved: fmt.Sprintf(
			"the reviewer role is bound to slug %q on forge %q, which this build does not understand "+
				"(it recognises github and gitlab) — no approval can be matched to the reviewer, so no "+
				"gate:model row is flipped by this run; an unrecognised forge is could-not-check, never a pass",
			slug, ident.ForgeRaw)}
	}
	logins := ident.acceptedLogins()
	if len(logins) == 0 {
		return reviewerIdentity{} // defensive: no trustable rendering on this forge
	}
	return reviewerIdentity{Logins: logins, Forge: ident.Forge, Display: logins[0]}
}

// loginInSet reports whether login (case-insensitively) is one of the accepted
// reviewer renderings.
func loginInSet(accepted []string, login string) bool {
	for _, l := range accepted {
		if strings.EqualFold(l, login) {
			return true
		}
	}
	return false
}

// noteBodyPinsSHA reports whether a GitLab note body pins headSHA — the FULL head
// SHA appears in the body (case-insensitive). It is the GitLab at-head signal: the
// desk writes the head SHA into the verdict note, and a note pinning an EARLIER SHA
// (a stale verdict) does not contain the current head and so does not corroborate.
// The full SHA is required, never a prefix — the same strength as approvedReviewAt's
// GitHub commit_id compare.
func noteBodyPinsSHA(body, headSHA string) bool {
	if headSHA == "" {
		return false
	}
	return strings.Contains(strings.ToLower(body), strings.ToLower(headSHA))
}

// commitScanDepth is how far back the brief file's history is walked looking
// for a commit that belongs to a merged PR. The desk commits Evidence straight
// to main, so the newest commits touching a brief usually have no PR at all;
// this walks past them to the merge that landed the work.
const commitScanDepth = 25

// ---- bulk-migration PR refusal ----------------------------------------------------
//
// A brief file's own commit history can resolve a merged PR that never delivered
// the brief's CONTENT at all — a fleet-wide reformat/migration PR that touched
// the file only because it rewrote every brief file's frontmatter shape. The
// motivating case: a downstream product repo's brief-v2 migration PR
// bulk-reformatted ten `security-hardening` briefs' files in one PR, and
// --auto-flip-model resolved THAT PR as each of the ten briefs' "delivering
// PR", crediting the migration's reviewer approval as if it had reviewed each
// brief's actual implementation.
//
// bulkMigrationReason names the PR's diff/body SHAPE — never its title, author
// or any other freeform text a migration could plausibly omit — that marks it as
// a bulk migration rather than a single brief's delivery:
//
//   - its diff touches ONLY docs/streams/** paths (a migration rewrites brief
//     FILES; it does not also touch the code/config/tests a real delivery
//     brief's Verify table exercises), or
//   - its body carries an unusually large number of `Brief:`/`Authors:`
//     trailer lines — the derived-board discipline's own signal that a PR is
//     about MANY briefs, not implementing one.
//
// The shape rule alone is not enough: this repo's own brief-v2 flag-day
// migration touched a changelog fragment, an upgrade note and a CI patch
// alongside its 165 brief files, and carried ONE `Brief:` trailer (the brief
// the migration itself was filed under) — so neither shape signal fires on it. The primary
// attribution signal is therefore the `Brief:` trailer itself
// (attributeCandidate): a PR is credited only when its single `Brief:` trailer
// names THIS brief; the shape rule stays as a secondary guard.
//
// A walked-past candidate is not a dead end: decideModelFlip keeps walking OLDER
// commits past it, so a brief whose real delivering PR sits further back in the
// same commitScanDepth window still resolves correctly. But walking past is
// never a way AROUND the approval rule — decideModelFlip checks every candidate
// it reaches for the App approval at its own merged head BEFORE judging its
// attribution, so an unapproved later change to the brief blocks the flip
// exactly as it did when the newest candidate was always the credited one. In
// the history walk the candidate is in the brief file's git history, which is
// immutable. The trailer resolver finds candidates by body alone, and a body is
// editable after merge, so there a body edited after merge is never credited
// (trailerBodyProblem, #1838).
type prShape struct {
	// Files is the PR's changed file paths, repo-relative, forward-slashed —
	// the COMPLETE list (PRShape errors rather than return a truncated one).
	Files []string
	// BriefTrailers is the count of `Brief:`/`Authors:` trailer lines in the PR
	// body, outside fenced code blocks (the same fence-aware grammar prlink.go's
	// ClassifyPRLink uses for the `Brief:` trailer alone).
	BriefTrailers int
	// Briefs is the canonical "<stream>/<NN>" key (canonicalBriefKey) of each
	// `Brief:` trailer VALUE in the body, outside fenced code blocks, in order.
	// `Authors:` trailers are counted in BriefTrailers but never appear here:
	// they name briefs a PR AUTHORED, not delivered.
	Briefs []string
	// Author is the PR author's login as the forge renders it (on GitHub the
	// `<slug>[bot]` form for an App). It is read for the record only: no
	// candidacy decision consults it (verify-reset/07; evidenceshape.go).
	Author string
	// RenamedFrom is the previous path of each renamed file (the REST
	// `previous_filename`). A rename lists only its NEW path in Files, so
	// evidenceOnlyReason judges these too.
	RenamedFrom []string
	// BaseRef is the branch the PR merged into, and DefaultBranch the repo's
	// default branch, both from the PR's own record. The trailer resolver
	// credits only a PR whose BaseRef is the DefaultBranch: a PR merged into a
	// side branch may never have reached it.
	BaseRef       string
	DefaultBranch string
	// MergeCommit and HeadCommit come from the same response as the PR body.
	// The delivery-binding planner checks both against separate observations.
	MergeCommit string
	HeadCommit  string
	CommitCount int
	// Patches maps a changed path to its unified-diff patch as the forge
	// reports it. A path with no entry had no patch reported (GitHub omits one
	// for a binary or very large diff), and evidenceOnlyReason then judges the
	// PR as NOT Evidence-only: an unseen hunk is never an Evidence hunk.
	Patches map[string]string
	// Heads maps a changed brief file or stream README to its content at the
	// PR's head commit: the frame the patch's new-side line numbers are read
	// against. A missing entry is unknown, never Evidence-only.
	Heads map[string]string
}

// offDefaultBranch reports whether the PR merged into a base other than the
// repository's default branch. Both done-path resolvers walk past such a PR
// (F1 on #1868, #8886); the reconcile's pull-list readers apply the same rule
// through ghPull.defaultBranchMerge.
func (s prShape) offDefaultBranch() bool { return s.BaseRef != s.DefaultBranch }

// bulkMigrationDocsPrefix is the path prefix a brief-migration/reformat PR's
// entire diff stays inside. A PR with at least one file OUTSIDE this prefix
// touched something a pure brief-file rewrite would not.
const bulkMigrationDocsPrefix = "docs/streams/"

// bulkMigrationTrailerThreshold is the fewest Brief:/Authors: trailers that
// marks a PR as being about many briefs at once rather than one (or a small
// stack of closely related ones). The motivating migration carried ten. Three
// is chosen so an ordinary PR that legitimately names itself plus one or two
// closely related briefs is never caught, while anything migration-shaped is.
const bulkMigrationTrailerThreshold = 3

// bulkMigrationReason reports why shape looks like a bulk brief-migration/
// reformat PR rather than a single brief's delivering PR, or "" when it does
// not. Either signal alone is sufficient; a migration PR need not trip both.
func bulkMigrationReason(shape prShape) string {
	if len(shape.Files) > 0 {
		onlyDocsStreams := true
		for _, f := range shape.Files {
			if !strings.HasPrefix(filepath.ToSlash(f), bulkMigrationDocsPrefix) {
				onlyDocsStreams = false
				break
			}
		}
		if onlyDocsStreams {
			return fmt.Sprintf("its diff touches only %s paths (%d file(s)) — a brief-migration/reformat shape, not a delivering PR",
				bulkMigrationDocsPrefix, len(shape.Files))
		}
	}
	if shape.BriefTrailers >= bulkMigrationTrailerThreshold {
		return fmt.Sprintf("its body carries %d Brief:/Authors: trailers — a bulk multi-brief shape, not a single delivering PR",
			shape.BriefTrailers)
	}
	return ""
}

// briefLikeTrailerRe matches a `Brief:` or `Authors:` trailer line (deskkit's
// trailer grammar: the key, a colon, then non-empty content on the same line).
// The first group is the key, the second the trimmed value.

// parseBriefLikeTrailers reads the Brief:/Authors: trailer lines in a PR body,
// skipping fenced code blocks — the same fence-aware grammar as prlink.go's
// ClassifyPRLink, so a trailer shown as a documentation example inside a code
// sample is never counted as a real one. It returns the count of both kinds
// (the bulk-shape signal) and the canonical key of each `Brief:` value (the
// attribution signal). It is parseLinkTrailers without the `Issue:` count.
func parseBriefLikeTrailers(body string) (count int, briefs []string) {
	count, briefs, _ = parseLinkTrailers(body)
	return count, briefs
}

// parseLinkTrailers is the one fence-aware link-trailer read. count and briefs
// are exactly parseBriefLikeTrailers' (the Brief:/Authors: count
// bulkMigrationReason reads never includes an `Issue:` line); issues is the
// number of `Issue:` trailers, returned SEPARATELY because only the --backfill
// walk reads it (derived-board/10 amendment B, #2703).
func parseLinkTrailers(body string) (count int, briefs []string, issues int) {
	for _, t := range trailers.Scan([]byte(body)) {
		switch t.Kind {
		case trailers.TrailerIssue:
			issues++
		case trailers.TrailerAuthors:
			count++
		case trailers.TrailerBrief:
			count++
			briefs = append(briefs, canonicalBriefKey(strings.TrimRight(t.Value, ".,;:")))
		}
	}
	return count, briefs, issues
}

// candidateVerdict is attributeCandidate's judgement of one merged, approved
// candidate PR against the brief being flipped.
type candidateVerdict int

const (
	// candidateCredit — the PR is this brief's delivering PR.
	candidateCredit candidateVerdict = iota
	// candidateWalkPast — the PR is demonstrably NOT this brief's delivering PR
	// (bulk-migration shape, a Brief: trailer naming another brief, or an
	// Authors:-only authoring PR); keep walking older commits.
	candidateWalkPast
	// candidateUnattributable — which brief the PR delivered is not a readable
	// fact (no Brief: trailer, or several); stop at could-not-check.
	candidateUnattributable
)

// attributeCandidate decides whether shape is briefID's delivering PR. It is
// only ever asked about a candidate that is merged AND App-approved at its own
// merged head (decideModelFlip checks that first), so a walk-past can change
// which approved PR is credited but never whether an approval was required.
// After the bulk-migration check its verdict is the shared trailer predicate's.
func attributeCandidate(shape prShape, briefID string) (candidateVerdict, string) {
	if why := bulkMigrationReason(shape); why != "" {
		return candidateWalkPast, why
	}
	return linkTrailerVerdict(shape.BriefTrailers, shape.Briefs, briefID)
}

// linkTrailerVerdict is the ONE trailer rule shared by attributeCandidate and the
// --backfill walk (briefauthoring.go's backfillTrailerWalkPast, derived-board/10
// amendment B), so the two readers cannot drift apart on what a trailer means. It is
// a variable only so a test can replace it and watch both callers change.
var linkTrailerVerdict = judgeLinkTrailers

// judgeLinkTrailers judges a candidate by its link trailers alone: briefTrailers is
// its Brief:/Authors: count and briefs the canonical key of each `Brief:` value
// (parseLinkTrailers).
func judgeLinkTrailers(briefTrailers int, briefs []string, briefID string) (candidateVerdict, string) {
	want := canonicalBriefKey(briefID)
	switch {
	case len(briefs) == 0 && briefTrailers > 0:
		return candidateWalkPast, "it carries only `Authors:` trailers — a brief-AUTHORING PR, not a delivery"
	case len(briefs) == 0:
		return candidateUnattributable, fmt.Sprintf("it carries no `Brief:` trailer, so whether it delivered %s is not a readable fact", want)
	}
	names := false
	for _, b := range briefs {
		if b == want {
			names = true
		}
	}
	switch {
	case !names:
		return candidateWalkPast, fmt.Sprintf("its `Brief:` trailer names %s, not %s", strings.Join(briefs, ", "), want)
	case len(briefs) > 1:
		return candidateUnattributable, fmt.Sprintf("it carries %d `Brief:` trailers (%s) — a PR body links exactly one brief",
			len(briefs), strings.Join(briefs, ", "))
	}
	return candidateCredit, ""
}

// ---- the decision ------------------------------------------------------------------

// decideModelFlip judges ONE candidate brief. It never writes.
//
// bfiles is the brief's `files:` declaration (briefFilesOf): when one is
// declared, only a PR whose diff touches one of those paths can be the
// delivering PR (verify-reset/07; briefFiles.overlaps). Every caller passes
// it; there is no variant without it, and a declaration that was never read
// (the zero value) is COULD-NOT-CHECK, never the trailer-only rule.
//
// Order matters: the held-contradiction read and the reviewer identity/repo
// are resolved BEFORE any fetch, so an unconfigured roster or a contradicted
// marker cost nothing and reach nothing.
func decideModelFlip(root string, s *Stream, path string, briefID string, evidence string, bfiles briefFiles, src modelFlipSource, rev reviewerIdentity) modelFlipResult {
	res := modelFlipResult{Brief: briefID, Outcome: flipUnchecked}

	if !bfiles.read {
		res.Reason = "the brief's `files:` declaration was not read, so which PR delivered it cannot be checked"
		return res
	}

	// A **VERIFY: PASS** marker is not a flip signal on its own when the same
	// Evidence entry contradicts it — a row not marked deferred still reading
	// HELD or could-not-check. Checked first and cheaply, ahead of any
	// reviewer-App fetch, exactly like the verify-gate card (verifyissues.go)
	// and closeVerify refuse on the same predicate: verifyPassHeldContradiction,
	// one wording, not three. A hold only before a latest PASS run that
	// verifyflip would credit is dropped here as verifyflip drops it
	// (verifyPassHeldWitnessed, #6767).
	if held, why := verifyPassHeldWitnessed(evidence, path); held {
		res.Outcome = flipRefused // the check WAS made (against this brief's own Evidence) and it failed
		res.Reason = fmt.Sprintf("Evidence reads %q on a row not marked deferred — a **VERIFY: PASS** marker is not a flip signal while a non-deferred row still says HELD/could-not-check; this brief's `verified` cell needs a re-run or an explicit deferral before the model autoflip will close it", why)
		return res
	}

	if !rev.configured() {
		res.Misconfig = true
		if rev.Unresolved != "" {
			// The reviewer role IS bound, but to a forge this build cannot match —
			// could-not-check naming the forge, a fixable misconfiguration.
			res.Reason = rev.Unresolved
			return res
		}
		res.Reason = "no `reviewer=` App bound in ASSAY_TRUSTED_BOT_SLUGS — there is no identity whose approval could be corroborated"
		return res
	}
	repo := s.Repo
	if repo == "" {
		repo = scanEffectiveConfig().HomeRepo
	}
	if repo == "" {
		res.Misconfig = true
		res.Reason = "no owning repo for this stream (`repo:` frontmatter / ASSAY_HOME_REPO) — no PR to read reviews from"
		return res
	}

	// Compare absolute forms: a root and a path of different relativity (an
	// absolute repository top with a path under a relative --root) make
	// filepath.Rel fail, and the raw path is then the wrong pathspec (#8647).
	rel, err := filepath.Rel(absOrSelf(root), absOrSelf(path))
	if err != nil {
		rel = path
	}
	commits, err := src.CommitsTouching(root, filepath.ToSlash(rel), commitScanDepth)
	if err != nil {
		res.Reason = fmt.Sprintf("could not read the brief file's history: %v", err)
		return res
	}

	// Resolver 1: the delivering PR by its `Brief:` trailer (#1838). A stop is a
	// candidate that fails its own approval or cannot be read; it ends the run
	// exactly as a failing walk candidate does.
	bfiles = bfiles.forRepo(repo)
	tr := resolveByTrailer(res, repo, bfiles, src, rev)
	if tr.stop != nil {
		return *tr.stop
	}
	out := walkBriefHistory(res, commits, filepath.ToSlash(rel), repo, src, rev, tr)
	if tr.searchErr != "" && out.Outcome != flipDone {
		out.Reason += "; " + tr.searchErr
	}
	return out
}

// walkBriefHistory is resolver 2 and, when resolver 1 credited a delivery, the
// guard over every change to the brief file since that delivery.
func walkBriefHistory(res modelFlipResult, commits []string, rel, repo string, src modelFlipSource, rev reviewerIdentity, tr trailerResolution) modelFlipResult {
	walked := append([]string(nil), tr.notes...)

	// Resolver 2 / guard: walk the brief file's history newest-first. Every
	// distinct merged PR the walk reaches is a CANDIDATE, judged in this order:
	//
	//  0. an Evidence-only or status-only PR (evidenceOnlyReason, by diff shape)
	//     is passed over, as the verifier's direct-to-main Evidence commits
	//     always were.
	//  1. its App approval at its own merged head (approvalAtHead) — a candidate
	//     that fails this ends the walk with that candidate's refusal or
	//     could-not-check, exactly as it would have when the newest candidate was
	//     always the credited one. Walking past a candidate therefore never
	//     removes an approval requirement; it only changes which APPROVED PR is
	//     credited.
	//  2. its attribution (attributeCandidate) — credited, walked past (not this
	//     brief's delivering PR), or unattributable (could-not-check). When
	//     resolver 1 already credited a delivery, attribution is settled: an
	//     approved PR that is not that delivery is walked past, and the
	//     delivery itself and each change known to predate it are passed over.
	//     The walk never STOPS at either: git log lists commits by commit date,
	//     not by merge order, so a change merged after the delivery can be
	//     listed below both. Every candidate in the scan window is judged.
	checked := map[int]bool{} // a commit's PR may repeat across commits; judge each candidate once
	for _, sha := range commits {
		n, ok, err := src.MergedPRForCommit(repo, sha)
		if err != nil {
			res.Reason = fmt.Sprintf("could not resolve commit %s to a pull request: %v", sha, err)
			return withWalked(res, walked)
		}
		if !ok {
			continue
		}
		if checked[n] {
			continue
		}
		checked[n] = true
		if tr.delivers(n) {
			continue // the delivery itself; a change merged later may still follow it in log order
		}

		g := candidateGate(res, n, repo, src, rev)
		if g.evidence {
			walked = append(walked, fmt.Sprintf("#%d (%s)", n, evidenceOnlyWhy))
			continue
		}
		cand := g.cand
		if tr.found() && tr.predates(g.mergedAt) {
			// Merged before the delivery: outside the guard. Keep walking. Log
			// order is commit order, not merge order, so a change merged after
			// the delivery may still be listed below this one (F2 on #1868).
			walked = append(walked, fmt.Sprintf("#%d (merged before the delivering PR #%d — outside the guard)", n, tr.credit.PR))
			continue
		}
		if cand.Outcome != flipDone {
			return withWalked(cand, walked)
		}
		if g.shapeErr != nil {
			cand.Outcome = flipUnchecked
			cand.Reason = fmt.Sprintf("could not read the diff shape of PR #%d: %v", n, g.shapeErr)
			return withWalked(cand, walked)
		}
		if g.shape.offDefaultBranch() {
			// The same side-branch rule resolver 1 applies (#8886): a commit on
			// the default branch can belong to a stacked PR that merged into
			// another base; that PR's merge is not the delivery.
			walked = append(walked, fmt.Sprintf("#%d (merged into %q, not the default branch %q — not a delivery)",
				n, g.shape.BaseRef, g.shape.DefaultBranch))
			continue
		}
		verdict, why := attributeCandidate(g.shape, res.Brief)
		if verdict == candidateCredit && !tr.files.overlaps(g.shape) {
			verdict, why = candidateWalkPast, tr.files.missWhy(res.Brief)
		}
		if verdict == candidateCredit {
			return cand
		}
		if tr.found() {
			walked = append(walked, fmt.Sprintf("#%d (%s)", n, why))
			continue
		}
		switch verdict {
		case candidateWalkPast:
			walked = append(walked, fmt.Sprintf("#%d (%s)", n, why))
			continue
		default: // candidateUnattributable
			cand.Outcome = flipUnchecked
			cand.Reason = fmt.Sprintf("PR #%d is App-approved at its merged head but cannot be attributed to %s: %s",
				n, res.Brief, why)
			return withWalked(cand, walked)
		}
	}
	if tr.found() {
		return tr.credit
	}
	res.Reason = fmt.Sprintf("no merged pull request resolves from the last %d commits touching %s", commitScanDepth, rel)
	if len(walked) > 0 {
		res.Reason = fmt.Sprintf("no merged pull request from the last %d commits touching %s is this brief's delivering PR", commitScanDepth, rel)
	}
	if tr.files.declared {
		// verify-reset/07: the delivering PR is one that touches the brief's
		// files:, and none was found by either resolver.
		res.Reason = fmt.Sprintf("no PR touches the brief's files (%s) — neither a `Brief:`-trailer PR nor a PR in the last %d commits touching %s",
			tr.files.describe(), commitScanDepth, rel)
	}
	return withWalked(res, walked)
}

// gatedCandidate is what candidateGate learned about one candidate PR.
type gatedCandidate struct {
	shape    prShape
	shapeErr error
	// evidence: Evidence-only or status-only by diff shape (evidenceOnlyReason)
	// — neither credited nor asked for an approval. When set, cand is unset.
	evidence bool
	// cand is approvalAtHead's verdict on the PR (flipDone = App-approved at its
	// merged head).
	cand     modelFlipResult
	mergedAt time.Time
}

// candidateGate is the ONE door every candidate PR goes through, from either
// resolver. It reads the PR's shape, passes over an Evidence-only or status-only
// PR (judged by diff shape, never by author) before any approval is asked of it, and otherwise returns approvalAtHead's
// verdict. A shape that cannot be read never excuses a PR: it is judged on its
// approval, and the caller reports the unreadable shape only after that.
// TestApprovalOnlyViaCandidateGate pins that approvalAtHead has no other caller,
// so no future resolver can demand an Evidence PR's approval again (#1838).
func candidateGate(res modelFlipResult, n int, repo string, src modelFlipSource, rev reviewerIdentity) gatedCandidate {
	var g gatedCandidate
	g.shape, g.shapeErr = src.PRShape(repo, n)
	if g.shapeErr == nil {
		if g.evidence, _ = evidenceOnlyReason(g.shape); g.evidence {
			return g
		}
	}
	g.cand, g.mergedAt = approvalAtHead(res, n, repo, src, rev)
	return g
}

// trailerResolution is resolver 1's outcome.
type trailerResolution struct {
	// credit is the newest trailer-credited delivering PR, App-approved at its
	// merged head (Outcome flipDone). Zero Outcome/PR when none was found.
	credit   modelFlipResult
	mergedAt time.Time // credit's merge time; zero when the source did not report it
	prs      map[int]bool
	// stop, when set, ends the run with this result (an unapproved or
	// unreadable delivery candidate).
	stop *modelFlipResult
	// notes are the hits that were not credited, for a non-flip reason.
	notes []string
	// searchErr is set when the search itself could not be read. The run then
	// falls back to the history walk alone (the pre-#1838 resolver), and the note
	// is kept on a non-flip reason. A failed search never becomes a flip.
	searchErr string
	// files is the brief's `files:` declaration both resolvers credit against.
	files briefFiles
}

func (t trailerResolution) found() bool         { return t.credit.Outcome == flipDone && t.credit.PR != 0 }
func (t trailerResolution) delivers(n int) bool { return t.found() && t.prs[n] }

// predates reports whether a change that merged at m landed before the credited
// delivery. An unknown time on either side is never "before": the guard keeps
// judging.
func (t trailerResolution) predates(m time.Time) bool {
	return !m.IsZero() && !t.mergedAt.IsZero() && m.Before(t.mergedAt)
}

// resolveByTrailer is resolver 1: the merged PRs that name this brief in their
// own `Brief:` trailer. Every hit goes through candidateGate (an Evidence-only
// PR is set aside first) and attributeCandidate. Every credited PR must be
// App-approved at its merged head, or the run stops on it.
func resolveByTrailer(res modelFlipResult, repo string, bfiles briefFiles, src modelFlipSource, rev reviewerIdentity) trailerResolution {
	t := trailerResolution{files: bfiles}
	hits, err := src.PRsNamingBrief(repo, canonicalBriefKey(res.Brief))
	if err != nil {
		t.searchErr = fmt.Sprintf("the `Brief:`-trailer search for %s could not be read (%v), so only the brief file's history was consulted",
			canonicalBriefKey(res.Brief), err)
		return t
	}
	seen := map[int]bool{}
	type credited struct {
		cand     modelFlipResult
		mergedAt time.Time
		overlaps bool
	}
	var got []credited
	for _, n := range hits {
		if seen[n] {
			continue
		}
		seen[n] = true
		g := candidateGate(res, n, repo, src, rev)
		if g.evidence {
			t.notes = append(t.notes, fmt.Sprintf("#%d (%s)", n, evidenceOnlyWhy))
			continue
		}
		if g.shapeErr != nil {
			stop := g.cand
			if stop.Outcome == flipDone {
				stop.Outcome = flipUnchecked
				stop.Reason = fmt.Sprintf("could not read the diff shape of PR #%d (it names %s in a `Brief:` trailer search): %v",
					n, canonicalBriefKey(res.Brief), g.shapeErr)
			}
			t.stop = &stop
			return t
		}
		if g.shape.offDefaultBranch() {
			// Merged into a side branch: its code may never have reached the
			// default branch, so it is not a delivery (F1 on #1868).
			t.notes = append(t.notes, fmt.Sprintf("#%d (merged into %q, not the default branch %q — not a delivery)",
				n, g.shape.BaseRef, g.shape.DefaultBranch))
			continue
		}
		verdict, why := attributeCandidate(g.shape, res.Brief)
		switch {
		case verdict == candidateWalkPast:
			t.notes = append(t.notes, fmt.Sprintf("#%d (%s)", n, why))
			continue
		case verdict == candidateUnattributable && len(g.shape.Briefs) == 0:
			continue // the search matched body text that is not a real trailer
		case verdict == candidateUnattributable:
			stop := g.cand
			if stop.Outcome == flipDone {
				stop.Outcome = flipUnchecked
				stop.Reason = fmt.Sprintf("PR #%d cannot be attributed to %s: %s", n, res.Brief, why)
			}
			t.stop = &stop
			return t
		}
		// A credited delivery. Its trailer must be the one it merged with: a
		// body edited after merge was never reviewed (S1 on #1868).
		if why := trailerBodyProblem(n, g.mergedAt, repo, src); why != "" {
			stop := g.cand
			stop.PR = n
			stop.Outcome = flipUnchecked
			stop.Reason = fmt.Sprintf("PR #%d names %s in a `Brief:` trailer, but %s — a trailer the PR did not merge with was never reviewed, so it can neither credit this brief nor end the guard over the brief file's history",
				n, canonicalBriefKey(res.Brief), why)
			stop = withWalked(stop, t.notes)
			t.stop = &stop
			return t
		}
		// Its approval at its own merged head is required.
		if g.cand.Outcome != flipDone {
			stop := withWalked(g.cand, t.notes)
			t.stop = &stop
			return t
		}
		ov := bfiles.overlaps(g.shape)
		if !ov {
			t.notes = append(t.notes, fmt.Sprintf("#%d (%s)", n, bfiles.missWhy(res.Brief)))
		}
		got = append(got, credited{g.cand, g.mergedAt, ov})
	}
	// Newest first among the credited PRs that touch the brief's files: (every
	// credited PR when none is declared): by merge time where both are known,
	// else by PR number. A credited PR that touches none of them is never the
	// delivering PR, but it was still held to its own approval above.
	var best *credited
	for i := range got {
		c := &got[i]
		if !c.overlaps {
			continue
		}
		if best == nil {
			best = c
			continue
		}
		switch {
		case !c.mergedAt.IsZero() && !best.mergedAt.IsZero():
			if c.mergedAt.After(best.mergedAt) {
				best = c
			}
		case c.cand.PR > best.cand.PR:
			best = c
		}
	}
	if best == nil {
		return t
	}
	t.credit, t.mergedAt = best.cand, best.mergedAt
	t.prs = map[int]bool{}
	for _, c := range got {
		t.prs[c.cand.PR] = true
	}
	return t
}

// trailerBodyProblem returns why PR n's body cannot be trusted as the one it
// merged with, or "" when it can: never edited, or last edited at or before
// its merge. An unreadable edit time, or an edit with no known merge time to
// order it against, is a problem, never a pass.
func trailerBodyProblem(n int, mergedAt time.Time, repo string, src modelFlipSource) string {
	edited, err := src.PRBodyEditedAt(repo, n)
	switch {
	case err != nil:
		return fmt.Sprintf("when its body was last edited could not be read (%v)", err)
	case edited.IsZero():
		return ""
	case mergedAt.IsZero():
		return fmt.Sprintf("its body was edited (%s) and its merge time is unknown, so the edit cannot be ordered against the merge",
			edited.UTC().Format(time.RFC3339))
	case edited.After(mergedAt):
		return fmt.Sprintf("its body was last edited %s, after it merged %s",
			edited.UTC().Format(time.RFC3339), mergedAt.UTC().Format(time.RFC3339))
	}
	return ""
}

// withWalked appends the candidates a walk passed over to a non-flip result's
// reason, so an operator sees every PR that was considered and why it was not
// credited.
func withWalked(res modelFlipResult, walked []string) modelFlipResult {
	if len(walked) > 0 && res.Outcome != flipDone {
		res.Reason += " — walked past (not credited as this brief's delivering PR; each entry says why): " + strings.Join(walked, ", ")
	}
	return res
}

// approvalAtHead reads candidate PR n's review state and applies the forge's
// corroboration rule. It returns res with PR/SHA filled and Outcome flipDone
// when the reviewer App approved n at its merged head; otherwise the
// could-not-check or refusal that candidate earns. The time is n's merge time
// as the source reported it (zero when unknown or unreadable). Its only caller
// is candidateGate (TestApprovalOnlyViaCandidateGate).
func approvalAtHead(res modelFlipResult, pr int, repo string, src modelFlipSource, rev reviewerIdentity) (modelFlipResult, time.Time) {
	res.PR = pr
	st, err := src.ReviewState(repo, pr)
	if err != nil {
		res.Reason = fmt.Sprintf("could not read the reviews of PR #%d: %v", pr, err)
		return res, time.Time{}
	}
	if !st.Merged {
		res.Reason = fmt.Sprintf("PR #%d is not merged", pr)
		return res, st.MergedAt
	}
	if st.HeadSHA == "" {
		res.Reason = fmt.Sprintf("PR #%d reports no head commit — nothing to corroborate an approval against", pr)
		return res, st.MergedAt
	}
	res.SHA = st.HeadSHA

	// From here the check WAS made, so every failure is a REFUSAL, not a
	// could-not-check. The corroboration rule is per forge (forge-neutral/02's
	// identity.md §corroboration): on GitHub the at-head tie is a review's own
	// commit_id; on GitLab CE — where approvals persist across a push — it is a
	// note by the reviewer pinning the head SHA, the approval flag alone being
	// insufficient.
	if rev.Forge == forgeGitLab {
		return decideGitLabFlip(res, pr, st, rev), st.MergedAt
	}
	return decideGitHubFlip(res, pr, st, rev), st.MergedAt
}

// decideGitHubFlip applies the GitHub corroboration rule: an APPROVED review by an
// accepted reviewer login whose commit_id equals the merged head. A stale approval
// (against an earlier commit) is REFUSED and names the signed commit.
func decideGitHubFlip(res modelFlipResult, pr int, st prReviewState, rev reviewerIdentity) modelFlipResult {
	for _, login := range rev.Logins {
		if _, ok := approvedReviewAt(st.Reviews, login, st.HeadSHA); ok {
			res.Outcome = flipDone
			return res
		}
	}
	// Distinguish "never approved" from "approved something else" — the second is
	// the stale-approval case and the operator needs to see which commit was signed.
	for _, login := range rev.Logins {
		if r, any := approvedReviewAt(st.Reviews, login, ""); any {
			res.Outcome = flipRefused
			res.Reason = fmt.Sprintf("PR #%d merged at %s but the %s approval is against %s — a stale approval does not close a brief",
				pr, st.HeadSHA, rev.Display, r.CommitOID)
			return res
		}
	}
	res.Outcome = flipRefused
	res.Reason = fmt.Sprintf("PR #%d carries no APPROVED review from %s", pr, rev.Display)
	return res
}

// decideGitLabFlip applies the GitLab CE corroboration rule: an approval by an
// accepted reviewer identity PLUS a note by that identity whose body pins the head
// SHA. The approval flag alone does NOT close the brief — on CE it persists across
// a push, so a verdict recorded against an older head would read as current; the
// note's pinned SHA is what ties the verdict to the head (identity.md; pilot A9/B4).
func decideGitLabFlip(res modelFlipResult, pr int, st prReviewState, rev reviewerIdentity) modelFlipResult {
	approved := false
	for _, a := range st.Approvals {
		if loginInSet(rev.Logins, a) {
			approved = true
			break
		}
	}
	if !approved {
		res.Outcome = flipRefused
		res.Reason = fmt.Sprintf("MR #%d carries no approval from %s", pr, rev.Display)
		return res
	}
	for _, n := range st.Notes {
		if loginInSet(rev.Logins, n.Author) && noteBodyPinsSHA(n.Body, st.HeadSHA) {
			res.Outcome = flipDone
			return res
		}
	}
	res.Outcome = flipRefused
	res.Reason = fmt.Sprintf("MR #%d is approved by %s but no note by that identity pins the head %s — on GitLab CE an approval persists across a push, so the at-head verdict lives in the note's pinned SHA, not the approval flag",
		pr, rev.Display, st.HeadSHA)
	return res
}

// ---- the run -----------------------------------------------------------------------

// autoFlipModel walks every stream, judges every `gate: model` brief whose
// README row reads exactly `verified`, and — for the ones a live App approval
// at the merged head corroborates — stamps the Reviewed cell and flips the row
// to `done` in the same write. Returns one result per CANDIDATE, so a refusal
// and a could-not-check are both reported rather than being an absence.
//
// dryRun makes the identical decisions and writes nothing.
//
// It never touches STATUS.md (single-writer rule).
func autoFlipModel(root string, streams []*Stream, src modelFlipSource, rev reviewerIdentity, now time.Time, dryRun bool) ([]modelFlipResult, error) {
	var results []modelFlipResult

	// The coverage precondition (graph-execution/03): computed ONCE for the
	// whole run, offline, before any candidate's live fetch (CommitsTouching /
	// MergedPRForCommit / ReviewState). This is the ONE place the `verified`
	// stamp autoFlipModel promotes is re-checked (see this file's header) — a
	// brief whose mandatory claims are not ALL `released` never reaches
	// decideModelFlip's network calls at all, cheapest check first, same as the
	// verifyPassHeldContradiction pre-check decideModelFlip already applies.
	coverage := evaluateCoverage(root, streams, coverageOptionsFor(root, nil))

	for _, s := range streams {
		// Per-stream, so one README is read once and written once even when
		// several of its rows flip in the same run.
		readmePath := filepath.Join(s.Dir, "README.md")
		raw := ""
		changed := false

		for _, path := range briefFilePaths(s) {
			bf, ok, err := parseBriefFile(path)
			if err != nil || !ok {
				continue // malformed (reported elsewhere) or legacy/opted-out
			}
			// THE HUMAN-GATE FILTER. Everything below this line is unreachable
			// for a gate:human brief — no PR is resolved, no review is fetched,
			// no result is even recorded. A brief with no gate: at all (legacy)
			// is not `model` either and is excluded by the same test.
			if bf.Gate != "model" {
				continue
			}
			_, num, okName := expectedBriefID(path)
			if !okName {
				continue
			}
			row := findRow(s, num)
			if row == nil || row.Status != "verified" {
				continue
			}

			// Coverage refusal: NOT a could-not-check — the coverage rule ran
			// (it is offline and always can) and it HELD, so this is a REFUSAL,
			// reported exactly like any other decideModelFlip refusal, and it
			// never reaches decideModelFlip's fetch. Absent-entry fails CLOSED
			// (`!ok ||`, not `ok &&`, review finding A2): today the coverage map
			// is built from the identical brief enumeration this loop walks, so
			// `!ok` is unreachable, but a future divergence between the two
			// walks must never silently fall through to the unchanged flip path.
			covID := s.Name + "/" + num
			cvg, ok := coverage[covID]
			if !ok || !cvg.Released {
				reason := coverageRefusalReason(cvg)
				if !ok {
					reason = fmt.Sprintf("coverage has no entry for %s — refusing rather than assuming released", covID)
				}
				results = append(results, modelFlipResult{
					Brief:   bf.Brief,
					Outcome: flipRefused,
					Reason:  reason,
				})
				continue
			}

			// The landing-identity binding (review S20, prerequisite 1): a row
			// whose Evidence carries a read-set token may be released by its
			// recorded read set, so the run must be the bound verifier's or a
			// roster human's, judged by the same flipProvenance the reconcile
			// fold and verifyflip run, before any fetch.
			if evidenceCarriesReadSet(bf.Evidence) {
				if refused := autoFlipProvenance(path, bf.Brief, bf.Evidence, cvg); refused != nil { // briefid:raw the result's label only, as on every result here
					results = append(results, *refused)
					continue
				}
			}

			res := decideModelFlip(root, s, path, bf.Brief, bf.Evidence, // briefid:raw label + attributeCandidate, which reduces it via canonicalBriefKey
				briefFilesOf(bf), src, rev)
			if res.Outcome != flipDone {
				results = append(results, res)
				continue
			}

			res.Stamp = modelReviewedStamp(now, rev.Display, res.PR, res.SHA)
			if dryRun {
				results = append(results, res)
				continue
			}
			if raw == "" {
				b, err := os.ReadFile(readmePath)
				if err != nil {
					return results, err
				}
				raw = string(b)
			}
			updated, err := flipRowToDone(raw, num, res.Stamp, "")
			if err != nil {
				// The decision stood but the row could not be rewritten. That
				// is a could-not-check on the WRITE, not a silent success.
				res.Outcome = flipUnchecked
				res.Reason = fmt.Sprintf("%s: %v", readmePath, err)
				results = append(results, res)
				continue
			}
			raw = updated
			changed = true
			results = append(results, res)
		}

		if changed && !dryRun {
			if err := os.WriteFile(readmePath, []byte(raw), 0o644); err != nil {
				return results, err
			}
		}
	}
	return results, nil
}

// evidenceCarriesReadSet reports whether an Evidence section holds a
// `(reads sha256:<64 hex>)` read-set token anywhere.
func evidenceCarriesReadSet(evidence string) bool {
	const open = "(reads sha256:"
	for rest := evidence; ; {
		i := strings.Index(rest, open)
		if i < 0 {
			return false
		}
		if d, _, ok := evaluation.ReadSetToken(rest[i:]); ok && d != "" {
			return true
		}
		rest = rest[i+len(open):]
	}
}

// autoFlipProvenance is the landing-identity binding for one candidate:
// the latest PASS run coverage credits, and flipProvenance over it. It
// returns nil when the run is bound, a refusal when flipProvenance refuses
// it, and a could-not-check when either read could not run.
func autoFlipProvenance(path, brief, evidence string, cvg Coverage) *modelFlipResult {
	p, err := latestCoveragePass(evidence, cvg)
	if err == nil {
		err = flipProvenance(path, evidence, p.Marks, p.RunStart)
	}
	if err == nil {
		return nil
	}
	var r *flipRefusal
	if errors.As(err, &r) {
		return &modelFlipResult{Brief: brief, Outcome: flipRefused, Reason: "the read-set row's landing is not bound: " + err.Error()}
	}
	return &modelFlipResult{Brief: brief, Outcome: flipUnchecked, Reason: "could-not-check provenance: " + err.Error()}
}

// ---- the live source ---------------------------------------------------------------

// ghModelFlipSource is the production seam: git for history, gh for GitHub.
// Read-only in both directions — it lists commits and reads pull requests, and
// creates, comments on and mutates nothing.
type ghModelFlipSource struct{ githubToken string }

func (g ghModelFlipSource) gh(args ...string) *exec.Cmd {
	return ghGuard(exec.Command("gh", args...), g.githubToken)
}

// repoArg pins PR commands to the same host as the bound REST credential.
// With no binding, standalone auto-flip keeps the CLI's host selection.
func (g ghModelFlipSource) repoArg(repo string) string {
	if g.githubToken != "" {
		return "github.com/" + repo
	}
	return repo
}

func (ghModelFlipSource) CommitsTouching(root, relPath string, limit int) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "log",
		fmt.Sprintf("-%d", limit), "--format=%H", "--", relPath).Output()
	if err != nil {
		return nil, fmt.Errorf("git log %s: %w", relPath, err)
	}
	var shas []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			shas = append(shas, l)
		}
	}
	return shas, nil
}

// ghCommitPR is the subset of the commit→pulls association the resolver reads.
type ghCommitPR struct {
	Number         int    `json:"number"`
	MergedAt       string `json:"merged_at"`
	MergeCommitSHA string `json:"merge_commit_sha"`
	Head           struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

func (g ghModelFlipSource) MergedPRForCommit(repo, sha string) (int, bool, error) {
	out, err := g.gh("api",
		fmt.Sprintf("repos/%s/commits/%s/pulls", repo, sha)).Output()
	if err != nil {
		return 0, false, fmt.Errorf("gh api commits/%s/pulls: %w", sha, err)
	}
	var prs []ghCommitPR
	if err := json.Unmarshal(out, &prs); err != nil {
		return 0, false, fmt.Errorf("unmarshal commits/%s/pulls: %w", sha, err)
	}
	// The introduced-commits oracle is passed as a lazy callback so it is only
	// paid for the slow path — a PR resolved by the head/merge fast path makes
	// no extra call.
	return mergedPRForCommit(sha, prs, func(n int) ([]string, error) {
		return g.prBranchCommits(repo, n)
	})
}

// mergedPRForCommit resolves sha to the merged PR that OWNS it, given the
// commit→pulls association (prs) and an oracle listing the commits a PR actually
// INTRODUCED (prCommits — its own branch commits, base-excluded). It is split
// out from the gh transport above so this — the integrity-load-bearing decision
// — is unit-tested directly, with no network.
//
// A commit legitimately belongs to a PR in two ways; a third case is REFUSED:
//
//   - FAST PATH — sha IS the PR's head or merge commit. Unchanged; no extra call.
//   - INTERMEDIATE-COMMIT PATH — the PR merged as a REAL merge commit (branch
//     preserved, not squashed) and sha is one of the NON-head commits on its
//     branch. That commit was genuinely introduced by this PR, so the App's
//     approval on the PR is an approval of that commit's work. Before this path
//     such a commit matched no PR (it is neither the head nor the merge commit),
//     the brief resolved no merged PR, and the run came back COULD-NOT-CHECK on
//     every push — the persistent main-red across 8 briefs this repairs.
//   - REFUSED (integrity intent preserved) — a PR that merely CONTAINS an
//     already-landed commit on its branch. The association endpoint returns such
//     PRs too, but an already-landed commit is an ANCESTOR of their base and so
//     is ABSENT from prCommits, so it is never credited. Crediting it would let
//     an unrelated PR's review close a brief — exactly what the old strict guard
//     was protecting against, and still is.
//
// Membership in the introduced-commits list is the clone-free equivalent of
// "reachable from merge_commit_sha but NOT from base.sha": both name precisely
// the set of commits the PR merged, and nothing else.
func mergedPRForCommit(sha string, prs []ghCommitPR, prCommits func(n int) ([]string, error)) (int, bool, error) {
	// Fast path across ALL associated PRs first, so the cheap exact match wins
	// before any introduced-commits call is made.
	for _, p := range prs {
		if p.MergedAt == "" {
			continue
		}
		if strings.EqualFold(p.MergeCommitSHA, sha) || strings.EqualFold(p.Head.SHA, sha) {
			return p.Number, true, nil
		}
	}
	// Intermediate-commit path: credit a PR only if sha is one of the commits IT
	// introduced (base-excluded), never merely one its branch contains.
	for _, p := range prs {
		if p.MergedAt == "" {
			continue
		}
		commits, err := prCommits(p.Number)
		if err != nil {
			return 0, false, err
		}
		for _, c := range commits {
			if strings.EqualFold(c, sha) {
				return p.Number, true, nil
			}
		}
	}
	return 0, false, nil
}

// prBranchCommits lists the commits PR n INTRODUCED — the commits on its branch
// ahead of base, which is exactly what GET pulls/{n}/commits returns. A commit an
// earlier PR already landed is an ancestor of this PR's base and so is absent
// from this list; that is what lets mergedPRForCommit credit a genuine
// intermediate commit while still refusing a PR that merely CONTAINS one. (The
// endpoint caps at 250 commits per PR — far beyond any brief-touching branch.)
func (g ghModelFlipSource) prBranchCommits(repo string, n int) ([]string, error) {
	out, err := g.gh("api", "--paginate",
		fmt.Sprintf("repos/%s/pulls/%d/commits", repo, n)).Output()
	if err != nil {
		return nil, fmt.Errorf("gh api pulls/%d/commits: %w", n, err)
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(out, &commits); err != nil {
		return nil, fmt.Errorf("unmarshal pulls/%d/commits: %w", n, err)
	}
	shas := make([]string, 0, len(commits))
	for _, c := range commits {
		shas = append(shas, c.SHA)
	}
	return shas, nil
}

// ghPRSummaryJSON is the slice of the REST `pulls/{n}` object PRShape reads:
// the body (for trailers) and GitHub's own count of changed files, the
// completeness check for the paginated file list.
type ghPRSummaryJSON struct {
	Body         string `json:"body"`
	ChangedFiles int    `json:"changed_files"`
	MergeCommit  string `json:"merge_commit_sha"`
	CommitCount  int    `json:"commits"`
	User         struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref  string `json:"ref"`
		Repo struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repo"`
	} `json:"base"`
}

// summaryBase returns the branch the PR merged into and its repo's default
// branch. Either one missing is an error, never a match.
func summaryBase(pr int, v ghPRSummaryJSON) (base, def string, err error) {
	if v.Base.Ref == "" || v.Base.Repo.DefaultBranch == "" {
		return "", "", fmt.Errorf("PR #%d reports no base branch (%q) or default branch (%q)", pr, v.Base.Ref, v.Base.Repo.DefaultBranch)
	}
	return v.Base.Ref, v.Base.Repo.DefaultBranch, nil
}

// PRShape reads a candidate PR's changed files and body — the facts
// attributeCandidate judges. The file list comes from the PAGINATED REST
// `pulls/{n}/files` endpoint, not `gh pr view --json files`: the latter stops
// at 100 entries (a 168-file PR reads as 100 files) with no truncation signal,
// and GitHub orders files by path, so a truncated list of a large PR can read
// as docs/streams-only when later paths are code. Even the REST endpoint caps
// (at 3000 files), so shapeFromListing refuses any list whose length disagrees
// with the PR's own changed_files count.
func (g ghModelFlipSource) PRShape(repo string, pr int) (prShape, error) {
	sum, err := g.gh("api", fmt.Sprintf("repos/%s/pulls/%d", repo, pr)).Output()
	if err != nil {
		return prShape{}, fmt.Errorf("gh api pulls/%d: %w", pr, err)
	}
	var v ghPRSummaryJSON
	if err := json.Unmarshal(sum, &v); err != nil {
		return prShape{}, fmt.Errorf("unmarshal PR %d: %w", pr, err)
	}
	// --jq emits one JSON [filename, previous_filename, patch] triple per line
	// across every page, so the concatenated per-page arrays --paginate
	// produces never need re-joining. patch is null when GitHub omits it.
	out, err := g.gh("api", "--paginate",
		fmt.Sprintf("repos/%s/pulls/%d/files?per_page=100", repo, pr),
		"--jq", `.[] | [.filename, (.previous_filename // ""), .patch] | @json`).Output()
	if err != nil {
		return prShape{}, fmt.Errorf("gh api pulls/%d/files: %w", pr, err)
	}
	files, renamedFrom, patches, err := parseFileListing(pr, out)
	if err != nil {
		return prShape{}, err
	}
	shape, err := shapeFromListing(pr, v.Body, v.ChangedFiles, files)
	if err != nil {
		return prShape{}, err
	}
	shape.Author = v.User.Login
	shape.MergeCommit = v.MergeCommit
	shape.HeadCommit = v.Head.SHA
	shape.CommitCount = v.CommitCount
	shape.RenamedFrom = renamedFrom
	shape.Patches = patches
	if shape.BaseRef, shape.DefaultBranch, err = summaryBase(pr, v); err != nil {
		return prShape{}, err
	}
	shape.Heads = g.readEvidenceHeads(repo, v.Head.SHA, shape)
	return shape, nil
}

// readEvidenceHeads reads, at the PR's head commit, each changed stream README
// and brief file, the frame evidenceOnlyReason places their hunks in. It reads
// nothing unless every changed path could be Evidence-shaped (so an ordinary
// code PR costs no extra call). A read that fails is left out, and a missing
// head is never Evidence-only: the PR then stays a candidate.
func (g ghModelFlipSource) readEvidenceHeads(repo, sha string, shape prShape) map[string]string {
	if sha == "" || len(shape.RenamedFrom) > 0 {
		return nil
	}
	var want []string
	for _, f := range shape.Files {
		switch {
		case f == "STATUS.md", isVerifyOutcomePath(f):
		case isStreamReadmePath(f), isStreamBriefPath(f):
			want = append(want, f)
		default:
			return nil
		}
	}
	heads := map[string]string{}
	for _, f := range want {
		segs := strings.Split(f, "/")
		for i := range segs {
			segs[i] = url.PathEscape(segs[i])
		}
		b, err := g.gh("api", "-H", "Accept: application/vnd.github.raw+json",
			fmt.Sprintf("repos/%s/contents/%s?ref=%s", repo, strings.Join(segs, "/"), sha)).Output()
		if err == nil {
			heads[f] = string(b)
		}
	}
	return heads
}

// parseFileListing reads PRShape's one-entry-per-line listing into the changed
// paths, the previous path of each renamed file and each file's patch. An entry
// is [filename, previous_filename] or [filename, previous_filename, patch],
// patch a string or null (null or absent: no patch reported, so no map entry).
// Any other line is an error, never skipped.
func parseFileListing(pr int, out []byte) (files, renamedFrom []string, patches map[string]string, err error) {
	patches = map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		var entry []*string
		if err := json.Unmarshal([]byte(line), &entry); err != nil || len(entry) < 2 || len(entry) > 3 ||
			entry[0] == nil || *entry[0] == "" || entry[1] == nil {
			return nil, nil, nil, fmt.Errorf("PR #%d file listing line %q is not a [filename, previous_filename, patch] entry", pr, line)
		}
		files = append(files, *entry[0])
		if *entry[1] != "" {
			renamedFrom = append(renamedFrom, *entry[1])
		}
		if len(entry) == 3 && entry[2] != nil {
			patches[*entry[0]] = *entry[2]
		}
	}
	return files, renamedFrom, patches, nil
}

// PRsNamingBrief lists the merged PRs whose body GitHub's search matches for
// the literal `Brief: <key>`. The search is a PREFILTER only: every hit is
// re-read (PRShape) and its trailers parsed before it can be credited, so a
// looser match (a key that is a prefix of another, prose quoting the trailer)
// is dropped by attributeCandidate, never credited.
func (g ghModelFlipSource) PRsNamingBrief(repo, briefKey string) ([]int, error) {
	out, err := g.gh("pr", "list", "--repo", g.repoArg(repo), "--state", "merged",
		"--search", fmt.Sprintf("%q in:body", "Brief: "+briefKey),
		"--limit", "100", "--json", "number").Output()
	if err != nil {
		return nil, fmt.Errorf("gh pr list --search Brief: %s: %w", briefKey, err)
	}
	var rows []struct {
		Number int `json:"number"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("unmarshal PR search for %s: %w", briefKey, err)
	}
	var prs []int
	for _, r := range rows {
		prs = append(prs, r.Number)
	}
	return prs, nil
}

// PRBodyEditedAt reads the PR's GraphQL `lastEditedAt` (null: never edited).
// REST and `gh pr view --json` do not expose it.
func (g ghModelFlipSource) PRBodyEditedAt(repo string, pr int) (time.Time, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return time.Time{}, fmt.Errorf("repo %q is not <owner>/<name>", repo)
	}
	out, err := g.gh("api", "graphql",
		"-f", "query=query($o:String!,$r:String!,$n:Int!){repository(owner:$o,name:$r){pullRequest(number:$n){lastEditedAt}}}",
		"-f", "o="+owner, "-f", "r="+name, "-F", fmt.Sprintf("n=%d", pr)).Output()
	if err != nil {
		return time.Time{}, fmt.Errorf("gh api graphql lastEditedAt of PR %d: %w", pr, err)
	}
	return parseLastEditedAt(pr, out)
}

// parseLastEditedAt reads lastEditedAt from the GraphQL answer. A missing pull
// request or an unparseable time is an error, never "never edited".
func parseLastEditedAt(pr int, out []byte) (time.Time, error) {
	var v struct {
		Data struct {
			Repository *struct {
				PullRequest *struct {
					LastEditedAt *string `json:"lastEditedAt"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return time.Time{}, fmt.Errorf("unmarshal lastEditedAt of PR %d: %w", pr, err)
	}
	if v.Data.Repository == nil || v.Data.Repository.PullRequest == nil {
		return time.Time{}, fmt.Errorf("GraphQL returned no pull request #%d", pr)
	}
	if v.Data.Repository.PullRequest.LastEditedAt == nil {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, *v.Data.Repository.PullRequest.LastEditedAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("PR %d lastEditedAt: %w", pr, err)
	}
	return t, nil
}

// shapeFromListing builds a prShape from a PR's body, GitHub's changed_files
// count and the file list actually read, refusing (error → could-not-check) a
// list whose length disagrees with the count: a truncated list must never be
// judged as if it were the whole diff.
func shapeFromListing(pr int, body string, changedFiles int, files []string) (prShape, error) {
	if len(files) != changedFiles {
		return prShape{}, fmt.Errorf("PR #%d reports %d changed files but %d were listed — refusing to judge a truncated file list",
			pr, changedFiles, len(files))
	}
	n, briefs := parseBriefLikeTrailers(body)
	return prShape{Files: files, BriefTrailers: n, Briefs: briefs}, nil
}

// ghRESTReview is the REST reviews-endpoint shape. It is used instead of
// `gh pr view --json reviews` for one reason: only this endpoint returns
// `commit_id`, the sole per-review commit reference either transport offers.
// It is the best available filter, not a sound staleness signal — see the
// CommitOID note in corroborate.go and rule 40 in docs/brief-rules.md.
type ghRESTReview struct {
	User struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"user"`
	State    string `json:"state"`
	CommitID string `json:"commit_id"`
	HTMLURL  string `json:"html_url"`
	Body     string `json:"body"`
}

type ghPRHead struct {
	HeadRefOID string `json:"headRefOid"`
	State      string `json:"state"`
	MergedAt   string `json:"mergedAt"`
}

func (g ghModelFlipSource) ReviewState(repo string, pr int) (prReviewState, error) {
	head, err := g.gh("pr", "view", fmt.Sprintf("%d", pr),
		"--repo", g.repoArg(repo), "--json", "headRefOid,state,mergedAt").Output()
	if err != nil {
		return prReviewState{}, fmt.Errorf("gh pr view %d: %w", pr, err)
	}
	var h ghPRHead
	if err := json.Unmarshal(head, &h); err != nil {
		return prReviewState{}, fmt.Errorf("unmarshal PR %d head: %w", pr, err)
	}

	out, err := g.gh("api", "--paginate",
		fmt.Sprintf("repos/%s/pulls/%d/reviews", repo, pr)).Output()
	if err != nil {
		return prReviewState{}, fmt.Errorf("gh api pulls/%d/reviews: %w", pr, err)
	}
	var rest []ghRESTReview
	if err := json.Unmarshal(out, &rest); err != nil {
		return prReviewState{}, fmt.Errorf("unmarshal PR %d reviews: %w", pr, err)
	}
	st := prReviewState{
		Merged:  h.State == "MERGED" && h.MergedAt != "",
		HeadSHA: h.HeadRefOID,
	}
	if t, err := time.Parse(time.RFC3339, h.MergedAt); err == nil {
		st.MergedAt = t // an unparseable time stays zero: it never ends the guard walk
	}
	for _, r := range rest {
		st.Reviews = append(st.Reviews, ghReview{
			Author:    ghAuthor{Login: r.User.Login},
			Body:      r.Body,
			State:     r.State,
			CommitOID: r.CommitID,
		})
	}
	return st, nil
}

// ---- entry point -------------------------------------------------------------------

// runAutoFlipModel is the `statusgen --auto-flip-model` entrypoint. It is a
// self-contained sub-command: it rewrites stream README rows and never reads or
// writes STATUS.md. It gathers the decisions and hands the exit policy to
// reportAutoFlipModel (see there for the exit codes).
func runAutoFlipModel(root string, dryRun, check bool) int {
	streams, _, err := loadStreams(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	rev := modelReviewer()
	results, err := autoFlipModel(root, streams, liveModelFlipSource(rev.Forge, ""), rev, time.Now(), dryRun)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	return autoFlipCheckExit(os.Stderr, results, reportAutoFlipModel(os.Stdout, os.Stderr, results, rev.Display, dryRun), check)
}

// autoFlipCheckExit is the --check exit (verify-reset/07 Task 3). Without
// --check a REFUSED or structural COULD-NOT-CHECK is non-fatal, so a stuck row
// sat behind a green run. With it, any candidate left unflipped exits 2, and
// a misconfiguration keeps its exit 1.
func autoFlipCheckExit(errw io.Writer, results []modelFlipResult, code int, check bool) int {
	if code != 0 || !check {
		return code
	}
	stuck := 0
	for _, r := range results {
		if r.Outcome != flipDone {
			stuck++
		}
	}
	if stuck == 0 {
		return 0
	}
	fmt.Fprintf(errw, "statusgen: --check: %d gate:model brief(s) at `verified` were not flipped (REFUSED or COULD-NOT-CHECK above, each with its reason) — exit 2\n", stuck)
	return 2
}

// liveModelFlipSource selects the production read seam for the reviewer's forge.
// GitHub reads through `gh` (ghModelFlipSource). A GitLab reviewer reads every
// merge-request fact through `deskread`, the seam's read verb
// (deskreadModelFlipSource, autoflip_gitlab.go), and decideGitLabFlip judges it.
// forgeUnknown keeps GitHub (a legacy roster with no forge-qualified reviewer ident
// resolves to GitHub, per modelReviewer).
func liveModelFlipSource(forge forgeKind, githubToken string) modelFlipSource {
	if forge == forgeGitLab {
		return deskreadModelFlipSource{r: newDeskreadReader()}
	}
	return ghModelFlipSource{githubToken: githubToken}
}

// reportAutoFlipModel prints the per-candidate report and returns the process
// exit code. It is split from runAutoFlipModel so the exit POLICY — which is
// integrity-relevant — is unit-tested without a network, a roster, or real
// streams. It writes nothing to any brief; a brief stays `verified` in every
// non-flip branch regardless of the code returned.
//
// EXIT POLICY (Fix B — defense in depth). A COULD-NOT-CHECK is split into two
// kinds, because they are not the same question and only one is an operator's to
// fix:
//
//   - MISCONFIGURATION (r.Misconfig): no `reviewer=` App is bound, or a stream
//     resolves no owning repo. These are a broken SETUP — the corroboration
//     cannot be attempted at all, and a human fixes the roster / `repo:`
//     frontmatter to unblock it. This stays FATAL (exit 1): it is the operator-
//     fixable case the original exit-1 was designed to surface, and hiding it
//     would leave the whole flip silently dead.
//
//   - STRUCTURALLY UNRESOLVABLE (every other could-not-check): no merged PR
//     resolves from the brief's recent history (the desk commits Evidence
//     straight to main, so a brief legitimately may have no merge PR in the
//     window at all), a transient gh/git read, or a write that could not be
//     applied. Nothing an operator can "fix" makes these resolve, so reddening
//     `model-autoflip` on main on EVERY push forever is the wrong severity —
//     that was the standing main-red. These now emit a loud NOTICE and leave the
//     exit code at 0.
//
// This mirrors statusgen's OWN precedent for a structurally-unresolvable,
// pre-existing condition: evidenceactor.go (the 65%-drifted Evidence-actor
// backlog) and archivecheck.go (the retired-placeholder archive candidate) both
// ship such a condition as a non-fatal NOTICE with a named backlog rather than a
// reddening error, so an unrelated PR is never blocked by a standing condition
// it did not introduce. A NOTICE changes the EXIT code, never the flip decision.
func reportAutoFlipModel(w, errw io.Writer, results []modelFlipResult, reviewer string, dryRun bool) int {
	fmt.Fprintln(w, "# model-path verified→done auto-flip")
	fmt.Fprintln(w, "# Scope: gate:model briefs at `verified` whose merge PR carries an APPROVED")
	fmt.Fprintf(w, "# review from %q at the merged head. gate:human briefs are not candidates.\n",
		cmpOrNone(reviewer))
	if dryRun {
		fmt.Fprintln(w, "# --dry-run: decisions only, nothing written.")
	}
	misconfig, structural := 0, 0
	for _, r := range results {
		switch {
		case r.Outcome == flipDone:
			fmt.Fprintf(w, "%s FLIPPED verified→done — %s\n", r.Brief, r.Stamp)
		case r.Outcome == flipRefused:
			fmt.Fprintf(w, "%s REFUSED (stays verified) — %s\n", r.Brief, r.Reason)
		case r.Misconfig:
			misconfig++
			fmt.Fprintf(w, "%s COULD-NOT-CHECK (stays verified) — %s\n", r.Brief, r.Reason)
		default:
			structural++
			fmt.Fprintf(w, "%s NOTICE COULD-NOT-CHECK (stays verified) — %s\n", r.Brief, r.Reason)
		}
	}
	if len(results) == 0 {
		fmt.Fprintln(w, "(no gate:model briefs at `verified`)")
	}
	if structural > 0 {
		fmt.Fprintf(errw,
			"statusgen: NOTICE: %d candidate(s) are structurally unresolvable (no merged PR in the brief's window, or a transient read) — none was flipped, each stays `verified`; non-fatal, mirroring evidenceactor.go / archivecheck.go\n",
			structural)
	}
	if misconfig > 0 {
		fmt.Fprintf(errw,
			"statusgen: %d candidate(s) could not be checked because of a fixable MISCONFIGURATION (no `reviewer=` App bound / no owning repo) — fix the roster or `repo:` frontmatter; a brief stays `verified` until an App approval at its merged head can be read\n",
			misconfig)
		return 1
	}
	return 0
}

// cmpOrNone renders an unset reviewer identity readably in the scope header.
func cmpOrNone(s string) string {
	if s == "" {
		return "(no reviewer App configured — nothing can flip)"
	}
	return s
}
