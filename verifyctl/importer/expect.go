package importer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
)

// expectation is an Expect cell read in full.
type expectation struct {
	exit  int32
	out   v1alpha1.OutputMatch
	named bool // the named tests must report PASS
	count int  // how many tests the cell says there are, 0 if it does not
}

const lit = "(`[^`]+`|\"[^\"]+\"|“[^”]+”)"

// clause is one phrase the importer understands. Its pattern must match at the start
// of what is left of the cell, and apply returns false when the phrase is not decidable.
type clause struct {
	re    *regexp.Regexp
	apply func(e *expectation, m []string) bool
}

func phrase(re string, apply func(*expectation, []string) bool) clause {
	return clause{regexp.MustCompile(`(?i)^(?:` + re + `)`), apply}
}

var (
	noteRE  = regexp.MustCompile(`(?i)(?:^|[\s;.,])note:`)
	breakRE = regexp.MustCompile(`(?i)^(?:[\s;,.:()—–]+|and\s|with\s)+`)
	endRE   = regexp.MustCompile(`(?i)^\s*(?:$|[;,.:()—–]|(?:and|with)\s)`)
	numbers = map[string]int{"both": 2, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "one": 1}
)

const testNoun = `(?:tests?|PASS lines?|PASS)`

// clauses are tried in order. A new one has to say everything its phrase says.
var clauses = []clause{
	phrase(`(?:exits?(?:\s+code)?|rc)\s*=?\s*(\d+|zero)\b`, func(e *expectation, m []string) bool {
		n, err := strconv.Atoi(m[1])
		if strings.EqualFold(m[1], "zero") {
			n, err = 0, nil
		}
		// 137 is what the kubelet reports for a killed Pod, 126 and 127 for a command that never ran.
		if err != nil || n > 125 || e.exit >= 0 && e.exit != int32(n) {
			return false
		}
		e.exit = int32(n)
		return true
	}),
	phrase("(?:output\\s+is\\s+|prints\\s+|output\\s+)?(?:`(\\d+)`|(\\d+))\\s+or\\s+more", func(e *expectation, m []string) bool { return e.number(">=" + m[1] + m[2]) }),
	phrase("(?:output\\s+(?:is\\s+)?|prints\\s+|count\\s+(?:is\\s+)?)?(?:≥|>=|at least)\\s*(?:`(\\d+)`|(\\d+))", func(e *expectation, m []string) bool { return e.number(">=" + m[1] + m[2]) }),
	phrase(`(?:the\s+)?output\s+(?:is\s+empty|(?:does\s+not|must\s+not|never)\s+contains?\s+`+lit+`)`, func(e *expectation, m []string) bool {
		if m[1] == "" {
			return e.equals("")
		}
		e.out.Absent = append(e.out.Absent, unquote(m[1]))
		return true
	}),
	phrase(`(?:no\s+output|nothing(?:\s+is)?\s+printed|prints\s+nothing|empty\s+output)`, func(e *expectation, _ []string) bool { return e.equals("") }),
	phrase(`(?:the\s+)?output\s+(?:must\s+)?contains?\s+(?:both\s+)?`+lit+`((?:\s*,\s*(?:and\s+)?|\s+and\s+)`+lit+`)*`, func(e *expectation, m []string) bool {
		for _, s := range regexp.MustCompile(lit).FindAllString(m[0], -1) {
			s = unquote(s)
			if strings.HasPrefix(s, "--- PASS: ") && !strings.ContainsAny(s[10:], " (") {
				s += " (" // go test always prints the time after the name
			}
			e.out.Contains = append(e.out.Contains, s)
		}
		return true
	}),
	phrase(`(?:the\s+)?(?:output\s+is|output|prints)\s+(?:the\s+line\s+)?(?:`+lit+`|(\d+))`, func(e *expectation, m []string) bool { return e.line(unquote(m[1]) + m[2]) }),
	phrase(`no\s+`+lit+`\s+lines?(?:\s+printed)?`, func(e *expectation, m []string) bool {
		e.out.Absent = append(e.out.Absent, unquote(m[1]))
		return true
	}),
	phrase(`(?:prints\s+)?(exactly|at\s+least)\s+(one|\d+)\s+(?:matching\s+)?lines?`, func(e *expectation, m []string) bool {
		op := ""
		if !strings.EqualFold(m[1], "exactly") {
			op = ">="
		}
		return e.lines(op + strings.Replace(strings.ToLower(m[2]), "one", "1", 1))
	}),
	phrase(`no\s+match(?:es|ing\s+lines?)?`, func(e *expectation, _ []string) bool { return e.lines("0") }),
	phrase(`(?:(?:the|each|every|all|both|two|three|four|five|six|seven|eight|nine|ten)\s+)*(?:named|new)\s+`+testNoun+`(?:\s+(?:reports?\s+PASS|pass(?:es)?|printed|prints))?(?:\s+by\s+name)?`, namedPass),
	phrase(`(?:(?:the|each|every|all|both|two|three|four|five|six|seven|eight|nine|ten)\s+)+tests?\s+(?:reports?\s+PASS|pass(?:es)?)(?:\s+by\s+name)?`, namedPass),
	phrase("(?:the\\s+)?summary(?:\\s+line)?\\s+(?:reads|reports|says|is)\\s+`?((?:\\d+|at\\s+least\\s+one)\\s+corroborated)?(?:\\s+claim)?(?:,\\s*|\\s+and\\s+)?`?(0\\s+disproved)?(?:,\\s*(\\d+)\\s+unchecked)?`?", summary),
	phrase("(?:(?:the|a|an|each|every|both)\\s+)?(?:named\\s+)?`--- PASS:?`(?:\\s+lines?)?(?:\\s+(?:is\\s+)?(?:printed|present))?", namedPass),
	phrase(`(?:named\s+)?PASS(?:\s+lines?)?\s+(?:printed|present)`, namedPass),
	phrase(`at\s+least\s+one\s+(?:match|hit)`, func(e *expectation, _ []string) bool { return e.lines(">=1") }),
	phrase(`no\s+routing\s+claim\s+(?:is\s+)?disproved(?:\s+against\s+the\s+pinned\s+delivery)?`, func(e *expectation, _ []string) bool {
		return summary(e, []string{"", "", "0 disproved", ""})
	}),
	phrase("at\\s+least\\s+one\\s+corroborated(?:\\s+claim)?\\s+and\\s+0\\s+disproved", func(e *expectation, _ []string) bool {
		return summary(e, []string{"", "at least one", "0 disproved", ""})
	}),
	phrase("(?:exactly\\s+)?(\\d+)\\s+corroborated,\\s+0\\s+disproved,\\s+(\\d+)\\s+unchecked", func(e *expectation, m []string) bool {
		return summary(e, []string{"", m[1] + " corroborated", "0 disproved", m[2]})
	}),
}

