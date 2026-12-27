package deskkit

import "regexp"

// shellSafe is the set of characters a word can carry unquoted in a printed command.
var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)

// ShellQuote renders s as one word of a POSIX shell command: bare when it is plain, so the
// ordinary command reads as typed, else ShellSingleQuote's form. It is for a path or other
// value put into a command a desk verb PRINTS for an operator to paste.
func ShellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return ShellSingleQuote(s)
}
