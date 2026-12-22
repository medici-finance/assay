package main

// reconcilebackfill.go — the `statusgen reconcile --backfill --report` verb
// (derived-board/07).
//
// The normal reconcile derivation (lifecycle.go + ghfetch.go's ListPRs) reads
// ONLY the `Brief:` trailer — no title parsing, no branch-name guessing — and
// that is correct for live derivation. But historical PRs, merged before the
// trailer existed, carry no trailer at all, so the plain derivation reads every
// one of them as `todo`: a silent demotion of work that already happened.
//
// --backfill adds a DECLARED, reviewable, HISTORY-ONLY fallback (spec §7): for a
// brief the normal fold could not witness, look for a merged PR whose branch
// name or body names the brief in `<stream>/<NN>` or `<stream>-<NN>` form. A
// match becomes the witness, tagged so a reader can tell it apart from a real
// trailer link. No match, but the brief's LAST hand-edited stream README (before
// the table became generated) already said `implemented`/`verified`/`done`: the
// cell renders `unknown` with a reason naming the hand-asserted state and the
// commit that asserted it — never silently demoted to `todo` (facts, brief-07).
//
// --report additionally writes docs/streams/board-drift-<date>.md: one row per
// brief where the hand-said cell disagrees with what this run derives, so a
// human reads the drift before the generated table replaces the hand-edited one
// permanently. It never resolves a row itself — linking the PR (adding the
// trailer) or accepting the demotion is a human act in the drift PR.

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// generatedTableMarker is the marker the derived-board/04 generated Briefs
// table wraps its region in. Its presence in a historical README snapshot means
// generation had already taken over by that commit — everything at or after it
// is machine-derived, never hand-said.
const generatedTableMarker = "<!-- statusgen:briefs:begin -->"

// backfillIDForms returns the two textual forms (spec §7 / brief-07 facts) a
// historical PR is allowed to carry in its branch name or body for the declared
// backfill fallback to count it as a witness: "<stream>/<NN>" and
// "<stream>-<NN>". No other shape is recognized — the fallback is a literal,
// reviewable substring match, never a fuzzy guess.
func backfillIDForms(stream, num string) []string {
	return []string{stream + "/" + num, stream + "-" + num}
}

// containsBackfillForm reports whether text contains one of the declared
// backfill forms for stream/num. Empty text never matches.
func containsBackfillForm(text, stream, num string) bool {
	if text == "" {
		return false
	}
	for _, form := range backfillIDForms(stream, num) {
		if strings.Contains(text, form) {
			return true
		}
	}
	return false
}

// briefStreamNum extracts the (stream, num) pair both the backfill match and
// the normal PR-trailer join (lifecycle.go's DeriveLifecycle) are keyed on. It
// accepts every shape either side of the PR<->brief edge can carry: a brief-v2
// hierarchical id (<cell>:<repo>:<stream>:<NN>, briefv2.go's parseBriefV2ID), a
// shorter colon form (<repo>:<stream>:<NN> or <stream>:<NN>), or the short
// "<stream>/<NN>" form a `Brief:` trailer actually carries (deskpr/trailer.go's
// grammar — every trailer observed on real PRs is this form, never the
// hierarchical one). For any colon form the LAST two segments are stream and
// num, mirroring the reduction deskkit.SplitBriefTrailer performs on the
// PR-body side of this same edge, so a hierarchical brief id and its PR's short
// trailer always reduce to the same key.
func briefStreamNum(id string) (stream, num string, ok bool) {
	if strings.Contains(id, ":") {
		parts := strings.Split(id, ":")
		if len(parts) < 2 {
			return "", "", false
		}
		stream, num = parts[len(parts)-2], parts[len(parts)-1]
	} else {
		parts := strings.SplitN(id, "/", 2)
		if len(parts) != 2 {
			return "", "", false
		}
		stream, num = parts[0], parts[1]
	}
	if stream == "" || num == "" {
		return "", "", false
	}
	for _, c := range num {
		if c < '0' || c > '9' {
			return "", "", false
		}
	}
	return stream, num, true
}

// canonicalBriefKey reduces a brief id or a PR's `Brief:` trailer value to the
// same lower-cased "<stream>/<NN>" join key via briefStreamNum, so
// DeriveLifecycle can match a brief-v2 hierarchical id against the short
// trailer form a PR body actually carries (see briefStreamNum's doc comment).
// A value briefStreamNum cannot parse falls back to itself, trimmed and
// lower-cased, so a malformed id/trailer still gets a stable (if unmatchable)
// key rather than panicking or vanishing.
func canonicalBriefKey(id string) string {
	if stream, num, ok := briefStreamNum(id); ok {
		return strings.ToLower(stream) + "/" + num
	}
	return strings.ToLower(strings.TrimSpace(id))
}

