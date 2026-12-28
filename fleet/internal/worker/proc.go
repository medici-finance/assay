package worker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/pgroup"
)

const (
	captureLimit = 8 << 20
	longWord     = 4 << 10 // longer than any token
)

// capture hashes everything written to it and keeps the last captureLimit bytes.
type capture struct {
	sum  hash.Hash
	buf  []byte
	lost bool
}

func (c *capture) Write(p []byte) (int, error) {
	c.sum.Write(p)
	c.buf = append(c.buf, p...)
	if len(c.buf) > 2*captureLimit {
		c.trim()
	}
	return len(p), nil
}

func (c *capture) trim() {
	if n := len(c.buf) - captureLimit; n > 0 {
		// The word that the cut went through is dropped: the rest of a secret cannot be told from other text.
		if i := bytes.IndexAny(c.buf[n:n+longWord], " \t\r\n"); i >= 0 {
			n += i + 1
		} else {
			n += longWord
		}
		c.buf, c.lost = append([]byte(nil), c.buf[n:]...), true
	}
}

// stream is one pipe out of a child and where its bytes go.
type stream struct {
	r, w *os.File
	to   []*capture
	live io.Writer
}

func (s *stream) copy(mu *sync.Mutex) {
	buf := make([]byte, 32<<10)
	for {
		n, err := s.r.Read(buf)
		mu.Lock()
		for _, c := range s.to {
			_, _ = c.Write(buf[:n])
		}
		if s.live != nil && n > 0 {
			_, _ = s.live.Write(buf[:n])
		}
		mu.Unlock()
		if err != nil {
			return
		}
	}
}

type command struct {
	dir     string
	env     []string
	stdin   io.Reader
	timeout time.Duration
	argv    []string
	apart   bool      // keep stdout and stderr apart too
	live    io.Writer // also gets the output as it comes, nil for none
}

type ran struct {
	exit     int
	timedOut bool
	output   []byte // stdout and stderr, interleaved
	stdout   []byte // the same apart, only when the command asked for it
	stderr   []byte
	complete bool   // output is everything, not just the tail
	sha      string // of everything
}

// procs starts every child of the worker and can kill all of them at once.
type procs struct {
	mu     sync.Mutex
	live   map[int]bool // process-group leaders started here and not yet waited for
	closed bool
}

var errKilled = errors.New("worker is shutting down")

// run starts one command in its own process group and waits for it. When it ends, whatever it left
// running is killed too. The error is non-nil only when no answer about the command itself exists.
func (p *procs) run(ctx context.Context, c command) (ran, error) {
	out := &capture{sum: sha256.New()}
	streams := []*stream{{to: []*capture{out}}}
	if c.apart {
		streams = []*stream{{to: []*capture{out, {sum: sha256.New()}}}, {to: []*capture{out, {sum: sha256.New()}}}}
	}
	var err error
	for _, s := range streams {
		s.live = c.live
		if s.r, s.w, err = os.Pipe(); err != nil {
			return ran{}, err
		}
		defer func() { _ = s.r.Close(); _ = s.w.Close() }()
	}
	closeAll := func() {
		for _, s := range streams {
			_ = s.w.Close()
		}
	}
	cmd := exec.Command(c.argv[0], c.argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = c.dir, c.env, c.stdin, streams[0].w, streams[len(streams)-1].w
	cmd.SysProcAttr = pgroup.Own()
	cmd.WaitDelay = time.Second // the stdin copy must not outlive the child

	p.mu.Lock()
	if p.closed || ctx.Err() != nil {
		p.mu.Unlock()
		return ran{}, errKilled
	}
	err = cmd.Start()
	if err == nil {
		p.live[cmd.Process.Pid] = true
	}
	p.mu.Unlock()
	closeAll()
	if err != nil {
		return ran{}, err
	}
	pid := cmd.Process.Pid

	read := make(chan struct{})
	go func() {
		var each sync.WaitGroup
		var one sync.Mutex // out takes from both
		for _, s := range streams {
			each.Go(func() { s.copy(&one) })
		}
		each.Wait()
		close(read)
	}()
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()

	var timeout <-chan time.Time
	if c.timeout > 0 {
		t := time.NewTimer(c.timeout)
		defer t.Stop()
		timeout = t.C
	}
	res := ran{}
	select {
	case <-exited:
	case <-timeout:
		res.timedOut = true
	case <-ctx.Done():
	}
	_ = pgroup.Kill(pid)
	<-exited
	p.mu.Lock()
	delete(p.live, pid)
	p.mu.Unlock()
	p.sweep(5*time.Second, false)
	select {
	case <-read:
	case <-time.After(2 * time.Second): // something out of reach still holds the pipe
		for _, s := range streams {
			_ = s.r.Close()
		}
		<-read
	}
	if ctx.Err() != nil {
		return ran{}, errKilled
	}
	out.trim()
	res.exit, res.output, res.complete = cmd.ProcessState.ExitCode(), out.buf, !out.lost
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		res.exit = 128 + int(ws.Signal())
	}
	if c.apart {
		a, b := streams[0].to[1], streams[1].to[1]
		a.trim()
		b.trim()
		res.stdout, res.stderr = a.buf, b.buf
	}
	res.sha = hex.EncodeToString(out.sum.Sum(nil))
	return res, nil
}

// sweep kills descendants, wherever they moved themselves, until none is left or the time is up.
// Unless all is set, those that belong to a command still running are left alone. It reports whether none is left.
func (p *procs) sweep(limit time.Duration, all bool) bool {
	for end := time.Now().Add(limit); ; time.Sleep(5 * time.Millisecond) {
		// The lock is held so that no new command can start between the listing and the kill.
		p.mu.Lock()
		skip := p.live
		if all {
			skip = nil
		}
		if os.Getpid() == 1 && (all || len(p.live) == 0) {
			killPod() // the whole pod at once: no fork can slip through
		}
		running := false
		for _, d := range descendants(skip) {
			if !d.zombie {
				running = true
				kill(d.pid)
			} else if d.ppid == os.Getpid() && !p.live[d.pid] { // an orphan: nobody else waits for it
				reap(d.pid)
			}
		}
		p.mu.Unlock()
		if !running || time.Now().After(end) {
			return !running
		}
	}
}

// reap waits for orphans while commands run, as an init does. Otherwise a program that waits for a process it
// no longer owns to be gone would wait for ever: the dead process keeps its number until this worker takes it.
func (p *procs) reap(ctx context.Context) {
	for t := time.NewTicker(20 * time.Millisecond); ; {
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		p.mu.Lock() // a child that was just started is in live before it can be seen here
		for pid := deadChild(); pid > 0 && !p.live[pid]; pid = deadChild() {
			reap(pid)
		}
		p.mu.Unlock()
	}
}

// killAll ends every descendant and refuses new ones.
func (p *procs) killAll() {
	p.mu.Lock()
	p.closed = true
	for pid := range p.live {
		_ = pgroup.Kill(pid)
	}
	p.mu.Unlock()
	p.sweep(api.KillTime, true)
}
