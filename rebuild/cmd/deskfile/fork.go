package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/filing"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const decisionMarker = "<!-- desk-r3-decision v1 -->"

var (
	forkHeading  = regexp.MustCompile(`(?i)^\s*#{1,6}\s*Fork test\s*$`)
	forkLine     = regexp.MustCompile(`^[a-z][a-z-]*: \S`)
	optionLine   = regexp.MustCompile(`^option: ([A-Za-z0-9]+)[ \t]*[—–-][ \t]*(.*)$`)
	defaultValue = regexp.MustCompile(`^([A-Za-z0-9]+)[ \t]*(?:[—–-][ \t]*.*)?$`)
	caughtValue  = regexp.MustCompile(`(?i)^(draft-pr|flip|issue-close|nothing)[ \t]*(?:[—–-][ \t]*(.*))?$`)
	ruledLine    = regexp.MustCompile(`^ruled-check: (.+?)[ \t]*(?:→|->)[ \t]*(.*)$`)
	htmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	hiddenHTML   = regexp.MustCompile(`<\?|<![A-Za-z]|<!\[CDATA\[`)
)

// option is one way to settle a question. It counts only with a reason why it works and what follows from it.
type option struct{ letter, what, works, consequence string }

func (o option) counts() bool { return o.works != "" && o.consequence != "" }

// fork is the `### Fork test` block of a decision: its options, the one taken by default, and what would catch a mistake.
type fork struct {
	options                    []option
	def, caught, caughtDetail  string
	subject                    string
	problems                   []string
	counted                    []option
	defSaid, caughtSaid, ruled bool
}

func (f *fork) problem(format string, a ...any) {
	f.problems = append(f.problems, fmt.Sprintf(format, a...))
}

func (f *fork) option(letter string) *option {
	i := slices.IndexFunc(f.options, func(o option) bool { return strings.EqualFold(o.letter, letter) })
	if i < 0 {
		return nil
	}
	return &f.options[i]
}

func parseOption(letter, text string) option {
	o := option{letter: letter}
	what, more, _ := strings.Cut(text, "|")
	o.what = strings.TrimSpace(what)
	for field := range strings.SplitSeq(more, "|") {
		name, value, ok := strings.Cut(strings.TrimSpace(field), ":")
		switch value = strings.TrimSpace(value); {
		case !ok:
		case strings.ToLower(name) == "works-because":
			o.works = value
		case strings.ToLower(name) == "consequence":
			o.consequence = value
		}
	}
	return o
}

func parseFork(body string) *fork {
	f := &fork{}
	section, found := forkSection(visible(body))
	if !found {
		f.problem("no `### Fork test` section found (any heading level accepted) — see tools/desk/README.md")
		return f
	}
	if len(section) == 0 {
		f.problem("the `### Fork test` heading is not followed directly by the block: blank lines are fine, but no other text may come " +
			"between the heading and the first `option:`/`default:`/`caught-by:`/`ruled-check:`/`subject:` line — see tools/desk/README.md")
		return f
	}
	var defRaw, caughtRaw string
	var twice []string
	for _, line := range section {
		key, value, _ := strings.Cut(line, ": ")
		value = strings.TrimSpace(value)
		switch key {
		case "option":
			if m := optionLine.FindStringSubmatch(line); m != nil {
				if f.option(m[1]) != nil {
					twice = append(twice, m[1])
				}
				f.options = append(f.options, parseOption(m[1], m[2]))
			}
		case "default":
			f.defSaid, defRaw = true, value
			if m := defaultValue.FindStringSubmatch(value); m != nil {
				f.def = m[1]
			}
		case "caught-by":
			f.caughtSaid, caughtRaw = true, value
			if m := caughtValue.FindStringSubmatch(value); m != nil {
				f.caught, f.caughtDetail = strings.ToLower(m[1]), strings.TrimSpace(m[2])
			}
		case "ruled-check":
			f.ruled = f.ruled || ruledLine.MatchString(line)
		}
	}
	f.subject = forkSubject(body, section)
	for _, o := range f.options {
		if o.counts() {
			f.counted = append(f.counted, o)
		}
	}
	if len(f.options) == 0 {
		f.problem("no `option:` lines found (need at least two counted options)")
	}
	for _, letter := range twice {
		f.problem("duplicate `option:` letter %q — each option needs its own letter; one option written twice is still one option", letter)
	}
	if !f.defSaid {
		f.problem("no `default:` line found")
	} else if f.def == "" {
		f.problem("`default:` value %q must open with a bare option letter (`default: A` or `default: A — <text>`)", defRaw)
	}
	if !f.caughtSaid {
		f.problem("no `caught-by:` line found")
	} else if f.caught == "" {
		f.problem("`caught-by:` value %q is not one of draft-pr|flip|issue-close|nothing", caughtRaw)
	}
	if !f.ruled {
		f.problem("no `ruled-check:` line found (the search for an existing ruling)")
	}
	if f.def != "" {
		if o := f.option(f.def); o == nil {
			f.problem("`default: %s` names no option in the block", f.def)
		} else if !o.counts() {
			f.problem("`default: %s` names an option that is not counted (empty works-because or consequence)", f.def)
		}
	}
	return f
}

// visible blanks what a reader of the issue does not see as text: fenced blocks and HTML comments.
func visible(body string) string {
	lines, open := strings.Split(body, "\n"), ""
	for i, line := range lines {
		col, _ := indent(line)
		t := strings.TrimLeft(line, " \t")
		switch {
		case open != "" && col < 4 && closes(t, open):
			open = ""
		case open != "":
		case col < 4 && fence(t) != "":
			open = fence(t)
		default:
			continue
		}
		lines[i] = ""
	}
	body = htmlComment.ReplaceAllStringFunc(strings.Join(lines, "\n"), func(c string) string {
		return strings.Repeat("\n", strings.Count(c, "\n"))
	})
	if i := strings.Index(body, "<!--"); i >= 0 { // never closed: it hides the rest
		body = body[:strings.LastIndex(body[:i], "\n")+1]
	}
	return body
}

