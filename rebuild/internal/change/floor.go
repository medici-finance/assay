package change

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	FloorTier           = "strong"
	noStrengthTier      = "any"
	FloorOverrideEnv    = "DESK_MODEL_FLOOR_OVERRIDE"
	FloorOverrideMarker = "MODEL-FLOOR-OVERRIDE"
)

type FloorOutcome int

const (
	FloorRefuse FloorOutcome = iota
	FloorAllow
	FloorNoticeAllow
	FloorOverrideAllow
)

// ClaimLiveness is whether the claim a change was dispatched under still stands.
type ClaimLiveness int

const (
	ClaimUnknown ClaimLiveness = iota
	ClaimHeld
	ClaimReleased
)

func (c ClaimLiveness) String() string { return [...]string{"unknown", "held", "released"}[c] }

// FloorRisk is whether a change touches a risk path; unknown counts as yes.
type FloorRisk int

const (
	RiskUnknown FloorRisk = iota
	NotRiskClassed
	RiskClassed
)

type FloorDecision struct {
	Outcome FloorOutcome
	State   StampState
	Stamp   Stamp
	Message string
}

func FloorOverridden() bool { return strings.TrimSpace(os.Getenv(FloorOverrideEnv)) != "" }

const (
	floorHead    = "model-capability floor: "
	floorRecover = "(Incident-recovery override: set " + FloorOverrideEnv + "=1; it is logged loudly.)"
)

// Floor decides whether the session behind a change may make a write that carries authority.
// Only an unstamped change depends on the risk.
func Floor(tl Timeline, overridden bool, claim ClaimLiveness, risk FloorRisk) FloorDecision {
	d := floor(tl, overridden, claim)
	if d.Outcome != FloorNoticeAllow || risk == NotRiskClassed {
		return d
	}
	missing, why := "carries no dispatch attestation of the tier that produced it", ""
	if d.State == Stamped {
		missing = fmt.Sprintf("carries %s%s (model %q), which records no strength claim — the same as no attestation for strength",
			Dispatched.TierPrefix, noStrengthTier, d.Stamp.Model)
	}
	if risk == RiskUnknown {
		why = " (its risk class could not be established, and the floor fails CLOSED — an " +
			"undetermined risk is treated as risk-classed, never waived)"
	}
	d.Outcome = FloorRefuse
	d.Message = floorHead + "this authority-bearing write is on a RISK-CLASSED PR" + why + ", which must carry a " +
		"trustable " + FloorTier + "-tier attestation of the session that produced it — but this PR " + missing + ". An unstamped " +
		"NON-risk PR proceeds with a NOTICE; a risk-classed one REFUSES, because a stamp anyone could " +
		"self-apply is not attestation and neither is the absence of one. Escalate this write to a " +
		"strong-tier session whose DISPATCHER stamps it; for a review verdict, `deskdispatch --kit review` " +
		"mints the reviewer App's own trusted stamp. " + floorRecover
	return d
}

func floor(tl Timeline, overridden bool, claim ClaimLiveness) FloorDecision {
	stamp, state := Dispatched.Attested(tl, IsStampAuthority)
	decide := func(o FloorOutcome, format string, args ...any) FloorDecision {
		return FloorDecision{o, state, stamp, fmt.Sprintf(format, args...)}
	}
	if overridden {
		tier := stamp.Tier
		if tier == "" {
			tier = "none"
		}
		return decide(FloorOverrideAllow, "%s: the model-capability floor was BYPASSED via %s for incident recovery "+
			"(attested state: %s; tier: %s). This override is logged loudly and is not a routine "+
			"path — a normal authority-bearing write must clear the floor, not override it.",
			FloorOverrideMarker, FloorOverrideEnv, state, tier)
	}
	if aged := Dispatched.present(tl); claim == ClaimReleased && len(aged) > 0 {
		stamp, state = Stamp{}, StampUnknown
		return decide(FloorNoticeAllow, floorHead+"NOTICE — this PR carries %s, but the dispatch claim that stamp "+
			"was applied under has been RELEASED, so the dispatching cycle is over and the stamp "+
			"attests nothing about this write. It AGES OUT: the PR reads as UNSTAMPED and this "+
			"write proceeds, exactly as it would with no stamp at all. Re-dispatch the PR if this "+
			"write should carry a live attestation.", strings.Join(aged, " + "))
	}
	switch {
	case state == StampUnknown:
		return decide(FloorNoticeAllow, "%s", floorHead+"NOTICE — no dispatch attestation on this PR (a human-driven "+
			"session or a pre-attestation dispatch). The floor targets attested below-tier sessions and "+
			"does not brick unattested lanes, so this write proceeds.")
	case state == StampIndeterminate:
		return decide(FloorRefuse, "%sthe dispatch attestation on this PR is present but UNREADABLE, so it "+
			"cannot PROVE a %s tier and does not clear the floor — a stamp anyone could self-apply is not "+
			"attestation. %s %s", floorHead, FloorTier, whyUnreadable(tl), floorRecover)
	}
	return stamp.clears()
}

