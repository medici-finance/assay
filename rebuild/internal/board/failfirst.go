package board

import (
	"regexp"
	"slices"
	"strings"
)

// A risk-bearing row proves something only if it failed on the tree without the change. A closure must show that run.

var (
	baseCellRe     = regexp.MustCompile(`\bbase=([0-9a-f]{7,40}|-)\s+(red|green|absent|unproven|not-selected)\b(?:\s+rc=(-|\d+))?(?:\s*·\s*head=([^\s|]+))?`)
	baseOutputRe   = regexp.MustCompile(`\soutput=(sha256:[0-9a-f]{64}) log=(row-[0-9]{6}\.log)$`)
	deliveringRe   = regexp.MustCompile(`·\s*delivering=([0-9a-f]{7,40})(?:\s|$)`)
	commitPrefixRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
)

// baseRun is what a row did on the tree without the change: red, green, absent or unproven.
type baseRun struct{ base, state, head, delivering string }

// withoutChange reads the row's latest run; "stale" when the row has changed since, "missing" when it names no base.
func withoutChange(rows []EvidenceRow, command string) (b baseRun, gap string) {
	w := lastWitness(rows)
	switch {
	case w == nil:
		return b, "missing"
	case w.command != oneSpaced(command):
		return b, "stale"
	case len(w.cells) < 7:
		return b, "missing"
	}
	cell := w.cells[6]
	m := baseCellRe.FindStringSubmatch(cell)
	if m == nil || m[2] == "not-selected" {
		return b, "missing"
	}
	b = baseRun{base: strings.TrimPrefix(m[1], "-"), state: m[2], head: m[4]}
	ran := in(b.state, "red", "green")
	outputs, logs, names := strings.Count(cell, "output="), strings.Count(cell, "log="), strings.Count(cell, "delivering=")
	if outputs+logs > 0 && (!ran || outputs != 1 || logs != 1 || !baseOutputRe.MatchString(strings.TrimSpace(cell))) {
		return baseRun{}, "missing"
	}
	if names > 0 {
		d := deliveringRe.FindStringSubmatch(cell)
		if d == nil || names != 1 || !ran && b.state != "absent" {
			return baseRun{}, "missing"
		}
		b.delivering = d[1]
	}
	return b, ""
}

func failFirst(v *View) (r report) {
	degraded := false
	v.closingGate(func(w witnessed, id string, here, known bool) {
		if known && !here || degraded && !known {
			return
		}
		plan, refusal := v.acceptance(&BriefFile{Path: w.path, Verify: w.verify, Evidence: w.evidence})
		if refusal != "" {
			return
		}
		rows := compileRows(plan.Verify)
		if known {
			v.shownFailing(&r, w, id, plan, rows)
			return
		}
		degraded = slices.ContainsFunc(rows, w.risksRow)
	})
	if degraded {
		r.note("%s", "fail-first `done`-gate is running degraded: origin/main could not be resolved, so no brief can be shown to have been closed on THIS branch and no risk-bearing row is held to a fail-first witness. If this is CI, fetch origin/main before the lint step")
	}
	return r.sorted()
}

func (w witnessed) risksRow(row VerifyRow) bool {
	return w.risky || liveRowRe.MatchString(row.RiskText)
}

// shownFailing holds each risk-bearing row of a brief closed on this branch to a run that failed without the change.
func (v *View) shownFailing(r *report, w witnessed, id string, plan acceptancePlan, rows []VerifyRow) {
	for _, u := range unplacedRows(plan.Verify) {
		r.prob("%s: cannot close as %s — the Verify section holds %s that `statusgen verifyrun` cannot place, so it is never run, witnessed or held to a fail-first record. Give the table a `Command` column (and a Command cell on every row)", id, w.status, u)
	}
	other, unbound, remedy := v.crossBase(w.path, w.evidence)
	evidence, rel := evidenceRows(plan.Evidence), v.rel(w.path)
	for _, row := range rows {
		b, missing := withoutChange(evidence[row.ID], row.Command)
		if !w.risksRow(row) {
			if missing == "" && b.state == "green" {
				r.note("%s: Verify row #%s is non-discriminating — green at base %s and at head; it is not risk-bearing, so this is an audit NOTICE, not a closure block", id, row.ID, b.base)
			}
			continue
		}
		switch {
		case missing == "stale":
			r.prob("%s: cannot close as %s — risk-bearing Verify row #%s: its latest witness records a different command than the row now carries, so any fail-first record before it is about an earlier command. Re-run `statusgen verifyrun --fail-first --brief %s` and commit the witness table (its Base cell) before closing", id, w.status, row.ID, rel)
			continue
		case missing != "":
			r.prob("%s: cannot close as %s — risk-bearing Verify row #%s has no fail-first witness: its latest witness carries no Base cell, so nothing shows it reds without the change. Run `statusgen verifyrun --fail-first --brief %s` and commit the witness table (its Base cell) before closing", id, w.status, row.ID, rel)
			continue
		case b.state == "unproven" && plan.Controls != "" && slices.Contains(unprovable, row.ID):
			continue
		case b.state == "unproven":
			r.prob("%s: cannot close as %s — risk-bearing Verify row #%s could not run at base %s, so it was never shown to fail. Make the row runnable on the base tree, or re-author it, and re-run `statusgen verifyrun --fail-first`", id, w.status, row.ID, b.base)
			continue
		}
		if other != nil || unbound != "" {
			why := unbound
			if other != nil {
				why = other.holds(b.base)
			}
			if why != "" {
				r.prob("%s: cannot close as %s — risk-bearing Verify row #%s: its fail-first base comes from a cross-repository run and is not shown to be the deliverable merge-base exactly (base %s: %s), so its %s is not shown to be about the tree without this change. %s", id, w.status, row.ID, b.base, why, b.state, remedy)
				continue
			}
		}
		stray, unheld := "", ""
		if other == nil {
			stray, unheld = v.baseFault(rel, b)
		}
		switch {
		case stray != "":
			r.prob("%s: cannot close as %s — risk-bearing Verify row #%s: its fail-first base is neither the merge-base nor the parent of a delivering commit on the default branch's history (base %s: %s), so its %s is not about the tree without this change. Re-run `statusgen verifyrun --fail-first` (default base before merge; after merge, --delivering-commit <the commit that delivered the change>)", id, w.status, row.ID, b.base, stray, b.state)
		case unheld != "":
			r.prob("%s: cannot close as %s — risk-bearing Verify row #%s: its fail-first base %s is not about this change (%s). Re-run `statusgen verifyrun --fail-first` (default base before merge; after merge, --delivering-commit <the commit that delivered the change>)", id, w.status, row.ID, b.base, unheld)
		case b.state == "green":
			r.prob("%s: cannot close as %s — risk-bearing Verify row #%s is non-discriminating: green at base %s and at head, so it passes with or without the change. Strengthen the row until it reds on the base (docs/verify-row-strength.md), then re-run `statusgen verifyrun --fail-first`", id, w.status, row.ID, b.base)
		}
	}
}

