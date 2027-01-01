package cellscratch

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// This file keeps a sweep on the file system the scratch root lies on. Something mounted
// inside a task (a disk image, a network share, a bind mount) holds files that are not the
// task's, and a killed desk is the one that never unmounts.

// volume tells the file system a name leads to: mount is its mount, where the system numbers
// mounts, and device its device, 0 where that says nothing.
type volume struct{ mount, device uint64 }

var errMounted = errors.New("another file system is mounted inside it")

// volumeProbe answers for one name below an open directory of the scratch root.
type volumeProbe struct {
	dir  *os.File
	home volume
	of   func(dir *os.File, name string) (volume, error)
}

// probeVolumes opens dir for questions about its entries, each compared with the scratch
// root's own file system.
func (s *Store) probeVolumes(dir *os.Root) (*volumeProbe, error) {
	root, err := s.root.Open(".")
	if err != nil {
		return nil, err
	}
	home, err := s.sys.volume(root, ".")
	if err = errors.Join(err, root.Close()); err != nil {
		return nil, fmt.Errorf("its file system could not be told: %w", err)
	}
	f, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	return &volumeProbe{dir: f, home: home, of: s.sys.volume}, nil
}

func (v *volumeProbe) Close() error { return v.dir.Close() }

// check returns errMounted for a name on another file system. A name that is gone is fine:
// nothing is left to delete.
func (v *volumeProbe) check(name string) error {
	at, err := v.of(v.dir, name)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("its file system could not be told: %w", err)
	case at.mount != v.home.mount || at.device != 0 && at.device != v.home.device:
		return errMounted
	}
	return nil
}

// mountedUnder returns the first of mounts that is dir or lies under it, "" if none does.
func mountedUnder(mounts []string, dir string) string {
	for _, m := range mounts {
		if m == dir || strings.HasPrefix(m, dir+"/") {
			return m
		}
	}
	return ""
}

// mountedElsewhere returns the first of mounts that is no entry of the work dir, nor below
// one: the task's directory, or the work dir itself.
func mountedElsewhere(mounts []string, work string) string {
	for _, m := range mounts {
		if !strings.HasPrefix(m, work+"/") {
			return m
		}
	}
	return ""
}

func mountReason(at string) string {
	return "another file system is mounted at " + at + "; unmount it first"
}
