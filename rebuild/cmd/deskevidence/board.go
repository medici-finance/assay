package main

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// The checks of a landing run on a checkout that is made, for a moment, to look like the branch after the write.

const (
	heldBy     = " (decision-gate hold, lifecycle-v1 §4.5)"
	compareCap = 300 // files after which a forge's compare may leave some out
	unproven   = "an entry whose served bytes are not shown to be its own blob (a link served as its target, or content the forge left out)"
	untyped    = "an entry the forge did not type"
)

// update is what a landing does to one file.
type update struct {
	path     string
	old, new []byte
	exists   bool // on the branch, with old as its content
}

// edit is a file of the board that the branch holds differently from the checkout.
type edit struct {
	Path    string
	Content []byte
	Delete  bool
}

// purpose names what a file is staged for.
type purpose struct {
	to, at string // at has a place for the file name
	leave  bool   // new directories stay, and links are followed
}

var (
	forGate  = purpose{to: "the decision-gate check", at: "cannot stage the decision-gate check at %s"}
	forBoard = purpose{to: "the branch's board for the decision-gate check", at: "cannot stage the branch's board at %s for the decision-gate check"}
	forLint  = purpose{to: "the statusgen PROBLEM-diff check", at: "cannot stage the statusgen PROBLEM-diff check at %s", leave: true}
)

// stage changes files of a checkout until restore puts them back.
type stage struct {
	root string
	undo []func()
}

func (s *stage) restore() {
	for i := len(s.undo) - 1; i >= 0; i-- {
		s.undo[i]()
	}
	s.undo = nil
}

// hold remembers a file before it is changed. stays is false for one that is only deleted.
func (s *stage) hold(rel string, stays bool, p purpose) (abs string, err error) {
	if !p.leave {
		if err := refuseLinked(s.root, rel); err != nil {
			return "", err
		}
	}
	abs = filepath.Join(s.root, filepath.FromSlash(rel))
	was, err := os.ReadFile(abs)
	if err != nil && !os.IsNotExist(err) {
		return "", kit.Unverifiable("cannot read local "+abs+" to stage "+p.to, err)
	}
	existed := err == nil
	if stays {
		made, err := makeDirs(s.root, filepath.Dir(abs))
		s.undo = append(s.undo, func() {
			for _, d := range made {
				if !p.leave {
					_ = os.Remove(d)
				}
			}
		})
		if err != nil {
			return "", kit.Unverifiable("cannot create local directories under "+s.root+" to stage "+p.to, err)
		}
	}
	s.undo = append(s.undo, func() {
		if existed {
			_ = os.WriteFile(abs, was, 0o644)
		} else {
			_ = os.Remove(abs)
		}
	})
	return abs, nil
}

func (s *stage) put(abs string, content []byte, stays bool, p purpose) error {
	if stays {
		if err := os.WriteFile(abs, content, 0o644); err != nil {
			return kit.Unverifiable(fmt.Sprintf(p.at, abs), err)
		}
	} else if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		return kit.Unverifiable("cannot clear "+abs+" to stage "+p.to, err)
	}
	return nil
}

