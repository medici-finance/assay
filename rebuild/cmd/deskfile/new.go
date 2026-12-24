package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/filing"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const (
	needsDecision = "needs-decision"
	skillBug      = "skill-bug"
	deskDecided   = "desk-decided"
	humanOnly     = "human-only"
	receiptWindow = 30 * time.Minute
)

// request is what `deskfile new` was asked for, and what follows from it.
type request struct {
	repo, title, bodyFile, reason   string
	raisedBy, to                    string
	correction, section, reading    string
	forPR, brief, noFork            string
	caseBrief, caseID               string
	labels                          []string
	forceNew, forceFile             bool
	pr                              *pullRef
	role                            string // the App role a filing for a change is counted by
	raisedLabel, toLabel, key, text string
	decided                         bool // the notice lane took it: a desk decision, only told
}

func has(labels []string, want string) bool {
	return slices.ContainsFunc(labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), want) })
}

func file(a *act, args []string) error {
	var r request
	fs := a.flags()
	for name, dst := range map[string]*string{"R": &r.repo, "title": &r.title, "body-file": &r.bodyFile, "reason": &r.reason,
		"raised-by": &r.raisedBy, "to": &r.to, "correction": &r.correction, "section": &r.section, "reading": &r.reading,
		"for-pr": &r.forPR, "brief": &r.brief, "no-fork": &r.noFork, "filing-brief": &r.caseBrief, "filing-case": &r.caseID} {
		fs.StringVar(dst, name, "", "")
	}
	fs.BoolVar(&r.forceNew, "force-new", false, "")
	fs.BoolVar(&r.forceFile, "force-file", false, "")
	fs.Func("label", "", func(v string) error {
		if blank(v) {
			return errors.New("empty value")
		}
		r.labels = append(r.labels, v)
		return nil
	})
	override, _ := scan.RegisterOverride(fs, "deskfile", "new")
	if err := parse(fs, args, override); err != nil {
		return err
	}
	for _, step := range []func() error{r.checkFlags, r.bindFlags, r.noForkFlags} {
		if err := step(); err != nil {
			return err
		}
	}
	a.row.Repo, a.row.Title = r.repo, r.title
	at, err := a.open(r.repo)
	if err != nil {
		return err
	}
	if err := r.resolveNames(); err != nil {
		return err
	}
	if err := r.readBody(a); err != nil {
		return err
	}
	if err := r.admit(a); err != nil {
		return err
	}
	if !r.forceNew {
		if err := r.refuseDuplicate(at); err != nil {
			return err
		}
	}
	bound, rates, err := r.charge(a)
	if err != nil {
		return err
	}
	return r.create(a, at, bound, rates)
}

func (r *request) checkFlags() error {
	if blank(r.repo) {
		return kit.Refused("refused: -R <repo> is required")
	}
	if blank(r.caseBrief) != blank(r.caseID) {
		return kit.Refused("refused: --filing-brief and --filing-case name one filing identity — pass both or neither")
	}
	structured := !blank(r.caseBrief)
	if structured && blank(r.raisedBy) {
		return kit.Refused("refused: a structured filing identity is scoped to the raising role — pass --raised-by <role>")
	}
	var refusals []struct {
		bad bool
		why string
	}
	refuse := func(bad bool, why string) {
		refusals = append(refusals, struct {
			bad bool
			why string
		}{bad, why})
	}
	if !blank(r.correction) {
		refuse(structured, "--filing-brief/--filing-case are not valid with --correction (skill-bug mode)")
		refuse(!blank(r.title), "--title is composed by --correction (skill-bug mode) — drop --title")
		refuse(!blank(r.bodyFile), "--body-file is composed by --correction (skill-bug mode) — drop --body-file")
		refuse(!has(r.labels, skillBug), "--correction (skill-bug mode) requires --label "+skillBug)
		refuse(blank(r.section), "--correction requires --section (the skill + section the desk was following)")
		refuse(blank(r.reading), "--correction requires --reading (the desk's one-line reading of what the skill should have said)")
	} else {
		refuse(!blank(r.section) || !blank(r.reading), "--section/--reading are only valid with --correction (skill-bug composition mode)")
		refuse(blank(r.title), "--title is required")
		refuse(blank(r.bodyFile), "--body-file is required (no stdin/inline body)")
	}
	refuse((r.forceNew || r.forceFile) && blank(r.reason),
		"--force-new/--force-file require a non-empty --reason (the escape hatch is audit-logged)")
	for _, x := range refusals {
		if x.bad {
			return kit.Refused("refused: " + x.why)
		}
	}
	if !kit.IsAllowedRepo(r.repo) {
		return notAllowed(r.repo)
	}
	return nil
}