// baseFault says why a base is not the tree just before the change (stray), or did not hold the brief yet (unheld).
func (v *View) baseFault(rel string, b baseRun) (stray, unheld string) {
	if ranOn, _, _ := strings.Cut(b.head, "+"); commitPrefixRe.MatchString(b.base) && commitPrefixRe.MatchString(ranOn) &&
		(strings.HasPrefix(ranOn, b.base) || strings.HasPrefix(b.base, ranOn)) {
		return "the base is the head the row ran on (" + short12(b.base) + "), so a red there is not a red without the change; after a merge the merge-base is HEAD itself, so pass --delivering-commit <the commit that delivered the change>", ""
	}
	fork := v.onlyBase("HEAD", remoteMain)
	holds := func(rev string) bool { _, err := v.strict().run("cat-file", "-e", rev+":"+rel); return err == nil }
	if b.delivering == "" {
		base, why := v.recordedCommit(b.base)
		switch {
		case fork == "":
			return "the merge-base of HEAD and origin/main could not be resolved", ""
		case why != "":
			return why, ""
		case base != fork:
			return "it is not the merge-base of HEAD and origin/main, and the witness records no delivering commit; an older base is accepted only as the parent of a recorded --delivering-commit", ""
		case rel != "" && holds(fork) && !holds(base):
			return "", "the base predates the brief: it does not hold " + rel + ", which the merge-base does, so the Verify rows did not exist on that tree and a red there is not about this change (use the default base, or --delivering-commit <the commit that delivered the change>)"
		}
		return "", ""
	}
	d, why := v.recordedCommit(b.delivering)
	parent := ""
	if why == "" {
		parent, why = v.parentOf(d)
	}
	if why != "" {
		return "the delivering commit " + b.delivering + " is refused: " + why, ""
	}
	base, why := v.recordedCommit(b.base)
	if why == "" && base != parent {
		why = "its first parent is " + short12(parent)
	}
	if why != "" {
		return "it is not the parent of the delivering commit " + short12(d) + " (" + why + ")", ""
	}
	if fork == "" {
		why = "the merge-base of HEAD and origin/main could not be resolved"
	} else if !v.isAncestor(d, fork) {
		why = "it is not the merge-base of HEAD and origin/main, nor an ancestor of it (HEAD's own commit, a commit of this branch, or a sibling tree)"
	}
	if why != "" {
		return "the delivering commit " + short12(d) + " is refused: " + why + "; a delivering commit must be on the default branch's history, not only on HEAD's", ""
	}
	if rel == "" {
		return "", "the brief path does not resolve under this clone, so neither the base nor the delivering commit can be shown to hold it"
	}
	if !holds(parent) && !holds(d) {
		return "", "neither the base nor the delivering commit " + short12(d) + " holds " + rel + ", so the Verify rows did not exist on either tree and a red there is not about this change (name the commit that delivered the change, after the brief existed)"
	}
	return "", ""
}

// parentOf is the tree a delivering commit found, or why it is not one.
func (v *View) parentOf(d string) (parent, why string) {
	if why := alteredGit(); why != "" {
		return "", "it cannot be read through the library read path (" + why + ")" + unsetGit()
	}
	head := v.strict().line("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	switch c := v.strict().commit(d); {
	case head == "":
		return "", "HEAD could not be resolved"
	case !v.isAncestor(d, head):
		return "", "it is not HEAD or an ancestor of HEAD (a commit of another branch, or a sibling tree)"
	case len(c.parents) == 0:
		return "", "it has no parent (the repository's root commit), so no base is the tree without it"
	default:
		return c.parents[0], ""
	}
}

func (v *View) recordedCommit(id string) (full, why string) {
	if !commitPrefixRe.MatchString(id) && !objectIDRe.MatchString(id) {
		return "", "it is not a commit id"
	}
	if full = v.strict().line("rev-parse", "--verify", "--quiet", id+"^{commit}"); !objectIDRe.MatchString(full) {
		return "", "it names no commit in this clone"
	}
	return full, ""
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
