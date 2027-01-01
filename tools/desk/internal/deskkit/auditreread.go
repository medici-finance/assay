package deskkit

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// auditreread.go — reading the ledger a second time in one process.
//
// A writer reads the whole ledger without the audit lock, to prepare, and again under it, to
// decide. The second read must return every row any process has written by then, exactly as
// LoadEntries would. It need not parse again what this process has already parsed, provided the
// bytes are still the same. A LedgerReader keeps the rows of its last read and, file by file,
// uses them again only on one of two proofs:
//
//   - THE LIVE FILE, by its content. It is the file that changes, so nothing is concluded from its
//     times. The bytes parsed before are read again and compared by SHA-256, up to the last
//     complete line; if they are the same, only what follows them is parsed. The file rotation
//     has renamed since is recognised the same way, whatever it is called now.
//   - A CLOSED SEGMENT, by its identity. It must be the same file with the same size, modification
//     time and change time. The operating system sets the change time on every write, truncation,
//     rename and restored timestamp, and no caller can set it. Two changes inside one tick of the
//     file system's clock share a change time, so a segment counts only if it had been left alone
//     for ledgerSettled before it was read the first time: whatever happens after that read gets a
//     later one.
//
// Everything else is parsed from its first byte, as LoadEntries does: a segment just rotated,
// replaced, edited or rewritten by `deskaudit recover`, one whose times are in the future, one
// not seen before, and every segment on a platform that reports no change time. A file that is
// gone contributes no rows. The list of files is read anew each time.

// ledgerSettled is how long a closed segment must have been unchanged before its identity proves
// its content. It is far above the coarsest time stamps in use (2 s on FAT, 1 s on HFS+), so that
// a file server whose clock is some seconds off is covered too. A package var only so a test can
// shorten it: no test can set a change time.
var ledgerSettled = time.Minute

// LedgerReader reads the audit ledger, and reads it again at the price of what changed. The zero
// value is ready to use. It is for one goroutine, and the rows it returns must not be modified.
type LedgerReader struct {
	// Want selects the rows to keep, as for SelectEntries; nil keeps all. Set it before the first
	// Load, and include the tool's own rows (OfTool) if AllowWriteAt is asked.
	Want func(*LedgerLine) bool

	files map[string]ledgerFile
	live  ledgerFile
	rows  []Entry
}

// ledgerFile is what the last read established about one file.
type ledgerFile struct {
	info        os.FileInfo // taken before the file was read
	settled     bool        // info proves the content; see ledgerSettled
	first, rows int         // its rows are LedgerReader.rows[first : first+rows]

	// For the live file, its complete lines: how many, their rows, their bytes and the hash of
	// those. A last line without its newline may still grow, so it is always parsed again.
	lines, wholeRows int
	whole            int64
	sum              [sha256.Size]byte
}

// ledgerRowsParsed counts the rows this process has parsed, selected or not. Like tailBytes it
// is there so that a test can assert what was read; no production path reads it.
var ledgerRowsParsed atomic.Int64

// LedgerRowsParsed reports the rows parsed so far. Test instrumentation.
func LedgerRowsParsed() int64 { return ledgerRowsParsed.Load() }

// Load returns what SelectEntries(r.Want) would return now, rows and refusals alike.
func (r *LedgerReader) Load() ([]Entry, error) {
	old := *r
	*r = LedgerReader{Want: old.Want} // after a refusal the next read starts from nothing

	paths, err := segmentPaths()
	if err != nil {
		return nil, err
	}
	next := LedgerReader{Want: old.Want, files: map[string]ledgerFile{}, rows: old.rows[:0]}
	// While every file so far has come out as it was, next.rows is a prefix of old.rows in the same
	// memory. Callers may still hold old.rows, so none of its elements is ever overwritten: the
	// first difference before its end moves next.rows to memory of its own.
	shared := true
	add := func(rows []Entry) {
		if shared && len(next.rows) < len(old.rows) {
			next.rows = append(make([]Entry, 0, len(old.rows)+len(rows)), next.rows...)
			shared = false
		}
		next.rows = append(next.rows, rows...)
	}
	for _, path := range paths {
		live := filepath.Base(path) == "audit.jsonl"
		prev, seen := old.files[path]
		if live || !seen {
			prev, seen = old.live, false
		}
		first := len(next.rows)
		f, rows, kept, lerr := readLedgerFile(path, live, seen, prev, old.Want)
		if lerr != nil {
			return nil, lerr
		}
		if f.info == nil {
			continue // no such file: empty history
		}
		if shared && prev.first == first {
			next.rows = old.rows[:first+kept]
		} else if kept > 0 {
			add(old.rows[prev.first : prev.first+kept])
		}
		if len(rows) > 0 {
			add(rows)
		}
		f.first, f.rows = first, len(next.rows)-first
		next.files[path] = f
		if live {
			next.live = f
		}
	}
	*r = next
	if len(next.rows) == 0 {
		return nil, nil
	}
	return next.rows[:len(next.rows):len(next.rows)], nil
}

