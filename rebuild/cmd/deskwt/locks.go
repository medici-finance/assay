package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const beaconFresh = 60 * time.Minute

// lockSession is the session that a lock's reason names as session=<id>, or "".
func lockSession(reason string) string {
	const punct = "()[]{},;:\"'"
	for word := range strings.FieldsSeq(reason) {
		id, ok := strings.CutPrefix(strings.Trim(word, punct), "session=")
		if id = strings.Trim(id, punct); ok && id != "" {
			if !plainName(id) {
				return ""
			}
			return id
		}
	}
	return ""
}

func quoteReason(reason string) string {
	if strings.TrimSpace(reason) == "" {
		return "(no reason given)"
	}
	return `"` + reason + `"`
}

// beacons judges locks by the roster files that sessions keep fresh and, past a limit, by age.
type beacons struct {
	dir    string // "" when it cannot be read
	locked map[string]time.Time
	limit  time.Duration // 0 is none
}

func (r *repo) beacons(limit time.Duration) beacons {
	b := beacons{locked: r.lockTimes(), limit: limit}
	if state, err := kit.StateDir(); err == nil {
		dir := filepath.Join(state, "roster")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			b.dir = dir
		}
	}
	return b
}

// blind is how a warning goes on when there are no beacons to read.
func (b beacons) blind() string {
	if b.limit > 0 {
		return " (falling back to --lock-ttl " + b.limit.String() + ")"
	}
	return " (and --lock-ttl is disabled, so no lock can be judged stale)"
}

func (b beacons) updated(session string) (at time.Time, absent bool, err error) {
	raw, err := os.ReadFile(filepath.Join(b.dir, session+".json"))
	if err != nil {
		return at, os.IsNotExist(err), err
	}
	var beacon struct{ Updated string }
	if err := json.Unmarshal(raw, &beacon); err != nil {
		return at, false, err
	}
	at, err = time.Parse(time.RFC3339, strings.TrimSpace(beacon.Updated))
	return at, false, err
}

// judge says whether the session that locked a worktree is proven gone.
func (b beacons) judge(rt, reason string) (stale bool, why string) {
	if strings.TrimSpace(reason) == addLock {
		return false, `git's in-flight "initializing" add lock — never retired`
	}
	if session := lockSession(reason); session != "" && b.dir != "" {
		at, absent, err := b.updated(session)
		if absent {
			return true, "session " + session + " is gone: no roster beacon for it"
		}
		age := time.Since(at)
		if err == nil && age <= beaconFresh {
			return false, "session " + session + " is live (roster beacon updated " + roundAge(age) + " ago)"
		}
		if err == nil {
			return true, fmt.Sprintf("session %s is gone: roster beacon last updated %s ago, past the %s freshness window",
				session, roundAge(age), beaconFresh)
		}
	}
	if b.limit <= 0 {
		return false, "no evidence the locking session is gone (--lock-ttl is disabled)"
	}
	if at, ok := b.locked[rt]; ok && time.Since(at) > b.limit {
		return true, fmt.Sprintf("lock taken %s ago, past the --lock-ttl %s", roundAge(time.Since(at)), b.limit)
	}
	return false, "no evidence the locking session is gone, and the lock is inside --lock-ttl " + b.limit.String()
}

// callersLock says whether this session took a lock. orGone also takes one whose session is proven gone.
func (r *repo) callersLock(rt, reason string, orGone bool) (bool, string) {
	if strings.TrimSpace(reason) == addLock {
		return false, `it is git's in-flight "initializing" add lock — never retired`
	}
	session := lockSession(reason)
	switch {
	case session == "" && orGone:
		return false, "it names no session, so no owner can be matched or proven gone"
	case session == "":
		return false, "it names no session, so no owner can be matched"
	case session == kit.ResolveSessionName(""):
		return true, "the caller is the locking session " + session
	case !orGone:
		return false, "it belongs to session " + session + ", not the caller — a roster beacon is not proof that session is gone (a clean, " +
			"pushed tree of a dead session is reaped by `deskwt prune --reap-dead-sessions` once it has been idle past --min-idle, 1h by " +
			"default; try --dry-run first, it sweeps every ownerless tree)"
	}
	stale, why := r.beacons(0).judge(rt, reason)
	if !stale {
		why = "the owner is not the caller and not proven gone: " + why
	}
	return stale, why
}

func (r *repo) lockFor(session, rt string) error {
	if err := r.lock("deskwt add live session (deskwt add session="+session+")", rt); err != nil {
		return kit.Unverifiable("git worktree lock failed for "+rt, err)
	}
	locks, err := r.locks()
	if err != nil {
		return err
	}
	if _, ok := locks[rt]; !ok {
		return kit.Unverifiable("git worktree lock reported success but "+rt+" is not locked", nil)
	}
	return nil
}

type retiredLock struct{ path, reason, why string }

// retireStaleLocks unlocks the worktrees whose lock is proven stale, except those named.
func (r *repo) retireStaleLocks(cwd string, limit time.Duration, dryRun bool, except map[string]bool) (done []retiredLock, warns []string, err error) {
	locks, err := r.locks()
	if err != nil || len(locks) == 0 {
		return nil, nil, err
	}
	b := r.beacons(limit)
	if b.dir == "" {
		warns = append(warns, "roster beacons are unreadable — no session-death evidence this sweep"+b.blind())
	}
	var tried []retiredLock
	for _, rt := range sortedKeys(locks) {
		if r.protected(cwd, rt) != "" || except[rt] {
			continue
		}
		stale, why := b.judge(rt, locks[rt])
		if !stale {
			continue
		}
		if dryRun {
			why += " [dry-run: not unlocked]"
		} else if err := r.unlock(rt); err != nil {
			warns = append(warns, "could not unlock "+rt+" ("+why+"): "+err.Error())
			continue
		}
		tried = append(tried, retiredLock{rt, locks[rt], why})
	}
	if len(tried) == 0 || dryRun {
		return tried, warns, nil
	}
	after, err := r.locks()
	if err != nil {
		var said []string
		for _, l := range tried {
			if err := r.lock(l.reason, l.path); err != nil {
				said = append(said, "lock could not be restored on "+l.path+": "+err.Error())
			} else {
				said = append(said, "lock restored on "+l.path+" with the original reason")
			}
		}
		return nil, warns, kit.Unverifiable("lock reclaim verification failed; "+strings.Join(said, "; "), err)
	}
	for _, l := range tried {
		if _, still := after[l.path]; still {
			warns = append(warns, "unlock reported success but "+l.path+" is still locked — left alone")
			continue
		}
		done = append(done, l)
	}
	return done, warns, nil
}
