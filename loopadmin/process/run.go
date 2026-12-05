// Package process is loopadmin's one process runner. It executes a single
// harness invocation and cleans up its owned process group/job before another
// turn can start. It is process supervision, not a sandbox against a hostile
// harness escaping its group or delegating work to an unrelated pre-existing
// service.
//
// Launch admission (for the desk: Go-cache custody and its enrollment
// telemetry) is supplied by the caller as a Custody. Every public launch route
// passes through that one admission boundary; a Runner without custody refuses
// to launch.
package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

const pipeWait = 500 * time.Millisecond
const cleanupWait = 2 * time.Second

type processTree interface {
	started(*os.Process) error
	kill(*os.Process) error
	empty(*os.Process) (bool, error)
	close() error
}

// Custody admits one launch before its child starts. Admit sees the child's
// exact environment. A refusal (non-nil error) means no process is started.
// An accepted launch must return a non-nil Admission (ErrNoAdmission otherwise).
type Custody interface {
	Admit(env []string) (Admission, error)
}

// Admission is one admitted launch. Finish is called exactly once after the
// child and its tree are handled; clean is false when cleanup could not be
// proved, so the custodian must keep its dirty ownership state. A Finish
// error makes the launch result uncertain.
type Admission interface {
	Finish(clean bool) error
}

// Inheritor is an Admission whose open files the child must inherit. They are
// passed as the child's extra descriptors (fd 3 onward), without close-on-exec,
// so every descendant that does not close them shares them too. A custodian
// uses this to hand the child a held lock: the lock then outlives the
// supervisor for as long as any process that kept the descriptor is alive. A
// descendant spawned with only stdio (Python subprocess, Node/Bun
// child_process defaults) or one that closes its descriptors never holds it;
// a Starter learns the process group that still contains such a descendant.
type Inheritor interface {
	Inherit() []*os.File
}

// Starter is an Admission that records where its child runs. Starting is
// called before the child starts, and Started with the started child's pid,
// which on unix is also the id of the process group the runner starts it in
// (every descendant stays in that group unless it leaves it). An error from
// Starting refuses the launch before anything runs; one from Started aborts
// it by killing the child's tree, as an observer's error does.
type Starter interface {
	Starting() error
	Started(pid int) error
}

// admitted wraps a containment setup with what the admission asks of the
// launch: the files the child inherits (Inheritor) and the start record
// (Starter). An admission that asks neither leaves setup unchanged.
func admitted(a Admission, setup func(*exec.Cmd) (processTree, error)) func(*exec.Cmd) (processTree, error) {
	setup = inheriting(inherited(a), setup)
	s, ok := a.(Starter)
	if !ok {
		return setup
	}
	return func(cmd *exec.Cmd) (processTree, error) {
		tree, err := setup(cmd)
		if err != nil {
			return nil, err
		}
		if err = s.Starting(); err != nil {
			return nil, errors.Join(err, tree.close())
		}
		return startedTree{tree, s}, nil
	}
}

// startedTree reports the started child to its Starter once the containment
// itself has taken the child.
type startedTree struct {
	processTree
	s Starter
}

func (t startedTree) started(p *os.Process) error {
	if err := t.processTree.started(p); err != nil {
		return err
	}
	return t.s.Started(p.Pid)
}

// inherited returns the files an admission asks the child to inherit, or nil.
func inherited(a Admission) []*os.File {
	if i, ok := a.(Inheritor); ok {
		return i.Inherit()
	}
	return nil
}

// inheriting wraps a containment setup so the child inherits files. With no
// files it returns setup unchanged, so a launch without them is exactly as
// before (and Windows, which has no extra descriptors, is never asked).
func inheriting(files []*os.File, setup func(*exec.Cmd) (processTree, error)) func(*exec.Cmd) (processTree, error) {
	if len(files) == 0 {
		return setup
	}
	return func(cmd *exec.Cmd) (processTree, error) {
		cmd.ExtraFiles = append(append([]*os.File{}, cmd.ExtraFiles...), files...)
		return setup(cmd)
	}
}

// Runner launches processes under one Custody.
type Runner struct {
	custody Custody
}

// ErrNoCustody is returned when a launch is attempted without a launch
// custodian. It is a refusal before launch, never an uncertain result.
var ErrNoCustody = errors.New("process launch requires a launch custodian")

// ErrNoAdmission is returned when a custodian admits a launch without an
// Admission to finish. Finish is owed exactly once per launch, so a nil
// Admission is a custodian contract error and nothing is started. A custodian
// with nothing to record returns a no-op Admission, never nil.
var ErrNoAdmission = errors.New("launch custodian admitted without an admission to finish")

// New returns a Runner bound to custody. A nil custody is refused.
func New(custody Custody) (*Runner, error) {
	if custody == nil {
		return nil, ErrNoCustody
	}
	return &Runner{custody: custody}, nil
}

// Run preserves argv, env and dir, supplies EOF on stdin, and never invokes a
// shell. A nil env is an empty environment, not permission to inherit secrets.
// Cancellation kills the owned tree and Wait reaps the direct child. Descendants
// are also cleaned after normal child exit. Output writers must not block forever.
// A true uncertain means cleanup could not be proved; callers must retain their
// dirty ownership state and refuse further turns. Windows needs native runtime
// verification in addition to cross-compilation.
func (r *Runner) Run(ctx context.Context, argv, env []string, dir string, stdout, stderr io.Writer) (exitCode int, uncertain bool, err error) {
	return r.withCustody(env, func(a Admission) (int, bool, error) {
		return run(ctx, argv, env, dir, stdout, stderr, admitted(a, newProcessTree))
	})
}

