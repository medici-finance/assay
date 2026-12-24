package main

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	shared = "shared"
	nobody = "no role"

	whyDecision = "escalation: topology.yaml labels.decision_owed, read via the topology loader (any role may " +
		"need to escalate; only deskclose's human-only-CLOSE gate on the decision class is absolute, " +
		"the label itself is not role-exclusive)"
	whyDisposition = "deskdisposition set records a WORKER's finding (DispositionVerdict.Label)"
)

type word struct{ label, owner, why string }

// vocabulary is closed: every label this command may touch, and the role that owns it.
var vocabulary = []word{
	{"needs-decision", shared, whyDecision},
	{"needs-human", shared, whyDecision},
	{"question", shared, whyDecision},
	{"help wanted", shared, "escalation: needs hands (deskfile --label filing convention; declared in no topology category, " +
		"so this is desklabel's own row)"},
	{"superseded?", "worker", "deskclose superseded: the WORKER proposes (labelProposed); the reviewer only confirms or disputes"},
	{"disposition:superseded", "worker", whyDisposition},
	{"disposition:resolved-elsewhere", "worker", whyDisposition},
	{"disposition:needs-rebase", "worker", whyDisposition},
	{"authorization-needed", "reviewer", "deskflip's labelBeforeFlip; deskdispatch applies it under the REVIEWER role's own credential"},
	{"approval-needed", "reviewer", "deskflip's labelAfterFlip — the reviewer-run ready flip's post-state"},
	{"human-decided", nobody, "records that a HUMAN ruled (deskclose's decisionLabels); a role self-applying it is a forgery"},
}

func ownedBy(owner string) string {
	var out []string
	for _, w := range vocabulary {
		if w.owner == owner {
			out = append(out, w.label)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// authorize gives the label's own spelling when the role may touch it.
func authorize(label, role string) (string, error) {
	if role = strings.TrimSpace(role); role == "" {
		return "", kit.Refused("refused: no session role resolved — the label vocabulary is keyed on the " +
			"session's App role and there is no flag that asserts one")
	}
	i := slices.IndexFunc(vocabulary, func(w word) bool { return strings.EqualFold(w.label, label) })
	if i < 0 {
		return "", kit.Refusedf("refused: label %q has no desklabel vocabulary entry — it belongs to no role this verb serves "+
			"(session role: %s). The vocabulary is closed: shared %s; worker-owned %s; reviewer-owned %s. "+
			"A label some other verb provisions at its own call site is that verb's, not this one's.",
			kit.StripControl(label), kit.StripControl(role), ownedBy(shared), ownedBy("worker"), ownedBy("reviewer"))
	}
	w := vocabulary[i]
	if w.owner == shared || w.owner == role {
		return w.label, nil
	}
	owner := "the " + w.owner + " role"
	if w.owner == nobody {
		owner = "no role at all (refused for every role)"
	}
	return "", kit.Refusedf("refused: label %q is owned by %s, and this session's App role is %s — a role writes only the "+
		"markers it owns (%s). The role is read from the session (DESK_LOOP), never from a flag.",
		w.label, owner, kit.StripControl(role), w.why)
}
