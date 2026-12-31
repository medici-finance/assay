package deskkit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
// The file is one per build of one tool, in the user's cache directory. Anything wrong with
// it (missing, another owner, writable by others, damaged) means no kept answers, which costs
// the full parse and changes no verdict.

const (
	briefMemoMagic = "assay-brief-preflight-v1\n"
	// briefMemoMax bounds the file at 1 MiB. Past it, only the answers this run used are kept.
	briefMemoMax = 32 << 10
	// briefMemoStale is how long another build's file is left before a write removes it.
	briefMemoStale = 30 * 24 * time.Hour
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
// the name is derived from the running executable's own path, size and write time.
func briefMemoPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return ""
	}
	id := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", exe, info.Size(), info.ModTime().UnixNano()))
	return filepath.Join(cache, "assay", "brief-preflight", hex.EncodeToString(id[:16]))
}

// loadBriefMemo reads the kept answers, or returns nil where none can be kept.
func loadBriefMemo() *briefMemo {
	path := briefMemoPath()
	if path == "" {
		return nil
	}
	m := &briefMemo{path: path, known: map[capstree.MemoKey]bool{}}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || checkFileOwner(path, info) != nil {
		return m
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return m
	}
	body, ok := bytes.CutPrefix(raw, []byte(briefMemoMagic))
	if !ok || len(body) < sha256.Size || len(body)%sha256.Size != 0 {
		return m
	}
	// The last entry is the digest of the ones before it, so a damaged file is no file.
	keys, sum := body[:len(body)-sha256.Size], body[len(body)-sha256.Size:]
	if got := sha256.Sum256(keys); !bytes.Equal(got[:], sum) {
		return m
	}
	for len(keys) > 0 {
		m.known[capstree.MemoKey(keys[:sha256.Size])] = false
		keys = keys[sha256.Size:]
	}
	return m
}

// save writes what this run added. Best effort: a failure costs the next run a parse. Two
// runs saving at once each write a whole file; the later one wins and the other's additions
// are learned again.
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
	slices.SortFunc(keys, func(a, b capstree.MemoKey) int { return bytes.Compare(a[:], b[:]) })
	body := make([]byte, 0, (len(keys)+1)*sha256.Size)
	for _, k := range keys {
		body = append(body, k[:]...)
	}
	sum := sha256.Sum256(body)
	dir := filepath.Dir(m.path)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*") // 0600
	if err != nil {
		return
	}
	_, werr := tmp.Write(slices.Concat([]byte(briefMemoMagic), body, sum[:]))
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(tmp.Name(), m.path) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	pruneBriefMemos(dir, filepath.Base(m.path), time.Now())
}

// pruneBriefMemos removes other builds' files that no run has rewritten for briefMemoStale.
func pruneBriefMemos(dir, keep string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == keep || !(len(e.Name()) == 32 || strings.HasPrefix(e.Name(), ".tmp-")) {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > briefMemoStale {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
