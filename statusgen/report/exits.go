package report

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/statusgen/tree"
)

// IntakeExit is one record of spec/intake-exit-v1.md: what became of an idea, without any text of
// it. It has the keys of that document in their order, and writes each of them always. scanloop
// writes the same record for issues.
type IntakeExit struct {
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

// IntakeExitCount is the line after the records: every triaged idea is in one of its numbers.
type IntakeExitCount struct {
	Stamped   int `json:"stamped"`
	Unstamped int `json:"unstamped"`
	Unmapped  int `json:"unmapped"`
}

var (
	intakeID = regexp.MustCompile(`^I-[A-Za-z0-9][A-Za-z0-9-]*$`)
	finding  = regexp.MustCompile(`^F-[A-Za-z0-9][A-Za-z0-9-]*$`)
	work     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(/[0-9]{2,4})?$`) // a stream or a brief
)

// IntakeExits are the records and their count, or why the register was not read.
func (x *Export) IntakeExits() (out []IntakeExit, n IntakeExitCount, why string) {
	if why = x.unread(partIntake); why != "" {
		return nil, n, why
	}
	repo := x.Repo
	if x.assumed || strings.Count(repo, "/") != 1 {
		repo = ""
	}
	for _, e := range x.Intake {
		if e.untriaged() {
			continue
		}
		exit, artifact := e.became()
		at, stamped := e.stamp()
		switch {
		case exit == "":
			n.Unmapped++
			continue
		case !stamped:
			n.Unstamped++
			continue
		}
		n.Stamped++
		r := IntakeExit{Schema: "intake-exit-v1", Source: "intake", Item: e.ID, Repo: repo, Exit: exit, Artifact: artifact, DecidedBy: "judgment",
			TriagerRole: e.field("triaged-by"), TriagerTier: e.field("triager-tier"), Triaged: stamp(at)}
		if exit == "rejected-watching" {
			r.Detail, _ = e.split()
		}
		if opened, err := time.Parse(time.DateOnly, e.Date); err == nil && !opened.After(at) {
			r.Opened = stamp(opened)
		}
		out = append(out, r)
	}
	return out, n, ""
}

// stamp is when the idea was triaged; false unless the entry says when, by which role and how well.
func (e Entry) stamp() (time.Time, bool) {
	raw := e.field("triaged")
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		at, err = time.Parse(time.DateOnly, raw)
	}
	return at, err == nil && slices.Contains(tree.Triagers(), e.field("triaged-by")) && slices.Contains(tree.Tiers(), e.field("triager-tier"))
}

// IntakeHandoff is what the accountable judgment about one idea comes to, by
// spec/intake-handoff-v1.md. Record is null when there is none, or it was not read.
type IntakeHandoff struct {
	Item   string                   `json:"item"`
	State  string                   `json:"state"`
	Reason string                   `json:"reason"`
	Record *issueflow.IntakeHandoff `json:"record"`
}

// IntakeHandoffs has a line for every idea: one without a judgment still needs one. The second
// list says which judgments were named but not read, and why the register was not.
func (x *Export) IntakeHandoffs() (out []IntakeHandoff, unread []string) {
	if why := x.unread(partIntake); why != "" {
		return nil, []string{why}
	}
	for _, e := range x.Intake {
		h := issueflow.IntakeHandoff{}
		if e.unjudged != "" {
			unread = append(unread, e.Path+": "+e.unjudged)
		}
		if e.judged != nil {
			h = *e.judged
		}
		_, stamped := e.stamp()
		complete := stamped && e.judged != nil && e.field("triaged-by") == h.DecidingRole && (h.Disposition != issueflow.NeedsScoping || e.field("triager-tier") == "strong")
		a := tree.Assess(h, e.ID, e.field("handoff-opened"), nil, complete)
		out = append(out, IntakeHandoff{e.ID, a.State, a.Reason, e.judged})
	}
	return out, unread
}
