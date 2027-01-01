//go:build darwin || linux

package cellscratch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
		lend(t, filepath.Join(at, ".git/objects"), "/container/scratch/store")
	}, []string{"store"}},
	{"pointer that cannot be read", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		must(t, os.MkdirAll(filepath.Join(at, ".git/objects/info/alternates"), 0700))
		must(t, os.Remove(filepath.Join(at, ".git/objects/info/alternates")))
		lend(t, filepath.Join(at, ".git/objects"), "\"unfinished")
	}, []string{"store"}},
	{"link without an end", func(t *testing.T, forge *proofForge, at, d string) {
		forge.clone(filepath.Join(d, "store"))
		must(t, os.MkdirAll(filepath.Join(at, ".git"), 0700))
		must(t, os.Symlink("objects", filepath.Join(at, ".git/objects")))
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
			if exists(t, filepath.Join(r.Work(), "build")) || slices.Contains(row.Removes, "store") || row.LooseFiles != 1 {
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

// A place that cannot be read may hold a repository. It keeps what could hold Git data, names
// itself, and keeps nothing else.
//
// regression: #5353
func TestScratchUseUnread(t *testing.T) {
	forge := newProofForge(t)
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	forge.clone(filepath.Join(r.Work(), "copy"))
	scan := s.lookForUses()
	scan.places = append(scan.places, usePlace{filepath.Join(resolved(s.Path), "task-x/work/closed"), errors.New("no")})
	keep := scan.used([]string{r.Record.ID + "/work/copy", r.Record.ID + "/work/build"})
	if len(keep) != 1 || !strings.Contains(keep[r.Record.ID+"/work/copy"], "task-x/work/closed") {
		t.Fatal(keep)
	}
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
