//go:build darwin || linux

package cellscratch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

// useLayouts put a repository "user" into the directory at, which needs "store", and
// whatever else need names, in the directory d.
var useLayouts = []struct {
	name string
	make func(t *testing.T, forge *proofForge, at, d string)
	need []string
}{
	{"alternates to a plain store", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		lend(t, filepath.Join(at, ".git/objects"), filepath.Join(d, "store"))
	}, []string{"store"}},
	{"relative alternates", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		rel, err := filepath.Rel(filepath.Join(at, ".git/objects"), filepath.Join(d, "store"))
		must(t, err)
		lend(t, filepath.Join(at, ".git/objects"), rel)
	}, []string{"store"}},
	{"quoted alternates after a comment", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		must(t, os.Rename(filepath.Join(d, "store"), filepath.Join(d, "a\"b")))
		lend(t, filepath.Join(at, ".git/objects"), "# mine\n\""+d+"/a\\\"b\"")
	}, []string{"a\"b"}},
	{"alternates of alternates", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		plantFiles(t, d, "between/pack/none")
		lend(t, filepath.Join(at, ".git/objects"), filepath.Join(d, "between"))
		lend(t, filepath.Join(d, "between"), "../store")
	}, []string{"between", "store"}},
	{"relative alternates below a linked info", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		must(t, os.MkdirAll(filepath.Join(at, ".git/objects"), 0700))
		must(t, os.MkdirAll(filepath.Join(d, "lists/deep/er"), 0700))
		must(t, os.Symlink(filepath.Join(d, "lists/deep/er"), filepath.Join(at, ".git/objects/info")))
		rel, err := filepath.Rel(filepath.Join(at, ".git/objects"), filepath.Join(d, "store"))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(d, "lists/deep/er/alternates"), []byte(rel+"\n"), 0600))
		forge.git(at, "cat-file", "-e", "HEAD") // control: so Git reads it
	}, []string{"store", "lists"}},
	{"alternates file that is a link", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		plantFiles(t, d, "lists/one")
		rel, err := filepath.Rel(filepath.Join(at, ".git/objects"), filepath.Join(d, "store"))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(d, "lists/one"), []byte(rel+"\n"), 0600))
		must(t, os.MkdirAll(filepath.Join(at, ".git/objects/info"), 0700))
		must(t, os.Symlink(filepath.Join(d, "lists/one"), filepath.Join(at, ".git/objects/info/alternates")))
	}, []string{"store", "lists"}},
	{"objects that are a link", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		must(t, os.Symlink(filepath.Join(d, "store"), filepath.Join(at, ".git/objects")))
	}, []string{"store"}},
	{"a link through other links", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		must(t, os.MkdirAll(filepath.Join(d, "hop"), 0700))
		must(t, os.Symlink("../store", filepath.Join(d, "hop/two")))
		must(t, os.Symlink(filepath.Join(d, "hop/two"), filepath.Join(at, ".git/objects")))
	}, []string{"hop", "store"}},
	{"a pack that is a link", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		must(t, os.MkdirAll(filepath.Join(at, ".git/objects/pack"), 0700))
		must(t, os.Symlink(filepath.Join(d, "store"), filepath.Join(at, ".git/objects/pack/pack-1.pack")))
	}, []string{"store"}},
	{"links into a neighbour's .git", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		must(t, os.MkdirAll(filepath.Join(at, ".git"), 0700))
		for _, name := range []string{"config", "refs", "objects", "info", "packed-refs"} {
			must(t, os.Symlink(filepath.Join(d, "store/.git", name), filepath.Join(at, ".git", name)))
		}
		must(t, os.WriteFile(filepath.Join(at, ".git/HEAD"), []byte("ref: refs/heads/main\n"), 0600))
		must(t, os.WriteFile(filepath.Join(at, "one"), []byte("edited"), 0600))
		forge.git(at, "add", "one")
	}, []string{"store"}},
	{".git that is a link", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(at)
		must(t, os.Rename(filepath.Join(at, ".git"), filepath.Join(d, "store")))
		must(t, os.Symlink(filepath.Join(d, "store"), filepath.Join(at, ".git")))
	}, []string{"store"}},
	{"broken worktree of a clean clone", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		forge.git(filepath.Join(d, "store"), "worktree", "add", "-q", "--detach", at)
		must(t, os.WriteFile(filepath.Join(at, "new"), []byte("new"), 0600))
		rel, err := filepath.Rel(at, filepath.Join(d, "store/.git/worktrees", filepath.Base(at)))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(at, ".git"), []byte("gitdir: "+rel+"\n"), 0600))
	}, []string{"store"}},
	{"borrower of a borrower of a clean clone", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		forge.git("", "clone", "-q", "--shared", filepath.Join(d, "store"), filepath.Join(d, "between"))
		forge.git("", "clone", "-q", "--shared", filepath.Join(d, "between"), at)
		forge.commit(at, "mine")
	}, []string{"between", "store"}},
	{"lender that needs something itself", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		forge.git("", "clone", "-q", "--shared", filepath.Join(d, "store"), filepath.Join(d, "between"))
		forge.clone(at)
		must(t, os.RemoveAll(filepath.Join(at, ".git/hooks")))
		must(t, os.Symlink(filepath.Join(d, "between/.git/hooks"), filepath.Join(at, ".git/hooks")))
	}, []string{"between", "store"}},
	{"files of the repository elsewhere", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(at)
		forge.git(at, "config", "core.worktree", filepath.Join(d, "store"))
		plantFiles(t, d, "store/one")
	}, []string{"store"}},
	{"Jujutsu over a Git store", func(t *testing.T, _ *proofForge, at, d string) {
		plantFiles(t, d, "store/pack/x")
		plantFiles(t, at, ".jj/repo/store/git_target")
		must(t, os.WriteFile(filepath.Join(at, ".jj/repo/store/git_target"), []byte(filepath.Join(d, "store")), 0600))
	}, []string{"store"}},
	{"Got work tree", func(t *testing.T, _ *proofForge, at, d string) {
		plantFiles(t, d, "store/pack/x")
		plantFiles(t, at, ".got/repository")
		must(t, os.WriteFile(filepath.Join(at, ".got/repository"), []byte(filepath.Join(d, "store")+"\n"), 0600))
	}, []string{"store"}},
	{"a path of another system", func(t *testing.T, forge *proofForge, at, d string) {
		moveObjects(t, forge, at, d)
		lend(t, filepath.Join(at, ".git/objects"), "/container/scratch/x/work/store")
	}, []string{"store"}},
	{"pointer that cannot be read", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		must(t, os.MkdirAll(filepath.Join(at, ".git/objects/info"), 0700))
		must(t, syscall.Mkfifo(filepath.Join(at, ".git/objects/info/alternates"), 0600))
	}, []string{"store"}},
}

