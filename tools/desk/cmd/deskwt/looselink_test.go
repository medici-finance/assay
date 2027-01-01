package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// foreignClone is another repository that knows every commit of work, so a worktree redirected
// into it still looks clean and merged to git, and whose own configuration names script as the
// clean filter. It returns that repository's Git directory.
func foreignClone(t *testing.T, work, script string) string {
	t.Helper()
	other := filepath.Join(t.TempDir(), "other")
	mustGit(t, "", "clone", "-q", "--no-checkout", work, other)
	mustGit(t, other, "fetch", "-q", "--update-head-ok", work, "+refs/*:refs/*")
	attrs := filepath.Join(filepath.Dir(script), "attributes")
	writeFile(t, attrs, "* filter=probe\n")
	mustGit(t, other, "config", "core.attributesFile", attrs)
	mustGit(t, other, "config", "filter.probe.clean", script)
	return filepath.Join(other, ".git")
}

func symlink(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skip("symlinks unavailable")
	}
}

// redirects are ways to lead git from a worktree into another repository. admin is the
// worktree's own admin directory, common its repository's Git directory, foreign the other's.
var redirects = []struct {
	name string
	make func(t *testing.T, rt, admin, common, foreign string)
}{
	{"commondir names it", func(t *testing.T, rt, admin, common, foreign string) {
		writeFile(t, filepath.Join(admin, "commondir"), foreign+"\n")
	}},
	{"commondir through a link and back", func(t *testing.T, rt, admin, common, foreign string) {
		symlink(t, filepath.Join(foreign, "objects"), filepath.Join(admin, "..", "..", "side"))
		writeFile(t, filepath.Join(admin, "commondir"), "../../side/..\n")
	}},
	{"commondir ends in white space", func(t *testing.T, rt, admin, common, foreign string) {
		symlink(t, foreign, common+" ")
		writeFile(t, filepath.Join(admin, "commondir"), common+" \n")
	}},
	{"commondir starts with white space", func(t *testing.T, rt, admin, common, foreign string) {
		symlink(t, foreign, filepath.Join(admin, " x"))
		symlink(t, common, filepath.Join(admin, "x"))
		writeFile(t, filepath.Join(admin, "commondir"), " x\n")
	}},
	{"git file names it", func(t *testing.T, rt, admin, common, foreign string) {
		moveEntry(t, rt, admin, foreign)
		writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+filepath.Join(foreign, "worktrees", filepath.Base(admin))+"\n")
	}},
	{"git file through a link and back", func(t *testing.T, rt, admin, common, foreign string) {
		moveEntry(t, rt, admin, foreign)
		symlink(t, filepath.Join(foreign, "objects"), filepath.Join(common, "side"))
		writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+common+"/side/../worktrees/"+filepath.Base(admin)+"\n")
	}},
	{"entry is a link", func(t *testing.T, rt, admin, common, foreign string) {
		moveEntry(t, rt, admin, foreign)
		if err := os.Rename(admin, filepath.Join(t.TempDir(), "aside")); err != nil {
			t.Fatal(err)
		}
		symlink(t, filepath.Join(foreign, "worktrees", filepath.Base(admin)), admin)
	}},
	{"registry is a link", func(t *testing.T, rt, admin, common, foreign string) {
		moveEntry(t, rt, admin, foreign)
		if err := os.Rename(filepath.Dir(admin), filepath.Join(t.TempDir(), "aside")); err != nil {
			t.Fatal(err)
		}
		symlink(t, filepath.Join(foreign, "worktrees"), filepath.Dir(admin))
	}},
}

// moveEntry copies the worktree's admin entry into the registry of foreign.
func moveEntry(t *testing.T, rt, admin, foreign string) {
	t.Helper()
	to := filepath.Join(foreign, "worktrees", filepath.Base(admin))
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(to, os.DirFS(admin)); err != nil {
		t.Fatal(err)
	}
}

