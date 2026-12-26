package tree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
)

// A program that runs for days loads a tree on each round. The git process of one that nobody has any
// more ends, and that of one in use does not.
func TestTheProcessOfATreeEndsWithIt(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/a/README.md", "# a\n")
	head := r.commit("x")
	load := func() (*Tree, *exec.Cmd) {
		got, err := Load(context.Background(), Options{Root: r.dir, Rev: "HEAD"})
		if err != nil {
			t.Fatal(err)
		}
		cat, err := got.cat()
		if err != nil {
			t.Fatal(err)
		}
		return got, cat.cmd
	}
	kept, still := load()
	var cmds []*exec.Cmd
	for range 8 {
		_, cmd := load()
		cmds = append(cmds, cmd)
	}
	for end := time.Now().Add(20 * time.Second); len(cmds) > 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		runtime.GC()
		cmds = slices.DeleteFunc(cmds, func(c *exec.Cmd) bool { return errors.Is(c.Process.Signal(syscall.Signal(0)), os.ErrProcessDone) })
	}
	if len(cmds) > 0 {
		t.Errorf("%d processes of trees that are gone still run", len(cmds))
	}
	if cat, err := kept.cat(); err != nil || cat.cmd != still {
		t.Fatalf("the tree in use has another process: %v", err)
	} else if _, err := cat.madeAt(head); err != nil {
		t.Error(err)
	}
}
