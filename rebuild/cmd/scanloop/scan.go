package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// scan is one run of statusgen --scan-issues in its own worktree, whose placeholders become a pull request.
type scan struct {
	o        *options
	members  []string // the issues it is for
	pr       *scanPR  // the open pull request it may go into
	carried  map[string]int
	branch   string
	worktree string
	meta     string // holds the title and the body

	steps, warnings []string
	artifact        string
	artifacts       map[string]string // of the issues that another pull request carries
	unwritten       []string          // the issues that got no placeholder
}

func (s *scan) note(format string, a ...any) {
	s.steps = append(s.steps, "# "+fmt.Sprintf(format, a...))
}

func (s *scan) warn(format string, a ...any) {
	s.warnings = append(s.warnings, fmt.Sprintf(format, a...))
	s.note("WARNING: "+format, a...)
}

// output runs a tool in dir. A dry run only writes it down.
func (s *scan) output(dir, tool string, args ...string) (string, error) {
	s.steps = append(s.steps, "("+dir+") "+tool+" "+strings.Join(args, " "))
	if s.o.dry {
		return "", nil
	}
	return runTool(dir, tool, args...)
}

func (s *scan) run(dir, tool string, args ...string) error {
	_, err := s.output(dir, tool, args...)
	return err
}

func runTool(dir, tool string, args ...string) (string, error) {
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%s %s: %w: %s", tool, forge.RedactArgs(args), err, forge.RedactUserinfo(strings.TrimSpace(string(out))))
	}
	return string(out), err
}

const (
	mainRef  = "refs/remotes/origin/main"
	leafName = "tracker-" + oldLeafName
	// oldLeafName are the worktrees of older releases, which were cut beside the checkout.
	oldLeafName = "intake-scan-"
)

func (o *options) newScan(members []string) *scan {
	var token [3]byte
	name := o.now.Format("2006-01-02-150405") + "-"
	if _, err := rand.Read(token[:]); err != nil {
		name += strconv.FormatInt(o.now.UnixNano()%0xffffff, 16)
	} else {
		name += hex.EncodeToString(token[:])
	}
	return &scan{o: o, members: members, branch: branchPrefix + name, worktree: filepath.Join(o.worktrees, leafName+name)}
}

func (s *scan) execute() error {
	err := s.carry()
	if s.meta != "" {
		if err := os.RemoveAll(s.meta); err != nil {
			s.warn("could not remove the scan metadata directory %s: %s", s.meta, err)
		}
	}
	return err
}

func (s *scan) carry() error {
	root, target := s.o.root, s.o.target
	if err := isolated(root, s.worktree); err != nil {
		return err
	}
	if !kit.IsAllowedRepo(target) {
		return kit.Refused("scan-carrier lane: " + target + " is outside the configured write boundary — " +
			"the scan READ scope and the write boundary are deliberately different sets, and this lane writes")
	}
	into, decision, why := s.o.decide(s.pr)
	if err := s.cut(into); err != nil {
		return err
	}
	state, err := kit.StateDir()
	if err != nil {
		return kit.Unverifiable("scan-carrier lane: cannot resolve the desk state dir for the judgment log", err)
	}
	if err := s.run(s.worktree, "statusgen", "--root", ".", "--scan-issues",
		"--judgments", filepath.Join(state, handoffFile), "--scan-target", target); err != nil {
		return err
	}
	empty, err := s.exclude()
	if err != nil {
		return err
	}
	kept := "nothing was committed or published"
	if !empty {
		if err := s.publish(into); err != nil {
			return err
		}
		kept = "the carrier " + s.artifact + " is published and stands as this item's exit"
	}
	if err := s.run(root, "git", "worktree", "remove", s.worktree); err != nil {
		s.warn("cleanup: could not remove worktree %s: %s — worktree retained for diagnosis; %s", s.worktree, err, kept)
		wt := filepath.Clean(s.worktree) // detached, so that a later pass can check the branch out
		if err := s.run(root, "git", "--git-dir="+filepath.Join(wt, ".git"), "--work-tree="+wt, "checkout", "--detach"); err != nil {
			s.warn("cleanup: could not detach the retained worktree %s: %s — it still has %s checked out, so a later pass cannot "+
				"coalesce onto that branch until the worktree is removed", wt, err, s.branch)
		}
	}
	s.note("coalesce: %s — %s", decision, why)
	return nil
}

// cut makes the worktree, or takes the one that an earlier pass left on the branch.
func (s *scan) cut(into bool) error {
	root := s.o.root
	if err := s.run(root, "git", "fetch", "origin"); err != nil {
		return err
	}
	if !into {
		return s.run(root, "git", "worktree", "add", s.worktree, "-b", s.branch, mainRef)
	}
	held, err := s.retained()
	if err != nil {
		return err
	}
	if held != "" {
		s.worktree = held
		s.note("reuse: %s is checked out, clean, at the remote carrier tip in the retained scan worktree %s", s.branch, held)
	} else if err := s.run(root, "git", "worktree", "add", s.worktree, "-B", s.branch, "origin/"+s.pr.branch); err != nil {
		return err
	}
	return s.run(s.worktree, "git", "merge", "--no-edit", mainRef)
}

type changedPath struct {
	path      string
	untracked bool
}

