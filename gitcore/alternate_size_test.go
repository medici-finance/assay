package gitcore

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// borrowedFixture is boundedFixture read through a clone that holds no objects of its own.
func borrowedFixture(t *testing.T, packed bool) (r *Repo, base, head string) {
	t.Helper()
	src, base, head := boundedFixture(t, false)
	if packed {
		gitIn(t, src.dir, "repack", "-q", "-a", "-d")
	}
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, "", "clone", "--shared", "--no-checkout", "-q", src.dir, clone)
	if own := mustGitOut(t, clone, "count-objects", "-v"); !strings.Contains(own, "count: 0\n") || !strings.Contains(own, "in-pack: 0\n") {
		t.Fatalf("COULD-NOT-CHECK: the clone holds objects of its own:\n%s", own)
	}
	r, err := Open(clone)
	if err != nil {
		t.Fatal(err)
	}
	return r, base, head
}

// regression: class borrowed-object-metadata
func TestBoundedReadsBorrowed(t *testing.T) {
	for name, packed := range map[string]bool{"loose": false, "packed": true} {
		t.Run(name, func(t *testing.T) {
			r, base, head := borrowedFixture(t, packed)
			blob := plumbing.NewHash(strings.TrimSpace(mustGitOut(t, r.dir, "rev-parse", head+":a")))
			// Over the limit: refused by size, with the blob itself never loaded.
			if _, large, err := r.FileAtBounded(head, "a", 16); err != nil || !large {
				t.Errorf("over-cap file: large=%v err=%v", large, err)
			}
			if _, large, err := r.DiffSymmetricBounded(base, head, 3, 16); err != nil || !large {
				t.Errorf("over-cap diff: large=%v err=%v", large, err)
			}
			cache := r.repo.Storer.(extensionTolerantStorer).Storer.(alternateStorer).reader.cache
			if _, loaded := cache.Get(blob); loaded {
				t.Error("over-cap borrowed blob was loaded before the refusal")
			}
			// Within the limit: the same answers native Git gives.
			got, large, err := r.FileAtBounded(head, "a", 8192)
			if want := mustGitOut(t, r.dir, "show", head+":a"); err != nil || large || got != want {
				t.Errorf("file: %d bytes, want %d; large=%v err=%v", len(got), len(want), large, err)
			}
			diff, large, err := r.DiffSymmetricBounded(base, head, 3, 8192)
			if err != nil || large || !strings.Contains(diff, "-small") || !strings.Contains(diff, "+xxxx") {
				t.Errorf("diff: %d bytes, large=%v err=%v", len(diff), large, err)
			}
		})
	}
}

// Every by-hash read go-git's object store offers must see a borrowed object, and
// must report an absent one. The methods come from the interface itself, so one
// that a later go-git adds is covered here without a list to extend.
//
// regression: class borrowed-object-metadata
func TestBorrowedByHashReads(t *testing.T) {
	r, _, head := borrowedFixture(t, true)
	borrowed := plumbing.NewHash(strings.TrimSpace(mustGitOut(t, r.dir, "rev-parse", head+":a")))
	absent := plumbing.NewHash(strings.Repeat("e", 40))
	iface := reflect.TypeOf((*storer.EncodedObjectStorer)(nil)).Elem()
	checked := 0
	for i := 0; i < iface.NumMethod(); i++ {
		m := iface.Method(i)
		call := func(h plumbing.Hash) (error, bool) {
			var args []reflect.Value
			byHash := false
			for j := 0; j < m.Type.NumIn(); j++ {
				switch in := m.Type.In(j); in {
				case reflect.TypeOf(h):
					args, byHash = append(args, reflect.ValueOf(h)), true
				case reflect.TypeOf(plumbing.AnyObject):
					args = append(args, reflect.ValueOf(plumbing.AnyObject))
				default:
					args = append(args, reflect.Zero(in))
				}
			}
			if !byHash {
				return nil, false
			}
			out := reflect.ValueOf(r.repo.Storer).MethodByName(m.Name).Call(args)
			err, _ := out[len(out)-1].Interface().(error)
			return err, true
		}
		err, byHash := call(borrowed)
		if !byHash {
			continue
		}
		checked++
		if err != nil {
			t.Errorf("%s does not see a borrowed object: %v", m.Name, err)
		}
		if err, _ := call(absent); err == nil {
			t.Errorf("%s accepts an absent object", m.Name)
		}
	}
	if checked < 3 {
		t.Fatalf("COULD-NOT-CHECK: found %d by-hash reads, want at least 3", checked)
	}
}
