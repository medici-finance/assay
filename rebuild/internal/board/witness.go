package board

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"gopkg.in/yaml.v3"
)

var (
	exitCellRe    = regexp.MustCompile(`exit=(-|\d+)`)
	outputCellRe  = regexp.MustCompile(`sha256:[0-9a-f]{6,64}`)
	witnessTreeRe = regexp.MustCompile(`@\s*([^\s(]+)`)
	verdictRe     = regexp.MustCompile(`\b(could-not-run|pass|fail)\b`)
)

// witness is an Evidence row the runner wrote: what it ran and what came of it.
type witness struct {
	command, verdict, text string
	cells                  []string
}

func (r EvidenceRow) witness() *witness {
	cells := briefdoc.SplitRowEscaped(strings.TrimSpace(r.Text))
	if len(cells) < 6 || !exitCellRe.MatchString(cells[2]) || !outputCellRe.MatchString(cells[3]) {
		return nil
	}
	return &witness{oneSpaced(briefdoc.CodeSpan(cells[1])), verdictRe.FindString(cells[2]), strings.TrimSpace(r.Text), cells}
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
			if last.cleanOnForge(row) {
				continue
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

// scopedClosure holds a closure that cites an immutable delivery to that delivery's own table.
func scopedClosure(v *View) (r report) {
	unscoped := ""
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
				if untouched, why := v.untouchedOnFork(s, w.num, refusal); untouched {
					r.note("%s: %s"+" — could-not-check on a fork pull request run, which is not given the repository's verifier binding. This pull request does not touch the brief or its Briefs-table row, so it is a NOTICE here, not a pass; same-repository and main runs still judge it", id, refusal)
					continue
				} else if why != "" {
					unscoped = why
				}
				r.prob("%s: %s", id, refusal)
			}
			for _, row := range open {
				r.prob("%s: protected acceptance row %s", id, row)
			}
		}
	}
	if unscoped != "" {
		r.note("protected table: fork pull request scoping could-not-check (%s) — every unbound-verifier refusal stays a PROBLEM", unscoped)
	}
	return r
}

// open are the rows of the plan that no credited passing run stands behind, each with its state.
func (p acceptancePlan) open() (out []string) {
	for _, r := range p.states("") {
		if !r.settled() {
			out = append(out, r.id+": "+r.state)
		}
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

const publicationManifest = "docs/publication-manifest.yaml"

func privateStreams(v *View) (r report) {
	var private []*Stream
	for _, s := range v.checked {
		if strings.HasSuffix(s.Dir, "-private") {
			private = append(private, s)
		}
	}
	if len(private) == 0 {
		return r
	}
	var manifest struct {
		Rows []struct {
			Path        string `yaml:"path"`
			Disposition string `yaml:"disposition"`
		} `yaml:"rows"`
	}
	raw, err := v.read(v.path(publicationManifest))
	missing := os.IsNotExist(err)
	if err == nil {
		err = yaml.Unmarshal(raw, &manifest)
	}
	for _, s := range private {
		at := v.rel(s.Dir) + "/"
		var path, disposition string
		for _, row := range manifest.Rows {
			p := strings.TrimSpace(row.Path)
			if (p == at || strings.HasSuffix(p, "/") && strings.HasPrefix(at, p)) && len(p) > len(strings.TrimSpace(path)) {
				path, disposition = row.Path, row.Disposition
			}
		}
		switch {
		case missing:
			r.note("%s: *-private stream dir exists but there is no %s to assert it is withheld — the do-not-copy publication invariant is could-not-check (defense-in-depth for the split cannot run here)", s.Name, publicationManifest)
		case err != nil:
			r.note("%s: *-private stream dir exists but %s could not be parsed (%v) — the do-not-copy publication invariant is could-not-check, not verified", s.Name, publicationManifest, err)
		case path == "":
			r.prob("%s: *-private stream dir %q is covered by NO %s disposition — a *-private stream must resolve to a do-not-copy disposition so the naming convention cannot silently ship a private stream to a public tree (distribution/13 E-b). Add a do-not-copy row (or confirm the wholesale docs/streams/ withhold covers it).", s.Name, at, publicationManifest)
		case disposition != "do-not-copy":
			r.prob("%s: *-private stream dir %q resolves to disposition %q via manifest row %q, but a *-private stream MUST be do-not-copy — the naming convention is a machine-checked publication invariant and a *-private stream may never be copied or relocated into a public tree (distribution/13 E-b).", s.Name, at, disposition, path)
		}
	}
	return r.sorted()
}
