package main

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// A literal search and a regular-file presence check have a second,
// shell-independent implementation. No patterns, pipelines, substitutions,
// command aliases, implicit stdin or fallback to an executable in the subject.
var literalCheck = regexp.MustCompile("^(?:grep -q (?:'([A-Za-z0-9_ /-]+|\\^[A-Za-z0-9_ /-]+\\$)'|([A-Za-z0-9_]+))|test -f) ([a-zA-Z0-9_][a-zA-Z0-9_./-]*)$")

func literalSubject(command string) (path, needle string, ok bool) {
	m := literalCheck.FindStringSubmatch(command)
	if m == nil || !filepath.IsLocal(m[3]) || filepath.ToSlash(filepath.Clean(m[3])) != m[3] || strings.HasPrefix(m[1], "-") {
		return "", "", false
	}
	return m[3], m[1] + m[2], true
}

// Inspect the actual object. A missing path is a mismatch only for the
// presence claim, and only after a successful traversal of the whole tree.
func literalObservation(root, rev, command string) evaluation.BaseObservation {
	path, needle, ok := literalSubject(command)
	if !ok {
		return evaluation.BaseUnavailable
	}
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" {
		return evaluation.BaseUnavailable
	}
	entries, err := r.repo.TreeEntries(rev, true, false)
	if err != nil {
		return evaluation.BaseUnavailable
	}
	for _, e := range entries {
		if e.Path != path {
			continue
		}
		if e.Mode != "100644" && e.Mode != "100755" {
			return evaluation.BaseUnavailable
		}
		raw, large, err := r.repo.FileAtBounded(rev, path, 8<<20)
		if err != nil || large || strings.ContainsRune(raw, 0) {
			return evaluation.BaseUnavailable
		}
		matched := strings.Contains(raw, needle)
		if strings.HasPrefix(needle, "^") {
			matched = strings.Contains("\n"+raw+"\n", "\n"+needle[1:len(needle)-1]+"\n")
		}
		if matched {
			return evaluation.BaseMatch
		}
		return evaluation.BaseMismatch
	}
	if needle == "" {
		return evaluation.BaseMismatch
	}
	return evaluation.BaseUnavailable
}

// Only the legacy, small literal grammar has independent replay without an
// enrollment. Re-resolve both ids instead of trusting a claimed exit.
var replayLiteral = func(root string, row verifyRow, ff failFirst) bool {
	expected := parseExpect(row.Expect)
	if expected.exitCode != 0 || expected.exitUndecided() || expected.invalid || row.Shell != "" && row.Shell != rowShellSh {
		return false
	}
	base, why := witnessCommit(root, ff.Base)
	if why != "" || literalObservation(root, base, row.Command) != evaluation.BaseMismatch {
		return false
	}
	subject := ff.Delivering
	if subject == "" {
		subject = ff.Head
	}
	delivery, why := witnessCommit(root, subject)
	return why == "" && literalObservation(root, delivery, row.Command) == evaluation.BaseMatch
}