// matchBackfillPR returns the highest-numbered pull MERGED INTO THE DEFAULT
// BRANCH among pulls whose branch name or body names stream/num in a declared
// backfill form. Only such merges count — the fallback exists to recover history that already happened,
// never to promise an in-flight PR. ok is false when nothing matches.
func matchBackfillPR(pulls []ghPull, stream, num string) (match ghPull, ok bool) {
	for _, p := range pulls {
		if !p.defaultBranchMerge() {
			continue // unmerged, or merged into a side branch (#8886)
		}
		if containsBackfillForm(p.Head.Ref, stream, num) || containsBackfillForm(p.Body, stream, num) {
			if !ok || p.Number > match.Number {
				match, ok = p, true
			}
		}
	}
	return match, ok
}

// handSaidLookup resolves a brief's last hand-asserted lifecycle state before
// its stream README became a generated surface. found is false when the stream
// has no such history (a brief authored straight into the generated era) or the
// brief did not appear in any pre-generation snapshot.
type handSaidLookup func(stream, num string) (state, sha string, found bool)

// handSaidBeforeGeneration walks rel's (docs/streams/<stream>/README.md) git
// history OLDEST-FIRST, tracking the brief's Status cell at each snapshot, and
// stops at the first snapshot that already carries the generated-table marker
// — the migration commit. The tracked (state, sha) at that point is the LAST
// hand-said value, the fallback witness the drift report compares against.
// found is false when the README has no history, no commit ever lacked the
// marker (born generated), or the brief never appeared in a pre-generation row.
func handSaidBeforeGeneration(root, stream, num string) (state, sha string, found bool) {
	h, ok := handSaidReplay(root, stream)[num]
	return h.state, h.sha, ok
}

// handSaid is one brief's last hand-asserted (state, sha) before generation.
type handSaid struct{ state, sha string }

// handSaidReplay is handSaidBeforeGeneration for every brief of stream at once:
// ONE oldest-first walk of the README's history, recording each row's latest
// pre-generation (state, sha) by brief number. A brief absent from the map was
// never in a pre-generation row (or the README has no history).
func handSaidReplay(root, stream string) map[string]handSaid {
	rel := filepath.ToSlash(filepath.Join("docs", "streams", stream, "README.md"))
	commits, err := streamReadmeCommits(root, rel)
	if err != nil || len(commits) == 0 {
		return nil
	}
	out := map[string]handSaid{}
	for _, c := range commits {
		content, ok := readmeAtCommit(root, c.SHA, rel)
		if !ok {
			continue
		}
		if strings.Contains(content, generatedTableMarker) {
			break // generation had taken over at/after this commit — stop here
		}
		_, briefs, ok := parseStreamSnapshot(content, stream)
		if !ok {
			continue
		}
		for _, b := range briefs {
			out[b.Num] = handSaid{state: b.Status, sha: c.SHA}
		}
	}
	return out
}

// newHandSaidLookup is the run's handSaidLookup over root: each stream's
// history is replayed once (handSaidReplay) and every brief of that stream is
// answered from it. The per-brief form walked and `git show`-ed the same
// README history once per todo brief — on the toolkit board ~2,000 git
// processes for ~25 streams. Nothing commits during a run, so one replay per
// stream is the answer every per-brief walk would have given.
func newHandSaidLookup(root string) handSaidLookup {
	byStream := map[string]map[string]handSaid{}
	return func(stream, num string) (string, string, bool) {
		hist, ok := byStream[stream]
		if !ok {
			hist = handSaidReplay(root, stream)
			byStream[stream] = hist
		}
		h, found := hist[num]
		return h.state, h.sha, found
	}
}

// advancedHandState reports whether state is one the derivation must never
// silently demote out from under (facts, brief-07): implemented, verified, or
// done.
func advancedHandState(state string) bool {
	switch state {
	case "implemented", "verified", "done":
		return true
	default:
		return false
	}
}

// applyReconcileBackfill mutates a copy of cells with the declared backfill
// fallback: only rows the normal fold left at `todo` (no trailer witness) are
// touched. pullsLookedAt false (the raw pull fetch itself failed) leaves those
// rows exactly as the normal fold reported them — a fetch failure is already an
// honest `unknown`/`todo` upstream, backfill adds no guess on top of a failure.
//
// One more shape is a todo base: a brief with no trailer PR at all whose
// passing verify witness made the fold render it `unknown` (the run passed but
// no merge is on record — passingWitnessNoMergeReason). A branch/body match IS
// the merge that cell lacked, so on a match it is re-derived from that merge
// by the same overlay a trailer merge gets (overlayWitness): MergedPR names the
// backfill match, and --apply writes its row as it would the unwitnessed one
// (witnessedImplemented keys on MergedPR). in is the fold input the cells were
// derived from. The hand-said fallback applies to a plain todo only.
func applyReconcileBackfill(cells []BriefCell, in LifecycleInput, pulls []ghPull, pullsLookedAt bool, lookup handSaidLookup) []BriefCell {
	out, _ := applyReconcileBackfillWith(cells, in, pulls, pullsLookedAt, lookup, nil)
	return out
}