func namedPass(e *expectation, m []string) bool {
	e.named = true
	for _, w := range strings.Fields(strings.ToLower(m[0])) {
		if n := numbers[w]; n > 0 {
			e.count = n
		}
	}
	return true
}

// summary reads what the cell says about the last line of statusgen --consumers.
func summary(e *expectation, m []string) bool {
	if m[1] == "" && m[2] == "" {
		return false
	}
	re := `^summary: `
	switch first, _, _ := strings.Cut(m[1], " "); {
	case m[1] == "":
		re += `\d+`
	case strings.EqualFold(first, "at"):
		re += `[1-9]\d*`
	default:
		re += first
	}
	re += ` corroborated, `
	if m[2] == "" {
		re += `\d+`
	} else {
		re += `0`
	}
	re += ` disproved, `
	if m[3] != "" {
		re += m[3] + ` unchecked`
	}
	return e.regex(re)
}

func (e *expectation) regex(re string) bool {
	if e.out.Regex != "" && e.out.Regex != re {
		return false
	}
	e.out.Regex = re
	return true
}

// line asserts that one output line, trimmed, is s. That is how verifyrun reads "output is".
func (e *expectation) line(s string) bool {
	return s != "" && e.regex(`^\s*`+regexp.QuoteMeta(s)+`\s*$`)
}

func (e *expectation) equals(s string) bool {
	e.out.Equals = &s
	return true
}

func (e *expectation) lines(n string) bool {
	ok := e.out.Lines == "" || e.out.Lines == n
	e.out.Lines = n
	return ok
}

func (e *expectation) number(n string) bool {
	ok := e.out.Number == "" || e.out.Number == n
	e.out.Number = n
	return ok
}

func unquote(s string) string {
	return strings.Trim(s, "`\"“”")
}

// readExpect turns an Expect cell into matchers. Every word of the cell must belong to
// a clause; the text after "note:" is the author's own explanation and asserts nothing.
func readExpect(cell string) (expectation, error) {
	e := expectation{exit: -1}
	rest := strings.TrimSpace(cell)
	if at := noteRE.FindStringIndex(rest); at != nil {
		rest = strings.TrimSpace(rest[:at[0]])
	}
	if rest == "" {
		return e, fmt.Errorf("the Expect cell is empty")
	}
next:
	for {
		rest = rest[len(breakRE.FindString(rest)):]
		if rest == "" {
			break
		}
		for _, c := range clauses {
			m := c.re.FindStringSubmatch(rest)
			if m == nil || !endRE.MatchString(rest[len(m[0]):]) {
				continue
			}
			if !c.apply(&e, m) {
				return e, fmt.Errorf("cannot decide %q", m[0])
			}
			rest = rest[len(m[0]):]
			continue next
		}
		if len(rest) > 100 {
			rest = strings.ToValidUTF8(rest[:100], "") + "..."
		}
		return e, fmt.Errorf("no machine reading for %q", rest)
	}
	if e.exit < 0 {
		e.exit = 0 // verifyrun's own default
	}
	return e, nil
}
