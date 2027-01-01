package answer

import (
	"fmt"
	"regexp"
	"strings"
)

// rulingsubject.go — an issue that gates a brief takes a ruling only from a comment carrying the
// issue's own `Ruling-Subject:` line. The decision comment therefore copies the reply pair the
// issue prints, or is not posted at all. The line is never derived here: this service does not
// read briefs. The rule for a usable pair is the one the desk tools' inbox applies; this module
// builds against their published release, so it is restated rather than imported.

var (
	gateMarkerRe   = regexp.MustCompile(`<!--\s*decision-gate:\s*(\S+?)\s*-->`)
	gateCommentRe  = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)`)
	gateSubjectRe  = regexp.MustCompile(`^Ruling-Subject: ([A-Za-z0-9._:/-]+)@[0-9]+ card=(?:none|sha256:[0-9a-f]{64})$`)
	gateBoardRe    = regexp.MustCompile(`^([A-Za-z0-9._-]+/[A-Za-z0-9._-]+): <option>$`)
	gateBriefNumRe = regexp.MustCompile(`/b-([^/]+)$`)
	notLetterRe    = regexp.MustCompile(`[^A-Za-z]+`)
)

// rulingReply is the two lines the decision comment must carry on an issue with this body: the
// board id with the chosen option, and the issue's subject line. It is "" for an issue that
// gates no brief (a DR- marker names a decision record). It refuses with ErrNoRulingSubject
// when the issue prints no usable pair or the answer could not be read as one ruling.
func rulingReply(issueBody string, req AnswerRequest) (string, error) {
	brief := ""
	for _, m := range gateMarkerRe.FindAllStringSubmatch(issueBody, -1) {
		if !strings.HasPrefix(m[1], "DR-") {
			brief = m[1]
			break
		}
	}
	if brief == "" {
		return "", nil
	}
	lines := strings.Split(gateCommentRe.ReplaceAllStringFunc(strings.ReplaceAll(issueBody, "\r", ""),
		func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) }), "\n")
	found := subjectLines(lines)
	if len(found) != 1 || found[0] < 2 || found[0]+1 >= len(lines) {
		return "", noSubject(brief)
	}
	at := found[0]
	subject, board := gateSubjectRe.FindStringSubmatch(lines[at]), gateBoardRe.FindStringSubmatch(lines[at-1])
	path := func(ref string) string {
		return gateBriefNumRe.ReplaceAllString(strings.ReplaceAll(ref, ":", "/"), "/$1")
	}
	if lines[at-2] != "```text" || lines[at+1] != "```" || subject == nil || board == nil ||
		path(subject[1]) != path(brief) || !strings.HasSuffix("/"+path(brief), "/"+board[1]) {
		return "", noSubject(brief)
	}
	if req.Option == "" || strings.ContainsAny(string(req.Option), "\r\n") {
		return "", fmt.Errorf("%w: this issue is ruled by choosing one of its options. If this page lists none to choose, "+
			"comment on the GitHub issue itself, from your own account, with both lines of its \"How to reply\" block, "+
			"replacing <option> with your choice", ErrNoRulingSubject)
	}
	if len(subjectLines(strings.Split(strings.ReplaceAll(req.Text, "\r", "\n"), "\n"))) > 0 {
		return "", fmt.Errorf("%w: the text carries a Ruling-Subject: line of its own; leave it out, the issue's line is added for you", ErrNoRulingSubject)
	}
	return board[1] + ": " + string(req.Option) + "\n" + lines[at], nil
}

// subjectLines indexes the lines that are, or could be taken for, a subject line.
func subjectLines(lines []string) (at []int) {
	for i, l := range lines {
		if strings.HasPrefix(strings.ToLower(notLetterRe.ReplaceAllString(l, "")), "rulingsubject") {
			at = append(at, i)
		}
	}
	return at
}

func noSubject(brief string) error {
	return fmt.Errorf("%w: this issue prints no usable Ruling-Subject: line. Ask the desk for the two-line reply for brief %q; "+
		"the desk prints it with: deskdecision ensure <brief-file> --at spec --dry-run. "+
		"Then comment on the GitHub issue itself with both lines, from your own account", ErrNoRulingSubject, brief)
}