func parseStatus(raw string) (out []changedPath) {
	fields := strings.Split(raw, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		out = append(out, changedPath{f[3:], f[:2] == "??"})
		if (f[0] == 'R' || f[0] == 'C') && i+1 < len(fields) {
			i++
			out = append(out, changedPath{path: fields[i]})
		}
	}
	return out
}

// exclude takes back the placeholders that other open pull requests carry, and reports whether nothing is left to publish.
func (s *scan) exclude() (empty bool, err error) {
	raw, err := s.output(s.worktree, "git", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", scanDir)
	if err != nil {
		return false, err
	}
	changed := parseStatus(raw)
	if !s.o.dry {
		s.credit(changed)
	}
	var restore, remove []string
	var by []int
	for _, c := range changed {
		n, ok := s.carried[c.path]
		if stem, companion := strings.CutSuffix(c.path, ".handoff.json"); !ok && companion {
			n, ok = s.carried[stem+".md"]
		}
		switch {
		case !ok:
			continue
		case c.untracked:
			remove = append(remove, c.path)
		default:
			restore = append(restore, c.path)
		}
		by = append(by, n)
	}
	git := func(paths []string, args ...string) error {
		if len(paths) == 0 {
			return nil
		}
		return s.run(s.worktree, "git", slices.Concat([]string{"--literal-pathspecs"}, args, []string{"--"}, paths)...)
	}
	if err := git(restore, "checkout", "-q", "HEAD"); err != nil {
		return false, err
	}
	if err := git(remove, "clean", "-f", "-q"); err != nil {
		return false, err
	}
	slices.Sort(by)
	if s.o.dry {
		if len(s.carried) > 0 {
			s.note("exclude: any of %d path(s) carried by other open scan carrier(s) are left out of this carrier", len(s.carried))
		}
		return false, nil
	}
	if len(s.carried) > 0 {
		var names []string
		for _, n := range slices.Compact(slices.Clone(by)) {
			names = append(names, fmt.Sprintf("#%d", n))
		}
		s.note("exclude: %d path(s) already carried by open scan carrier(s) %s left out of this carrier", len(by), strings.Join(names, ", "))
	}
	if len(by) != len(changed) {
		return false, nil
	}
	if len(by) > 0 {
		s.artifact = fmt.Sprintf("%s#%d", s.o.target, by[0])
	} else {
		s.note("zero delta: the scan wrote nothing under %s — no commit and no carrier", scanDir)
	}
	return true, nil
}

// credit finds the placeholder of every issue.
func (s *scan) credit(changed []changedPath) {
	s.artifacts = map[string]string{}
	for _, m := range s.members {
		e, _ := parseEvent(m)
		i := slices.IndexFunc(changed, func(c changedPath) bool {
			return isPlaceholder(c.path[strings.LastIndex(c.path, "/")+1:], e.repo, e.number)
		})
		if i < 0 {
			s.unwritten = append(s.unwritten, m)
			s.note("unwritten: the scan wrote no placeholder for %s — no placeholder exit is recorded for it; it is parked for a routing decision", m)
		} else if n, ok := s.carried[changed[i].path]; ok {
			s.artifacts[m] = fmt.Sprintf("%s#%d", s.o.target, n)
		}
	}
}

func (s *scan) publish(into bool) error {
	if err := s.run(s.worktree, "git", "add", scanDir); err != nil {
		return err
	}
	if err := s.run(s.worktree, "git", "commit", "-m", "chore(intake): scan"); err != nil {
		return err
	}
	dir := "<private scan metadata dir>"
	if !s.o.dry {
		var err error
		if dir, err = os.MkdirTemp("", "scanloop-meta-"); err != nil {
			return kit.Unverifiable("scan-carrier lane: cannot create a private directory for the derived title and body files", err)
		}
		s.meta = dir
	}
	body := filepath.Join(dir, "body")
	if into {
		s.artifact = fmt.Sprintf("%s#%d", s.o.target, s.pr.number)
		if err := s.run(s.worktree, "deskpr", "update"); err != nil {
			return fmt.Errorf("scan PR push: %w", err)
		}
		title, err := s.describe(dir)
		if err == nil {
			err = s.run(s.worktree, "deskpr", "edit", "--title", title, "--body-file", body)
		}
		if err != nil {
			return fmt.Errorf("scan PR pushed but its title/body were NOT regenerated — the PR now states "+
				"counts for a smaller diff than it carries: %w", err)
		}
		return nil
	}
	s.artifact = s.o.target + newDraft
	title, err := s.describe(dir)
	if err != nil {
		return err
	}
	return s.run(s.worktree, "deskpr", "create", "--title", title, "--body-file", body)
}

const newDraft = " (new draft scan PR)"

// describe derives the title and the body from the diff.
func (s *scan) describe(dir string) (title string, err error) {
	const base = "origin/main"
	if title, err = s.output(s.worktree, "deskscanbody", "emit", "--base", base, "--format", "title"); err != nil {
		return "", err
	}
	if title = strings.TrimSpace(title); s.o.dry && title == "" {
		title = "<derived from the branch diff at run time>"
	}
	body, err := s.output(s.worktree, "deskscanbody", "emit", "--base", base, "--format", "body")
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, "title")
	if !s.o.dry {
		if err := os.WriteFile(file, []byte(title+"\n"), 0o600); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, "body"), []byte(body), 0o600); err != nil {
			return "", err
		}
	}
	return title, s.run(s.worktree, "deskscanbody", "check", "--base", base, "--text-file", file)
}
