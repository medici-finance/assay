package deskkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// auditappend.go — telling a row that is still being appended from one that was torn.
//
// An append is one write, but a reader can see the front of it: the file grows page by page while the
// kernel copies the row. To a reader that is the same sight as a row torn by a crash, and the two need
// opposite answers: the first is whole a moment later, the second has to be refused.
//
// So Log holds audit.append.lock for the length of its append. It is not audit.lock, which the
// outward-write flow already holds around its call of Log. A reader takes nothing as long as the
// ledger ends in a whole row. Only when it does not does the reader ask the lock whether anyone is
// writing. The kernel drops the lock with its holder, so a killed writer never looks like a live one.
//
// Lock order: audit.lock, then audit.append.lock. rotateIfNeeded takes audit.lock inside the other,
// but only ever tries it.

const auditAppendLockName = "audit.append.lock"

var (
	// auditAppendWait bounds every wait for the append lock. It is held for one write, or for one
	// recovery, so only a stopped process reaches the bound.
	auditAppendWait = 10 * time.Second
	// auditTornGrace is how long an unfinished last row must stay as it is, with the lock free,
	// before it counts as torn. A build from before the lock appends without it, and desk tools of
	// several builds can share one ledger.
	auditTornGrace = 100 * time.Millisecond
)

// lockAuditAppend takes the append lock in dir, waiting up to auditAppendWait.
func lockAuditAppend(dir string) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(dir, auditAppendLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, Unverifiable("cannot open the audit append lock", err)
	}
	for deadline := time.Now().Add(auditAppendWait); ; time.Sleep(time.Millisecond) {
		err := TryLockExclusive(f)
		if err == nil {
			return func() { _ = UnlockFile(f); _ = f.Close() }, nil
		}
		if !errors.Is(err, ErrLockBusy) || !time.Now().Before(deadline) {
			_ = f.Close()
			return nil, Unverifiable("cannot take the audit append lock "+f.Name(), err)
		}
	}
}

// settledSize returns how much of the ledger file f a reader is to read: up to the end of a whole
// row, waiting for one that is still being appended. Every row that was whole when it was called lies
// within that size. An unfinished last row that nobody is writing is within it too, so the reader
// refuses it like any malformed line.
func settledSize(f *os.File) (int64, error) {
	size, whole, err := auditEnd(f)
	if err != nil || whole {
		return size, err
	}
	// Opened, not created: without the file, no writer that takes the lock has been here.
	lock, err := os.Open(filepath.Join(filepath.Dir(f.Name()), auditAppendLockName))
	if err == nil {
		defer func() { _ = lock.Close() }()
	}
	start := time.Now()
	idle, last := start, size
	for {
		busy := false
		if lock != nil {
			lerr := TryLockShared(lock)
			busy = errors.Is(lerr, ErrLockBusy)
			// Looking while holding the lock is what makes "nobody is writing" true of what is seen.
			size, whole, err = auditEnd(f)
			if lerr == nil {
				_ = UnlockFile(lock)
			}
		} else {
			size, whole, err = auditEnd(f)
		}
		if err != nil || whole {
			return size, err
		}
		now := time.Now()
		if busy || size != last {
			idle, last = now, size
		}
		if now.Sub(idle) >= auditTornGrace || now.Sub(start) >= auditAppendWait {
			return size, nil
		}
		time.Sleep(time.Millisecond)
	}
}

// auditEnd returns the size of f and whether its last row is whole: ended by a newline, or complete
// but for that. A row over the length every reader refuses counts as whole, as waiting cannot help it.
func auditEnd(f *os.File) (size int64, whole bool, err error) {
	fi, err := f.Stat()
	if err != nil {
		return 0, false, err
	}
	size = fi.Size()
	var row []byte
	for pos, n := size, int64(1); pos > 0 && len(row) <= tailMaxLine; n = tailBlockSize {
		n = min(n, pos)
		pos -= n
		block := make([]byte, n, n+int64(len(row)))
		if _, err := f.ReadAt(block, pos); err != nil {
			return 0, false, err
		}
		atomic.AddInt64(&tailBytes, n)
		i := bytes.LastIndexByte(block, '\n')
		row = append(block[i+1:], row...)
		if i >= 0 {
			break
		}
	}
	row = bytes.TrimSpace(row)
	return size, len(row) == 0 || len(row) > tailMaxLine || json.Valid(row), nil
}
