package legacy

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A matcher is taken from an Expect cell only when a clause has one of these closed
// shapes. The text each one covers is removed; what is left is for people.
var (
	exitLeadRe   = regexp.MustCompile(`(?i)^[*_( ]*(?:exits?(?:\s+(?:code|status))?|rc)\s*[=:]?\s*(\d{1,3})\b[*_)]*`)
	exitClauseRe = regexp.MustCompile(`(?i)^[*_( ]*(?:exits?(?:\s+(?:code|status))?|rc)\s*[=:]?\s*(\d{1,3})[*_). ,:]*$`)
	exitQuotedRe = regexp.MustCompile("(?i)^`(?:exit(?:\\s+code)?|rc)\\s*[=:]?\\s*(\\d{1,3})`$|^(?:exits?(?:\\s+code)?|rc)\\s*[=:]?\\s*`(\\d{1,3})`$")
	exitNonZero  = regexp.MustCompile(`(?i)^[*_( ]*(?:exits?|rc)?(?:\s+(?:code|status))?\s*non-?zero(?:\s+exit)?(?:\s+(?:code|status))?[*_). ,:]*$`)
	exitAnyRe    = regexp.MustCompile(`(?i)\bexit(?:\s+code)?\s*=?\s*(\d{1,3})\b`)
	exitHeldRe   = regexp.MustCompile(`(?i)^\s*\(\s*could[- ]not[- ]check\s*\)`)
	heldExitRe   = regexp.MustCompile("(?i)(?:^|[;,.] +)`?exits?(?: code)?\\s*=?\\s*(\\d{1,3})`?\\s*(?:\\(\\s*could[- ]not[- ]check\\s*\\)|(?:=|means|is) *could[- ]not[- ]check\\b)")

	outputIsRe = regexp.MustCompile("(?i)\\boutput\\s+is\\s+`([^`]+)`(\\s+or\\s+more\\b)?")
	containsRe = regexp.MustCompile("(?i)\\b(?:output|stdout|stderr)\\s+(?:line\\s+)?(?:(?:must|should|will)\\s+)?(?:(does\\s+not|doesn't|do\\s+not|not|never)\\s+)?contains?\\s+(?:both\\s+)?(?:the\\s+)?(?:literal\\s+)?(?:lines?\\s+)?((?:`[^`]+`|\"[^\"]+\")(?:(?:,\\s*(?:and\\s+)?|\\s+and\\s+)(?:`[^`]+`|\"[^\"]+\"))*)")
	atLeastRe  = regexp.MustCompile("(?i)(?:\\bcount\\s*)?(?:≥|>=|at least)\\s*`?(\\d+)`?")
	orMoreRe   = regexp.MustCompile("(?i)^(?:prints?\\s+)?(?:a count of\\s+)?`?(\\d+)`?\\s+or more$")
	numberRe   = regexp.MustCompile("(?i)^(?:(?:prints?|count|output)\\s*(?:is|of|=)?\\s*)?`?(\\d+)`?$")
	printsRe   = regexp.MustCompile("(?i)^(?:(?:the\\s+)?(?:output|last line|stdout)\\s+)?(?:prints?|output|last line|reads?|ends?(?:\\s+with|\\s+in)?|includes?|shows?)\\s+(?:the\\s+(?:line\\s+)?)?(?:`([^`]+)`|\"([^\"]+)\")$")
	aloneRe    = regexp.MustCompile("^`([^`]+)`$")
	literalRe  = regexp.MustCompile("`([^`]+)`|\"([^\"]+)\"")
)

// emptyWords are the clauses that say a command prints nothing.
var emptyWords = []string{"no output", "empty output", "empty", "output is empty", "prints nothing", "no matches", "no match", "zero matches"}

// find runs a pattern only when the text holds a word every match of it needs: most cells hold
// none, and a pattern that starts anywhere is slow to say so.
func find(re *regexp.Regexp, text, low string, needs ...string) [][]int {
	for _, w := range needs {
		if strings.Contains(low, w) {
			return re.FindAllStringSubmatchIndex(text, -1)
		}
	}
	return nil
}

