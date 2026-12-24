package needs

import (
	"regexp"
	"slices"
	"strings"
)

// last splits a script before its last command: what stands before, the separator, the command.
func last(script string) (before, sep, cmd string) {
	p := scanner{s: script}
	for p.i < len(p.s) {
		p.list(0)
	}
	cmd = strings.TrimSpace(script)
	for i, at := range slices.Backward(p.cut) {
		if cmd = strings.TrimSpace(script[at+1:]); cmd == "" {
			continue
		}
		for i > 0 && strings.Trim(script[p.cut[i-1]:at], ";|& \t\r\n") == "" {
			i--
			at = p.cut[i]
		}
		before = strings.TrimSpace(script[:at])
		return before, strings.Join(strings.Fields(script[at:strings.LastIndex(script, cmd)]), ""), cmd
	}
	return "", "", cmd
}

var showRe = regexp.MustCompile(`^echo +(?:"([^"$\\` + "`" + `]*)\$\?"|([^\s"'$\\;&|()<>` + "`" + `]*)\$\?)$`)

// Shown takes off a last echo that only prints the exit code of the command before it, after
// label. With it the script exits 0 whatever happened.
func Shown(script string) (bare, label string, ok bool) {
	before, sep, cmd := last(script)
	m := showRe.FindStringSubmatch(cmd)
	if m == nil || before == "" || sep != ";" && sep != "" {
		return script, "", false
	}
	return before, m[1] + m[2], true
}

// Single reports a script of one command, or of one pipe.
func Single(script string) bool {
	before, sep, cmd := last(script)
	for sep == "|" || sep == "||" && cmd == "true" {
		before, sep, cmd = last(before)
	}
	return before == ""
}

var idleRe = regexp.MustCompile(`^(?:echo|printf|true|:|exit 0|rm -(?:f|rf|fr|r -f|f -r))(?:\s|$)`)

// Hides reports a script whose last command succeeds whatever the ones before it did, and in
// which nothing else ends it early. Its exit code says nothing.
func Hides(script string) bool {
	before, sep, cmd := last(script)
	if !idleRe.MatchString(cmd) || before != "" && sep != ";" && sep != "" && sep != "||" {
		return false
	}
	return !slices.ContainsFunc(commands(script), func(c []word) bool {
		c = slices.DeleteFunc(slices.Clone(c), func(w word) bool { return slices.Contains(opening, w.text) })
		if len(c) < 2 {
			return false
		}
		return c[0].text == "exit" && c[1].text != "0" ||
			c[0].text == "set" && strings.HasPrefix(c[1].text, "-") && strings.Contains(c[1].text, "e")
	})
}

// opening are the words of the shell that may stand before a command.
var opening = []string{"then", "do", "else", "{", "!", "if", "while", "until"}
