package gittest

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // git's own checksum
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/format/index"
)

// PlantStaleTreeNotes makes the index of the checkout dir say of every folder that it holds what
// HEAD has there, whatever is staged: the note git keeps to save itself a comparison, and that other
// programs leave as it was when they stage a file (GitPython does). The entries stay as they are, and
// each note has the right number of them, so that nothing but the entries gives it away. An
// assume-unchanged mark is lost.
func PlantStaleTreeNotes(t *testing.T, dir string) {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSuffix(string(out), "\n")
	}
	file := git("rev-parse", "--path-format=absolute", "--git-path", "index")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	idx := &index.Index{}
	if err := index.NewDecoder(bytes.NewReader(raw)).Decode(idx); err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, e := range idx.Entries {
		for p := e.Name; p != ""; {
			p = strings.TrimPrefix(filepath.ToSlash(filepath.Dir("/"+p)), "/")
			count[p]++
		}
	}
	ids, below := map[string]string{"": git("rev-parse", "HEAD^{tree}")}, map[string][]string{}
	for _, line := range strings.Split(git("ls-tree", "-r", "-d", "-z", "HEAD"), "\x00") {
		if meta, name, ok := strings.Cut(line, "\t"); ok && count[name] > 0 {
			ids[name] = strings.Fields(meta)[2]
			up := strings.TrimPrefix(filepath.ToSlash(filepath.Dir("/"+name)), "/")
			below[up] = append(below[up], name)
		}
	}
	var notes bytes.Buffer
	var note func(folder string)
	note = func(folder string) {
		id, err := hex.DecodeString(ids[folder])
		if err != nil {
			t.Fatal(err)
		}
		name := folder[strings.LastIndexByte(folder, '/')+1:]
		fmt.Fprintf(&notes, "%s\x00%d %d\n%s", name, count[folder], len(below[folder]), id)
		sort.Strings(below[folder])
		for _, p := range below[folder] {
			note(p)
		}
	}
	note("")
	var out bytes.Buffer
	if err := index.NewEncoder(&out).Encode(idx); err != nil { // without any extension
		t.Fatal(err)
	}
	body := binary.BigEndian.AppendUint32(append(out.Bytes()[:out.Len()-sha1.Size], "TREE"...), uint32(notes.Len())) //nolint:gosec // small
	body = append(body, notes.Bytes()...)
	sum := sha1.Sum(body) //nolint:gosec // as above
	if err := os.WriteFile(file, append(body, sum[:]...), 0o644); err != nil {
		t.Fatal(err)
	}
}
