package cards

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// quote is a labelled rationale, or nothing when the author gave none.
func quote(label, s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return ""
	}
	return "> **" + label + ":** " + tree.Plain(s) + "\n\n"
}

// words are lines of the brief in a card: quoted, so that none looks like one of the card's own, and
// plain but for lists and tables.
func words(s string) string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		l = strings.ReplaceAll(tree.Plain(l), `\\|`, `\|`) // as a table writes it
		if l != "" && (strings.ContainsRune("#>=", rune(l[0])) || strings.Trim(l, "-") == "") {
			l = `\` + l // no heading, by a sign before it or a line below it
		}
		out = append(out, strings.TrimSpace("> "+l))
	}
	if len(out) == 1 && out[0] == ">" {
		return ""
	}
	return strings.Join(out, "\n")
}

func part(name, s string) string {
	if s == "" {
		return ""
	}
	return "### " + name + "\n\n" + s + "\n\n"
}

func (p *page) gateReason() string {
	return "**Gate reason** — `gate: human` because these risk answers are `yes`: " + strings.Join(p.risks, ", ") + ".\n\n"
}

func (p *page) briefLink() string {
	return "**Brief:** " + link(p.Name, gitHub+p.gate.Repository+"/blob/main/"+p.Path)
}

// acceptance is what a person needs to decide, and folded below it what the decision rests on.
func acceptance(p *page) string {
	typed, others := tree.SplitTyped(asked(p.Brief, p.design))
	head := p.head() + "## " + tree.Plain(p.Title) + "\n\n**" + what(typed, p.design, counted(p.gate.Answers)) + "**\n\n" + p.open() + questions(typed, others, p.asks(), p.designLink) + p.reason() + p.rulingLines() + part("Results", strings.TrimSpace(p.unshown()+results(p.Checks, p.gate.Answers)))
	why := ""
	if full := flat(p.GateWhy); full != lead(full) {
		why = words(full) + "\n\n"
	}
	why += quote("Why this work exists", p.Why)
	links := "- Brief: " + p.link + "\n"
	if p.pulls != nil {
		links += "- Pull requests: " + strings.Join(p.pulls, ", ") + "\n"
	}
	if p.elsewhere != "" {
		links += "- The decision: " + p.elsewhere + "\n"
	} else if p.DecisionIssue > 0 && p.gate.DecisionURL != "" {
		links += "- [The decision](" + p.gate.DecisionURL + ")\n"
	}
	if p.gate.VerifyURL != "" {
		links += "- [The code the checks ran on](" + p.gate.VerifyURL + ")\n"
	}
	return fit(head, []string{
		p.rulingTexts(), fold("Approve by comment instead", p.line(len(typed) > 0)), fold("Links", links), fold("All the reasons", why), fold("Trade-offs", words(p.trades)), fold("Commands and outputs", strings.TrimSpace(p.verify+"\n\n"+p.evidence)),
	}, "", p.link)
}

// what closing the card does.
func what(typed []tree.Hold, design *Design, counted bool) string {
	does := "marks the work done."
	if !counted {
		does = "accepts the work. It is done once every check has passed too."
	}
	if typed == nil {
		return "Closing this card " + does
	}
	var ids []string
	for _, h := range typed {
		if design != nil && h == design.Ask {
			h.ID = "the design question"
		}
		ids = append(ids, h.ID)
	}
	return "Answer " + strings.Join(ids, ", ") + " in a comment first, then close this card. That " + does
}

// open is what a person still has to do. The gate looks for these lines before any tag, so they stand
// before the first fold.
func (p *page) open() string {
	if p.gate.Open == nil {
		return ""
	}
	out := "A yes accepts the work although this is not done, and does not end it:\n\n"
	for _, ref := range p.gate.Open {
		out += tree.OpenAction{Ref: ref}.Line() + "\n"
	}
	return part("Still to do", strings.TrimSpace(out))
}

// questions are asked, and then quoted, in lines that the gate looks for before any other tag.
// They are never cut.
func questions(typed, others []tree.Hold, asks []fact.Check, design string) (out string) {
	all, quotes := slices.Concat(typed, others), ""
	first := ""
	switch {
	case all != nil:
		first = all[0].ID
	case asks != nil:
		first = asks[0].ID
	default:
		return ""
	}
	for _, h := range all {
		if q := h.Quote(); q != "" {
			quotes += q + "\n"
		}
	}
	no := "\nTo say no to a question: `" + tree.SendBack + " " + strings.ReplaceAll(flat(first), "`", "") + "` and why.\n\n"
	for i, h := range typed {
		if out += h.Line() + "\n"; i == 0 && design != "" {
			out += "  Read it: " + design + "\n"
		}
	}
	if typed != nil {
		out += "\nTo say yes, with nothing else on the line:\n\n```\n" + tree.YesTo(typed) + "\n```\n"
		if len(typed) > 1 {
			out += "\nTo say yes to some of them only, leave the other names out.\n"
		}
		out += no
	}
	if others != nil || asks != nil {
		out += "### Closing also says yes to\n\n"
		for _, h := range others {
			out += h.Line() + "\n"
		}
		for _, c := range asks {
			out += "- **Check " + tree.Plain(c.ID) + "** (only you can say this): " + tree.Plain(cmp.Or(c.Text, c.Target, matchers(c))) + "\n"
		}
		if typed == nil {
			out += no
		}
	}
	return strings.TrimSpace(out) + "\n\n" + fold("The questions in the words of the brief", quotes)
}

