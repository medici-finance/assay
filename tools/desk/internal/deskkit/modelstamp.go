package deskkit

// modelstamp.go — the `dispatched-model:<slug>` + `dispatched-tier:<strong|any>`
// dispatcher-attestation stamp, and the READER contract every consumer of it must use.
//
// WHAT THIS IS. In an agentic fleet the actor is a tuple — role-App × model (strength) ×
// area — and the model axis is the one currently unusable as a metric input, because
// which model actually ran is honor-system self-report (the exec-tier rule is explicit:
// "statusgen never verifies which model actually ran — pickup-side compliance is
// honor-system self-report"). This file declares the ONE input that is NOT self-report:
// the DISPATCHER knows exactly which model it launched, and its stamp on the worker's PR
// is other-actor attestation the trust rules already allow.
//
// TWO LABELS, applied by the DISPATCHER. Immediately after a dispatched draft PR opens, the
// DISPATCHER of that lane — the desk App for the work lanes, the reviewer App for the review
// lane it dispatches itself (DispatcherRoles); always the OTHER actor, never the dispatched
// session itself — applies two labels:
//
//	dispatched-model:<slug>   the lowercase model slug it launched (e.g. opus-4.8, kimi-3,
//	                          glm5.2). An OPEN vocabulary — new models appear — so the writer
//	                          validates slug SHAPE, not membership in a fixed list.
//	dispatched-tier:<tier>    the strength tier: one of the brief-schema `exec-tier:` values
//	                          (strong | any). A CLOSED vocabulary, validated on write.
//
// A SECOND PAIR FOR AUTHORING (#2760). The coordinator's stamp of the session it launched to
// AUTHOR a change is `authored-model:` + `authored-tier:` (StampAuthored), never dispatched-*.
// The two used to share dispatched-*, so whichever stamp ran later replaced the other. Each
// reader and writer here is scoped to one StampKind; the floor reads dispatched-* only.
//
// THE CLAIM IS PRECISE — ATTESTATION OF DISPATCH, NOT SURVEILLANCE OF EXECUTION. The
// dispatcher attests what it LAUNCHED. It does not claim to have observed every token the
// session later produced; a session that silently swapped models mid-run is outside what
// this stamp can see. That bound is the difference between this input and the exec-tier
// honor-system it repairs, and it is why the tier axis is worth trusting only as far as
// "the dispatcher launched a strong-tier runner", never "a strong model produced this
// diff".
//
// ONE DECLARED SOURCE FOR THE TIER VOCABULARY (derive-or-diff). The tier set is NOT a
// fresh list invented here. It IS the brief-schema `exec-tier:` value set — the same
// `{any, strong}` that statusgen enforces on every brief.
// A second hand-maintained tier list is exactly the drift the `raised-by` reader
// (raisedby.go) exists to prevent: the metric would keep reporting confidently against a
// vocabulary nobody was emitting. statusgen and this tool are SEPARATE Go modules with no
// dependency edge, so `validExecTier` (unexported, and across a module boundary) cannot be
// imported; this file therefore MIRRORS it, and pins the mirror with a test
// (TestModelStampTierVocabularyIsExecTierSet) so a divergence is loud at build time rather
// than silent in a dashboard. If the modules are ever unified, collapse this to a single
// declaration — the mirror is a boundary artifact, not a design choice.
//
// THREE-STATE, and it is the load-bearing part. A metric over these
// labels has THREE answers per PR, never two:
//
//	ModelStamped        one dispatched-model label naming a non-empty slug AND one
//	                    dispatched-tier label naming a valid tier — the complete stamp.
//	ModelUnknown        NO stamp. This is the ZERO VALUE, deliberately, and it is NEVER a
//	                    default model: an unstamped PR contributes no model-keyed signal,
//	                    full stop.
//	ModelIndeterminate  the stamp is present but unreadable — conflicting labels (two
//	                    different model slugs, or two different tiers), a malformed half
//	                    (empty slug, a tier outside the set), only ONE of the two labels
//	                    (an incomplete stamp), or a stamp applied by a NON-DISPATCHER
//	                    identity (see below).
//
// UNKNOWN IS NOT A DEFAULT MODEL. Backfill is out of scope: every pre-adoption PR reads
// ModelUnknown forever, and per-model history starts accumulating honestly at adoption.
// The entire standing corpus is unstamped, so a reader that collapsed Unknown into any
// default model would land the whole backlog in one bucket and report a confident wrong
// number. There is no default here to choose: the zero value is Unknown, so a consumer
// that forgets to handle the state gets the non-answer rather than an answer.
//
// SELF-REPORTED TAGS ARE WORTHLESS BY DESIGN. A `dispatched-model:` label applied by the
// WORKER's own App — or any identity that is not the dispatcher — reads Indeterminate, not
// Stamped. That is the whole point: a stamp anyone could apply to themselves is the
// exec-tier honor-system with extra steps. The label-content reader (ModelStampOf) cannot
// see WHO applied a label; the applier-aware reader (AttestedModelStampOf) takes a
// StampTimeline (the labels the PR CARRIES plus the ordered label events) and downgrades to
// Indeterminate when the STANDING application of a dispatched-* label came from a
// non-dispatcher. A consumer that needs the strong form MUST use the applier-aware reader;
// the content reader answers only "what do the labels say", not "may I trust them".
//
// STANDING, NOT HISTORICAL — and it is a correctness property, not a nicety. A GitHub
// timeline is APPEND-ONLY. A reader that took ANY historical `labeled` event as the applier
// made a foreign stamp PERMANENT: the real dispatcher could remove the labels and re-apply
// them under its own identity, and the reader still found the original foreign event and
// refused every authority-bearing write on that PR forever, with no repair available to
// anyone. The applier is therefore the actor of the LAST `labeled` event for each currently
// present label that is not followed by an `unlabeled` of the same name. A foreign stamp
// that is still standing is NOT laundered by this — only a genuine re-stamp is honoured.
//
// SINGLE-POINT-OF-FAILURE, and the layer behind it. The one fragile step is the dispatcher
// applying the labels reliably. The reader's ModelUnknown is fail-safe underneath it — a
// silently broken stamp step yields unstamped PRs that simply contribute no signal, never
// a wrong one — and a diagnostics reader can print the stamped-share so a broken
// step is visible in the dailies rather than silent.
//
// CONSUMER BOUNDARY. The per-model / per-tier failure-rate tables (the reputation-metrics
// family) and the demanded-tier-vs-dispatched-tier mismatch NOTICE
// (a later reader) are the readers this exists for, and NEITHER is implemented here. What
// they need from this file is: the two labels, the tier vocabulary, and the three states
// as first-class values they can report separately rather than fold into a denominator.