// forkSection is the run of `key: value` lines below the first heading; it is empty when other text comes between.
func forkSection(body string) (section []string, found bool) {
	lines := strings.Split(body, "\n")
	i := slices.IndexFunc(lines, forkHeading.MatchString)
	if i < 0 {
		return nil, false
	}
	for i++; i < len(lines) && strings.TrimSpace(lines[i]) == ""; i++ {
	}
	end := i
	for end < len(lines) && forkLine.MatchString(lines[end]) {
		end++
	}
	return lines[i:end], true
}

// forkSubject is the block's one subject. It counts only where the raw body says the same in the same place, so that
// nothing hidden can speak for the author.
func forkSubject(body string, section []string) string {
	sole := func(section []string) string {
		said := slices.DeleteFunc(slices.Clone(section), func(l string) bool { return !strings.HasPrefix(l, "subject: ") })
		if len(said) != 1 {
			return ""
		}
		return strings.TrimSpace(strings.TrimPrefix(said[0], "subject: "))
	}
	headings := 0
	for line := range strings.SplitSeq(body, "\n") {
		if forkHeading.MatchString(line) {
			headings++
		}
	}
	raw, _ := forkSection(body)
	if subject := sole(section); headings <= 1 && subject == sole(raw) && !hiddenHTML.MatchString(body) {
		return subject
	}
	return ""
}

// withoutRuled takes the ruled-check lines out of a body: they quote the search for a ruling.
func withoutRuled(body string) (rest, ruled string) {
	var keep, out []string
	for line := range strings.SplitSeq(body, "\n") {
		if ruledLine.MatchString(line) {
			out = append(out, line)
		} else {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n"), strings.Join(out, "\n")
}

// oneWay reports a filing that only the human may settle.
func (r *request) oneWay() (filing.Hit, bool) {
	rest, ruled := withoutRuled(r.text)
	if hit, ok := filing.OneWay(r.title, rest, r.labels); ok {
		return hit, true
	}
	if r.handsOff() {
		return filing.Hit{Match: blockedOnHuman + " on the body's first non-blank line", Category: "human-only hand-off"}, true
	}
	if ruled == "" {
		return filing.Hit{}, false
	}
	hit, ok := filing.OneWayText(ruled, "ruling")
	hit.Category += ", on the ruled-check line"
	return hit, ok
}

// forkTest admits a decision that has at least two ways to go. One that a desk may take itself is marked as decided.
// It returns what the audit line says about the lane.
func (r *request) forkTest() (lane string, err error) {
	f := parseFork(r.text)
	if len(f.problems) > 0 {
		return "", kit.Refused("refused: a `needs-decision` filing must carry a well-formed `### Fork test` " +
			"block (grammar: tools/desk/README.md). Problems found:\n  - " + strings.Join(f.problems, "\n  - ") + "\n" +
			"The `--force-new --reason` bypass is the only escape hatch, as for every refusal in this tool.")
	}
	if n := len(f.counted); n < 2 {
		if hit, ok := r.oneWay(); ok {
			return "", kit.Refusedf("refused: the `### Fork test` block counts %d workable option(s) — fewer than the two a "+
				"decision needs — but this item is one-way (%s), so it is NOT re-routed off the driver's "+
				"queue: no --no-fork re-route applies. Whether the one workable option is an act only the "+
				"driver can take or anything else, file it as that ask by re-running with --force-new "+
				"--reason \"<why this has one option>\": that files it under needs-decision (on the driver's "+
				"queue), audited, without the fork-test block.", n, hit)
		}
		return "", kit.Refusedf("refused: the `### Fork test` block counts %d workable option(s) — fewer than the two a "+
			"decision needs. An item with one workable option is not a decision. Re-run with exactly one of:\n"+
			"  --no-fork brief-contradicts-artifact   (title prefix `amend brief:`, addressed --to desk; "+
			"body must name the brief id and the artifact it contradicts)\n"+
			"  --no-fork wrong-repo                   (title prefix `re-dispatch:`, addressed --to "+
			"worker; body must name the repo the work belongs in)\n"+
			"  --no-fork tool-false-positive           (label `bug`; body must carry the tool's refusal text in a fence)\n"+
			"Override with --force-new --reason only if a second workable option genuinely exists and the block under-counted it.", n)
	}
	lane = "lane=" + needsDecision
	if f.caught == "nothing" {
		return lane + " (caught-by: nothing)", nil
	}
	if hit, ok := r.oneWay(); ok {
		return lane + " (one-way: " + hit.String() + ")", nil
	}
	rest, _ := withoutRuled(r.text)
	admit, why := filing.NoticeLane(r.title, rest, f.subject, r.labels)
	if !admit {
		return lane + " (" + why + ")", nil
	}
	r.decided = true
	r.text += f.decision()
	return "lane=" + deskDecided + " (" + why + ")", nil
}

// decision is the block that tells the human what the desk decided.
func (f *fork) decision() string {
	var others []string
	for _, o := range f.counted {
		if !strings.EqualFold(o.letter, f.def) {
			others = append(others, o.letter+" — "+o.what)
		}
	}
	if others == nil {
		others = []string{"(none)"}
	}
	cost := f.caught
	if f.caughtDetail != "" {
		cost += " — " + f.caughtDetail
	}
	return "\n\n## Desk-decided\n\n" + decisionMarker + "\ndecision: " + f.option(f.def).what +
		"\nalternative: " + strings.Join(others, "; ") + "\ncost: " + cost + "\n"
}