// unshown says that the person's yes is all that will speak for the work.
func (p *page) unshown() string {
	if p.Gate != "human" && !p.Risk.Any() || slices.ContainsFunc(p.gate.Answers, func(a Answer) bool { return a.Fell }) {
		return ""
	}
	return "**No check shows that this work made a difference.**\n\n"
}

// asks are the checks that only a person can answer.
func (p *page) asks() (out []fact.Check) {
	for i, a := range p.gate.Answers {
		if a.Code == Yours && i < len(p.Checks) {
			out = append(out, p.Checks[i])
		}
	}
	return out
}

// reason is why a person decides, and not a program.
func (p *page) reason() string {
	out := ""
	if p.risks != nil {
		out = "**Risks: " + strings.ReplaceAll(strings.Join(p.risks, ", "), "-", " ") + ".**\n\n"
	}
	return part("Why it needs you", strings.TrimSpace(out+words(lead(flat(p.GateWhy)))))
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// lead is the first two sentences, or as much of them as is quickly read.
func lead(s string) string {
	const short = 320
	end, n := len(s), 0
	for i := range s {
		// a small letter goes on after a shortened word
		if n < 2 && strings.HasPrefix(s[i:], ". ") && (s[i+2] < 'a' || s[i+2] > 'z') {
			if n++; n == 1 || i < short {
				end = i + 1
			}
		}
	}
	return clip(s[:end], short*3/2)
}

// clip ends a text at a word.
func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	s = s[:limit]
	return strings.TrimRight(s[:max(strings.LastIndex(s, " "), 0)], " ,;:") + "…"
}

// results counts what passed, shows what did not, and folds the rest: on a phone a row is a
// quarter of a screen. The result stands before the long text, or a phone cuts it off.
func results(checks []fact.Check, answers []Answer) string {
	if len(checks) == 0 || len(answers) != len(checks) {
		return "**No answer is on record for every check.**"
	}
	last := slices.MaxFunc(answers, func(a, b Answer) int { return a.At.Compare(b.At) }).At
	when, passed, open, accepted := last.Format(day), []string(nil), []string(nil), 0
	var whys []string
	about := map[string][]string{}
	for i, a := range answers {
		row := "| " + cell(a.ID) + " | " + a.word()
		if !a.At.IsZero() && a.At.Format(day) != last.Format(day) {
			row += "<br>" + strings.ReplaceAll(a.At.Format(day), " ", "&nbsp;")
			when = last.Format(day) + " or the day in its row"
		}
		if a.Code == Yours {
			row += " | asked above |\n"
		} else {
			row += " | " + narrow(proves(checks[i])) + " |\n"
		}
		if a.Code == Passed {
			passed = append(passed, row)
			continue
		}
		if a.By != "" {
			accepted++
		}
		open = append(open, row)
		if why := a.reason(); why != "" {
			if about[why] == nil {
				whys = append(whys, why)
			}
			about[why] = append(about[why], cell(a.ID))
		}
	}
	table := func(rows []string) string {
		return "| # | Result | What it proves |\n|---|---|---|\n" + strings.Join(rows, "") + "\n"
	}
	if open == nil {
		all, few := fmt.Sprintf("All %d checks", len(checks)), []string{"The one check", "Both checks"}
		if len(checks) <= len(few) {
			all = few[len(checks)-1]
		}
		return "**" + all + " passed, on " + when + ".**\n\n" + fold("What was checked", table(passed))
	}
	out, others := fmt.Sprintf("**%d of %d checks passed.**", len(passed), len(checks)), " The others:"
	if passed == nil {
		out, others = fmt.Sprintf("**None of %d checks counts as passed.**", len(checks)), ""
	}
	if accepted > 0 {
		out += fmt.Sprintf(" A person accepted %d without that.", accepted)
	}
	if !last.IsZero() {
		out += " The runs are of " + when + "."
	}
	out += others + "\n\n" + table(open)
	for _, why := range whys {
		out += "- **" + strings.Join(about[why], ", ") + ":** " + why + "\n"
	}
	if passed == nil {
		return out
	}
	return out + "\n" + fold(fmt.Sprintf("The %d that passed", len(passed)), table(passed))
}