var noForks = map[string]struct{ prefix, to, label string }{
	"brief-contradicts-artifact": {prefix: "amend brief:", to: "desk"},
	"wrong-repo":                 {prefix: "re-dispatch:", to: "worker"},
	"tool-false-positive":        {label: "bug"},
}

// noForkFlags re-routes a filing that is no decision.
func (r *request) noForkFlags() error {
	if has(r.labels, deskDecided) {
		return kit.Refused("refused: --label " + deskDecided + " is applied by this tool itself, only to a " +
			needsDecision + " filing its fork-test gate admits to the notice lane — never a caller label. File " +
			"with --label " + needsDecision + " and a `### Fork test` block and the gate decides.")
	}
	if r.noFork = strings.TrimSpace(r.noFork); r.noFork == "" {
		return nil
	}
	route, ok := noForks[r.noFork]
	if !ok {
		return kit.Refused("refused: --no-fork must be one of brief-contradicts-artifact | wrong-repo | tool-false-positive, got " + r.noFork)
	}
	if has(r.labels, needsDecision) {
		return kit.Refused("refused: --no-fork files WITHOUT the " + needsDecision + " label — drop --label " + needsDecision)
	}
	if route.to != "" {
		if to := strings.TrimSpace(r.to); to != "" && !strings.EqualFold(to, route.to) {
			return kit.Refusedf("refused: --no-fork %s addresses the filing --to %s — drop --to or pass --to %s", r.noFork, route.to, route.to)
		}
		r.to = route.to
	}
	if title := strings.TrimSpace(r.title); !strings.HasPrefix(strings.ToLower(title), route.prefix) {
		r.title = route.prefix + " " + title
	}
	if route.label != "" && !has(r.labels, route.label) {
		r.labels = append(r.labels, route.label)
	}
	return nil
}

func (r *request) resolveNames() error {
	if !blank(r.raisedBy) {
		role, err := kit.BoundRole(r.raisedBy)
		if err != nil {
			return err
		}
		r.raisedLabel = raisedStamp.label + role
	}
	if !blank(r.caseBrief) {
		key, err := filing.Key(r.repo, r.caseBrief, r.raisedBy, r.caseID)
		if err != nil {
			return err
		}
		r.key = key
	}
	if !blank(r.to) {
		role, err := kit.BoundRole(r.to)
		if err != nil {
			return err
		}
		r.toLabel = toStamp.label + role
	}
	return nil
}

// readBody reads the body, or composes it from a human's correction of this session's last receipt.
func (r *request) readBody(a *act) error {
	if blank(r.correction) {
		b, err := readBody(r.bodyFile)
		r.text = string(b)
		return err
	}
	session := kit.SessionTag()
	ack, err := kit.LastAckWithin(session, receiptWindow, time.Now())
	if err != nil {
		return err
	}
	if ack == nil {
		return kit.Refusedf("refused: no receipt recorded in the last %s for session %q — a correction with nothing to "+
			"correct is not a skill-bug. Print a receipt with `deskack \"<your one-line reading>\"` on "+
			"the human message BEFORE composing the skill-bug.", receiptWindow, session)
	}
	r.title = "skill-bug: " + r.section
	a.row.Title = r.title
	r.text = "## Correction captured\n\nA human correction followed a desk receipt. The desk obeyed the correction; this " +
		"issue captures it as a skill-bug so the fix outlives the session.\n\n" +
		"**Receipt:** " + ack.Line() + "\n\n**Correction (verbatim):**\n\n" +
		"> " + strings.ReplaceAll(r.correction, "\n", "\n> ") + "\n" +
		"\n**Desk loop:** " + strings.TrimSpace(os.Getenv("DESK_LOOP")) + "\n\n" +
		"**Skill / section followed:** " + r.section + "\n\n" +
		"**What the skill should have said (desk's reading):** " + r.reading + "\n"
	return nil
}

