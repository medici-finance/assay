package worker

// The Expect grammar of a Verify row. Behaviour is copied from statusgen/verifyrun.go and
// statusgen/expectcontains.go (a separate module), so a row means the same here as it did there:
//
//	(nothing)                          exit 0, and not "no tests to run" from go test alone
//	exit N                             that exit status, read only outside backticks
//	output is `X`                      some output line, trimmed, equals X
//	>= N, ≥ N, at least N              the last number on the last non-empty output line is at least N
//	output contains `X` [and `Y`]      every literal is present; a `--- PASS: Name` literal must be go test's own line
//	output does not contain `X`        the literal is absent
//
// All constraints in one cell must hold. A clause that names output but whose literal cannot be read is
// never decided on the exit status: it is unreadable, which is not a pass.

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const unreadable = "unreadable expectation"

type expectSpec struct {
	exitCode   int
	wantLine   string
	minCount   int
	minSet     bool
	claims     []outputClaim
	unreadable bool
}

var (
	expectOutputIsRe = regexp.MustCompile("(?i)output\\s+is\\s+`([^`]*)`")
	expectExitRe     = regexp.MustCompile(`(?i)\bexit(?:\s+code)?\s*=?\s*(\d+)`)
	expectMinRe      = regexp.MustCompile("(?i)(?:≥|>=|at least)\\s*`?(\\d+)`?")
	trailingIntRe    = regexp.MustCompile(`(\d+)\D*$`)
	expectCodeSpanRe = regexp.MustCompile("`[^`]*`")
)

func parseExpect(expect string) expectSpec {
	var spec expectSpec
	rest := expect
	if m := expectOutputIsRe.FindStringSubmatch(expect); m != nil {
		spec.wantLine = strings.TrimSpace(m[1])
		spec.unreadable = spec.wantLine == ""
		rest = expectOutputIsRe.ReplaceAllString(expect, " ")
	}
	// A backticked `exit=1` is text the row prints, not the row's own exit status.
	if m := expectExitRe.FindStringSubmatch(expectCodeSpanRe.ReplaceAllString(rest, " ")); m != nil {
		n, err := strconv.Atoi(m[1])
		spec.exitCode, spec.unreadable = n, spec.unreadable || err != nil
	}
	if m := expectMinRe.FindStringSubmatch(rest); m != nil {
		n, err := strconv.Atoi(m[1])
		spec.minCount, spec.minSet, spec.unreadable = n, true, spec.unreadable || err != nil
	}
	claims, bad := parseOutputClaims(expect)
	spec.claims, spec.unreadable = claims, spec.unreadable || bad
	return spec
}

// judge returns "" for a pass, otherwise why the row did not pass. complete is false when output is only
// the tail of what the command printed.
func (e expectSpec) judge(exit int, output []byte, complete bool) string {
	if exit != e.exitCode {
		return fmt.Sprintf("exit %d, expected %d", exit, e.exitCode)
	}
	if !complete && (e.wantLine != "" || len(e.claims) > 0) {
		return "output is too large to judge"
	}
	if e.wantLine != "" && !outputHasLine(output, e.wantLine) {
		return fmt.Sprintf("no output line equals %q", e.wantLine)
	}
	if e.minSet {
		n, ok := lastInt(output)
		if !ok {
			return fmt.Sprintf("a count of at least %d is expected but the output has no number", e.minCount)
		}
		if n < e.minCount {
			return fmt.Sprintf("count %d is below the expected minimum %d", n, e.minCount)
		}
	}
	for _, c := range e.claims {
		if c.absent && bytes.Contains(output, []byte(c.literal)) {
			return fmt.Sprintf("output contains %q, which is forbidden", c.literal)
		}
		if !c.absent && !outputHasClaim(output, c.literal) {
			return fmt.Sprintf("output does not contain %q", c.literal)
		}
	}
	if e.unreadable {
		return unreadable
	}
	if e.exitCode == 0 && noTestRan(output) && !slices.ContainsFunc(e.claims, func(c outputClaim) bool { return strings.Contains(c.literal, "no tests to run") }) {
		return "no test ran: the name in the command matches none"
	}
	return ""
}

var testedRe = regexp.MustCompile(`(?m)^(?:ok\s+\S+\s+(?:\(cached\)|[\d.]+s)(?:\s+coverage:.*)?\s*$|\s*--- PASS: )`)