// RunInteractive preserves stdin and terminal foreground ownership in addition
// to Run's containment guarantees. It imposes no execution deadline.
func (r *Runner) RunInteractive(ctx context.Context, argv, env []string, dir string, stdin *os.File, stdout, stderr io.Writer) (int, bool, error) {
	return r.withCustody(env, func(a Admission) (int, bool, error) {
		return run(ctx, argv, env, dir, stdout, stderr, admitted(a, func(cmd *exec.Cmd) (processTree, error) {
			if stdin != nil {
				cmd.Stdin = stdin
			}
			return newInteractiveProcessTree(cmd)
		}))
	})
}

// RunInteractiveObserved enrolls a child before accepting its completion.
func (r *Runner) RunInteractiveObserved(ctx context.Context, argv, env []string, dir string, stdin *os.File, stdout, stderr io.Writer, started func(int) error) (int, bool, error) {
	return r.RunInteractive(observeLaunch(ctx, started), argv, env, dir, stdin, stdout, stderr)
}

// RunObserved goes through Run's public custody boundary. Observation must never
// create a second route around launch admission or cache ownership.
func (r *Runner) RunObserved(ctx context.Context, argv, env []string, dir string, stdout, stderr io.Writer, started func(int) error) (int, bool, error) {
	return r.Run(observeLaunch(ctx, started), argv, env, dir, stdout, stderr)
}

type observerKey struct{}

func observeLaunch(ctx context.Context, started func(int) error) context.Context {
	if ctx == nil || started == nil {
		return ctx
	}
	return context.WithValue(ctx, observerKey{}, started)
}

// One custody boundary covers cadence, interactive and detached tmux wrappers.
// A crash or uncertain child cleanup leaves the custodian's dirty record.
func (r *Runner) withCustody(env []string, child func(Admission) (int, bool, error)) (int, bool, error) {
	if r == nil || r.custody == nil {
		return -1, false, ErrNoCustody
	}
	admission, err := r.custody.Admit(env)
	if err != nil {
		return -1, false, err
	}
	if admission == nil {
		return -1, false, ErrNoAdmission
	}
	code, uncertain, err := child(admission)
	finishErr := admission.Finish(!uncertain)
	return code, uncertain || finishErr != nil, errors.Join(err, finishErr)
}

func run(ctx context.Context, argv, env []string, dir string, stdout, stderr io.Writer, setup func(*exec.Cmd) (processTree, error)) (int, bool, error) {
	var started func(int) error
	if ctx != nil {
		started, _ = ctx.Value(observerKey{}).(func(int) error)
	}
	return runObserved(ctx, argv, env, dir, stdout, stderr, setup, started)
}

func runObserved(ctx context.Context, argv, env []string, dir string, stdout, stderr io.Writer, setup func(*exec.Cmd) (processTree, error), started func(int) error) (int, bool, error) {
	if ctx == nil || len(argv) == 0 || argv[0] == "" {
		return -1, false, errors.New("process launch requires a context and executable")
	}
	if err := ctx.Err(); err != nil {
		return -1, false, err
	}
	commandContext, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(commandContext, argv[0], argv[1:]...)
	cmd.Env = append([]string{}, env...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stdout, stderr
	cmd.WaitDelay = pipeWait
	tree, err := setup(cmd)
	if err != nil {
		return -1, false, fmt.Errorf("prepare process containment: %w", err)
	}
	// On Windows the child starts suspended. A context cancellation cannot race
	// job assignment/resume; its callback waits for the enrollment result.
	ready := make(chan struct{})
	cmd.Cancel = func() error {
		<-ready
		return tree.kill(cmd.Process)
	}
	if err := cmd.Start(); err != nil {
		close(ready)
		return -1, false, errors.Join(err, tree.close())
	}
	startErr := tree.started(cmd.Process)
	if startErr == nil && started != nil {
		startErr = started(cmd.Process.Pid)
	}
	close(ready)
	var abortErr error
	if startErr != nil {
		abortErr = tree.kill(cmd.Process)
		cancel()
	}
	// If termination is denied, os/exec cannot promise Process.Wait finishes.
	// Keep its reaper alive, but stop this supervisor with an uncertain result
	// rather than wedging the caller or pretending another turn is safe.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-waited:
	case <-commandContext.Done():
		timer := time.NewTimer(pipeWait + cleanupWait)
		defer timer.Stop()
		select {
		case waitErr = <-waited:
		case <-timer.C:
			return -1, true, errors.Join(startErr, abortErr, ctx.Err(), errors.New("direct child could not be reaped after cancellation"), tree.close())
		}
	}
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	// WaitDelay bounds pipes inherited by grandchildren; cleanup is necessary
	// even when the direct child succeeded and no deadline was reached.
	cleanErr := cleanup(tree, cmd.Process)
	closeErr := tree.close()
	uncertain := abortErr != nil || cleanErr != nil || closeErr != nil
	return code, uncertain, errors.Join(startErr, abortErr, waitErr, ctx.Err(), cleanErr, closeErr)
}

func cleanup(tree processTree, process *os.Process) error {
	killErr := tree.kill(process)
	until := time.Now().Add(cleanupWait)
	for {
		empty, err := tree.empty(process)
		if err == nil && empty && killErr == nil {
			return nil
		}
		if !time.Now().Before(until) {
			if err != nil {
				return errors.Join(killErr, fmt.Errorf("cannot verify process-tree cleanup: %w", err))
			}
			return errors.Join(killErr, errors.New("process-tree cleanup not confirmed within its bound"))
		}
		time.Sleep(10 * time.Millisecond)
		// Teardown can transiently reject a signal or observation (EPERM was
		// observed on Darwin). Retry within the same cleanup bound;
		// never turn a denied signal or observation into evidence of emptiness.
		if killErr != nil {
			killErr = tree.kill(process)
		}
	}
}