var (
	repoShape     = regexp.MustCompile(`\b[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*\b`)
	briefShape    = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:-[a-z0-9]+)*/[0-9]+\b|\bassay:at:[a-z0-9-]+:[0-9]+\b`)
	artifactShape = regexp.MustCompile("`[^`\\n]*/[^`\\n]*\\.[A-Za-z0-9]+`")
)

// noForkBody checks that a re-routed filing says what its new reader needs.
func (r *request) noForkBody() error {
	if hit, ok := r.oneWay(); ok {
		return kit.Refused("refused: --no-fork files WITHOUT the " + needsDecision + " label, and this " +
			"item is one-way — " + hit.String() + ". A one-way item stays on the driver's queue: file it " +
			"with --label " + needsDecision + " (and a `### Fork test` block), or, if it genuinely has one " +
			"workable option, with --label " + needsDecision + " --force-new --reason \"<why>\".")
	}
	for _, need := range []struct {
		route string
		shape func(string) bool
		what  string
	}{
		{"wrong-repo", repoShape.MatchString, "name the repo the work belongs in (an `owner/repo` token)"},
		{"brief-contradicts-artifact", briefShape.MatchString, "name the brief id it amends (a `<stream>/<NN>` or `assay:at:<stream>:<NN>` token)"},
		{"brief-contradicts-artifact", artifactShape.MatchString, "name the artifact it contradicts (a backtick-quoted path with an extension)"},
		{"tool-false-positive", hasFence, "carry the tool's refusal text in a fenced block"},
	} {
		if need.route == r.noFork && !need.shape(r.text) {
			return kit.Refused("refused: --no-fork " + need.route + " requires the body to " + need.what)
		}
	}
	return nil
}

