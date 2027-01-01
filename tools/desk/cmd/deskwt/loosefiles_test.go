package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const looseIgnoreRules = "node_modules\n__pycache__/\n.env\n*.log\nbuild/\n/tools/desk/dist/\n/statusgen/statusgen\n"

// looseRepo is a fixture repository whose mainline commits looseIgnoreRules.
func looseRepo(t *testing.T) string {
	t.Helper()
	work := newRepo(t)
	withEnv(t, work)
	writeFile(t, filepath.Join(work, ".gitignore"), looseIgnoreRules)
	mustGit(t, work, "add", ".gitignore")
	mustGit(t, work, "commit", "-m", "ignore rules")
	mustGit(t, work, "push", "--quiet", "origin", "main")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
	return work
}

func put(paths ...string) func(*testing.T, string) {
	return func(t *testing.T, rt string) {
		t.Helper()
		for _, p := range paths {
			writeFile(t, filepath.Join(rt, filepath.FromSlash(p)), "SENTINEL-CONTENT\n")
		}
	}
}

// built plants files that start with an executable's header, under existing cmd directories.
func built(cmds string, paths ...string) func(*testing.T, string) {
	return func(t *testing.T, rt string) {
		t.Helper()
		for _, c := range strings.Fields(cmds) {
			if err := os.MkdirAll(filepath.Join(rt, filepath.FromSlash(c)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for i, p := range paths {
			header := []string{"\x7fELF", "MZ\x90\x00", "\xcf\xfa\xed\xfe", "\xca\xfe\xba\xbe"}[i%4]
			writeFile(t, filepath.Join(rt, filepath.FromSlash(p)), header+"\x02\x01\x01")
		}
	}
}

func all(plants ...func(*testing.T, string)) func(*testing.T, string) {
	return func(t *testing.T, rt string) {
		t.Helper()
		for _, p := range plants {
			p(t, rt)
		}
	}
}

// looseCases is the rule, both ways. want is what the reason must name; "" means removable.
var looseCases = []struct {
	name  string
	plant func(t *testing.T, rt string)
	want  string
}{
	{"nothing", put(), ""},
	{"untracked note", put("notes.md"), "notes.md"},
	{"untracked in a directory", put("docs/plan/notes.md"), "docs/plan/notes.md"},
	{"ignored env", put(".env"), ".env"},
	{"ignored log", put("run.log"), "run.log"},
	{"ignored build directory", put("build/hand-made.txt"), "build/"},
	{"node_modules alone", put("node_modules/p/index.js", "node_modules/.package-lock.json",
		"node_modules/.yarn-integrity", "node_modules/.modules.yaml", "node_modules/.pnpm-workspace-state-v1.json", "web/node_modules/@s/q/a.js"), ""},
	{"node_modules plus env", put("node_modules/p/index.js", ".env"), ".env"},
	{"file directly in node_modules", put("node_modules/p/index.js", "node_modules/.env"), "node_modules/.env"},
	{"note directly in node_modules", put("node_modules/notes.md"), "node_modules/notes.md"},
	{"env inside a package", put("node_modules/p/lib/.env"), "node_modules/p/lib/.env"},
	{"env.local inside a package", put("node_modules/p/.env.local"), "node_modules/p/.env.local"},
	{"envrc inside a package", put("node_modules/p/.envrc"), "node_modules/p/.envrc"},
	{"env-prod inside a package", put("node_modules/p/.env-prod"), "node_modules/p/.env-prod"},
	{"env_local inside a package", put("node_modules/p/.env_local"), "node_modules/p/.env_local"},
	{"prod.env inside a package", put("node_modules/p/prod.env"), "node_modules/p/prod.env"},
	{"other files inside a package", put("node_modules/p/notes.md", "node_modules/p/.env.example", "node_modules/p/.env-sample",
		"node_modules/p/.env.local.template", "node_modules/p/example.env", "node_modules/p/env.js", "node_modules/p/.environment"), ""},
	{"env hidden below an ignored directory", put("build/sub/.env", "node_modules/p/index.js"), "build/"},
	{"git repository in node_modules", func(t *testing.T, rt string) {
		put("node_modules/p/index.js")(t, rt)
		mustGit(t, filepath.Join(rt, "node_modules", "p"), "init", "-q")
	}, "node_modules/p/.git"},
	{"linked checkout in node_modules", put("node_modules/p/index.js", "node_modules/p/.git"), "node_modules/p/.git"},
	{"bare repository in node_modules", func(t *testing.T, rt string) {
		put("node_modules/p/index.js")(t, rt)
		mustGit(t, rt, "init", "-q", "--bare", filepath.Join("node_modules", "p", "store"))
	}, "node_modules/p/store"},
	{"symlink standing in for node_modules", func(t *testing.T, rt string) {
		if err := os.Symlink(t.TempDir(), filepath.Join(rt, "node_modules")); err != nil {
			t.Skip("symlinks unavailable")
		}
	}, "node_modules"},
	{"untracked nested repository", func(t *testing.T, rt string) {
		put("nested/a.txt")(t, rt)
		mustGit(t, filepath.Join(rt, "nested"), "init", "-q")
	}, "nested/"},
	{"python cache", put("__pycache__/m.cpython-313.pyc", "lib/__pycache__/m.cpython-313.opt-1.pyc",
		"lib/deep/er/__pycache__/n.cpython-312.pyc", "lib/__pycache__/n.cpython-313.pyc.140213"), ""},
	{"Finder file in a python cache", put("lib/__pycache__/m.cpython-313.pyc", "lib/__pycache__/.DS_Store"), "lib/__pycache__/.DS_Store"},
	{"note in a python cache", put("lib/__pycache__/m.pyc", "lib/__pycache__/notes.txt"), "lib/__pycache__/notes.txt"},
	{"desk build output", built("tools/desk/cmd/deskwt tools/desk/cmd/deskboot tools/desk/cmd/muhar tools/desk/cmd/cellctl",
		"tools/desk/dist/deskwt", "tools/desk/dist/deskboot.exe", "tools/desk/dist/muhar", "tools/desk/dist/cellctl"), ""},
	{"note in the desk build output", all(built("tools/desk/cmd/deskwt", "tools/desk/dist/deskwt"), put("tools/desk/dist/release-notes.md")), "tools/desk/dist/release-notes.md"},
	{"extensionless note in the desk build output", all(built("tools/desk/cmd/deskwt", "tools/desk/dist/deskwt"), put("tools/desk/dist/notes")), "tools/desk/dist/notes"},
	{"text named like a command", all(built("tools/desk/cmd/deskwt"), put("tools/desk/dist/deskwt")), "tools/desk/dist/deskwt"},
	{"binary no command builds", built("tools/desk/cmd/deskwt", "tools/desk/dist/mytool"), "tools/desk/dist/mytool"},
	{"empty file named like a command", all(built("tools/desk/cmd/deskwt"), func(t *testing.T, rt string) {
		writeFile(t, filepath.Join(rt, "tools", "desk", "dist", "deskwt"), "")
	}), "tools/desk/dist/deskwt"},
	{"compiled program outside the build output", put("statusgen/statusgen"), "statusgen/statusgen"},
	{"empty ignored directory", func(t *testing.T, rt string) {
		if err := os.MkdirAll(filepath.Join(rt, "build", "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}, ""},
	{"git config hides untracked files", func(t *testing.T, rt string) {
		mustGit(t, rt, "config", "status.showUntrackedFiles", "no")
		put("notes.md")(t, rt)
	}, "notes.md"},
	{"ignored by info/exclude", func(t *testing.T, rt string) {
		common := mustGit(t, rt, "rev-parse", "--path-format=absolute", "--git-common-dir")
		writeFile(t, filepath.Join(common, "info", "exclude"), "private.txt\n")
		put("private.txt")(t, rt)
	}, "private.txt"},
	{"ignored by core.excludesFile", func(t *testing.T, rt string) {
		global := filepath.Join(t.TempDir(), "ignore")
		writeFile(t, global, "private.txt\n")
		mustGit(t, rt, "config", "core.excludesFile", global)
		put("private.txt")(t, rt)
	}, "private.txt"},
	{"core.worktree names another directory", func(t *testing.T, rt string) {
		put("notes.md")(t, rt)
		mustGit(t, rt, "config", "extensions.worktreeConfig", "true")
		mustGit(t, rt, "config", "--worktree", "core.worktree", t.TempDir())
	}, "notes.md"},
	{"fsmonitor and untracked cache on", func(t *testing.T, rt string) {
		mustGit(t, rt, "config", "core.fsmonitor", "false-program-that-does-not-exist")
		mustGit(t, rt, "config", "core.untrackedCache", "true")
		put("notes.md")(t, rt)
	}, "notes.md"},
	{"skip-worktree edit", func(t *testing.T, rt string) {
		mustGit(t, rt, "update-index", "--skip-worktree", "README.md")
		put("README.md")(t, rt)
	}, "README.md"},
	{"skip-worktree without an edit", func(t *testing.T, rt string) {
		mustGit(t, rt, "update-index", "--skip-worktree", "README.md")
	}, ""},
	{"skip-worktree file absent", func(t *testing.T, rt string) {
		mustGit(t, rt, "update-index", "--skip-worktree", "README.md")
		if err := os.Remove(filepath.Join(rt, "README.md")); err != nil {
			t.Fatal(err)
		}
	}, ""},
	{"skip-worktree and assume-unchanged edit", func(t *testing.T, rt string) {
		mustGit(t, rt, "update-index", "--assume-unchanged", "--skip-worktree", "README.md")
		put("README.md")(t, rt)
	}, "README.md"}, // git applies one of the two flags given in one call
	{"skip-worktree over assume-unchanged edit", func(t *testing.T, rt string) {
		mustGit(t, rt, "update-index", "--assume-unchanged", "README.md")
		mustGit(t, rt, "update-index", "--skip-worktree", "README.md")
		put("README.md")(t, rt)
	}, "README.md"},
	{"assume-unchanged without an edit", func(t *testing.T, rt string) {
		mustGit(t, rt, "update-index", "--assume-unchanged", "README.md")
	}, ""},
	{"many files", put("n1", "n2", "n3", "n4", "n5", "n6", "n7"), "n5 and 2 more"},
}

// holdOf asks the check about rt as a worktree of the fixture repository it was cut from.
func holdOf(rt string) string {
	wd, _ := getwd()
	return looseHold(resolvePath(filepath.Join(wd, ".git")), rt, nil)
}

// The inventory itself, one row per rule.
// regression: F-loose-files
func TestLooseFilesRule(t *testing.T) {
	for _, c := range looseCases {
		t.Run(c.name, func(t *testing.T) {
			looseRepo(t)
			rt := resolvePath(addWorktree(t, "rule"))
			c.plant(t, rt)
			got := holdOf(rt)
			if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
				t.Fatalf("hold = %q, want one naming %q", got, c.want)
			}
			if strings.Contains(got, "SENTINEL") {
				t.Fatalf("the reason prints file content: %q", got)
			}
		})
	}
}

// looseArms are the arms that delete a tree. Each builds a tree only the loose-file gate can
// hold, and runs the arm on it.
type looseArm struct {
	name string
	make func(t *testing.T, work string) string
	args func(rt string) []string
	kept int // exit code when the tree is kept
}

var looseArms = []looseArm{
	{"prune", func(t *testing.T, work string) string {
		rt := addWorktree(t, "loose")
		advanceMain(t, work, "past")
		return rt
	}, func(string) []string { return []string{"prune"} }, deskkit.ExitOK},
	{"prune at tip", func(t *testing.T, work string) string {
		rt := addWorktree(t, "loose")
		ageWorktreeAdmin(t, work, rt)
		return rt
	}, func(string) []string { return []string{"prune"} }, deskkit.ExitOK},
	{"reap", func(t *testing.T, work string) string {
		rt, _ := openPRWorktree(t, work, "loose")
		return rt
	}, func(string) []string { return []string{"prune", "--reap-dead-sessions"} }, deskkit.ExitOK},
	{"remove", func(t *testing.T, work string) string { return addWorktree(t, "loose") },
		func(rt string) []string { return []string{"remove", rt} }, deskkit.ExitRefused},
	{"role-clean", func(t *testing.T, _ string) string {
		if rc, stderr := runCapErr(t, []string{"role-init", "--role", "verifier", "--session", "gc"}); rc != deskkit.ExitOK {
			t.Fatalf("role-init rc=%d:\n%s", rc, stderr)
		}
		return filepath.Join(tmpBaseDir, "tracker-verify-desk-gc")
	}, func(string) []string { return []string{"role-clean", "--role", "verifier", "--session", "gc"} }, deskkit.ExitRefused},
}

// Every removing arm keeps a tree with a loose file and names it, and still removes one whose
// only extra content is rebuildable.
// regression: F-loose-files
func TestLooseFilesHoldEveryArm(t *testing.T) {
	for _, arm := range looseArms {
		for _, c := range []struct {
			name  string
			plant func(*testing.T, string)
			want  string
		}{
			{"note", put("notes.md"), "notes.md"},
			{"env", put(".env"), ".env"},
			{"modules", put("node_modules/p/index.js"), ""},
			{"modules plus env", put("node_modules/p/index.js", ".env"), ".env"},
		} {
			t.Run(arm.name+"/"+c.name, func(t *testing.T) {
				work := looseRepo(t)
				rt := arm.make(t, work)
				c.plant(t, rt)
				rc, stderr := runCapErr(t, arm.args(rt))
				_, err := os.Stat(rt)
				if c.want == "" {
					if rc != deskkit.ExitOK || !os.IsNotExist(err) {
						t.Fatalf("rc=%d, tree still there=%v, want it removed:\n%s", rc, err == nil, stderr)
					}
					return
				}
				if err != nil {
					t.Fatalf("the tree holding %s was deleted:\n%s", c.want, stderr)
				}
				assertExists(t, filepath.Join(rt, c.want))
				if rc != arm.kept || !strings.Contains(stderr, c.want) {
					t.Fatalf("rc=%d, want %d with %s named:\n%s", rc, arm.kept, c.want, stderr)
				}
			})
		}
	}
}

// The refusal of a verb a person ran says what to do, and offers no flag.
func TestRemoveLooseFileRefusalSaysWhatToDo(t *testing.T) {
	looseRepo(t)
	rt := addWorktree(t, "told")
	put(".env")(t, rt)
	rc, stderr := runCapErr(t, []string{"remove", rt})
	if rc != deskkit.ExitRefused || !strings.Contains(stderr, "copy it outside the worktree, delete the named paths") ||
		strings.Contains(stderr, "force") {
		t.Fatalf("rc=%d:\n%s", rc, stderr)
	}
	if err := os.Remove(filepath.Join(rt, ".env")); err != nil {
		t.Fatal(err)
	}
	if rc, stderr = runCapErr(t, []string{"remove", rt}); rc != deskkit.ExitOK {
		t.Fatalf("remove after following the refusal rc=%d:\n%s", rc, stderr)
	}
}

// A dry run and a live run give the same reason, and the dry run plans no removal.
// regression: F-loose-files
func TestLooseFilesDryRunMatchesLive(t *testing.T) {
	work := looseRepo(t)
	rt := addWorktree(t, "dry")
	advanceMain(t, work, "past")
	put("notes.md", ".env")(t, rt)
	held := func(args ...string) string {
		t.Helper()
		rc, stderr := runCapErr(t, args)
		if rc != deskkit.ExitOK {
			t.Fatalf("rc=%d:\n%s", rc, stderr)
		}
		for line := range strings.SplitSeq(stderr, "\n") {
			if strings.Contains(line, "skipped "+resolvePath(rt)) {
				if !strings.Contains(line, "notes.md") || !strings.Contains(line, ".env") {
					t.Fatalf("the hold does not name both files: %s", line)
				}
				return line
			}
		}
		t.Fatalf("no hold line for the tree:\n%s", stderr)
		return ""
	}
	plan := held("prune", "--dry-run")
	if live := held("prune", "--no-singleton"); live != plan {
		t.Fatalf("dry run says %q, live run says %q", plan, live)
	}
	if _, stderr := runCapErr(t, []string{"prune", "--dry-run"}); !strings.Contains(stderr, "would remove 0 ") {
		t.Fatalf("the dry run plans to remove a held tree:\n%s", stderr)
	}
	assertExists(t, filepath.Join(rt, "notes.md"))
}

// The check must not write the index it reads: a refreshed index is activity to the next sweep.
func TestLooseFilesWritesNothing(t *testing.T) {
	work := looseRepo(t)
	rt := addWorktree(t, "quiet")
	later := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(rt, "README.md"), later, later); err != nil {
		t.Fatal(err) // stat-dirty, so a plain `git status` would rewrite the index
	}
	index := filepath.Join(work, ".git", "worktrees", filepath.Base(rt), "index")
	before, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	if hold := holdOf(resolvePath(rt)); hold != "" {
		t.Fatalf("hold = %q", hold)
	}
	if after, err := os.Stat(index); err != nil || !after.ModTime().Equal(before.ModTime()) || !os.SameFile(before, after) {
		t.Fatalf("the inventory rewrote the index (%v)", err)
	}
}

// An inventory that fails holds, in every arm.
// regression: F-loose-files
func TestLooseFilesInventoryFailureHolds(t *testing.T) {
	for _, arm := range looseArms {
		t.Run(arm.name, func(t *testing.T) {
			work := looseRepo(t)
			rt := arm.make(t, work)
			orig := looseFilesIn
			looseFilesIn = func(string, string, *gitcore.TrackedLook) (looseFiles, error) {
				return looseFiles{}, errors.New("planted failure")
			}
			t.Cleanup(func() { looseFilesIn = orig })
			rc, stderr := runCapErr(t, arm.args(rt))
			assertExists(t, rt)
			want := arm.kept
			if want != deskkit.ExitOK {
				want = deskkit.ExitUnverifiable
			}
			if rc != want || !strings.Contains(stderr, "planted failure") {
				t.Fatalf("rc=%d, want %d with the cause:\n%s", rc, want, stderr)
			}
		})
	}
}

// Git output that is cut short, carries a warning or cannot be parsed is not an inventory.
func TestLooseGitFailsClosed(t *testing.T) {
	looseRepo(t)
	rt := resolvePath(addWorktree(t, "cut"))
	for name, script := range map[string]string{
		"cut short":   `printf '?? notes'`,
		"warning":     `echo "warning: could not open directory 'x/': Permission denied" >&2`,
		"failure":     `exit 128`,
		"unparseable": `printf 'x\0'`,
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("needs a POSIX shell")
			}
			orig := execCommand
			execCommand = func(name string, args ...string) *exec.Cmd {
				if slices.Contains(args, "config") {
					return orig(name, args...)
				}
				return exec.Command("/bin/sh", "-c", script)
			}
			t.Cleanup(func() { execCommand = orig })
			if hold := holdOf(rt); !strings.HasPrefix(hold, "could-not-check") {
				t.Fatalf("hold = %q, want could-not-check", hold)
			}
		})
	}
	if err := os.Remove(filepath.Join(rt, ".git")); err != nil {
		t.Fatal(err)
	}
	if hold := holdOf(rt); !strings.HasPrefix(hold, "could-not-check") {
		t.Fatalf("a tree with no .git: hold = %q, want could-not-check", hold)
	}
}

// A directory git cannot open holds the tree. Mode bits do not bind root, so root skips this.
func TestLooseFilesUnreadableDirectoryHolds(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("mode bits do not stop this user from reading")
	}
	looseRepo(t)
	rt := resolvePath(addWorktree(t, "unreadable"))
	for _, dir := range []string{"closed", filepath.Join("node_modules", "p")} {
		put(filepath.ToSlash(dir)+"/f")(t, rt)
		closed := filepath.Join(rt, dir)
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		hold := holdOf(rt)
		if err := os.Chmod(closed, 0o755); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(hold, "could-not-check") {
			t.Fatalf("%s unreadable: hold = %q, want could-not-check", dir, hold)
		}
		if err := os.RemoveAll(filepath.Join(rt, strings.Split(filepath.ToSlash(dir), "/")[0])); err != nil {
			t.Fatal(err)
		}
	}
}

// A submodule's own loose files are in no status of the parent.
func TestLooseFilesSubmoduleHolds(t *testing.T) {
	work := looseRepo(t)
	sub := newRepo(t)
	mustGit(t, work, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "vendor/lib")
	mustGit(t, work, "commit", "-m", "submodule")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
	rt := resolvePath(addWorktree(t, "submodule"))
	if hold := holdOf(rt); hold != "" {
		t.Fatalf("an uninitialised submodule holds the tree: %q", hold)
	}
	put("vendor/lib/notes.md")(t, rt)
	if hold := holdOf(rt); !strings.Contains(hold, "vendor/lib") {
		t.Fatalf("hold = %q, want vendor/lib named", hold)
	}
}

// The tracked-status read that runs before the check writes a .git file into the directory of a
// submodule the repository has initialised elsewhere. That file is deskwt's own doing, so a
// worktree that never used the submodule goes; one with anything more in it stays, and the
// refusal names the command that clears it.
func TestLooseFilesUnusedSubmoduleDoesNotHold(t *testing.T) {
	for _, arm := range looseArms[:4] {
		for _, loose := range []bool{false, true} {
			t.Run(arm.name+map[bool]string{false: "/unused", true: "/used"}[loose], func(t *testing.T) {
				work := looseRepo(t)
				mustGit(t, work, "-c", "protocol.file.allow=always", "submodule", "add", "-q", newRepo(t), "vendor/lib")
				mustGit(t, work, "commit", "-m", "submodule")
				mustGit(t, work, "push", "--quiet", "origin", "main")
				mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
				rt := arm.make(t, work)
				if loose {
					mustGit(t, rt, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
					ageWorktreeAdmin(t, work, rt) // the update wrote there
				}
				rc, stderr := runCapErr(t, arm.args(rt))
				_, err := os.Stat(rt)
				if !loose {
					if rc != deskkit.ExitOK || !os.IsNotExist(err) {
						t.Fatalf("rc=%d, tree still there=%v, want it removed:\n%s", rc, err == nil, stderr)
					}
					return
				}
				if err != nil || rc != arm.kept || !strings.Contains(stderr, "vendor/lib") || !strings.Contains(stderr, "git submodule deinit") ||
					!strings.Contains(stderr, "push its commits") || strings.Contains(stderr, "delete the named paths") {
					t.Fatalf("rc=%d, tree error %v, want it kept with vendor/lib and the way out named:\n%s", rc, err, stderr)
				}
			})
		}
	}
}

// core.worktree, shared or per worktree, cannot point the check at another, clean tree.
func TestRemoveLooseFileUnderCoreWorktree(t *testing.T) {
	for _, scope := range []string{"--local", "--worktree"} {
		t.Run(scope, func(t *testing.T) {
			work := looseRepo(t)
			rt, clean := addWorktree(t, "loose"), addWorktree(t, "clean")
			put("wip.go")(t, rt)
			mustGit(t, rt, "config", scope, "core.worktree", clean)
			rc, stderr := runCapErr(t, []string{"remove", rt})
			assertExists(t, filepath.Join(rt, "wip.go"))
			if rc != deskkit.ExitRefused || !strings.Contains(stderr, "wip.go") {
				t.Fatalf("rc=%d in %s, want %d with wip.go named:\n%s", rc, work, deskkit.ExitRefused, stderr)
			}
		})
	}
}

// Git's stat settings can make an edit of the same size and time look unchanged. The check
// overrides them. Git compares whole seconds, so the edit is made in a later one.
func TestLooseFilesSameSizeEditHolds(t *testing.T) {
	for _, setting := range [][2]string{{"core.trustctime", "false"}, {"core.checkStat", "minimal"}} {
		for _, arm := range []int{0, 3} { // prune, remove
			arm := looseArms[arm]
			t.Run(setting[0]+"/"+arm.name, func(t *testing.T) {
				work := looseRepo(t)
				rt := arm.make(t, work)
				mustGit(t, work, "config", setting[0], setting[1])
				file, then := filepath.Join(rt, "README.md"), time.Now().Add(-time.Hour)
				if err := os.Chtimes(file, then, then); err != nil {
					t.Fatal(err)
				}
				mustGit(t, rt, "status")
				content, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				time.Sleep(1100 * time.Millisecond)
				writeFile(t, file, strings.Repeat("X", len(content)))
				if err := os.Chtimes(file, then, then); err != nil {
					t.Fatal(err)
				}
				rc, stderr := runCapErr(t, arm.args(rt))
				assertExists(t, file)
				if rc != arm.kept || !strings.Contains(stderr, "README.md") {
					t.Fatalf("rc=%d, want %d with README.md named:\n%s", rc, arm.kept, stderr)
				}
			})
		}
	}
}

// A file that appears between the judgement and the delete keeps the tree, in every arm, and
// a locked tree keeps its lock.
// regression: F-loose-files
func TestLooseFileCreatedBeforeDeleteHolds(t *testing.T) {
	// role-clean is left out: it judges and deletes in one step, so it asks once.
	const plain = 4 // the arms from here on hold a lock
	arms := append(slices.Clone(looseArms[:plain]), looseArms[2], looseArms[3])
	arms[plain].name, arms[plain+1].name = "reap locked", "remove own lock"
	arms[plain].make = func(t *testing.T, work string) string {
		rt, _ := openPRWorktree(t, work, "loose")
		lockAs(t, work, rt, "dead-session")
		plantBeacon(t, "dead-session", time.Now().Add(-6*time.Hour))
		return rt
	}
	arms[plain+1].make = func(t *testing.T, work string) string {
		rt := addWorktree(t, "loose")
		lockAs(t, work, rt, "test")
		return rt
	}
	for i, arm := range arms {
		t.Run(arm.name, func(t *testing.T) {
			work := looseRepo(t)
			t.Setenv("DESK_SESSION", "")
			rt := arm.make(t, work)
			orig, reads := looseFilesIn, 0
			looseFilesIn = func(common, dir string, look *gitcore.TrackedLook) (looseFiles, error) {
				l, err := orig(common, dir, look)
				if reads++; reads == 1 {
					put("late.md")(t, rt)
				}
				return l, err
			}
			t.Cleanup(func() { looseFilesIn = orig })
			_, stderr := runCapErr(t, arm.args(rt))
			if reads != 2 {
				t.Fatalf("the inventory ran %d times, want 2:\n%s", reads, stderr)
			}
			assertExists(t, filepath.Join(rt, "late.md"))
			if !strings.Contains(stderr, "late.md") {
				t.Fatalf("the hold does not name the new file:\n%s", stderr)
			}
			if i >= plain {
				assertLocked(t, work, rt, true)
			}
		})
	}
}

// The inventory starts processes and walks directories, so a sweep takes it only for a tree
// every cheaper gate passed.
func TestLooseFilesReadOnlyForSurvivors(t *testing.T) {
	work := looseRepo(t)
	merged, unmerged, dirty, locked := addWorktree(t, "r-merged"), addWorktree(t, "r-unmerged"), addWorktree(t, "r-dirty"), addWorktree(t, "r-locked")
	writeFile(t, filepath.Join(unmerged, "f.txt"), "x\n")
	mustGit(t, unmerged, "add", "f.txt")
	mustGit(t, unmerged, "commit", "-m", "unmerged")
	writeFile(t, filepath.Join(dirty, "README.md"), "edited\n")
	mustGit(t, work, "worktree", "lock", locked)
	advanceMain(t, work, "past")
	fresh := addWorktree(t, "r-fresh")
	reads := map[string]int{}
	orig := looseFilesIn
	looseFilesIn = func(common, rt string, look *gitcore.TrackedLook) (looseFiles, error) {
		reads[rt]++
		return orig(common, rt, look)
	}
	t.Cleanup(func() { looseFilesIn = orig })
	if rc, stderr := runCapErr(t, []string{"prune"}); rc != deskkit.ExitOK {
		t.Fatalf("rc=%d:\n%s", rc, stderr)
	}
	if len(reads) != 1 || reads[resolvePath(merged)] != 2 {
		t.Fatalf("inventories = %v, want two for %s alone (held: %s %s %s %s)", reads, merged, unmerged, dirty, locked, fresh)
	}
}

// Each build path on the closed list is one this repository ignores, so the list and the
// ignore files cannot drift apart.
func TestRebuildablePathsAreIgnoredHere(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".git")); err != nil {
		t.Skip("not a git checkout of the repository")
	}
	var paths []string
	for p := range rebuildableBinDirs {
		paths = append(paths, p+"/deskwt")
	}
	for _, p := range paths {
		cmd := exec.Command("git", "check-ignore", "-q", "--no-index", p)
		cmd.Dir, cmd.Env = root, scrubbedGitEnv()
		if err := cmd.Run(); err != nil {
			t.Errorf("%s is on the closed list but this repository does not ignore it: %v", p, err)
		}
	}
}

