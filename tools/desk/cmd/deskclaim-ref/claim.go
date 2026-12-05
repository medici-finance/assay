package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// out / errOut are the tool's stdout and stderr sinks. They are package vars ONLY so a test
// can capture the exact lines this tool emits — the `show`/`list` output is a wire contract
// its Go readers (desksupervise, deskdispatch) parse, so it must be asserted byte-for-byte.
var (
	out    io.Writer = os.Stdout
	errOut io.Writer = os.Stderr
)

// Exit codes — the deskkit contract, named here so the port reads against the script it
// mirrors (dispatch-claim.sh: OK/REFUSED/UNVERIFIABLE).
const (
	exitOK           = deskkit.ExitOK           // 0
	exitRefused      = deskkit.ExitRefused      // 5
	exitUnverifiable = deskkit.ExitUnverifiable // 6
)

// exitPartial is the `list`-only PARTIAL-BLINDNESS code: the enumeration succeeded, at least one
// claim was read and printed, and at least one claim ref could not be read. It sits outside the
// deskkit refusal classes (3..6) on purpose, as loopengine's tool-local 7 does, so a caller can
// tell "these claims, and these refs I could not see" apart from both a full listing (0) and a
// total failure (6). It is never a pass: the listing it accompanies is incomplete, and a caller
// that cannot act on a partial view treats it like 6 (fail closed), never like 0.
const exitPartial = 7

// refPrefix is the claim ref namespace on the forge — IDENTICAL to the bash script's
// REF_PREFIX. See main.go's SCOPE NOTE on why it is not deskkit.ClaimRefsPrefix.
const refPrefix = "refs/dispatch"

// logPrefix keeps the script's exact stdout/stderr line shape (`dispatch-claim: …`). It is
// load-bearing OUTPUT parity, not cosmetic: desksupervise/live.go and
// deskdispatch/dispatch.go parse this tool's `show` output (state=/age=/owner=/branch= and
// the "FREE <key>" marker), and a changed prefix or message body would break those readers.
const logPrefix = "dispatch-claim"

func logf(format string, a ...any) { fmt.Fprintf(out, logPrefix+": "+format+"\n", a...) }
func errf(format string, a ...any) { fmt.Fprintf(errOut, logPrefix+": "+format+"\n", a...) }

// claimedTTL / dispatchedTTL are the two-phase TTLs, env-overridable exactly as the script
// (CLAIMED_TTL_MIN / DISPATCHED_TTL_MIN). state=claimed but never advanced to dispatched is
// dead after the short TTL; state=dispatched after the long one.
func claimedTTL() int    { return envMin("CLAIMED_TTL_MIN", 20) }
func dispatchedTTL() int { return envMin("DISPATCHED_TTL_MIN", 120) }

func envMin(name string, def int) int {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return def
}

// --- the claim-store seam ---------------------------------------------------
//
// The storage surface this tool drives is deskkit.ClaimStore (internal/deskkit/claimstore.go):
// it was lifted there from this package, unchanged, so more than one backend can sit behind it
// and deskkit.ResolveClaimStore can decide which one a cell uses. The forge-ref store — an
// in-process git-smart-HTTP transport (gogit.go, over go-git), NOT a `gh` (or any) CLI — is one
// implementation of it. The store is a package var, mirroring the old `ghRun` seam this port
// replaced, so a test drives an in-memory store with no live remote and no external process.
// Removing the CLI closes the forge-surface violation the ban (internal/forgeban) exists to
// catch: this binary reaches the forge only through the enumerated git transport, never a
// shell-out. The verbs below are pure decision logic over the store's three-state results.

// causeSuffix renders the store's last transport cause as a ": <host>: <error>" suffix for a
// fail-closed message, or "" when there is nothing to attribute. It is the ONE place the
// attribution is composed so every "unverifiable:" line carries it uniformly.
func causeSuffix() string {
	if c := store.TransportCause(); c != "" {
		return ": " + c
	}
	return ""
}

// store is the resolved claim store. dispatchVerb installs what deskkit.ResolveClaimStore
// returns; tests swap it through buildStore.
var store deskkit.ClaimStore

// --- helpers ----------------------------------------------------------------

func dashIfEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// validID rejects keys git itself would reject as a ref component and requires the
// mandatory <repo>-- prefix. It mirrors the bash `valid_id` case patterns exactly.
func validID(id string) bool {
	if !strings.Contains(id, "--") {
		return false
	}
	if strings.ContainsAny(id, " ~^:?*[\\") || strings.IndexFunc(id, unicode.IsSpace) >= 0 {
		return false
	}
	if strings.Contains(id, "..") || strings.Contains(id, "@{") {
		return false
	}
	if strings.HasPrefix(id, ".") || strings.HasSuffix(id, ".lock") {
		return false
	}
	return true
}

// claimMessage builds the annotated-tag message body — the WIRE CONTRACT shared with the bash
// script (tools/dispatch-claim.sh) and its REST-minted tags. The grammar is exact: a bash
// `dispatch-claim.sh show` parses this out of a Go-minted tag, and this tool's reader parses it
// out of a bash/REST-minted one. Do not reorder or re-space the fields.
func claimMessage(id, owner, state, branch, note string) (string, error) {
	// Each field occupies one wire token. Reject structural whitespace at this
	// sole builder, including direct callers below argument-level validation.
	for _, field := range []string{id, owner, state, branch} {
		if strings.IndexFunc(field, unicode.IsSpace) >= 0 {
			return "", deskkit.Refused("refused: claim fields must contain no whitespace")
		}
	}

	msg := "dispatch-claim " + id + " owner=" + owner + " state=" + state + " branch=" + dashIfEmpty(branch)
	// The writing session's cell marker, so a later advance can tell two cells whose
	// session names spell the same string apart (sameClaimSession). Absent when unset.
	if cell := cellMarker(); cell != "" {
		msg += " cell=" + cell
	}
	if note != "" {
		msg += " note=" + sanitizeNote(note)
	}
	if _, present, err := deskkit.DecodeClaimSubject(msg); err != nil || present {
		return "", deskkit.Refused("refused: legacy claim fields cannot supply subject metadata")
	}
	return msg, nil
}

// fieldOf pulls `key=value` out of a space-separated claim message (bash `field_of`). The
// builder writes every structural field before `note=`, so the scan stops at the note: a field
// present only inside a holder-written note (a tag from another writer whose note kept its
// whitespace) is not the claim's and reads as absent (medici-finance/assay#7305).
func fieldOf(msg, key string) string {
	for _, tok := range strings.Fields(msg) {
		if v, ok := strings.CutPrefix(tok, key+"="); ok {
			return v
		}
		if strings.HasPrefix(tok, "note=") {
			return ""
		}
	}
	return ""
}

// The note is free text. Keep all structural fields ahead of it.
func withReviewRun(msg, run string) string {
	if run == "" {
		return msg
	}
	before, note, found := strings.Cut(msg, " note=")
	before += " review-run=" + run
	if found {
		return before + " note=" + note
	}
	return before
}

// ageMinutes parses the claim's stamped ISO date and returns whole minutes since, mirroring the
// bash `age_minutes`. ok=false when the date is unparseable — the caller treats that as
// unverifiable, never as age 0.
func ageMinutes(iso string) (int, bool) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(iso))
	if err != nil {
		return 0, false
	}
	return int(time.Since(t).Minutes()), true
}

// sanitizeNote makes the note ONE word of the claim message: every whitespace rune becomes '_'.
// The bash `tr ' \n' '_ '` it once mirrored turned a newline into a space and kept a tab, which
// let a steal reason plant standalone `age=`/`state=` words ahead of the HELD line's own fields
// (medici-finance/assay#7305). Readers still guard against tags from writers that do not do this.
func sanitizeNote(note string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return '_'
		}
		return r
	}, note)
}

// reportHolder is the DEDUP LOG: a second dispatch attempt must say what it deduplicated
// against (which desk, when), never no-op silently (bash report_holder).
func reportHolder(id, msg, date string) {
	owner := fieldOf(msg, "owner")
	state := fieldOf(msg, "state")
	branch := fieldOf(msg, "branch")
	age, ok := ageMinutes(date)
	ageStr := "?"
	if ok {
		ageStr = strconv.Itoa(age)
	}
	logf("DEDUP %s — already claimed by owner=%s state=%s branch=%s at %s (%sm ago); not dispatching",
		id, dashOrValue(owner), dashOrValue(state), dashIfEmpty(branch), date, ageStr)
}