import (
	"fmt"
	"sort"
	"strings"
)

// DispatchedModelPrefix carries the model slug the dispatcher launched. It is the ONE
// spelling of it: writers build the label through DispatchedModelLabel and readers match
// through ModelStampOf, so no consumer restates the string.
const DispatchedModelPrefix = "dispatched-model:"

// DispatchedTierPrefix carries the strength tier the dispatcher launched. One spelling,
// same discipline as the model prefix.
const DispatchedTierPrefix = "dispatched-tier:"

// AuthoredModelPrefix / AuthoredTierPrefix are the AUTHORING pair (#2760): the model and tier
// the coordinator launched to WRITE a change, applied after the worker's draft PR opens
// (`deskdispatch --stamp-only --kit worker`). It is a separate namespace from dispatched-*
// on purpose. Both stamps used to write dispatched-*, so whichever ran later replaced the
// other: a review dispatch erased the record of who authored the change, and a late
// authoring stamp erased the review session's attestation the floor reads. dispatched-*
// stays the REVIEW-session attestation, and no floor reads authored-*.
const (
	AuthoredModelPrefix = "authored-model:"
	AuthoredTierPrefix  = "authored-tier:"
)

// StampKind names which label pair a stamp lives in. Every reader and writer in this file
// is scoped to ONE kind, so a re-stamp of one pair can never remove or overwrite the other.
type StampKind int

const (
	// StampDispatch is the ZERO VALUE: the dispatched-* pair, the session attestation the
	// capability floor, the auto-lane and the verifier admission read. The pre-#2760
	// exported functions (ModelStampLabels, ModelStampOf, AttestedModelStampOf,
	// ReStampRemovals, ApplyVerifiedModelStamp) are this kind.
	StampDispatch StampKind = iota
	// StampAuthored is the authored-* pair: the coordinator's attestation of the model and
	// tier it launched to author a change. Same writer authority, same three states, its
	// own labels.
	StampAuthored
)

// ModelPrefix is the model-half label prefix of this kind.
func (k StampKind) ModelPrefix() string {
	if k == StampAuthored {
		return AuthoredModelPrefix
	}
	return DispatchedModelPrefix
}

// TierPrefix is the tier-half label prefix of this kind.
func (k StampKind) TierPrefix() string {
	if k == StampAuthored {
		return AuthoredTierPrefix
	}
	return DispatchedTierPrefix
}

// String names the kind for receipts: "authored" or "dispatched".
func (k StampKind) String() string {
	if k == StampAuthored {
		return "authored"
	}
	return "dispatched"
}

// LabelDescription is the description a label of this kind is created with.
func (k StampKind) LabelDescription() string {
	if k == StampAuthored {
		return "Coordinator attestation of the model and tier launched to author this change"
	}
	return "Dispatcher attestation of the selected model and tier"
}

// execTierValues is the tier vocabulary — a MIRROR of the brief-schema `exec-tier:` value
// set ({any, strong}). See the file comment for
// why it is mirrored rather than imported (separate Go modules) and why
// TestModelStampTierVocabularyIsExecTierSet pins it. It is declared ONCE here and every
// caller — writer and reader — projects from it, so there is no second in-package list to
// drift.
var execTierValues = []string{"any", "strong"}

// DispatchTiers returns the tier vocabulary, sorted, as a fresh slice a caller may not
// mutate the backing of. It is the whole set: rendering usage text and validating a tier
// argument both go through this rather than restating {any, strong}.
func DispatchTiers() []string {
	out := make([]string, len(execTierValues))
	copy(out, execTierValues)
	sort.Strings(out)
	return out
}

// CanonicalDispatchTier is the ONE normalisation of a tier spelling: trimmed and lower-cased,
// then checked against the exec-tier vocabulary. It returns the canonical token and whether it
// is in the vocabulary. Every reader that accepts a tier spelling (the --tier flag, the stamp
// label, the dispatch record) goes through it, so a spelling one of them accepts can never be
// one another refuses.
func CanonicalDispatchTier(tier string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(tier))
	return want, want != "" && isDispatchTier(want)
}

func isDispatchTier(tier string) bool {
	for _, t := range execTierValues {
		if t == tier {
			return true
		}
	}
	return false
}

// ModelState is the three-state answer to "which model (and tier) did the dispatcher
// attest for this PR?".
type ModelState int

const (
	// ModelUnknown is the ZERO VALUE and means NO stamp was found. It is a non-answer,
	// never a default model: an unstamped PR contributes no model-keyed signal. A
	// consumer that treats it as any particular model is asserting something the data
	// does not say.
	ModelUnknown ModelState = iota
	// ModelStamped means one dispatched-model label named a non-empty slug and one
	// dispatched-tier label named a valid tier — the complete stamp.
	ModelStamped
	// ModelIndeterminate is the could-not-check state: conflicting labels, a malformed
	// half (empty slug or an out-of-vocabulary tier), an incomplete stamp (only one of
	// the two labels), or a stamp applied by a non-dispatcher identity. The PR asserts a
	// dispatch attestation this package cannot resolve to one (model, tier).
	ModelIndeterminate
)

