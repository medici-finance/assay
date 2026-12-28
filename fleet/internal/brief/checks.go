package brief

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/runner"
)

// Cannot says why a worker cannot run this check, or could not tell what its result means; "" when it can. A worker is a pod with the
// repository and nothing else: no login, no service, no neighbour, and nobody to ask.
func Cannot(c api.Check) string {
	place, known := fact.ParseEnv(c.Env)
	switch {
	case c.Class == "human":
		return "a person answers it"
	case c.Class == "model":
		return "it is a question to somebody who reads the code"
	case c.Class != "ci" && c.Class != "host":
		return fmt.Sprintf("it is of class %q", c.Class)
	case c.Waits != "":
		return "it waits for a builder: " + first(c.Waits, 200)
	case c.Target != "":
		return "it is about " + c.Target
	case !known, place.Name != "", len(place.Inputs) > 0, place.Kind != "" && place.Kind != "tree" && place.Kind != "host":
		return "it is for " + c.Env
	case len(c.Repos) > 0 || c.In != "":
		return "it reads another repository: " + strings.Join(c.Repos, ", ")
	}
	if uses := needs.Uses(c); len(uses) > 0 {
		return "it needs " + things(uses)
	}
	if err := runner.Validate(c); err != nil {
		return err.Error()
	}
	if why := saysNothing(c); why != "" {
		return why
	}
	if briefdoc.ShellNoOp(c.Run) || briefdoc.ShellCommentOnly(c.Run) {
		return "its command does nothing"
	}
	n := needs.Of(c.Run, nil)
	switch {
	case len(n.Things) > 0:
		return "it needs " + things(n.Things)
	case n.Home:
		return "it reads a file of the operator's home directory"
	case len(n.Vars) > 0:
		return "nobody sets the variable " + strings.Join(n.Vars, ", ") + " for it"
	case strings.Contains(c.Run, "ASSAY_DELIVERY_"):
		return "it asks which commit delivered the brief, and the fleet tells a check nothing"
	}
	return ""
}

func things(l []string) string {
	var out []string
	for _, t := range l {
		if name, ok := needs.Name(t); ok {
			t = name
		}
		out = append(out, t)
	}
	return strings.Join(out, ", ")
}

// Runs are the checks that a worker runs. All others are the owner's: see Unread.
func Runs(checks []api.Check) []api.Check {
	return slices.DeleteFunc(slices.Clone(checks), func(c api.Check) bool { return Cannot(c) != "" })
}

// cannotStart says what about the checks keeps a job from starting at all. A check that is only not the worker's does not: the job is
// built, and the owner settles that check before the work lands. If no check is left to run, nothing would show that the work is any good.
func cannotStart(checks []api.Check) (why []string) {
	for _, c := range checks {
		if c.Waits != "" {
			why = append(why, "check "+c.ID+" "+strings.TrimPrefix(Cannot(c), "it "))
		}
	}
	switch {
	case len(checks) == 0:
		why = append(why, "it has no checks")
	case len(Runs(checks)) == 0:
		why = append(why, "none of its checks can be run by the fleet ("+checks[0].ID+": "+Cannot(checks[0])+")")
	}
	return why
}

// Unread is what the checks leave to a person: those that no worker runs, and the parts of the others that no matcher covers. "" when
// there is nothing. A job with any of these does not land, and its brief does not count as verified, before the owner has approved it.
func Unread(checks []api.Check) string {
	var own, look []string
	for _, c := range checks {
		if why := Cannot(c); why != "" {
			if c.Class == "human" || c.Class == "model" {
				why += ": " + first(strings.Join([]string{c.Target, c.Text}, " "), 200)
			}
			own = append(own, c.ID+" ("+strings.TrimSuffix(strings.TrimSpace(why), ":")+")")
		} else if len(c.Unmatched) > 0 {
			look = append(look, c.ID+" ("+first(strings.Join(c.Unmatched, "; "), 200)+")")
		}
	}
	var out []string
	if len(own) > 0 {
		out = append(out, "The fleet did not run these checks, so settle them yourself: "+list(own)+".")
	}
	if len(look) > 0 {
		out = append(out, "Look at these too, because the fleet judges only a part of what they ask: "+list(look)+".")
	}
	return strings.Join(out, " ")
}

// Idle says which checks tell the owner nothing about the work, because they passed without it too. Ids that are none of the job's checks
// are left out; "" when none is left.
func Idle(checks []api.Check, ids []string) string {
	var out []string
	for _, c := range Runs(checks) {
		if slices.Contains(ids, c.ID) {
			out = append(out, c.ID)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "When the checks last ran, these passed without the change too, so they say nothing about this work: " + list(out) + "."
}

// list keeps what is shown to the owner short enough to be read.
func list(l []string) string {
	if n := len(l); n > 6 {
		l = append(l[:6:6], fmt.Sprintf("and %d more", n-6))
	}
	return strings.Join(l, ", ")
}

func first(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}
