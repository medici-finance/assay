package deskkit

import (
	"regexp"
	"strings"
)

// shellSafe is the set of characters a word can carry unquoted in a printed command.
var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)

// ShellQuote renders s as one word of a POSIX shell command: bare when it is plain, else
// single-quoted. Every path or other value put into a command a desk verb PRINTS for an
// operator to paste goes through it.
func ShellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
