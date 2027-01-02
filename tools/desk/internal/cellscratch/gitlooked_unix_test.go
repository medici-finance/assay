//go:build darwin || linux

package cellscratch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// judged sweeps an expired dead desk whose work dir holds one entry, "copy", that make
// builds, and returns why it was kept, "" when it went.
func judged(t *testing.T, make func(d string)) string {
	t.Helper()
	s := scratchStore(t)
	quietSystem(s)
	return judgedIn(t, s, expiredDesk(t, s), make)
}

func judgedIn(t *testing.T, s *Store, r *Run, make func(d string)) string {
	t.Helper()
	d := filepath.Join(r.Work(), "copy")
	make(d)
	dry, row := rowOf(t, s, r, false), rowOf(t, s, r, true)
	if !slices.Equal(dry.Kept, row.Kept) {
		t.Fatalf("dry run disagrees: %q %q", dry.Kept, row.Kept)
	}
	if exists(t, d) != (len(row.Kept) == 1) || exists(t, d+removingSuffix) {
		t.Fatalf("there=%v, but the row says %+v", exists(t, d), row)
	}
	return strings.Join(row.Kept, "; ")
}

// What a repository holds and no check looked at keeps it, and the report names it.
//
// regression: #5353
func TestScratchGitLookedAt(t *testing.T) {
	forge := newProofForge(t)
	put := func(name, content string) func(d string) {
		return func(d string) {
			forge.clone(d)
			p := filepath.Join(d, filepath.FromSlash(name))
			must(t, os.MkdirAll(filepath.Dir(p), 0700))
			must(t, os.WriteFile(p, []byte(content), 0600))
		}
	}
	zero := strings.Repeat("0", 40)
	for _, c := range []struct {
		name string
		make func(d string)
		want string
	}{
		{"linked worktree below .git", func(d string) {
			forge.clone(d)
			forge.git(d, "worktree", "add", "-q", "--detach", ".git/wt")
			must(t, os.WriteFile(filepath.Join(d, ".git/wt/new"), []byte("new"), 0600))
		}, "could not be judged: wt/"},
		{"repository below .git", func(d string) {
			forge.clone(d)
			forge.clone(filepath.Join(d, ".git", "tools", "own"))
			forge.commit(filepath.Join(d, ".git", "tools", "own"), "mine")
		}, "could not be judged: tools/own/"},
		{"worktree that is the hooks directory", func(d string) {
			forge.clone(d)
			must(t, os.RemoveAll(filepath.Join(d, ".git/hooks")))
			forge.git(d, "worktree", "add", "-q", "--detach", ".git/hooks")
		}, "could not be judged: hooks/.git"},
		{"edits a killed merge set aside", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, "one"), []byte("edited"), 0600))
			sha := forge.git(d, "stash", "create")
			forge.git(d, "checkout", "-q", "--", "one")
			must(t, os.WriteFile(filepath.Join(d, ".git/MERGE_AUTOSTASH"), []byte(sha+"\n"), 0600))
		}, "cut short (MERGE_AUTOSTASH)"},
		{"automatic merge result", put(".git/AUTO_MERGE", zero+"\n"), "cut short (AUTO_MERGE)"},
		{"bisect", put(".git/BISECT_START", "main\n"), "cut short (BISECT_START)"},
		{"operation in a worktree", func(d string) {
			forge.clone(filepath.Join(d, "main"))
			forge.git(filepath.Join(d, "main"), "worktree", "add", "-q", "--detach", filepath.Join(d, "wt"))
			must(t, os.WriteFile(filepath.Join(d, "main/.git/worktrees/wt/MERGE_AUTOSTASH"), []byte(zero+"\n"), 0600))
		}, "cut short (worktrees/wt/MERGE_AUTOSTASH)"},
		{"edits set aside in a worktree of an outside checkout", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.git(src, "worktree", "add", "-q", "--detach", d)
			must(t, os.WriteFile(filepath.Join(src, ".git/worktrees", filepath.Base(d), "MERGE_AUTOSTASH"), []byte(zero+"\n"), 0600))
		}, "cut short (worktrees/copy/MERGE_AUTOSTASH)"},
		{"pack without its index", func(d string) {
			forge.clone(d)
			must(t, os.MkdirAll(filepath.Join(d, ".git/objects/pack"), 0700))
			must(t, os.WriteFile(filepath.Join(d, ".git/objects/pack/pack-"+zero+".pack"), []byte("x"), 0600))
		}, "objects that Git cannot read"},
		{"damaged object", func(d string) {
			forge.clone(d)
			must(t, os.MkdirAll(filepath.Join(d, ".git/objects/12"), 0700))
			must(t, os.WriteFile(filepath.Join(d, ".git/objects/12", strings.Repeat("3", 38)), []byte("x"), 0600))
		}, "git cat-file: a warning"},
		{"attribute Git complains about", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, ".gitattributes"), []byte("*.x a!b=1\n"), 0600))
			forge.git(d, "add", ".gitattributes")
			forge.git(d, "commit", "-q", "-m", "attributes")
			later := time.Now().Add(time.Hour) // or Git may trust its index and not look
			must(t, os.Chtimes(filepath.Join(d, "one"), later, later))
		}, "git status: a warning: a!b"},
		{"file a later Git might add", put(".git/FUTURE_HEAD", zero+"\n"), "could not be judged: FUTURE_HEAD"},
		{"lock of a killed Git", put(".git/index.lock", ""), "could not be judged: index.lock"},
		{"lock file deskgit leaves", put(".git/"+FetchedFile+".lock", ""), ""},
		{"notes put into .git", put(".git/notes.txt", "mine"), "could not be judged: notes.txt"},
		{"file among the objects", put(".git/objects/mine.txt", "mine"), "could not be judged: objects/mine.txt"},
		{"file among the refs", put(".git/refs/heads/todo", "call them back"), "could not be judged: refs/heads/todo"},
		{"link in .git", func(d string) {
			forge.clone(d)
			must(t, os.Remove(filepath.Join(d, ".git/description")))
			must(t, os.Symlink("/", filepath.Join(d, ".git/description")))
		}, "could not be judged: description"},
		{"commit left behind in a worktree of an outside checkout", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.git(src, "worktree", "add", "-q", "--detach", d)
			forge.commit(d, "mine")
			forge.git(d, "checkout", "-q", "origin/main")
			must(t, os.RemoveAll(filepath.Join(d, "mine")))
		}, "not known to have come from a server"},
		{"file in a bare repository", func(d string) {
			forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", d)
			must(t, os.WriteFile(filepath.Join(d, "notes.txt"), []byte("mine"), 0600))
		}, "the bare repository holds something that could not be judged: notes.txt"},
		{"submodule no longer in the index", put(".git/modules/sub/HEAD", "ref: refs/heads/main\n"), "it has submodules"},
		{"dropped stash", func(d string) {
			forge.clone(d)
			must(t, os.WriteFile(filepath.Join(d, "one"), []byte("edited"), 0600))
			forge.git(d, "stash", "-q")
			forge.git(d, "stash", "drop", "-q")
		}, "which nothing names any more"},
		{"commit of a removed worktree", func(d string) {
			forge.clone(d)
			wt := filepath.Join(t.TempDir(), "wt")
			forge.git(d, "worktree", "add", "-q", "--detach", wt)
			forge.commit(wt, "mine")
			forge.git(d, "worktree", "remove", wt)
		}, "which nothing names any more"},
		{"deleted annotated tag", func(d string) {
			forge.clone(d)
			forge.git(d, "tag", "-a", "-m", "my notes", "note")
			must(t, os.Remove(filepath.Join(d, ".git/refs/tags/note"))) // tag -d packs the rest anew
		}, "which nothing names any more"},
		{"file staged in a worktree deleted by hand", func(d string) {
			forge.clone(d)
			wt := filepath.Join(t.TempDir(), "wt")
			forge.git(d, "worktree", "add", "-q", "--detach", wt)
			must(t, os.WriteFile(filepath.Join(wt, "new"), []byte("new"), 0600))
			forge.git(wt, "add", "new")
			must(t, os.RemoveAll(wt))
		}, "left staged files"},
		{"clean worktree deleted by hand", func(d string) {
			forge.clone(d)
			wt := filepath.Join(t.TempDir(), "wt")
			forge.git(d, "worktree", "add", "-q", "--detach", wt)
			must(t, os.RemoveAll(wt))
		}, ""},
		{"repository of another system", func(d string) { plantFiles(t, d, ".hg/store/data") }, "not Git's (.hg)"},
		{"Sapling repository", func(d string) { plantFiles(t, d, "s/.sl/store/data") }, "not Git's (.sl)"},
		{"Got repository", func(d string) { plantFiles(t, d, ".got/path-prefix") }, "not Git's (.got)"},
		{"bare repository that lost its HEAD", func(d string) {
			forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", d)
			must(t, os.Remove(filepath.Join(d, "HEAD")))
		}, "could-not-check its Git data"},
		{"folders called objects and refs", func(d string) { plantFiles(t, d, "objects/door.obj", "refs/list") }, ""},
		{"another system's beside Git's", put(".jj/repo/store", "x"), "not Git's (.jj)"},
		{"work in a copy a local source still has", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.git(src, "reset", "-q", "--hard", "origin/main")
			forge.git("", "clone", "-q", src, d) // links every object of src
		}, ""},
		{"and one it has no longer", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.git(src, "reset", "-q", "--hard", "origin/main")
			forge.git("", "clone", "-q", src, d)
			must(t, os.RemoveAll(src))
		}, "not known to have come from a server"},
		{"and one it dropped since", func(d string) {
			src := filepath.Join(t.TempDir(), "src")
			forge.clone(src)
			forge.commit(src, "mine")
			forge.git(src, "reset", "-q", "--hard", "origin/main")
			forge.git("", "clone", "-q", src, d)
			must(t, os.Remove(filepath.Join(src, ".git/ORIG_HEAD")))
			forge.git(src, "reflog", "expire", "--expire=now", "HEAD", "main")
			forge.git(src, "prune", "--expire=now")
		}, "which nothing names any more"},
		{"worktree path in the configuration", func(d string) { forge.clone(d); forge.git(d, "config", "core.worktree", "..") }, "not one that can be judged"},
		{"rule to a local path", func(d string) {
			forge.clone(d)
			forge.git(d, "config", "url.file:///elsewhere/.insteadOf", "https://other.example/")
		}, "rewrites remote addresses to a local path"},
		{"push under a rule to another server", func(d string) {
			forge.clone(d)
			forge.commit(d, "mine")
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d)+"-rule")
			forge.git(d, "config", "url.https://other.example/.insteadOf", "https://third.example/")
		}, "not known to have come from a server"},
		{"push through a remote helper", func(d string) {
			forge.clone(d)
			forge.commit(d, "mine")
			forge.git(d, "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(d)+"-vcs")
			forge.git(d, "config", "remote.origin.vcs", "x")
		}, "not known to have come from a server"},
		{"option in FETCH_HEAD", func(d string) {
			forge.clone(d)
			forge.commit(d, "mine")
			must(t, os.WriteFile(filepath.Join(d, ".git/FETCH_HEAD"), []byte("--not\t\tx\n"), 0600))
		}, "its FETCH_HEAD does not read"},
		{"end of options in ORIG_HEAD", func(d string) {
			forge.clone(d)
			forge.commit(d, "mine")
			must(t, os.WriteFile(filepath.Join(d, ".git/ORIG_HEAD"), []byte("--\n"), 0600))
		}, "its ORIG_HEAD does not read"},
		{"option in a reflog", func(d string) {
			forge.clone(d)
			forge.commit(d, "mine")
			must(t, os.WriteFile(filepath.Join(d, ".git/logs/refs/heads/x"), []byte("--not --all t <t@example.com> 1 +0000\tx\n"), 0600))
		}, "its reflog could not be read"},
		{"option in a worktree's HEAD", func(d string) {
			forge.clone(filepath.Join(d, "main"))
			forge.git(filepath.Join(d, "main"), "worktree", "add", "-q", "--detach", filepath.Join(d, "wt"))
			must(t, os.RemoveAll(filepath.Join(d, "wt")))
			must(t, os.WriteFile(filepath.Join(d, "main/.git/worktrees/wt/HEAD"), []byte("--not\n"), 0600))
		}, "HEAD of one of its worktrees"},
		{"clone that crossed a second", func(d string) { forge.clone(d); cross(t, d, time.Second) }, ""},
		{"clone dated two seconds off", func(d string) { forge.clone(d); cross(t, d, 2*time.Second) }, "not known to have come from a server"},
		{"new branch, all times cut to seconds", func(d string) {
			forge.clone(d)
			forge.git(d, "update-ref", "refs/heads/keep", forge.git(d, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "mine"))
			must(t, os.RemoveAll(filepath.Join(d, ".git/logs/refs/heads/keep")))
			mark, err := os.Stat(filepath.Join(d, ".git/refs/remotes/origin/HEAD"))
			must(t, err)
			at := mark.ModTime().Truncate(time.Second)
			for _, name := range []string{".git/refs/heads/keep", ".git/refs/remotes/origin/HEAD", ".git/packed-refs"} {
				must(t, os.Chtimes(filepath.Join(d, name), at, at))
			}
		}, "not known to have come from a server"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := judged(t, c.make); c.want == "" && got != "" || !strings.Contains(got, c.want) {
				t.Fatalf("kept for %q, want %q", got, c.want)
			}
		})
	}
}

