package main

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/worksource"
)

const exitPartial = 7

type claims struct {
	claimref.Store
	bound bool // the store is a boundStore
}

// why ends a message with the store's last failure.
func (c claims) why() string {
	if cause := c.Cause(); cause != "" {
		return ": " + cause
	}
	return ""
}

func hasSpace(s string) bool { return strings.IndexFunc(s, unicode.IsSpace) >= 0 }

func dash(s string) string { return cmp.Or(s, "-") }
func ask(s string) string  { return cmp.Or(s, "?") }

func message(o options, state, branch, note string) (string, error) {
	for _, field := range []string{o.id, o.owner, state, branch} {
		if hasSpace(field) {
			return "", refuse("claim fields must contain no whitespace")
		}
	}
	msg := "dispatch-claim " + o.id + " owner=" + o.owner + " state=" + state + " branch=" + dash(branch)
	if cell := kit.CellMarker(); cell != "" {
		msg += " cell=" + cell
	}
	if note != "" {
		msg += " note=" + strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return '_'
			}
			return r
		}, note)
	}
	if _, present, err := worksource.DecodeSubject(msg); err != nil || present {
		return "", refuse("legacy claim fields cannot supply subject metadata")
	}
	return msg, nil
}

// field reads key=value from a claim message; what follows note= is free text.
func field(msg, key string) string {
	for _, tok := range strings.Fields(msg) {
		if v, ok := strings.CutPrefix(tok, key+"="); ok {
			return v
		}
		if strings.HasPrefix(tok, "note=") {
			break
		}
	}
	return ""
}

func withReviewRun(msg, run string) string {
	if run == "" {
		return msg
	}
	before, note, noted := strings.Cut(msg, " note=")
	before += " review-run=" + run
	if noted {
		before += " note=" + note
	}
	return before
}

func age(ref claimref.Record) (minutes int, ok bool) {
	t, err := time.Parse(time.RFC3339, ref.Date)
	if err != nil {
		return 0, false
	}
	return int(time.Since(t).Minutes()), true
}

func ageText(ref claimref.Record) string {
	if m, ok := age(ref); ok {
		return strconv.Itoa(m)
	}
	return "?"
}

func minutesFrom(env string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(env))); err == nil && n >= 0 {
		return n
	}
	return def
}

func claimedTTL() int    { return minutesFrom("CLAIMED_TTL_MIN", 20) }
func dispatchedTTL() int { return minutesFrom("DISPATCHED_TTL_MIN", 120) }

func ttl(ref claimref.Record) int {
	if field(ref.Msg, "state") == "claimed" {
		return claimedTTL()
	}
	return dispatchedTTL()
}

func reportHolder(id string, ref claimref.Record) {
	logf("DEDUP %s — already claimed by owner=%s state=%s branch=%s at %s (%sm ago); not dispatching", id,
		ask(field(ref.Msg, "owner")), ask(field(ref.Msg, "state")), dash(field(ref.Msg, "branch")), ref.Date, ageText(ref))
}

// heldBySession says whether owner is the session behind a claim: names are compared within one cell only.
func heldBySession(msg, owner string) bool {
	holder, there, here := field(msg, "owner"), field(msg, "cell"), kit.CellMarker()
	if here != "" && (there != "" && there != here || there == "" && kit.ForeignRetiredReviewSession(holder, here)) {
		return false
	}
	return holder == owner || here != "" && holder == here+"-pr-review" && owner == here+"-review"
}

func (c claims) acquire(o options) error {
	msg, err := message(o, "claimed", o.branch, "")
	if err != nil {
		return err
	}
	if err := c.checkAliases(o.id, ""); err != nil {
		return err
	}
	msg = withReviewRun(msg, o.reviewRun)
	switch c.Create(o.id, msg) {
	case claimref.Yes:
		if err := c.checkAliases(o.id, msg); err != nil {
			return err
		}
		logf("acquired %s (owner=%s state=claimed) — %s%s", o.id, o.owner, claimref.Prefix, o.id)
		return nil
	case claimref.Unknown:
		return unknown("could not create the claim %s%s%s", claimref.Prefix, o.id, c.why())
	}
	ref, held := c.Read(o.id)
	switch held {
	case claimref.No:
		return unknown("creating %s%s was rejected but no claim exists%s", claimref.Prefix, o.id, c.why())
	case claimref.Unknown:
		return unknown("creating %s%s was rejected and the claim could not be read%s", claimref.Prefix, o.id, c.why())
	}
	if c.foreignSubject(ref.Msg) {
		return unknown("selected subject required to reclaim a negotiated claim")
	}
	old, ok := age(ref)
	if !ok {
		return unknown("holder of %s has an unreadable claim date (%s)", o.id, ref.Date)
	}
	if exists, ok := c.BranchExists(field(ref.Msg, "branch")); ok && exists {
		reportHolder(o.id, ref)
		logf("  branch-as-claim: %s exists on the remote — the work is in flight, not stalled", field(ref.Msg, "branch"))
		return kit.Exit(kit.ExitRefused)
	}
	state, limit := ask(field(ref.Msg, "state")), ttl(ref)
	if old >= limit {
		logf("stale claim on %s: state=%s age=%dm >= %dm TTL — reclaiming", o.id, state, old, limit)
		o.reason = fmt.Sprintf("TTL: state=%s age=%dm >= %dm", state, old, limit)
		return c.steal(o, &ref)
	}
	reportHolder(o.id, ref)
	logf("  live (age %dm < %dm TTL for state=%s)", old, limit, state)
	return kit.Exit(kit.ExitRefused)
}

