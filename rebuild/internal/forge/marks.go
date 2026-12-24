package forge

import (
	"regexp"
	"strings"
)

// NormalizeActor gives a login without its app marks, and whether it had one.
func NormalizeActor(login string) (name string, app bool) {
	s := strings.ToLower(strings.TrimSpace(login))
	if rest, ok := strings.CutPrefix(s, "app/"); ok {
		return rest, true
	}
	return strings.CutSuffix(s, "[bot]")
}

// SameActor says whether two logins name one account.
func SameActor(a, b string) bool {
	an, aApp := NormalizeActor(a)
	bn, bApp := NormalizeActor(b)
	return an != "" && an == bn && aApp == bApp
}

var (
	fence            = regexp.MustCompile("^[ \t]*(```|~~~)")
	markSecurityPass = regexp.MustCompile(`(?i)^[ \t]*Security-Review:[ \t]*pass[ \t\r]*$`)
	markSecurityFail = regexp.MustCompile(`(?i)^[ \t]*Security-Review:[ \t]*fail[ \t\r]*$`)
	markApprove      = regexp.MustCompile(`(?i)^[ \t]*Verdict:[ \t]*approve[ \t\r]*$`)
	markChanges      = regexp.MustCompile(`(?i)^[ \t]*Verdict:[ \t]*request-changes[ \t\r]*$`)
	markAnyVerdict   = regexp.MustCompile(`(?i)^[ \t]*Verdict:[ \t]*(approve|request-changes)[ \t\r]*$`)
)

// MarkValues gives the first group of every line that matches, with emphasis
// taken off. A passing mark must skip fenced text; a failing one must not.
func MarkValues(body string, re *regexp.Regexp, skipFenced bool) (out []string) {
	fenced := false
	for ln := range strings.SplitSeq(body, "\n") {
		if fence.MatchString(ln) {
			fenced = !fenced
		} else if m := re.FindStringSubmatch(plainLine(ln)); m != nil && !(fenced && skipFenced) {
			out = append(out, strings.TrimSpace(m[len(m)-1]))
		}
	}
	return out
}

func HasMark(body string, re *regexp.Regexp, skipFenced bool) bool {
	return len(MarkValues(body, re, skipFenced)) > 0
}

// SoleMark is the one value every matching line gives, or empty.
func SoleMark(body string, re *regexp.Regexp, skipFenced bool) string {
	vals := MarkValues(body, re, skipFenced)
	for _, v := range vals {
		if v != vals[0] {
			return ""
		}
	}
	return strings.Join(vals[:min(1, len(vals))], "")
}

func SecurityPassed(body string) bool { return HasMark(body, markSecurityPass, true) }
func SecurityFailed(body string) bool { return HasMark(body, markSecurityFail, false) }
func HasVerdict(body string) bool     { return HasMark(body, markAnyVerdict, true) }

// NoteState is the review state a comment's own verdict lines give it.
func NoteState(body string) string {
	switch {
	case HasMark(body, markChanges, false), SecurityFailed(body):
		return "CHANGES_REQUESTED"
	case HasMark(body, markApprove, true):
		return "APPROVED"
	}
	return ""
}

var emphasis = regexp.MustCompile("[*_`]+")

// plainLine drops the runs of emphasis marks that open or close a word.
func plainLine(line string) string {
	s := strings.Trim(line, " \t\r")
	blank := func(c byte) bool { return c == ' ' || c == '\t' }
	alnum := func(c byte) bool { return c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' }
	var b strings.Builder
	done := 0
	for _, m := range emphasis.FindAllStringIndex(s, -1) {
		i, j := m[0], m[1]
		drop := false
		switch {
		case i == 0 && j == len(s):
		case i == 0:
			drop = !blank(s[j])
		case j == len(s):
			drop = !blank(s[i-1])
		default:
			drop = !(alnum(s[i-1]) && alnum(s[j]))
		}
		if drop {
			b.WriteString(s[done:i])
			done = j
		}
	}
	return b.String() + s[done:]
}