// moveObjects makes a clone at at with a commit of its own, and its objects d/store.
func moveObjects(t *testing.T, forge *proofForge, at, d string) {
	t.Helper()
	forge.clone(at)
	forge.commit(at, "mine")
	must(t, os.MkdirAll(d, 0700))
	must(t, os.Rename(filepath.Join(at, ".git/objects"), filepath.Join(d, "store")))
}

// lend makes the object store at objects borrow from line.
func lend(t *testing.T, objects, line string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Join(objects, "info"), 0700))
	must(t, os.WriteFile(filepath.Join(objects, "info/alternates"), []byte(line+"\n"), 0600))
}

// Whatever a repository that stays needs stays with it and is named, in the dry run as in the
// real one, and ordinary files beside it still go.
//
// regression: #5353
func TestScratchUsedEntries(t *testing.T) {
	forge := newProofForge(t)
	for _, c := range useLayouts {
		t.Run(c.name, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			r := expiredDesk(t, s)
			c.make(t, forge, filepath.Join(r.Work(), "user"), r.Work())
			dry, row := rowOf(t, s, r, false), rowOf(t, s, r, true)
			if !slices.Equal(dry.Kept, row.Kept) || dry.LooseFiles != row.LooseFiles {
				t.Fatalf("dry run disagrees: %+v %+v", dry, row)
			}
			for _, name := range append([]string{"user"}, c.need...) {
				if !exists(t, filepath.Join(r.Work(), name)) || !slices.ContainsFunc(row.Kept, func(k string) bool { return strings.HasPrefix(k, name+": ") }) {
					t.Fatalf("%s: there=%v, kept %q", name, exists(t, filepath.Join(r.Work(), name)), row.Kept)
				}
			}
			unreadable := strings.Contains(c.name, "cannot be read")
			if exists(t, filepath.Join(r.Work(), "build")) != unreadable || slices.Contains(row.Removes, "store") {
				t.Fatalf("row: %+v", row)
			}
		})
	}
}

