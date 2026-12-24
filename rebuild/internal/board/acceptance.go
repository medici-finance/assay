package board

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// A closed brief may name the immutable commit that delivered it. Its acceptance is then judged by the Verify table as
// it stood before that delivery, so that nobody can widen the table afterwards.

// acceptancePlan is the Verify and Evidence a closed brief is judged by: its own, or what its delivery fixed.
type acceptancePlan struct {
	Verify, Evidence string
	Original         string            // the commit that fixed the Verify table, if one did
	Revisions        map[string]string // the later commit that a row stands on instead, by row
	Prospective      string            // the merge that recorded a table which has no history
	Controls         string            // the commit whose planted faults a table without a history was proven against
}

const (
	verificationTable = "Verification-Table:"
	transitionMark    = "Acceptance-Transition:"
	rebaselineMark    = "Re-Baseline:"
	coordinatorBrief  = "docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md"
)

var verifyRowIDRe = regexp.MustCompile(`^(?i)#?r?[0-9]+[a-z]?$`)

// markedLine is a live line that opens with a marker, outside comments and code.
type markedLine struct {
	text    string
	literal bool // no code span stood in it
}

func markers(stripped, marker string) (out []markedLine) {
	raw := strings.Split(stripped, "\n")
	for i, line := range strings.Split(withoutCode(stripped), "\n") {
		if strings.HasPrefix(line, marker) {
			out = append(out, markedLine{strings.TrimSpace(line), line == raw[i]})
		}
	}
	return out
}

func markedLines(evidence, marker string) (out []string) {
	stripped, _ := stripComments(evidence)
	for _, m := range markers(stripped, marker) {
		out = append(out, m.text)
	}
	return out
}

// acceptance resolves an immutable-delivery record; refusal is why it cannot be used.
func (v *View) acceptance(bf *BriefFile) (acceptancePlan, string) {
	type result struct {
		plan    acceptancePlan
		refusal string
	}
	r := once(v, "acceptance "+bf.Path+"\x00"+bf.Verify+"\x00"+bf.Evidence, func() result {
		plan, refusal := v.readAcceptance(bf)
		return result{plan, refusal}
	})
	return r.plan, r.refusal
}

func (v *View) readAcceptance(bf *BriefFile) (none acceptancePlan, refusal string) {
	stripped, _ := stripComments(bf.Evidence)
	found := markers(stripped, verificationTable)
	coordinator := isCoordinatorBrief(bf.Path)
	if len(found) == 0 {
		if coordinator && (strings.Contains(bf.Verify, declaredCheck) || strings.Contains(bf.Evidence, "VERIFY: PASS")) {
			return none, "protected table: coordinator requires its reviewed adoption"
		}
		if len(markers(stripped, transitionMark)) > 0 {
			return none, "protected table: acceptance transition requires immutable delivery provenance"
		}
		if len(markers(stripped, rebaselineMark)) > 0 {
			return none, "protected table: a Re-Baseline line requires immutable delivery provenance"
		}
		return acceptancePlan{Verify: bf.Verify, Evidence: bf.Evidence}, ""
	}
	run := bf.Evidence
	selected := len(verdictWords(strings.Split(stripped, "\n"))) > 0
	if selected {
		p, err := v.latestPass(bf.Evidence)
		if err != nil {
			return none, "protected table: " + err.Error()
		}
		run = p.text
		found = markers(run, verificationTable)
	}
	switch {
	case len(found) == 0:
		return none, "protected table: the current run has no Verification-Table marker"
	case len(found) > 1:
		return none, "protected table: multiple Verification-Table markers in the current run"
	case !found[0].literal:
		return none, "protected table: Verification-Table must be literal live text, without code spans"
	case strings.HasPrefix(found[0].text, adoptionMark) || strings.HasPrefix(found[0].text, controlsMark):
		if strings.Contains(run, transitionMark) || !selected || bf.Path == "" {
			return none, "protected table: adoption requires a single applicable run"
		}
		return v.adopted(bf, run, found[0].text)
	case coordinator && (strings.Contains(bf.Verify, declaredCheck) || strings.Contains(bf.Evidence, adoptionMark) || strings.Contains(bf.Evidence, controlsMark)):
		return none, "protected table: cannot substitute ordinary provenance for coordinator adoption"
	}
	plan, err := v.delivered(bf, run, found[0].text)
	if err != nil {
		return none, err.Error()
	}
	return plan, ""
}

func tableFault(format string, a ...any) error { return fmt.Errorf("protected table: "+format, a...) }

// coordinates are the commits a Verification-Table line names.
type coordinates struct{ delivery, base, original string }

