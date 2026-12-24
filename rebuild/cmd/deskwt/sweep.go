package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/reviewhome"
)

// sweepOptions are what prune's flags ask for.
type sweepOptions struct {
	reclaimLocks, reapDead, dryRun                   bool
	noBranches, branchesOnly, noMaintenance, noCache bool
	lockLimit, recent, idle                          time.Duration
	cells                                            string
}

type skipped struct{ path, reason string }

// sweep is one pass of prune, and its result.
type sweep struct {
	sweepOptions
	*history
	cwd string

	bookkept, removed, reaped int
	lockedHeld, parentsGone   int

	skips     []skipped
	warns     []string
	locksGone []retiredLock
	husksGone []husk
	verdicts  []verdict
	deleted   int // local branches of reaped worktrees
	gone      []string
	reviews   reviews
	branches  branches
	caches    caches
}

func (s *sweep) skip(rt, reason string) { s.skips = append(s.skips, skipped{rt, reason}) }

func (s *sweep) warn(format string, args ...any) {
	s.warns = append(s.warns, fmt.Sprintf(format, args...))
}

// taking is a worktree that this sweep deleted and git still lists.
type taking struct {
	path, branch string
	reaped       bool
}

func (r *repo) sweep(cwd string, o sweepOptions) (*sweep, error) {
	s := &sweep{sweepOptions: o, cwd: cwd}
	if o.branchesOnly {
		s.history = r.history()
		s.gcBranches()
		s.branches.only = true
		return s, nil
	}
	trees, err := s.tidy(r)
	if err != nil {
		return s, err
	}
	if s.settle(s.judgeAll(trees)) {
		s.parents()
		if !o.noCache {
			s.caches = s.sweepCaches()
		}
		if !o.noBranches {
			s.gcBranches()
		}
	}
	return s, nil
}