// backfillBase reports which todo base, if any, cell c is for the backfill:
// a plain trailer-less todo, or a passing verify witness with no merge on
// record. Neither means the backfill leaves c alone.
func backfillBase(c BriefCell, in LifecycleInput) (plainTodo, witnessedTodo bool) {
	return c.Cell == "todo" && c.Source == "pr", passingWitnessNoMerge(c, in)
}

// backfillMatchBriefs lists the stream/num of every cell the backfill will try
// to match against the pull list — the cells applyReconcileBackfillWith walks.
func backfillMatchBriefs(cells []BriefCell, in LifecycleInput) [][2]string {
	var out [][2]string
	for _, c := range cells {
		if plain, witnessed := backfillBase(c, in); !plain && !witnessed {
			continue
		}
		if stream, num, ok := briefStreamNum(c.ID); ok {
			out = append(out, [2]string{stream, num})
		}
	}
	return out
}

// applyReconcileBackfillWith is applyReconcileBackfill with the authoring exemption
// (briefauthoring.go): a merged pull that only AUTHORED the brief is not a match, so a
// docs-only briefs-authoring PR can no longer be the witness that flips a row. The reconcile
// verb passes the classifier's nonDelivery, which also exempts a merge the brief's delivery:
// list declares partial (briefdelivery.go, #2703). authoring nil classifies nothing. The second
// result lists every match left unresolved because a candidate's file list could not be read
// (the brief stays as the fold left it; --apply refuses on it).
func applyReconcileBackfillWith(cells []BriefCell, in LifecycleInput, pulls []ghPull, pullsLookedAt bool, lookup handSaidLookup, authoring backfillAuthoring) ([]BriefCell, []string) {
	var unread []string
	idents := map[string]BriefIdent{}
	for _, b := range in.Briefs {
		idents[b.ID] = b
	}
	out := make([]BriefCell, len(cells))
	copy(out, cells)
	for i := range out {
		plainTodo, witnessedTodo := backfillBase(out[i], in)
		if !plainTodo && !witnessedTodo {
			continue // already witnessed (trailer PR) or not a PR-derived cell — nothing to backfill
		}
		stream, num, ok := briefStreamNum(out[i].ID)
		if !ok {
			continue
		}
		if pullsLookedAt {
			pr, matched, why := matchBackfillPRChecked(pulls, stream, num, authoring)
			if why != "" {
				unread = append(unread, why)
				continue // unresolved, not "no match": the brief stays as the fold left it
			}
			if matched {
				merged := fmt.Sprintf("PR #%d (merged %s) — backfill: branch/body match, no trailer", pr.Number, shortSHA(pr.MergeCommitSHA))
				c := out[i]
				c.Cell = "implemented"
				c.Source = "backfill"
				c.Reason = ""
				c.Witness = merged
				if witnessedTodo {
					c.MergedPR = merged
					b, known := idents[c.ID]
					if !known {
						b = BriefIdent{ID: c.ID, Version: c.Version}
					}
					c = overlayWitness(b, c, in)
					if c.Cell == "verified" && b.Gate == "model" {
						// foldApprovals reads the App approval only over a
						// trailer-merged PR, so for this brief `done` was never
						// decided: unknown with the reason, not a definite verified.
						// The row is still written (MergedPR is on record).
						c.Cell = "unknown"
						c.Reason = backfillModelDoneUndecided
					}
				}
				out[i] = c
				continue
			}
		}
		if !plainTodo || lookup == nil {
			continue
		}
		state, sha, found := lookup(stream, num)
		if !found || !advancedHandState(state) {
			continue // hand-said also todo/in-progress, or no history at all — todo stands
		}
		out[i].Cell = "unknown"
		out[i].Source = "backfill"
		out[i].Reason = fmt.Sprintf("no witness — hand-asserted %s at %s", state, shortSHA(sha))
		out[i].Witness = fmt.Sprintf("no PR carries a trailer; last hand edit %s", shortSHA(sha))
	}
	return out, unread
}

