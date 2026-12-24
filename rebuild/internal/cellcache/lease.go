package cellcache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/proctree"
)

// lease is the consumer record of this process. The zero value is that of a program that names no shared cache.
type lease struct {
	p    Policy
	name string
	f    *os.File
	held *kit.HeldLock
	root *os.Root
	size int64
}

// kept holds the records of programs that may still run: they stay locked for as long as this process lives.
var kept struct {
	sync.Mutex
	leases []lease
}

// acquire enrolls a program whose environment names a cache, once the cache admits it.
func acquire(env []string) (l lease, stale string, err error) {
	p, err := FromEnv(env)
	if err != nil || p == nil {
		return l, "", err
	}
	for _, want := range p.Env() {
		key, _, _ := strings.Cut(want, "=")
		count := 0
		for _, kv := range env {
			if k, _, _ := strings.Cut(kv, "="); k != key {
				continue
			}
			if count++; kv != want {
				return l, "", fmt.Errorf("cache environment differs from policy: %s", key)
			}
		}
		if count != 1 {
			return l, "", fmt.Errorf("cache environment needs exactly one %s", key)
		}
	}
	c, err := openWait(*p, true, admissionWait)
	if err != nil {
		return l, "", err
	}
	defer c.close()
	admitted, err := c.admitLaunch()
	if err != nil {
		return l, "", err
	}
	if admitted.Stale {
		stale = admitted.Reason
	}
	for _, name := range p.dirs() {
		if err := c.MkdirAll(name, 0o700); err != nil {
			return l, "", err
		}
		info, err := c.Lstat(name)
		if err != nil {
			return l, "", err
		}
		if checkEntry(info, c.dev) != nil || !info.IsDir() {
			return l, "", fmt.Errorf("invalid cache directory %s", name)
		}
	}
	l, err = c.enroll()
	return l, stale, err
}

func (c *cache) enroll() (l lease, err error) {
	l = lease{p: c.p, name: randomName("active-")}
	if l.root, err = c.OpenRoot("."); err != nil {
		return lease{}, err
	}
	if l.f, err = l.root.OpenFile(l.name, os.O_CREATE|os.O_EXCL|os.O_RDWR|noFollow, 0o600); err != nil {
		return lease{}, errors.Join(err, l.root.Close())
	}
	if l.held, err = kit.AcquireHeld(l.root, l.name, l.f, kit.LockSpec{Name: "cell Go cache consumer record"}); err != nil {
		return lease{}, errors.Join(err, l.root.Remove(l.name), l.root.Close())
	}
	err = l.add(time.Now().UTC().Format(time.RFC3339Nano) + "\nholder-lock-v1\n")
	if err == nil {
		err = c.swap("enrollment", l.name)
	}
	if err != nil {
		return lease{}, errors.Join(err, l.release())
	}
	return l, nil
}

func (l *lease) add(text string) error {
	n, err := l.f.WriteAt([]byte(text), l.size)
	l.size += int64(n)
	return errors.Join(err, l.f.Sync())
}

func (l *lease) release() error { return errors.Join(l.held.Release(), l.root.Close()) }

// finish takes the record away after a program that is known to have ended with all it started.
func (l *lease) finish(ended bool) error {
	remove := func() error {
		c, err := open(l.p)
		if err != nil {
			return err
		}
		defer c.close()
		return c.Remove(l.name)
	}
	var err error
	if ended {
		if err = remove(); err == nil {
			return l.release()
		}
	}
	kept.Lock()
	defer kept.Unlock()
	kept.leases = append(kept.leases, *l)
	return err
}

// Run runs a program under the custody of the cache that its environment names, if any. Output says so when the cache was
// admitted on an old measurement. Enrolled is told how long the enrollment took and how it went.
func Run(ctx context.Context, p proctree.Launch, notices io.Writer, enrolled func(time.Duration, error)) (code int, uncertain bool, err error) {
	began := time.Now()
	l, stale, err := acquire(p.Env)
	enrolled(time.Since(began), err)
	if err != nil {
		return -1, false, err
	}
	if stale != "" {
		fmt.Fprintf(notices, "cache-enrollment: %s\n", stale)
	}
	if l.f == nil {
		return p.Run(ctx)
	}
	p.Inherit = append(slices.Clone(p.Inherit), l.f)
	p.Starting = func() error { return l.add("starting\n") }
	p.Started = append([]func(int) error{func(pid int) error {
		if pid <= 1 {
			return fmt.Errorf("invalid child pid %d", pid)
		}
		return l.add("group " + strconv.Itoa(pid) + "\n")
	}}, p.Started...)
	code, uncertain, err = p.Run(ctx)
	finished := l.finish(!uncertain)
	return code, uncertain || finished != nil, errors.Join(err, finished)
}
