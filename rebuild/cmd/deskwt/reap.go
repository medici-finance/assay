package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// verdict says whether --reap-dead-sessions takes a worktree, and why.
type verdict struct {
	path, session, role, branch, reason string // branch is the local branch that went with it
	reap                                bool
}

func (v verdict) String() string {
	word, owner, role := "KEEP", v.session, ""
	if v.reap {
		word = "REAP"
	}
	if owner == "" {
		owner = "unowned"
	}
	if v.role != "" {
		role = " — role " + v.role
	}
	return "  " + word + " " + v.path + " — session " + owner + role + " — " + v.reason
}

// judge reaps a worktree only if no live session owns it and everything in it is clean and on the remote.
func (h *history) judge(b beacons, rt string, lock *string, c claim) verdict {
	v := verdict{path: rt, role: roleOfPath(rt)}
	if lock != nil {
		v.session = lockSession(*lock)
	}
	keep := func(why string) verdict {
		v.reason += why
		return v
	}
	switch {
	case c.holds():
		return keep("held: " + c.why)
	case lock != nil:
		stale, why := b.judge(rt, *lock)
		switch {
		case stale:
			v.reason = "dead session: " + why
		case c.released() && strings.TrimSpace(*lock) != addLock:
			v.reason = "released run: " + c.why + " (lock: " + why + ")"
		default:
			return keep("held: " + why)
		}
	case c.released():
		v.reason = "released run: " + c.why
	default:
		v.reason = "unowned: no live-session lock on this worktree"
	}
	dirty, err := h.dirty(rt, true)
	if err != nil {
		return keep("; " + unread + "unverifiable working-tree status: " + err.Error())
	}
	if dirty != "" {
		return keep("; dirty (uncommitted or untracked files present)")
	}
	pushed, why, err := h.pushed(rt, v.session != "" || c.released())
	if err != nil {
		return keep("; " + unread + err.Error())
	}
	if !pushed {
		return keep("; " + why)
	}
	v.reap = true
	return keep("; safe to reap: clean working tree, " + why)
}

// pushed says whether the HEAD of a worktree is on the remote. owned is set when a session or run that is over owned it: only
// then does any remote ref prove a detached HEAD, and only if nothing else is in the checkout.
func (h *history) pushed(rt string, owned bool) (ok bool, why string, err error) {
	unknown := func(what string, err error) (bool, string, error) { return false, "", kit.Unverifiable(what, err) }
	checkout, err := h.at(rt)
	if err != nil {
		return unknown("cannot open the worktree to check whether HEAD is pushed", err)
	}
	branch, err := branchOf(checkout)
	if err != nil {
		return unknown("cannot resolve worktree branch", err)
	}
	if branch == "" && owned {
		entries, err := inventory(rt, "ls-files", "--stage", "-z")
		if err != nil {
			return unknown("cannot inventory review index", err)
		}
		if strings.HasPrefix(entries, "160000 ") || strings.Contains(entries, "\x00160000 ") {
			return false, "review submodules require separate preservation", nil
		}
		ignored, err := ignoredFiles(rt)
		if err != nil {
			return unknown("cannot inventory ignored review files", err)
		}
		if ignored != "" {
			return false, "ignored review files require owner evidence handoff", nil
		}
		head, err := checkout.Resolve("HEAD")
		if err != nil {
			return unknown("cannot resolve detached HEAD", err)
		}
		if _, err := h.at(h.dir); err != nil {
			return false, "", err
		}
		refs, err := h.onRemote(head)
		if err != nil {
			return unknown("cannot prove detached HEAD on a remote-tracking ref", err)
		}
		if len(refs) == 0 {
			return false, "detached HEAD is not reachable from any remote-tracking ref", nil
		}
		return true, "detached HEAD is reachable from remote-tracking ref " + refs[0], nil
	}
	upstream, noUpstream := checkout.Upstream()
	if noUpstream == nil {
		on, err := h.headReaches(rt, upstream)
		if err != nil {
			return unknown("cannot compare HEAD with its upstream "+upstream, err)
		}
		if on {
			return true, "HEAD is reachable from its upstream " + upstream, nil
		}
	}
	on, err := h.headReaches(rt, mainRef)
	switch {
	case err != nil:
		return unknown("cannot compare HEAD with "+mainRef, err)
	case on:
		return true, "HEAD is reachable from " + mainRef, nil
	case branch == "":
		return false, "detached remote proof requires a named inactive session lock", nil
	case noUpstream != nil:
		return false, "no-upstream-and-not-on-main (this branch has no upstream and HEAD is not reachable from " + mainRef + ")", nil
	case upstream == mainRef:
		return false, "unpushed (HEAD is not reachable from its upstream " + mainRef + ")", nil
	}
	return false, "unpushed (HEAD is not reachable from its upstream " + upstream + ", nor from " + mainRef + ")", nil
}