func (v *View) delivered(bf *BriefFile, run, marker string) (plan acceptancePlan, err error) {
	var at coordinates
	f := strings.Fields(marker)
	if len(f) != 4 || !strings.HasPrefix(f[1], "delivery=") || !strings.HasPrefix(f[2], "base=") || !strings.HasPrefix(f[3], "original=") {
		return plan, errors.New("protected table: expected Verification-Table: delivery=<full-sha> base=<full-sha> original=<full-sha>")
	}
	at.delivery, at.base, at.original = f[1][len("delivery="):], f[2][len("base="):], f[3][len("original="):]
	if !objectIDRe.MatchString(at.delivery) || !objectIDRe.MatchString(at.base) || !objectIDRe.MatchString(at.original) || bf.Path == "" {
		return plan, errors.New("protected table: full object ids and the brief's repository path are required")
	}
	live, _ := stripComments(run)
	links, err := transitionLinks(live)
	if err != nil {
		return plan, err
	}
	parents, why := v.deliveryParents(at)
	if why != "" {
		return plan, tableFault("%s", why)
	}
	h := &tableHistory{v: v, bf: bf, rel: v.rel(bf.Path), delivery: at.delivery}
	baseline, err := h.table(at.base)
	if err != nil {
		return plan, tableFault("cannot read original baseline: %w", err)
	}
	if len(parents) == 2 {
		if onMain, err := h.table(parents[0]); err != nil || !sameRows(onMain, baseline) {
			return plan, tableFault("%s", "pre-delivery main acceptance differs from the divergence baseline; independent re-derivation is required")
		}
	}
	original, err := h.table(at.original)
	if err != nil {
		return plan, tableFault("cannot read original table: %w", err)
	}
	delivered, err := h.table(at.delivery)
	if err != nil {
		return plan, tableFault("cannot read delivered table: %w", err)
	}
	if !sameRows(original, baseline) {
		return plan, tableFault("%s", "original table differs from pre-delivery baseline; independent re-derivation is required")
	}
	from, chained := at, strings.Contains(run, transitionMark)
	if marks := markers(live, rebaselineMark); len(marks) > 0 {
		if len(marks) > 1 {
			return plan, rebaselineFault("one literal live Re-Baseline line is required")
		}
		r, err := readRebaseline(marks[0])
		if err == nil {
			baseline, err = h.rebaselined(r, live, at, chained)
		}
		if err != nil {
			return plan, err
		}
		delivered, from.delivery, plan.Original = baseline, r.commit, r.commit
	}
	if chained {
		if baseline, plan.Revisions, err = h.transition(live, from, baseline, delivered, links); err != nil {
			if len(links) == 0 {
				err = tableFault("%w", err)
			}
			return plan, err
		}
		delivered = bf.Verify
	}
	if strings.TrimSpace(bf.Verify) != strings.TrimSpace(delivered) {
		return plan, tableFault("%s", "current Verify section differs from immutable delivery")
	}
	if err := creditedRows(baseline, delivered, run); err != nil {
		return plan, err
	}
	plan.Verify, plan.Evidence = baseline, run
	if plan.Original == "" {
		plan.Original = at.original
	}
	return plan, nil
}

// creditedRows holds each original row to its first contract, and each row added since to a witness that claims nothing.
func creditedRows(baseline, delivered, run string) error {
	originals := compileRows(baseline)
	if len(originals) == 0 {
		return tableFault("original table has no acceptance rows")
	}
	rows := compileRows(delivered)
	now := map[string]VerifyRow{}
	for _, r := range rows {
		now[r.ID] = r
	}
	evidence := evidenceRows(run)
	for _, r := range originals {
		if got, ok := now[r.ID]; !ok || got.Class != r.Class {
			return tableFault("original row %s was removed, renumbered or had its class changed; restore its original acceptance contract", r.ID)
		}
		delete(now, r.ID)
	}
	for _, r := range originals {
		w := lastWitness(evidence[r.ID])
		if w == nil {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(w.cells[2]), "author-added") {
			return tableFault("original row %s cannot be reported author-added", r.ID)
		}
		if w.verdict != "pass" {
			continue
		}
		want := readExpect(r.Expect)
		if want.invalid {
			return tableFault("original row %s names a number too large to read (an exit code or a count floor), so the row cannot be decided and a pass witness cannot be credited", r.ID)
		}
		if want.undecided() {
			return tableFault("original row %s names its exit only in prose, so its owed exit is undecided and a pass witness cannot be credited", r.ID)
		}
		if m := exitCellRe.FindStringSubmatch(w.cells[2]); m[1] != strconv.Itoa(want.owed()) {
			return tableFault("original row %s witness exit contradicts the original Expect", r.ID)
		}
	}
	for _, r := range rows {
		if _, added := now[r.ID]; !added {
			continue
		}
		if w := lastWitness(evidence[r.ID]); w == nil || w.command != oneSpaced(r.Command) || w.verdict != "" ||
			!strings.HasPrefix(strings.TrimSpace(w.cells[2]), "author-added;") || !strings.HasSuffix(strings.TrimSpace(w.cells[2]), "no acceptance credit") {
			return tableFault("row %s requires its latest matching witness to say author-added; no acceptance credit", r.ID)
		}
	}
	return nil
}

