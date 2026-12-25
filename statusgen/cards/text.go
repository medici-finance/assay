package cards

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// quote is a labelled rationale, or nothing when the author gave none.
func quote(label, s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return ""
	}
	return "> **" + label + ":** " + s + "\n\n"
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
	return fmt.Sprintf("**Brief:** [%s](%s%s/blob/main/%s)", p.Name, gitHub, p.gate.Repository, p.Path)
}

func acceptance(p *page) string {
	early := p.State.Status == fact.Implemented
	head := p.head() + p.remarks()
	switch {
	case !early:
		head += "## Human sign-off required — " + p.Name + "\n\n**" + p.Title + "**\n\n"
	case p.Risk.Irreversible:
		head += "## Human sign-off required (irreversible) — " + p.Name + "\n\n**" + p.Title + "**\n\n"
	default:
		head += "## Human sign-off required (verified-by-model at implemented) — " + p.Name + "\n\n**" + p.Title + "**\n\n"
	}
	if r := p.State.LastRun; early {
		run := ""
		if !r.At.IsZero() {
			run = " (Evidence: `" + r.At.Format(time.DateOnly) + " " + who(r.By) + "`)"
		}
		head += "**Closing this issue advances `implemented → verified → done` in one step.** The recorded model verify pass" + run +
			" becomes the Verified stamp; the human closer becomes the Reviewed stamp.\n\n"
	}
	why := quote("Why you're being asked to sign off", p.GateWhy) + quote("Why this work exists", p.Why) + p.gateReason()
	if p.pulls != nil {
		why += "**Implemented by:** " + strings.Join(p.pulls, ", ") + "\n\n"
	}
	sections := []string{why + p.briefLink() + "\n\n", part("Verify", p.verify), part("Recorded results (Evidence)", p.evidence)}
	if !early {
		return fit(head, sections, "### Before you close\n\n- [ ] Verify results reproduce / acceptable\n- [ ] no unresolved findings against this brief\n"+p.ruled()+"- [ ] I accept this brief as done\n\n"+
			"Closing this issue marks the brief `done` and gives it the Reviewed stamp of a person. Only a human closer is honored.\n", p.link)
	}
	unrun := p.unrun()
	if unrun != "" {
		sections = append(sections, part("Deferred / UNRUN rows", "> Closing accepts these as deferred, or run them first:\n\n"+unrun))
	}
	tail := ""
	if sections = append(sections, part("Trade-offs", p.trades)); p.trades == "" {
		tail = part("Trade-offs", "> **TRADE-OFFS: not provided** — the brief has no `## Trade-offs` section. A gate:human card should carry a \"Why we want it / What it limits\" analysis.")
	}
	prior := "> **PRIOR-STATE: unassessed** — the `## Trade-offs` section does not address whether this fix leaves prior corrupted state. Every money-path gate card must answer this question (yes+what / no+why)."
	for _, w := range []string{"prior", "remediation", "corrupt"} {
		if strings.Contains(strings.ToLower(p.trades), w) {
			prior = "(See Trade-offs section above for the prior-state assessment.)"
		}
	}
	tail += part("Prior-state remediation", "**Does this fix leave prior corrupted state that needs remediation?**\n\n"+prior) +
		"### Before you close\n\n- [ ] Model verify pass is acceptable (Evidence reviewed above)\n"
	if unrun != "" {
		tail += "- [ ] UNRUN/deferred rows accepted as-is, or run first\n"
	}
	tail += p.ruled() + "- [ ] Trade-offs understood and accepted\n- [ ] Prior-state remediation assessed\n- [ ] I accept this brief as done (implemented → verified → done)\n\n" +
		"Closing this issue marks the brief `done`, Verified by a model verifier, and gives it the Reviewed stamp of a person. Only a human closer is honored.\n"
	return fit(head, sections, tail, p.link)
}