// cross dates what a clone wrote so that its reflog row is by later than the files.
func cross(t *testing.T, d string, by time.Duration) {
	t.Helper()
	log := filepath.Join(d, ".git/logs/refs/remotes/origin/HEAD")
	rows, err := readReflog(log)
	must(t, err)
	to := time.Unix(rows[0].at, 0).Add(time.Second/2 - by)
	for _, name := range []string{"packed-refs", "refs/heads/main", "refs/remotes/origin/HEAD"} {
		must(t, os.Chtimes(filepath.Join(d, ".git", name), to, to))
	}
	must(t, os.Remove(filepath.Join(d, ".git/logs/HEAD"))) // leaves only what the order proves
	must(t, os.Remove(filepath.Join(d, ".git/logs/refs/heads/main")))
}

// Hooks somebody wrote go with a clone, and are counted.
//
// regression: #5353
func TestScratchHooksCounted(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	d := filepath.Join(r.Work(), "copy")
	forge.clone(d)
	plantFiles(t, d, ".git/hooks/pre-push", ".git/hooks/x.sample")
	if row := rowOf(t, s, r, true); row.IgnoredFiles != 1 || exists(t, d) {
		t.Fatalf("row: %+v", row)
	}
}

// A worktree whose own entry this sweep did not judge keeps its repository.
//
// regression: #5353
func TestScratchWorktreeBeyondBatch(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	main, wt := filepath.Join(r.Work(), "main"), filepath.Join(r.Work(), "wt")
	forge.clone(main)
	forge.git(main, "worktree", "add", "-q", "--detach", wt)
	keep, _ := s.judgeGit(r.Record, []string{r.Record.ID + "/work/main"})
	if why := keep[r.Record.ID+"/work/main"]; !strings.Contains(why, "was not judged") {
		t.Fatalf("kept for %q", why)
	}
	if keep, _ = s.judgeGit(r.Record, []string{r.Record.ID + "/work/main", r.Record.ID + "/work/wt"}); len(keep) != 0 {
		t.Fatal(keep)
	}
	// An entry kept for a mount still needs its repository.
	foreignAt(s, "/work/wt/one")
	if row := rowOf(t, s, r, true); len(row.Kept) != 2 || !exists(t, main) {
		t.Fatalf("row: %+v", row)
	}
}