// AllowWriteAt is the package's AllowWriteAt on the rows of a Load made now. That one reads the
// ledger from its end, and all of it once more when a recent refusal has nothing older behind it;
// here the rows are at hand, so no gate asked under the audit lock parses the ledger again.
func (r *LedgerReader) AllowWriteAt(tool, repo string, pr int, now time.Time) error {
	tool, err := RequireCanonicalToolKey(tool)
	if err != nil {
		return err
	}
	rows, err := r.Load()
	if err != nil {
		return err
	}
	mine, err := pointsFrom(rows, tool, tool)
	if err != nil {
		return err
	}
	sortPoints(mine)
	return runPlan(writeAtPlan(tool, repo, pr), now, mine)
}

// readLedgerFile reads one file of the ledger. kept is how many of prev's rows, from its first,
// still stand; rows are those parsed now, which follow them. seen says that prev is what was read
// under this very name and may be kept on its identity; otherwise prev is the live file as last
// read, and only its content counts. f.info is nil when there is no such file.
func readLedgerFile(path string, live, seen bool, prev ledgerFile, want func(*LedgerLine) bool) (f ledgerFile, rows []Entry, kept int, err error) {
	began := time.Now()
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ledgerFile{}, nil, 0, nil
		}
		return ledgerFile{}, nil, 0, auditUnreadable(err)
	}
	defer func() { _ = file.Close() }()
	if f.info, err = file.Stat(); err != nil {
		return ledgerFile{}, nil, 0, auditUnreadable(err)
	}
	f.settled = settledBefore(f.info, began.Add(-ledgerSettled))

	if seen && f.settled && prev.settled && sameLedgerFile(prev.info, f.info) {
		return f, nil, prev.rows, nil
	}

	// A row another process is still appending is waited for, as in LoadEntries, and nothing behind
	// the size found here is read: it could be the front of the next one.
	size, err := writtenSize(file)
	if err != nil {
		return ledgerFile{}, nil, 0, auditUnreadable(err)
	}
	body := io.NewSectionReader(file, 0, size)

	hash := sha256.New()
	if !seen && prev.whole > 0 && size >= prev.whole {
		n, cerr := io.CopyN(hash, body, prev.whole)
		if cerr == nil && n == prev.whole && bytes.Equal(hash.Sum(nil), prev.sum[:]) {
			f.lines, f.whole, kept = prev.lines, prev.whole, prev.wholeRows
		} else {
			hash.Reset()
			if _, err = body.Seek(0, io.SeekStart); err != nil {
				return ledgerFile{}, nil, 0, auditUnreadable(err)
			}
		}
	}

	split := bufio.ScanLines
	partial := false
	if live {
		split = func(data []byte, atEOF bool) (int, []byte, error) {
			n, line, serr := bufio.ScanLines(data, atEOF)
			switch {
			case n > 0 && data[n-1] == '\n':
				f.lines++
				f.whole += int64(n)
				hash.Write(data[:n])
			case n > 0 && len(bytes.TrimSpace(line)) > 0:
				partial = true
			}
			return n, line, serr
		}
	}
	last := false // whether the last line was selected
	rows, err = parseEntries(body, path, f.lines, split, func(l *LedgerLine) bool {
		last = want == nil || want(l)
		return last
	})
	if err != nil {
		return ledgerFile{}, nil, 0, err
	}
	if live {
		f.wholeRows = kept + len(rows)
		if partial && last {
			f.wholeRows--
		}
		hash.Sum(f.sum[:0])
	}
	return f, rows, kept, nil
}

// settledBefore reports whether info proves that the file has not been touched since t. It proves
// nothing where the platform gives no change time.
func settledBefore(info os.FileInfo, t time.Time) bool {
	changed, ok := changeTime(info)
	return ok && changed.Before(t) && info.ModTime().Before(t)
}

func sameLedgerFile(a, b os.FileInfo) bool {
	ca, okA := changeTime(a)
	cb, okB := changeTime(b)
	return okA && okB && ca.Equal(cb) && a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size() && os.SameFile(a, b)
}
