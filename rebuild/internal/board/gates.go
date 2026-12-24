package board

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

const designCutover = "2026-09-05"

var (
	decisionIDRe  = regexp.MustCompile(`^DR-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	deployIDRe    = regexp.MustCompile(`^DEPLOY-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	runbookIDRe   = regexp.MustCompile(`^RUNBOOK-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	deployBriefRe = regexp.MustCompile(`^[a-z][a-z0-9-]*/[0-9]{2}[a-z]?$`)
	leadingDayRe  = regexp.MustCompile(`^\s*(\d{4}-\d{2}-\d{2})`)
	ruleIDRe      = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$`)

	githubRulingRe = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/issues/([1-9][0-9]*)#issuecomment-([1-9][0-9]*)$`)
	gitlabRulingRe = regexp.MustCompile(`^https://([A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?)/((?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+)` +
		`/-/issues/([1-9][0-9]*)#note_([1-9][0-9]*)$`)
)

const rulingForms = "https://github.com/<owner>/<repo>/issues/<N>#issuecomment-<ID> (or, on a GitLab-hosted repository, " +
	"https://<gitlab-host>/<group>[/<subgroup>...]/<project>/-/issues/<N>#note_<ID>)"

// rulingIssue is the issue a ruling link's comment sits on.
func rulingIssue(raw string) (issue int, ok bool) {
	raw = strings.TrimSpace(raw)
	number, comment := "", ""
	if m := githubRulingRe.FindStringSubmatch(raw); m != nil {
		number, comment = m[2], m[3]
	} else if m := gitlabRulingRe.FindStringSubmatch(raw); m != nil {
		dots := func(seg string) bool { return in(seg, "-", ".", "..") }
		if host := gitlabHost(); host == "" || !strings.EqualFold(m[1], host) || slices.ContainsFunc(strings.Split(m[2], "/"), dots) {
			return 0, false
		}
		number, comment = m[3], m[4]
	} else {
		return 0, false
	}
	issue, err1 := strconv.Atoi(number)
	_, err2 := strconv.ParseInt(comment, 10, 64)
	return issue, err1 == nil && err2 == nil
}

func gitlabHost() string {
	base := strings.TrimSpace(os.Getenv("GITLAB_API_BASE"))
	if base == "" {
		return "gitlab.com"
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// ownHuman reports a human named in their own right, not one an agent says it acts for.
func ownHuman(cell string) bool { return hasHumanReviewer(relayRe.ReplaceAllString(cell, " ")) }

type Decision struct {
	ID           string    `yaml:"id"`
	Date         string    `yaml:"date"`
	Title        string    `yaml:"title"`
	Consequence  string    `yaml:"consequence"`
	DecidedBy    string    `yaml:"decided-by"`
	Ruling       string    `yaml:"ruling"`
	Alternatives []string  `yaml:"alternatives"`
	Accepted     []string  `yaml:"accepted"`
	Rules        yaml.Node `yaml:"rules"`
	file         string
}

func (v *View) decisions() ([]Decision, error) {
	type result struct {
		all []Decision
		err error
	}
	r := once(v, "decisions", func() (r result) {
		r.all, r.err = readRegister(v, "decisions", func(file, front, _ string) (d Decision, err error) {
			err = yaml.Unmarshal([]byte(front), &d)
			d.file = "docs/streams/decisions/" + file
			if top := topKeys(front); slices.Contains(top, "<<") || slices.Contains(top, "*") {
				gap("a decision record with YAML indirection")
			}
			return d, err
		})
		slices.SortFunc(r.all, func(a, b Decision) int { return strings.Compare(a.ID, b.ID) })
		return r
	})
	return r.all, r.err
}

// topKeys are a mapping's own keys, with "*" for one given by alias.
func topKeys(front string) (keys []string) {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(front), &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	for i, n := range doc.Content[0].Content {
		if i%2 == 0 {
			if n.Kind == yaml.AliasNode {
				keys = append(keys, "*")
			}
			keys = append(keys, n.Value)
		}
	}
	return keys
}

func noneFilled(list []string) bool {
	return !slices.ContainsFunc(list, func(s string) bool { return strings.TrimSpace(s) != "" })
}

// typedID checks one register entry's id: present, well formed and its own.
func typedID(r *report, owner map[string]string, p, id string, form *regexp.Regexp, absent, malformed string) {
	if id == "" {
		r.prob(absent, p)
		return
	}
	if !form.MatchString(id) {
		r.prob(malformed, p, id)
	}
	if first := owner[id]; first != "" {
		r.prob("%s: id %q is already used by %s — two register entries MUST NOT share an id", p, id, first)
	} else {
		owner[id] = p
	}
}

func dated(r *report, p, date, title string) {
	if !dayRe.MatchString(strings.TrimSpace(date)) {
		r.prob("%s: date %q is not an ISO-8601 YYYY-MM-DD date", p, date)
	}
	if strings.TrimSpace(title) == "" {
		r.prob("%s: title is required", p)
	}
}

func decisionFaults(r *report, all []Decision) {
	owner := map[string]string{}
	for _, d := range all {
		p := d.file
		typedID(r, owner, p, d.ID, decisionIDRe, "%s: id is required — a design-decision record with no typed id cannot be cited by a brief's design:", "%s: invalid id %q — a design-decision id is DR-<slug> (slug 10-20 chars of [a-z0-9-], starting and ending alphanumeric)")
		dated(r, p, d.Date, d.Title)
		if !in(strings.TrimSpace(d.Consequence), "minor", "major", "critical") {
			r.prob("%s: consequence %q is not one of the ordered levels %s (registers-v1 §3.5: a new register's severity axis is required on every entry, from its first version)", p, d.Consequence, "minor < major < critical")
		}
		if !ownHuman(d.DecidedBy) && strings.TrimSpace(d.DecidedBy) != "human:<name>" {
			r.prob(`%s: decided-by %q must name a human ("human:<name>") — a design decision on a risk-gated brief is a recorded human act, not a model self-sign-off`, p, d.DecidedBy)
		}
		if strings.TrimSpace(d.Ruling) != "" {
			if _, ok := rulingIssue(d.Ruling); !ok {
				r.prob("%s: ruling %q is not an issue-comment URL of the form %s (registers-v1 §7.5)", p, d.Ruling, rulingForms)
			}
		}
		if noneFilled(d.Alternatives) {
			r.prob("%s: alternatives must enumerate at least one path not taken — a decision record with no alternatives records an outcome, not a decision", p)
		}
		if noneFilled(d.Accepted) {
			r.prob("%s: accepted must state at least one consequence accepted — a decision that accepts nothing hides its cost", p)
		}
	}
	for _, d := range all {
		if !plainRules(&d.Rules) {
			gap("a fault in a decision record's rules")
		}
	}
}

// plainRules accepts the rule lists nothing can be said against: whole, unique and superseding nothing.
func plainRules(n *yaml.Node) bool {
	if n.Kind == 0 || n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return true
	}
	seen := map[string]bool{}
	for _, item := range n.Content {
		rule := map[string]string{}
		if item.Kind != yaml.MappingNode || item.Decode(&rule) != nil || len(rule) != 3 || len(item.Content) != 6 {
			return false
		}
		id, says := rule["id"], strings.TrimSpace(rule["statement"])
		if !ruleIDRe.MatchString(id) || seen[id] || says == "" || strings.ContainsAny(says, "\r\n") || strings.TrimSpace(rule["judged"]) != "prose" {
			return false
		}
		seen[id] = true
	}
	return n.Kind == yaml.SequenceNode
}

var designedStatuses = []string{"in-progress", "implemented", "verified", "done"}

func designProblems(v *View) (r report) {
	merging, _ := v.delivering()
	all, err := v.decisions()
	if err != nil {
		r.prob("decisions register unreadable: %v", err)
		return r
	}
	decisionFaults(&r, all)
	for c := range v.cards(v.checked) {
		day := leadingDayRe.FindStringSubmatch(c.File.Authored)
		if !c.File.riskGated() || day == nil || day[1] <= designCutover || c.Row == nil {
			continue
		}
		status := strconv.Quote(c.Row.Status)
		if !in(c.Row.Status, designedStatuses...) {
			if !merging.names(path.Base(c.Stream.Dir), c.Row) && !merging.names(c.Stream.Name, c.Row) {
				continue
			}
			status = fmt.Sprintf("implemented (PR #%d's Brief: trailer delivers it; reconcile moves the row from %q on merge)", merging.pr, c.Row.Status)
		}
		ref := strings.TrimSpace(c.File.Design)
		switch {
		case ref == "":
			r.prob("%s: risk-gated brief at %s has no design: record — a brief authored after %s may not move to in-progress until an approved design-decision record (DR-<slug> under docs/streams/decisions/) is cited (spec/lifecycle-v1.md §4.4)", c.label(), status, designCutover)
		case !decisionIDRe.MatchString(ref):
			r.prob("%s: design: %q is not a valid design-decision reference (want DR-<slug>, slug 10-20 chars of [a-z0-9-] starting and ending alphanumeric)", c.label(), ref)
		case !slices.ContainsFunc(all, func(d Decision) bool { return d.ID == ref }):
			r.prob("%s: design: %q dereferences to no record under docs/streams/decisions/ — a dangling design reference gates nothing (spec/lifecycle-v1.md §4.4)", c.label(), ref)
		}
	}
	return r
}

func designGate(v *View) report {
	r := designProblems(v)
	all, err := v.decisions()
	if err != nil {
		r.note("design-approval gate COULD-NOT-CHECK: decisions register unreadable (%v) — design: references cannot be dereferenced this run; read as unverified, not clean (spec/lifecycle-v1.md §4.4)", err)
		return r
	}
	if len(all) > 0 {
		r.note("docs/streams/%s: %s parsed — the design-approval gate binds risk-gated briefs authored after %s (spec/lifecycle-v1.md §4.4)", "decisions", counted(len(all), "design-decision record"), designCutover)
	}
	for c := range v.cards(v.checked) {
		if c.File.riskGated() && !leadingDayRe.MatchString(c.File.Authored) && c.Row != nil && in(c.Row.Status, designedStatuses...) {
			r.note("%s: design-approval gate COULD-NOT-CHECK: authored: %q does not parse as a leading YYYY-MM-DD date — cannot confirm whether the brief was authored after %s, so the gate does NOT fire on it this run (fail-open); read as unverified, not exempt (spec/lifecycle-v1.md §4.4)", c.label(), c.File.Authored, designCutover)
		}
	}
	return r
}

type Deploy struct {
	ID               string `yaml:"id"`
	Kind             string `yaml:"kind"`
	Date             string `yaml:"date"`
	Title            string `yaml:"title"`
	Environment      string `yaml:"environment"`
	Brief            string `yaml:"brief"`
	Authority        string `yaml:"authority"`
	Rollback         string `yaml:"rollback"`
	RollbackApprover string `yaml:"rollback-approver"`
	BlockedBy        string `yaml:"blocked-by"`
	Trigger          string `yaml:"trigger"`
	Cadence          string `yaml:"cadence"`
	body, file       string
}

func deployGate(v *View) (r report) {
	all, err := readRegister(v, "deploys", func(file, front, body string) (d Deploy, err error) {
		err = yaml.Unmarshal([]byte(front), &d)
		d.body, d.file = body, "docs/streams/deploys/"+file
		return d, err
	})
	if err != nil {
		r.prob("deploys register unreadable: %v", err)
		r.note(`deploy transition COULD-NOT-CHECK: deploys register unreadable (%v) — brief: references cannot be dereferenced this run; read as unverified, not clean (docs/deploy-model.md "The deploy transition")`, err)
		return r
	}
	slices.SortFunc(all, func(a, b Deploy) int { return strings.Compare(a.ID, b.ID) })
	if len(all) > 0 {
		r.note(`docs/streams/%s: %s parsed — the deploy transition gates a DEPLOY record on its brief being verified (docs/deploy-model.md "The deploy transition")`, "deploys", counted(len(all), "deploys-register record"))
	}
	owner := map[string]string{}
	for _, d := range all {
		switch d.Kind {
		case "deploy":
			typedID(&r, owner, d.file, d.ID, deployIDRe, "%s: id is required — a DEPLOY record with no typed id cannot be cited by an audit pack", "%s: invalid id %q — a DEPLOY record's id is DEPLOY-<slug> (slug 10-20 chars of [a-z0-9-], starting and ending alphanumeric)")
			dated(&r, d.file, d.Date, d.Title)
			d.deployFaults(&r)
		case "runbook":
			typedID(&r, owner, d.file, d.ID, runbookIDRe, "%s: id is required — a RUNBOOK record with no typed id cannot be dispatched a drill", "%s: invalid id %q — a RUNBOOK record's id is RUNBOOK-<slug> (slug 10-20 chars of [a-z0-9-], starting and ending alphanumeric)")
			dated(&r, d.file, d.Date, d.Title)
			d.runbookFaults(&r)
		default:
			r.prob(`%s: kind %q is not one of "deploy", "runbook"`, d.file, d.Kind)
		}
	}
	for _, d := range all {
		ref := strings.TrimSpace(d.Brief)
		if d.Kind != "deploy" || !deployBriefRe.MatchString(ref) {
			continue
		}
		name, num, _ := strings.Cut(ref, "/")
		var row *Brief
		for _, s := range v.checked {
			if s.Name == name && row == nil {
				row = s.row(num)
			}
		}
		if row == nil {
			r.prob(`%s: brief %q dereferences to no brief in the loaded stream set — a dangling brief reference gates nothing (docs/deploy-model.md "The deploy transition")`, d.file, ref)
		} else if !settled(row.Status) {
			r.prob(`%s: brief %q is %q, not verified — a deploy MUST NOT fire until the brief it carries has been independently re-verified (docs/deploy-model.md "The deploy transition", precondition 1)`, d.file, ref, row.Status)
		}
	}
	return r
}

func (d *Deploy) deployFaults(r *report) {
	p := d.file
	if strings.TrimSpace(d.Environment) == "" {
		r.prob(`%s: environment is required — a deploy record must name the environment it targets (docs/deploy-model.md "Environments")`, p)
	}
	if ref := strings.TrimSpace(d.Brief); ref == "" {
		r.prob("%s: brief is required — a deploy record with no brief reference carries no precondition to check", p)
	} else if !deployBriefRe.MatchString(ref) {
		r.prob("%s: brief %q is not a valid brief reference (want <stream>/<NN>)", p, d.Brief)
	}
	if !ownHuman(d.Authority) {
		r.prob(`%s: authority %q must name a human ("human:<name>") — the deploy authority per environment is a recorded human act, not a model self-sign-off (docs/deploy-model.md "The deploy transition")`, p, d.Authority)
	}
	const accepted = "none-accepted"
	if back := strings.TrimSpace(d.Rollback); back == "" {
		r.prob(`%s: rollback is required — a deploy declaration with no reverse path does not pass the gate (docs/deploy-model.md "Rollback")`, p)
	} else if strings.EqualFold(back, accepted) && !ownHuman(d.RollbackApprover) {
		r.prob(`%s: rollback: %s requires rollback-approver to name a human ("human:<name>") — where the reverse path genuinely does not exist, that is an accepted consequence with a NAMED approver, never an omission`, p, accepted)
	}
	if !in(d.BlockedBy, "", "env") {
		r.prob("%s: invalid blocked-by %q (want env)", p, d.BlockedBy)
	}
}

func (d *Deploy) runbookFaults(r *report) {
	p := d.file
	if strings.TrimSpace(d.Trigger) == "" {
		r.prob("%s: trigger is required — a runbook with no stated trigger cannot be dispatched", p)
	}
	if strings.TrimSpace(d.Cadence) == "" {
		r.prob(`%s: cadence is required — an undrilled runbook is invisible without a cadence to miss (docs/deploy-model.md "Runbooks")`, p)
	}
	total, undrilled := drills(d.body)
	if total == 0 {
		r.prob(`%s: no drill rows found under "## Drill rows" — a runbook with no drill rows carries no verification that the recovery worked`, p)
	} else if undrilled > 0 {
		r.note(`%s: could-not-check — %d of %d drill row(s) have no Evidence — an undrilled runbook is unproven, not "ready" (docs/deploy-model.md "Runbooks")`, p, undrilled, total)
	}
}

// drills counts a runbook's drill rows and those with no evidence.
func drills(body string) (total, undrilled int) {
	lines := strings.Split(body, "\n")
	isTop := func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "## ") }
	start := slices.IndexFunc(lines, func(l string) bool {
		return isTop(l) && strings.EqualFold(strings.TrimSpace(strings.TrimSpace(l)[3:]), "Drill rows")
	})
	if start < 0 {
		return 0, 0
	}
	column := -1
	for _, line := range lines[start+1:] {
		if isTop(line) {
			break
		}
		if !isTableRow(line) {
			column = -1
			continue
		}
		if isRuleLine(line) {
			continue
		}
		cells := briefdoc.SplitRowEscaped(strings.TrimSpace(line))
		if column < 0 {
			for i, c := range cells {
				if strings.EqualFold(strings.TrimSpace(c), "evidence") {
					column = i
				}
			}
			continue
		}
		total++
		if column >= len(cells) || strings.TrimSpace(cells[column]) == "" {
			undrilled++
		}
	}
	return total, undrilled
}

