package convert

import (
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/tree"
)

// deliveries are the names that briefs gave the delivery, and what the runner calls it.
var deliveries = map[string]string{
	"DELIVERY_SHA":  "ASSAY_DELIVERY_SHA",
	"DELIVERY_HEAD": "ASSAY_DELIVERY_SHA",
	"DELIVERY_BASE": "ASSAY_DELIVERY_BASE_SHA",
}

// itself finds a command that asks whether its own checkout is the delivery. That means a checkout
// made for the purpose, and under the runner's names it would ask something else.
var itself = regexp.MustCompile(`rev-parse HEAD\)" = "\$`)

// ranged finds the end of the range, without which the consumers report takes the checkout for it.
var ranged = regexp.MustCompile(`--delivery[ =]`)

const whyDelivery = "The runner itself says which commit delivered the work, under these names; until now somebody had to set them by hand."

// renames lets the open checks take the delivery from the runner. Such a check asks the same of
// other values, so it has to run again.
func renames(t *tree.Tree, rep *Report) {
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		for _, b := range s.Briefs {
			if s.Native || native(b) || b.State.Status == fact.Done || b.State.Status == fact.Withdrawn {
				continue
			}
			was := b.Checks
			b.Checks = slices.Clone(was)
			for i, c := range was {
				if run := delivered(c); run != c.Run {
					b.Checks[i].Run = run
					rep.Renamed = append(rep.Renamed, string(b.ID)+" "+c.ID)
					b.Events = amend(b, t, c, b.Checks[i])
				}
			}
			b.State = fact.Reduce(b.Checks, b.Events)
		}
	}
}

// delivered is the command of c with the runner's names, when nothing else keeps it from them.
func delivered(c fact.Check) string {
	if _, runs := c.Runs(); !runs || len(c.Repos) > 0 || upRe.MatchString(c.Run) {
		return c.Run // a delivery to another repository is not the one the runner knows
	}
	if itself.MatchString(c.Run) || strings.Contains(c.Run, "--consumers") && !ranged.MatchString(c.Run) {
		return c.Run
	}
	used, run := needs.Of(c.Run, nil).Vars, c.Run
	for old, name := range deliveries {
		if slices.Contains(used, old) {
			run = regexp.MustCompile(`\$(\{?)`+old+`\b`).ReplaceAllString(run, "$$${1}"+name)
		}
	}
	return run
}

// amend records the change; when a list changed the check before, that is one change with this.
func amend(b *tree.Brief, t *tree.Tree, was, now fact.Check) []fact.Event {
	out := slices.Clone(b.Events)
	if i := slices.IndexFunc(out, func(e fact.Event) bool {
		return e.Change != nil && e.Basis == fact.Imported && e.Change.Check == was.ID && e.Change.New == was.Hash()
	}); i >= 0 {
		c := *out[i].Change
		c.New, c.Why = now.Hash(), c.Why+" "+whyDelivery
		out[i].Change = &c
		return out
	}
	return append(out, changed(b, latest(t, b), Rewrite{Why: whyDelivery}, fact.CheckChange{Check: was.ID, Old: was.Hash(), New: now.Hash()}))
}
