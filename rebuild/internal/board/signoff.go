package board

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The sign-off card: the issue a person closes to accept a finished human-gated brief, and the daily list of those still open.

const (
	bodyLimit = 65536 // what the forge takes
	bodyCap   = bodyLimit - 5536
	closeRoom = 64
)

// charWidth is how the forge counts a character against its limit.
func charWidth(r rune) int {
	if r == '\n' || r >= 0x10000 {
		return 2
	}
	return 1
}

func bodyLen(s string) (n int) {
	for _, r := range s {
		n += charWidth(r)
	}
	return n
}

// fitBody joins an issue body, cutting its longest sections evenly where it would not fit; link names the full text.
func fitBody(head string, sections []string, tail string, link func() string) string {
	whole := head + strings.Join(sections, "") + tail
	total := bodyLen(whole)
	if total <= bodyCap {
		return whole
	}
	full := link()
	notice := func(what string, kept, of int) string {
		return fmt.Sprintf("\n\n> %s %s was cut to %d of its %d characters to keep this issue under the forge's %d-character body limit. "+
			"The full text is in the brief at this commit: %s\n\n", "**Cut here:**", what, kept, of, bodyLimit, full)
	}
	sizes := make([]int, len(sections))
	for i, s := range sections {
		sizes[i] = bodyLen(s)
	}
	reserve := bodyLen(notice("this section", bodyCap, bodyCap*100)) + closeRoom
	level := evenShare(sizes, max(bodyCap-bodyLen(head)-bodyLen(tail)-len(sections)*reserve, 0))
	render := func() string {
		out := head
		for i, s := range sections {
			if sizes[i] > level {
				kept := cutLines(s, level)
				s = kept + closeMarks(kept) + notice("this section", bodyLen(kept), sizes[i])
			}
			out += s
		}
		return out + tail
	}
	out := render()
	for bodyLen(out) > bodyCap && level > 0 {
		level = max(level-(bodyLen(out)-bodyCap), 0)
		out = render()
	}
	if bodyLen(out) <= bodyCap {
		return out
	}
	floor := bodyLen(out[:strings.IndexByte(out, '\n')+1])
	for limit := max(bodyCap-bodyLen(notice("this issue body", bodyCap, total))-closeRoom, floor); ; {
		kept := cutLines(out, limit)
		said := notice("this issue body", bodyLen(kept), total)
		cut := kept + closeMarks(kept) + said
		over := bodyLen(cut) - bodyCap
		if over <= 0 {
			return cut
		}
		if limit <= floor {
			return kept + said
		}
		limit = max(limit-over, floor)
	}
}

// evenShare is the size above which sections are cut so that together they fit the room.
func evenShare(sizes []int, room int) int {
	sizes = slices.Sorted(slices.Values(sizes))
	for i, s := range sizes {
		if share := room / (len(sizes) - i); s > share {
			return share
		}
		room -= s
	}
	return room + 1
}

// cutLines is the start of s that fits, up to the end of a line where there is one.
func cutLines(s string, limit int) string {
	n, line := 0, 0
	for i, r := range s {
		if n += charWidth(r); n > limit {
			if line > 0 {
				return s[:line]
			}
			return s[:i]
		}
		if r == '\n' {
			line = i + 1
		}
	}
	return s
}

var (
	foldTags    = []string{"pre", "script", "style", "textarea", "details"}
	foldOpenRe  = regexp.MustCompile(`(?i)<(pre|script|style|textarea|details)(?:[\s/>]|$)`)
	foldCloseRe = regexp.MustCompile(`(?i)</(pre|script|style|textarea|details)\s*>`)
)