// pushedElsewhere makes a clone whose own commit reached only a local repository, although
// every record of the push names the server.
func pushedElsewhere(t *testing.T, forge *proofForge, env ...string) func(d string) {
	return func(d string) {
		forge.clone(d)
		forge.commit(d, "mine")
		cmd := exec.Command("git", "push", "-q", "origin", "HEAD:refs/heads/"+filepath.Base(filepath.Dir(filepath.Dir(d))))
		cmd.Dir, cmd.Env = d, append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
}

// A rule that sends the server's address elsewhere voids what rests on that address, in
// whichever way Git was given it, by cellctl's environment or by the desk's.
//
// regression: #5353
func TestScratchRedirected(t *testing.T) {
	forge := newProofForge(t)
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		must(t, os.MkdirAll(filepath.Dir(p), 0700))
		must(t, os.WriteFile(p, []byte(content), 0600))
		return p
	}
	rule := "[url \"" + forge.path + "/\"]\n\tinsteadOf = " + forgeURL + "\n"
	ruled, plain := write("ruled", rule), write("plain", "[user]\n\tname = t\n")
	write("home/.gitconfig", rule)
	conditional := write("conditional", "[includeIf \"gitdir:/nowhere/\"]\n\tpath = ruled\n")
	nested := write("nested", "[include]\n\tpath = conditional\n")
	remote := write("remote", "[remote \"origin\"]\n\tpushurl = "+forge.path+"/repo.git\n")
	empty := t.TempDir()
	base := []string{"HOME=" + empty, "XDG_CONFIG_HOME=" + empty, "GIT_CONFIG_NOSYSTEM=1"}
	for _, c := range []struct {
		name string
		env  []string
		kept bool
	}{
		{"none", nil, false},
		{"plain file", []string{"GIT_CONFIG_GLOBAL=" + plain}, false},
		{"missing file", []string{"GIT_CONFIG_GLOBAL=" + filepath.Join(dir, "none")}, false},
		{"home", []string{"HOME=" + filepath.Join(dir, "home")}, true},
		{"global", []string{"GIT_CONFIG_GLOBAL=" + ruled}, true},
		{"system", []string{"GIT_CONFIG_NOSYSTEM=0", "GIT_CONFIG_SYSTEM=" + ruled}, true},
		{"pairs", []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url." + forge.path + "/.insteadOf", "GIT_CONFIG_VALUE_0=" + forgeURL}, true},
		{"parameters", []string{"GIT_CONFIG_PARAMETERS='url." + forge.path + "/.insteadof'='" + forgeURL + "'"}, true},
		{"under a condition", []string{"GIT_CONFIG_GLOBAL=" + conditional}, true},
		{"under a condition in an included file", []string{"GIT_CONFIG_GLOBAL=" + nested}, true},
		{"address of the remote", []string{"GIT_CONFIG_GLOBAL=" + remote}, true},
		{"unreadable", []string{"GIT_CONFIG_GLOBAL=" + write("broken", "[url\n")}, true},
	} {
		for _, whose := range []string{"cellctl", "desk"} {
			t.Run(whose+" "+c.name, func(t *testing.T) {
				env := slices.Concat(base, c.env)
				mine, desks := env, base
				if whose == "desk" {
					mine, desks = base, env
				}
				for _, kv := range mine {
					k, v, _ := strings.Cut(kv, "=")
					t.Setenv(k, v)
				}
				s := scratchStore(t)
				quietSystem(s)
				r := expiredDesk(t, s)
				p, err := s.readProcesses(r.Record.ID)
				must(t, err)
				p.Git = gitSettingsOf(desks)
				writeProcesses(t, s, *p)
				// The push itself goes through the same rule in every case.
				got := judgedIn(t, s, r, func(d string) {
					push := slices.Concat(base, []string{"GIT_CONFIG_GLOBAL=" + ruled})
					pushedElsewhere(t, forge, push...)(d)
				})
				if (got != "") != c.kept {
					t.Fatalf("kept for %q, want kept=%v", got, c.kept)
				}
			})
		}
	}
	t.Run("desk of an earlier version", func(t *testing.T) {
		for _, kv := range base {
			k, v, _ := strings.Cut(kv, "=")
			t.Setenv(k, v)
		}
		s := scratchStore(t)
		quietSystem(s)
		r := expiredDesk(t, s)
		p, err := s.readProcesses(r.Record.ID)
		must(t, err)
		p.Git = nil
		writeProcesses(t, s, *p)
		if got := judgedIn(t, s, r, forge.clone); got == "" {
			t.Fatal("rows believed although the desk's configuration is unknown")
		}
	})
	t.Run("file gone since", func(t *testing.T) {
		gone := write("gone", "")
		g := gitSettingsOf(slices.Concat(base, []string{"GIT_CONFIG_GLOBAL=" + gone}))
		must(t, os.Remove(gone))
		s := scratchStore(t)
		quietSystem(s)
		r := expiredDesk(t, s)
		p, err := s.readProcesses(r.Record.ID)
		must(t, err)
		p.Git = g
		writeProcesses(t, s, *p)
		if !s.redirected(t.Context(), r.Record) {
			t.Fatal("a configuration file that is gone was taken for harmless")
		}
	})
	t.Run("rule written into the desk's file later", func(t *testing.T) {
		for _, kv := range base {
			k, v, _ := strings.Cut(kv, "=")
			t.Setenv(k, v)
		}
		later := write("later", "")
		s := scratchStore(t)
		quietSystem(s)
		r := expiredDesk(t, s)
		p, err := s.readProcesses(r.Record.ID)
		must(t, err)
		p.Git = gitSettingsOf(slices.Concat(base, []string{"GIT_CONFIG_GLOBAL=" + later}))
		writeProcesses(t, s, *p)
		if s.redirected(t.Context(), r.Record) {
			t.Fatal("an empty file redirects nothing")
		}
		write("later", rule)
		s.redirects = nil
		if !s.redirected(t.Context(), r.Record) {
			t.Fatal("a rule in the desk's own file was not seen")
		}
	})
	t.Run("no value is recorded", func(t *testing.T) {
		g := gitSettingsOf([]string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=secret", "HOME=" + empty})
		if *g != (gitSettings{Home: empty}) {
			t.Fatalf("%+v", g)
		}
	})
}

// The ending of a repository whose removal began proves nothing by itself.
//
// regression: #5353
func TestScratchRemovingJudged(t *testing.T) {
	forge := newProofForge(t)
	setup := func(t *testing.T) (*Store, *Run, string) {
		s := scratchStore(t)
		quietSystem(s)
		r := expiredDesk(t, s)
		return s, r, filepath.Join(r.Work(), "copy")
	}
	// cut stops the removal of d's repository when half of it is gone.
	cut := func(t *testing.T, s *Store, d string, half func(d string)) {
		t.Helper()
		original := s.remove
		s.remove = func(target string, seen pins) error {
			if strings.Contains(target, "copy") {
				half(d + removingSuffix)
				return os.ErrDeadlineExceeded
			}
			return original(target, seen)
		}
		if _, err := s.Sweep(DefaultPolicy(), true); err == nil {
			t.Fatal("not cut short")
		}
		s.remove = original
	}
	t.Run("name alone", func(t *testing.T) {
		s, r, d := setup(t)
		forge.clone(d + removingSuffix)
		forge.commit(d+removingSuffix, "mine")
		if row := rowOf(t, s, r, true); len(row.Kept) != 1 || !exists(t, d+removingSuffix) {
			t.Fatalf("row: %+v", row)
		}
	})
	t.Run("name alone, proved", func(t *testing.T) {
		s, r, d := setup(t)
		forge.clone(d + removingSuffix)
		if row := rowOf(t, s, r, true); len(row.Kept) != 0 || exists(t, d+removingSuffix) {
			t.Fatalf("row: %+v", row)
		}
	})
	t.Run("commit made after the cut", func(t *testing.T) {
		s, r, d := setup(t)
		forge.clone(d)
		cut(t, s, d, func(string) {})
		forge.commit(d+removingSuffix, "mine")
		if row := rowOf(t, s, r, true); len(row.Kept) != 1 || !exists(t, d+removingSuffix) {
			t.Fatalf("row: %+v", row)
		}
	})
	t.Run("another repository under the recorded name", func(t *testing.T) {
		s, r, d := setup(t)
		forge.clone(d)
		other := filepath.Join(t.TempDir(), "other")
		forge.clone(other)
		forge.commit(other, "mine")
		cut(t, s, d, func(at string) {
			must(t, os.Rename(at, at+".gone"))
			must(t, os.Rename(other, at))
		})
		if row := rowOf(t, s, r, true); len(row.Kept) != 1 || !exists(t, d+removingSuffix) {
			t.Fatalf("row: %+v", row)
		}
	})
	t.Run("folder of old files moved in after the cut", func(t *testing.T) {
		s, r, d := setup(t)
		forge.clone(d)
		old := filepath.Join(t.TempDir(), "old")
		plantFiles(t, old, "precious")
		time.Sleep(20 * time.Millisecond)
		cut(t, s, d, func(at string) { must(t, os.RemoveAll(filepath.Join(at, ".git/refs"))) })
		must(t, os.Rename(old, filepath.Join(d+removingSuffix, "old")))
		if row := rowOf(t, s, r, true); len(row.Kept) != 1 || !exists(t, filepath.Join(d+removingSuffix, "old/precious")) {
			t.Fatalf("row: %+v", row)
		}
	})
	t.Run("file moved in after the cut", func(t *testing.T) {
		s, r, d := setup(t)
		forge.clone(d)
		old := filepath.Join(t.TempDir(), "old")
		must(t, os.WriteFile(old, []byte("old"), 0600))
		must(t, os.Chtimes(old, time.Unix(1, 0), time.Unix(1, 0)))
		cut(t, s, d, func(at string) { must(t, os.RemoveAll(filepath.Join(at, ".git/refs"))) })
		time.Sleep(20 * time.Millisecond) // file times are as coarse as the system's tick
		must(t, os.Rename(old, filepath.Join(d+removingSuffix, "old")))
		if row := rowOf(t, s, r, true); len(row.Kept) != 1 || !exists(t, d+removingSuffix) {
			t.Fatalf("row: %+v", row)
		}
	})
}

// The reads of a repository carry every setting that keeps Git from starting a program or
// reaching the network, and its file monitor does not run.
//
// regression: #5353
func TestProofGitClosed(t *testing.T) {
	forge := newProofForge(t)
	d := filepath.Join(t.TempDir(), "copy")
	forge.clone(d)
	ran := filepath.Join(t.TempDir(), "ran")
	monitor := filepath.Join(t.TempDir(), "monitor")
	must(t, os.WriteFile(monitor, []byte("#!/bin/sh\ntouch '"+ran+"'\n"), 0700))
	forge.git(d, "config", "core.fsmonitor", monitor)
	forge.git(d, "status") // control: this does start it
	if !exists(t, ran) {
		t.Fatal("the monitor never runs here")
	}
	must(t, os.Remove(ran))
	if got := judged(t, func(at string) { must(t, os.Rename(d, at)) }); got != "" || exists(t, ran) {
		t.Fatalf("kept for %q, monitor ran=%v", got, exists(t, ran))
	}

	env := seenByGit(t, func() { _, _ = proofGit(t.Context(), t.TempDir(), nil, "status") })
	for _, want := range []string{"env GIT_NO_LAZY_FETCH=1", "env GIT_ALLOW_PROTOCOL=", "env GIT_CONFIG_NOSYSTEM=1", "env GIT_CONFIG_GLOBAL=" + os.DevNull, "env GIT_TERMINAL_PROMPT=0", "arg protocol.allow=never"} {
		if !slices.Contains(env, want) {
			t.Errorf("%q is missing in %q", want, env)
		}
	}
}

// seenByGit puts a stand-in first on the path and returns the arguments and environment
// the last command gave it.
func seenByGit(t *testing.T, run func()) []string {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	must(t, os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n{ for a in \"$@\"; do echo \"arg $a\"; done; env | sed 's/^/env /'; } >'"+out+"'\n"), 0700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	run()
	b, err := os.ReadFile(out)
	must(t, err)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// A password in a server's address is not handed to Git.
//
// regression: #5353
func TestListServerPassword(t *testing.T) {
	for _, address := range []string{"https://user:secret@forge.example/r", "ssh" + "://user:secret@forge.example/r"} {
		seen := strings.Join(seenByGit(t, func() { _, _ = listServer(t.Context(), address) }), "\n")
		if strings.Contains(seen, "secret") || !strings.Contains(seen, "forge.example/r") {
			t.Fatalf("%s: %s", address, seen)
		}
	}
}

// warningGit puts a stand-in first on PATH. It answers the two questions about a server
// offline, hands everything else to the real Git, and writes on standard error, with exit 0,
// for a call that holds the words warnAt. It returns whether the server was asked for its refs.
func warningGit(t *testing.T, warnAt, refs string) (asked func() bool) {
	t.Helper()
	real, err := exec.LookPath("git")
	must(t, err)
	dir := t.TempDir()
	list, mark := filepath.Join(dir, "refs"), filepath.Join(dir, "asked")
	must(t, os.WriteFile(list, []byte(refs), 0600))
	must(t, os.WriteFile(filepath.Join(dir, "git"), []byte(`#!/bin/sh
case " $* " in *" `+warnAt+` "*) printf 'warning: PRIVATE words \302\2332K\342\200\256\n' >&2 ;; esac
case " $* " in
*" ls-remote --get-url "*) for last; do :; done; echo "$last" ;;
*" ls-remote --quiet "*) : >'`+mark+`'; cat '`+list+`' ;;
*) exec '`+real+`' "$@" ;;
esac
`), 0700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() bool { return exists(t, mark) }
}

// A question to a server counts only if Git had nothing to say beside its answer, and only
// if the person was told first. A warning at the lookup, or an announcement that fails, stops
// before any contact.
//
// regression: #5353
func TestScratchAskDoubt(t *testing.T) {
	const never = "no such words"
	for _, c := range []struct {
		name, warnAt string
		tellErr      error
		asks         bool
		kept         string // "" when the clone goes
	}{
		{"nothing to say", never, nil, true, ""},
		{"warning at the lookup", "ls-remote --get-url", nil, false, "could not be told"},
		{"warning at the listing", "ls-remote --quiet", nil, true, "warning"},
		{"announcement fails", never, errors.New("broken pipe"), false, "with standard error visible"},
	} {
		t.Run(c.name, func(t *testing.T) {
			forge := newProofForge(t)
			s := scratchStore(t)
			quietSystem(s)
			r := expiredDesk(t, s)
			d := filepath.Join(r.Work(), "copy")
			forge.git("", "clone", "-q", "--bare", forgeURL+"repo.git", d) // no record clears it
			asked := warningGit(t, c.warnAt, forge.git("", "ls-remote", filepath.Join(forge.path, "repo.git"))+"\n")
			told := 0
			s.AskServers(func(string) error { told++; return c.tellErr })
			row := rowOf(t, s, r, true)
			if asked() != c.asks || (told > 0) != (c.asks || c.tellErr != nil) {
				t.Errorf("asked=%v, told %d times", asked(), told)
			}
			if exists(t, d) != (c.kept != "") || !strings.Contains(strings.Join(row.Kept, "; "), c.kept) {
				t.Errorf("there=%v, kept %q", exists(t, d), row.Kept)
			}
			if said := fmt.Sprint(row.Kept, s.servers.asked); strings.Contains(said, "PRIVATE") {
				t.Errorf("Git's own words are in the report: %s", said)
			}
		})
	}
}

// A local read that Git ends with a warning can have left something out, as `git status` does
// with a directory it cannot open, so it clears nothing.
//
// regression: #5353
func TestScratchLocalDoubt(t *testing.T) {
	forge := newProofForge(t)
	for warnAt, want := range map[string]string{
		"no such words":                 "",
		"status --porcelain=v1":         `git status: a warning: warning: PRIVATE words \u009b2K\u202e`,
		"for-each-ref":                  "git for-each-ref: a warning",
		"rev-list --ignore-missing":     "git rev-list: a warning",
		"config --null --show-origin":   "could not be read without a message",
		"cat-file --batch-all-objects ": "git cat-file: a warning",
	} {
		t.Run(warnAt, func(t *testing.T) {
			warningGit(t, strings.TrimSpace(warnAt), "")
			if kept := judged(t, forge.clone); (kept == "") != (want == "") || !strings.Contains(kept, want) {
				t.Errorf("kept %q, want %q", kept, want)
			}
		})
	}
}

// A damaged object is noticed by its row too, should a Git list it without a warning.
//
// regression: #5353
func TestScratchDamagedRow(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\necho '"+strings.Repeat("1", 40)+" missing'\n"), 0700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, _, err := storedWork(t.Context(), dir); err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Fatal(err)
	}
}

// The branch of HEAD counts as unborn only if Git says that it is not there, not if a read
// of it ends with a warning.
//
// regression: #5353
func TestScratchUnbornDoubt(t *testing.T) {
	forge := newProofForge(t)
	d := filepath.Join(t.TempDir(), "copy")
	forge.git("", "init", "-q", "-b", "main", d)
	tips := func() error {
		_, _, err := repoTips(t.Context(), d, filepath.Join(d, ".git"), filepath.Join(d, ".git"), nil, false, nil)
		return err
	}
	if err := tips(); err != nil {
		t.Fatalf("a repository without a commit: %v", err)
	}
	must(t, os.WriteFile(filepath.Join(d, "notes"), []byte("mine"), 0600))
	blob := forge.git(d, "hash-object", "-w", "notes") // a branch that names no commit
	must(t, os.WriteFile(filepath.Join(d, ".git/refs/heads/main"), []byte(blob+"\n"), 0600))
	warningGit(t, "show-ref --verify", "")
	if err := tips(); err == nil || !strings.Contains(err.Error(), "rev-parse") {
		t.Fatalf("a branch that is there and cannot be read: %v", err)
	}
}