// noTestRan: go test exits 0 when a -run pattern matches nothing. That measures nothing, unless another package or command in the same
// row did run a test. This is stricter than the old tool, which only warns about such a row beforehand.
func noTestRan(output []byte) bool {
	return bytes.Contains(output, []byte("no tests to run")) && !testedRe.Match(output)
}

// commandRefused says why a command measures nothing and must not run, or "".
func commandRefused(cmd string) string {
	c := strings.TrimSpace(cmd)
	f := strings.Fields(c)
	switch {
	case c == "":
		return "the command is blank"
	case strings.HasPrefix(c, "#"):
		return "the command is a shell comment"
	case strings.HasPrefix(c, "::"), strings.EqualFold(strings.TrimPrefix(f[0], "@"), "rem"),
		f[0] == ":" && !strings.ContainsAny(c, ";&|\n"):
		return "the command is a no-op"
	}
	return ""
}

func outputHasLine(output []byte, want string) bool {
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

func lastInt(output []byte) (int, bool) {
	lines := strings.Split(string(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		m := trailingIntRe.FindStringSubmatch(line)
		if m == nil {
			return 0, false
		}
		n, err := strconv.Atoi(m[1])
		return n, err == nil
	}
	return 0, false
}

// outputClaim is one literal an Expect clause requires present or absent.
type outputClaim struct {
	literal string
	absent  bool
}

// expectContainsRe finds the start of an output-containment clause. The
// negation group is captured so the clause's polarity is read from it.
var expectContainsRe = regexp.MustCompile(`(?i)\b(?:output|stdout|stderr)\s+(?:line\s+)?(?:(?:must|should|will)\s+)?(?:(does\s+not|doesn't|do\s+not|not|never)\s+)?contains?\b`)

// goTestResultRe is a go test result line literal: `--- PASS: TestName`.
var goTestResultRe = regexp.MustCompile(`^--- (?:PASS|FAIL|SKIP): (\S+)$`)

// parseOutputClaims reads every output-containment clause of an Expect cell.
// unreadable is true when any clause names output but yields no literal.
func parseOutputClaims(expect string) (claims []outputClaim, unreadable bool) {
	for _, loc := range expectContainsRe.FindAllStringSubmatchIndex(expect, -1) {
		if foreignOrNegatedSubject(expect[:loc[0]]) {
			unreadable = true
			continue
		}
		absent := loc[2] >= 0
		lits, ok := readClaimLiterals(expect[loc[1]:])
		if !ok {
			unreadable = true
			continue
		}
		for _, l := range lits {
			claims = append(claims, outputClaim{literal: l, absent: absent})
		}
	}
	return claims, unreadable
}

// readClaimLiterals reads the literal list that follows "contains". It returns
// false when the first item is not a literal, or when the list is joined by
// `or`.
func readClaimLiterals(s string) ([]string, bool) {
	s = strings.TrimLeft(s, " \t")
	// Filler before the list: "both", "the literal line", "BOTH literal lines".
	for _, w := range []string{"both", "the", "literal", "lines", "line"} {
		if rest, ok := cutWord(s, w); ok {
			s = rest
		}
	}
	var lits []string
	for {
		lit, rest, ok := readClaimItem(s)
		if !ok {
			// The first item must be a literal. A later one that is not is
			// ordinary prose after the list ("`ok`, exit 0"), so the list
			// ends at the last literal read.
			return lits, len(lits) > 0
		}
		lits = append(lits, lit)
		rest = strings.TrimLeft(rest, " \t")
		if _, ok := cutWord(rest, "or"); ok || strings.HasPrefix(rest, "/") {
			return nil, false
		}
		next, sep := cutSeparator(rest)
		if !sep {
			return lits, true
		}
		s = next
	}
}

// cutSeparator consumes a list separator: `,`, `and`, or `, and`.
func cutSeparator(s string) (string, bool) {
	sep := false
	if strings.HasPrefix(s, ",") {
		s, sep = strings.TrimLeft(s[1:], " \t"), true
	}
	if r, ok := cutWord(s, "and"); ok {
		s, sep = r, true
	}
	return s, sep
}

// cutWord consumes word (case-insensitive) when s starts with it followed by
// a space.
func cutWord(s, word string) (string, bool) {
	if len(s) > len(word) && strings.EqualFold(s[:len(word)], word) && (s[len(word)] == ' ' || s[len(word)] == '\t') {
		return strings.TrimLeft(s[len(word)+1:], " \t"), true
	}
	return s, false
}

// readClaimItem reads one literal off the front of s.
func readClaimItem(s string) (lit, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	switch {
	case strings.HasPrefix(s, "`"):
		n := len(s) - len(strings.TrimLeft(s, "`"))
		fence := s[:n]
		end := strings.Index(s[n:], fence)
		if end < 0 {
			return "", s, false
		}
		body := s[n : n+end]
		if n > 1 && len(body) >= 2 && body[0] == ' ' && body[len(body)-1] == ' ' {
			body = body[1 : len(body)-1]
		}
		if strings.TrimSpace(body) == "" {
			return "", s, false
		}
		return body, s[n+end+n:], true
	case strings.HasPrefix(s, `"`), strings.HasPrefix(s, "“"):
		open, closer := `"`, `"`
		if strings.HasPrefix(s, "“") {
			open, closer = "“", "”"
		}
		end := strings.Index(s[len(open):], closer)
		if end < 0 || strings.TrimSpace(s[len(open):len(open)+end]) == "" {
			return "", s, false
		}
		return s[len(open) : len(open)+end], s[len(open)+end+len(closer):], true
	}
	// One bare token. It is a literal only when it ends the clause or the
	// list: prose ("the named PASS line") is not.
	i := strings.IndexAny(s, " \t")
	tok, after := s, ""
	if i >= 0 {
		tok, after = s[:i], s[i:]
	}
	if strings.ContainsAny(tok, "`\"“”|") {
		return "", s, false
	}
	switch trimmed := strings.TrimRight(tok, ".;,)"); {
	case trimmed == "" || proseWords[strings.ToLower(trimmed)]:
		return "", s, false
	case trimmed != tok:
		// Trailing punctuation ends the token; a comma keeps the list open.
		return trimmed, tok[len(trimmed):] + after, true
	default:
		next := strings.TrimLeft(after, " \t")
		if next == "" || strings.HasPrefix(next, "(") || strings.HasPrefix(next, ";") || strings.HasPrefix(strings.ToLower(next), "<br") {
			return tok, after, true
		}
		if _, ok := cutWord(next, "and"); ok {
			return tok, after, true
		}
		if _, ok := cutWord(next, "or"); ok {
			return tok, after, true
		}
		return "", s, false
	}
}

// foreignOrNegatedSubject reads the text before a stream word and reports
// whether the clause is not a claim on the row command's own output, or carries
// its polarity before the subject where the reader does not look for it. A
// possessive ("its", "whose", "X's") right before the stream word, or "exits"
// earlier in the same sentence, names another process. A negating word in the
// same clause is a leading negation.
func foreignOrNegatedSubject(before string) bool {
	words := strings.Fields(strings.ToLower(before))
	if n := len(words); n > 0 {
		last := words[n-1]
		if last == "its" || last == "their" || last == "whose" || strings.HasSuffix(last, "'s") || strings.HasSuffix(last, "’s") {
			return true
		}
	}
	sentence := before[strings.LastIndexAny(before, ".;|")+1:]
	for _, w := range strings.Fields(strings.ToLower(sentence)) {
		if strings.Trim(w, ",()*`") == "exits" {
			return true
		}
	}
	clause := before[strings.LastIndexAny(before, ".;,:|(")+1:]
	for _, w := range strings.Fields(strings.ToLower(clause)) {
		switch strings.Trim(w, "()*`") {
		case "no", "nothing", "neither", "nor", "not", "never", "none":
			return true
		}
	}
	return false
}

// proseWords are bare words that refer to a literal rather than state one
// ("output contains it."), so they are never read as the literal itself.
var proseWords = map[string]bool{
	"it": true, "this": true, "that": true, "them": true, "these": true, "those": true,
	"no": true, "nothing": true, "a": true, "an": true, "one": true, "two": true,
	"each": true, "every": true, "all": true, "only": true, "exactly": true, "some": true,
}

// outputHasClaim reports whether output satisfies a positive literal.
func outputHasClaim(output []byte, lit string) bool {
	m := goTestResultRe.FindStringSubmatch(lit)
	if m == nil {
		return bytes.Contains(output, []byte(lit))
	}
	topLevel := !strings.Contains(m[1], "/")
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimRight(line, "\r")
		if !topLevel {
			line = strings.TrimLeft(line, " \t")
		}
		if strings.HasPrefix(line, lit+" (") {
			return true
		}
	}
	return false
}
