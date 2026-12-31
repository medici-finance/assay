package main

// upgrade_ended.go — desks that ended by themselves: somebody closed the window, the program in it
// quit, or the whole terminal program is gone. `cellctl upgrade` clears what they left behind the way
// `cellctl up --apply` does, and never ends a program that still works.

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// lookEnded finds them. What cannot be told goes on the person's list, with what settles it.
func (u *upgrade) lookEnded() (*reconcilePlan, *deskCommsConfig) {
	u.ended = nil
	if u.lookCockpit(); !u.c.houseMechanics() { // no record says that such a desk works
		return &reconcilePlan{}, nil
	}
	comms, _ := u.c.loadDeskComms() // `up` says what is wrong with it
	probes, plan := u.c.probeUpRoles(knownRoles, comms)
	if e := commsStale(plan); e != nil {
		probes = append(probes, upProbe{Role: "comms", Kind: probeStale, Entry: e, Running: e.running()})
	}
	cellctl := "CELLS_ROOT=" + bashQuote(u.c.Root) + " cellctl "
	for _, p := range probes {
		switch {
		case p.Kind == probeStale && plan.ScanErr != nil:
			u.need("Whether %s still works cannot be told, because the programs of this machine cannot be listed: %v. This has to work: ps -A", p.Role, plan.ScanErr)
			return plan, comms
		case p.Kind == probeStale && p.planned():
			u.ended = append(u.ended, p.Role)
		case p.Kind == probeStale && p.Entry.unprobed:
			u.need("Whether %s still works cannot be told: %s. Nobody but you may be in the way of its folder %s", p.Role, staleWhy(p.Entry.Evidence, p.class()), u.c.cadenceDir(p.Role))
		case p.Kind == probeStale && p.class() == reconcileAlive && len(p.Running) > 0:
			pids := strings.ReplaceAll(joinInts(p.Running), ",", "")
			names, _ := exec.Command("ps", "-o", "comm=", "-p", strings.ReplaceAll(pids, " ", ",")).Output()
			u.need("%s ended, but it left something running (%s), and I never end a program that may be working. When it has nothing left to do, end it with: kill %s", p.Role, strings.Join(strings.Fields(string(names)), " "), pids)
		case p.Kind == probeStale:
			recover := "cadence " + u.c.Name + " recover " + p.Role
			if p.Role == "comms" {
				recover = "comms " + u.c.Name + " recover"
			}
			u.need("Whether %s still works cannot be told: %s. When you see that it does not, say so with: %s%s --confirm-stopped", p.Role, staleWhy(p.Entry.Evidence, p.class()), cellctl, recover)
		case p.Kind == probeAbsent && exists(surfaceReceiptPath(u.c.cadenceDir(p.Role))): // it could finish its record, and nobody closed it
			u.ended = append(u.ended, p.Role)
		}
	}
	return plan, comms
}

// lookCockpit: `up` could open no window for the desks.
func (u *upgrade) lookCockpit() {
	res := u.c.resolveCockpit(u.c.cockpitWant(""))
	if res.Err != "" {
		u.need("The desks would get no window: %s", res.Err)
	} else if res.Cockpit == "herdr" && exec.Command("herdr", "workspace", "list").Run() != nil {
		u.need("The desks run in Herdr, and Herdr is not running here. Start it in a terminal with: herdr")
	}
}

// tellEnded names them once.
func (u *upgrade) tellEnded() {
	var roles []string
	for _, role := range append(slices.Clone(knownRoles), "comms") {
		if slices.Contains(u.ended, role) && !slices.Contains(u.toldEnded, role) {
			roles = append(roles, role)
		}
	}
	if u.toldEnded = append(u.toldEnded, roles...); len(roles) == 1 {
		say("%s ended by itself; I clear what it left behind. Its worktrees and branches stay.", roles[0])
	} else if len(roles) > 1 {
		say("%s ended by themselves; I clear what they left behind. Their worktrees and branches stay.", listed(roles))
	}
}

func listed(names []string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// clearEnded clears what they left behind. The person said yes before.
func (u *upgrade) clearEnded() error {
	plan, comms := u.lookEnded()
	for n := 0; n < 5 && len(u.person) > 0; n++ { // a window that closes right now needs a moment
		time.Sleep(upgradePoll / 10)
		u.person = nil
		plan, comms = u.lookEnded()
	}
	if err := u.onlyYou(); err != nil || len(u.ended) == 0 {
		return err
	}
	u.tellEnded()
	stops := map[string][]byte{} // that the person set for a desk outlive it
	for _, role := range u.ended {
		stop := filepath.Join(u.c.cadenceDir(role), "STOP")
		if _, ours, err := readDownStop(stop); err == nil && !ours {
			if raw, err := os.ReadFile(stop); err == nil {
				stops[stop] = raw
			}
		}
	}
	err := u.c.reconcileApply(plan, knownRoles, comms, io.Discard)
	for stop, raw := range stops {
		err = errors.Join(err, os.WriteFile(stop, raw, 0o600))
	}
	for _, role := range u.ended {
		if err == nil && role != "comms" {
			err = removeSurfaceReceipt(u.c.cadenceDir(role))
		}
	}
	if err != nil {
		return plainf("What %s left behind could not be cleared: %v. Type `cellctl upgrade` again.", listed(u.ended), err)
	}
	return nil
}

// working lists the desks whose program lives.
func (u *upgrade) working() []string {
	if u.c.Kind == "k8s" {
		live, err := u.c.markedRoles()
		if err != nil {
			return u.c.upRoles(false)
		}
		var out []string
		for _, role := range knownRoles {
			if live[role] != 0 {
				out = append(out, role)
			}
		}
		return out
	}
	var out []string
	for _, role := range knownRoles {
		if r, err := u.c.liveCadence(role); err != nil || r.Held {
			out = append(out, role)
		}
	}
	return out
}

// watchStart says which desk is there and which one failed, while `cellctl up` brings them up one
// after the other. It ends when done is closed.
func (u *upgrade) watchStart(done <-chan struct{}) {
	isUp := u.c.roleGate(0) // what `up` itself looks at, without the wait
	began, seen, quiet := time.Now().Add(-time.Second), map[string]bool{}, time.Now()
	for last := false; !last; {
		select {
		case <-done:
			last = true
		case <-time.After(upgradePoll / 10):
		}
		var open []string
		for _, role := range u.c.upRoles(false) {
			if seen[role] {
				continue
			}
			switch _, err := isUp(role, began); {
			case err == nil:
				say("  %s runs.", role)
			case u.c.launchDied(role, began) != "": // `up` says why, when it ends
				say("  %s did not start.", role)
			default:
				open = append(open, role)
				continue
			}
			seen[role], quiet = true, time.Now()
		}
		if len(open) > 0 && !last && time.Since(quiet) > 3*upgradePoll {
			quiet = time.Now()
			say("  Still waiting for the program of %s to show up in its window. Each gets %.0f minutes.", strings.Join(open, ", then "), upDefaultLeaseWait.Minutes())
		}
	}
}