func (s *stage) board(edits []edit) error {
	for _, e := range edits {
		abs, err := s.hold(e.Path, !e.Delete, forBoard)
		if err == nil {
			err = s.put(abs, e.Content, !e.Delete, forBoard)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// makeDirs lists the directories it had to make, the innermost first.
func makeDirs(root, dir string) (made []string, err error) {
	for d := dir; d != root && len(d) > len(root); d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		made = append(made, d)
	}
	return made, os.MkdirAll(dir, 0o755)
}

// refuseLinked admits only a plain file, or a new one, reached through real directories.
func refuseLinked(root, rel string) error {
	local := filepath.FromSlash(rel)
	if rel == "" || !filepath.IsLocal(local) {
		return kit.Unverifiablef(nil, "%q is not a path inside the landing home, so the decision-gate check cannot stage it (lifecycle-v1 §4.5)", rel)
	}
	at, parts := root, strings.Split(filepath.Clean(local), string(filepath.Separator))
	for i, part := range parts {
		at = filepath.Join(at, part)
		fi, err := os.Lstat(at)
		last := i == len(parts)-1
		switch {
		case os.IsNotExist(err):
			return nil
		case err != nil:
			return kit.Unverifiable("cannot inspect local "+at+" to stage the decision-gate check", err)
		case fi.Mode()&os.ModeSymlink != 0:
			return kit.Unverifiablef(nil, "local %s is a symbolic link; the decision-gate check stages %s only through real directories onto a "+
				"plain file (lifecycle-v1 §4.5)", at, rel)
		case !last && !fi.IsDir():
			return kit.Unverifiablef(nil, "local %s is not a directory, so %s cannot be staged for the decision-gate check (lifecycle-v1 §4.5)", at, rel)
		case last && !fi.Mode().IsRegular():
			return kit.Unverifiablef(nil, "local %s is not a plain file, so the decision-gate check cannot stage it (lifecycle-v1 §4.5)", at)
		}
	}
	return nil
}

// newlyGated lists what the change makes the decision gate refuse, on the checkout with the branch's board.
func newlyGated(a *auditor, root string, c update, board []edit) (introduced []string, err error) {
	base, err := boardCommit(root, c, board)
	if err != nil {
		return nil, err
	}
	s := &stage{root: root}
	defer s.restore()
	abs, err := s.hold(c.path, true, forGate)
	if err != nil {
		return nil, err
	}
	if err := s.board(board); err != nil {
		return nil, err
	}
	if err := s.put(abs, c.old, c.exists, forGate); err != nil {
		return nil, err
	}
	before, err := a.decisionGate(root, base)
	if err != nil {
		return nil, err
	}
	if err := s.put(abs, c.new, true, forGate); err != nil {
		return nil, err
	}
	after, err := a.decisionGate(root, base)
	if err != nil {
		return nil, err
	}
	return without(after, before), nil
}

// without lists each line of lines once that is not in known.
func without(lines, known []string) (out []string) {
	for _, l := range lines {
		if !slices.Contains(known, l) && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// boardCommit writes the commit the gate compares with: the checkout's HEAD with the branch's board and old file. It uses
// an index of its own.
func boardCommit(root string, c update, board []edit) (id string, err error) {
	fail := func(what string, err error) (string, error) {
		return "", kit.Unverifiable("cannot build the decision-gate base ("+what+") in "+root, err)
	}
	tmp, err := os.MkdirTemp("", "deskevidence-gate-index-")
	if err != nil {
		return fail("temp dir", err)
	}
	defer os.RemoveAll(tmp)
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"),
		"GIT_AUTHOR_NAME=deskevidence", "GIT_AUTHOR_EMAIL=deskevidence@invalid",
		"GIT_COMMITTER_NAME=deskevidence", "GIT_COMMITTER_EMAIL=deskevidence@invalid")
	run := func(stdin []byte, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env, cmd.Dir = env, os.TempDir()
		if stdin != nil {
			cmd.Stdin = bytes.NewReader(stdin)
		}
		out, err := cmd.Output()
		return trim(string(out)), err
	}
	head, err := headOf(root)
	if err != nil || head == "" {
		return fail("HEAD does not resolve", err)
	}
	if _, err := run(nil, "read-tree", head); err != nil {
		return fail("read-tree", err)
	}
	edits := append([]edit{{Path: c.path, Content: c.old, Delete: !c.exists}}, board...)
	for _, e := range edits {
		if err := plainInHead(run, head, e.Path); err != nil {
			return "", kit.Unverifiable("cannot build the decision-gate base in "+root+": "+err.Error()+heldBy, nil)
		}
	}
	for i, e := range edits {
		named := ""
		if i > 0 {
			named = " " + e.Path
		}
		if e.Delete {
			if _, err := run(nil, "update-index", "--force-remove", "--", e.Path); err != nil {
				return fail("update-index --force-remove"+named, err)
			}
			continue
		}
		blob, err := run(e.Content, "hash-object", "-w", "--stdin")
		if err != nil || blob == "" {
			return fail("hash-object"+named, err)
		}
		if _, err := run(nil, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+e.Path); err != nil {
			return fail("update-index"+named, err)
		}
	}
	tree, err := run(nil, "write-tree")
	if err != nil || tree == "" {
		return fail("write-tree", err)
	}
	id, err = run([]byte("deskevidence decision-gate base\n"), "commit-tree", tree, "-p", head)
	if err != nil || id == "" {
		return fail("commit-tree", err)
	}
	return id, nil
}

// plainInHead admits a path that HEAD holds as a plain file below directories, or not at all.
func plainInHead(run func([]byte, ...string) (string, error), head, rel string) error {
	modes := func(args ...string) (map[string]string, error) {
		out, err := run(nil, append([]string{"ls-tree", "-z"}, args...)...)
		if err != nil {
			return nil, fmt.Errorf("cannot list %s in the home's HEAD: %v", rel, err)
		}
		modes := map[string]string{}
		for _, entry := range strings.Split(out, "\x00") {
			meta, name, ok := strings.Cut(entry, "\t")
			f := strings.Fields(meta)
			if entry != "" && (!ok || len(f) != 3) {
				return nil, fmt.Errorf("cannot read the home's HEAD entry %q", entry)
			}
			if entry != "" {
				modes[name] = f[0]
			}
		}
		return modes, nil
	}
	chain, err := modes("-r", "-t", head, "--", rel)
	if err != nil {
		return err
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		mode, listed := chain[p]
		if !listed {
			own, err := modes(head, "--", p)
			if err != nil {
				return err
			}
			if mode, listed = own[p]; !listed {
				return nil
			}
			return fmt.Errorf("the home's HEAD holds %s as mode %s, not a directory", p, mode)
		}
		if last := i == len(parts)-1; !last && mode != "040000" {
			return fmt.Errorf("the home's HEAD holds %s as mode %s, not a directory", p, mode)
		} else if last && mode != "100644" && mode != "100755" {
			return fmt.Errorf("the home's HEAD holds %s as mode %s, not a plain file", p, mode)
		}
	}
	return nil
}

var gitEnv = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_QUARANTINE_PATH", "GIT_NAMESPACE", "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM", "GIT_CONFIG", "GIT_CONFIG_COUNT",
	"GIT_CONFIG_PARAMETERS", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM", "GIT_SHALLOW_FILE", "GIT_GRAFT_FILE",
	"GIT_REPLACE_REF_BASE", "GIT_NO_REPLACE_OBJECTS"}

// headOf is the commit checked out at root. git itself answers where the environment or the repository asks for it.
func headOf(root string) (string, error) {
	native := func() (string, error) {
		cmd := exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
		cmd.Dir = os.TempDir()
		out, err := cmd.Output()
		return trim(string(out)), err
	}
	for _, k := range gitEnv {
		if _, set := os.LookupEnv(k); set {
			return native()
		}
	}
	at, err := filepath.Abs(root)
	if err == nil {
		at, err = filepath.EvalSymlinks(at)
	}
	if err == nil {
		at, err = kit.Toplevel(at)
	}
	if err != nil {
		return "", err
	}
	r, err := git.Open(at)
	if err == nil {
		var head string
		if head, err = r.HeadID(); err == nil && r.HasCommit(head) {
			return head, nil
		}
	}
	head, nativeErr := native()
	if nativeErr != nil && err != nil {
		return "", err
	}
	return head, nativeErr
}

var (
	boardFile    = regexp.MustCompile(`^(?:docs/streams|docs/archive)/`)
	registerFile = regexp.MustCompile(`^(?:docs/streams|docs/archive)/(findings|intake|verify-outcomes)/`)
)

// branchBoard lists the board files besides target that differ between the checkout at root and the branch.
func (s site) branchBoard(root, branch, target string) (edits []edit, err error) {
	branch = strings.TrimPrefix(branch, "refs/heads/")
	head, err := headOf(root)
	if err != nil || head == "" {
		return nil, kit.Unverifiable("cannot resolve the landing home's HEAD in "+root+" to compare it with "+branch+heldBy, err)
	}
	commit, err := s.GetCommit(s.repo, branch)
	if err != nil || commit == nil || trim(commit.SHA) == "" {
		return nil, kit.Unverifiablef(err, "cannot resolve the tip of %s on %s, so the board the write lands on cannot be judged"+heldBy, branch, s.slug())
	}
	tip := commit.SHA
	if kit.IsFullSHA(tip) && head == tip {
		return nil, nil
	}
	files, err := s.changedSince(head, branch, tip, target)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{"": true, target: true}
	add := func(e edit) bool {
		if seen[e.Path] || !boardFile.MatchString(e.Path) || registerFile.MatchString(e.Path) {
			return false
		}
		seen[e.Path] = true
		edits = append(edits, e)
		return true
	}
	for _, f := range files {
		if f.Status == "renamed" {
			add(edit{Path: f.PreviousFilename, Delete: true})
		}
		if !add(edit{Path: f.Filename, Delete: f.Status == "removed"}) || f.Status == "removed" {
			continue
		}
		fc, err := s.ReadFile(s.repo, forge.ReadFileInput{File: f.Filename, Ref: tip})
		if err != nil {
			return nil, kit.Unverifiablef(err, "cannot read %s at %s (%s) on %s, so the board the write lands on cannot be judged"+heldBy,
				f.Filename, branch, tip, s.slug())
		}
		if fc == nil || !fc.Exists {
			return nil, kit.Unverifiablef(nil, "%s is listed as changed on %s but is absent at its tip, so the board the write lands on cannot be "+
				"judged"+heldBy, f.Filename, branch)
		}
		if fc.Kind != forge.FileRegular {
			kind := cmp.Or(fc.Kind, untyped)
			if kind == forge.FileUnproven {
				kind = unproven
			}
			return nil, kit.Unverifiablef(nil, "%s at %s (%s) on %s is %s, not a plain file, so the board the write lands on cannot be judged"+heldBy,
				f.Filename, branch, tip, s.slug(), kind)
		}
		edits[len(edits)-1].Content = fc.Content
	}
	return edits, nil
}

// changedSince lists at least the board files that differ between head and the tip of branch, which must descend from it.
func (s site) changedSince(head, branch, tip, target string) ([]forge.ChangedFile, error) {
	home := fmt.Sprintf("the landing home's HEAD %s with %s (%s) on %s", head, branch, tip, s.slug())
	const cannotRuleOut = "cannot be shown complete, so a board change on the branch cannot be ruled out" + heldBy
	c, err := s.CompareRefs(s.repo, head, tip)
	if err != nil && forge.IsGitLab(s.Forge) {
		return s.evidenceOnly(head, tip, target, fmt.Sprintf("the landing home's HEAD %s and %s (%s) on %s", head, branch, tip, s.slug()))
	}
	if err != nil {
		return nil, kit.Unverifiable("cannot compare "+home+", so the board the write lands on cannot be shown to match the one judged"+heldBy, err)
	}
	if c == nil {
		return nil, kit.Unverifiable("the forge's compare of "+home+" "+cannotRuleOut, nil)
	}
	if c.BehindBy != 0 || c.Status != "ahead" && c.Status != "identical" {
		return nil, kit.Unverifiablef(nil, "the landing home's HEAD %s is not an ancestor of %s (%s) on %s (compare status %q, behind by %d), so the "+
			"board judged cannot be shown to be the board the write lands on"+heldBy, head, branch, tip, s.slug(), c.Status, c.BehindBy)
	}
	if c.CommitsComplete && len(c.Files) < compareCap {
		return c.Files, nil
	}
	files, err := s.boardDiff(head, tip)
	if err != nil {
		return nil, kit.Unverifiable("the forge's compare of "+home+" cannot be shown complete, and the board could not be read at both commits "+
			"instead, so a board change on the branch cannot be ruled out"+heldBy, err)
	}
	return files, nil
}

// boardDiff compares the board's trees at two commits.
func (s site) boardDiff(from, to string) (files []forge.ChangedFile, err error) {
	for _, dir := range []string{"docs/streams", "docs/archive"} {
		was, err := forge.ListTree(s.Forge, s.repo, from, dir)
		if err != nil {
			return nil, err
		}
		now, err := forge.ListTree(s.Forge, s.repo, to, dir)
		if err != nil {
			return nil, err
		}
		old := map[string]forge.TreeEntry{}
		for _, e := range was {
			old[e.Path] = e
		}
		for _, e := range now {
			if before, ok := old[e.Path]; !ok {
				files = append(files, forge.ChangedFile{Filename: e.Path, Status: "added"})
			} else if before != e {
				files = append(files, forge.ChangedFile{Filename: e.Path, Status: "modified"})
			}
			delete(old, e.Path)
		}
		for p := range old {
			files = append(files, forge.ChangedFile{Filename: p, Status: "removed"})
		}
	}
	slices.SortFunc(files, func(a, b forge.ChangedFile) int { return cmp.Compare(a.Filename, b.Filename) })
	return files, nil
}

// evidenceOnly is for GitLab, whose compare shows no ancestry: it admits a branch that only added Evidence.
func (s site) evidenceOnly(head, tip, target, between string) ([]forge.ChangedFile, error) {
	files, err := forge.DescendantDiff(s.Forge, s.repo, head, tip)
	if err != nil {
		return nil, kit.Unverifiable("cannot compare "+between+" on the GitLab branch lane, so the board the write lands on cannot be shown to match "+
			"the one judged"+heldBy, err)
	}
	if len(files) >= compareCap {
		return nil, kit.Unverifiable("the GitLab compare of "+between+" cannot be shown complete, so a board change on the branch cannot be ruled out"+
			heldBy, nil)
	}
	for _, f := range files {
		p := f.Filename
		ours := p == target || p != "" && path.Clean(p) == p && !strings.HasPrefix(p, "/") &&
			(isBrief(p) || strings.HasPrefix(p, outcome.Dir+"/") && strings.HasSuffix(p, ".json"))
		if f.Status != "added" && f.Status != "modified" || !ours {
			return nil, kit.Unverifiablef(nil, "could-not-check: %s differs between %s as %s, which is not an Evidence path added or modified; on GitLab "+
				"only an Evidence-only branch descending from the home is admitted"+heldBy, p, between, f.Status)
		}
	}
	return files, nil
}

func sameBoard(a, b []edit) bool {
	return slices.EqualFunc(a, b, func(a, b edit) bool {
		return a.Path == b.Path && a.Delete == b.Delete && bytes.Equal(a.Content, b.Content)
	})
}
