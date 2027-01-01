package needs

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// MissedTest reports that a failure of c is an answer although go test found nothing for the filters
// in empty, or for some filter of the command when empty is nil. An empty go test ends with 0, so what
// failed is another part of the check. It counts when c asks for the line that a passing test of
// each such filter prints, or when nothing else in c can fail for want of a test. Words do not tell which
// of several commands failed, so with any doubt the answer is no.
func MissedTest(c fact.Check, empty []string) bool {
	cmds := commands(c.Run)
	if empty == nil {
		for _, cmd := range cmds {
			if name, args := called(cmd); path.Base(name) == "go" {
				for _, p := range patterns("go", args) {
					empty = append(empty, p.text)
				}
			}
		}
		if len(empty) == 0 {
			empty = []string{""}
		}
	}
	names := passes(cmds)
	plain := true // the exit is all that c looks at
	for _, x := range c.Expect {
		if x.Op == "contains" || x.Op == "regex" {
			names = append(names, passed(x.Value)...)
		}
		plain = plain && x.Kind == "exit"
	}
	return plain && apart(c.Run, cmds) || !slices.ContainsFunc(empty, func(filter string) bool {
		top, _, _ := strings.Cut(filter, "/")
		re, err := regexp.Compile(top)
		return filter != "^$" && !slices.ContainsFunc(names, func(name string) bool {
			name, _, _ = strings.Cut(name, "/")
			return name == "" || strings.Contains(name, "$") || err == nil && re.MatchString(name)
		})
	})
}

var passRe = regexp.MustCompile(`--- PASS(?:$|[^:]|: *([^\s(\\]*))`)

// passed is the test whose PASS line s looks for, "" for that of any test.
func passed(s string) (names []string) {
	if m := passRe.FindStringSubmatch(s); m != nil {
		names = []string{m[1]}
	}
	return names
}

// passes are the tests whose PASS line the script requires. A search that is turned around, or whose
// failure is dropped, requires nothing.
func passes(cmds [][]word) (names []string) {
	for i, cmd := range cmds {
		name, args := called(cmd)
		name = path.Base(name)
		for _, s := range inner(name, args) {
			names = append(names, passes(commands(s))...)
		}
		if !slices.Contains([]string{"grep", "egrep", "fgrep", "ggrep", "rg", "[["}, name) {
			continue
		}
		if i+1 < len(cmds) && len(cmds[i+1]) == 1 && slices.Contains([]string{"true", ":"}, cmds[i+1][0].text) {
			continue
		}
		turned := false
		for _, w := range cmd[:len(cmd)-len(args)] {
			turned = turned != slices.Contains([]string{"!", "if", "elif", "while", "until"}, w.text)
		}
		var found []string
		for _, a := range args {
			if p := passed(a.text); p != nil {
				found = append(found, p...)
			} else if a.text == "--invert-match" || a.text == "--files-without-match" || strings.HasPrefix(a.text, "-") && !strings.HasPrefix(a.text, "--") && strings.ContainsAny(a.text, "vL") {
				turned = true
			}
		}
		if !turned {
			names = append(names, found...)
		}
	}
	return names
}

// apart reports a script that beside go test only asks test(1) about things written out in full, which
// nothing else in the script names: whether a file is there, say.
func apart(script string, cmds [][]word) bool {
	asks := false
	for _, cmd := range cmds {
		name, args := called(cmd)
		switch name {
		case "go":
			if _, rest := inside(name, args); len(rest) == 0 || rest[0].text != "test" {
				return false
			}
		case "", "true", ":", "cd", "echo":
		case "test", "[":
			asks = true
			for _, a := range args {
				if a.made || a.file || strings.Contains(a.text, "$") || len(a.text) > 2 && strings.Count(script, a.text) > 1 {
					return false
				}
			}
		default:
			return false
		}
	}
	return asks
}