// closeMarks closes the fence, comment and tags that a cut left open.
func closeMarks(kept string) (out string) {
	var mark byte
	size, open := 0, map[string]int{}
	for line := range strings.SplitSeq(kept, "\n") {
		m, n, rest := fence(line)
		switch {
		case n < 3 && size == 0:
			for _, t := range foldOpenRe.FindAllStringSubmatch(line, -1) {
				open[strings.ToLower(t[1])]++
			}
			for _, t := range foldCloseRe.FindAllStringSubmatch(line, -1) {
				open[strings.ToLower(t[1])]--
			}
		case size == 0 && opensFence(line):
			mark, size = m, n
		case size > 0 && n >= 3 && m == mark && n >= size && strings.Trim(rest, " \t\r") == "":
			size = 0
		}
	}
	if size > 0 {
		out = "\n" + strings.Repeat(string(mark), size) + "\n"
	}
	if strings.LastIndex(kept, "<!--") > strings.LastIndex(kept, "-->") {
		out += "\n-->"
	}
	left := 16
	for _, tag := range foldTags {
		n := min(max(open[tag], 0), left)
		out += strings.Repeat("\n</"+tag+">", n)
		left -= n
	}
	return out
}

func gateMarker(brief string) string {
	if _, _, stream, num, ok := splitGlobalID(strings.TrimSpace(brief)); ok {
		brief = stream + "/" + num
	}
	return "<!-- verify-gate: " + strings.TrimSpace(brief) + " -->"
}

// unrunText are the Evidence rows nobody ran.
func unrunText(evidence string) string {
	text, _ := stripComments(evidence)
	var rows []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "|") && strings.Contains(strings.ToUpper(line), "UNRUN") {
			rows = append(rows, line)
		}
	}
	return strings.Join(rows, "\n")
}

// signoffBody is the card's text. Early means the brief is still at implemented, and closing takes it all the way.
func (v *View) signoffBody(c Card, card gateCard, early bool) string {
	bf, p := c.File, &page{}
	p.para("%s", gateMarker(bf.Brief))
	card.links(p)
	switch {
	case !early:
		p.para("## Human sign-off required — %s", bf.Brief)
	case bf.Risk["irreversible"] == "yes":
		p.para("## Human sign-off required (irreversible) — %s", bf.Brief)
	default:
		p.para("## Human sign-off required (verified-by-model at implemented) — %s", bf.Brief)
	}
	p.para("**%s**", bf.Title)
	if early {
		run := ""
		if date, runner := v.verifier(bf.Evidence); date != "" && runner != "" {
			run = " (Evidence: `" + date + " " + runner + "`)"
		}
		p.para("**Closing this issue advances `implemented → verified → done` in one step.** "+
			"The recorded model verify pass%s becomes the Verified stamp; the human closer becomes the Reviewed stamp.", run)
	}
	head := p.String()
	p = &page{}
	bf.whys(p, "Why you're being asked to sign off")
	if prs := bf.pulls(); prs != "" {
		p.para("**Implemented by:** %s", prs)
	}
	p.para("%s", v.briefLink(bf))
	sections := []string{p.String()}
	if rows, ok := v.settledRows(bf); ok && early {
		sections = append(sections, settledSummary(rows))
	}
	add := func(title, text string) {
		if text = strings.TrimSpace(text); text != "" {
			sections = append(sections, "### "+title+"\n\n"+text+"\n\n")
		}
	}
	add("Verify", bf.Verify)
	add("Recorded results (Evidence)", bf.Evidence)
	tail := &page{}
	if early {
		v.earlyTail(bf, tail, add)
	} else {
		tail.para("### Before you close")
		tail.line("- [ ] Verify results reproduce / acceptable\n- [ ] no unresolved findings against this brief\n- [ ] I accept this brief as done")
		tail.line("\nClosing this issue marks the brief `done` (Reviewed: `" + signer + "`). Only a human closer is honored.")
	}
	return fitBody(head, sections, tail.String(), func() string {
		rel, at := v.rel(bf.Path), v.git.line("rev-parse", "HEAD")
		if at == "" {
			at = "main"
		}
		return fmt.Sprintf("[%s](%s%s/blob/%s/%s)", rel, onGitHub, v.cfg.HomeRepo, at, rel)
	})
}