func (s ModelState) String() string {
	switch s {
	case ModelStamped:
		return "stamped"
	case ModelIndeterminate:
		return "indeterminate"
	default:
		return "unknown"
	}
}

// Answered reports whether the state names a (model, tier). It exists so a consumer writes
// `if !state.Answered()` rather than comparing against one of the two non-answers and
// forgetting the other — the enumeration that omits Indeterminate is the bug this
// prevents.
func (s ModelState) Answered() bool { return s == ModelStamped }

// ModelStamp is the (model, tier) a Stamped PR carries. Both fields are "" for every state
// except ModelStamped, so a consumer that reads the fields without checking the state
// still sees the non-answer rather than a partial one.
type ModelStamp struct {
	Model string // lowercase model slug, verbatim from the label
	Tier  string // "strong" | "any"
}

// DispatchedModelLabel validates a model slug's SHAPE and returns the label to apply. It
// is the ONLY admissible way to construct the model half of a stamp: a caller that formats
// the string itself can publish a slug carrying a space, an uppercase run, or a personal
// handle onto every PR it touches.
//
// The vocabulary is OPEN (new models appear), so this validates shape, not membership:
// lowercased, non-empty, and made only of [a-z0-9.-] with at least one alphanumeric rune.
// That is the same lowercase/dash shape RaisedByLabel enforces, for the same reason — a
// label is published, so a human name or id must not be able to reach one.
func DispatchedModelLabel(slug string) (string, error) { return StampDispatch.modelLabel(slug) }

func (k StampKind) modelLabel(slug string) (string, error) {
	want := strings.ToLower(strings.TrimSpace(slug))
	if want == "" {
		return "", Refused(k.ModelPrefix() + " an empty slug is not a stamp — " +
			"omit the label entirely if the dispatched model is genuinely unrecorded, so the PR reads " +
			"UNKNOWN rather than carrying a blank model")
	}
	alnum := false
	for _, r := range want {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			alnum = true
		case r == '-' || r == '.':
			// separators, fine
		default:
			return "", Refused(k.ModelPrefix() + " slug " + StripControl(slug) +
				" carries a character outside [a-z0-9.-] — a model slug is lowercase letters, digits, " +
				"dot and dash only, so a space, an uppercase run or a personal handle cannot reach a " +
				"published label")
		}
	}
	if !alnum {
		return "", Refused(k.ModelPrefix() + " slug " + StripControl(slug) +
			" has no alphanumeric character — a run of only separators is not a model slug")
	}
	return k.ModelPrefix() + want, nil
}

// DispatchedTierLabel validates a tier against the exec-tier vocabulary and returns the
// label to apply. It is the ONLY admissible way to construct the tier half of a stamp: a
// caller that formats the string itself can stamp a tier outside {any, strong}, and a
// metric grouping by a tier nobody is bound to reports a category with one member forever.
//
// The refusal enumerates the vocabulary, because "invalid tier" without the set is a
// refusal the caller cannot act on.
func DispatchedTierLabel(tier string) (string, error) { return StampDispatch.tierLabel(tier) }

func (k StampKind) tierLabel(tier string) (string, error) {
	want, ok := CanonicalDispatchTier(tier)
	if want == "" {
		return "", Refused(k.TierPrefix() + " an empty tier is not a stamp — " +
			"the tier vocabulary is the brief-schema exec-tier set (" + strings.Join(DispatchTiers(), " | ") +
			"); omit the label if the tier is genuinely unrecorded")
	}
	if !ok {
		return "", Refused(k.TierPrefix() + " " + StripControl(tier) +
			" is not an exec-tier value. The vocabulary is the brief-schema exec-tier set: " +
			strings.Join(DispatchTiers(), " | ") + " — it is DERIVED from that one set, not a second " +
			"list, so a tier outside it groups the metric by a value nothing emits")
	}
	return k.TierPrefix() + want, nil
}

// ModelStampLabels builds BOTH halves at once — the two labels the dispatcher applies to a
// PR — validating each. It returns an error if either half is invalid, so a caller never
// applies a half-stamp from a bad input (the incomplete-stamp state exists for transport
// failures, not for a writer that should have refused up front).
func ModelStampLabels(slug, tier string) (labels []string, err error) {
	return StampDispatch.Labels(slug, tier)
}

// Labels builds both halves of a stamp of this kind, validating each (see ModelStampLabels).
func (k StampKind) Labels(slug, tier string) (labels []string, err error) {
	ml, err := k.modelLabel(slug)
	if err != nil {
		return nil, err
	}
	tl, err := k.tierLabel(tier)
	if err != nil {
		return nil, err
	}
	return []string{ml, tl}, nil
}

// ModelStampOf is the label-CONTENT reader: given a PR's label names, answer which model
// and tier the stamp names, in three states. It answers "what do the labels say", NOT "may
// I trust them" — a consumer that needs the self-report defence must use
// AttestedModelStampOf, which additionally checks WHO applied the labels.
//
// The slug/tier are returned lowercased and trimmed, verbatim from the labels; the slug is
// NOT re-validated for shape (a stamp is a historical fact about a filing, like
// RaisedByOf's role — re-validating at read time rewrites history as the vocabulary
// evolves). An empty half, a tier outside the set, a conflict, or an incomplete stamp all
// resolve to Indeterminate. Both returned fields are "" for every state except
// ModelStamped.
func ModelStampOf(labels []string) (ModelStamp, ModelState) { return StampDispatch.StampOf(labels) }

