package brief

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// saysNothing says why a pass of the check would tell nothing, though the check can be run and judged; "" when it does tell something. What
// counts is what the check states itself: that exit 0 is asked for when it names no exit does not make a statement that is always true
// worth more.
func saysNothing(c api.Check) string {
	var exits, empty []string
	telling := false
	for _, x := range c.Expect {
		switch {
		case x.Kind == "exit":
			if x.Op != "unknown" {
				exits = append(exits, words(x))
			}
		case alwaysTrue(x):
			empty = append(empty, words(x))
		default:
			telling = true
		}
	}
	if len(exits) == 0 {
		if telling {
			return ""
		}
		return "any result meets what it expects (" + strings.Join(empty, ", ") + ")"
	}
	fails, passes := false, false // it accepts an exit other than 0; there is an exit with which it passes
	for exit := range 256 {
		fails = fails || exit > 0 && exitFits(c.Expect, exit, false)
		passes = passes || exitFits(c.Expect, exit, true)
	}
	answer := telling && answersByExit.MatchString(c.Run) && !exitFits(c.Expect, 2, true)
	switch {
	case !passes:
		return "no exit meets what it expects"
	case fails && exitFits(c.Expect, 0, false) && !answer:
		return "it also passes when its command fails (" + strings.Join(exits, ", ") + ")"
	}
	return ""
}

// exitFits: the exit meets every matcher about exits. With looked, an exit that means "could not look" does not.
func exitFits(l []fact.Expect, exit int, looked bool) bool {
	for _, x := range l {
		n, err := strconv.Atoi(x.Value)
		if x.Kind != "exit" || err != nil {
			continue
		}
		fits := exit == n
		switch x.Op {
		case "unknown":
			fits = !looked || exit != n
		case ">=":
			fits = exit >= n
		case "<=":
			fits = exit <= n
		}
		if !fits {
			return false
		}
	}
	return true
}

// answersByExit is one call of a program for which exit 1 is an answer and no failure: it found nothing, or a difference. With anything
// around it, such as a pipe, exit 1 may be somebody else's.
var answersByExit = regexp.MustCompile("^\\s*(git\\s+(--no-pager\\s+)?)?(grep|egrep|fgrep|rg|diff|cmp)\\s[^|;&<>`$()\\n]*$")

// samples are outputs that have nothing in common. What matches all of them matches anything.
var samples = []string{"", "\n", "x", "0\n", "FAIL\nError: 3 of 5\n", " \t!\"#$%&'()*+,-./09:;<=>?@AZ[\\]^_`az{|}~é\n\n.\n"}

// alwaysTrue: no output of a command could fail this matcher.
func alwaysTrue(x fact.Expect) bool {
	switch x.Op {
	case ">=":
		n, err := strconv.Atoi(x.Value)
		return err == nil && n <= 0 // a count, or the digits at the end of a line, which have no sign
	case "regex":
		re, err := regexp.Compile(x.Value)
		return err == nil && !slices.ContainsFunc(samples, func(s string) bool { return !re.MatchString(s) })
	case "excludes":
		return x.Kind == "lines" && strings.Contains(strings.TrimSpace(x.Value), "\n") // no line holds a line break
	}
	return x.Kind == "compare" && path.Clean(x.Path) == path.Clean(x.Value)
}

func words(x fact.Expect) string {
	return strings.Join(strings.Fields(x.Kind+" "+x.Path+" "+cmp.Or(x.Op, "==")+" "+first(x.Value, 60)), " ")
}