// backfillModelDoneUndecided is the reason a gate:model brief re-derived over a
// backfill match is `unknown` rather than `verified`.
const backfillModelDoneUndecided = "verified over a backfill branch/body match, but the App approval is read only over a trailer-merged PR, so done was not decided"

// passingWitnessNoMerge reports whether c is the fold's `unknown` for a brief
// with a passing verify witness and NO trailer PR on record (neither merged
// nor open) — the todo-base contradiction a backfill match can settle. It is
// read from the inputs, not from the reason text: an in-progress base (an open
// trailer PR) is not a todo and stays as the fold left it. An Undecided brief
// or a could-not-look run never matches: the first carries no witness entry,
// or (an approval read) has a merged trailer PR; the second's cells are
// PR-sourced.
func passingWitnessNoMerge(c BriefCell, in LifecycleInput) bool {
	if c.Cell != "unknown" || c.Source != "witness" || c.MergedPR != "" {
		return false
	}
	if w, ok := in.Witnesses[c.ID]; !ok || !w.Passed {
		return false
	}
	key := canonicalBriefKey(c.ID)
	var prs []PRRecord
	for _, pr := range in.PRs {
		if canonicalBriefKey(pr.BriefRef) == key {
			prs = append(prs, pr)
		}
	}
	merged, open := classifyPRs(prs)
	return merged == nil && open == nil
}

// driftRow is one row of the board-drift report: a brief where the hand-said
// lifecycle cell disagrees with what this reconcile run derives.
type driftRow struct {
	ID       string
	HandSaid string
	Derived  string
	Witness  string
}

// buildDriftRows compares every cell's final derived state (post-backfill,
// when --backfill ran) against its hand-said history and returns one row per
// disagreement, sorted by brief id. A brief with no pre-generation history
// (found == false) is never a drift row — there is nothing to compare against.
func buildDriftRows(cells []BriefCell, lookup handSaidLookup) []driftRow {
	if lookup == nil {
		return nil
	}
	var rows []driftRow
	for _, c := range cells {
		stream, num, ok := briefStreamNum(c.ID)
		if !ok {
			continue
		}
		state, sha, found := lookup(stream, num)
		if !found || state == c.Cell {
			continue
		}
		derived := c.Cell
		if c.Cell == "unknown" && c.Source == "backfill" {
			derived = fmt.Sprintf("unknown (%s)", c.Reason)
		}
		witness := c.Witness
		if witness == "" {
			witness = fmt.Sprintf("no PR carries a trailer; last hand edit %s", shortSHA(sha))
		}
		rows = append(rows, driftRow{ID: c.ID, HandSaid: state, Derived: derived, Witness: witness})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// escapeDriftCell keeps a witness string from breaking the markdown table it is
// rendered into.
func escapeDriftCell(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}

// renderDriftReport is the pure render of the board-drift report body, given
// the repo it was run against and its rows. Pure so the shape is unit-testable
// with no filesystem.
func renderDriftReport(repo string, generated time.Time, rows []driftRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Board drift report — %s\n\n", repo)
	fmt.Fprintf(&b, "Generated %s by `statusgen reconcile --backfill --report`. Every row below is a\n", generated.UTC().Format(time.RFC3339))
	b.WriteString("brief whose last hand-edited stream README (before its table became generated)\n")
	b.WriteString("disagrees with what this run derives from PR history. A row is resolved by\n")
	b.WriteString("linking the PR — add the `Brief:` trailer to its (already-merged) body, which\n")
	b.WriteString("the next reconcile reads — or by accepting the demotion; never by hand-editing\n")
	b.WriteString("the generated table.\n\n")
	b.WriteString("| Brief | Hand-said | Derived | Witness |\n")
	b.WriteString("|---|---|---|---|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", r.ID, r.HandSaid, escapeDriftCell(r.Derived), escapeDriftCell(r.Witness))
	}
	if len(rows) == 0 {
		b.WriteString("| _none_ | — | — | every hand-said cell with pre-generation history agrees with the derived cell |\n")
	}
	return b.String()
}

// driftReportPath is the repo-relative path (spec §7) a board-drift report is
// written to: one per calendar day, so a re-run the same day overwrites rather
// than accumulating duplicates.
func driftReportPath(root string, generated time.Time) string {
	return filepath.Join(root, "docs", "streams", fmt.Sprintf("board-drift-%s.md", generated.UTC().Format("2006-01-02")))
}

// writeDriftReport renders and writes the board-drift report, returning the
// path written.
func writeDriftReport(root, repo string, rows []driftRow, generated time.Time) (path string, err error) {
	path = driftReportPath(root, generated)
	if err := writeStreamOutput(root, path, []byte(renderDriftReport(repo, generated, rows))); err != nil {
		return "", err
	}
	return path, nil
}
