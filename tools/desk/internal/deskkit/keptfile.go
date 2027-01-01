package deskkit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// keptfile.go — small files of derived answers under the user's cache directory.
//
// A kept file holds only what its owner can work out again from the original data. ReadKept
// therefore gives nothing for a file it cannot vouch for (missing, damaged, another owner's,
// writable by others, a link), and WriteKept is best effort: both failures cost time only.

// keptStale is how long a kept file nobody has rewritten is left before a write beside it
// removes it.
const keptStale = 30 * 24 * time.Hour

// KeptPath names the kept file for one identity: everything that would make the answers wrong
// if it differed belongs in id. It is "" where there is no cache directory.
func KeptPath(kind string, id ...string) string {
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(id, "\x00")))
	return filepath.Join(cache, "assay", kind, hex.EncodeToString(sum[:16]))
}

// ReadKept returns the body WriteKept stored at path under the same magic line, or nil.
func ReadKept(path, magic string) []byte {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || checkFileOwner(path, info) != nil {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	body, ok := bytes.CutPrefix(raw, []byte(magic+"\n"))
	if !ok || len(body) < sha256.Size {
		return nil
	}
	// The digest of the body closes the file, so a damaged file is no file.
	body, sum := body[:len(body)-sha256.Size], body[len(body)-sha256.Size:]
	if got := sha256.Sum256(body); !bytes.Equal(got[:], sum) {
		return nil
	}
	return body
}

// WriteKept replaces the file at path whole. Two runs writing at once each leave a whole file;
// the later one wins and the other's additions are worked out again.
func WriteKept(path, magic string, body []byte) {
	dir := filepath.Dir(path)
	if path == "" || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*") // 0600
	if err != nil {
		return
	}
	sum := sha256.Sum256(body)
	_, werr := tmp.Write(bytes.Join([][]byte{[]byte(magic + "\n"), body, sum[:]}, nil))
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	dropStaleKept(dir, filepath.Base(path), time.Now())
}

// dropStaleKept removes this kind's other files that nobody has rewritten for keptStale.
func dropStaleKept(dir, keep string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == keep || len(e.Name()) != 32 && !strings.HasPrefix(e.Name(), ".tmp-") {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > keptStale {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
