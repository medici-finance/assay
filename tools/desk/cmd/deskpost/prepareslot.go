package main

import (
	"fmt"
	"os"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// prepareSlots is how many deskpost processes on one host may be reading the forge to prepare at
// once. Preparation used to be serialised by the audit lock, which capped the host at one open
// request; without it, a hundred commands started together would open several hundred. With
// prepareReads and landingReads this keeps the host under the forge's limit of 100.
const prepareSlots = 12

// prepareSlotPoll is how often a waiting run looks for a free slot.
const prepareSlotPoll = 100 * time.Millisecond

// takePrepareSlot takes one of the slots, waiting up to half the lock wait for one. ok=false
// means none came free: the caller then does its reads under the audit lock, as every run once
// did, so a crowded host costs time and never a refusal. A slot is a kernel lock, so a process
// that dies gives its slot back.
func takePrepareSlot() (release func(), ok bool) {
	dir, err := deskDir()
	if err != nil {
		return nil, false
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false
	}
	for deadline := time.Now().Add(lockWait / 2); ; time.Sleep(prepareSlotPoll) {
		for i := range prepareSlots {
			name := prepareSlotName((os.Getpid() + i) % prepareSlots)
			if release, ok := takeStateLock(dir, name, deskkit.LockSpec{Name: "deskpost preparation slot", Probe: true}); ok {
				return release, true
			}
		}
		if !time.Now().Before(deadline) {
			return nil, false
		}
	}
}

func prepareSlotName(i int) string { return fmt.Sprintf("deskpost-prepare-%02d.lock", i) }

// takeStateLock takes one of deskpost's own lock files in the desk state directory.
func takeStateLock(dir, name string, spec deskkit.LockSpec) (release func(), ok bool) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, false
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		_ = root.Close()
		return nil, false
	}
	held, err := deskkit.AcquireHeld(root, name, f, spec)
	if err != nil {
		_ = root.Close()
		return nil, false
	}
	return func() { _ = held.Release(); _ = root.Close() }, true
}
