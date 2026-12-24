package board

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

var (
	liveRowRe     = regexp.MustCompile(`(?i)\b(risk-bearing|live|mutating|end-to-end)\b`)
	routedRe      = regexp.MustCompile(`(?i)(routed|follow-?ups?|tracked by|tracking|deferred to)`)
	routeTargetRe = regexp.MustCompile(`(#[0-9]+)|(\b[a-z][a-z0-9-]*/[0-9]{2}[a-z]?\b)|(/issues/[0-9]+)`)
)

// artifacts are the parts of a brief file the closure checks need; the file may be untyped or fail to parse.
type artifacts struct {
	path, verify, evidence string
	risky                  bool // a risk question is answered yes
}

func (v *View) artifacts(s *Stream, num string) *artifacts {
	for _, path := range v.briefPaths(s) {
		if n, ok := briefNum(path); !ok || n != num {
			continue
		}
		return once(v, "artifacts "+path, func() *artifacts {
			raw, err := v.read(path)
			if err != nil {
				return nil
			}
			a := &artifacts{path: path}
			a.verify, a.evidence = sectionsOf(string(raw))
			if bf, err := v.brief(path); err == nil && bf != nil {
				a.risky = bf.anyRisk()
			}
			return a
		})
	}
	return nil
}

// verifyItem is one row of a Verify table as the coverage checks number it.
type verifyItem struct{ id, text string }

func verifyItems(section string) (items []verifyItem) {
	cmd, exp, num, ordinal := -1, -1, -1, 0
	for line := range strings.SplitSeq(section, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			cmd, exp, num, ordinal = -1, -1, -1, 0
			continue
		}
		if isRuleLine(line) {
			continue
		}
		cells := briefdoc.SplitRowEscaped(line)
		if cmd < 0 || exp < 0 {
			for j, c := range cells {
				switch lower(c) {
				case "command":
					cmd = j
				case "expect":
					exp = j
				case "#":
					num = j
				}
			}
			continue
		}
		if max(cmd, exp) >= len(cells) {
			continue
		}
		c, e := strings.TrimSpace(cells[cmd]), strings.TrimSpace(cells[exp])
		if unmark(c) == "" && unmark(e) == "" {
			continue
		}
		ordinal++
		id := strconv.Itoa(ordinal)
		if num >= 0 && num < len(cells) {
			if named := briefdoc.NormalizeRowID(cells[num]); named != "" {
				id = named
			}
		}
		items = append(items, verifyItem{id, c + " " + e})
	}
	return items
}

// unrunRow is a Verify row no complete Evidence row stands behind.
type unrunRow struct {
	id, why       string
	risky, routed bool
}

func (a *artifacts) unrun() (out []unrunRow, of int) {
	if a == nil {
		return nil, 0
	}
	items := verifyItems(a.verify)
	if len(items) == 0 {
		return nil, 0
	}
	rows := evidenceRows(a.evidence)
	for _, it := range items {
		matched := rows[it.id]
		if slices.ContainsFunc(matched, EvidenceRow.complete) {
			continue
		}
		u := unrunRow{id: "#" + it.id, why: "no Evidence row", risky: a.risky || liveRowRe.MatchString(it.text)}
		if len(matched) > 0 {
			u.why = "Evidence row is marked unrun/deferred or names no dated runner"
			u.routed = slices.ContainsFunc(matched, func(r EvidenceRow) bool {
				return routedRe.MatchString(r.Text) && routeTargetRe.MatchString(r.Text)
			})
		}
		out = append(out, u)
	}
	return out, len(items)
}

// riskyUnrun splits the risk-bearing unrun rows of a brief: all of them, and those routed nowhere.
func (a *artifacts) riskyUnrun() (all, open []string, why string) {
	rows, _ := a.unrun()
	for _, u := range rows {
		if !u.risky {
			continue
		}
		all = append(all, u.id)
		if !u.routed {
			if open == nil {
				why = u.why
			}
			open = append(open, u.id)
		}
	}
	return all, open, why
}

func unrunGate(v *View) (r report) {
	_, known := v.closedAt(v.git.mergeBase(remoteMain))
	degraded := false
	for _, s := range v.checked {
		for _, b := range s.Briefs {
			if !settled(b.Status) {
				continue
			}
			all, open, why := v.artifacts(s, b.Num).riskyUnrun()
			id := s.Name + "/brief-" + b.Num
			switch {
			case len(all) == 0:
			case len(open) == 0:
				r.note("%s: %s over UNRUN risk-bearing Verify row(s) %s — routed to a named follow-up, so the transition is allowed, but the live check is still unproven; renders %s‡", id, b.Status, strings.Join(all, ", "), b.Status)
			case !known || v.wasClosed(s.Name+"/"+b.Num):
				degraded = degraded || !known
				r.note("%s: %s carries UNRUN risk-bearing Verify row(s) %s with no routed follow-up (%s) — pre-existing closure, grandfathered to a NOTICE; renders %s‡", id, b.Status, strings.Join(open, ", "), why, b.Status)
			default:
				r.prob("%s: cannot close as %s — Verify row(s) %s are risk-bearing (live/mutating) and UNRUN (%s), with no routed follow-up. Either run the row and record a dated Evidence row for it, or route it to a named follow-up brief/issue IN the Evidence row (brief-23 live-verify pattern, mandatory). UNRUN is derived from Verify-vs-Evidence coverage, not declared", id, b.Status, strings.Join(open, ", "), why)
			}
		}
	}
	if degraded {
		r.note("%s", "UNRUN `done`-gate is running degraded: origin/main could not be resolved, so no brief can be shown to have been closed on THIS branch and every offender is grandfathered to a NOTICE. If this is CI, fetch origin/main before the lint step")
	}
	return r.sorted()
}

