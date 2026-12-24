// Package change holds what several commands read from, or write on, a change: stamps, dispositions, the workpad,
// finding blocks and the on-behalf-of line.
package change

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// StampKind is the label family that says which model worked on a change.
type StampKind struct{ ModelPrefix, TierPrefix, Description string }

var (
	Dispatched = StampKind{"dispatched-model:", "dispatched-tier:", "Dispatcher attestation of the selected model and tier"}
	Authored   = StampKind{"authored-model:", "authored-tier:", "Coordinator attestation of the model and tier launched to author this change"}

	Tiers           = []string{"any", "strong"}
	DispatcherRoles = []string{"desk", "reviewer"}
)

type StampState int

const (
	StampUnknown StampState = iota
	Stamped
	StampIndeterminate
)

func (s StampState) String() string { return [...]string{"unknown", "stamped", "indeterminate"}[s] }

type Stamp struct{ Model, Tier string }

// Timeline is the labels a change carries now and how they came to be there.
type Timeline struct {
	Present []string
	Events  []forge.LabelEvent
}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Labels gives the two labels that record a model and a tier.
func (k StampKind) Labels(slug, tier string) ([]string, error) {
	model, bad, named := norm(slug), false, false
	for _, r := range model {
		alnum := r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		named, bad = named || alnum, bad || !alnum && r != '-' && r != '.'
	}
	want, tiers := norm(tier), strings.Join(Tiers, " | ")
	switch {
	case model == "":
		return nil, kit.Refused(k.ModelPrefix + " an empty slug is not a stamp — " +
			"omit the label entirely if the dispatched model is genuinely unrecorded, so the PR reads " +
			"UNKNOWN rather than carrying a blank model")
	case bad:
		return nil, kit.Refused(k.ModelPrefix + " slug " + kit.StripControl(slug) +
			" carries a character outside [a-z0-9.-] — a model slug is lowercase letters, digits, " +
			"dot and dash only, so a space, an uppercase run or a personal handle cannot reach a " +
			"published label")
	case !named:
		return nil, kit.Refused(k.ModelPrefix + " slug " + kit.StripControl(slug) +
			" has no alphanumeric character — a run of only separators is not a model slug")
	case want == "":
		return nil, kit.Refused(k.TierPrefix + " an empty tier is not a stamp — " +
			"the tier vocabulary is the brief-schema exec-tier set (" + tiers + "); omit the label if the tier is genuinely unrecorded")
	case !slices.Contains(Tiers, want):
		return nil, kit.Refused(k.TierPrefix + " " + kit.StripControl(tier) +
			" is not an exec-tier value. The vocabulary is the brief-schema exec-tier set: " + tiers +
			" — it is DERIVED from that one set, not a second " +
			"list, so a tier outside it groups the metric by a value nothing emits")
	}
	return []string{k.ModelPrefix + model, k.TierPrefix + want}, nil
}

// Read gives the one stamp a set of labels states.
func (k StampKind) Read(labels []string) (Stamp, StampState) {
	var s Stamp
	any, bad := false, false
	for _, l := range labels {
		for prefix, at := range map[string]*string{k.ModelPrefix: &s.Model, k.TierPrefix: &s.Tier} {
			v, ok := strings.CutPrefix(norm(l), prefix)
			if !ok {
				continue
			}
			v, any = strings.TrimSpace(v), true
			bad = bad || v == "" || at == &s.Tier && !slices.Contains(Tiers, v) || *at != "" && *at != v
			*at = v
		}
	}
	switch {
	case !any:
		return Stamp{}, StampUnknown
	case bad || s.Model == "" || s.Tier == "":
		return Stamp{}, StampIndeterminate
	}
	return s, Stamped
}

func (k StampKind) owns(label string) bool {
	return strings.HasPrefix(label, k.ModelPrefix) || strings.HasPrefix(label, k.TierPrefix)
}