var looseHumanRe = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])human:(?:\s|$)`)

// stampsOf visits the people named in the sign-off cells; a human: with no name visits as "".
func stampsOf(rows []Brief, visit func(b *Brief, cell, name string)) {
	for i := range rows {
		b := &rows[i]
		for _, cell := range [][2]string{{"Verified", b.Verified}, {"Reviewed", b.Reviewed}} {
			for _, m := range humanStampRe.FindAllStringSubmatch(cell[1], -1) {
				visit(b, cell[0], lower(m[1]))
			}
			if looseHumanRe.MatchString(cell[1]) {
				visit(b, cell[0], "")
			}
		}
	}
}

// operatorLoad says when the newest daily operator-load file has gone stale.
func operatorLoad(v *View) (r report) {
	const limit = 3
	dir := v.path("docs/reports/daily")
	days, _ := v.readDir(dir)
	for _, d := range slices.Backward(days) {
		day, ok := isoDate(d.Name())
		if !ok || !d.IsDir() || !exists(dir+"/"+d.Name()+"/opmetrics.json") {
			continue
		}
		if age := int(v.now.Sub(day).Hours() / 24); age > limit {
			r.note("opmetrics-stale: the newest operator-load day-file (docs/reports/daily/%s/opmetrics.json) is %d days old (> %d) — run the mm/40 opmetrics collector so the operator-load metric and the adoption ladder's rungs 3–4 stop reading unmeasured", d.Name(), age, limit)
		}
		break
	}
	return r
}

// gainedStamps looks for human stamps a branch adds to a board; on main itself there are none to look for.
func gainedStamps(v *View) (r report) {
	base := v.git.mergeBase(remoteMain)
	switch head := v.git.line("rev-parse", "HEAD"); {
	case v.hasNoGitDir():
		r.note("%s", "human-stamp guard: .git absent — cannot resolve base; running degraded (no gain detection on this run)")
	case base == "":
		r.note("%s", "human-stamp guard is running degraded: origin/main could not be resolved, so stamps gained on a branch cannot be detected in this run (working-tree stamps against an uncommitted base). If this is CI, fetch origin/main before the lint step.")
	case head == "":
		r.note("%s", "human-stamp guard: cannot resolve HEAD; running degraded (no gain detection on this run)")
	case head != base:
		for _, s := range v.streams {
			was := map[string]bool{}
			if raw, err := v.git.show(base, s.readmeRel()); err == nil {
				if name, rows, ok := boardRows(string(raw)); ok && name == s.Name {
					stampsOf(rows, func(b *Brief, cell, name string) { was[b.Num+cell+name] = true })
				}
			}
			stampsOf(s.Briefs, func(b *Brief, cell, name string) {
				switch {
				case was[b.Num+cell+name]:
				case name == "":
					addOnce(&r.P, fmt.Sprintf(`%s/brief-%s: %s cell gained an ambiguous human: token (a bare "human:" with no name character immediately after the colon, e.g. "human: name" with a separating space) — the done-gate does not count it as naming a human, it is not a stamp verify-gate-close.yml writes, and it cannot be parsed to a name. Treated as an unauthorized human-stamp gain: write the canonical form human:<name> with no space.`, s.Name, b.Num, cell))
				default:
					addOnce(&r.P, fmt.Sprintf("%s/brief-%s: %s cell gained human:%s — verify-gate-close.yml is the sole permitted writer of human:<name> sign-off stamps in stream-README Verified/Reviewed cells, running only when the allowlisted human reviewer closes a verify-gate issue in the writer workflow's home repo. This stamp was added via a PR branch or other path the --lint gate checks and is rejected. The control is structural (branch-vs-main): the gate constrains WHERE a stamp may be written, not who may write it.", s.Name, b.Num, cell, name))
				}
			})
		}
	}
	return r.sorted()
}

// drivePlans checks the generated regions in drive plans.
func drivePlans(v *View) (r report) {
	files, err := v.readDir(v.path("docs/roadmap/drives"))
	if err != nil && !os.IsNotExist(err) {
		r.note("drive-region-drift: docs/roadmap/drives could not be read (%v) — could-not-check", err)
	}
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
			gap(fmt.Sprintf("the drive plan %s", f.Name()))
		}
	}
	return r
}