// However a worktree's links lead into another repository, no command and no dry run starts a
// program that repository names, and the tree stays.
// regression: F-loose-files-redirect
func TestRedirectedWorktreeRunsNothing(t *testing.T) {
	for _, arm := range configArms() {
		for _, r := range redirects {
			t.Run(arm.name+"/"+r.name, func(t *testing.T) {
				work := looseRepo(t)
				rt := resolvePath(arm.make(t, work))
				script, neverRan := probeProgram(t)
				common := resolvePath(filepath.Join(work, ".git"))
				r.make(t, rt, filepath.Join(common, "worktrees", filepath.Base(rt)), common, resolvePath(foreignClone(t, work, script)))
				for _, f := range []string{"README.md", ".gitignore"} {
					staleStat(t, filepath.Join(rt, f))
				}
				if !strings.Contains(r.name, "registry") {
					ageWorktreeAdmin(t, work, rt)
				}
				_ = os.Remove(filepath.Join(filepath.Dir(script), "ran")) // the fixture's own git calls
				_, stderr := runCapErr(t, arm.args(rt))
				neverRan(arm.name)
				if _, err := os.Stat(rt); err != nil {
					t.Fatalf("the tree was deleted:\n%s", stderr)
				}
			})
		}
	}
}

// targetGit tells git where everything is. Git must still read this worktree's own index,
// HEAD, config.worktree and sparse-checkout rules, and the repository's shared configuration
// and info/exclude; and the file the key check judged is the one git loads.
func TestTargetGitReadsTheWorktree(t *testing.T) {
	work := looseRepo(t)
	rt := resolvePath(addWorktree(t, "pinned"))
	common := resolvePath(filepath.Join(work, ".git"))
	mustGit(t, rt, "sparse-checkout", "set", "docs")
	mustGit(t, rt, "config", "--worktree", "assay.probe", "own")
	mustGit(t, work, "config", "assay.shared", "all")
	writeFile(t, filepath.Join(common, "info", "exclude"), "private.txt\n")
	put("docs/private.txt", "docs/staged.txt")(t, rt)
	mustGit(t, rt, "add", "docs/staged.txt")
	admin, err := linkedAdminDir(common, rt)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(args ...string) string {
		t.Helper()
		out, said, err := targetGit(common, admin, rt, args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, said)
		}
		return strings.TrimSpace(out)
	}
	// A link that changes after the check changes nothing: git is told where to look.
	script, neverRan := probeProgram(t)
	writeFile(t, filepath.Join(admin, "commondir"), resolvePath(foreignClone(t, work, script))+"\n")
	writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+filepath.Join(t.TempDir(), "nowhere")+"\n")
	staleStat(t, filepath.Join(rt, "README.md"))
	_ = os.Remove(filepath.Join(filepath.Dir(script), "ran"))
	for _, c := range []struct {
		want string
		args []string
	}{
		{"file:" + filepath.ToSlash(admin) + "/config.worktree\town", []string{"config", "--show-origin", "--get", "assay.probe"}},
		{"all", []string{"config", "--get", "assay.shared"}},
		{mustGit(t, work, "rev-parse", "refs/heads/pinned"), []string{"rev-parse", "HEAD"}},
		{"refs/heads/pinned", []string{"symbolic-ref", "HEAD"}},
		{"A  docs/staged.txt\n!! docs/private.txt", []string{"status", "--porcelain", "--ignored"}},
		{"H .gitignore\nH README.md\nH docs/staged.txt", []string{"ls-files", "-v"}},
		{"docs", []string{"sparse-checkout", "list"}},
	} {
		if got := ask(c.args...); got != c.want {
			t.Errorf("git %v = %q, want %q", c.args, got, c.want)
		}
	}
	neverRan("a read after the links changed")
}

// A .git file that names a sibling's entry leads git to that sibling's HEAD and index, in the
// right repository. Only the entry's own way back tells.
func TestLinkedAdminDirRefusesASiblingsEntry(t *testing.T) {
	work := looseRepo(t)
	rt, sibling := resolvePath(addWorktree(t, "mine")), resolvePath(addWorktree(t, "sibling"))
	common := resolvePath(filepath.Join(work, ".git"))
	writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+filepath.Join(common, "worktrees", filepath.Base(sibling))+"\n")
	if admin, err := linkedAdminDir(common, rt); err == nil || !strings.Contains(err.Error(), "belongs to another path") {
		t.Fatalf("admin = %q, err = %v, want the entry refused as another path's", admin, err)
	}
}