func (k StampKind) present(tl Timeline) (out []string) {
	for _, l := range tl.Present {
		if k.owns(norm(l)) {
			out = append(out, norm(l))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// standing is, by label, the application still in force.
func (k StampKind) standing(tl Timeline) map[string]forge.LabelEvent {
	m := map[string]forge.LabelEvent{}
	for _, e := range tl.Events {
		if n := norm(e.Name); e.Removed {
			delete(m, n)
		} else if k.owns(n) {
			e.AppliedBy = strings.TrimSpace(e.AppliedBy)
			m[n] = e
		}
	}
	return m
}

// Unattributed lists the stamp labels no event accounts for.
func (k StampKind) Unattributed(tl Timeline) []string {
	standing := k.standing(tl)
	return slices.DeleteFunc(k.present(tl), func(l string) bool { _, ok := standing[l]; return ok })
}

// Attested reads the stamp only when an accepted authority applied each of its labels.
func (k StampKind) Attested(tl Timeline, authority func(string) bool) (Stamp, StampState) {
	standing := k.standing(tl)
	for _, l := range k.present(tl) {
		if e, ok := standing[l]; !ok || !authority(e.AppliedBy) {
			return Stamp{}, StampIndeterminate
		}
	}
	return k.Read(tl.Present)
}

// Removals lists the labels to take off so that applying want records the authority as their applier.
func (k StampKind) Removals(tl Timeline, want []string, authority func(string) bool) (out []string) {
	standing := k.standing(tl)
	for _, l := range k.present(tl) {
		wanted := slices.ContainsFunc(want, func(w string) bool { return norm(w) == l })
		if e, ok := standing[l]; !wanted || !ok || !authority(e.AppliedBy) {
			out = append(out, l)
		}
	}
	return out
}

const unnamedActor = "(an actor the timeline does not name)"

// ForeignAppliers names who applied the present labels without being an accepted authority.
func (k StampKind) ForeignAppliers(tl Timeline, authority func(string) bool) (out []string) {
	standing := k.standing(tl)
	for _, l := range k.present(tl) {
		if e, ok := standing[l]; ok && !authority(e.AppliedBy) {
			if e.AppliedBy == "" {
				e.AppliedBy = unnamedActor
			}
			out = append(out, e.AppliedBy)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func isDispatcher(login string) bool {
	return slices.ContainsFunc(DispatcherRoles, func(role string) bool {
		app, ok := kit.RoleAppLogin(role)
		return ok && login != "" && strings.EqualFold(login, app)
	})
}

// IsStampAuthority reports whether a stamp applied by login counts.
func IsStampAuthority(login string) bool {
	login = norm(login)
	c := kit.EffectiveConfig()
	_, allowed := c.StampLogins[login]
	return isDispatcher(login) || login != "" && c.Configured() && allowed
}

// RestampCutoff ends the period in which the driver's own stamps may be taken over.
const RestampCutoff = "2026-09-27T00:00:00Z"

// RestampVouches reports whether the driver applied a label before the cutoff, and who applied it.
func RestampVouches(tl Timeline, label string) (ok bool, who string) {
	e := Dispatched.standing(tl)[norm(label)]
	if e.AppliedBy == "" {
		return false, unnamedActor
	}
	c := kit.EffectiveConfig()
	at, err := time.Parse(time.RFC3339, e.CreatedAt)
	cutoff, _ := time.Parse(time.RFC3339, RestampCutoff)
	return c.Configured() && norm(e.AppliedBy) == c.Bless.Login && err == nil && at.Before(cutoff), e.AppliedBy
}

// ReadTimeline reads the labels of an issue or a change with their history.
func ReadTimeline(f forge.Forge, repo forge.Repo, number int, kind forge.Target) (tl Timeline, err error) {
	switch kind {
	case kit.TargetIssue:
		var issue *forge.Issue
		if issue, err = f.GetIssueTyped(repo, number, kind); err == nil && issue == nil {
			err = errors.New("missing issue")
		}
		if err == nil {
			tl.Present = issue.Labels
			tl.Events, err = f.ListIssueLabelEvents(repo, number)
		}
	case kit.TargetChange:
		var pr *forge.PullRequest
		if pr, err = f.GetPullRequest(repo, number); err == nil && pr == nil {
			err = errors.New("missing change")
		}
		if err == nil {
			tl.Present = pr.Labels
			tl.Events, err = f.ListLabelEvents(repo, number)
		}
	default:
		err = errors.New("unknown stamp target kind")
	}
	if err != nil {
		err = kit.Unverifiable("cannot read model stamp provenance", err)
	}
	return tl, err
}

// Apply puts the stamp's labels on under an accepted authority, and reads them back.
func (k StampKind) Apply(f forge.Forge, repo forge.Repo, number int, kind forge.Target, labels []string, authority func(string) bool) error {
	want, state := k.Read(labels)
	if state != Stamped {
		return kit.Refused("invalid requested model stamp")
	}
	tl, err := ReadTimeline(f, repo, number, kind)
	if err != nil {
		return err
	}
	if got, state := k.Attested(tl, authority); state == Stamped && got == want {
		return nil
	}
	if remove := k.Removals(tl, labels, authority); len(remove) > 0 {
		if _, err := f.ApplyLabels(repo, number, forge.LabelChange{Target: kind, Remove: remove}); err != nil {
			return kit.Unverifiable("cannot remove conflicting model stamp", err)
		}
	}
	var add []forge.LabelSpec
	for _, l := range labels {
		add = append(add, forge.LabelSpec{Name: l, Color: "ededed", Description: k.Description})
	}
	if _, err := f.ApplyLabels(repo, number, forge.LabelChange{Target: kind, Add: add}); err != nil {
		return kit.Unverifiable("cannot apply model stamp", err)
	}
	if tl, err = ReadTimeline(f, repo, number, kind); err != nil {
		return err
	}
	if got, state := k.Attested(tl, authority); state != Stamped || got != want {
		return kit.Unverifiable("model stamp readback does not prove the requested dispatcher attestation", nil)
	}
	return nil
}