// The repository that stays can lie in another task, whatever state that is in, or in
// another cell, and the entry it needs in any kind of task.
//
// regression: #5353
func TestScratchUsedByOthers(t *testing.T) {
	forge := newProofForge(t)
	for kind, start := range mountKinds {
		for _, where := range []string{"running desk", "other cell", "task of the same plan"} {
			t.Run(kind+", "+where, func(t *testing.T) {
				s := scratchStore(t)
				quietSystem(s)
				var at string
				switch where {
				case "other cell":
					other := scratchStore(t)
					at = filepath.Join(scratchRun(t, other).Work(), "user")
					s.NeighbourRoots(other.Path)
				case "running desk":
					live := scratchRun(t, s)
					at = filepath.Join(live.Work(), "user")
				default:
					at = filepath.Join(finishedOld(t, s, 1).Work(), "user")
				}
				r := start(t, s)
				moveObjects(t, forge, at, r.Work())
				store := filepath.Join(r.Work(), "go-build7") // a name every kind may take
				must(t, os.Rename(filepath.Join(r.Work(), "store"), store))
				lend(t, filepath.Join(at, ".git/objects"), store)
				for _, apply := range []bool{false, true} {
					if row := rowOf(t, s, r, apply); !exists(t, store) || len(row.Kept) != 1 || !strings.Contains(row.Kept[0], "a repository that stays uses") {
						t.Fatalf("apply=%v: %+v", apply, row)
					}
				}
				must(t, os.RemoveAll(at))
				if rowOf(t, s, r, true); exists(t, store) {
					t.Fatal("still kept with nobody to use it")
				}
			})
		}
	}
}

// A repository that comes to need an entry between the plan and the removal keeps it too.
//
// regression: #5353
func TestScratchUsedLate(t *testing.T) {
	forge := newProofForge(t)
	for _, where := range []string{"same task", "other task"} {
		t.Run(where, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			live := scratchRun(t, s)
			r := expiredDesk(t, s)
			store := filepath.Join(r.Work(), "store")
			forge.clone(store)
			at := filepath.Join(live.Work(), "user")
			if where == "same task" {
				at = filepath.Join(r.Work(), "user")
			}
			looks := 0
			s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) {
				if looks++; looks == 2 {
					forge.git("", "clone", "-q", "--shared", store, at)
				}
				return cellstop.ScratchUse{}, nil
			}
			if row := rowOf(t, s, r, true); looks < 2 || row.Action != "keep" || len(row.Kept) != 1 || !exists(t, store) {
				t.Fatalf("after %d looks: %+v", looks, row)
			}
		})
	}
}

// What cannot be read in one task, a closed folder or a pointer, is named in the report
// and holds up no other task.
//
// regression: #5353
func TestScratchUseUnread(t *testing.T) {
	forge := newProofForge(t)
	for _, what := range []string{"closed folder", "pipe for a list"} {
		t.Run(what, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			live := scratchRun(t, s)
			at := filepath.Join(live.Work(), "x")
			named := "x"
			switch what {
			case "closed folder":
				modesBind(t)
				must(t, os.Mkdir(at, 0))
				t.Cleanup(func() { _ = os.Chmod(at, 0700) })
			default:
				must(t, os.MkdirAll(filepath.Join(at, ".git/objects/info"), 0700))
				must(t, syscall.Mkfifo(filepath.Join(at, ".git/objects/info/alternates"), 0600))
				named = "x/.git"
			}
			dead, failed := expiredDesk(t, s), finishedOld(t, s, 1)
			for _, r := range []*Run{dead, failed} {
				forge.clone(filepath.Join(r.Work(), "clone"))
			}
			rep, _ := s.Sweep(DefaultPolicy(), true) // a closed folder makes it partial
			for _, r := range []*Run{dead, failed} {
				if exists(t, filepath.Join(r.Work(), "clone")) {
					t.Fatalf("held up by another task: %+v", rowsByID(rep)[r.Record.ID])
				}
			}
			if want := live.Record.ID + "/work/" + named; !slices.ContainsFunc(rep.Unread, func(p string) bool { return strings.HasPrefix(p, want) }) {
				t.Fatalf("unread %q, want %s", rep.Unread, want)
			}
		})
	}
}