// The built binary, called the way deskboot calls it at every desk start
// (`deskwt prune --repo <root>`), on trees idle for longer than the default window.
// regression: F-loose-files
func TestPruneBinaryKeepsLooseFiles(t *testing.T) {
	bin := cliBuildBinary(t)
	work := looseRepo(t)
	trees := map[string]func(*testing.T, string){
		"note": put("notes.md"), "env": put(".env"), "both": put("node_modules/p/i.js", ".env"),
		"modules": put("node_modules/p/i.js"), "clean": put(),
	}
	at := func(name string) string { return filepath.Join(work, ".claude", "worktrees", name) }
	for name := range trees {
		mustGit(t, work, "worktree", "add", "-q", "-b", "b-"+name, at(name), "refs/remotes/origin/main")
	}
	advanceMain(t, work, "past")
	old := time.Now().Add(-3 * time.Hour)
	for name, plant := range trees {
		plant(t, at(name))
		admin := filepath.Join(work, ".git", "worktrees", name)
		for _, p := range []string{at(name), admin, filepath.Join(admin, "HEAD"), filepath.Join(admin, "index"),
			filepath.Join(admin, "logs", "HEAD"), filepath.Join(admin, "ORIG_HEAD"), filepath.Join(admin, "FETCH_HEAD")} {
			if err := os.Chtimes(p, old, old); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
	prune := func(extra ...string) string {
		t.Helper()
		cmd := goquiet.Cmd(exec.Command(bin, append([]string{"prune", "--repo", work}, extra...)...))
		cmd.Dir = t.TempDir()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("deskwt prune %v: %v\n%s", extra, err, out)
		}
		return string(out)
	}
	if out := prune("--dry-run"); !strings.Contains(out, "would remove 2 ") || !strings.Contains(out, "notes.md") || !strings.Contains(out, ".env") {
		t.Fatalf("dry run:\n%s", out)
	}
	out := prune()
	for name := range trees {
		_, err := os.Stat(at(name))
		if keep := name != "modules" && name != "clean"; keep != (err == nil) {
			t.Errorf("%s: kept=%v, want %v", name, err == nil, keep)
		}
	}
	if !strings.Contains(out, "removed 2 ") || !strings.Contains(out, "notes.md") || !strings.Contains(out, ".env") {
		t.Errorf("live run does not name the files that held a tree:\n%s", out)
	}
}

// The reap's own status read does not know the user's excludes file, so it calls a
// node_modules/ ignored only there untracked. That must not take the decision from the
// ordinary sweep: with and without --reap-dead-sessions a merged tree gets one answer.
func TestReapAgreesWithPruneOnUserExcludes(t *testing.T) {
	for _, reap := range []bool{false, true} {
		for _, c := range []struct {
			plant, want string // want is named when the tree is kept; "" means removed
		}{{"node_modules/p/index.js", ""}, {"private.txt", "private.txt"}, {"notes.md", "notes.md"}} {
			t.Run(map[bool]string{false: "prune/", true: "reap/"}[reap]+c.plant, func(t *testing.T) {
				work := newRepo(t)
				withEnv(t, work)
				rt := addWorktree(t, "excluded")
				advanceMain(t, work, "past")
				user := filepath.Join(t.TempDir(), "ignore")
				writeFile(t, user, "node_modules/\nprivate.txt\n")
				mustGit(t, work, "config", "--global", "core.excludesFile", user)
				put(c.plant)(t, rt)
				args := []string{"prune"}
				if reap {
					args = append(args, "--reap-dead-sessions")
				}
				rc, stderr := runCapErr(t, args)
				_, err := os.Stat(rt)
				if rc != deskkit.ExitOK || (err == nil) != (c.want != "") || !strings.Contains(stderr, c.want) {
					t.Fatalf("rc=%d, kept=%v, want kept=%v naming %q:\n%s", rc, err == nil, c.want != "", c.want, stderr)
				}
			})
		}
	}
}
