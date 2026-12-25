package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// systemDirs are what a check may see of the host besides its own files and Spec.ReadOnly.
var systemDirs = [...]string{"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/etc", "/opt", "/nix", "/dev"}

// maxOutput bounds one stream of one check. A check that writes more is stopped and
// answers nothing, so a matcher never judges output it saw only part of.
const maxOutput = 32 << 20

// Sandbox is a place a check can run. Exec never retries anywhere else: a sandbox that
// cannot be entered blocks the check.
type Sandbox interface {
	Name() string // recorded on every result
	Traits() Traits
	Ready(context.Context) error
	Exec(context.Context, Spec) Outcome
}

type Traits struct {
	Offline  bool // nothing off the machine is reachable; required for class ci
	OwnTools bool // brings its own PATH, so the host's is not passed in
	Layers   bool // can show Mount.Seed
	OwnRoot  bool // shows directories where Mount.At says; otherwise At must equal Host
}

// Spec is one process to run. In a sandbox with its own root it can write only to Mounts
// that say so. Dir and Env speak of places inside.
type Spec struct {
	Argv   []string
	Env    []string
	Dir    string
	Mounts []Mount
}

// Mount shows a host directory to the check. Mounts are made in order.
type Mount struct {
	Host, At string
	Write    bool
	Seed     string // read-only starting content, used where the sandbox can layer directories
}

// Outcome is what was observed. Blocked means no verdict may be drawn from the rest.
type Outcome struct {
	Exit           int
	Stdout, Stderr []byte
	Blocked        *fact.Blocker
}

func (o Outcome) both() []byte {
	return append(append(make([]byte, 0, len(o.Stdout)+len(o.Stderr)), o.Stdout...), o.Stderr...)
}

// Digest is reproducible by hand: sha256 of stdout followed by stderr.
func (o Outcome) Digest() string {
	h := sha256.New()
	h.Write(o.Stdout)
	h.Write(o.Stderr)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func environment(format string, a ...any) *fact.Blocker {
	return &fact.Blocker{Kind: BlockEnvironment, Ref: fmt.Sprintf(format, a...)}
}

// capped collects one stream and calls full once when the limit is passed.
type capped struct {
	buf  bytes.Buffer
	over atomic.Bool
	full func()
}

func (c *capped) Write(p []byte) (int, error) {
	if c.over.Load() {
		return len(p), nil
	}
	if c.buf.Len()+len(p) > maxOutput {
		c.over.Store(true)
		c.full()
		return len(p), nil
	}
	return c.buf.Write(p)
}

// proc is a started-and-awaited command with the shared limits. stop asks the whole
// process tree to end; it must also work after the direct child has gone.
type proc struct {
	cmd  *exec.Cmd
	stop func()
	// after runs once the process is gone, whatever happened.
	after func()
}

// run waits for the process, bounded by ctx and by maxOutput.
func (p proc) run(ctx context.Context) Outcome {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if p.after != nil {
		defer p.after()
	}
	tooBig := errors.New("output limit")
	out := &capped{full: func() { cancel(tooBig) }}
	errs := &capped{full: func() { cancel(tooBig) }}
	p.cmd.Stdout, p.cmd.Stderr = io.Writer(out), io.Writer(errs)
	// A leftover process that holds the pipes must not hold the runner.
	p.cmd.WaitDelay = 5 * time.Second
	if err := p.cmd.Start(); err != nil {
		return Outcome{Exit: -1, Blocked: environment("could not start the sandbox: %v", err)}
	}
	unhook := context.AfterFunc(ctx, p.stop)
	err := p.cmd.Wait()
	unhook()
	res := Outcome{Exit: p.cmd.ProcessState.ExitCode(), Stdout: out.buf.Bytes(), Stderr: errs.buf.Bytes()}
	var exit *exec.ExitError
	switch cause := context.Cause(ctx); {
	case out.over.Load() || errs.over.Load():
		res.Blocked = environment("wrote more than %d MiB to one stream", maxOutput>>20)
	case errors.Is(cause, context.DeadlineExceeded):
		res.Blocked = environment("timed out")
	case cause != nil:
		res.Blocked = environment("the run was stopped")
	case err != nil && !errors.As(err, &exit):
		res.Blocked = environment("lost the check's output: %v", err)
	case err != nil && res.Exit < 0:
		res.Exit = signalExit(p.cmd.ProcessState.Sys())
	}
	if res.Blocked != nil {
		res.Exit = -1
	}
	return res
}

func signalExit(sys any) int {
	if ws, ok := sys.(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return -1
}

// None runs on the host itself, with the host's network. It gives a check a clean
// environment and ends everything it started; it does not contain it.
type None struct{}

func (None) Name() string                             { return "none" }
func (None) Traits() Traits                           { return Traits{} }
func (None) Ready(context.Context) error              { return nil }
func (None) Exec(ctx context.Context, s Spec) Outcome { return execReaped(ctx, s, false) }

// Sealed is for a runner that is itself inside a container started with no network. It
// proves that before every check instead of believing it. Image is the digest the host says
// the container was started from.
type Sealed struct{ Image string }

func (s Sealed) Name() string { return "sealed:" + s.Image }
func (Sealed) Traits() Traits { return Traits{Offline: true} }
func (s Sealed) Ready(context.Context) error {
	return digestRef(s.Image)
}
func (Sealed) Exec(ctx context.Context, s Spec) Outcome { return execReaped(ctx, s, true) }