func (v *View) earlyTail(bf *BriefFile, p *page, add func(title, text string)) {
	unrun := unrunText(bf.Evidence)
	if unrun != "" {
		add("Deferred / UNRUN rows", "> Closing accepts these as deferred, or run them first:\n\n"+unrun)
	}
	costs, asksPrior := strings.TrimSpace(briefdoc.Section(bf.Body, "Trade-offs", true)), bf.riskGated()
	add("Trade-offs", costs)
	if costs == "" {
		p.para("### Trade-offs")
		p.para("%s", "> **TRADE-OFFS: not provided** — the brief has no `## Trade-offs` section. A gate:human card should carry a "+
			"\"Why we want it / What it limits\" analysis.")
	}
	if asksPrior {
		p.para("### Prior-state remediation")
		p.para("**Does this fix leave prior corrupted state that needs remediation?**")
		low := strings.ToLower(costs)
		if strings.Contains(low, "prior") || strings.Contains(low, "remediation") || strings.Contains(low, "corrupt") {
			p.para("(See Trade-offs section above for the prior-state assessment.)")
		} else {
			p.para("%s", strings.TrimSuffix("> **PRIOR-STATE: unassessed** — the `## Trade-offs` section does not address whether this fix leaves prior corrupted state. Every money-path gate card must answer this question (yes+what / no+why).\n\n", "\n\n"))
		}
	}
	p.para("### Before you close")
	p.line("- [ ] Model verify pass is acceptable (Evidence reviewed above)")
	if unrun != "" {
		p.line("- [ ] UNRUN/deferred rows accepted as-is, or run first")
	}
	p.line("- [ ] Trade-offs understood and accepted")
	if asksPrior {
		p.line("- [ ] Prior-state remediation assessed")
	}
	p.line("- [ ] I accept this brief as done (implemented → verified → done)")
	p.line("\nClosing this issue marks the brief `done` (Verified: model verifier; Reviewed: `" + signer + "`). Only a human closer is honored.")
}

// signoff is the card of a brief that waits for a person's sign-off and has none yet.
func (v *View) signoff(c Card, filed map[string]bool) (it gateIssue, ok bool) {
	marker, early := gateMarker(c.File.Brief), c.Row.Status == "implemented"
	if early {
		if _, _, _, err := runSpan(c.File.Evidence, true); !strictPass(c.File.Evidence) || err != nil {
			return it, false
		}
	} else if c.Row.Status != "verified" {
		return it, false
	}
	if filed[marker] {
		return it, false
	}
	held := len(v.refusals(c.File.Evidence, false)) > 0
	if early && v.heldUnanswered(c.File, c.File.Evidence) {
		return it, false
	}
	card := v.gateCard(c, cardAcceptance)
	it = newGateIssue(card, c, "verify-gate", marker, v.signoffBody(c, card, early))
	it.Adjudicate = held && !early
	return it, true
}

// VerifyIssues prints a sign-off card for each brief that waits for one and has none.
func (v *View) VerifyIssues(markers string) int {
	return v.gateIssues(markers, gateMarkerRe, func(c Card, filed map[string]bool) (gateIssue, bool) {
		return v.signoff(c, filed)
	})
}

type signoffRow struct {
	brief, title, status, age, evidence string
	at                                  time.Time
}

type signoffJSON struct {
	Date        string `json:"date"`
	State       string `json:"state"`
	Waiting     int    `json:"awaiting_count"`
	Implemented int    `json:"wip_implemented"`
	Verified    int    `json:"wip_verified"`
	Oldest      string `json:"oldest_age"`
	AgesKnown   bool   `json:"ages_known"`
}