func dashOrValue(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// --- verbs ------------------------------------------------------------------

// semantic: S-claim
func cmdAcquire(id, owner, branch, reviewRun string) int {
	msg, err := claimMessage(id, owner, "claimed", branch, "")
	if err != nil {
		errf("%v", err)
		return exitRefused
	}

	if rc, stop := checkAliases(id, ""); stop {
		return rc
	}
	msg = withReviewRun(msg, reviewRun)
	switch store.CreateIfAbsent(id, msg) {
	case deskkit.ClaimWriteApplied:
		if rc, stop := checkAliases(id, msg); stop {
			return rc
		}
		logf("acquired %s (owner=%s state=claimed) — %s/%s", id, owner, refPrefix, id)
		return exitOK
	case deskkit.ClaimWriteUnverifiable:
		errf("unverifiable: could not create the claim %s/%s%s", refPrefix, id, causeSuffix())
		return exitUnverifiable
	}
	// The create was REJECTED: the ref already exists. Exactly one benign cause — someone else
	// holds it. Read the holder; anything unreadable is unverifiable and fails closed.
	ref, status := store.Read(id)
	switch status {
	case deskkit.ClaimReadFree:
		errf("unverifiable: creating %s/%s was rejected but no claim exists%s", refPrefix, id, causeSuffix())
		return exitUnverifiable
	case deskkit.ClaimReadUnverifiable:
		errf("unverifiable: creating %s/%s was rejected and the claim could not be read%s", refPrefix, id, causeSuffix())
		return exitUnverifiable
	}
	if legacySubjectHold(ref.Msg) {
		errf("unverifiable: selected subject required to reclaim a negotiated claim")
		return exitUnverifiable
	}
	state := fieldOf(ref.Msg, "state")
	hbranch := fieldOf(ref.Msg, "branch")
	hage, aok := ageMinutes(ref.Date)
	if !aok {
		errf("unverifiable: holder of %s has an unreadable claim date (%s)", id, ref.Date)
		return exitUnverifiable
	}
	if exists, verifiable := store.BranchExists(hbranch); verifiable && exists {
		reportHolder(id, ref.Msg, ref.Date)
		logf("  branch-as-claim: %s exists on the remote — the work is in flight, not stalled", hbranch)
		return exitRefused
	}
	ttl := dispatchedTTL()
	if state == "claimed" {
		ttl = claimedTTL()
	}
	if hage >= ttl {
		logf("stale claim on %s: state=%s age=%dm >= %dm TTL — reclaiming", id, dashOrValue(state), hage, ttl)
		reason := fmt.Sprintf("TTL: state=%s age=%dm >= %dm", dashOrValue(state), hage, ttl)
		return cmdSteal(id, owner, reason, reviewRun, &ref)
	}
	reportHolder(id, ref.Msg, ref.Date)
	logf("  live (age %dm < %dm TTL for state=%s)", hage, ttl, dashOrValue(state))
	return exitRefused
}

func cmdProgress(id, owner, branch string) int {
	msg, err := claimMessage(id, owner, "dispatched", branch, "")
	if err != nil {
		errf("%v", err)
		return exitRefused
	}

	ref, status := store.Read(id)
	switch status {
	case deskkit.ClaimReadFree:
		errf("refused: %s has no claim to advance (acquire first)", id)
		return exitRefused
	case deskkit.ClaimReadUnverifiable:
		errf("unverifiable: could not read the claim on %s%s", id, causeSuffix())
		return exitUnverifiable
	}
	if legacySubjectHold(ref.Msg) {
		errf("unverifiable: selected subject required to advance a negotiated claim")
		return exitUnverifiable
	}
	if holder := fieldOf(ref.Msg, "owner"); holder != "" && !sameClaimSession(ref.Msg, owner) {
		errf("refused: %s is held by %s, not %s — only the holder advances its own claim", id, claimHolderText(ref.Msg), owner)
		return exitRefused
	}
	// Advancing a claim is still a claim on the PR: refuse while another spelling is live.
	if rc, stop := checkAliases(id, ""); stop {
		return rc
	}
	msg = withReviewRun(msg, fieldOf(ref.Msg, "review-run"))
	switch store.UpdateFrom(id, ref.Version, msg) {
	case deskkit.ClaimWriteApplied:
		logf("progressed %s (state=dispatched branch=%s owner=%s) — TTL now %dm", id, dashIfEmpty(branch), owner, dispatchedTTL())
		return exitOK
	case deskkit.ClaimWriteRejected:
		// BEHAVIOUR CHANGE (documented): the old port advanced with `PATCH force=true`, which
		// resurrected a claim that had been stolen out from under this session between the read
		// and the write. The compare-and-swap from the exact value read closes that race — a
		// claim no longer held by this session is REFUSED, not clobbered back into existence.
		errf("refused: %s was advanced or stolen by another desk since it was read — not the holder any more", id)
		return exitRefused
	default:
		errf("unverifiable: could not advance %s/%s%s", refPrefix, id, causeSuffix())
		return exitUnverifiable
	}
}

func cmdRelease(id, repo, owner string) int {
	ref, status := store.Read(id)
	switch status {
	case deskkit.ClaimReadFree:
		logf("released %s (no claim — no-op)", id)
		return exitOK
	case deskkit.ClaimReadUnverifiable:
		errf("unverifiable: could not read the claim on %s%s", id, causeSuffix())
		return exitUnverifiable
	}
	holder := fieldOf(ref.Msg, "owner")
	if owner == "" || owner == "unknown" || !sameClaimSession(ref.Msg, owner) {
		errf("refused: %s is held by %s; only the identified holder may release it", id, dashOrValue(holder))
		return exitRefused
	}
	switch store.RemoveFrom(id, ref.Version) {
	case deskkit.ClaimWriteApplied:
		logf("released %s", id)
		writeReleasedRecord(id, repo)
		return exitOK
	case deskkit.ClaimWriteRejected:
		errf("refused: %s changed since its owner was read; the current claim was preserved", id)
		return exitRefused
	default:
		errf("unverifiable: could not delete %s/%s%s", refPrefix, id, causeSuffix())
		return exitUnverifiable
	}
}

// writeReleasedRecord appends the `released` dispatch record after a
// release that removed an EXISTING claim. dispatch_ref is the cwd worktree's assay.dispatchRef
// only when it is a well-formed ref minted for THIS claim key — a release run from another
// checkout, from a worktree of another item, or over a malformed ref gets null and pairs by
// claim key. Every
// dispatch-only field is null. Best-effort: a write failure warns on stderr and never changes the
// release's exit code — the claim is already gone, and that is what the caller asked for.
func writeReleasedRecord(id, repo string) {
	rec := deskkit.DispatchRecord{
		Event:    deskkit.DispatchEventReleased,
		ClaimKey: id,
		Repo:     repo,
	}
	if ref := deskkit.WorktreeDispatchRef(); deskkit.ValidDispatchRef(id, ref) {
		rec.DispatchRef = &ref
	}
	if err := deskkit.AppendDispatchRecord(&rec); err != nil {
		errf("WARNING: could not write dispatch record: %v", err)
	}
}

func cmdSteal(id, owner, reason, reviewRun string, expired *deskkit.ClaimStoreRecord) int {
	if reason == "" {
		errf("refused: steal requires --reason (a takeover with no recorded reason is a hand-delete)")
		return exitRefused
	}
	// Before anything is read or replaced: a refused steal leaves the existing claim untouched.
	if rc, stop := checkAliases(id, ""); stop {
		return rc
	}
	msg, err := claimMessage(id, owner, "claimed", "", reason)
	if err != nil {
		errf("%v", err)
		return exitRefused
	}
	msg = withReviewRun(msg, reviewRun)
	var ref deskkit.ClaimStoreRecord
	status := deskkit.ClaimReadHeld
	if expired != nil {
		// Only the observed revision passed the TTL check. A later renewal must win.
		ref = *expired
	} else {
		ref, status = store.Read(id)
	}
	switch status {
	case deskkit.ClaimReadUnverifiable:
		errf("unverifiable: could not read %s before stealing it%s", id, causeSuffix())
		return exitUnverifiable
	case deskkit.ClaimReadFree:
		// Nothing holds it — a steal collapses to a create. A racing create in the gap is the
		// CAS losing, reported as "re-claimed during the steal".
		switch store.CreateIfAbsent(id, msg) {
		case deskkit.ClaimWriteApplied:
			if rc, stop := checkAliases(id, msg); stop {
				return rc
			}
			logf("stole %s (owner=%s reason=%s)", id, owner, reason)
			return exitOK
		case deskkit.ClaimWriteRejected:
			errf("refused: %s was re-claimed by another desk during the steal", id)
			return exitRefused
		default:
			errf("unverifiable: could not mint the replacement claim for %s%s", id, causeSuffix())
			return exitUnverifiable
		}
	}
	if legacySubjectHold(ref.Msg) {
		errf("unverifiable: selected subject required to replace a negotiated claim")
		return exitUnverifiable
	}
	// Held: replace the current tag with an explicit-old CAS update. A stale old means another
	// desk moved it first — the steal loses cleanly rather than clobbering (closing the
	// old DELETE-then-POST race window).
	switch store.UpdateFrom(id, ref.Version, msg) {
	case deskkit.ClaimWriteApplied:
		if rc, stop := checkAliases(id, msg); stop {
			return rc
		}
		logf("stole %s (owner=%s reason=%s)", id, owner, reason)
		return exitOK
	case deskkit.ClaimWriteRejected:
		errf("refused: %s was re-claimed by another desk during the steal", id)
		return exitRefused
	default:
		errf("unverifiable: could not mint the replacement claim for %s", id)
		return exitUnverifiable
	}
}

func cmdShow(id string) int {
	ref, status := store.Read(id)
	switch status {
	case deskkit.ClaimReadFree:
		logf("FREE %s (no %s/%s in the repo)", id, refPrefix, id)
		return printAliasHeld(id)
	case deskkit.ClaimReadUnverifiable:
		errf("unverifiable: could not read the claim on %s%s", id, causeSuffix())
		return exitUnverifiable
	}
	printHeld(id, ref)
	return printAliasHeld(id)
}

// printHeld writes the one HELD line `show` and `list` share — the wire contract
// desksupervise/deskdispatch parse.
func printHeld(id string, ref deskkit.ClaimStoreRecord) {
	ageStr := "?"
	if age, ok := ageMinutes(ref.Date); ok {
		ageStr = strconv.Itoa(age)
	}
	logf("HELD %s — %s at=%s age=%sm%s", id, ref.Msg, ref.Date, ageStr, preparedNotLaunchedSuffix(ref.Msg, ref.Date))
}

// preparedNotLaunchedSuffix is what `show` and `list` append to a claim that was acquired and
// never advanced: state=claimed past the claimed TTL. Its dispatcher prepared the dispatch
// (claim, worktree, prompt) but never reached `progress`, so no agent is known to be running
// behind the claim. The text goes AFTER age=, so the state=/age=/owner=/branch= readers
// (desksupervise, deskdispatch) extract the same values with and without it. It is empty for
// every other claim, so those lines are byte-identical to what they were. An unreadable date
// yields no marker: a claim this tool cannot age is never reported as stalled.
//
// The window is claimedTTL(), the same value `acquire` reclaims at, so the marker and the
// takeover flip at the same age. It states the age and the window rather than promising a
// takeover: a claim whose recorded branch is on the remote is a branch-as-claim, which
// `acquire` keeps whatever its age.
func preparedNotLaunchedSuffix(msg, date string) string {
	if fieldOf(msg, "state") != "claimed" {
		return ""
	}
	age, ok := ageMinutes(date)
	if !ok || age < claimedTTL() {
		return ""
	}
	return fmt.Sprintf(" PREPARED-NOT-LAUNCHED (claimed %dm ago, no progress within the %dm window; "+
		"the next acquire reclaims it unless its branch is on the remote)", age, claimedTTL())
}

func cmdList() int {
	ids, status := store.List()
	switch status {
	case deskkit.ClaimReadUnverifiable:
		errf("unverifiable: could not list dispatch claims%s", causeSuffix())
		return exitUnverifiable
	}
	if len(ids) == 0 {
		logf("(no dispatch claims in the repo)")
		return exitOK
	}
	// One unreadable ref must not blind the caller to every other claim (issue 2831): each ref is
	// read on its own, a readable one prints its HELD line exactly as `show` does, and an
	// unreadable one is named as could-not-check WITH its own cause — never dropped, never FREE.
	// Removing or repairing a bad ref is a maintainer act; this verb only reports it.
	listed, blind := 0, 0
	for _, id := range ids {
		ref, status := store.Read(id)
		switch status {
		case deskkit.ClaimReadHeld:
			printHeld(id, ref)
			listed++
		case deskkit.ClaimReadFree:
			// Advertised by the enumeration, gone by the read: released in between. Not a claim.
			logf("FREE %s (no %s/%s in the repo)", id, refPrefix, id)
		default:
			errf("could-not-check: %s/%s%s", refPrefix, id, causeSuffix())
			blind++
		}
	}
	switch {
	case blind == 0:
		return exitOK
	case listed == 0:
		errf("unverifiable: none of the %d dispatch claim refs could be read — this listing shows nothing", blind)
		return exitUnverifiable
	default:
		errf("partial: listed %d dispatch claim(s); %d claim ref(s) could not be read (exit %d) — "+
			"the listing is INCOMPLETE, never idle; removing or repairing an unreadable ref is a maintainer act",
			listed, blind, exitPartial)
		return exitPartial
	}
}

// cellMarker is the advancing (or acquiring) session's own cell marker (ASSAY_CELL), or "" when
// unset or not a single wire token.
func cellMarker() string { return deskkit.CellMarker() }

// sameClaimSession reports whether owner may act as the holder of the claim msg.
//
//   - A claim that recorded a cell marker is not the holder's when the acting session carries
//     a DIFFERENT marker, even when the owner strings match exactly. That separates cell `acme`
//     from cell `acme-pr`, whose review sessions can spell the same string across the
//     review-desk rename. An acting shell with no marker (an operator shell outside any cell)
//     is not a colliding cell: it may act on an exact owner match, never through the fold.
//   - An unmarked claim under the retired review name (`*-pr-review`) is not the holder's when
//     the acting session's marker C does not spell that holder as `C-pr-review`: cell `acme-pr`
//     never advances cell `acme`'s unmarked `acme-pr-review` claim.
//   - The owner strings match exactly, or
//   - the review-desk rename: with ASSAY_CELL=C, a holder `C-pr-review` is the same session as
//     owner `C-review`. The equivalence is bound to the acting session's own marker, never to
//     the shape of the strings, and nothing else folds (no stamped form, no other role).
func sameClaimSession(msg, owner string) bool {
	holder := fieldOf(msg, "owner")
	cell := cellMarker()
	recorded := fieldOf(msg, "cell")
	if recorded != "" && cell != "" && recorded != cell {
		return false
	}
	// An unmarked claim held under the retired review name was written before cell markers
	// existed; it is cell C's only when the holder is C's own retired name. Without this, the
	// renamed session of a cell whose name extends another's (`acme-pr` + `-review`) would match
	// that other cell's legacy holder (`acme` + `-pr-review`) string for string. The same holds
	// for every session shape the retired name took (`-codex`, the stamped house form), so the
	// check reads the `-pr-review` mark anywhere in the holder, not only as its suffix.
	if recorded == "" && cell != "" && deskkit.ForeignRetiredReviewSession(holder, cell) {
		return false
	}
	if holder == owner {
		return true
	}
	return cell != "" && holder == cell+"-pr-review" && owner == cell+"-review"
}

// claimHolderText names the holder in a refusal, with its recorded cell marker when it has one.
func claimHolderText(msg string) string {
	h := dashOrValue(fieldOf(msg, "owner"))
	if c := fieldOf(msg, "cell"); c != "" {
		return h + " (cell " + c + ")"
	}
	return h
}
