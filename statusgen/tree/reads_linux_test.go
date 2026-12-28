package tree

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// opened tells how often each brief file below dir is opened while do runs. The kernel counts, so
// it does not matter which part of the program opens a file, or whether it is another program.
func opened(t *testing.T, dir string, do func()) map[string]int {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Skipf("nobody counts here: %v", err)
	}
	defer func() { _ = unix.Close(fd) }()
	dirs, err := filepath.Glob(filepath.Join(dir, "docs/streams/*"))
	if err != nil {
		t.Fatal(err)
	}
	at := map[int32]string{}
	for _, d := range dirs {
		// The closing is watched too: two openings in a row would be told as one.
		wd, err := unix.InotifyAddWatch(fd, d, unix.IN_OPEN|unix.IN_CLOSE)
		if err != nil {
			t.Fatal(err)
		}
		at[int32(wd)] = filepath.Base(d)
	}
	do()
	n := map[string]int{}
	for buf := make([]byte, 1<<20); ; {
		got, err := unix.Read(fd, buf)
		if err == unix.EAGAIN {
			return n
		}
		if err != nil {
			t.Fatal(err)
		}
		for b := buf[:got]; len(b) > 0; {
			wd, mask := int32(binary.NativeEndian.Uint32(b)), binary.NativeEndian.Uint32(b[4:])
			size := unix.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(b[12:]))
			name := string(bytes.TrimRight(b[unix.SizeofInotifyEvent:size], "\x00"))
			if mask&unix.IN_Q_OVERFLOW != 0 {
				t.Fatal("more was opened than the kernel could tell")
			}
			if mask&unix.IN_OPEN != 0 && strings.HasPrefix(name, "brief-") {
				n[at[wd]+"/"+name]++
			}
			b = b[size:]
		}
	}
}

// TestEachBriefIsReadOnce: a load opens a brief file once, whoever asks for its text, and the next
// load opens it again: nothing is kept that could be older than the file. Only the check of the
// links reads every page itself, once and not once for each link.
func TestEachBriefIsReadOnce(t *testing.T) {
	r := newRepo(t)
	const briefs = 12
	text := func(id, title string) string {
		return strings.Replace(briefText(id, "sources: [docs/streams/a/brief-01.md]\n"), "title: T "+id, "title: "+title, 1) +
			"\nAs [the first](../a/brief-01.md) says.\n\n## Files\n- docs/streams/a/brief-01.md\n"
	}
	for _, s := range []string{"a", "b", "c"} {
		var rows []string
		for i := range 4 {
			num := fmt.Sprintf("%02d", i+1)
			rows = append(rows, "| "+num+" | [x](brief-"+num+".md) | 1 | M | todo | — | — |")
			r.write("docs/streams/"+s+"/brief-"+num+".md", text(s+"/"+num, "first"))
		}
		r.stream(s, rows...)
	}
	r.commit("all")
	for _, title := range []string{"first", "second"} {
		r.write("docs/streams/b/brief-02.md", text("b/02", title))
		for links, times := range map[bool]int{false: 1, true: 2} {
			var tr *Tree
			got := opened(t, r.dir, func() { tr = r.load(Options{Docs: links}) })
			if len(got) != briefs || len(tr.ByID) != briefs {
				t.Errorf("%s load, links %v: %d files opened, %d briefs, want %d", title, links, len(got), len(tr.ByID), briefs)
			}
			for p, n := range got {
				if n != times {
					t.Errorf("%s load, links %v: %s opened %d times, want %d", title, links, p, n, times)
				}
			}
			if b := tr.ByID["b/02"]; b == nil || b.Title != title {
				t.Errorf("%s load, links %v: b/02 reads %+v", title, links, b)
			}
		}
	}
}
