package board

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/issueflow"
)

// The reports on the two registers: findings as an alarm list, and what became of each idea that came in.

// Alarms prints how many findings are open, how fast they come, and which have stood too long.
func (v *View) Alarms() int {
	findings, err := v.loadFindings()
	if err != nil {
		return failed(1, fmt.Errorf("alarms: %w", err))
	}
	v.findings = findings
	a, p := v.alarms(), &page{}
	p.para("# FINDINGS alarm KPIs (ISA-18.2)")
	p.line("_As of %s · thresholds: standing-age %d days (~1 retro-cycle), flood %d active._", day(v.now), v.StandingAge, v.Flood)
	p.section("## Alarm rate")
	p.line("- Opened in last 7 days: **%d**", a.recent)
	p.line("- Average over %d-day window: **%.2f / week** (%d opened total)", a.days, a.perWeek, a.opened)
	p.section("## Flood")
	if a.flood {
		p.line("- ⚠ FLOOD: **%d** active findings (> %d threshold) — the register is drowning.", a.active, v.Flood)
	} else {
		p.line("- %d active findings (threshold %d) — within span of control.", a.active, v.Flood)
	}
	parks := func(title, mark string, list []alarm) {
		p.section(title)
		p.table("ID", "Parked until", "Title")
		for _, x := range list {
			p.line("| %s%s | %s | %s |", x.ID, mark, x.until, x.Title)
		}
	}
	if len(a.expired) > 0 {
		parks("## Parks EXPIRED — re-decide", " ⚠", a.expired)
		p.line("\n%s", "_A park is a bounded snooze, not a mute: each above has passed its `parked-until` and now counts toward the active/flood total again. Extend, resolve, or act._")
	}
	if len(a.parked) > 0 {
		parks("## Parked (shelved, excluded from flood)", "", a.parked)
	}
	if n := len(a.undated); n > 0 {
		p.section("## Could-not-check")
		p.line("- ⓘ **%d finding(s) have an unparseable date** (%s) and are counted in NOTHING above.", n, strings.Join(a.undated, ", "))
		p.line("  Every number in this report is a **floor, not a total**, until their date headings are fixed.")
	}
	p.section("## Standing alarms")
	switch n := len(a.undated); {
	case len(a.standing) > 0:
		p.table("ID", "Opened", "Age (days)", "Title")
		for _, x := range a.standing {
			mark := ""
			if x.over {
				mark = " ⚠"
			}
			p.line("| %s%s | %s | %d | %s |", x.ID, mark, x.Date, x.age, x.Title)
		}
		p.line("\n_%d of %d standing alarm(s) past the %d-day age threshold (⚠)._", a.past, len(a.standing), v.StandingAge)
	case n > 0:
		p.line("_No DATED unresolved finding — but %d finding(s) could not be dated (above), so this is not a clean register._", n)
	default:
		p.line("_None — no unresolved findings._")
	}
	fmt.Print(p)
	return 0
}

// IntakeDebt prints how many ideas nobody has triaged.
func (v *View) IntakeDebt() int {
	d := v.intakeDebt()
	if v.JSON {
		out := struct {
			State     string `json:"state"`
			Untriaged int    `json:"untriaged"`
			Late      int    `json:"over_threshold"`
			Limit     int    `json:"threshold_days"`
			Oldest    int    `json:"oldest_days"`
		}{"measured", d.waiting, d.late, triageDays, d.oldest}
		if d.unread != "" {
			out.State = couldNotCheck
		}
		return emitIndented(out)
	}
	fmt.Println(v.intakeLine())
	return 0
}

const (
	briefRef  = `[a-z0-9][a-z0-9-]*/[0-9]{2,4}`
	streamRef = `[a-z0-9][a-z0-9-]*`
)

var (
	dispositionRe = regexp.MustCompile(`^[A-Za-z-]*`)
	workRefRe     = regexp.MustCompile(`^(?:` + briefRef + `|` + streamRef + `)$`)
	findingRefRe  = regexp.MustCompile(`^F-[A-Za-z0-9][A-Za-z0-9-]*$`)
	issueNumRe    = regexp.MustCompile(`^(?i:issue\s*)?#?([1-9][0-9]*)$`)
	intakeItemRe  = regexp.MustCompile(`^I-[A-Za-z0-9][A-Za-z0-9-]*$`)
)

