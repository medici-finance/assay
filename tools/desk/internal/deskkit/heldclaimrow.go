package deskkit

import (
	"strconv"
	"strings"
	"time"
)

// HeldClaimID pulls the claim id out of a `dispatch-claim: HELD <id> — …` list/show line. ok=false
// for any line that is not a HELD row (the tool's `(no dispatch claims…)`, a FREE row, a blank).
//
// The marker must start a word: the claim tool's `show` also prints `ALIAS-HELD <id> — …` for
// another spelling of the same PR, and that row is not a second occupied slot.
func HeldClaimID(line string) (string, bool) {
	i := heldRowMarker(line)
	if i < 0 {
		return "", false
	}
	rest := strings.TrimSpace(line[i+len("HELD "):])
	if rest == "" {
		return "", false
	}
	// The id is the first whitespace-delimited token after HELD.
	if j := strings.IndexAny(rest, " \t"); j >= 0 {
		return rest[:j], true
	}
	return rest, true
}

// heldRowMarker is the index of the first "HELD " in line that is not the tail of a longer
// hyphenated word (ALIAS-HELD), or -1.
func heldRowMarker(line string) int {
	for off := 0; ; {
		j := strings.Index(line[off:], "HELD ")
		if j < 0 {
			return -1
		}
		i := off + j
		if i == 0 || (line[i-1] != '-' && !isWordByte(line[i-1])) {
			return i
		}
		off = i + 1
	}
}

// OwnsPreparedClaim requires the canonical show row for the exact key and owner.
// Capacity readers allow a short HELD row; custody also requires the claim record.
func OwnsPreparedClaim(output, key, session string) bool {
	line := strings.TrimSpace(output)
	id, held := HeldClaimID(line)
	if !held || id != key || strings.ContainsAny(line, "\r\n") {
		return false
	}
	prefix := "dispatch-claim: HELD " + id + " — dispatch-claim " + id + " owner=" + session + " state=claimed branch="
	return strings.HasPrefix(line, prefix)
}

// ClaimedClaimTTL is the age past which a `state=claimed` dispatch claim — acquired but never
// advanced to `dispatched` — is DEAD (its dispatcher never reached the `progress` verb). It
// mirrors the two-phase dispatch-claim contract's CLAIMED_TTL_MIN. The `dispatched` half of
// that contract IS DefaultStaleClaim (the one named "120m, no live branch" constant,
// reused so the two do not drift); the `claimed` half has no deskkit constant to borrow, so it
// is named here against the same contract rather than as a bare literal.
const ClaimedClaimTTL = 20 * time.Minute

// claimLineFields reads the `state=` and `age=<N>m` fields from the claim tool's primary HELD
// line by their POSITION in the wire grammar, never by the first match anywhere on the line.
// The tool prints `HELD <id> — dispatch-claim <id> owner=… state=… branch=… [note=…] at=<date>
// age=<N>m[ PREPARED-NOT-LAUNCHED …]`. The note is holder-written text: a steal reason, or a tag
// minted by another writer, can leave whitespace in it, so a note may hold standalone `state=`
// or `age=` words (medici-finance/assay#7305). So:
//
//   - state is the first `state=` word BEFORE the first `note=` word, where the builder writes
//     it; one found only after the note is not the claim's own and reads as absent;
//   - age is the LAST `age=` word on the line: the tool writes its own after the whole claim
//     message, and the PREPARED-NOT-LAUNCHED suffix carries no `age=` word. An unreadable last
//     age (`age=?m`) stays unreadable; it never falls back to an earlier, note-supplied one.
func claimLineFields(line string) (state, age string) {
	inNote := false
	for _, word := range strings.Fields(line) {
		if strings.HasPrefix(word, "note=") {
			inNote = true
		}
		if v, ok := strings.CutPrefix(word, "state="); ok && !inNote && state == "" {
			state = v
		}
		if v, ok := strings.CutPrefix(word, "age="); ok {
			age = v
		}
	}
	return state, age
}

// HeldClaimStale reports whether a claim tool's primary HELD line describes a holder past its
// state's TTL — a DEAD claim the two-phase dispatch-claim contract makes reclaimable, not a live
// holder. The fields come from claimLineFields, never from a first match on the line.
//
// The TTLs are that contract: state=dispatched → DefaultStaleClaim (120m),
// state=claimed → ClaimedClaimTTL (20m). A missing or unparseable state/age, or an
// unrecognised state, yields FALSE — a claim this verb cannot PROVE dead is treated as live
// and never reported as reclaimable, the same fail-closed direction isStale
// takes (never steal a claim you cannot prove is dead). state and ageMin are returned for the
// message even when stale is false, so the caller can name what it read.
func HeldClaimStale(line string) (stale bool, state string, ageMin int) {
	ageMin = -1
	rawState, rawAge := claimLineFields(line)
	state = strings.ToLower(rawState)
	digits, ok := strings.CutSuffix(rawAge, "m")
	if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return false, state, ageMin
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return false, state, ageMin
	}
	ageMin = n

	var ttlMin int
	switch state {
	case "dispatched":
		ttlMin = int(DefaultStaleClaim.Minutes())
	case "claimed":
		ttlMin = int(ClaimedClaimTTL.Minutes())
	default:
		return false, state, ageMin // unknown/absent state — cannot prove dead
	}
	return ageMin >= ttlMin, state, ageMin
}

// CountLiveClaims parses the claim tool's `list` output (one `HELD <id> — <msg> at=<date> age=<Nm>`
// line per present claim) and counts the LIVE worker slots: every HELD line whose id is neither the
// admission lease nor a stale (past-TTL) claim. Stale claims are a dead worker's ref the tool
// reclaims on its next acquire, so they are effectively free and excluded — over-counting occupancy
// is the safe direction (it holds fresh), so nothing else present is dropped.
func CountLiveClaims(listOut, leaseKey string) int {
	n := 0
	for _, line := range strings.Split(listOut, "\n") {
		line = strings.TrimSpace(line)
		id, ok := HeldClaimID(line)
		if !ok {
			continue
		}
		if id == leaseKey {
			continue // the serialization lease is not a worker slot; any other id is counted
		}
		if stale, _, _ := HeldClaimStale(line); stale {
			continue // a dead worker's reclaimable claim is not an occupied slot
		}
		n++
	}
	return n
}

// AdmissionLeaseKey is the claim key of the lease that serializes the admission gate for loop's
// dispatches into repo. It sits among the item claims, so an occupancy count leaves it out by this
// exact key, never by its suffix, which an item key could also end in.
func AdmissionLeaseKey(repo, loop string) string {
	return repo[strings.LastIndex(repo, "/")+1:] + "--" + loop + "--admission"
}