// bookkeep has git drop the entries whose directories are gone, and counts them.
func (r *repo) bookkeep(dryRun bool, when string) (n int, err error) {
	args := []string{"worktree", "prune", "--verbose"}
	if dryRun {
		args = append(args, "--dry-run")
	}
	run := kit.Run(kit.ToolCall{Name: "git", Args: args, Dir: r.dir})
	if run.Failed() {
		return 0, kit.Unverifiable("git worktree prune (bookkeeping"+when+") failed", run.Fail(kit.ExitUnverifiable, "git %s", forge.RedactArgs(args)))
	}
	for line := range strings.SplitSeq(run.Stdout+"\n"+run.Stderr, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n, nil
}

// candidates are the worktrees to judge one by one.
type candidates struct {
	roots    []string
	locks    map[string]string
	admins   map[string]string
	noAdmins error
}

// tidy settles the registry before any worktree is judged: entries of missing directories, dead locks and lost .git files.
func (s *sweep) tidy(r *repo) (c candidates, err error) {
	if s.bookkept, err = r.bookkeep(s.dryRun, ""); err != nil {
		return c, err
	}
	list := func() (err error) {
		if c.roots, err = r.roots(); err == nil {
			c.locks, err = r.locks()
		}
		return err
	}
	if err := list(); err != nil {
		return c, err
	}
	s.history = r.history()
	if s.onMain == nil {
		s.warn("%s", unread+mainRef+" history unreadable, so NO worktree can be proven merged — every candidate is held and nothing is removed: "+
			s.unread.Error())
	}
	husks := s.husks(s.cwd, c.roots, c.locks)
	c.admins, c.noAdmins = r.adminDirs()
	if s.reclaimLocks {
		except := map[string]bool{}
		for _, e := range husks {
			except[e.path] = e.locked && e.hold != ""
		}
		for rt := range c.locks {
			except[rt] = except[rt] || c.noAdmins != nil || hasReceipt(c.admins[rt])
		}
		done, warns, err := r.retireStaleLocks(s.cwd, s.lockLimit, s.dryRun, except)
		s.locksGone, s.warns = done, append(s.warns, warns...)
		if err != nil {
			return c, err
		}
	}
	if err := s.clearHusks(husks); err != nil {
		return c, err
	}
	if len(s.locksGone) > 0 && !s.dryRun {
		more, err := r.bookkeep(false, ", after lock reclaim")
		if err != nil {
			return c, err
		}
		s.bookkept += more
		if err := list(); err != nil {
			return c, err
		}
	}
	var roots []string
	was := map[string]bool{}
	for _, e := range husks {
		was[e.path] = true
	}
	for _, rt := range c.roots {
		if !was[rt] {
			roots = append(roots, rt)
		}
	}
	c.roots = roots
	return c, nil
}

func (s *sweep) judgeAll(c candidates) (taken []taking) {
	admitted, notAdmitted := s.admissions()
	b := beacons{}
	if s.reapDead {
		if b = s.beacons(s.lockLimit); b.dir == "" {
			s.warn("%s", unread+"roster beacons are unreadable, so no locked worktree can be proven to belong to a DEAD session — the reap arm "+
				"holds every locked worktree this sweep"+b.blind())
		}
	}
	for _, rt := range c.roots {
		if t, ok := s.judgeOne(rt, c, b, admitted, notAdmitted); ok {
			taken = append(taken, t)
		}
	}
	return taken
}

// judgeOne holds a worktree, or deletes it and returns ok. A dry run counts it as removed instead.
func (s *sweep) judgeOne(rt string, c candidates, b beacons, admitted map[string]admission, notAdmitted error) (t taking, ok bool) {
	admin := c.admins[rt]
	var lock *string
	if reason, locked := c.locks[rt]; locked {
		lock = &reason
	}
	guard := s.protected(s.cwd, rt)
	verifier, idle := "", ""
	if guard == "" {
		switch {
		case c.noAdmins != nil:
			s.skip(rt, unread+"worktree registry ("+c.noAdmins.Error()+")")
			return t, false
		case admin == "":
			s.skip(rt, unread+"no admin entry points at this worktree")
			return t, false
		}
		idle = idleHold(admin, rt, s.idle)
		if verifier = admissionHold(admitted, rt); notAdmitted != nil {
			verifier = unread + "verifier admissions: " + notAdmitted.Error()
		}
	}
	lockHold := ""
	if lock != nil {
		if lockHold = "locked"; *lock != "" {
			lockHold += " (" + *lock + ")"
		}
	}
	first := func(holds ...string) string {
		for _, hold := range holds {
			if hold != "" {
				return hold
			}
		}
		return ""
	}
	if hasReceipt(admin) {
		if s.sweepReview(rt, admin, first(guard, lockHold, verifier, idle)) {
			s.gone = append(s.gone, rt)
		} else if lock != nil {
			s.lockedHeld++
		}
		return t, false
	}
	if s.reapDead {
		switch {
		case verifier != "":
			v := verdict{path: rt, reason: verifier}
			if lock != nil {
				v.session = lockSession(*lock)
			}
			s.verdicts = append(s.verdicts, v)
		case guard != "":
			s.verdicts = append(s.verdicts, verdict{path: rt, reason: "protected: " + guard})
		case idle != "":
			s.verdicts = append(s.verdicts, verdict{path: rt, reason: "held: " + idle})
		default:
			if t, ok, settled := s.tryReap(rt, admin, b, lock); settled {
				return t, ok
			}
		}
	}
	hold := first(lockHold, guard, verifier, idle)
	if lock != nil {
		s.lockedHeld++
	}
	if hold == "" {
		if claim := s.claimFor(rt); claim.holds() {
			hold = "held: " + claim.why
		}
	}
	if hold == "" {
		hold = s.unlanded(rt)
	}
	if hold != "" {
		s.skip(rt, hold)
		return t, false
	}
	if s.dryRun {
		s.removed++
		s.gone = append(s.gone, rt)
		return t, false
	}
	if err := beforeRemove(s.dir, rt); err != nil {
		s.warn("before_remove hook failed for %s (removal proceeds): %v", rt, err)
	}
	delete(s.open, rt)
	if hasReceipt(admin) {
		s.skip(rt, "review handoff arrived during sweep")
		return t, false
	}
	if err := deleteTree(rt); err != nil {
		s.skip(rt, "removal failed: "+err.Error())
		return t, false
	}
	return taking{path: rt}, true
}

// sweepReview retires the checkout of a finished review, unless hold says to keep it.
func (s *sweep) sweepReview(rt, admin, hold string) bool {
	info, err := os.Lstat(filepath.Join(admin, reviewhome.ReceiptFile))
	if hold == "" && (err != nil || !info.Mode().IsRegular()) {
		hold = "unreadable review receipt"
	}
	if hold == "" {
		hold = s.retire(rt, admin, "", s.idle, s.dryRun)
	}
	if hold == "" {
		s.reviews.retired++
		return true
	}
	s.skip(rt, "review retirement: "+hold)
	s.reviews.hold(rt, info)
	return false
}

// tryReap is settled when the worktree was reaped or its reaping went wrong. Otherwise the other rules still apply.
func (s *sweep) tryReap(rt, admin string, b beacons, lock *string) (t taking, ok, settled bool) {
	c := s.claimFor(rt)
	v := s.judge(b, rt, lock, c)
	defer func() {
		if v.path != "" {
			s.verdicts = append(s.verdicts, v)
		}
	}()
	if v.reap && c.released() && !s.dryRun {
		if why := s.retaken(c); why != "" {
			v.reap = false
			v.reason += "; " + why
		}
	}
	switch {
	case !v.reap:
		return t, false, false
	case s.dryRun:
		s.reaped++
		s.gone = append(s.gone, rt)
		return t, false, true
	case hasReceipt(admin):
		v.path = ""
		s.skip(rt, "review handoff arrived during sweep")
		return t, false, true
	}
	var err error
	if v.branch, err = s.reap(rt, lock != nil); err != nil {
		v.reap = false
		v.reason += "; reap failed: " + err.Error()
		s.skip(rt, "dead-session reap failed: "+err.Error())
		return t, false, true
	}
	return taking{rt, v.branch, true}, true, true
}

// unlanded says why the default rules keep a worktree that nobody is known to be using. They take it only when it is clean and
// its commits are on origin/main.
func (s *sweep) unlanded(rt string) string {
	checkout, err := s.at(rt)
	head, main := "", ""
	if err == nil {
		head, err = checkout.Resolve("HEAD")
	}
	if err != nil {
		return "unverifiable origin/main position: " + kit.Unverifiable("cannot resolve HEAD", err).Error()
	}
	if main, err = checkout.Resolve(mainRef); err != nil {
		return "unverifiable origin/main position: " + kit.Unverifiable("cannot resolve "+mainRef, err).Error()
	}
	if head == main {
		if why := s.unstarted(rt); why != "" {
			return why
		}
	}
	if s.onMain == nil {
		return "unverifiable merge status: " + kit.Unverifiable("cannot determine merge status vs "+mainRef+
			" for this sweep (the mainline history could not be read)", s.unread).Error()
	}
	if !s.onMain[head] {
		branch, err := branchOf(checkout)
		if err != nil || branch == "" {
			return "unmerged (detached HEAD not an ancestor of origin/main)"
		}
		if upstream, err := checkout.Upstream(); err == nil {
			if tip, err := checkout.Resolve(upstream); err == nil && tip != head {
				return "unpushed (HEAD is not at its upstream, and not on origin/main)"
			}
		}
		return "unmerged (branch " + branch + " not an ancestor of origin/main — active work)"
	}
	dirty, err := s.dirty(rt, false)
	if err != nil {
		return "unverifiable tracked status: " + err.Error()
	}
	if dirty != "" {
		return "dirty (uncommitted tracked changes)"
	}
	return ""
}

// unstarted keeps a worktree at the tip of origin/main while it is new or holds anything at all: nothing of it has landed.
func (s *sweep) unstarted(rt string) string {
	const fresh = "fresh worktree at origin/main ("
	age, err := s.age(rt)
	if err != nil {
		return "unverifiable worktree age: " + err.Error()
	}
	if age < freshWindow {
		return fresh + "created " + roundAge(age) + " ago — inside the " + freshWindow.String() + " safety window for a just-created worktree)"
	}
	dirty, err := s.dirty(rt, true)
	if err != nil {
		return "unverifiable working-tree status: " + err.Error()
	}
	if dirty != "" {
		return fresh + "no landed commits — holds uncommitted or untracked work)"
	}
	ignored, err := ignoredFiles(rt)
	if err != nil {
		return "unverifiable ignored-payload inventory: " + err.Error()
	}
	if ignored != "" {
		return fresh + "no landed commits — holds git-ignored payload the mainline does not)"
	}
	return ""
}

const freshWindow = beaconFresh

// settle has git drop the entries of what was deleted, and counts only what it then no longer lists. It returns false when
// that could not be read.
func (s *sweep) settle(taken []taking) bool {
	if len(taken) == 0 {
		return true
	}
	var paths []string
	for _, t := range taken {
		paths = append(paths, t.path)
	}
	left, err := s.deregister(paths)
	if err != nil {
		for _, rt := range paths {
			s.skip(rt, "removed from disk but deregistration unverifiable: "+err.Error())
		}
		return false
	}
	still := map[string]bool{}
	for _, rt := range left {
		still[rt] = true
		s.warn("worktree removed from disk but %s is still registered after prune (not counted as removed)", rt)
		s.skip(rt, "removed from disk but still registered after prune")
	}
	for _, t := range taken {
		if still[t.path] {
			continue
		}
		if t.reaped {
			s.reaped++
		} else {
			s.removed++
		}
		s.gone = append(s.gone, t.path)
	}
	for _, t := range taken {
		if t.branch == "" || still[t.path] {
			continue
		}
		if _, err := gitIn(s.dir, "branch", "-d", "--", t.branch); err != nil {
			s.warn("worktree %s was reaped but its local branch %s could not be deleted (a later `deskwt add --branch %s` will still collide): %v",
				t.path, t.branch, t.branch, err)
			continue
		}
		s.deleted++
	}
	return true
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// counts is the summary of a sweep, as printed and audited.
func (s *sweep) counts() string {
	b := s.branches
	word := "branches-gc"
	if s.dryRun {
		word = "branches-gc-would-collect"
	}
	gc := fmt.Sprintf("%s %d (merged %d, cherry-clean %d), branches-held %d", word, b.taken(), b.merged, b.cherry, b.held)
	if b.only {
		return gc
	}
	words := []any{"pruned", "removed", "locks-reclaimed", "dead-session-reaped", "stale-registrations-cleared", "verify-parents-removed"}
	if s.dryRun {
		words = []any{"would prune", "would remove", "locks-would-reclaim", "dead-session-would-reap", "stale-registrations-would-clear",
			"verify-parents-would-remove"}
	}
	line := fmt.Sprintf("%s %d bookkeeping entr%s, %s %d merged+clean worktree%s, held %d (locked-held %d), %s %d, %s %d",
		words[0], s.bookkept, plural(s.bookkept, "y", "ies"), words[1], s.removed, plural(s.removed, "", "s"), len(s.skips), s.lockedHeld,
		words[2], len(s.locksGone), words[3], s.reaped)
	if !s.dryRun {
		line += fmt.Sprintf(", branches-deleted %d", s.deleted)
	}
	line += ", " + s.reviews.summary(s.dryRun)
	if n := len(s.husksGone); n > 0 {
		line += fmt.Sprintf(", %s %d", words[4], n)
	}
	if s.parentsGone > 0 {
		line += fmt.Sprintf(", %s %d", words[5], s.parentsGone)
	}
	if b.ran {
		line += ", " + gc
	}
	if s.caches.notable() {
		line += ", " + s.caches.String()
	}
	return line
}

// tick is the summary that a looping prune prints.
func (s *sweep) tick() string {
	b := s.branches
	gc := fmt.Sprintf("branches_gc=%d (merged=%d cherry=%d) branches_held=%d", b.taken(), b.merged, b.cherry, b.held)
	if b.only {
		return gc
	}
	line := fmt.Sprintf("bookkept=%d removed=%d held=%d locked_held=%d locks_reclaimed=%d %s", s.bookkept, s.removed, len(s.skips), s.lockedHeld,
		len(s.locksGone), s.reviews.summary(s.dryRun))
	if b.ran {
		line += " " + gc
	}
	if s.caches.notable() {
		line += " " + s.caches.String()
	}
	return line
}

// details are the lines under a summary.
func (s *sweep) details() (lines []string) {
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	outside := 0
	for _, v := range s.verdicts {
		if v.reason == "protected: "+outOfPrefix {
			outside++
		}
	}
	if s.dryRun && outside > 0 {
		add("  %d worktree(s) outside the sanctioned prefixes are kept (protected; each is listed below). "+
			"`deskwt stranded` reports which of them a person can clear by hand.", outside)
	}
	for _, e := range s.husksGone {
		add("  %s", e.line(s.dryRun))
	}
	for _, l := range s.locksGone {
		verb := "reclaimed lock on"
		if s.dryRun {
			verb = "would reclaim lock on"
		}
		add("  %s %s — reason %s — stale: %s", verb, l.path, quoteReason(l.reason), l.why)
	}
	for _, v := range s.verdicts {
		if s.dryRun || v.reap {
			add("%s", v)
		}
		if v.reap && v.branch != "" {
			add("    deleted stale local branch %s (equal to or behind its upstream)", v.branch)
		}
	}
	if s.dryRun {
		lines = append(lines, s.branches.plan...)
	}
	lines = append(lines, s.caches.lines...)
	for _, w := range s.warns {
		add("  warning: %s", w)
	}
	return lines
}

func (s *sweep) didNothing() bool {
	return s.bookkept+s.removed+s.reviews.retired+s.reaped+len(s.locksGone)+len(s.husksGone)+s.branches.taken()+s.caches.reclaimed+
		s.caches.reaped == 0
}
