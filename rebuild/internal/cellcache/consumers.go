package cellcache

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// consumer is what a process that uses the cache wrote in its active- file, which it also keeps locked. group is the process
// group of its child, once started. A file without the lock line is from before there was a lock, so it can never be judged stale.
type consumer struct {
	at               time.Time
	locked, starting bool
	group            int
}

const consumerLimit = 128

// lockSidecar is a file that the lock of a consumer's record leaves beside it.
var lockSidecar = regexp.MustCompile(`^active-[0-9a-f]{32}\.holder(\.[0-9]+\.tmp)?$`)

func parseConsumer(b []byte) (c consumer, err error) {
	bad := errors.New("unreadable consumer record")
	text := string(b)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	c.at, err = time.Parse(time.RFC3339Nano, strings.TrimSpace(lines[0]))
	c.locked, c.starting = len(lines) > 1, len(lines) > 2
	if err != nil || len(lines) > 4 || c.starting && !strings.HasSuffix(text, "\n") || c.locked && lines[1] != "holder-lock-v1" ||
		c.starting && lines[2] != "starting" {
		return consumer{}, bad
	}
	if len(lines) == 4 {
		group, ok := strings.CutPrefix(lines[3], "group ")
		c.group, err = strconv.Atoi(group)
		if !ok || err != nil || c.group <= 1 || strconv.Itoa(c.group) != group {
			return consumer{}, bad
		}
	}
	return c, nil
}

func (c *cache) records() (names []string, err error) {
	f, err := c.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := kit.ReadDirBounded(f, c.limit)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "active-") || name == "active-" || lockSidecar.MatchString(name) {
			continue
		}
		info, err := c.Lstat(name)
		if err != nil {
			return nil, err
		}
		if checkEntry(info, c.dev) != nil || !info.Mode().IsRegular() {
			return nil, errors.New("invalid active cache record")
		}
		names = append(names, name)
	}
	return names, nil
}

// consumers lists the records of consumers that may still run, and removes those proven to have stopped.
func (c *cache) consumers(dry bool) (live, stale []string, err error) {
	names, err := c.records()
	if err != nil {
		return nil, nil, err
	}
	for _, name := range names {
		stopped, err := c.sweepRecord(name, dry)
		if err != nil {
			return nil, nil, fmt.Errorf("consumer record %s: %w", name, err)
		}
		if stopped {
			stale = append(stale, name)
		} else {
			live = append(live, name)
		}
	}
	return live, stale, nil
}

func (c *cache) sweepRecord(name string, dry bool) (stopped bool, err error) {
	f, err := c.OpenFile(name, os.O_RDONLY|noFollow|noBlock, 0)
	if err != nil {
		return false, err
	}
	if ended, err := c.childEnded(f, name); err != nil || !ended {
		return false, errors.Join(err, f.Close())
	}
	held, err := kit.AcquireHeld(c.Root, name, f, kit.LockSpec{Name: "cell Go cache consumer record", Probe: true})
	if errors.Is(err, kit.ErrLockBusy) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !dry {
		if err := c.Remove(name); err != nil {
			return false, errors.Join(err, held.Release())
		}
	}
	return true, held.Release()
}

// childEnded is false for a record whose lock would prove nothing, and while the consumer's child may run.
func (c *cache) childEnded(f *os.File, name string) (bool, error) {
	info, err := f.Stat()
	if err == nil {
		err = checkEntry(info, c.dev)
	}
	if err != nil {
		return false, fmt.Errorf("invalid active cache record: %w", err)
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("invalid active cache record")
	}
	if now, err := c.Lstat(name); err != nil || !os.SameFile(info, now) {
		return false, errors.New("active cache record changed during the probe")
	}
	b, err := io.ReadAll(io.LimitReader(f, consumerLimit+1))
	if err != nil {
		return false, err
	}
	r, err := parseConsumer(b)
	if err != nil || len(b) > consumerLimit || !r.locked || r.starting && r.group == 0 {
		return false, nil
	}
	if r.group == 0 {
		return true, nil
	}
	empty, err := groupEmpty(r.group)
	if err != nil {
		return false, fmt.Errorf("probe process group %d: %w", r.group, err)
	}
	return empty, nil
}