func sameRow(a, b VerifyRow) bool {
	return a.ID == b.ID && a.Command == b.Command && a.CommandCell == b.CommandCell && a.Expect == b.Expect && a.Class == b.Class &&
		a.Classed == b.Classed && a.Shell == b.Shell && slices.Equal(a.Obligations, b.Obligations) && a.ProseLed == b.ProseLed && a.RiskText == b.RiskText
}

func sameRows(a, b string) bool { return slices.EqualFunc(compileRows(a), compileRows(b), sameRow) }

// tableHistory reads one brief's Verify table and version at past commits.
type tableHistory struct {
	v             *View
	bf            *BriefFile
	rel, delivery string
}

func (h *tableHistory) blob(rev string) ([]byte, error) {
	raw, err := h.v.strict().show(rev, "./"+h.rel)
	if err != nil {
		return nil, errors.New("exit status 128")
	}
	return raw, nil
}

func (h *tableHistory) table(rev string) (string, error) {
	raw, err := h.blob(rev)
	if err != nil {
		return "", err
	}
	section := briefdoc.Section(briefBody(string(raw)), "Verify", true)
	if why := openComment(section, ""); why != "" {
		return "", errors.New(why)
	}
	if len(unplacedRows(section)) > 0 {
		return "", errors.New("unplaced Verify rows")
	}
	seen := map[string]bool{}
	for _, r := range compileRows(section) {
		if seen[r.ID] {
			return "", fmt.Errorf("duplicate Verify row %s", r.ID)
		}
		seen[r.ID] = true
	}
	return section, nil
}

// unplacedRows describes what a section holds that no Command column accounts for.
func unplacedRows(section string) (out []string) {
	command, first := -1, ""
	for raw := range strings.SplitSeq(section+"\n", "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			if command < 0 && first != "" {
				cells := briefdoc.SplitRowEscaped(first)
				if slices.ContainsFunc(cells, func(c string) bool { return in(lower(c), "expect", "expected") }) || verifyRowIDRe.MatchString(lower(cells[0])) {
					out = append(out, "a table that looks like Verify rows but whose header names no `Command` column ("+truncate(first, 60)+")")
				}
			}
			command, first = -1, ""
			continue
		}
		if isRuleLine(line) {
			continue
		}
		cells := briefdoc.SplitRowEscaped(line)
		if command >= 0 {
			if command >= len(cells) {
				out = append(out, "a table row with no `Command` cell ("+truncate(line, 60)+")")
			}
			continue
		}
		if first == "" {
			first = line
		}
		for i, c := range cells {
			if lower(c) == "command" {
				command = i
			}
		}
	}
	return out
}

// deliveryParents checks that a delivery stands on HEAD's own line and that base and original are where it began.
func (v *View) deliveryParents(at coordinates) (parents []string, why string) {
	head := v.strict().line("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if !objectIDRe.MatchString(head) {
		return nil, "cannot resolve HEAD as an immutable commit"
	}
	if !v.isAncestor(at.delivery, head) {
		return nil, "delivery is absent or not an ancestor of HEAD"
	}
	c := v.strict().commit(at.delivery)
	if c == nil {
		return nil, "cannot read delivery parents"
	}
	expected := ""
	switch len(c.parents) {
	case 1:
		expected = c.parents[0]
	case 2:
		if expected = v.onlyBase(c.parents[0], c.parents[1]); expected == "" {
			return nil, "delivery has no unique merge base"
		}
	default:
		return nil, "delivery must have one parent (squash) or two parents (merge)"
	}
	if !v.firstParentOf(head, at.delivery) {
		return nil, "delivery is not on the observed HEAD's first-parent chain; record the actual mainline delivery and re-derive its baseline"
	}
	if at.base != expected || !v.isAncestor(at.original, at.base) {
		return nil, "base is not the exact delivery baseline, or original is not its ancestor"
	}
	return c.parents, ""
}

// onlyBase is the one merge base of two commits, or "".
func (v *View) onlyBase(a, b string) string {
	if bases := strings.Fields(v.strict().line("merge-base", "--all", "--end-of-options", a, b)); len(bases) == 1 {
		return bases[0]
	}
	return ""
}

func (v *View) isAncestor(a, b string) bool { return v.onlyBase(a, b) == a }

// firstParentOf is whether a commit is on the first-parent line that ends at tip.
func (v *View) firstParentOf(tip, id string) bool { return slices.Contains(v.firstParents(tip), id) }

// firstParents is that line, newest first.
func (v *View) firstParents(tip string) []string {
	return once(v, "first parents "+tip, func() (line []string) {
		for c := v.strict().commit(tip); c != nil; c = v.strict().commit(c.parents[0]) {
			if line = append(line, c.id); len(c.parents) == 0 {
				break
			}
		}
		return line
	})
}