// clears judges a tier the dispatcher attested; one that is neither known value is below the floor.
func (s Stamp) clears() FloorDecision {
	decide := func(o FloorOutcome, format string, args ...any) FloorDecision {
		return FloorDecision{o, Stamped, s, fmt.Sprintf(format, args...)}
	}
	switch s.Tier {
	case FloorTier:
		return decide(FloorAllow, "%sOK — the dispatch attested for this PR is tier %q (model %q), at or above the %s floor.",
			floorHead, s.Tier, s.Model, FloorTier)
	case noStrengthTier:
		return decide(FloorNoticeAllow, "%sNOTICE — this PR carries %s%s (model %q), which records no "+
			"strength claim: the %[3]s tier value is the brief schema's \"no particular runner "+
			"demanded\", not an attestation that a below-%[5]s session ran. The floor targets "+
			"attested below-tier dispatches, so it reads this as UNATTESTED for strength and the "+
			"write proceeds. Re-dispatch at tier %[5]s if this write should be attested.",
			floorHead, Dispatched.TierPrefix, noStrengthTier, s.Model, FloorTier)
	}
	return decide(FloorRefuse, "%sthis authority-bearing write requires a %s-tier session, but the "+
		"dispatch attested for this PR is tier %q — BELOW the floor. Escalate to a strong-tier "+
		"session to perform this write; delegation downward is fine, escalating an "+
		"authority-bearing write upward is not. %s", floorHead, FloorTier, s.Tier, floorRecover)
}

func whyUnreadable(tl Timeline) string {
	if foreign := Dispatched.ForeignAppliers(tl, IsStampAuthority); len(foreign) > 0 {
		repair := "Re-stamp the PR under the dispatcher of its own lane — deskrestamp is " +
			"the first-class verb: it REMOVES a foreign stamp and re-applies the same (model, tier) " +
			"pair under that bound App, which is the only repair an append-only timeline allows — or " +
			"escalate this write to a strong-tier session."
		if !foreignVouched(tl) {
			repair = "deskrestamp refuses to repair this one: it re-attests a foreign " +
				"applier's content only when every standing applier is the roster's own blessing authority, " +
				"applied before the #336 legacy-backlog cutoff, and at least one of these is not (an App, " +
				"a bot, a non-driver login, or a post-cutoff application) — re-run the dispatch ceremony " +
				"instead, which validates a fresh --model/--tier under the dispatcher, or escalate this " +
				"write to a strong-tier session."
		}
		return "The dispatched-* labels this PR currently carries were applied by " + kit.StripControl(strings.Join(foreign, ", ")) +
			", and this floor accepts a stamp only from " + stampAuthorities() + ". " + repair
	}
	if orphans := Dispatched.Unattributed(tl); len(orphans) > 0 {
		it := "it"
		if len(orphans) > 1 {
			it = "them"
		}
		return fmt.Sprintf("This PR carries %s, but the label timeline read contains no standing `labeled` event for %s — "+
			"so who applied the stamp could not be established. That is could-not-check, not a cleared "+
			"floor and not an unstamped PR. Re-run this write against a complete timeline read; if the "+
			"labels really have no applying event, re-stamp the PR from the dispatcher.", kit.StripControl(strings.Join(orphans, ", ")), it)
	}
	has := func(prefix string) bool {
		return slices.ContainsFunc(tl.Present, func(l string) bool { return strings.HasPrefix(norm(l), prefix) })
	}
	cause := "The stamp's content does not resolve to one (model, tier): the labels are conflicting, " +
		"empty, or name a tier outside the vocabulary (" + strings.Join(Tiers, " | ") + ")."
	if !has(Dispatched.ModelPrefix) {
		cause = "The stamp is incomplete: a dispatched-tier label is present with no dispatched-model half."
	} else if !has(Dispatched.TierPrefix) {
		cause = "The stamp is incomplete: a dispatched-model label is present with no dispatched-tier half."
	}
	return cause + " Re-stamp the PR with exactly one dispatched-model label and one dispatched-tier label, or " +
		"escalate this write to a strong-tier session."
}

func foreignVouched(tl Timeline) bool {
	standing := Dispatched.standing(tl)
	return !slices.ContainsFunc(Dispatched.present(tl), func(l string) bool {
		e, ok := standing[l]
		vouched, _ := RestampVouches(tl, l)
		return ok && !IsStampAuthority(e.AppliedBy) && !vouched
	})
}

// stampAuthorities names, for a message, everyone whose stamp counts.
func stampAuthorities() string {
	var apps []string
	for _, role := range DispatcherRoles {
		if login, ok := kit.RoleAppLogin(role); ok {
			apps = append(apps, fmt.Sprintf("%s (roster role %q)", login, role))
		}
	}
	who := strings.Join(apps, " or ")
	if len(apps) == 0 {
		who = "no dispatcher identity at all — this roster binds neither of the dispatching roles (" +
			strings.Join(DispatcherRoles, " | ") + "), so it vouches for nobody"
	}
	c := kit.EffectiveConfig()
	if !c.Configured() || len(c.StampLogins) == 0 {
		return who + "; no " + kit.EnvStampTrustedLogins + " allowance is configured, so no trusted human login vouches either"
	}
	return who + "; or a trusted login of the " + kit.EnvStampTrustedLogins + " allowance (" +
		strings.Join(kit.SortedKeys(c.StampLogins), ", ") + ")"
}

// Settle keeps the full model name a change already carries when want gives only its family.
func (k StampKind) Settle(tl Timeline, want []string, authority func(string) bool) []string {
	asked, state := k.Read(want)
	have, attested := k.Attested(tl, authority)
	if state != Stamped || attested != Stamped || have.Model == asked.Model || family(have.Model) != asked.Model {
		return want
	}
	out := slices.Clone(want)
	for i, l := range out {
		if strings.HasPrefix(norm(l), k.ModelPrefix) {
			out[i] = k.ModelPrefix + have.Model
		}
	}
	return out
}

// family is the family word of a model name: claude-opus-5 and claude-3-opus are both opus.
func family(slug string) string {
	words := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '.' })
	version := func(w string) bool { return strings.ContainsAny(w, "0123456789") }
	switch i := slices.IndexFunc(words, version); {
	case i == 1 && len(words) > 2 && !version(words[2]):
		return words[2]
	case i >= 2:
		return words[i-1]
	}
	return ""
}
