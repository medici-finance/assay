package board

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

var (
	exitCellRe    = regexp.MustCompile(`exit=(-|\d+)`)
	outputCellRe  = regexp.MustCompile(`sha256:[0-9a-f]{6,64}`)
	witnessTreeRe = regexp.MustCompile(`@\s*([^\s(]+)`)
	verdictRe     = regexp.MustCompile(`\b(could-not-run|pass|fail)\b`)
)

// witness is an Evidence row the runner wrote: what it ran and what came of it.
type witness struct {
	command, verdict string
	cells            []string
}

func (r EvidenceRow) witness() *witness {
	cells := briefdoc.SplitRowEscaped(strings.TrimSpace(r.Text))
	if len(cells) < 6 || !exitCellRe.MatchString(cells[2]) || !outputCellRe.MatchString(cells[3]) {
		return nil
	}
	return &witness{oneSpaced(briefdoc.CodeSpan(cells[1])), verdictRe.FindString(cells[2]), cells}
}

// tree is the revision the runner's cell says the row ran on.
func (w *witness) tree() string {
	if m := witnessTreeRe.FindStringSubmatch(w.cells[5]); m != nil {
		return m[1]
	}
	return ""
}

func oneSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }

// witnessed pairs a closed brief's Verify rows with the latest witness of each, nil where there is none.
type witnessed struct {
	*artifacts
	stream string
	num    string
	status string
	rows   []VerifyRow
	last   []*witness
}

func (v *View) witnessed(s *Stream) (out []witnessed) {
	return once(v, "witnessed "+s.Name, func() (out []witnessed) {
		for _, b := range s.Briefs {
			a := v.artifacts(s, b.Num)
			if a == nil || !settled(b.Status) {
				continue
			}
			w := witnessed{artifacts: a, stream: s.Name, num: b.Num, status: b.Status, rows: compileRows(a.verify)}
			evidence := evidenceRows(a.evidence)
			for _, row := range w.rows {
				var last *witness
				for _, e := range evidence[row.ID] {
					if found := e.witness(); found != nil {
						last = found
					}
				}
				w.last = append(w.last, last)
			}
			out = append(out, w)
		}
		return out
	})
}

// missing are the rows no run ever recorded.
func (w *witnessed) missing() (ids []string) {
	for i, row := range w.rows {
		if w.last[i] == nil {
			ids = append(ids, "#"+row.ID)
		}
	}
	return ids
}

// failing are the rows whose latest run of the present command failed.
func (w *witnessed) failing() (ids []string) {
	for i, row := range w.rows {
		if last := w.last[i]; last != nil && last.command == oneSpaced(row.Command) && last.verdict == "fail" {
			if strings.Contains(last.cells[2], "rule51=") {
				gap("rule-51 stamps")
			}
			ids = append(ids, "#"+row.ID)
		}
	}
	return ids
}

func unwitnessed(v *View) (r report) {
	for _, s := range v.checked {
		var offenders []string
		first := ""
		for _, w := range v.witnessed(s) {
			if n := len(w.missing()); n > 0 {
				if first == "" {
					first = v.rel(w.path)
				}
				offenders = append(offenders, fmt.Sprintf("%s (%s, %d of %d rows)", w.num, w.status, n, len(w.rows)))
			}
		}
		if len(offenders) > 0 {
			r.note("%s: %d closed brief(s) carry Verify rows with no EXECUTION WITNESS in Evidence — %s. These rows lack structured run records; narrative Evidence may still describe verification. Absence alone establishes neither non-execution nor closure age. New closures are gated separately. Preserve historical Evidence; never fabricate past witnesses. When independent re-verification is appropriate, `statusgen verifyrun --brief %s` records a NEW run", s.Name, len(offenders), strings.Join(offenders, ", "), first)
		}
	}
	return r.sorted()
}

// closingGate walks the closed briefs of the checked streams, telling whether each was closed on this branch.
func (v *View) closingGate(visit func(w witnessed, id string, here, known bool)) {
	_, known := v.closedAt(v.git.mergeBase(remoteMain))
	for _, s := range v.checked {
		for _, w := range v.witnessed(s) {
			visit(w, s.Name+"/brief-"+w.num, known && !v.wasClosed(s.Name+"/"+w.num), known)
		}
	}
}

func contradicted(v *View) (r report) {
	degraded := false
	v.closingGate(func(w witnessed, id string, here, known bool) {
		failing := strings.Join(w.failing(), ", ")
		switch {
		case failing == "":
		case here:
			r.prob("%s: cannot close as %s — the brief's own Evidence carries an EXECUTION WITNESS recording a FAILURE for Verify row(s) %s, so the cell contradicts the record it rests on. Either fix the work and re-run `statusgen verifyrun --brief %s` (runs APPEND; the red run stays), or set the Status cell to `implemented` — `verified` is derived from the witness, not asserted (brief-rule 30)", id, w.status, failing, v.rel(w.path))
		default:
			degraded = degraded || !known
			r.note("%s: %s over Verify row(s) %s whose EXECUTION WITNESS records a failure — pre-existing closure, grandfathered to a NOTICE. The cell is derived from the witness: it reads `implemented` until the row passes again, and the re-baseline belongs in the PR that turned it red (brief-rule 31)", id, w.status, failing)
		}
	})
	if degraded {
		r.note("%s", "witness `done`-gate is running degraded: origin/main could not be resolved, so no brief can be shown to have been closed on THIS branch and every contradicted cell is grandfathered to a NOTICE. If this is CI, fetch origin/main before the lint step")
	}
	return r.sorted()
}

