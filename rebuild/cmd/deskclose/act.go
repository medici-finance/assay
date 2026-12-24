package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	worker   = "worker"
	reviewer = "reviewer"
	verifier = "verifier"

	needsDecision  = "needs-decision"
	decisionNeeded = "decision-needed" // the older spelling
	humanDecided   = "human-decided"

	notPlanned = "not_planned"
	completed  = "completed"
)

// session is the one credential of this run, minted for the first repository opened.
var session struct {
	role string
	cred *forge.RoleCredential
}

func open(slug string) (forge.Forge, forge.Repo, error) {
	repo := forge.RepoOf(slug)
	if session.cred == nil {
		role, _, err := cred.SessionRole("deskclose")
		if err != nil {
			return nil, repo, kit.Refused("refused: deskclose could not resolve which App role this session acts under (" + err.Error() +
				") — it closes other people's items and will not do so under a guessed identity. Run inside a " +
				"booted desk window (DESK_LOOP set) whose role the roster binds to an App.")
		}
		session.role = role
		c, err := forge.VerbCredential("deskclose", role, slug)
		if err != nil {
			return nil, repo, err
		}
		session.cred = &c
	}
	f, _, err := session.cred.Open(session.role, slug)
	return f, repo, err
}

// item is an issue or change as last read.
type item struct{ *forge.Issue }

func (i item) closed() bool { return strings.EqualFold(i.State, "closed") }

func (i item) kind() kit.TargetKind {
	if i.IsPullRequest {
		return kit.TargetChange
	}
	return kit.TargetIssue
}

func (i item) has(label string) bool {
	for _, l := range i.Labels {
		if strings.EqualFold(strings.TrimSpace(l), label) {
			return true
		}
	}
	return false
}

// pending lists the labels that keep the item on the decision queue.
func (i item) pending() (on []string) {
	for _, l := range []string{needsDecision, decisionNeeded} {
		if i.has(l) {
			on = append(on, l)
		}
	}
	return on
}

func fetch(slug string, n int, kind kit.TargetKind) (item, error) {
	f, repo, err := open(slug)
	if err != nil {
		return item{}, err
	}
	var got *forge.Issue
	hint := ""
	if kind != "" {
		got, err = f.GetIssueTyped(repo, n, kind)
	} else {
		got, err = f.GetIssue(repo, n)
		hint = " State which kind you mean: " + itemref.Forms + "."
	}
	if err != nil {
		return item{}, kit.Unverifiablef(err, "could-not-check: cannot read %s#%d — its labels and state are unknown, so it is not "+
			"closeable (an unread precondition is never a satisfied one).%s", slug, n, hint)
	}
	return item{got}, nil
}

// refuseDecision refuses an item that a human reads one at a time.
func refuseDecision(repo string, it item) error {
	for _, l := range []string{needsDecision, decisionNeeded, humanDecided} {
		if it.has(l) {
			return kit.Refusedf("refused: %s#%d carries the %q label. Decision items exit through the decision digest "+
				"where a human reads them one at a time — never through a dedupe or "+
				"supersession sweep. This refusal has no override in any mode, including a manifest row.", repo, it.Number, l)
		}
	}
	return nil
}

// act is one run of a lane on one item. Each of its steps is a line of the audit log.
type act struct {
	lane, repo string
	number     int
	kind       kit.TargetKind
	dry        bool
	title      string
}

func (c *call) act() *act {
	return &act{lane: c.Name(), repo: c.repo, number: c.number, kind: c.kind, dry: c.dry}
}

func (a *act) log(result, detail string) {
	_ = kit.Log(kit.Entry{Tool: "deskclose", Verb: a.lane, Result: result, Detail: kit.StripControl(detail), Repo: a.repo,
		PR: &a.number, Title: a.title, ArgsDigest: kit.ArgsDigest(os.Args[1:])})
}

// fail logs err and returns it. Without a result the exit code of err decides.
func (a *act) fail(err error, result ...string) error {
	r := kit.ResultUnwritten
	switch {
	case len(result) > 0:
		r = result[0]
	case kit.IsRefused(err):
		r = kit.ResultRefused
	case kit.IsRateLimited(err):
		r = kit.ResultRateLimited
	case kit.IsDisabled(err):
		r = kit.ResultDisabled
	}
	a.log(r, err.Error())
	return err
}

func (a *act) say(format string, args ...any) {
	fmt.Printf("%s\n", fmt.Sprintf(format, args...))
}

func (a *act) shown() string { return shown(a.repo, a.number, a.kind) }

// read fetches the item and from then on knows its title.
func (a *act) read() (item, error) {
	it, err := fetch(a.repo, a.number, a.kind)
	if err != nil {
		return it, a.fail(err, kit.ResultUnwritten)
	}
	a.title = it.Title
	return it, nil
}

// readOpen also settles what every lane settles first: a closed item is done, a decision item is refused.
func (a *act) readOpen(closed string) (it item, done bool, err error) {
	if it, err = a.read(); err != nil {
		return it, false, err
	}
	a.kind = it.kind()
	if it.closed() {
		a.noop(closed, "already closed")
		return it, true, nil
	}
	if err := refuseDecision(a.repo, it); err != nil {
		return it, false, a.fail(err)
	}
	return it, false, nil
}

const alreadyClosed = "already closed — idempotent no-op"

func (a *act) noop(detail, said string) {
	a.log(kit.ResultNoop, detail)
	a.say("noop\t%s\t%s", a.shown(), said)
}

func (a *act) dryRun(detail, format string, args ...any) {
	a.log(kit.ResultDryRun, joined("dry-run: verified, wrote nothing", detail))
	a.say("dry-run\t%s\t"+format, append([]any{a.shown()}, args...)...)
}

