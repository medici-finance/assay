package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
)

// A landing is prepared under a lock on its checkout, which may take minutes, and written under the audit lock, which
// every desk tool shares. What preparation read is read once more inside that window.

const lockWait = 60 * time.Second // for all locks of one landing together

type window struct {
	audit    *kit.AuditLock
	waited   time.Duration
	prepared map[string]func() // by checkout, each releases its lock
	rechecks []func() error
	checked  bool
}

func stateDir() (string, error) {
	dir, err := kit.StateDir()
	if err != nil {
		return "", kit.Unverifiable("cannot resolve desk-tools dir (HOME missing?)", err)
	}
	return dir, nil
}

// timed gives take what is left of the wait.
func (w *window) timed(take func(left time.Duration) error) error {
	start := time.Now()
	defer func() { w.waited += time.Since(start) }()
	return take(max(lockWait-w.waited, 0))
}

func (w *window) lockAudit() error {
	if w.audit != nil {
		return nil
	}
	return w.timed(func(left time.Duration) error {
		dir, err := stateDir()
		if err == nil {
			w.audit, err = kit.AcquireAuditLock(dir, left)
		}
		return err
	})
}

// prepare locks the checkout at root against other landings from it.
func (w *window) prepare(root string) error {
	at, err := filepath.Abs(root)
	if err != nil {
		return kit.Unverifiable("cannot resolve the landing root for the preparation lock", err)
	}
	if real, err := filepath.EvalSymlinks(at); err == nil {
		at = real
	}
	key := rootIdentity(at)
	if w.prepared[key] != nil {
		return nil
	}
	return w.timed(func(left time.Duration) error {
		release, err := lockCheckout(key, at, left)
		if err == nil {
			if w.prepared == nil {
				w.prepared = map[string]func(){}
			}
			w.prepared[key] = release
		}
		return err
	})
}

func lockCheckout(key, at string, wait time.Duration) (release func(), err error) {
	state, err := stateDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, kit.Unverifiable("cannot create the desk state dir", err)
	}
	dir, err := os.OpenRoot(state)
	if err != nil {
		return nil, kit.Unverifiable("cannot open the desk state dir", err)
	}
	name := "evidence-prep-" + kit.Sha256Hex([]byte(key))[:16] + ".lock"
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		dir.Close()
		return nil, kit.Unverifiable("cannot open the preparation lock", err)
	}
	held, err := kit.AcquireHeld(dir, name, f, kit.LockSpec{Name: "deskevidence preparation lock for " + at, Wait: wait})
	if err == nil {
		return func() {
			_ = held.Release()
			_ = dir.Close()
		}, nil
	}
	dir.Close()
	var busy *kit.BusyError
	if errors.As(err, &busy) {
		return nil, kit.AuditLockContended(fmt.Sprintf("another deskevidence landing is preparing on %s (preparation lock %s busy for %s; retryable)",
			at, busy.Path, busy.Waited.Round(time.Second)))
	}
	return nil, kit.Unverifiable("cannot acquire the preparation lock", err)
}

func (w *window) release() {
	w.audit.Release()
	for _, release := range w.prepared {
		release()
	}
}

// recheck repeats a check of what in the write window.
func (w *window) recheck(what string, check func() error) {
	w.rechecks = append(w.rechecks, func() error {
		if err := check(); err != nil {
			return moved(what, err)
		}
		return nil
	})
}

var errMoved = errors.New("changed")

// moved says that what changed, or could not be read again.
func moved(what string, err error) error {
	msg := "refused: " + what + " changed between preparation and the write window; nothing was written — re-run the landing"
	if err == errMoved {
		return kit.Refused(msg)
	}
	if kit.IsRefused(err) {
		return kit.Refused(msg + ": " + err.Error())
	}
	return kit.Unverifiable(what+" could not be re-checked in the write window; nothing was written", err)
}

// open begins the write window.
func (l *landing) open() error {
	if err := l.lockAudit(); err != nil {
		return err
	}
	if !l.checked {
		l.checked = true
		if err := l.renew(); err != nil {
			return err
		}
		for _, check := range l.rechecks {
			if err := check(); err != nil {
				return err
			}
		}
	}
	return kit.AllowWrite(tool, l.slug, 0)
}

// finish records how the landing ended.
func (l *landing) finish(err error) {
	_ = l.lockAudit()
	defer l.release()
	result, detail := kit.ResultForError(err), l.detail
	if err != nil {
		result = kit.LockStepResult(err, result)
		if detail != "" {
			detail += " — "
		}
		detail += err.Error()
	} else if l.noop {
		result = kit.ResultNoop
	}
	if l.binding != "" {
		detail += " " + l.binding
	}
	if l.upgrade != "" {
		detail += " " + l.upgrade
	}
	entry := kit.Entry{Tool: tool, Verb: "commit", ArgsDigest: kit.ArgsDigest(os.Args[1:]), BodyDigest: l.digest, Repo: l.slug, Result: result, Detail: detail}
	if err := kit.LogOutwardAct(entry); err != nil {
		fmt.Fprintln(os.Stderr, "deskevidence: could-not-check audit append: "+readercaps.Diagnostic(err.Error()))
	}
}