// admit passes the body through every gate that needs no forge.
func (r *request) admit(a *act) error {
	if filing.ClaimsDecision(r.text) {
		return kit.Refused("refused: the body carries the " + decisionMarker + " marker (in some spelling), which only this " +
			"tool writes (the notice lane's record that its gate admitted the filing). Remove it; a " +
			needsDecision + " filing with a `### Fork test` block gets it from the gate if admitted.")
	}
	if filing.ClaimsKey(r.text) {
		return kit.Refused("refused: the body carries a filing-key marker (in some spelling), which only this tool " +
			"writes, from --filing-brief/--filing-case. Remove it; to discuss the marker in prose, " +
			"spell it without the `filing-key:` colon form (for example `filing key fk1/...`).")
	}
	if r.noFork != "" {
		a.notes[noteLane] = "no-fork=" + r.noFork
		if err := r.noForkBody(); err != nil {
			return err
		}
	} else if !r.forceNew && has(r.labels, needsDecision) {
		lane, err := r.forkTest()
		if err != nil {
			return err
		}
		a.notes[noteLane] = kit.StripControl(lane)
	}
	if err := scan.Check(scan.Write{Repo: r.repo, Kind: scan.KindIssue,
		Fields: []scan.Field{{Name: "title", Text: r.title}, {Name: "body", Text: r.text}}}); err != nil {
		return err
	}
	a.row.BodyDigest = kit.Sha256Hex([]byte(r.text))
	if !r.forceNew {
		if label := r.blockerLabel(); label != "" && !hasEvidence(r.text) {
			return kit.Refusedf("refused: a filing labelled %q is a blocker claim and must carry a `### Evidence` section with "+
				"at least one fenced block that is the verbatim output of a command run this tick (its "+
				"command line as the first line of the fence). None was found. A blocker claim with nothing "+
				"to quote is not a blocker claim: re-check first — if the re-check produces a fence, file "+
				"with it; if it produces a success, proceed. Override with --force-new --reason only if the "+
				"evidence genuinely cannot be produced (audited).", label)
		}
	}
	if !r.handsOff() || hasActBlock(r.text) {
		return nil
	}
	if r.forceNew {
		a.notes[noteActGate] = "act-gate=bypassed:force-new"
		return nil
	}
	return kit.Refused("refused: this filing is a human-only hand-off (label " + humanOnly + ", or a body whose " +
		"first non-blank line opens with " + blockedOnHuman + ") and its body carries no act block. Put the act the " +
		"driver must perform in a fenced ```sh block that runs top to bottom (a dry run on paste, live only " +
		"on that act's own opt-in; plain-text comments in the header only and an echo opening each step, the only control on a first zsh paste; " +
		"the zsh comment guard first, for later pastes; a per-act function name; `# fill:` " +
		"for values only the driver can supply, each secret read as `NAME=; read -rs NAME || exit 1`), " +
		"or, for a browser step, a fenced ```url block with the one URL and the field values — the " +
		"Act block the ask-decision skill defines. A prose description of the act makes the driver " +
		"reconstruct the command. Override with --force-new --reason only if the act genuinely " +
		"cannot be written as a block (audited; it also waives the dedupe search, the blocker-evidence gate and, " +
		"on a needs-decision filing, the fork-test gate).")
}

// blockerLabel is the first label that makes the filing a claim to be blocked.
func (r *request) blockerLabel() string {
	for _, l := range r.labels {
		l = strings.TrimSpace(l)
		if low := strings.ToLower(l); low == "help wanted" || low == "question" || low == needsDecision && !r.decided {
			return l
		}
	}
	return ""
}

// cases searches for the issues of the filing's own case, and tells of those it does not trust.
func (r *request) cases(at target) ([]forge.IssueSearchResult, error) {
	found, untrusted, err := filing.Filed(at.forge, at.repo, r.key, r.raisedBy)
	for _, u := range untrusted {
		fmt.Fprintln(os.Stderr, filing.NoteUntrusted(r.repo, u.Number))
	}
	return found, err
}

func (r *request) refuseDuplicate(at target) error {
	if r.key != "" {
		found, err := r.cases(at)
		if err != nil {
			return kit.Unverifiable("exact filing-identity search failed — refuse rather than mint a possible duplicate (override with --force-new --reason)", err)
		}
		if len(found) > 0 {
			return r.caseRefusal(found)
		}
	}
	cands, err := similar(at, r.title, "dedupe search failed — refuse rather than mint a possible duplicate (override with --force-new --reason)")
	if err != nil {
		return err
	}
	dup := above(cands)
	if len(dup) == 0 {
		return nil
	}
	top, list := dup[0], ""
	for _, c := range dup {
		list += fmt.Sprintf("  - #%d (%s): %q\n", c.number, c.mark(), c.title)
	}
	return kit.Refusedf("refused: likely duplicate of #%d %q (%s). Attach your observation there instead:\n"+
		"  deskfile attach -R %s --to %d --body-file <f>\n"+
		"Candidates at/above threshold %.2f:\n%s"+
		"Override with --force-new --reason only if you can justify why this is not a duplicate.",
		top.number, top.title, top.mark(), r.repo, top.number, threshold, list)
}