func joined(detail, more string) string {
	if strings.TrimSpace(more) == "" {
		return detail
	}
	return detail + "; " + more
}

// write passes the write budget and does one change. deferred tells the log what a spent budget leaves undone.
func (a *act) write(deferred string, change func() error) error {
	if err := a.allow(a.repo, a.number, deferred); err != nil {
		return err
	}
	if err := change(); err != nil {
		return a.fail(err, kit.ResultUnverifiable)
	}
	return nil
}

func (a *act) allow(repo string, n int, deferred string) error {
	err := kit.AllowWrite("deskclose", repo, n)
	if err != nil {
		a.log(kit.ResultRateLimited, deferred+err.Error())
	}
	return err
}

func comment(slug string, n int, kind kit.TargetKind, body string) error {
	f, repo, err := open(slug)
	if err != nil {
		return err
	}
	if _, err := f.PostCommentTyped(repo, n, kind, body); err != nil {
		return kit.Unverifiablef(err, "could-not-check: the pre-close comment on %s#%d may or may not have posted", slug, n)
	}
	return nil
}

func (a *act) comment(body string) error { return comment(a.repo, a.number, a.kind, body) }

func (a *act) label(change forge.LabelChange, failed string, args ...any) error {
	f, repo, err := open(a.repo)
	if err != nil {
		return err
	}
	change.Target = a.kind
	if _, err := f.ApplyLabels(repo, a.number, change); err != nil {
		return kit.Unverifiablef(err, failed, args...)
	}
	return nil
}

func (a *act) addLabel(spec forge.LabelSpec) error {
	return a.label(forge.LabelChange{Add: []forge.LabelSpec{spec}},
		"could-not-check: applying %q to %s#%d did not confirm", spec.Name, a.repo, a.number)
}

func (a *act) requestClose(reason string) error {
	f, repo, err := open(a.repo)
	if err != nil {
		return err
	}
	if a.kind == kit.TargetChange {
		reason = "" // no forge records one on a change
	}
	if err := f.CloseIssueTyped(repo, a.number, a.kind, reason); err != nil {
		return kit.Unverifiablef(err, "could-not-check: closing %s#%d did not confirm", a.repo, a.number)
	}
	return nil
}

// close closes the item after its comment was posted, and reads it again to see that it is.
func (a *act) close(reason string) error {
	if err := a.allow(a.repo, a.number, "comment posted, close deferred: "); err != nil {
		return err
	}
	err := a.requestClose(reason)
	var after item
	if err == nil {
		if after, err = fetch(a.repo, a.number, a.kind); err != nil {
			err = kit.Unverifiablef(err, "could-not-check: %s#%d was asked to close but its state could not be read back — the close is unconfirmed",
				a.repo, a.number)
		} else if after.closed() {
			return nil
		}
	}
	state, repair := "", ""
	if err == nil {
		state = kit.StripControl(after.State)
		err = fmt.Errorf("%s#%d still reads state %q after the close call — the state change did not take (postcondition failed)",
			a.repo, a.number, state)
	}
	a.log(kit.ResultUnverifiable, "partial: comment posted, close refused: "+err.Error())
	if after.Issue != nil {
		result, said := a.fileRepair(state)
		a.log(result, said)
		repair = " (" + said + ")"
	}
	return kit.Unverifiablef(err, "could-not-check: %s#%d — partial: comment posted, close refused%s", a.repo, a.number, repair)
}

// fileRepair files one issue about a close that the forge took without effect.
func (a *act) fileRepair(state string) (result, said string) {
	const not = "repair issue NOT filed — "
	f, repo, err := open(a.repo)
	if err != nil {
		return kit.ResultUnwritten, not + "could-not-check: " + err.Error()
	}
	title := fmt.Sprintf("deskclose postcondition failed: %s %d still open after close", a.kind, a.number)
	query := strings.Join(strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), " ")
	hits, err := f.SearchIssues(repo, forge.SearchIssuesInput{Query: query})
	if err != nil {
		return kit.ResultUnwritten, not + "could-not-check: the dedupe search failed: " + err.Error()
	}
	for _, h := range hits {
		if strings.EqualFold(h.State, "open") && strings.TrimSpace(h.Title) == title {
			return kit.ResultNoop, fmt.Sprintf("repair issue already open #%d", h.Number)
		}
	}
	if err := kit.AllowWrite("deskclose", a.repo, a.number); err != nil {
		return kit.ResultRateLimited, not + err.Error()
	}
	ref, err := f.FileIssue(repo, forge.IssueInput{Title: title, Body: fmt.Sprintf(repairBody, a.kind, a.number, state)})
	if err != nil {
		return kit.ResultUnverifiable, not + "could-not-check: " + err.Error()
	}
	return kit.ResultOK, fmt.Sprintf("filed repair issue #%d", ref.Number)
}

const repairBody = `deskclose asked the forge to close %s %d. The close call returned without error, but
the post-close re-read still shows the item in state %q: the close did not take.

deskclose reported this as a failure (exit 6), not success. Any comment the run posted
before the close is still on the item; the item itself was NOT closed.

What is needed: someone with the right access confirms why the forge accepted the close
without applying it (a permission or kind mismatch, a protection rule, a workflow that
re-opens bot closes), fixes that cause, and re-runs the close. Close this issue once the
item reads closed.
`

// outboundRefused reports that the check on outgoing text refused a write, so that nothing was sent.
func outboundRefused(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if de, ok := err.(*kit.DeskError); ok && de.Code == kit.ExitRefused {
			return true
		}
	}
	return false
}