// StampOf is the label-content reader for this kind only (see ModelStampOf). Labels of the
// other kind are not part of this stamp and are ignored.
func (k StampKind) StampOf(labels []string) (ModelStamp, ModelState) {
	modelPrefix, tierPrefix := k.ModelPrefix(), k.TierPrefix()
	modelFound := ""
	modelCount := 0
	modelEmpty := false
	modelConflict := false

	tierFound := ""
	tierCount := 0
	tierEmpty := false
	tierBad := false
	tierConflict := false

	for _, l := range labels {
		name := strings.ToLower(strings.TrimSpace(l))
		switch {
		case strings.HasPrefix(name, modelPrefix):
			modelCount++
			v := strings.TrimSpace(strings.TrimPrefix(name, modelPrefix))
			if v == "" {
				modelEmpty = true
				continue
			}
			if modelFound != "" && modelFound != v {
				modelConflict = true
			}
			modelFound = v
		case strings.HasPrefix(name, tierPrefix):
			tierCount++
			v := strings.TrimSpace(strings.TrimPrefix(name, tierPrefix))
			if v == "" {
				tierEmpty = true
				continue
			}
			if !isDispatchTier(v) {
				tierBad = true
				continue
			}
			if tierFound != "" && tierFound != v {
				tierConflict = true
			}
			tierFound = v
		}
	}

	// No stamp at all — the zero value, and never a default.
	if modelCount == 0 && tierCount == 0 {
		return ModelStamp{}, ModelUnknown
	}

	// Any malformed or conflicting half is a could-not-check. So is a HALF stamp: the
	// stamp is two labels, and one label present is an incomplete attestation (a
	// transport failure between the two applies), not a readable one.
	switch {
	case modelConflict || tierConflict,
		modelEmpty || tierEmpty,
		tierBad,
		modelCount == 0 || tierCount == 0,
		modelFound == "" || tierFound == "":
		return ModelStamp{}, ModelIndeterminate
	}

	// modelCount/tierCount may exceed 1 here only when every label of that kind named the
	// SAME value (a duplicate label is not a conflict).
	return ModelStamp{Model: modelFound, Tier: tierFound}, ModelStamped
}

// LabelEvent is ONE label mutation from the issue/PR timeline — a `labeled` or an
// `unlabeled` event, and the login that performed it. AttestedModelStampOf needs the actor
// because a self-applied dispatched-* label is worthless by design; it needs the REMOVALS
// because a GitHub timeline is APPEND-ONLY, so without them a label applied once by a
// foreign login can never be repaired (see StampTimeline).
type LabelEvent struct {
	Name      string // the label name, e.g. "dispatched-model:opus-4.8"
	AppliedBy string // GitHub login of the actor who added (or removed) the label
	Removed   bool   // true for an `unlabeled` event: this application was superseded
	// CreatedAt is when the event happened (RFC3339), "" when the forge reported none. The
	// applier-aware model-capability floor (StampTimeline) reduces by ORDER and does not read
	// it; it is carried for the SECOND consumer, cmd/deskboard's detectNonCommitResolution,
	// which must compare a resolution label's ADD time against the last review to tell a
	// post-review resolution from an old one (freeze rule: added with that consumer).
	CreatedAt string
	// AppliedByID is the numeric account id of the actor who performed the event, 0 when the
	// forge reported none (a deleted account, a system event). A login alone cannot be pinned to
	// an identity, so a consumer that must tell a declared human from an automated account
	// (statusgen's label-removal hold) compares login AND this id. Additive: no
	// existing reader looks at it.
	AppliedByID int64
	// Via says how the event was done: LabelByHand, or LabelByApp when an App acted under the
	// actor's own account (a user-to-server token), which login and id cannot show. "" = the forge
	// did not say, which is could-not-check and never "by hand". Additive: read by the label
	// history (op 64) only.
	Via string `json:",omitempty"`
	// AppliedByNode is the forge's global id of that account, "" where the forge gave none. Only the
	// kept label histories (keptlabels.go) read it, to ask what the account is called now.
	AppliedByNode string `json:",omitempty"`
}

const (
	LabelByHand = "hand"
	LabelByApp  = "app"
)

// StampTimeline is the applier-aware reader's whole input: the labels CURRENTLY on the PR,
// and the ordered label events that put them there.
//
// WHY BOTH, AND WHY THE EVENTS ARE NOT ENOUGH. A GitHub timeline is APPEND-ONLY: a
// `labeled` event is never rewritten or deleted, so a reader that treats ANY historical
// `labeled` event for a dispatched-* label as "the applier" makes a foreign stamp permanent
// — the real dispatcher can remove the label and re-apply it under its own identity and the
// reader still sees the original foreign event, so the PR is refused forever and there is no
// repair. Present + ordered events is what makes a genuine RE-STAMP readable: for each label
// still on the PR, the applier is the actor of the LAST `labeled` event not followed by an
// `unlabeled` of the same name.
//
// WHY THE PRESENT SET IS SEPARATE AND AUTHORITATIVE. Presence is NOT derived from the
// events, because a truncated or partial timeline read would then make a present stamp look
// ABSENT — and absent proceeds on the NOTICE path. That is the one direction this floor must
// never fail. So the present set comes from the labels API, and a present dispatched-* label
// the events cannot attribute is could-not-check (UNREADABLE), never unstamped.
//
// Events must be OLDEST FIRST — the order both forge timeline reads return them in.
type StampTimeline struct {
	Present []string     // label names currently on the PR, from the labels read
	Events  []LabelEvent // `labeled`/`unlabeled` events, OLDEST FIRST
}