func closedUnwitnessed(v *View) (r report) {
	degraded := false
	v.closingGate(func(w witnessed, id string, here, known bool) {
		if missing := w.missing(); here && len(missing) > 0 {
			r.prob("%s: cannot close as %s — this branch's own closure carries no EXECUTION WITNESS in Evidence for Verify row(s) %s. Run `statusgen verifyrun --brief %s` and commit the resulting witness table before closing, or set the Status cell back to `implemented` — a NEW closure must carry the witness it asserts", id, w.status, strings.Join(missing, ", "), v.rel(w.path))
		} else {
			degraded = degraded || !known && len(missing) > 0
		}
	})
	if degraded {
		r.note("%s", "witness-absence `done`-gate is running degraded: origin/main could not be resolved, so no brief can be shown to have been closed on THIS branch and every unwitnessed closure is grandfathered to the per-stream NOTICE (witnessNotices). If this is CI, fetch origin/main before the lint step")
	}
	return r.sorted()
}

// failFirst holds the risk-bearing rows of a brief closed on this branch to a run that failed without the change.
func failFirst(v *View) (r report) {
	degraded := false
	v.closingGate(func(w witnessed, id string, here, known bool) {
		if here && (len(w.rows) > 0 || strings.Contains(w.verify, "|")) {
			gap("fail-first records of a brief closed on this branch")
		}
		if known || degraded {
			return
		}
		plan, refusal := v.acceptance(&BriefFile{Path: w.path, Verify: w.verify, Evidence: w.evidence})
		degraded = refusal == "" && slices.ContainsFunc(compileRows(plan.Verify), func(row VerifyRow) bool { return w.risky || liveRowRe.MatchString(row.RiskText) })
	})
	if degraded {
		r.note("%s", "fail-first `done`-gate is running degraded: origin/main could not be resolved, so no brief can be shown to have been closed on THIS branch and no risk-bearing row is held to a fail-first witness. If this is CI, fetch origin/main before the lint step")
	}
	return r.sorted()
}

// scopedClosure holds a closure that cites an immutable delivery to that delivery's own table.
func scopedClosure(v *View) (r report) {
	for _, s := range v.checked {
		for _, w := range v.witnessed(s) {
			if !strings.Contains(w.evidence, verificationTable) && !strings.Contains(w.evidence, transitionMark) && !strings.Contains(w.evidence, rebaselineMark) {
				continue
			}
			id := s.Name + "/" + w.num
			refusal, open := openComment(w.verify, w.evidence), []string(nil)
			if refusal == "" {
				var plan acceptancePlan
				if plan, refusal = v.acceptance(&BriefFile{Path: w.path, Verify: w.verify, Evidence: w.evidence}); refusal == "" {
					open = plan.open()
				}
			}
			if refusal != "" {
				if _, unbound := v.cfg.actors(); unbound != "" && strings.HasSuffix(refusal, "provenance: "+unbound) {
					gap("fork scoping of deliveries no verifier can vouch for")
				}
				r.prob("%s: %s", id, refusal)
			}
			for _, row := range open {
				r.prob("%s: protected acceptance row %s", id, row)
			}
		}
	}
	return r
}

// open are the rows of the plan that no credited passing run stands behind, each with its state.
func (p acceptancePlan) open() (out []string) {
	evidence := evidenceRows(p.Evidence)
	for _, r := range compileRows(p.Verify) {
		w, state := lastWitness(evidence[r.ID]), "could-not-run"
		switch {
		case w == nil || w.command != oneSpaced(r.Command) || !in(w.verdict, "pass", "fail"):
		case w.verdict == "fail" && strings.Contains(w.cells[2], "rule51="):
			gap("rule-51 stamps")
		case strings.Contains(lower(r.Expect), "holds rule"):
			gap("rows that cite a standing rule")
		case w.verdict == "fail" || r.ProseLed == "":
			if state = w.verdict; state == "pass" {
				continue
			}
		}
		out = append(out, r.ID+": "+state)
	}
	return out
}

func phantomRows(v *View) (r report) {
	for _, s := range v.checked {
		entries, err := v.readDir(s.Dir)
		if err != nil {
			r.note("%s: could not read stream directory to check for phantom README rows (%v) — reverse-orphan lint could-not-check", s.Name, err)
			continue
		}
		have := map[string]bool{}
		for _, e := range entries {
			if num, ok := briefNum(e.Name()); ok && !e.IsDir() {
				have[num] = true
			}
		}
		for _, b := range s.Briefs {
			if len(have) > 0 && b.Schema != placeholderV1 && !have[b.Num] {
				r.prob("%s: README brief row %q has no brief-%s[-slug].md file behind it — a phantom row conjures a brief that does not exist (reverse-orphan: the reverse of the file→row check). Add the brief file, or remove the row.", s.Name, b.Num, b.Num)
			}
		}
	}
	return r.sorted()
}

func privateStreams(v *View) (r report) {
	for _, s := range v.checked {
		if strings.HasSuffix(s.Dir, "-private") {
			gap("the publication manifest of a private stream")
		}
	}
	return r
}
