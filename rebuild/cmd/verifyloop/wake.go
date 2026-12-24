package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

type wakeState int

const (
	noWake wakeState = iota
	fires
	holds
	unknown
)

// wake is whether a brief that failed or is held may be verified again now, and with which rows.
type wake struct {
	state                  wakeState
	reason                 string
	held, runnable, passed string
}

const classify = "classification pass, writes a receipt"

// states reads whether an issue or a change is still open.
type states interface {
	state(outcome.Blocker) (s blockerState, why string)
}

type blockerState int

const (
	unreadBlocker blockerState = iota
	openBlocker
	closedBlocker
)

func wakeOf(r outcome.Receipt, table []outcome.RowID, deferred string, inputs outcome.Inputs, src states, repo string, now time.Time) wake {
	if r.Complete() {
		switch r.Wake {
		case outcome.WakeRecheck:
			return wake{state: fires, reason: "recheck: " + strings.TrimSpace(r.RecheckReason)}
		case outcome.WakeActionDone, outcome.WakeDeadline:
			return timedWake(r, table, deferred, inputs, now)
		}
	}
	ref := strings.TrimSpace(r.BlockerRef)
	if !r.Complete() || ref == "" {
		return wake{reason: classify}
	}
	next := "; next: " + r.NextActor()
	switch same, why := r.Unchanged(inputs); same {
	case outcome.Changed:
		return wake{state: fires, reason: "inputs changed: " + strings.TrimPrefix(why, "changed ")}
	case outcome.Unreadable:
		return wake{state: unknown, reason: "inputs " + why + " — held, never rounded to unchanged" + next}
	}
	switch s, why := readBlocker(ref, repo, src); s {
	case closedBlocker:
		return wake{state: fires, reason: "blocker closed: " + ref}
	case unreadBlocker:
		return wake{state: unknown, reason: "blocker " + ref + " could-not-check: " + why + " — held, never read as closed" + next}
	}
	return holdRows(r, table, deferred, "blocker "+ref+" open ("+r.BlockerKind+")"+next+"; wakes when "+ref+" closes or a declared input changes")
}

func readBlocker(raw, repo string, src states) (blockerState, string) {
	owner, name, _ := strings.Cut(strings.TrimSpace(repo), "/")
	ref, err := outcome.ParseBlocker(raw, owner, name)
	switch {
	case err != nil:
		return unreadBlocker, "blocker_ref " + strconv.Quote(raw) + " is not a reference"
	case ref.Repo.Owner == "" || ref.Repo.Name == "":
		return unreadBlocker, "blocker_ref " + ref.Raw + " names no repository to read it in"
	case ref.Kind == "run":
		return unreadBlocker, "blocker_ref " + ref.Raw + " is a run, which has no open/closed state"
	}
	s, why := src.state(ref)
	if s == unreadBlocker && strings.TrimSpace(why) == "" {
		why = "the issue-state read returned no state"
	}
	return s, why
}

// timedWake is for a receipt that waits for a day, or for an action nothing here can observe.
func timedWake(r outcome.Receipt, table []outcome.RowID, deferred string, inputs outcome.Inputs, now time.Time) wake {
	base := "blocker: " + r.BlockerKind
	if strings.TrimSpace(r.BlockerRef) != "" {
		base += " (ref " + r.BlockerRef + ")"
	}
	base += "; next: " + r.NextActor() + "; wakes on " + r.Wake + " — "
	if r.Wake == outcome.WakeActionDone {
		return wake{state: unknown, reason: base + "could-not-check: cannot observe action " + r.BlockerRef}
	}
	reached, err := r.DeadlineReached(now)
	switch {
	case err != nil:
		return wake{state: unknown, reason: base + "could-not-check: unparseable deadline " + r.Deadline}
	case reached:
		return wake{state: fires, reason: base + "woke: deadline " + r.Deadline + " reached"}
	}
	if len(r.Rows) > 0 && (r.RowsPassed > 0 || len(r.RowResults) > 0) {
		switch same, why := r.Unchanged(inputs); same {
		case outcome.Changed:
			return wake{state: fires, reason: "inputs changed: " + strings.TrimPrefix(why, "changed ")}
		case outcome.Unreadable:
			return wake{state: unknown, reason: "prior row results need unchanged inputs: " + why}
		}
	}
	return holdRows(r, table, deferred, base+"deadline "+r.Deadline+" not yet reached")
}

func without(ids, drop []outcome.RowID) []outcome.RowID {
	return slices.DeleteFunc(slices.Clone(ids), func(id outcome.RowID) bool { return slices.Contains(drop, id) })
}

func list(ids []outcome.RowID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = string(id)
	}
	return strings.Join(names, ",")
}

// holdRows holds a brief, or only the rows the receipt names when others were never judged.
func holdRows(r outcome.Receipt, table []outcome.RowID, deferred, reason string) wake {
	rest, err := r.Pending(table)
	if err != nil {
		return wake{state: unknown, reason: reason + " — row coverage could-not-check: " + err.Error()}
	}
	passed := without(without(table, r.Rows), rest)
	var offline []outcome.RowID
	for note := range strings.SplitSeq(deferred, ";") {
		if id, _, ok := strings.Cut(strings.TrimSpace(note), ":"); ok {
			offline = append(offline, outcome.RowID(id))
		}
	}
	rest = without(rest, offline)
	w := wake{state: holds, reason: reason, held: list(r.Rows)}
	if len(r.Rows) > 0 && len(rest) > 0 {
		w.state, w.runnable, w.passed = fires, list(rest), list(passed)
		w.reason += " — holding rows " + w.held + "; dispatching runnable row(s) " + w.runnable
	}
	return w
}

// trustedRecheck gives the reason of a request to look again that the verifier itself recorded for this repository.
func trustedRecheck(r outcome.Receipt, repo string) string {
	reason, who := strings.TrimSpace(r.RecheckReason), ""
	if r.Complete() && r.Wake == outcome.WakeRecheck {
		who, _ = kit.RoleAppLogin(role)
	}
	if who == "" || !forge.SameActor(r.Verifier, who) || repo == "" || !strings.EqualFold(r.Repo, repo) {
		return ""
	}
	return reason
}