// normLabel is the ONE spelling of label-name normalization the stamp readers share, so the
// present set and the event stream cannot key on subtly different strings.
func normLabel(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// isStampLabelName reports whether a NORMALIZED label name is one half of a dispatch stamp.
func isStampLabelName(name string) bool { return StampDispatch.isLabel(name) }

func (k StampKind) isLabel(name string) bool {
	return strings.HasPrefix(name, k.ModelPrefix()) || strings.HasPrefix(name, k.TierPrefix())
}

// presentStampLabels returns the normalized, de-duplicated dispatched-* labels currently on
// the PR, sorted, so every caller enumerates the same set in the same order.
func presentStampLabels(present []string) []string { return StampDispatch.present(present) }

func (k StampKind) present(present []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range present {
		n := normLabel(l)
		if !k.isLabel(n) || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// resolveStampAppliers answers, for every dispatched-* label CURRENTLY present, WHO applied
// the standing application of it — and names the present labels no standing application
// could be found for.
//
// THE RULE, and it is the whole fix. Walk the events in order; a `labeled` event records its
// actor as the standing applier of that name, and a later `unlabeled` of the same name
// SUPERSEDES it (the application it recorded is gone). What survives the walk is, per label
// name, the actor of the last `labeled` event not followed by an `unlabeled` — which is
// exactly the application the PR is carrying now. A foreign stamp that was removed and
// re-applied by the dispatcher therefore reads as the DISPATCHER's; a foreign stamp that is
// still standing reads as foreign. The fix respects a real re-stamp without laundering
// history.
//
// unattributed lists present dispatched-* labels with no standing `labeled` event — an
// incomplete timeline read. It is returned SEPARATELY rather than folded into the applier
// map with an empty login, because "nobody applied this" and "an actor the timeline does not
// name applied this" have different remedies and the refusal has to say which one it found.
func resolveStampAppliers(tl StampTimeline) (appliers map[string]string, unattributed []string) {
	return StampDispatch.appliers(tl)
}

func (k StampKind) appliers(tl StampTimeline) (appliers map[string]string, unattributed []string) {
	standing := map[string]string{}
	for _, e := range tl.Events {
		n := normLabel(e.Name)
		if !k.isLabel(n) {
			continue
		}
		if e.Removed {
			delete(standing, n)
			continue
		}
		standing[n] = strings.TrimSpace(e.AppliedBy)
	}
	appliers = map[string]string{}
	for _, n := range k.present(tl.Present) {
		who, ok := standing[n]
		if !ok {
			unattributed = append(unattributed, n)
			continue
		}
		appliers[n] = who
	}
	return appliers, unattributed
}

// UnattributedStampLabels names every dispatched-* label the PR CARRIES that the timeline
// read cannot attribute to any applier — a present stamp with no standing `labeled` event,
// i.e. a timeline this reader did not see all of.
//
// IT EXISTS FOR THE REFUSAL MESSAGE, for the same reason NonDispatcherStampAppliers does:
// "unreadable" without the cause is a verdict the operator cannot act on, and the remedy
// here (re-read the timeline / re-stamp the PR) is not the remedy for a foreign applier.
func UnattributedStampLabels(tl StampTimeline) []string {
	_, unattributed := resolveStampAppliers(tl)
	return unattributed
}

// StandingStampApplierAt reports the login and CreatedAt (RFC3339, possibly "" when the
// forge reported none) of a PRESENT dispatched-* label's standing (most recent,
// not-yet-superseded) application, and whether the timeline carries a standing event for
// it at all. resolveStampAppliers's aggregate view drops CreatedAt; this exists for a
// consumer that needs to reason about WHEN a label was applied, not just BY WHOM —
// deskrestamp's driver-only, cutoff-gated provenance bar (#336, SEC-1b round 3) is the
// first one.
func StandingStampApplierAt(tl StampTimeline, label string) (who, createdAt string, ok bool) {
	standing := map[string]LabelEvent{}
	for _, e := range tl.Events {
		n := normLabel(e.Name)
		if !isStampLabelName(n) {
			continue
		}
		if e.Removed {
			delete(standing, n)
			continue
		}
		standing[n] = e
	}
	ev, found := standing[normLabel(label)]
	if !found {
		return "", "", false
	}
	return strings.TrimSpace(ev.AppliedBy), ev.CreatedAt, true
}

// AttestedModelStampOf is the applier-aware reader — the STRONG form a consumer must use
// when it needs the self-report defence. It reads the same content as ModelStampOf but
// first requires that EVERY dispatched-* label was applied by a dispatcher identity: if
// any was applied by a non-dispatcher (or by an actor isDispatcher cannot vouch for),
// the whole stamp is Indeterminate, because a stamp anyone can self-apply is not
// attestation.
//
// isDispatcher answers "may this login's stamp count as attestation?" — inject
// IsStampAuthorityLogin against the live roster (the bound dispatcher slugs PLUS the
// roster-configured ASSAY_STAMP_TRUSTED_LOGINS allowance, #336), IsDispatcherLogin where
// the strict dispatcher-only question is meant, or a test stub. A nil predicate cannot
// vouch for anyone, so a PR that carries any dispatched-* label with a nil predicate is
// Indeterminate (could-not-check), never Stamped: the strong reader fails safe rather
// than trusting an applier it cannot check. A PR with NO dispatched-* labels is Unknown
// regardless of the predicate.
func AttestedModelStampOf(tl StampTimeline, isDispatcher func(applier string) bool) (ModelStamp, ModelState) {
	return StampDispatch.AttestedStampOf(tl, isDispatcher)
}

// AttestedStampOf is the applier-aware reader for this kind only (see AttestedModelStampOf).
func (k StampKind) AttestedStampOf(tl StampTimeline, isDispatcher func(applier string) bool) (ModelStamp, ModelState) {
	if len(k.present(tl.Present)) == 0 {
		// No label of this kind ON THE PR: the applier question does not arise, and the
		// content reader will return Unknown. Historical stamp events that were later
		// removed are deliberately NOT consulted here — a stamp the PR no longer carries is
		// not an attestation it is making.
		return k.StampOf(tl.Present)
	}
	appliers, unattributed := k.appliers(tl)
	if len(unattributed) > 0 {
		// A standing stamp the timeline read cannot attribute. Could-not-check, never
		// unstamped: the NOTICE path is the one direction this floor must not fail.
		return ModelStamp{}, ModelIndeterminate
	}
	for _, who := range appliers {
		if isDispatcher == nil || !isDispatcher(who) {
			// The STANDING application of a dispatched-* label came from someone the
			// predicate will not vouch for. Self-report is worthless by design.
			return ModelStamp{}, ModelIndeterminate
		}
	}
	return k.StampOf(tl.Present)
}

// ForeignStampLabels names the dispatched-* labels the PR CARRIES whose standing
// application this predicate will not vouch for — including any the timeline cannot
// attribute at all. It is the exact set a RE-STAMP has to remove before applying its own.
//
// IT IS THE WRITER'S HALF OF THE APPEND-ONLY PROBLEM. Labels are a SET, so `--add-label`
// over a label the PR already carries is a NO-OP: a dispatcher re-running its stamp step on
// a PR someone else stamped changes nothing, and the PR keeps refusing every
// authority-bearing write. The only repair the forge offers is to REMOVE the label and
// re-apply it, which is what the reader above now reads — so the writer needs to know which
// labels those are. Reader and writer therefore project the same answer from one function
// rather than each deciding what "foreign" means.
//
// An UNATTRIBUTABLE label is included, deliberately: the dispatcher re-applying a label it
// cannot prove it applied is safe (the result is a label it definitely applied), while
// leaving it is the state the floor refuses. A nil predicate vouches for nobody, so every
// present stamp label is returned.
func ForeignStampLabels(tl StampTimeline, isDispatcher func(applier string) bool) []string {
	appliers, unattributed := resolveStampAppliers(tl)
	out := append([]string(nil), unattributed...)
	for name, who := range appliers {
		if isDispatcher != nil && isDispatcher(who) {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// ReStampRemovals names every dispatched-* label CURRENTLY on the PR that a re-stamp to the
// exact label set `want` must REMOVE before applying `want`, so that afterwards the PR
// carries exactly `want`, each standing under the dispatcher.
//
// WHY IT TAKES `want` AND ForeignStampLabels DOES NOT. ForeignStampLabels answers only the
// APPLIER question — which present stamp labels a non-dispatcher applied — because that is the
// whole of the append-only repair for a stamp whose CONTENT is already the right pair. But a
// re-dispatch also has to survive a stamp whose content is WRONG: an earlier run of the
// dispatcher ITSELF may have left a different model slug, a stale tier, a second tier, or an
// out-of-vocabulary half. Those labels were applied by the dispatcher, so ForeignStampLabels
// leaves them — and adding the new pair on top cannot displace them, because labels are a SET,
// so the stamp stays conflicting (ModelIndeterminate) and every authority-bearing write keeps
// refusing. That is the "present-but-unreadable, re-dispatch cannot fix" deadlock: re-dispatch
// reported OK yet the floor still refused, because the step only ever cleared FOREIGN labels.
// A re-stamp that means to REPLACE a corrupt stamp with a good one must therefore clear every
// present dispatched-* label that is not part of the pair it is about to apply, regardless of
// who applied it — which is the dispatcher-identity recovery the floor's refusal already tells
// the operator to run.
//
// A present dispatched-* label is removed when EITHER:
//   - its name is NOT in `want` — a conflicting, stale, or malformed stamp label. It keeps the
//     stamp unreadable no matter what `want` adds on top, and this holds REGARDLESS of the
//     applier: a wrong label the dispatcher itself left on an earlier run is just as unreadable
//     as a foreign one, and only removing it repairs the PR.
//   - its name IS in `want` but its standing application is not the dispatcher's (foreign, or a
//     present label the timeline read cannot attribute) — remove-and-re-apply under the
//     dispatcher is the only repair an append-only timeline offers (the ForeignStampLabels
//     case, subsumed here).
//
// A `want` label already standing under the dispatcher is NOT listed: leaving it and adding
// over it is a harmless no-op, and removing it would churn the timeline and briefly leave the
// PR unstamped for nothing.
//
// This never widens what the floor TRUSTS — it only lets the DISPATCHER replace a corrupt
// stamp with a clean one. A stamp applied by anyone else still reads Indeterminate (the reader
// is unchanged), and a re-stamp to a below-floor `want` tier still clears to a Stamped-but-
// below state the floor refuses. The security guarantee is untouched; the deadlock is not.
//
// `want` is normalized the same way present labels are. A nil predicate vouches for nobody, so
// every present stamp label whose name is in `want` is removed too — the same fail-closed
// direction the reader takes.
func ReStampRemovals(tl StampTimeline, want []string, isDispatcher func(applier string) bool) []string {
	return StampDispatch.ReStampRemovals(tl, want, isDispatcher)
}

// ReStampRemovals is the re-stamp removal set for this kind only (see the package-level
// ReStampRemovals). It never names a label of the other kind: an authoring re-stamp cannot
// remove a review session's dispatched-* pair, and a review re-stamp cannot remove the
// authored-* pair (#2760).
func (k StampKind) ReStampRemovals(tl StampTimeline, want []string, isDispatcher func(applier string) bool) []string {
	wantSet := map[string]bool{}
	for _, w := range want {
		wantSet[normLabel(w)] = true
	}
	appliers, unattributed := k.appliers(tl)
	unattr := map[string]bool{}
	for _, u := range unattributed {
		unattr[u] = true
	}
	var out []string
	for _, n := range k.present(tl.Present) {
		switch {
		case !wantSet[n]:
			// Conflicting / stale / malformed stamp content — must go regardless of applier.
			out = append(out, n)
		case unattr[n]:
			// A `want` label the timeline read cannot attribute — re-apply under the dispatcher.
			out = append(out, n)
		default:
			// A `want` label whose standing application is foreign — remove so the re-apply takes.
			if who := appliers[n]; isDispatcher == nil || !isDispatcher(who) {
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// SettleRequest returns the label pair a stamp of this kind should leave on the change when it
// is asked to apply `want`. It is `want` itself, except in one case: the requested model is an
// unversioned family alias (such as `opus`), the change already carries a complete
// stamp of this kind standing under accepted authority, and the requested alias is that standing
// slug's FAMILY word (see familyWord: `opus` in `claude-opus-5-5`). Then the standing, more
// specific slug is kept and only the tier comes from the request.
//
// WHY. The same launched model reaches the stamp writer under two spellings: the family alias
// and the full id. Each is a valid slug, so the reader saw two different stamps, and every run
// with the other spelling removed the standing label as stale and wrote its own. One spelling
// must win, and the full id is the one the alias cannot contradict: the alias says only "a model
// of this family", which the standing id already says more precisely. A request for the full id
// over a standing alias still replaces the alias, so the label settles on the full id whichever
// spelling runs last.
//
// It never widens trust: a stamp that is foreign, unattributable, incomplete or conflicting does
// not read Stamped under `authority`, so it is never kept and the ordinary re-stamp replaces it.
// Only the family word settles: a vendor word (`claude`), a suffix word (`sol` in `gpt-6-1-sol`)
// or a version word (`5`) names no family and is written as asked.
//
// It is NOT applied by the shared writer ApplyVerifiedStamp, which writes exactly what it is
// asked. Its one caller is the unattested stamp step: a run bound to an attestation record, and
// every record writer, stamps exactly the selection the record binds.
func (k StampKind) SettleRequest(tl StampTimeline, want []string, authority func(string) bool) []string {
	req, st := k.StampOf(want)
	if st != ModelStamped {
		return want
	}
	cur, cst := k.AttestedStampOf(tl, authority)
	if cst != ModelStamped || cur.Model == req.Model {
		return want
	}
	if fam, ok := familyWord(cur.Model); !ok || fam != req.Model {
		return want
	}
	out := make([]string, 0, len(want))
	for _, l := range want {
		if strings.HasPrefix(normLabel(l), k.ModelPrefix()) {
			out = append(out, k.ModelPrefix()+cur.Model)
			continue
		}
		out = append(out, l)
	}
	return out
}

// familyWord returns the family word of a versioned slug: the `-`/`.` separated word directly
// before its first digit-bearing word, when that is not the slug's first (vendor) word.
// `claude-opus-5-5` gives `opus`. A version-first slug — vendor word, then ONE version word,
// then the family word, as in `gemini-4-neon` — gives the word directly after the version
// (#7918). `gpt-6-1-sol`, `gemini-4` and `opus` give none: a multi-word version is followed by
// a suffix word, never a family, so `sol` stays unsettled. The word carries no digit by
// construction, so a version word (`5`) is never a family; a request is validated to
// [a-z0-9.-] before it reaches SettleRequest, so a match is letters only.
func familyWord(slug string) (string, bool) {
	words := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '.' })
	isVersion := func(w string) bool { return strings.ContainsAny(w, "0123456789") }
	for i, w := range words {
		if !isVersion(w) {
			continue
		}
		if i == 1 && i+1 < len(words) && !isVersion(words[i+1]) {
			return words[i+1], true
		}
		if i < 2 {
			return "", false
		}
		return words[i-1], true
	}
	return "", false
}

// DispatcherRole is the desk ROLE whose App identity is the dispatcher — the ONE declared
// source of that answer, for the reader AND the writer.
//
// WHY IT IS A CONSTANT AND NOT A STRING IN TWO PLACES. The reader (IsDispatcherLogin) and
// the WRITER (the dispatch verb's stamp step) have to name the same identity or the whole
// mechanism inverts: a stamp applied under one identity and verified against another reads
// as a forged self-report, which the floor refuses — so a correctly dispatched, genuinely
// strong-tier PR is refused while an UNSTAMPED one proceeds on the NOTICE path. That is
// exactly the failure this constant exists to make impossible: the writer projects the
// role it must authenticate as from here, the reader projects the login it accepts from
// here, and a change moves both at once.
const DispatcherRole = "desk"

// ReviewDispatcherRole is the SECOND dispatching role whose stamp the floor accepts: the
// reviewer App, which dispatches the review lane.
//
// WHY A SECOND ROLE AT ALL. The floor's real requirement is that the DISPATCHER and the
// APPLIER are the same identity — a stamp is attestation exactly because the actor that
// launched the session is the actor that wrote the label, and neither is the session itself.
// The review lane broke that equality from the other end: it dispatches its reviewers itself,
// not through the desk App, so it applied no stamp at all — and the floor, trusting only the
// desk App, could not have accepted one if it had. A correctly-run review therefore could
// NEVER carry a floor-trusted stamp, no matter what anyone did. Admitting the reviewer App as
// a dispatcher for its own lane restores the equality rather than relaxing it.
//
// THE COST, ACCEPTED EXPLICITLY. A second App identity now holds label-write on the
// dispatched-* labels, so the set of actors who can mint a trusted stamp grows from one to
// two. That was weighed against the two alternatives and preferred: exempting the review lane
// from the floor entirely leaves reviewer tier unattested (strictly worse — no attestation at
// all rather than one from a second bound App), and routing the review stamp back through the
// desk App keeps a single applier only by rebuilding the lane's dispatch path. What is NOT
// widened is anything else: a stamp from a WORKER App, a human, or any unbound identity still
// reads Indeterminate, and the strength semantics are untouched.
const ReviewDispatcherRole = "reviewer"

// DispatcherRoles returns every desk role whose App identity may apply a stamp the floor
// trusts, in a stable order. Reader, writer and refusal message all project from this ONE
// list, so a role added here reaches all three at once and none of them carries a second
// hand-maintained copy to drift.
func DispatcherRoles() []string {
	return []string{DispatcherRole, ReviewDispatcherRole}
}

// IsDispatcherLogin reports whether a GitHub login is a fleet DISPATCHER — one of the
// DispatcherRoles App identities, the only actors whose dispatched-* stamp counts as
// attestation. It is the roster-derived answer (RoleAppLogin per role): false for an unbound
// role, an unconfigured roster, or an empty login, so an unconfigured deployment vouches for
// nobody rather than defaulting to trust. Inject it as AttestedModelStampOf's predicate
// wherever the strong form is needed against the live roster.
func IsDispatcherLogin(login string) bool {
	want := strings.TrimSpace(login)
	if want == "" {
		return false
	}
	for _, role := range DispatcherRoles() {
		appLogin, ok := RoleAppLogin(role)
		if !ok {
			continue
		}
		if strings.EqualFold(want, appLogin) {
			return true
		}
	}
	return false
}

// IsStampAuthorityLogin is the predicate the model-floor's actor check actually injects:
// every identity IsDispatcherLogin vouches for, PLUS the logins of the roster-configured
// stamp-authority allowance (ASSAY_STAMP_TRUSTED_LOGINS — #336's human-ratified widening).
//
// WHY A SEPARATE PREDICATE. IsDispatcherLogin's answer — "is this login a bound dispatcher
// slug" — is unchanged and stays what the re-stamp WRITER derives its identity from. The
// allowance widens what the READER accepts as attestation, and only there: a trusted human
// login the operator explicitly listed. The two questions remain separately answerable so a
// consumer can tell "the dispatcher" from "an identity the floor was configured to accept".
//
// FAIL-CLOSED in both arms. The dispatcher arm is roster-derived as above; the allowance
// arm reads the PARSED roster (write-class tools: the config-home file, never the
// environment), so an unconfigured roster — or one with no ASSAY_STAMP_TRUSTED_LOGINS key —
// vouches for exactly the dispatcher slugs and nobody else. An empty login vouches for
// nothing.
func IsStampAuthorityLogin(login string) bool {
	if IsDispatcherLogin(login) {
		return true
	}
	want := strings.ToLower(strings.TrimSpace(login))
	if want == "" {
		return false
	}
	c := EffectiveConfig()
	if !c.Configured() {
		return false
	}
	_, ok := c.StampLogins[want]
	return ok
}

// StampAuthorityLoginsForMessage renders the WHOLE accepted stamp-authority set for a
// refusal message: the bound dispatcher identities (DispatcherLoginsForMessage) plus the
// configured ASSAY_STAMP_TRUSTED_LOGINS allowance — or, with no allowance configured, an
// explicit note that the key exists and is unset, so a refusal never implies a widening
// that is not in force and an operator who MEANT to arm one can see the knob's name.
func StampAuthorityLoginsForMessage() string {
	base := DispatcherLoginsForMessage()
	c := EffectiveConfig()
	if !c.Configured() || len(c.StampLogins) == 0 {
		return base + "; no " + EnvStampTrustedLogins + " allowance is configured, so no trusted " +
			"human login vouches either"
	}
	allowed := make([]string, 0, len(c.StampLogins))
	for l := range c.StampLogins {
		allowed = append(allowed, l)
	}
	sort.Strings(allowed)
	return base + "; or a trusted login of the " + EnvStampTrustedLogins + " allowance (" +
		strings.Join(allowed, ", ") + ")"
}

// DispatcherLoginsForMessage renders the accepted dispatcher identities for a refusal message
// — "<login> (roster role \"desk\")", joined — naming only the roles the roster actually
// binds, and saying so when it binds none. A refusal that names an identity the roster does
// not carry sends the operator to re-stamp under an App that does not exist here.
func DispatcherLoginsForMessage() string {
	var parts []string
	for _, role := range DispatcherRoles() {
		if login, ok := RoleAppLogin(role); ok {
			parts = append(parts, fmt.Sprintf("%s (roster role %q)", login, role))
		}
	}
	if len(parts) == 0 {
		return "no dispatcher identity at all — this roster binds neither of the dispatching roles (" +
			strings.Join(DispatcherRoles(), " | ") + "), so it vouches for nobody"
	}
	return strings.Join(parts, " or ")
}

// NonDispatcherStampAppliers names every identity holding the STANDING application of a
// dispatched-* label the predicate will not vouch for — sorted and de-duplicated, and EMPTY
// when every label the PR currently carries came from the dispatcher.
//
// STANDING, not historical. A login whose application was later removed and re-applied by
// the dispatcher is NOT listed: naming it would report a repaired PR as still foreign-
// stamped, which is the append-only trap this reader was corrected for.
//
// IT EXISTS FOR THE REFUSAL MESSAGE. "Applied by a non-dispatcher identity" is a verdict
// the operator cannot act on: the two remedies (re-stamp the PR under the dispatcher vs
// escalate the write to a strong-tier session) are different, and choosing between them
// needs the login that actually applied the stamp. Reconstructing it by hand from the
// timeline API is what the field report had to do.
//
// A nil predicate vouches for NOBODY, so every stamp applier is listed — the same
// fail-closed direction AttestedModelStampOf takes, so the message never claims a clean
// applier set it did not actually check.
func NonDispatcherStampAppliers(tl StampTimeline, isDispatcher func(applier string) bool) []string {
	appliers, _ := resolveStampAppliers(tl)
	seen := map[string]bool{}
	var out []string
	for _, who := range appliers {
		if isDispatcher != nil && isDispatcher(who) {
			continue
		}
		if who == "" {
			who = "(an actor the timeline does not name)"
		}
		if seen[who] {
			continue
		}
		seen[who] = true
		out = append(out, who)
	}
	sort.Strings(out)
	return out
}