// SignoffDigest prints what waits for a person's sign-off, longest first.
func (v *View) SignoffDigest() int {
	j := signoffJSON{Date: v.now.Format(time.DateOnly), State: "clear"}
	p := &page{}
	p.para("<!-- signoff-digest -->")
	p.para("## Human sign-off queue — %s", j.Date)
	show := func() int {
		if v.JSON {
			return emitIndented(j)
		}
		fmt.Print(p.String())
		return 0
	}
	if err := v.open(false); err != nil {
		j.State = "could-not-check"
		p.para("**could-not-check.** This digest could not read its inputs, so it is reporting **nothing** about the queue.")
		p.para("> %s", err)
		p.WriteString("An unreadable input and an empty queue are different facts. Treat this as UNKNOWN — briefs may well be waiting. Fix the read and re-run before drawing any conclusion from it.\n")
		show()
		return failed(1, err)
	}
	rows := v.signoffRows(&j)
	for _, r := range rows {
		switch r.status {
		case "implemented":
			j.Implemented++
		case "verified":
			j.Verified++
		}
	}
	if j.Waiting = len(rows); j.Waiting == 0 {
		p.WriteString("**Nothing is awaiting a human sign-off.** The brief set was read successfully and no brief is at the gate.\n\n")
		p.WriteString("_Membership is computed live from the same eligibility rule the per-brief cards use — there is no second list to fall out of date._\n")
		return show()
	}
	j.State = "awaiting"
	p.para("**%d brief(s) awaiting a human sign-off.**", len(rows))
	if !rows[0].at.IsZero() {
		j.Oldest = rows[0].age
	}
	switch {
	case !j.AgesKnown:
		p.WriteString("> **Ordering degraded: age could-not-check.** The status historian could not be read, so this digest **cannot claim oldest-first** — the rows below are in brief-id order and every age reads `—`. The LIST is still trustworthy; the ORDER is not.\n\n")
	case j.Oldest == "":
		p.WriteString("> **Ordering degraded: no age on record.** The status historian was read successfully but holds no transition for any brief below, so this digest **cannot claim oldest-first** — the rows are in brief-id order. The LIST is still trustworthy; the ORDER is not.\n\n")
	default:
		p.para("Oldest first — the top row has waited longest.")
	}
	p.table("#", "Brief", "Age at gate", "Status", "Title", "Evidence")
	for i, r := range rows {
		p.line("| %d | %s | %s | %s | %s | [Evidence](%s) |", i+1, r.brief, r.age, orDash(r.status), orDash(r.title), r.evidence)
	}
	p.para("%s", "\n_`—` in Age means the historian has no recorded transition into the brief's current status (a brief older than the log): "+
		"the age is UNKNOWN, not zero — those rows sort last rather than claiming to be oldest._")
	p.WriteString("_Surfacing only. This digest never closes, flips, or nudges anything; only a human's close advances a brief. Membership is the per-brief sign-off surface's own eligibility rule, called live — not a second copy of it._\n")
	return show()
}

func (v *View) signoffRows(j *signoffJSON) (rows []signoffRow) {
	entered := map[string]time.Time{}
	if _, err := os.Stat(v.path(historyFile)); err == nil {
		if _, err := v.statusMoves(); err == nil {
			j.AgesKnown = true
			entered, _ = v.waitingSince()
		}
	}
	v.collect(nil, func(c Card, filed map[string]bool) (it gateIssue, ok bool) {
		if it, ok = v.signoff(c, filed); !ok {
			return it, false
		}
		r := signoffRow{brief: c.File.Brief, title: c.File.Title, status: c.Row.Status, age: "—", at: entered[c.File.Brief], evidence: v.rel(c.File.Path) + "#evidence"}
		if v.cfg.HomeRepo != "" {
			r.evidence = onGitHub + v.cfg.HomeRepo + "/blob/main/" + r.evidence
		}
		if !r.at.IsZero() {
			r.age = renderAge(v.now.Sub(r.at))
		}
		rows = append(rows, r)
		return it, false
	})
	slices.SortStableFunc(rows, func(a, b signoffRow) int {
		switch {
		case a.at.IsZero() != b.at.IsZero():
			if a.at.IsZero() {
				return 1
			}
			return -1
		case !a.at.Equal(b.at):
			return a.at.Compare(b.at)
		}
		return strings.Compare(a.brief, b.brief)
	})
	return rows
}