// exitWord reports that text opens with the word an exit clause opens with.
func exitWord(low string) bool {
	low = strings.TrimLeft(low, "*_( `")
	return strings.HasPrefix(low, "exit") || strings.HasPrefix(low, "rc")
}

// lead places an exit clause that opens the cell.
func lead(bare string) []int {
	if !exitWord(strings.ToLower(bare)) {
		return nil
	}
	return exitLeadRe.FindStringSubmatchIndex(bare)
}

// matchers reads an Expect cell. rest is every word no matcher covers.
func matchers(cell string) (out []fact.Expect, rest string) {
	add := func(kind, op, value string) bool {
		if strings.ContainsAny(value, "…") || strings.Contains(value, "...") && !strings.Contains(value, "/...") {
			return false // an elided literal is not one a run can match
		}
		e := fact.Expect{Kind: kind, Op: op, Value: unescape(value)}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
		return true
	}
	b, low := []byte(cell), strings.ToLower(cell)
	cut := func(from, to int) {
		for i := from; i < to; i++ {
			b[i] = 0
		}
	}
	for _, m := range find(heldExitRe, cell, low, "could") {
		add("exit", "unknown", cell[m[2]:m[3]])
		cut(m[0], m[1])
	}
	for _, m := range find(outputIsRe, cell, low, "output") {
		lit := cell[m[2]:m[3]]
		if m[4] >= 0 && isNumber(lit) {
			add("stdout", ">=", lit)
		} else if !add("lines", "contains", strings.TrimSpace(lit)) {
			continue
		}
		cut(m[0], m[1])
	}
	for _, m := range find(containsRe, cell, low, "contain") {
		if b[m[0]] == 0 || negated(cell[:m[0]]) || alternatives(cell[m[1]:]) {
			continue
		}
		op, ok := "contains", true
		if m[2] >= 0 {
			op = "excludes"
		}
		n := len(out)
		for _, l := range literalRe.FindAllStringSubmatch(cell[m[4]:m[5]], -1) {
			ok = add("stdout", op, l[1]+l[2]) && ok
		}
		if !ok {
			out = out[:n]
			continue
		}
		cut(m[0], m[1])
	}

	exit, bare := false, unquoted(string(b))
	if m := lead(bare); m != nil && !exitHeldRe.MatchString(bare[m[1]:]) && !alternatives(bare[m[1]:]) {
		exit = add("exit", "==", bare[m[2]:m[3]])
		cut(m[0], m[1])
	}
	took := true // the clause before was a matcher, so a bare number is one more, not part of a sentence
	for _, c := range clauses(string(b)) {
		text := strings.TrimSpace(strings.ReplaceAll(string(b[c[0]:c[1]]), "\x00", " "))
		core := strings.Trim(text, "*_., ")
		if p := strings.IndexByte(core, '('); p > 0 && strings.HasSuffix(core, ")") {
			core = strings.TrimSpace(core[:p]) // the gloss after a matcher
		}
		before, low := took, strings.ToLower(core)
		took = false
		switch {
		case core == "":
			took = before
			continue
		case !exit && exitWord(low) && exitClauseRe.MatchString(core):
			exit = add("exit", "==", exitClauseRe.FindStringSubmatch(core)[1])
			took = true
		case !exit && exitWord(low) && exitQuotedRe.MatchString(core):
			m := exitQuotedRe.FindStringSubmatch(core)
			exit = add("exit", "==", m[1]+m[2])
			took = true
		case !exit && strings.Contains(low, "zero") && exitNonZero.MatchString(core):
			exit = add("exit", ">=", "1")
			took = true
		case strings.HasSuffix(low, "more") && orMoreRe.MatchString(core):
			took = add("stdout", ">=", orMoreRe.FindStringSubmatch(core)[1])
		case endsInDigit(strings.TrimSuffix(core, "`")) && numberRe.MatchString(core) && (before || !isNumber(strings.Trim(core, "`"))):
			took = add("stdout", "==", numberRe.FindStringSubmatch(core)[1])
		case slices.Contains(emptyWords, low):
			took = add("stdout", "==", "")
		case strings.HasSuffix(core, "`") && printsRe.MatchString(core), strings.HasSuffix(core, `"`) && printsRe.MatchString(core):
			m := printsRe.FindStringSubmatch(core)
			took = add("stdout", "contains", m[1]+m[2])
		case c[0] == 0 && aloneRe.MatchString(core):
			took = add("stdout", "contains", aloneRe.FindStringSubmatch(core)[1])
		}
		if took {
			i := strings.Index(cell[c[0]:c[1]], core)
			if i >= 0 {
				cut(c[0]+i, c[0]+i+len(core))
			} else {
				cut(c[0], c[1])
			}
		}
	}
	left := strings.ReplaceAll(string(b), "\x00", " ")
	low = strings.ToLower(left)
	if ms := find(atLeastRe, left, low, "≥", ">=", "at least"); len(ms) > 0 {
		m := ms[0]
		add("stdout", ">=", left[m[2]:m[3]])
		if at := strings.TrimSpace(left); at == left[m[0]:m[1]] {
			cut(m[0], m[1])
		}
	}
	// A runner requires exit 0 unless a matcher names another code. Prose that names one
	// nobody can place would make that a wrong answer, so such a cell decides nothing.
	if !exit && strings.Contains(low, "exit") {
		if m := exitAnyRe.FindStringSubmatch(unquoted(left)); m != nil && strings.Trim(m[1], "0") != "" {
			return nil, leftover(cell)
		}
	}
	whole, asks := 0, 0
	for _, x := range out {
		if x.Op != "unknown" {
			asks++
		}
		if x.Kind == "stdout" && x.Op == "==" {
			whole++
		}
	}
	if asks == 0 || whole > 1 {
		return nil, leftover(cell) // only says when it could not look, or names two whole outputs
	}
	return out, leftover(string(b))
}