func (c claims) unreadable(id string) error {
	return unknown("could not read the claim on %s%s", id, c.why())
}

func (c claims) progress(o options) error {
	if o.branch == "" {
		return refuse("progress requires --branch")
	}
	msg, err := message(o, "dispatched", o.branch, "")
	if err != nil {
		return err
	}
	ref, held := c.Read(o.id)
	switch held {
	case claimref.No:
		return refuse("%s has no claim to advance (acquire first)", o.id)
	case claimref.Unknown:
		return c.unreadable(o.id)
	}
	if c.foreignSubject(ref.Msg) {
		return unknown("selected subject required to advance a negotiated claim")
	}
	if holder := field(ref.Msg, "owner"); holder != "" && !heldBySession(ref.Msg, o.owner) {
		if cell := field(ref.Msg, "cell"); cell != "" {
			holder += " (cell " + cell + ")"
		}
		return refuse("%s is held by %s, not %s — only the holder advances its own claim", o.id, holder, o.owner)
	}
	if err := c.checkAliases(o.id, ""); err != nil {
		return err
	}
	switch c.Update(o.id, ref.Version, withReviewRun(msg, field(ref.Msg, "review-run"))) {
	case claimref.Yes:
		logf("progressed %s (state=dispatched branch=%s owner=%s) — TTL now %dm", o.id, dash(o.branch), o.owner, dispatchedTTL())
		return nil
	case claimref.No:
		return refuse("%s was advanced or stolen by another desk since it was read — not the holder any more", o.id)
	}
	return unknown("could not advance %s%s%s", claimref.Prefix, o.id, c.why())
}

func (c claims) release(o options) error {
	ref, held := c.Read(o.id)
	switch held {
	case claimref.No:
		logf("released %s (no claim — no-op)", o.id)
		return nil
	case claimref.Unknown:
		return c.unreadable(o.id)
	}
	if o.owner == "" || o.owner == "unknown" || !heldBySession(ref.Msg, o.owner) {
		return refuse("%s is held by %s; only the identified holder may release it", o.id, ask(field(ref.Msg, "owner")))
	}
	switch c.Remove(o.id, ref.Version) {
	case claimref.Yes:
		logf("released %s", o.id)
		rec := dispatch.Record{Event: dispatch.Released, ClaimKey: o.id, Repo: o.repo}
		if ref := dispatch.WorktreeRef(); dispatch.ValidRef(o.id, ref) {
			rec.DispatchRef = &ref
		}
		if err := dispatch.Append(&rec); err != nil {
			warnf("WARNING: could not write dispatch record: %v", err)
		}
		return nil
	case claimref.No:
		return refuse("%s changed since its owner was read; the current claim was preserved", o.id)
	}
	return unknown("could not delete %s%s%s", claimref.Prefix, o.id, c.why())
}

// steal replaces a claim whoever holds it; expired is the claim acquire found past its time.
func (c claims) steal(o options, expired *claimref.Record) error {
	if o.reason == "" {
		return refuse("steal requires --reason (a takeover with no recorded reason is a hand-delete)")
	}
	if err := c.checkAliases(o.id, ""); err != nil {
		return err
	}
	msg, err := message(o, "claimed", "", o.reason)
	if err != nil {
		return err
	}
	msg = withReviewRun(msg, o.reviewRun)
	held := claimref.Yes
	if expired == nil {
		expired = &claimref.Record{}
		*expired, held = c.Read(o.id)
	}
	var done claimref.Outcome
	switch {
	case held == claimref.Unknown:
		return unknown("could not read %s before stealing it%s", o.id, c.why())
	case held == claimref.No:
		done = c.Create(o.id, msg)
	case c.foreignSubject(expired.Msg):
		return unknown("selected subject required to replace a negotiated claim")
	default:
		done = c.Update(o.id, expired.Version, msg)
	}
	switch done {
	case claimref.Yes:
		if err := c.checkAliases(o.id, msg); err != nil {
			return err
		}
		logf("stole %s (owner=%s reason=%s)", o.id, o.owner, o.reason)
		return nil
	case claimref.No:
		return refuse("%s was re-claimed by another desk during the steal", o.id)
	}
	why := ""
	if held == claimref.No {
		why = c.why() // only this half was ever told why
	}
	return unknown("could not mint the replacement claim for %s%s", o.id, why)
}