func (r *request) caseRefusal(found []forge.IssueSearchResult) error {
	extra := ""
	if len(found) > 1 {
		var others []string
		for _, f := range found[1:] {
			others = append(others, fmt.Sprintf("#%d", f.Number))
		}
		extra = " (the same case is also filed as " + strings.Join(others, ", ") + " — reconcile those by hand)"
	}
	return kit.Refusedf("refused: this case is already filed as #%d in %s (exact filing identity %s) — nothing was filed%s.\n"+
		"  url: %s\n"+
		"Reconciled to the existing issue: attach new evidence there only if it adds to it:\n"+
		"  deskfile attach -R %s --to %d --body-file <f>\n"+
		"Override with --force-new --reason only if you can justify why this is a separate filing.",
		found[0].Number, r.repo, r.key, extra, kit.StripControl(found[0].URL), r.repo, found[0].Number)
}

func (at target) hasLabel(label string) (bool, error) {
	names, err := at.forge.ListLabels(at.repo)
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), label) }), err
}

// stamp is a label that says which desk an issue is from or for. A stamp that cannot be put on never stops a filing.
type stamp struct{ label, note, without, omitted, unchecked, missing, purpose string }

var (
	raisedStamp = stamp{label: "raised-by:", note: "raised-by=", without: "UNSTAMPED",
		omitted: "NOTICE: no --raised-by given — this issue is filed with " +
			"UNKNOWN provenance and no by-desk metric can attribute it. Unknown is NOT 'human-raised'; " +
			"it is the absence of an answer. Pass --raised-by <role> to record which desk raised it.",
		unchecked: "This issue reads as UNKNOWN provenance; it is could-not-check, not 'the label is absent'.",
		missing:   "This issue reads as UNKNOWN provenance.", purpose: "filed by the "}
	toStamp = stamp{label: "to:", note: "to=", without: "UNADDRESSED",
		unchecked: "This is could-not-check, not 'the label is absent'.",
		missing:   "The addressee's sweep will NOT lead with this issue until it is labelled.", purpose: "addressed to the "}
)

// resolve returns the label to put on, or "", and what the audit line says about it.
func (s stamp) resolve(at target, label string) (apply, note string) {
	bare := func(why, notice string) (string, string) {
		if notice != "" {
			fmt.Fprintln(os.Stderr, notice)
		}
		return "", s.note + s.without + ":" + why
	}
	if label == "" {
		return bare("not-requested", s.omitted)
	}
	repo, role := at.repo.Slug(), strings.TrimPrefix(label, s.label)
	present, err := at.hasLabel(label)
	if err != nil {
		return bare("could-not-check", "NOTICE: could not check whether label "+label+" exists on "+repo+" ("+err.Error()+
			") — filing "+s.without+" rather than risking a failed filing on an unverified label. "+s.unchecked)
	}
	if !present {
		return bare("label-missing", "NOTICE: label "+label+" does not exist on "+repo+" — filing "+s.without+
			" (deskfile never mints labels, and applying an unverified one could have failed the whole filing). "+s.missing+
			" Create the label once, then re-run:\n  "+createHint(at.kind, label, repo, s.purpose+role+" desk"))
	}
	return label, s.note + role
}

func createHint(kind forge.Kind, label, repo, about string) string {
	switch kind {
	case forge.KindGitHub:
		return "gh label create " + label + " --repo " + repo + " --description \"" + about + "\" --force"
	case forge.KindGitLab:
		return "glab label create --name " + label + " --repo " + repo + " --description \"" + about + "\""
	}
	return "create the label " + label + " on " + repo + " (description: \"" + about + "\") with your forge's label tool"
}

// stamps are all labels of the new issue. An unknown one the caller asked for refuses the filing.
func (r *request) stamps(a *act, at target) (specs []forge.LabelSpec, err error) {
	raised, note := raisedStamp.resolve(at, r.raisedLabel)
	a.notes[noteRaised] = note
	to, note := toStamp.resolve(at, r.toLabel)
	a.notes[noteTo] = note
	for _, l := range r.labels {
		present, err := at.hasLabel(l)
		if err != nil {
			return nil, kit.Unverifiable("cannot check whether label "+l+" exists on "+r.repo, err)
		}
		if !present {
			return nil, kit.Refused("refused: label " + l + " does not exist on " + r.repo +
				" — create it once (a human/label action) or drop --label " + l + "; deskfile never mints a label")
		}
		specs = append(specs, forge.LabelSpec{Name: l})
	}
	for _, l := range []string{raised, to} {
		if l != "" {
			specs = append(specs, forge.LabelSpec{Name: l})
		}
	}
	if r.decided {
		specs = append(specs, forge.LabelSpec{Name: deskDecided, Color: "5319e7",
			Description: "A desk took a reversible default here — see the item's Desk-decided block"})
	}
	return specs, nil
}