// leftover drops the holes matchers left and the punctuation around them.
func leftover(s string) string {
	s = strings.ReplaceAll(s, "\x00", " ")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimLeft(s, " ;,.:—–*)")
	s = strings.TrimRight(s, " ;,—–")
	if strings.IndexFunc(s, func(r rune) bool { return r > 127 || r >= '0' && r <= '9' || r|32 >= 'a' && r|32 <= 'z' }) < 0 {
		return ""
	}
	return s
}

func endsInDigit(s string) bool { return s != "" && s[len(s)-1] >= '0' && s[len(s)-1] <= '9' }

func isNumber(s string) bool { _, err := strconv.Atoi(s); return err == nil }

// alternatives reports that a literal is one of several acceptable ones.
func alternatives(after string) bool {
	after = strings.TrimLeft(after, " \x00")
	return strings.HasPrefix(after, "or ") || strings.HasPrefix(after, "/")
}

// negated reports that the clause before an output matcher turns its meaning round.
func negated(before string) bool {
	if i := strings.LastIndexAny(before, ".;,:|("); i >= 0 {
		before = before[i+1:]
	}
	for _, w := range strings.Fields(strings.ToLower(before)) {
		switch strings.Trim(w, "()*`") {
		case "no", "nothing", "neither", "nor", "not", "never", "none", "its", "their", "whose", "exits":
			return true
		}
	}
	return false
}

// clauses cuts text at sentence and list breaks outside code spans and parentheses.
func clauses(s string) (out [][2]int) {
	depth, tick, start, i := 0, false, 0, 0
	end := func(at, w int) {
		out = append(out, [2]int{start, at})
		start, i = at+w, at+w-1
	}
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c == '`':
			tick = !tick
		case tick:
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case depth > 0:
		case c == ';' || c == ',':
			end(i, 1)
		case c == '.' && i+1 < len(s) && s[i+1] == ' ':
			end(i, 2)
		case c == ' ' && (strings.HasPrefix(s[i:], " — ") || strings.HasPrefix(s[i:], " – ")):
			end(i, len(" — "))
		case c == ' ' && strings.HasPrefix(s[i:], " and "):
			end(i, 5)
		}
	}
	end(len(s), 0)
	return out
}
