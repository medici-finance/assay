package ruling

import (
	"regexp"
	"strings"
	"unicode"
)

// Options are the choices a decision text offers, at most four. Recommended is -1 for none.
type Options struct {
	Letters, Texts []string
	Recommended    int
}

func (o Options) Stated() bool { return len(o.Texts) > 0 }

// Walk is the order a relay shows them in: the recommended one first.
func (o Options) Walk() []int {
	var order []int
	for i := range o.Texts {
		if i == o.Recommended {
			order = append([]int{i}, order...)
		} else {
			order = append(order, i)
		}
	}
	return order
}

const mostOptions = 4

var (
	optionsHeading = regexp.MustCompile(`(?i)^[ \t]*(?:#{1,6}[ \t]*Options?\b|Options?:[ \t]*$)`)
	optionsBold    = regexp.MustCompile(`(?i)^[ \t]*\*\*Options?[ \t]*[.:]?[ \t]*\*\*(?:[^*\w]|$)`)
	headingLine    = regexp.MustCompile(`^[ \t]*#{1,6}[ \t]`)
	optionLine     = regexp.MustCompile(`^(?:[-*][ \t]*)?(?:\*\*)?([A-Da-d1-4])[.)][ \t]+(.+)$`)
	parenLabel     = regexp.MustCompile(`^\(([A-Da-d])\)[ \t]+\S`)
	boldLabel      = regexp.MustCompile(`^\*\*[^*]+\*\*`)
	listItem       = regexp.MustCompile(`^[ ]{0,3}(?:[-*+]|[0-9]{1,9}[.)])(?:[ \t]|$)`)
	recommendMark  = regexp.MustCompile(`(?i)\(recommended\)`)
	dashBefore     = regexp.MustCompile(`[ \t]+(?:—|–|-)$`)
)

type option struct{ letter, text string }

// ParseOptions reads the options section of a decision text as a reader sees it. keepFormat leaves invisible
// format characters in the texts.
func ParseOptions(body string, keepFormat bool) Options {
	shown := func(s string) string { return trim(printable(Plain(s), keepFormat)) }
	var all, named []option
	for _, l := range optionsSection(TextLines(VisibleText(body))) {
		if m := optionLine.FindStringSubmatch(trim(l)); m != nil {
			all = append(all, option{strings.ToUpper(m[1]), m[2]})
		}
	}
	// "1. (A) text" names the option A, when every line does so and no letter repeats.
	seen := map[string]bool{}
	for _, o := range all {
		m := parenLabel.FindStringSubmatch(shown(o.text))
		if m == nil || !strings.Contains("1234", o.letter) || seen[strings.ToUpper(m[1])] {
			named = nil
			break
		}
		o.letter = strings.ToUpper(m[1])
		seen[o.letter] = true
		named = append(named, o)
	}
	if named != nil {
		all = named
	}
	out, marks, marked := Options{Recommended: -1}, 0, -1
	for i, o := range all[:min(len(all), mostOptions)] {
		text, n := cutRecommended(shown(o.text))
		if marks += n; n > 0 {
			marked = i
		}
		if text = trim(text); text == "" {
			continue
		}
		if marked == i {
			out.Recommended = len(out.Texts)
		}
		out.Letters, out.Texts = append(out.Letters, o.letter), append(out.Texts, text)
	}
	if marks != 1 {
		out.Recommended = -1
	}
	return out
}

// cutRecommended removes each "(recommended)" that stands as a word of its own, with the dash before it.
func cutRecommended(s string) (string, int) {
	var b strings.Builder
	n, last := 0, 0
	for _, m := range recommendMark.FindAllStringIndex(s, -1) {
		start, end := m[0], m[1]
		if end < len(s) && !strings.ContainsRune(" \t.,;:!?", rune(s[end])) {
			continue
		}
		if start > 0 {
			start--
			if s[start] != ' ' && s[start] != '\t' {
				continue
			}
			if before := dashBefore.FindStringIndex(s[:start]); before != nil {
				start = before[0]
			}
		}
		b.WriteString(s[last:start])
		n, last = n+1, end
	}
	return b.String() + s[last:], n
}

// TextLines splits a forge text into lines without carriage returns.
func TextLines(s string) []string { return strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") }

// Plain drops bold and code marks.
func Plain(s string) string { return strings.NewReplacer("**", "", "`", "").Replace(s) }

// Clean drops control and invisible format characters.
func Clean(s string) string { return printable(s, false) }

func printable(s string, keepFormat bool) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || !keepFormat && unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// optionsSection is what follows the options heading. After a bold "Options" it ends at the next bold label
// that is not part of a list item.
func optionsSection(lines []string) []string {
	if sec, ok := Section(lines, optionsHeading); ok {
		return sec
	}
	sec, _ := Section(lines, optionsBold)
	inItem, afterBlank := false, true
	for i, l := range sec {
		if blank(l) {
			afterBlank = true
			continue
		}
		item := listItem.MatchString(l) || optionLine.MatchString(trim(l))
		if !item && boldLabel.MatchString(l) && (afterBlank || !inItem) {
			return sec[:i]
		}
		indented := strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")
		inItem = item || inItem && (!afterBlank || indented)
		afterBlank = false
	}
	return sec
}

// Section is what follows the first line head matches, up to the next heading.
func Section(lines []string, head *regexp.Regexp) ([]string, bool) {
	for i, l := range lines {
		if !head.MatchString(l) {
			continue
		}
		rest := lines[i+1:]
		for j, r := range rest {
			if headingLine.MatchString(r) {
				return rest[:j], true
			}
		}
		return rest, true
	}
	return nil, false
}

// VisibleText drops what a reader does not see as the writer's own words: comments, code and quotations.
func VisibleText(body string) string {
	var lines []string
	fence, hidden := "", false
	for _, line := range TextLines(body) {
		if hidden {
			_, after, ok := strings.Cut(line, "-->")
			if !ok {
				continue
			}
			line, hidden = after, false
		}
		text := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(text, fence) && strings.Trim(text, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~") {
			fence = text[:len(text)-len(strings.TrimLeft(text, text[:1]))]
			continue
		}
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(text, ">") {
			continue
		}
		seen := ""
		for line != "" {
			part, after, opens := strings.Cut(line, "<!--")
			seen += part
			if !opens {
				break
			}
			if _, line, opens = strings.Cut(after, "-->"); !opens {
				hidden = true
				break
			}
		}
		lines = append(lines, seen)
	}
	return strings.Join(lines, "\n")
}
