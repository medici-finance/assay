package main

// upgrade_wait.go — how `cellctl upgrade` waits for the desks that work. It asks `drain` to let them
// finish, and says what it waits for. What it cannot read just now is no sign that a desk is idle.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

// patient reads whether a desk is idle for a run that has time.
type patient struct {
	lifecycle
	u *upgrade
}

// Idle: a look that cannot be read changes nothing about what the last one said. Only a desk that could
// never be read since this run began is taken for idle after upgradeGrace, and that only when neither
// a claim nor a program shows that it works.
func (p patient) Idle(role string) idleReading {
	u, rd := p.u, p.lifecycle.Idle(role)
	if rd.Err != nil { // a Ctrl-C ends the programs that look, too
		time.Sleep(upgradePoll / 10)
		rd = p.lifecycle.Idle(role)
	}
	if u.looks == nil {
		u.looks = map[string]*looked{}
	}
	if u.looks[role] == nil {
		u.looks[role] = &looked{}
	}
	was := u.looks[role]
	if rd.Err == nil {
		*was, u.claimsRead = looked{read: true, now: rd}, true
		return rd
	}
	_, noClaims := p.Claims()
	u.claimsRead = u.claimsRead || noClaims == nil
	why, noPrograms := rd.Err, error(nil)
	if rd.Programs, noPrograms = u.c.markedWork(role); len(rd.Programs) > 0 {
		rd.Busy = append(rd.Busy, "a program runs")
	}
	rd.Err, rd.HarnessUnmeasured = nil, true
	switch {
	case was.read, u.claimsRead && noClaims != nil, noPrograms != nil:
		u.tellBlind(why)
		rd.Busy = append(rd.Busy, "cannot be read now")
	case len(rd.Busy) > 0:
		was.since = time.Time{}
	default:
		if was.since.IsZero() {
			was.since = time.Now()
		}
		if !u.toldGrace {
			u.toldGrace = true
			say("Whether every desk is idle cannot be read here (%v). They get %s to finish, and then I close those in which no program runs.", why, upgradeGrace)
		}
		if time.Since(was.since) < upgradeGrace {
			rd.Busy = append(rd.Busy, "cannot be read")
		}
	}
	if rd.Mode == "" {
		rd.Mode = "interactive"
	}
	was.now = rd
	return rd
}

// looked is what the looks at a desk said.
type looked struct {
	read  bool        // one of them could be read
	since time.Time   // it seems idle and cannot be read
	now   idleReading // the last one
}

func (u *upgrade) tellBlind(why error) {
	if !u.toldBlind {
		u.toldBlind = true
		say("What the desks do cannot be read just now. I look again until it can, and close none before. (%s)", ending(why.Error(), 1))
	}
}

// finish waits until no desk has work left, and lets none take new work.
// late: at its last look a program of a desk that is gone still ran.
func (u *upgrade) finish() (late bool, err error) {
	verbs, began, said := u.c.lifecycleVerbs(), time.Now(), false
	verbs.lifecycle = patient{verbs.lifecycle, u}
	for {
		if late, err = u.clearEnded(); err != nil {
			return false, err
		}
		working := u.working()
		if len(working) == 0 { // a claim of a desk that ended waits for the next one of its kind
			return late, nil
		}
		if !said {
			said = true
			say("Letting running work finish; the desks take nothing new.")
		}
		if err := u.know(working); err != nil {
			return false, err
		}
		r := verbs.drain(drainOpts{Roles: working, Since: began, Timeout: upgradeGrace, HandoffWait: min(drainDefaultHandoffWait, upgradeGrace), Owner: upgradeOwner}).Result
		stopped, busy := drained(r)
		for _, role := range stopped {
			if !slices.Contains(u.st.Stopped, role) {
				u.st.Stopped = append(u.st.Stopped, role)
			}
		}
		if err := u.save(); err != nil || r.Outcome == cellop.OK {
			return late, err
		}
		if r.Reason != nil && (*r.Reason == cellop.ReasonRoleBusy || *r.Reason == cellop.ReasonUnmeasured) {
			u.tellBusy(busy)
			time.Sleep(upgradePoll / 10)
			continue
		}
		if _, err := u.clearEnded(); err == nil && len(u.ended) > 0 { // one ended while it was asked
			continue
		}
		why := ""
		if r.Detail != nil {
			why = *r.Detail
		}
		return false, plainf("The desks could not be closed: %s\nNothing else was changed. Type `cellctl upgrade` again.", why)
	}
}

// drained says which desks a drain stopped, and which are at work, sorted. A stop that was held back is
// of a desk that has no work left.
func drained(r cellop.Result) (stopped, busy []string) {
	for _, a := range r.Actions {
		kind, role, _ := strings.Cut(a.ID, ":")
		switch {
		case kind == "stop" && a.Outcome == cellop.ActionOK:
			stopped = append(stopped, role)
		case kind == "stop" && a.Outcome == cellop.ActionFailed, kind == "wait" && a.Outcome != cellop.ActionOK:
			busy = append(busy, role)
		}
	}
	slices.Sort(busy)
	return stopped, busy
}

// tellBusy names the desks that work, and the programs in them: one of these may be only a helper, such
// as a language server, that never ends by itself. Programs that come and go are not told each time.
func (u *upgrade) tellBusy(roles []string) {
	first := len(roles) > 0 && !slices.Equal(roles, u.toldBusy)
	if first {
		u.toldBusy = roles
		instead := " To stay with the old version instead: Ctrl-C, and then the same command with --back at its end."
		if u.st.Back {
			instead = ""
		}
		say("Still at work: %s. I wait as long as that takes.%s", strings.Join(roles, " "), instead)
	}
	table, _ := programTable()
	var tell []leftover
	seen := map[string]bool{}
	for _, role := range roles {
		if u.looks[role] == nil {
			continue
		}
		var tops []int
		all := u.looks[role].now.Programs
		for _, pid := range all {
			if is, ok := table[pid]; ok && !slices.Contains(all, is.parent) {
				tops = append(tops, pid)
			}
		}
		for _, pid := range tops {
			key := fmt.Sprint(pid, table[pid].since)
			if seen[key] = true; !u.toldPrograms[key] && (first || u.seenPrograms[key]) {
				tell = append(tell, leftover{Marked: cellstop.Marked{PID: pid, Role: role}, what: table.tell(pid, tops)})
				if u.toldPrograms == nil {
					u.toldPrograms = map[string]bool{}
				}
				u.toldPrograms[key] = true
			}
		}
	}
	if u.seenPrograms = seen; len(tell) > 0 {
		say("These programs run there. One that is only a helper, such as a language server, may never end by itself; then end it in another window: kill %s%s", pids(tell), lines(tell))
	}
}

// unfinishedUpgrade is the line of `cellctl up` that says why the desks may not start.
func (c *Cell) unfinishedUpgrade() string {
	if !exists((&upgrade{dir: upgradeDir(c)}).statePath()) {
		return ""
	}
	return unfinished(c.Name) + "\n"
}

func unfinished(cell string) string {
	return fmt.Sprintf("An upgrade of this cell is unfinished. To go on with it: cellctl upgrade %[1]s   To go back: cellctl upgrade %[1]s --back", bashQuote(cell))
}