const day = "2 Jan 2006"

// word is the answer in the table.
func (a Answer) word() string {
	if a.Failed {
		return "**FAILED**"
	}
	switch a.Code {
	case NotRun:
		return "**NEVER RAN**, accepted by " + cell(a.By)
	case Unproven:
		return "pass, **NOT PROVEN**, accepted by " + cell(a.By)
	}
	word, ok := map[string]string{Passed: "pass", Yours: "**YOU SAY IT**", "check-held": "**HELD**", "blocked": "**BLOCKED**",
		"check-unknown": "**NOT CHECKED**", "check-not-run": "**NOT RUN**", "check-stale": "**OUT OF DATE**", "check-waits": "**WAITS FOR A BUILDER**"}[a.Code]
	if !ok {
		return "**DOES NOT COUNT**"
	}
	return word
}

// reason is what the word leaves out.
func (a Answer) reason() string {
	switch a.Code {
	case Yours, "check-fail", "check-held", "check-unknown", "check-not-run":
		return ""
	}
	return narrow(clip(a.Why, 200))
}

// counted: nothing but a person's word is missing.
func counted(answers []Answer) bool {
	return !slices.ContainsFunc(answers, func(a Answer) bool { return worth(a.Code) == 0 && a.Code != Yours })
}

// proves says in few words what a check shows: its own text, and its command when that says too little.
func proves(c fact.Check) string {
	var lines []string
	for l := range strings.Lines(strings.NewReplacer("**", "", "`", "", `\"`, `"`, `\|`, "|").Replace(c.Text)) {
		if l = strings.Trim(flat(l), " —:;"); l != "" {
			lines = append(lines, l)
		}
	}
	text := strings.Join(lines, "; ")
	if text == "" {
		text = matchers(c)
	}
	if cmd := flat(strings.ReplaceAll(cmp.Or(c.Run, c.Target), "`", "")); cmd != "" && len(text) < 30 {
		text = strings.TrimSuffix(clip(cmd, 90)+": "+text, ": ")
	}
	return clip(cmp.Or(text, "no text says what it proves"), 140)
}

// narrow writes plain text for a table that a phone can show: every character is only a character,
// and long names may go on in the next line.
func narrow(s string) string {
	const gap = "<wbr>"
	var b strings.Builder
	for i, w := range strings.Fields(tree.Visible(s)) {
		if i > 0 {
			b.WriteByte(' ')
		}
		rs := []rune(w)
		for j, r := range rs {
			b.WriteString(cell(string(r)))
			last := j == len(rs)-1
			switch {
			case last:
			case r == '@' || r == '#': // or the forge tells a person, or links an issue
				b.WriteString(gap)
			case len(rs) > 14 && (strings.ContainsRune("_/.-:=,", r) || !unicode.IsUpper(r) && unicode.IsUpper(rs[j+1])):
				b.WriteString(gap)
			}
		}
	}
	return b.String()
}

// fold hides a part until the reader asks for it. An empty part is not there.
func fold(name, s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return ""
	}
	return "<details>\n<summary>" + name + "</summary>\n\n" + s + "\n\n</details>\n\n"
}

// line is the approval as a comment, and what makes a close count for nothing.
func (p *page) line(typed bool) string {
	out := "`" + strings.TrimSpace("approve "+string(p.ID)+" delivery "+p.gate.HoldsDigest) + "`\n\n"
	if typed {
		out += "It does not answer the questions that need a comment of their own. The last answer to a question counts, and an edited yes does not.\n\n"
	}
	return out + "Closing counts when a person who may decide does it by hand, as completed. It does not count when this card was edited, when a line here says no, or when a person who may decide wrote here after the close or is not the one who closed. " +
		"When the brief, its checks, its questions or what was delivered changes, a new card takes the place of this one."
}