// A worktree hidden in another task's closed folder has its commits in its repository, which
// lists it. That one stays, in whatever task, until somebody can look; then the commit keeps
// it only with a dead desk.
//
// regression: #5353
func TestScratchHiddenWorktree(t *testing.T) {
	modesBind(t)
	forge := newProofForge(t)
	for _, kind := range []string{"dead desk", "finished task", "acknowledged task"} {
		t.Run(kind, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			live := scratchRun(t, s)
			r := mountKinds[kind](t, s)
			lender, closed := filepath.Join(r.Work(), "clone"), filepath.Join(live.Work(), "closed")
			forge.clone(lender)
			must(t, os.Mkdir(closed, 0700))
			forge.git(lender, "worktree", "add", "-q", "--detach", filepath.Join(closed, "wt"))
			forge.commit(filepath.Join(closed, "wt"), "mine")
			must(t, os.Chmod(closed, 0))
			t.Cleanup(func() { _ = os.Chmod(closed, 0700) })
			for _, apply := range []bool{false, true} {
				rep, _ := s.Sweep(DefaultPolicy(), apply)
				if row := rowsByID(rep)[r.Record.ID]; !exists(t, lender) || len(row.Kept) != 1 || len(rep.Unread) != 1 {
					t.Fatalf("apply=%v there=%v, unread %q: %+v", apply, exists(t, lender), rep.Unread, row)
				}
			}
			must(t, os.Chmod(closed, 0700))
			must(t, os.RemoveAll(closed))
			if rowOf(t, s, r, true); exists(t, lender) != (kind == "dead desk") {
				t.Fatal("with the worktree gone: there is", exists(t, lender))
			}
		})
	}
}

// A path that leads nowhere keeps an entry only when it names that entry: by its task, or as
// work/<name>. Under a scratch root of this machine it names something that has gone.
//
// regression: #5353
func TestScratchDanglingPath(t *testing.T) {
	for target, kept := range map[string]bool{
		"ROOT/task-0000000000000000/work/clone/.git/worktrees/a": false,
		"ROOT/ID/work/gone/.git":                                 false,
		"/workspace/bld/.git/worktrees/a":                        false,
		"/elsewhere/work/other":                                  false,
		"/elsewhere/work/bld/.git":                               true,
		"/elsewhere/ID/anything":                                 true,
	} {
		for kind, start := range mountKinds {
			if kind == "build output" {
				continue // takes none of these names
			}
			t.Run(kind+" "+strings.ReplaceAll(target, "/", "|"), func(t *testing.T) {
				s := scratchStore(t)
				quietSystem(s)
				r := start(t, s)
				plantFiles(t, r.Work(), "bld/big", "clone/f")
				at := strings.NewReplacer("ROOT", s.Path, "ID", r.Record.ID).Replace(target)
				live := scratchRun(t, s)
				plantFiles(t, live.Work(), "wt/one")
				must(t, os.WriteFile(filepath.Join(live.Work(), "wt/.git"), []byte("gitdir: "+at+"\n"), 0600))
				row := rowOf(t, s, r, true)
				// A handed-off task is one removal, which a name of one entry does not mean.
				want := kept && (kind != "acknowledged task" || strings.Contains(target, "ID"))
				if exists(t, filepath.Join(r.Work(), "bld")) != want {
					t.Fatalf("kept=%v, want %v: %+v", !want, want, row)
				}
			})
		}
	}
}

// Nothing outside the scratch roots is read, whatever a link or setting there leads to.
//
// regression: #5353
func TestScratchUseStaysInside(t *testing.T) {
	s := scratchStore(t)
	r := scratchRun(t, s)
	out := t.TempDir()
	plantFiles(t, out, "deep/objects/info/alternates", "deep/HEAD", "file")
	at, store := filepath.Join(r.Work(), "x"), filepath.Join(resolved(r.Work()), "store")
	plantFiles(t, at, ".git/config", ".git/hooks/a")
	must(t, os.WriteFile(filepath.Join(out, "file"), []byte(store), 0600))
	must(t, os.WriteFile(filepath.Join(at, ".git/config"), []byte("[core]\n\tworktree = /\n"), 0600))
	for name, to := range map[string]string{".git/hooks/b": out, ".git/c": "/", ".git/commondir": filepath.Join(out, "file")} {
		must(t, os.Symlink(to, filepath.Join(at, name)))
	}
	u := s.lookForUses()
	leads := u.follow(filepath.Join(at, ".git"))
	for _, to := range []string{resolved(out), "/"} {
		if !slices.Contains(leads, lead{path: to}) {
			t.Errorf("%s not noted in %v", to, leads)
		}
	}
	if slices.ContainsFunc(leads, func(l lead) bool { return l.path == store }) {
		t.Error("read", out+"/file")
	}
	for path := range u.leads {
		if !inside(resolved(s.Path), path) {
			t.Error("read", path)
		}
	}
	if len(u.unread) != 0 {
		t.Error(u.unread)
	}
}