// staleImplemented finds briefs that have claimed implementation for days with no row run.
func (v *View) staleImplemented(touched map[string]time.Time) (r report) {
	for _, s := range v.checked {
		for _, b := range s.Briefs {
			if b.Status != "implemented" {
				continue
			}
			a := v.artifacts(s, b.Num)
			rows, of := a.unrun()
			since, ok := touched[s.Name+"/"+b.Num]
			if !ok {
				since = s.LastTouch
			}
			if of == 0 || len(rows) < of || since.IsZero() || v.now.Sub(since) < 72*time.Hour {
				continue
			}
			r.note("%s/brief-%s: at `implemented` for %s with 0 of %d Verify row(s) corroborated — an implementer-asserted state nothing has yet checked (F-impl-claims-unproven). Prioritise it in the verify-desk drain", s.Name, b.Num, renderAge(v.now.Sub(since)), of)
		}
	}
	return r.sorted()
}

// unbacked says why a verified or done row's record does not stand behind it.
func (v *View) unbacked(s *Stream, b *Brief) (why []string) {
	if !settled(b.Status) {
		return nil
	}
	if !datedRe.MatchString(b.Verified) {
		why = append(why, `Verified cell is not a dated runner ("YYYY-MM-DD <runner>")`)
	}
	if b.Status == "done" && !datedRe.MatchString(b.Reviewed) && !hasHumanReviewer(b.Reviewed) {
		why = append(why, `Reviewed cell names no dated runner or "human:<name>" reviewer`)
	}
	if a := v.artifacts(s, b.Num); a == nil || !briefdoc.HasContent(a.evidence) || !independentRow(a.evidence) {
		why = append(why, "Evidence section is empty or has no independent (non-implementer) runner row")
	}
	return why
}

func quality(v *View) (r report) {
	for _, s := range v.checked {
		for i := range s.Briefs {
			if b := &s.Briefs[i]; b.Status != "" {
				if why := v.unbacked(s, b); len(why) > 0 {
					r.note("%s/brief-%s: %s row is unbacked (%s) — point quality, renders as %s* in STATUS.md", s.Name, b.Num, b.Status, strings.Join(why, "; "), b.Status)
				}
			}
		}
	}
	return r.sorted()
}

// repoRiskTriggers are the paths two repositories treat as risky beyond the general ones.
var repoRiskTriggers = map[string][]string{
	"example-org/example-k8s": {"base/", "deploy/", "admin/", "hack/"},
	"medici-finance/assay": strings.Fields(`tools/desk/internal/deskkit/ tools/desk/cmd/deskpost/ tools/desk/cmd/deskboard/ tools/desk/cmd/desktoken/
		tools/desk/cmd/deskpushguard/ tools/desk/cmd/writeguard/`),
}

// riskTriggers are the paths whose change needs a human whatever the brief answered.
func (v *View) riskTriggers(repo string) []string {
	out := []string{"secrets/", ".github/workflows/", "k8s/*/rbac.yaml"}
	for _, t := range append(slices.Clone(repoRiskTriggers[repo]), v.cfg.RiskExtra...) {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func triggers(pattern, path string) bool {
	want, have := strings.Split(strings.Trim(pattern, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(have) < len(want) || len(have) > len(want) && !strings.HasSuffix(pattern, "/") {
		return false
	}
	for i, seg := range want {
		if seg != "*" && seg != have[i] {
			return false
		}
	}
	return true
}

// riskTrigger is the first trigger a path hits, or "".
func (v *View) riskTrigger(repo, path string) string {
	for _, t := range v.riskTriggers(repo) {
		if strings.TrimSpace(path) != "" && triggers(t, path) {
			return t
		}
	}
	return ""
}

func riskCrossRead(v *View) (r report) {
	for c := range v.cards(v.checked) {
		bf := c.File
		if len(bf.DeclaredPaths) == 0 {
			r.note("[%s] "+"%s: brief %s COULD-NOT-CHECK the risk×files cross-read — no parseable `files:` declared-paths line in its `## Context` section, so the gate inputs cannot be cross-read against the risk-path classifier. This is could-not-check, not a pass: a brief with no declared paths is not a brief with no risky paths (docs/three-state-instrument-rule.md). Declare the paths this brief touches on a `files:` line under `## Context`", "risk-files-crossread", bf.Path, bf.Brief)
			continue
		}
		if bf.anyRisk() {
			continue
		}
		repo := c.Repo
		if repo == "" {
			repo = "this stream's repo (unstated — generic base list only)"
		}
		for _, p := range bf.DeclaredPaths {
			if t := v.riskTrigger(c.Repo, p); t != "" {
				r.note("[%s] "+`%s: brief %s answers all four risk questions "no" but declares path %q, which matches the security-path trigger %q for %s. This flags the INPUTS to the gate derivation — the hand-written risk answers — not the derivation, which correctly computes gate:model from four "no"s. The question is whether those answers are right for a brief that touches %s: if the path is genuinely read-only or non-sensitive the answers stand; otherwise correct the risk answer so the human gate fires. (The classification is the generic base list plus %s's topology triggers plus any adopter ASSAY_RISK_PATH_TRIGGERS_EXTRA; an adopter that configured nothing gets the generic base only.)`, "risk-files-crossread", bf.Path, bf.Brief, p, t, repo, t, repo)
				break
			}
		}
	}
	return r.sorted()
}