func decision(p *page) string {
	status, risks := string(p.State.Status), strings.Join(p.risks, ", ")
	var b strings.Builder
	fmt.Fprintf(&b, "## Situation\n\n**%s** has been **%s** and is awaiting a human decision. This decision does not accept the later Verify results or mark the brief `done`.\n\n", tree.Plain(p.Title), status)
	b.WriteString(quote("Why this needs your decision", p.GateWhy) + quote("Why this work exists", p.Why) + p.gateReason())
	fmt.Fprintf(&b, `## Options

### Option A: Sign off — accept the brief as-is

The brief proceeds through verification and eventually to `+"`done`"+`.

**Why we'd want it:** the proposed direction and documented risks are acceptable. Verification results require their own independent check and final acceptance.

**What it limits or costs:** signing off on a human-gated brief means accepting the risks (%s) the brief documents. Once accepted, the work enters the verification queue and moves toward irreversibility.

### Option B: Request changes

The brief is held at its current status (`+"`%s`"+`) until corrective work is done.

**Why we'd want it:** there are gaps in the implementation, evidence, or risk mitigation that need addressing before a human can sign off.

**What it limits or costs:** delays the brief and anything it unblocks. Each round trip adds latency to the delivery pipeline.

## What happens on each answer

| Answer | Effect |
|--------|--------|
| Option A (sign off) | Brief can proceed to verification; a verify-gate issue will be filed at `+"`verified`"+` for the final done-close |
| Option B (request changes) | Brief stays at `+"`%s`"+`; implementer addresses feedback and resubmits for review |
`, risks, status, status)
	if len(p.Unblocks) > 0 {
		fmt.Fprintf(&b, "\n**Blocked by this brief:** %s\n", tree.Plain(strings.Join(p.Unblocks, ", ")))
	}
	b.WriteString("\n## Links\n\n- " + p.briefLink() + "\n")
	if p.pulls != nil {
		b.WriteString("- **PR:** " + strings.Join(p.pulls, ", ") + "\n")
	}
	b.WriteString("\n")
	return fit(p.head(), []string{b.String(), part("Recorded results (Evidence)", p.evidence), part("Verify", p.verify)},
		"### Decider\n\nFor option A, copy these two lines into a comment, with nothing beside them:\n\n```text\napprove "+string(p.ID)+" design\n"+p.ruling+"\n```\n\n"+
			"For option B, begin a comment with `reject "+string(p.ID)+"` and say what has to change. Only a verified human account is honored, and closing this issue decides nothing.\n", p.link)
}

const (
	forgeLimit = 65536 // characters a forge accepts in an issue
	bodyLimit  = forgeLimit - 5536
)

// size counts as the forge does: a line end is two characters, and so is a rune beyond 16 bits.
func size(s string) (n int) {
	for _, r := range s {
		if n++; r == '\n' || r >= 0x10000 {
			n++
		}
	}
	return n
}

// fit cuts every section to one length, the greatest that makes the card fit. What identifies the
// card and what the reader must do are in head and tail, which are never cut.
func fit(head string, sections []string, tail, link string) string {
	at := func(limit int) string {
		var b strings.Builder
		b.WriteString(head)
		for _, s := range sections {
			b.WriteString(cut(s, limit, link))
		}
		return b.String() + tail
	}
	if whole := at(math.MaxInt); size(whole) <= bodyLimit {
		return whole
	}
	n := sort.Search(bodyLimit, func(i int) bool { return size(at(i)) > bodyLimit })
	return at(max(n-1, 0))
}

func cut(s string, limit int, link string) string {
	total := size(s)
	if total <= limit {
		return s
	}
	end, n := 0, 0
	for l := range strings.Lines(s) {
		if n += size(l); n > limit {
			break
		}
		end += len(l)
	}
	kept := s[:end]
	return kept + closers(kept) + fmt.Sprintf("\n\n> **Cut here:** this section was cut to %d of its %d characters to keep this issue under the forge's %d-character body limit. The full text is behind the links above, or in the brief at this commit: %s\n\n",
		size(kept), total, forgeLimit, link)
}

// closers ends the folds that the cut left open. They are the card's own: no text of a brief opens one.
func closers(kept string) string {
	return strings.Repeat("\n\n</details>", strings.Count(kept, "<details>")-strings.Count(kept, "</details>"))
}