// Before each removal the task itself is searched again, and everything only when the last
// search is old for what it cost. No directory is too long for it.
//
// regression: #5353
func TestScratchUseSearches(t *testing.T) {
	s := scratchStore(t)
	mine, other := scratchRun(t, s), scratchRun(t, s)
	for i := range 2500 {
		must(t, os.WriteFile(filepath.Join(other.Work(), fmt.Sprint("n", i)), nil, 0600))
	}
	for i := range 20 {
		lend(t, filepath.Join(other.Work(), fmt.Sprint("r", i), ".git/objects"), filepath.Join(mine.Work(), "store"))
	}
	plantFiles(t, mine.Work(), "store/pack/x")
	unit := []string{mine.Record.ID + "/work/store"}
	u := s.lookForUses()
	if len(u.places) != 20 || len(u.used(mine.Record.ID, unit)) != 1 {
		t.Fatal(len(u.places), "repositories found, want 20")
	}
	must(t, os.RemoveAll(other.Work()))
	u.cost = time.Hour // so it is young
	if again := u.beforeRemoval(mine.Record.ID); again != u || len(again.places) != 20 {
		t.Fatal("searched every task again")
	}
	lend(t, filepath.Join(mine.Work(), "late/.git/objects"), "../../../store")
	if u.beforeRemoval(mine.Record.ID); len(u.places) != 21 {
		t.Fatal("missed a new repository in the task itself")
	}
	u.cost = 0
	if again := u.beforeRemoval(mine.Record.ID); again == u || len(again.places) != 1 {
		t.Fatal("believed an old search")
	}
}

// What a lender needs stays too, in whatever order the repositories were found.
//
// regression: #5353
func TestScratchUsedInAnyOrder(t *testing.T) {
	s := scratchStore(t)
	r := scratchRun(t, s)
	at := func(name string) string { return filepath.Join(resolved(r.Work()), name) }
	plantFiles(t, r.Work(), "a/.git/hooks/x", "b/.git/hooks/x", "c/.git/hooks/x")
	must(t, os.Symlink(at("b/.git/hooks/x"), at("a/.git/link")))
	must(t, os.Symlink(at("c/.git/hooks/x"), at("b/.git/link")))
	work := r.Record.ID + "/work/"
	for _, order := range [][]string{{"a", "b", "c"}, {"c", "b", "a"}} {
		u := s.lookForUses()
		u.places = nil
		for _, name := range order {
			u.places = append(u.places, at(name+"/.git"))
		}
		if keep := u.used(r.Record.ID, []string{work + "b", work + "c"}); len(keep) != 2 {
			t.Fatalf("%v: %v", order, keep)
		}
	}
}

// Two dead tasks whose repositories use each other both stay (documented).
//
// regression: #5353
func TestScratchUsedMutually(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	a := deadDesk(t, s)
	b := expiredDeskBeside(t, s, a)
	x, y := filepath.Join(a.Work(), "x"), filepath.Join(b.Work(), "y")
	forge.clone(x)
	forge.clone(y)
	lend(t, filepath.Join(x, ".git/objects"), filepath.Join(y, ".git/objects"))
	lend(t, filepath.Join(y, ".git/objects"), filepath.Join(x, ".git/objects"))
	rows := rowsByID(sweep(t, s, DefaultPolicy(), true))
	if !exists(t, x) || !exists(t, y) || len(rows[a.Record.ID].Kept) != 1 || len(rows[b.Record.ID].Kept) != 1 {
		t.Fatalf("rows: %+v", rows)
	}
}

// expiredDeskBeside recognises another dead desk together with a, and ends both graces.
func expiredDeskBeside(t *testing.T, s *Store, a *Run) *Run {
	t.Helper()
	b := deadDesk(t, s)
	if ids, err := s.RecogniseEnded(); err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	passGrace(t, s, a, HandoffGrace+time.Hour)
	passGrace(t, s, b, HandoffGrace+time.Hour)
	return b
}

// A work dir that is itself a repository goes or stays as one.
//
// regression: #5353
func TestScratchUsedRoot(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	live := scratchRun(t, s)
	r := expiredDesk(t, s)
	must(t, os.RemoveAll(r.Work()))
	forge.clone(r.Work())
	at := filepath.Join(live.Work(), "user")
	forge.git("", "clone", "-q", "--shared", r.Work(), at)
	if row := rowOf(t, s, r, true); row.Action != "keep" || len(row.Kept) != 1 || workWidth(t, r) != 2 {
		t.Fatalf("row: %+v", row)
	}
	must(t, os.RemoveAll(at))
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || workWidth(t, r) != 0 {
		t.Fatalf("row: %+v", row)
	}
}