func (r *request) create(a *act, at target, bound *binding, rates string) error {
	labels, err := r.stamps(a, at)
	if err != nil {
		return err
	}
	if r.key != "" {
		r.text += "\n\n" + filing.Marker(r.key) + "\n"
	}
	body, err := change.WithOnBehalfOf(r.text, "", r.repo)
	if err != nil {
		return err
	}
	ref, err := at.forge.FileIssue(at.repo, forge.IssueInput{Title: r.title, Body: body})
	if err != nil && kit.IsRefused(err) {
		return err
	}
	a.sent = true
	if err != nil {
		return r.unsureCreate(at, err)
	}
	if bound == nil {
		a.row.PR = &ref.Number
	}
	if len(labels) > 0 {
		if _, err := at.forge.ApplyLabels(at.repo, ref.Number, forge.LabelChange{Target: forge.TargetIssue, Add: labels}); err != nil {
			return kit.Unverifiable("apply labels to the filed issue failed", err)
		}
	}
	if r.decided {
		if _, err := at.forge.ApplyLabels(at.repo, ref.Number, forge.LabelChange{Target: forge.TargetIssue, Remove: []string{needsDecision}}); err != nil {
			return kit.Unverifiable("the filing is labelled "+deskDecided+" AND still "+needsDecision+
				" (it stays on the driver's queue): removing "+needsDecision+" failed", err)
		}
	}
	url := kit.StripControl(ref.URL)
	var said []string
	if r.forceNew {
		said = append(said, "force-new: "+kit.StripControl(r.reason))
	}
	if r.forceFile {
		said = append(said, "force-file (rate override) by "+kit.StripControl(kit.SessionTag())+": "+kit.StripControl(r.reason))
	}
	if r.key != "" {
		said = append(said, "filing-key "+r.key)
	}
	if said = append(said, "created "+url); rates != "" {
		said = append(said, rates)
	}
	a.row.Detail = strings.Join(said, " | ")
	fmt.Println(url)
	if bound == nil {
		return nil
	}
	if err := bound.linkBack(a, url); err != nil {
		return kit.Unverifiable(fmt.Sprintf("issue filed at %s, but the back-link comment on %s could not be "+
			"confirmed — do not re-file; post it with `deskfile attach -R %s --to %d --kind pr`", url, bound.pr, bound.pr.repo, bound.pr.number), err)
	}
	return nil
}

// unsureCreate looks whether a create that failed was filed after all. Only a case has an identity to look for.
func (r *request) unsureCreate(at target, failed error) error {
	if r.key == "" {
		return kit.Unverifiable("file issue failed", failed)
	}
	found, err := r.cases(at)
	switch {
	case err != nil:
		return kit.Unverifiable("file issue failed and whether the create landed could not be read — do not re-file by hand; "+
			"re-run the same `deskfile new` (it reconciles by exact identity before it creates)", failed)
	case len(found) > 0:
		return kit.Unverifiable(fmt.Sprintf("file issue reported a failure, but #%d in %s already carries this case's filing "+
			"identity (%s) — the create landed; do not re-file (its labels were not applied)", found[0].Number, r.repo, r.key), failed)
	}
	return kit.Unverifiable("file issue failed; no open issue carries this case's filing identity yet (search indexing can lag) — "+
		"re-run the same `deskfile new`, which reconciles by exact identity before it creates", failed)
}
