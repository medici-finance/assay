// Package kit: temporary stand-ins until the kit branch is merged. This file is then deleted.
package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	ExitOK           = 0
	ExitDisabled     = 3
	ExitRateLimited  = 4
	ExitRefused      = 5
	ExitUnverifiable = 6
)

type DeskError struct {
	Code       int
	Msg        string
	Err        error
	RetryAfter time.Duration
	ReadClass  string
}

func (e *DeskError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Msg, e.Err)
	}
	return e.Msg
}
func (e *DeskError) Unwrap() error { return e.Err }

func Refused(msg string) *DeskError { return &DeskError{Code: ExitRefused, Msg: msg} }
func Unverifiable(msg string, err error) *DeskError {
	return &DeskError{Code: ExitUnverifiable, Msg: msg, Err: err}
}
func ExitCodeOf(err error) int {
	if err == nil {
		return ExitOK
	}
	var de *DeskError
	if errors.As(err, &de) {
		return de.Code
	}
	return ExitUnverifiable
}

const EnvConfigHome = "ASSAY_CONFIG_HOME"

func ConfigHomeDirs() []string {
	h, _ := os.UserHomeDir()
	if v := os.Getenv(EnvConfigHome); v != "" {
		return []string{v}
	}
	return []string{filepath.Join(h, ".config", "assay"), filepath.Join(h, ".config", "gh-app")}
}
func FindConfigFile(name string) (path string, searched []string, found bool) {
	dirs := ConfigHomeDirs()
	for _, d := range dirs {
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, dirs, true
		}
	}
	return filepath.Join(dirs[0], name), dirs, false
}
func CellIdentityRefusal() error { return nil }
func Guard() error               { return nil }

type Entry struct{ Tool, Verb, ArgsDigest, Repo, Result, Detail string }

func Log(Entry) error { return nil }
func ArgsDigest(args []string) string {
	s := sha256.Sum256([]byte(strings.Join(args, "\x00")))
	return hex.EncodeToString(s[:])
}

const (
	ResultOK           = "ok"
	ResultDisabled     = "disabled"
	ResultRefused      = "refused"
	ResultUnverifiable = "unverifiable"
)

func ResultForError(err error) string {
	switch ExitCodeOf(err) {
	case ExitOK:
		return ResultOK
	case ExitDisabled:
		return ResultDisabled
	case ExitRefused:
		return ResultRefused
	}
	return ResultUnverifiable
}

var ErrLockBusy = errors.New("deskkit: advisory lock is held by another process")

func TryLockExclusive(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLockBusy
	}
	return err
}
func UnlockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

func KnownLoopNames() []string {
	return []string{"intake-desk", "review-desk", "the-desk", "verify-desk", "worker-desk"}
}
func CanonicalLoopName(s string) (string, bool) {
	for _, n := range KnownLoopNames() {
		if n == s {
			return n, true
		}
	}
	return "", false
}
func LoopFlagNames(s string) ([]string, bool) { n, ok := CanonicalLoopName(s); return []string{n}, ok }

func StripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, s)
}