// The admin directory must be the registry's own, even when every link in it leads back here:
// one kept elsewhere can be changed by whoever owns that place.
func TestLinkedAdminDirRefusesALinkedRegistry(t *testing.T) {
	work := looseRepo(t)
	rt := resolvePath(addWorktree(t, "loose"))
	common := resolvePath(filepath.Join(work, ".git"))
	registry := filepath.Join(common, "worktrees")
	writeFile(t, filepath.Join(registry, filepath.Base(rt), "commondir"), common+"\n")
	if _, err := linkedAdminDir(common, rt); err != nil {
		t.Fatalf("the unmoved registry is refused: %v", err)
	}
	aside := filepath.Join(t.TempDir(), "aside")
	if err := os.Rename(registry, aside); err != nil {
		t.Skip("cannot move the registry to another folder")
	}
	symlink(t, aside, registry)
	if admin, err := linkedAdminDir(common, rt); err == nil {
		t.Fatalf("admin = %q, want a linked registry refused", admin)
	}
}

// Worktrees git makes with relative links, and a repository reached through a linked folder,
// are ordinary.
func TestLinkedAdminDirAcceptsOrdinaryWorktrees(t *testing.T) {
	work := looseRepo(t)
	via := filepath.Join(t.TempDir(), "via")
	symlink(t, filepath.Dir(work), via)
	common := resolvePath(filepath.Join(work, ".git"))
	for name, args := range map[string][]string{
		"absolute": {"-C", work},
		"relative": {"-C", work, "-c", "worktree.useRelativePaths=true"},
		"linked":   {"-C", filepath.Join(via, filepath.Base(work))},
	} {
		rt := filepath.Join(t.TempDir(), name)
		mustGit(t, "", append(args, "worktree", "add", "-q", "--detach", rt)...)
		if admin, err := linkedAdminDir(common, resolvePath(rt)); err != nil || admin != filepath.Join(common, "worktrees", name) {
			t.Errorf("%s: %q, %v", name, admin, err)
		}
		if name != "relative" {
			continue
		}
		// A git older than the setting wrote absolute links; write what a newer one does.
		rt, admin := resolvePath(rt), filepath.Join(common, "worktrees", name)
		there, err := filepath.Rel(rt, admin)
		if err != nil {
			t.Fatal(err)
		}
		back, err := filepath.Rel(admin, filepath.Join(rt, ".git"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+filepath.ToSlash(there)+"\n")
		writeFile(t, filepath.Join(admin, "gitdir"), filepath.ToSlash(back)+"\n")
		if got, err := linkedAdminDir(common, rt); err != nil || got != admin {
			t.Errorf("relative links: %q, %v", got, err)
		}
	}
}

// Git reads commondir and the .git file by its own rules. Whatever they hold, a worktree the
// check accepts is one git itself finds in this repository, and every spelling git or a person
// ordinarily leaves there is accepted.
// regression: F-loose-files-redirect
func TestLinkedAdminDirAgreesWithGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the generated names are not Windows file names")
	}
	work := looseRepo(t)
	rt := resolvePath(addWorktree(t, "loose"))
	common := resolvePath(filepath.Join(work, ".git"))
	admin := filepath.Join(common, "worktrees", filepath.Base(rt))
	script, _ := probeProgram(t)
	foreign := resolvePath(foreignClone(t, work, script))
	moveEntry(t, rt, admin, foreign)
	outside := resolvePath(t.TempDir())
	symlink(t, filepath.Dir(common), filepath.Join(outside, "via"))
	symlink(t, filepath.Join(foreign, "objects"), filepath.Join(admin, "side"))
	symlink(t, filepath.Join(common, "objects"), filepath.Join(admin, "own"))
	symlink(t, foreign, common+" ")
	symlink(t, foreign, filepath.Join(admin, " .."))
	symlink(t, filepath.Join(common, "worktrees"), filepath.Join(rt, "reg"))
	id := filepath.Base(admin)

	commons := []string{"../..", "../../", "../../.", "./../..", "..//..", "../../../.git", common, common + "/", outside + "/via/.git",
		"side/..", "own/..", "../" + id + "/../..", "side/../../..", "../../worktrees/..", foreign, foreign + "/../.git",
		"..", ".", "", "../../missing/..", "../../HEAD", "../../../.GIT", "~", "$HOME", common + "/../../nothing"}
	gits := []string{admin, admin + "/", admin + "/.", common + "/./worktrees//" + id, common + "/worktrees/../worktrees/" + id,
		outside + "/via/.git/worktrees/" + id, "reg/" + id, admin + "/side/../worktrees/" + id, admin + "/own/../worktrees/" + id,
		filepath.Join(foreign, "worktrees", id), common, foreign, common + "/worktrees", "", ".", "missing"}
	ordinary := map[string]bool{}
	for _, c := range []string{"../..", common, outside + "/via/.git"} {
		ordinary["commondir:"+c+"\n"] = true
		ordinary["commondir:"+c+"\r\n"] = true
	}
	for _, g := range []string{admin, outside + "/via/.git/worktrees/" + id} {
		ordinary[".git:gitdir: "+g+"\n"] = true
	}
	rel, err := filepath.Rel(rt, admin)
	if err != nil {
		t.Fatal(err)
	}
	gits = append(gits, rel) // worktree.useRelativePaths
	ordinary[".git:gitdir: "+rel+"\n"] = true

	same := func(a, b string) bool {
		x, errX := os.Stat(a)
		y, errY := os.Stat(b)
		return errX == nil && errY == nil && os.SameFile(x, y)
	}
	gitFinds := func() bool {
		cmd := execCommand("git", "rev-parse", "--path-format=absolute", "--git-common-dir", "--absolute-git-dir")
		cmd.Dir, cmd.Env = rt, scrubbedGitEnv()
		out, err := cmd.Output()
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		return err == nil && len(lines) == 2 && same(lines[0], common) && same(lines[1], admin)
	}
	accepted, refused := 0, 0
	try := func(file, path string, contents []string, prefix string) {
		orig, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range contents {
			for _, before := range []string{"", " ", "\t"} {
				for _, after := range []string{"\n", "", "\r\n", "\n\n", " \n", "\t\n", "\v\n", "\nx\n", "\x00x\n", "\u00a0\n"} {
					text := prefix + before + c + after
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
					got, err := linkedAdminDir(common, rt)
					if err != nil {
						refused++
						if ordinary[file+":"+text] {
							t.Errorf("%s %q is ordinary and was refused: %v", file, text, err)
						}
						continue
					}
					accepted++
					if got != admin {
						t.Errorf("%s %q: admin directory %q, want %q", file, text, got, admin)
					}
					if !gitFinds() {
						t.Errorf("%s %q was accepted, and git does not find this repository there", file, text)
					}
				}
			}
		}
		if err := os.WriteFile(path, orig, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	try("commondir", filepath.Join(admin, "commondir"), commons, "")
	try(".git", filepath.Join(rt, ".git"), gits, "gitdir: ")
	t.Logf("%d accepted, %d refused", accepted, refused)
	if accepted < len(ordinary) || refused == 0 {
		t.Fatalf("%d accepted and %d refused do not exercise both answers", accepted, refused)
	}
}

// The gates before the loose-file check read the worktree in this process, by rules that are
// not git's. Where the two readings of a link differ, the commits would be judged in one
// repository and the files in another, so the tree is kept.
// regression: F-loose-files-redirect
func TestRemoveRefusesALinkReadTwoWays(t *testing.T) {
	for _, form := range []string{"white space", "link and back"} {
		t.Run(form, func(t *testing.T) {
			work := looseRepo(t)
			rt := resolvePath(addWorktree(t, "loose"))
			common := resolvePath(filepath.Join(work, ".git"))
			admin := filepath.Join(common, "worktrees", filepath.Base(rt))
			mustGit(t, rt, "checkout", "-q", "--detach")
			put("only-here.txt")(t, rt)
			mustGit(t, rt, "add", "only-here.txt")
			mustGit(t, rt, "-c", "user.name=T", "-c", "user.email=t@e.st", "commit", "-q", "-m", "pushed nowhere")
			head := mustGit(t, rt, "rev-parse", "HEAD")
			// The reading that is not git's finds a repository where the commit is on a remote.
			other := filepath.Join(t.TempDir(), "other")
			mustGit(t, "", "clone", "-q", "--no-checkout", work, other)
			mustGit(t, other, "fetch", "-q", work, head)
			mustGit(t, other, "update-ref", "refs/remotes/origin/elsewhere", head)
			if form == "white space" {
				symlink(t, common, filepath.Join(admin, " x"))
				symlink(t, resolvePath(filepath.Join(other, ".git")), filepath.Join(admin, "x"))
				writeFile(t, filepath.Join(admin, "commondir"), " x\n")
			} else {
				// Cleaned on paper, "side/.." is the admin directory itself.
				symlink(t, filepath.Join(common, "objects"), filepath.Join(admin, "side"))
				for _, name := range []string{"refs", "objects"} {
					if err := os.CopyFS(filepath.Join(admin, name), os.DirFS(filepath.Join(other, ".git", name))); err != nil {
						t.Fatal(err)
					}
				}
				writeFile(t, filepath.Join(admin, "config"), "[core]\n\trepositoryformatversion = 0\n")
				writeFile(t, filepath.Join(admin, "commondir"), "side/..\n")
			}
			rc, stderr := runCapErr(t, []string{"remove", rt})
			if _, err := os.Stat(rt); err != nil || rc == 0 {
				t.Fatalf("rc=%d, tree error %v: a commit on no remote was deleted:\n%s", rc, err, stderr)
			}
			if _, err := linkedAdminDir(common, rt); err == nil {
				t.Error("the link is read two ways and was accepted")
			}
		})
	}
}

// From inside a worktree the repository is known only through that worktree's own links, so a
// redirected tree is then an ordinary worktree of the repository it names. Its configuration is
// not the desk's own until the command is started somewhere else.
// regression: F-loose-files-redirect
func TestStartedInsideRunsNoRepositoryFilter(t *testing.T) {
	for _, arm := range configArms() {
		if strings.HasPrefix(arm.name, "prune") || strings.HasPrefix(arm.name, "reap") {
			continue // the sweep holds the tree it is started in before it asks anything
		}
		t.Run(arm.name, func(t *testing.T) {
			work := looseRepo(t)
			rt := resolvePath(arm.make(t, work))
			script, neverRan := probeProgram(t)
			armFilter(t, work, script)
			staleStat(t, filepath.Join(rt, "README.md"))
			_ = os.Remove(filepath.Join(filepath.Dir(script), "ran"))
			start := rt // role-clean works from the top of a tree only
			if arm.name != "role-clean" {
				start = filepath.Join(rt, "docs")
				if err := os.MkdirAll(start, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			base := getwd
			getwd = func() (string, error) { return start, nil }
			_, stderr := runCapErr(t, arm.args(rt))
			getwd = base
			neverRan(arm.name)
			if _, err := os.Stat(rt); err != nil {
				t.Fatalf("the tree was deleted:\n%s", stderr)
			}
			if !strings.Contains(stderr, "filter.probe.clean") {
				t.Fatalf("the refusal does not name the setting:\n%s", stderr)
			}
			// From the repository itself the same tree goes: its filters are the desk's own.
			if rc, stderr := runCapErr(t, arm.args(rt)); rc != 0 {
				t.Fatalf("from the repository rc=%d:\n%s", rc, stderr)
			}
			if _, err := os.Stat(rt); !os.IsNotExist(err) {
				t.Fatal("from the repository the tree was kept")
			}
		})
	}
}
