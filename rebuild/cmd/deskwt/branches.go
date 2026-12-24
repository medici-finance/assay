package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// branches is what a sweep did with the local branches that hold nothing new.
type branches struct {
	ran, only bool // only: no worktree was looked at
	merged    int
	cherry    int // every commit has the patch id of one on origin/main
	held      int
	plan      []string // the lines of those taken
}

func (b branches) taken() int { return b.merged + b.cherry }

func (s *sweep) gcBranches() {
	s.branches.ran = true
	hopeless := func(why string) { s.warn("%s", unread+why) }
	const nothing = "so the branch GC collected nothing this sweep"
	out, err := gitIn(s.dir, "for-each-ref", "--format=%(refname)%09%(objectname)", "refs/heads/")
	if err != nil {
		err = kit.Unverifiable("cannot enumerate local branches (git for-each-ref refs/heads/ failed)", err)
		hopeless(err.Error() + " — no branch can be classified, " + nothing)
		return
	}
	holders, err := s.holders()
	if err != nil {
		hopeless(err.Error() + " — which branches are checked out is unknown, " + nothing)
		return
	}
	if s.onMain == nil {
		hopeless(mainRef + " history unreadable, so no branch can be proven merged — every branch is held and the branch GC collected " +
			"nothing this sweep: " + s.unread.Error())
		return
	}
	main := &mainPatches{sweep: s}
	for line := range strings.SplitSeq(out, "\n") {
		ref, id, _ := strings.Cut(strings.TrimSpace(line), "\t")
		name := strings.TrimPrefix(ref, "refs/heads/")
		if ref == "" {
			continue
		}
		_, held := holders[ref]
		class := ""
		if !held && name != "main" && name != "master" {
			class = main.classify(id)
		}
		if class == "" || !s.dryRun && !s.dropBranch(ref, name, id, class) {
			s.branches.held++
			continue
		}
		if class == "merged" {
			s.branches.merged++
		} else {
			s.branches.cherry++
		}
		s.branches.plan = append(s.branches.plan, "  COLLECT branch "+name+" — "+class+" [dry-run: not deleted]")
	}
}

// dropBranch deletes a branch that is still where it was judged and that no worktree has taken since.
func (s *sweep) dropBranch(ref, name, id, class string) bool {
	holders, err := s.holders()
	if err != nil {
		s.warn("branch %s was proven %s but the checked-out set could not be re-read before its delete (left in place): %v", name, class, err)
		return false
	}
	if _, held := holders[ref]; held {
		return false
	}
	if err := deleteRef(s.dir, ref, id); err != nil {
		s.warn("branch %s was proven %s but its ref could not be deleted (left in place): %v", name, class,
			kit.Unverifiable("git update-ref -d "+ref+" failed (the branch may have moved since its proof)", err))
		return false
	}
	return true
}

// mainPatches holds the patch ids of origin/main, read when first needed.
type mainPatches struct {
	*sweep
	read bool
	ids  map[string]bool // nil when they could not be read
}

// classify is "" for a branch that may have something origin/main does not. A merge commit's own changes have no patch id.
func (m *mainPatches) classify(id string) string {
	if m.onMain[id] {
		return "merged"
	}
	out, err := gitIn(m.dir, "rev-list", "--parents", mainRef+".."+id)
	if err != nil {
		return ""
	}
	ahead := 0
	for line := range strings.SplitSeq(out, "\n") {
		n := len(strings.Fields(line))
		if n > 2 {
			return ""
		}
		if n > 0 {
			ahead++
		}
	}
	if ahead == 0 {
		return ""
	}
	if !m.read {
		m.read = true
		var err error
		if m.ids, err = patchIDs(m.dir, mainRef); err != nil {
			m.warn("could-not-check: the mainline patch-id set could not be built, so no branch can be proven cherry-clean this sweep: %v", err)
		}
	}
	if m.ids == nil {
		return ""
	}
	own, err := patchIDs(m.dir, mainRef+".."+id)
	if err != nil || len(own) != ahead {
		return ""
	}
	for id := range own {
		if !m.ids[id] {
			return ""
		}
	}
	return "cherry-clean"
}

func patchIDs(dir, commits string) (map[string]bool, error) {
	log := exec.Command("git", "log", "--no-merges", "-p", "--format=commit %H", commits)
	ids := exec.Command("git", "patch-id", "--stable")
	log.Dir, ids.Dir = dir, dir
	r, w, err := os.Pipe()
	if err != nil {
		return nil, kit.Unverifiable("cannot open the log-to-patch-id pipe", err)
	}
	var out, logErrors, idErrors bytes.Buffer
	log.Stdout, log.Stderr = w, &logErrors
	ids.Stdin, ids.Stdout, ids.Stderr = r, &out, &idErrors
	idsStarted := ids.Start()
	logStarted := idsStarted
	if idsStarted == nil {
		logStarted = log.Start()
	}
	_ = r.Close()
	_ = w.Close()
	if idsStarted != nil {
		return nil, kit.Unverifiable("cannot start git patch-id", idsStarted)
	}
	if logStarted != nil {
		_ = ids.Wait()
		return nil, kit.Unverifiable("cannot start git log for the patch-id pass", logStarted)
	}
	logDone, idsDone := log.Wait(), ids.Wait()
	if logDone != nil {
		return nil, kit.Unverifiable("git log for the patch-id pass failed: "+strings.TrimSpace(logErrors.String()), logDone)
	}
	if idsDone != nil {
		return nil, kit.Unverifiable("git patch-id failed: "+strings.TrimSpace(idErrors.String()), idsDone)
	}
	set := map[string]bool{}
	for line := range strings.SplitSeq(out.String(), "\n") {
		if words := strings.Fields(line); len(words) > 0 {
			set[words[0]] = true
		}
	}
	return set, nil
}
