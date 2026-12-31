package deskkit

import (
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/medici-finance/assay/statusgen/readercaps"
	capstree "github.com/medici-finance/assay/statusgen/readercaps/tree"
)

// briefmemo.go — the brief preflight's kept answers.
//
// RefuseIfTreeV2BelowV1 runs before every deskclaim, deskpr, deskboard and deskevidence
// call, and parsed the frontmatter of every brief in the checkout each time. Nearly every
// brief answers "declares no requirement", which depends on the block's bytes alone, so that
// answer is kept by content hash (capstree.Memo). Nothing else is kept: a brief that is new,
// changed, unreadable, malformed or carries a requirement is read and judged in full, so a
// refusal is always this run's own reading.
//
// There is one file per build of one tool (keptfile.go). Where it cannot be used there are no
// kept answers, which costs the full parse and changes no verdict.

const (
	briefMemoMagic = "assay-brief-preflight-v1"
	// briefMemoMax bounds the file at 1 MiB. Past it, only the answers this run used are kept.
	briefMemoMax = 32 << 10
)

// CheckBriefRequirements is capstree.Check with this build's kept answers.
func CheckBriefRequirements(roots []string, reader readercaps.Advertisement) readercaps.Result {
	memo := loadBriefMemo()
	if memo == nil {
		return capstree.Check(roots, reader)
	}
	defer memo.save()
	return capstree.CheckWithMemo(roots, reader, memo)
}

type briefMemo struct {
	path  string
	known map[capstree.MemoKey]bool // true: used or learned by this run
	dirty bool
}

func (m *briefMemo) Known(k capstree.MemoKey) bool {
	if _, ok := m.known[k]; !ok {
		return false
	}
	m.known[k] = true
	return true
}

func (m *briefMemo) Learn(k capstree.MemoKey) {
	if _, ok := m.known[k]; !ok {
		m.dirty = true
	}
	m.known[k] = true
}

// briefMemoPath names this build's file. Two builds may parse the same bytes differently, so
// the running executable's own path, size and write time are its identity.
func briefMemoPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return KeptPath("brief-preflight", exe, fmt.Sprint(info.Size()), fmt.Sprint(info.ModTime().UnixNano()))
}

// loadBriefMemo reads the kept answers, or returns nil where none can be kept.
func loadBriefMemo() *briefMemo {
	path := briefMemoPath()
	if path == "" {
		return nil
	}
	m := &briefMemo{path: path, known: map[capstree.MemoKey]bool{}}
	for keys := ReadKept(path, briefMemoMagic); len(keys) >= sha256.Size; keys = keys[sha256.Size:] {
		m.known[capstree.MemoKey(keys[:sha256.Size])] = false
	}
	return m
}

// save writes what this run added.
func (m *briefMemo) save() {
	if !m.dirty {
		return
	}
	keys := make([]capstree.MemoKey, 0, len(m.known))
	for k, used := range m.known {
		if used || len(m.known) <= briefMemoMax {
			keys = append(keys, k)
		}
	}
	if len(keys) > briefMemoMax {
		return
	}
	body := make([]byte, 0, len(keys)*sha256.Size)
	for _, k := range keys {
		body = append(body, k[:]...)
	}
	WriteKept(m.path, briefMemoMagic, body)
}