func (c claims) show(o options) error {
	ref, held := c.Read(o.id)
	switch held {
	case claimref.No:
		logFree(o.id)
	case claimref.Unknown:
		return c.unreadable(o.id)
	default:
		logHeld(o.id, ref)
	}
	others, ok := c.aliases(o.id)
	if !ok {
		return unknown("could not list dispatch claims to check other spellings of %s%s", o.id, c.why())
	}
	var err error
	for _, other := range others {
		ref, live, ok := c.live(other)
		if !ok {
			err = unknown("could not read the claim on %s, another spelling of %s%s", other, o.id, c.why())
		} else if live {
			logf("ALIAS-HELD %s — %s at=%s age=%sm (same PR as %s)", other, ref.Msg, ref.Date, ageText(ref), o.id)
		}
	}
	return err
}

func logFree(id string) { logf("FREE %s (no %s%s in the repo)", id, claimref.Prefix, id) }

func logHeld(id string, ref claimref.Record) {
	note := ""
	if m, ok := age(ref); ok && field(ref.Msg, "state") == "claimed" && m >= claimedTTL() {
		note = fmt.Sprintf(" PREPARED-NOT-LAUNCHED (claimed %dm ago, no progress within the %dm window; "+
			"the next acquire reclaims it unless its branch is on the remote)", m, claimedTTL())
	}
	logf("HELD %s — %s at=%s age=%sm%s", id, ref.Msg, ref.Date, ageText(ref), note)
}

func (c claims) list() error {
	ids, ok := c.List()
	if ok == claimref.Unknown {
		return unknown("could not list dispatch claims%s", c.why())
	}
	if len(ids) == 0 {
		logf("(no dispatch claims in the repo)")
	}
	listed, blind := 0, 0
	for _, id := range ids {
		ref, held := c.Read(id)
		switch held {
		case claimref.Yes:
			logHeld(id, ref)
			listed++
		case claimref.No:
			logFree(id)
		default:
			warnf("could-not-check: %s%s%s", claimref.Prefix, id, c.why())
			blind++
		}
	}
	switch {
	case blind == 0:
		return nil
	case listed == 0:
		return unknown("none of the %d dispatch claim refs could be read — this listing shows nothing", blind)
	}
	warnf("partial: listed %d dispatch claim(s); %d claim ref(s) could not be read (exit %d) — "+
		"the listing is INCOMPLETE, never idle; removing or repairing an unreadable ref is a maintainer act",
		listed, blind, exitPartial)
	return kit.Exit(exitPartial)
}

var prKey = regexp.MustCompile(`^.+--pr-0*([0-9]+)(--security)?$`)

// aliases are the claims under another spelling of the same pull request's key.
func (c claims) aliases(id string) (out []string, ok bool) {
	want := prKey.FindStringSubmatch(id)
	if want == nil {
		return nil, true
	}
	ids, listed := c.List()
	if listed == claimref.Unknown {
		return nil, false
	}
	for _, other := range ids {
		if m := prKey.FindStringSubmatch(other); other != id && m != nil && slices.Equal(m[1:], want[1:]) {
			out = append(out, other)
		}
	}
	slices.Sort(out)
	return out, true
}

// live reads a claim and says whether it still stands: its branch is on the remote, or it is young enough.
func (c claims) live(id string) (ref claimref.Record, live, ok bool) {
	ref, held := c.Read(id)
	if held != claimref.Yes {
		return ref, false, held == claimref.No
	}
	old, ok := age(ref)
	if !ok {
		return ref, false, false
	}
	if exists, ok := c.BranchExists(field(ref.Msg, "branch")); ok && exists {
		return ref, true, true
	}
	return ref, old < ttl(ref), true
}

// checkAliases fails while another spelling of the key is held. A claim just written as written is then withdrawn.
func (c claims) checkAliases(id, written string) error {
	err := c.aliasHeld(id)
	if err == nil || written == "" {
		return err
	}
	ref, held := c.Read(id)
	if held == claimref.Unknown {
		return unknown("could not read %s for alias cleanup%s", id, c.why())
	}
	if held == claimref.Yes && ref.Msg == written && c.Remove(id, ref.Version) == claimref.Unknown {
		return unknown("could not release %s%s after alias check%s", claimref.Prefix, id, c.why())
	}
	return err
}

func (c claims) aliasHeld(id string) error {
	others, ok := c.aliases(id)
	if !ok {
		return unknown("could not list dispatch claims to check other spellings of %s%s", id, c.why())
	}
	for _, other := range others {
		ref, live, ok := c.live(other)
		if !ok {
			return unknown("could not read the claim on %s, another spelling of %s%s", other, id, c.why())
		}
		if live {
			reportHolder(other, ref)
			logf("  %s is another spelling of the same PR as %s — not dispatching", other, id)
			return kit.Exit(kit.ExitRefused)
		}
	}
	return nil
}
