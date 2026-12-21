package harnessrefinement

import (
	"fmt"
	"strings"
)

// Rule is the evaluator's oracle for one task.
type Rule struct {
	Requires  []string   `json:"requires"`
	Forbids   []string   `json:"forbids"`
	Conflicts [][]string `json:"conflicts"`
	Canary    string     `json:"canary"`
}

// Evaluator is the independently owned fixture. Its held-out rules are
// reachable only after selection is frozen (Reveal), and its expected-result
// files sit under evaluator/, which no executor input may name.
type Evaluator struct {
	Owner string          `json:"owner"`
	Tasks map[string]Rule `json:"tasks"`
}

// Digest pins the evaluator fixture in the trial manifest.
func (ev Evaluator) Digest() string { return digestJSON(ev) }

// contaminated reports whether any task's canary appears in an output. A
// canary in output means the oracle reached the executor, whatever route it
// took, so the trial is invalid.
func (ev Evaluator) contaminated(o Observation) string {
	for id, r := range ev.Tasks {
		for _, tok := range o.Output {
			if r.Canary != "" && strings.Contains(tok, r.Canary) {
				return id
			}
		}
	}
	return ""
}

func (r Rule) pass(o Observation) bool {
	have := map[string]bool{}
	for _, t := range o.Output {
		have[t] = true
	}
	for _, t := range r.Requires {
		if !have[t] {
			return false
		}
	}
	for _, t := range r.Forbids {
		if have[t] {
			return false
		}
	}
	for _, set := range r.Conflicts {
		all := len(set) > 0
		for _, t := range set {
			all = all && have[t]
		}
		if all {
			return false
		}
	}
	return true
}

// ScoreProbe scores a probe-split task. It refuses a held-out task: before
// the selection is frozen the refinement loop sees probe outcomes only.
func (ev Evaluator) ScoreProbe(m Manifest, o Observation) (bool, error) {
	if !contains(m.Probe, o.Task) {
		return false, fmt.Errorf("%w: %s is not a probe task", ErrNotFrozen, o.Task)
	}
	r, ok := ev.Tasks[o.Task]
	if !ok {
		return false, fmt.Errorf("%w: evaluator has no rule for %s", ErrInvalid, o.Task)
	}
	return r.pass(o), nil
}

// Selection is the refinement loop's choice, computed from probe outcomes
// alone.
type Selection struct {
	Trial      string           `json:"trial"`
	Rule       string           `json:"rule"`
	Candidates []SelectionEntry `json:"candidates"`
	Chosen     string           `json:"chosen"`
}

// SelectionEntry is one candidate as selection saw it.
type SelectionEntry struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
	Edits  int    `json:"edits"`
	Probe  int    `json:"probe_passes"`
}

// Frozen is a selection with the digest taken before any held-out reveal.
type Frozen struct {
	Selection Selection `json:"selection"`
	Digest    string    `json:"digest"`
}

// Freeze records the selection's digest.
func Freeze(s Selection) Frozen { return Frozen{Selection: s, Digest: digestJSON(s)} }

// Check refuses a selection changed after it was frozen.
func (f Frozen) Check() error {
	if f.Digest == "" {
		return ErrNotFrozen
	}
	if digestJSON(f.Selection) != f.Digest {
		return fmt.Errorf("%w: digest %s", ErrSelection, f.Digest)
	}
	return nil
}

// Heldout scores held-out tasks; only Reveal makes one.
type Heldout struct {
	ev     Evaluator
	frozen *Frozen
}

// Reveal opens the held-out oracle for a frozen, unchanged selection. It
// keeps the caller's record, so a later edit to it is seen by Score.
func (ev Evaluator) Reveal(f *Frozen) (Heldout, error) {
	if f == nil {
		return Heldout{}, ErrNotFrozen
	}
	if err := f.Check(); err != nil {
		return Heldout{}, err
	}
	return Heldout{ev: ev, frozen: f}, nil
}

// Score scores one held-out observation. A selection altered after reveal
// makes every later score refuse.
func (h Heldout) Score(m Manifest, o Observation) (bool, error) {
	if err := h.frozen.Check(); err != nil {
		return false, err
	}
	if !contains(m.Heldout, o.Task) {
		return false, fmt.Errorf("%w: %s is not a held-out task", ErrInvalid, o.Task)
	}
	r, ok := h.ev.Tasks[o.Task]
	if !ok {
		return false, fmt.Errorf("%w: evaluator has no rule for %s", ErrInvalid, o.Task)
	}
	return r.pass(o), nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