// exit is what an entry became: a finding, a bug, a brief, a decision, or nothing for now.
func (e *Intake) exit() (exit, detail, artifact string) {
	raw := strings.TrimSpace(e.Disposition)
	word := dispositionRe.FindString(raw)
	rest, inline := strings.TrimSpace(raw[len(word):]), ""
	for _, arrow := range []string{"→", "->"} {
		if to, ok := strings.CutPrefix(rest, arrow); ok {
			inline = strings.TrimSpace(to)
		}
	}
	to := strings.TrimSpace(e.ScopedTo)
	if to == "" {
		to = inline
	}
	word = strings.ToLower(word)
	switch issue := issueNumRe.FindStringSubmatch(to); {
	case in(word, "watching", "rejected"):
		return "rejected-watching", word, ""
	case word == "decision-needed":
		ref := strings.TrimSpace(e.DecisionIssue)
		if ref == "" {
			ref = inline
		}
		if m := issueNumRe.FindStringSubmatch(ref); m != nil {
			return "needs-decision", "", "#" + m[1]
		}
	case word == "scoped" && findingRefRe.MatchString(to):
		return "finding", "", to
	case word == "scoped" && issue != nil && strings.Contains(to, "#"):
		return "bug", "", "#" + issue[1]
	case in(word, "scoped", "adopted") && workRefRe.MatchString(to):
		return "placeholder", "", to
	}
	return "", "", ""
}

func (e *Intake) stamped() bool {
	return strings.TrimSpace(e.Triaged) != "" && strings.TrimSpace(e.TriagedBy) != "" && strings.TrimSpace(e.TriagerTier) != "" && len(e.badStamps()) == 0
}

// IntakeExits prints what each triaged idea became, as intake-exit-v1 records.
func (v *View) IntakeExits() int {
	type record struct {
		Schema      string `json:"schema"`
		Source      string `json:"source"`
		Item        string `json:"item"`
		Repo        string `json:"repo"`
		Exit        string `json:"exit"`
		Detail      string `json:"detail"`
		Artifact    string `json:"artifact"`
		DecidedBy   string `json:"decided_by"`
		TriagerRole string `json:"triager_role"`
		TriagerTier string `json:"triager_tier"`
		Opened      string `json:"opened"`
		Triaged     string `json:"triaged"`
		Kind        string `json:"kind"`
		Trust       string `json:"trust"`
		SessionTag  string `json:"session_tag"`
		DispatchRef string `json:"dispatch_ref"`
	}
	entries, err := v.anyIntake()
	if err != nil {
		fmt.Fprintf(os.Stderr, "statusgen --intake-exits: could-not-check: %v\n", err)
		return 6
	}
	_, repo := splitRemote(v.git.line("remote", "get-url", "origin"))
	if strings.Count(repo, "/") != 1 {
		repo = ""
	}
	var records []any
	unstamped, unmapped := 0, 0
	for _, e := range entries {
		exit, detail, artifact := e.exit()
		switch id := strings.TrimSpace(e.ID); {
		case untriaged(e.Disposition):
		case exit == "" || !intakeItemRe.MatchString(id):
			unmapped++
		case !e.stamped():
			unstamped++
		default:
			when := strings.TrimSpace(e.Triaged)
			at, err := time.Parse(time.RFC3339, when)
			if err != nil {
				at, _ = isoDate(when)
			}
			r := record{Schema: "intake-exit-v1", Source: "intake", Item: id, Repo: repo, Exit: exit, Detail: detail, Artifact: artifact,
				DecidedBy: "judgment", TriagerRole: strings.TrimSpace(e.TriagedBy), TriagerTier: strings.TrimSpace(e.TriagerTier), Triaged: stampUTC(at)}
			if opened, ok := isoDate(strings.TrimSpace(e.Date)); ok && !opened.After(at) {
				r.Opened = stampUTC(opened)
			}
			records = append(records, r)
		}
	}
	if !v.JSON {
		fmt.Printf("intake exits: %d stamped (exported), %d unstamped, %d unmapped — --json emits the intake-exit-v1 records\n",
			len(records), unstamped, unmapped)
		return 0
	}
	return emitLines(append(records, struct {
		Stamped   int `json:"stamped"`
		Unstamped int `json:"unstamped"`
		Unmapped  int `json:"unmapped"`
	}{len(records), unstamped, unmapped}), false)
}

func emitLines(records []any, escape bool) int {
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(escape)
	for _, r := range records {
		if err := out.Encode(r); err != nil {
			return failed(1, err)
		}
	}
	return 0
}

// IntakeHandoffs prints how far the recorded judgment takes each idea.
func (v *View) IntakeHandoffs() int {
	type item struct {
		Item   string                   `json:"item"`
		State  string                   `json:"state"`
		Reason string                   `json:"reason"`
		Record *issueflow.IntakeHandoff `json:"record"`
	}
	entries, err := v.anyIntake()
	if err != nil {
		fmt.Fprintln(os.Stderr, "intake handoffs: could-not-check:", err)
		return 6
	}
	code := 0
	var records []any
	for _, e := range entries {
		h, err := issueflow.Read(e.Path, e.Handoff)
		sound := err == nil && e.stamped() && e.TriagedBy == h.DecidingRole && (h.Disposition != issueflow.NeedsScoping || e.TriagerTier == "strong")
		a := h.Assess(e.ID, e.HandoffOpened, issueflow.Labels{}, sound)
		r := item{e.ID, a.State, a.Reason, &h}
		if err != nil {
			r.Record = nil
			if e.Handoff != "" {
				code = 6
			}
		}
		records = append(records, r)
	}
	return max(code, emitLines(records, true))
}
