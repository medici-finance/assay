package cellcache

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// tmpSweep is what a check did in the managed GOTMPDIR: with the go command's own directories, and with any other.
type tmpSweep struct {
	Removed      []string `json:"removed,omitempty"`
	RemovedBytes int64    `json:"removed_bytes"`
	Kept         int      `json:"kept"`
	Held         []string `json:"held,omitempty"`
	HeldCount    int      `json:"held_count"`
	HeldBytes    int64    `json:"held_bytes"`
	Reason       string   `json:"reason,omitempty"`
	Other        tmpOther `json:"other"`
}

type tmpOther struct {
	Removed      int   `json:"removed"`
	RemovedBytes int64 `json:"removed_bytes"`
	Kept         int   `json:"kept"`
	Held         int   `json:"held"`
	HeldBytes    int64 `json:"held_bytes"`
	Refused      int   `json:"refused"`
}

// sweepTmp removes work directories that nothing has touched since before the age limit and before every consumer there is.
func (c *cache) sweepTmp(now time.Time, dry bool) *tmpSweep {
	unknown := func(what string) *tmpSweep { return &tmpSweep{Reason: "could-not-check: " + what} }
	if !c.p.GoTmp {
		return nil
	}
	info, err := c.Lstat(tmpDir)
	switch {
	case os.IsNotExist(err):
		return nil
	case err != nil:
		return unknown(err.Error())
	case checkEntry(info, c.dev) != nil || !info.IsDir():
		return unknown("invalid managed GOTMPDIR")
	}
	old := now.Add(-c.p.BuildAge())
	limit, holder, err := c.tmpLimit(old)
	if err != nil {
		return unknown("consumer records: " + err.Error())
	}
	names, err := c.names(tmpDir)
	if err != nil {
		return unknown(err.Error())
	}
	s := &tmpSweep{}
	var refused []string
	for _, name := range names {
		path, other := tmpDir+"/"+name, !strings.HasPrefix(name, "go-build")
		size, newest, err := c.lastChange(path, old, other)
		idle := err == nil && newest.Before(old)
		if idle && newest.Before(limit) {
			if !dry {
				err = c.remove(path)
			}
			if err == nil {
				if other {
					s.Other.Removed++
					s.Other.RemovedBytes += size
				} else {
					s.Removed = append(s.Removed, name)
					s.RemovedBytes += size
				}
				continue
			}
			err = fmt.Errorf("remove: %w", err)
		}
		if c.vanished(path, err) {
			continue
		}
		if other {
			s.Other.Kept++
		} else {
			s.Kept++
		}
		switch {
		case err != nil:
			if other {
				s.Other.Refused++
			}
			if !other || s.Other.Refused == 1 {
				refused = append(refused, name+": "+err.Error())
			}
		case idle && other:
			s.Other.Held++
			s.Other.HeldBytes += size
		case idle:
			s.HeldCount++
			s.HeldBytes += size
			s.Held = append(s.Held, fmt.Sprintf("%s: past the %s build trim age, but last changed after active record %s enrolled; "+
				"kept until it is released", name, c.p.BuildAge(), holder))
		}
	}
	if refused != nil {
		s.Reason = "could-not-check: refused " + strings.Join(refused, "; ")
	}
	return s
}

// tmpLimit is old, or when the first consumer enrolled if that was earlier. holder names that one.
func (c *cache) tmpLimit(old time.Time) (limit time.Time, holder string, err error) {
	const slack = 2 * time.Second
	limit = old
	names, err := c.records()
	if err != nil {
		return limit, "", err
	}
	for _, name := range names {
		info, err := c.Lstat(name)
		if err != nil {
			return limit, "", err
		}
		b, err := c.meta(name, consumerLimit)
		if err != nil {
			return limit, "", err
		}
		r, err := parseConsumer(b)
		if err != nil {
			return limit, "", fmt.Errorf("unreadable enrollment time in %s", name)
		}
		at := r.at
		if info.ModTime().Before(at) {
			at = info.ModTime()
		}
		if at.Add(-slack).Before(limit) {
			limit, holder = at.Add(-slack), fmt.Sprintf("%s (at %s)", name, at.UTC().Format(time.RFC3339))
		}
	}
	return limit, holder, nil
}

// lastChange looks no further than the directory itself when that is not old. With inode it counts a change of the directory's
// inode too, for one whose maker may have set its times.
func (c *cache) lastChange(path string, old time.Time, inode bool) (size int64, newest time.Time, err error) {
	info, err := c.Lstat(path)
	if err != nil {
		return 0, newest, err
	}
	if checkEntry(info, c.dev) != nil || !info.IsDir() {
		return 0, newest, errors.New("not an owned directory")
	}
	if !info.ModTime().Before(old) {
		return 0, info.ModTime(), nil
	}
	size, newest, err = c.sizeOf(path)
	if err != nil || !inode {
		return size, newest, err
	}
	changed, err := changeTime(c.Root, path)
	if changed.After(newest) {
		newest = changed
	}
	return size, newest, err
}
