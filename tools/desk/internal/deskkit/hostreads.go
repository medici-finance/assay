package deskkit

// hostreads.go — how many extra forge requests the commands of one host may have in flight together.
//
// One command alone may send ForgeReadWidth requests at once (readahead.go). Twenty commands doing
// that at the same time would put many times the measured trip point on one App token, and a 403
// there turns every one of them into could-not-check. So the width belongs to the host, not to the
// command: it is that many lock files in the state directory, and
//
//   - a command holds one of them for as long as it may read, and needs one more for each request
//     it sends beside its first. A command that finds none free sends one request at a time;
//   - a command never waits for a lock, so another command can slow it to that but never stop it.
//
// Commands reading one request at a time are therefore never held up by this, and are not counted
// against it once the locks are gone: with C commands running, at most C requests are in flight when
// C is the width or more, plus what a command that was here first is still finishing.
//
// The kernel drops a lock when its process ends, so a killed command leaves nothing behind.

import (
	"fmt"
	"os"
	"path/filepath"
)

const readSlotDir = "forge-reads"

// readSlots is one command's view of the host's locks. The caller serialises its use.
type readSlots struct {
	files []*os.File
	held  []bool
	home  bool // the lock held for the command's first request
}

// openReadSlots opens the host's width lock files. An error means the host's share cannot be
// established, and the caller reads one request at a time.
func openReadSlots(width int) (*readSlots, error) {
	state, err := StateDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(state, readSlotDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &readSlots{held: make([]bool, width)}
	for i := range width {
		f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("slot-%02d", i)), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			s.close()
			return nil, err
		}
		s.files = append(s.files, f)
	}
	return s, nil
}

// takeHome takes the command's own lock when it has none yet and one is free.
func (s *readSlots) takeHome() bool {
	if !s.home {
		_, s.home = s.take()
	}
	return s.home
}

// takeExtra takes a lock for one more request. A command without its own has no claim to one.
func (s *readSlots) takeExtra() (slot int, ok bool) {
	if !s.takeHome() {
		return 0, false
	}
	return s.take()
}

func (s *readSlots) take() (slot int, ok bool) {
	for i, f := range s.files {
		if !s.held[i] && TryLockExclusive(f) == nil {
			s.held[i] = true
			return i, true
		}
	}
	return 0, false
}

func (s *readSlots) give(slot int) {
	if UnlockFile(s.files[slot]) == nil {
		s.held[slot] = false
	}
}

// close drops every lock.
func (s *readSlots) close() {
	for _, f := range s.files {
		_ = f.Close()
	}
	s.files, s.held, s.home = nil, nil, false
}