// remarks comes before any text of the brief and is never cut. The gate looks for these very lines.
func (p *page) remarks() string {
	const rules = "Closing this card as completed is the approval; closing it as not planned is not one. If somebody who may decide has written a comment here, closing alone " +
		"does not count: write the line instead. The card counts only as it was opened. When the brief, its checks, its open remarks or what was delivered changes, " +
		"closing it settles nothing, and a new card takes its place.\n\n"
	line := "`approve " + string(p.ID) + " delivery"
	hs := tree.OnCard(p.Holds)
	if len(hs) == 0 {
		return "**Closing this card approves the work.** The line that says the same in a comment: " + line + "`.\n\n" + rules
	}
	out := "### Open remarks: closing this card rules on them too\n\n**Closing this card approves the work and rules on every open remark listed here.** " +
		"None of them is settled, and one marked " + tree.HoldUnchecked + " was never checked.\n\n"
	for _, h := range hs {
		out += h.Line() + "\n"
	}
	return out + "\nThe line that says the same in a comment: " + line + " " + p.gate.HoldsDigest + "`.\n\n" + rules
}

func (p *page) ruled() string {
	if len(tree.OnCard(p.Holds)) == 0 {
		return ""
	}
	return "- [ ] I have read every open remark above and rule on them with this card\n"
}

// unrun lists the checks that nobody ran.
func (p *page) unrun() string {
	var out []string
	if p.Legacy != nil {
		for l := range strings.SplitSeq(p.evidence, "\n") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "|") && strings.Contains(strings.ToUpper(l), "UNRUN") {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	for _, c := range p.Checks {
		if p.State.Result[c.ID].Result == fact.Unknown {
			out = append(out, "- "+cell(c.ID))
		}
	}
	return strings.Join(out, "\n")
}

func decision(p *page) string {
	status, risks := string(p.State.Status), strings.Join(p.risks, ", ")
	var b strings.Builder
	fmt.Fprintf(&b, "## Situation\n\n**%s** has been **%s** and is awaiting a human decision. This decision does not accept the later Verify results or mark the brief `done`.\n\n", p.Title, status)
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
		fmt.Fprintf(&b, "\n**Blocked by this brief:** %s\n", strings.Join(p.Unblocks, ", "))
	}
	b.WriteString("\n## Links\n\n- " + p.briefLink() + "\n")
	if p.pulls != nil {
		b.WriteString("- **PR:** " + strings.Join(p.pulls, ", ") + "\n")
	}
	b.WriteString("\n")
	return fit(p.head(), []string{b.String(), part("Recorded results (Evidence)", p.evidence), part("Verify", p.verify)},
		"### Decider\n\nClose this issue with a comment stating the chosen option (A or B). Only a verified human account is honored.\n", p.link)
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
	return kept + closers(kept) + fmt.Sprintf("\n\n> **Cut here:** this section was cut to %d of its %d characters to keep this issue under the forge's %d-character body limit. The full text is in the brief at this commit: %s\n\n",
		size(kept), total, forgeLimit, link)
}

// closers ends what the cut left open and would hide the text below it.
func closers(kept string) (out string) {
	fence, tags := "", map[string]int{}
	hides := []string{"details", "pre", "script", "style", "textarea"}
	for l := range strings.Lines(kept) {
		t := strings.TrimSpace(l)
		mark := ""
		if t != "" && (t[0] == '`' || t[0] == '~') {
			mark = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
		}
		switch {
		case fence == "" && len(mark) >= 3:
			fence = mark
		case fence != "" && strings.HasPrefix(mark, fence) && t == mark:
			fence = ""
		case fence == "":
			for _, h := range hides {
				low := strings.ToLower(l)
				tags[h] += strings.Count(low, "<"+h) - strings.Count(low, "</"+h)
			}
		}
	}
	if fence != "" {
		out += "\n" + fence + "\n"
	}
	if strings.LastIndex(kept, "<!--") > strings.LastIndex(kept, "-->") {
		out += "\n-->"
	}
	for _, h := range hides {
		out += strings.Repeat("\n</"+h+">", min(max(tags[h], 0), 16))
	}
	return out
}
