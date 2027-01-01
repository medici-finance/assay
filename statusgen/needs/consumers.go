package needs

import (
	"path"
	"slices"
	"strings"
)

// ConsumerCheck identifies a consumer report in a check, including a shell wrapper
// that turns any non-zero status into 1. Without a typed comparison, the record
// cannot say whether the report found a defect or could not read the delivery.
// A check may build the tool under any name, so the arguments tell, not the name.
// A mention in a message, comment or search is not a call.
func ConsumerCheck(script string) bool {
	const flag = "consumers"
	asks := func(s string) bool {
		name, _, _ := strings.Cut(s, "=")
		return name == "--"+flag || name == "-"+flag
	}
	for _, cmd := range commands(script) {
		name, args := called(cmd)
		base := path.Base(name)
		if slices.ContainsFunc(inner(base, args), ConsumerCheck) {
			return true
		}
		for _, w := range cmd[:len(cmd)-len(args)] { // kept in a variable for a call
			if _, value, _ := strings.Cut(w.text, "="); assignment(w.text) && slices.ContainsFunc(strings.Fields(value), asks) {
				return true
			}
		}
		if slices.Contains(mentions, base) {
			continue
		}
		tool := strings.HasPrefix(base, "statusgen") || strings.ContainsAny(name, "/$")
		if base == "go" {
			if _, args = inside(name, args); len(args) == 0 || args[0].text != "run" {
				continue // the arguments of a test are the test's own
			}
			at := slices.IndexFunc(args[1:], func(w word) bool { return !strings.HasPrefix(w.text, "-") })
			tool, args = at >= 0, args[at+2:]
		}
		own := true // no word before this one is the command: each is an option or the value of one
		for i, a := range args {
			if asks(a.text) || tool && own && a.text == flag {
				return true
			}
			own = own && (strings.HasPrefix(a.text, "-") || i > 0 && strings.HasPrefix(args[i-1].text, "-") && !strings.Contains(args[i-1].text, "="))
		}
	}
	return false
}

// mentions are the programs that only print, compare or search for their arguments.
var mentions = strings.Fields("echo printf grep egrep fgrep ggrep rg git sed awk test [ [[ trap")