// reap deletes a worktree and names its branch if its upstream has all of it.
func (h *history) reap(rt string, locked bool) (branch string, err error) {
	if locked {
		if err := h.unlock(rt); err != nil {
			return "", kit.Unverifiable("cannot unlock the dead session's worktree "+rt, err)
		}
	}
	if checkout, err := h.at(rt); err == nil {
		if b, err := branchOf(checkout); err == nil && b != "" {
			if upstream, err := checkout.Upstream(); err == nil {
				if all, err := checkout.IsAncestor(b, upstream); err == nil && all {
					branch = b
				}
			}
		}
	}
	delete(h.open, rt)
	if err := deleteTree(rt); err != nil {
		return "", err
	}
	return branch, nil
}

// husk is an entry whose worktree is still a directory but has lost its .git file.
type husk struct {
	path, reason, hold string // reason is its lock's
	locked             bool
}

func (h husk) line(dryRun bool) string {
	verb, tense := "cleared", "was"
	if dryRun {
		verb, tense = "would clear", "would be"
	}
	line := verb + " stale registration " + h.path + " — worktree directory exists but its .git file is gone (directory left on disk, untouched)"
	if h.locked {
		line += "; its lock " + tense + " retired by the reclaim pass first"
	}
	return line
}

func (h *history) husks(cwd string, roots []string, locks map[string]string) (found []husk) {
	for _, rt := range roots {
		if h.protected(cwd, rt) != "" {
			continue
		}
		if _, err := os.Stat(rt); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(rt, ".git")); !os.IsNotExist(err) {
			continue
		}
		e := husk{path: rt}
		e.reason, e.locked = locks[rt]
		if admin, err := h.registry().confirm(rt); err != nil {
			e.hold = unread + err.Error()
		} else {
			e.hold = h.headHold(h.shared, admin, func(head string) string {
				if h.onMain == nil {
					return unread + "detached HEAD, and the sweep could not build the " + mainRef + " ancestor set"
				}
				if !h.onMain[head] {
					return "detached HEAD " + head[:12] + " is not reachable from " + mainRef + wouldStrand
				}
				return ""
			})
		}
		found = append(found, e)
	}
	return found
}

// clearHusks drops the entries that can go. An entry whose lock this sweep retired gets it back if it cannot.
func (s *sweep) clearHusks(husks []husk) error {
	retired := map[string]string{}
	for _, l := range s.locksGone {
		retired[l.path] = l.reason
	}
	var clear []string
	entries := map[string]husk{}
	for _, e := range husks {
		_, unlocked := retired[e.path]
		if e.hold == "" && e.locked && !unlocked {
			e.hold = "locked — the default sweep never retires a lock; --reclaim-stale-locks clears this registration once the lock is PROVEN stale"
			if strings.TrimSpace(e.reason) == addLock {
				e.hold = "locked with git's in-flight `worktree add` lock (\"initializing\") — never retired by any sweep arm"
			}
		}
		if e.hold != "" {
			s.skip(e.path, "stale registration (its .git file is gone): "+e.hold)
			if e.locked {
				s.lockedHeld++
			}
			continue
		}
		clear, entries[e.path] = append(clear, e.path), e
	}
	if len(clear) == 0 {
		return nil
	}
	if s.dryRun {
		for _, rt := range clear {
			s.husksGone = append(s.husksGone, entries[rt])
		}
		return nil
	}
	left := clear
	if _, err := gitIn(s.dir, "worktree", "prune"); err != nil {
		s.warn("git worktree prune failed while clearing stale registrations: %v", err)
	} else if set, err := s.registered(); err != nil {
		for _, rt := range clear {
			s.warn("stale registration %s: deregistration unverifiable after prune: %v", rt, err)
		}
	} else {
		left = nil
		for _, rt := range clear {
			if set[rt] {
				s.warn("stale registration %s is still registered after prune (not counted as cleared)", rt)
				left = append(left, rt)
			} else {
				s.husksGone = append(s.husksGone, entries[rt])
			}
		}
	}
	return s.relock(left, retired)
}

func (s *sweep) relock(paths []string, retired map[string]string) (err error) {
	for _, rt := range paths {
		reason, was := retired[rt]
		if !was {
			continue
		}
		if failed := s.lock(reason, rt); failed != nil {
			failed = kit.Unverifiable("stale registration "+rt+" lock could not be restored; stopping before further pruning", failed)
			s.warn("%v", failed)
			err = errors.Join(err, failed)
			continue
		}
		s.warn("stale registration %s survived the clearing; its lock was restored with the original reason", rt)
	}
	return err
}
