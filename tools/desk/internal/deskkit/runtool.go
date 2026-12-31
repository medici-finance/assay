package deskkit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// runtool.go — the ONE subprocess runner the desk tools shell out through.
//
// WHY IT IS SHARED. Three commands had grown their own runner (deskdispatch's runCmd,
// deskwt's runGitStreams, deskfile's runCmd), each capturing the child's stderr and each
// deciding independently how much of it survived into the error the operator finally reads.
// They diverged in exactly the way that matters: one forwarded the child's message whole,
// one reduced it to its FIRST line — which, for a desk tool, is the `assay-config:` echo and
// never the tool's own message — and one dropped it entirely. The operator-visible result
// was the same in all three cases: a bare "exit status 6" with the diagnosis one process
// away, and a bisect by hand re-running the child to see what it had already said.
//
// So the capture, the exit-code recovery, the preamble strip and the message shape live
// here, once. A caller states its own CONTEXT sentence and its own verdict (refused vs
// unverifiable, which stays the caller's decision — see ToolRun.Fail); everything about how
// the child's own words reach the message is this file's business.
//
// The runner does not decide exit codes and does not soften refusals: a child that said no
// still said no. It only makes sure that what it said is legible.

// ToolCall describes one child process to run.
type ToolCall struct {
	// Context optionally carries the caller's immutable performance context.
	Context context.Context
	// Name and Args are the argv, ALWAYS as an explicit slice of literal verbs plus
	// already-validated values — never a shell string. The runner never interposes a shell,
	// so no value in Args can be re-read as an option by anything but the child itself.
	Name string
	Args []string
	// Dir is the working directory; empty inherits the parent's.
	Dir string
	// Stdin, when not empty, is the child's standard input: a list too long for an argv.
	Stdin string
	// Env, when non-nil, REPLACES the child's environment (the os/exec contract). A caller
	// that means to add one variable passes append(os.Environ(), "K=V"). Either way Run sets
	// ASSAY_CONFIG_ECHO=full in it (UnsurfacedEchoEnv).
	Env []string
	// Start is the command constructor. Nil means exec.Command. It exists so a package that
	// already owns a recording seam (`var execCommand = exec.Command`, which its tests wrap
	// to assert on the real constructed argv) keeps that seam while delegating the capture
	// here: the runner is shared WITHOUT any package having to give up its own argv
	// assertions.
	Start func(name string, args ...string) *exec.Cmd
}

// ToolRun is the outcome of one child process: what it printed, what it exited with, and
// how long it took. Every field is populated on both the success and the failure path — a
// trace of a SUCCESSFUL step is as much of the diagnosis as the failing one.
type ToolRun struct {
	Name     string
	Args     []string
	Dir      string
	Stdout   string
	Stderr   string
	ExitCode int
	Elapsed  time.Duration
	// Err is the raw os/exec error: nil on success, an *exec.ExitError for a child that ran
	// and exited non-zero, and something else entirely for a child that could not be
	// started. The distinction is preserved rather than flattened, because "the tool did not
	// run" and "the tool said no" are different answers and only one of them is a decision.
	Err error
}

// Run executes c and captures both streams. It never returns an error of its own: a failure
// is a field of the result, so a caller cannot accidentally drop the captured stderr by
// checking only the error.
func Run(c ToolCall) ToolRun {
	start := c.Start
	if start == nil {
		start = exec.Command
	}
	cmd := start(c.Name, c.Args...)
	if c.Dir != "" {
		cmd.Dir = c.Dir
	}
	if c.Stdin != "" {
		cmd.Stdin = strings.NewReader(c.Stdin)
	}
	// The child's stderr is captured and its echo stripped as preamble (ToolMessage), so the
	// child must not record a config digest nobody saw: it gets the stateless full echo.
	env := c.Env
	if env == nil {
		env = cmd.Env
	}
	if env == nil {
		env = os.Environ()
	}
	resolvedContext := false
	if c.Context != nil {
		if pc, ok := PerfContext(c.Context); ok {
			env = PerfContextEnv(env, pc, true)
			resolvedContext = true
		}
	}
	if !resolvedContext {
		env = unknownPerfParentEnv(env)
	}
	cmd.Env = UnsurfacedEchoEnv(env)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	began := time.Now()
	err := RunProcess(cmd)
	r := ToolRun{
		Name:     c.Name,
		Args:     append([]string(nil), c.Args...),
		Dir:      c.Dir,
		Stdout:   strings.TrimSpace(out.String()),
		Stderr:   strings.TrimSpace(errb.String()),
		ExitCode: ExitStatusOf(err),
		Elapsed:  time.Since(began),
		Err:      err,
	}
	traceRecord(r)
	return r
}

// RunProcess observes a child without changing os/exec stream, environment,
// cancellation or error semantics. Callers needing raw streams use this instead
// of Run; Run itself delegates here, so each attempt is counted exactly once.
func RunProcess(cmd *exec.Cmd) error {
	began := time.Now()
	defer func() { perfCountChild(time.Since(began)) }()
	return cmd.Run()
}

// OutputProcess preserves Output's bytes and *exec.ExitError (including Stderr).
func OutputProcess(cmd *exec.Cmd) ([]byte, error) {
	began := time.Now()
	defer func() { perfCountChild(time.Since(began)) }()
	return cmd.Output()
}

// ExitStatusOf recovers a child process's exit status so a wrapped tool's own deskkit exit
// contract (5 = it refused, 6 = it could not establish something) passes THROUGH the wrapper
// rather than being flattened into one generic failure.
//
// A process that did not exit with a status at all — it could not be started, or was
// signalled — is ExitUnverifiable, never ExitRefused.
func ExitStatusOf(err error) int {
	if err == nil {
		return ExitOK
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return ExitUnverifiable
}

// Failed reports whether the child did not exit 0.
func (r ToolRun) Failed() bool { return r.Err != nil }

// CommandLine renders the argv AS EXECUTED — the exact spelling an operator can paste to
// reproduce the step — scrubbed of credentials. Arguments carrying whitespace are quoted so
// the rendering is unambiguous; it is a faithful transcript, not a shell-escaped one, and it
// is never re-parsed by anything.
func (r ToolRun) CommandLine() string {
	parts := make([]string, 0, len(r.Args)+1)
	parts = append(parts, r.Name)
	for _, a := range r.Args {
		if a == "" || strings.ContainsAny(a, " \t\"'") {
			parts = append(parts, fmt.Sprintf("%q", a))
		} else {
			parts = append(parts, a)
		}
	}
	return Scrub(strings.Join(parts, " "))
}

// ToolMessage is what a wrapped desk tool actually SAID, kept whole.
//
// Every desk tool opens its stderr with the effective-config echo (`assay-config: …` — one
// digest line by default, the full block when configecho.go's conditions call for it) and,
// on an unpinned build, the drift warning. A report that shows only the FIRST stderr line
// therefore shows the config echo and never the tool's own message — which is how a
// stale-branch collision reached an operator as "worktree-create failed (assay-config: …)"
// and cost several claim-acquire/steal cycles chasing a phantom claim problem.
//
// So: drop the known preamble lines and return the REST verbatim, every line of it. The
// `assay-config: REFUSED —` line is deliberately NOT preamble: when the roster is what
// refused, it is the message. An empty remainder renders as "(no output)" so a report can
// never read as though a tool said something it did not.
func ToolMessage(stderr string) string {
	var kept []string
	for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "assay-config: ") && !strings.HasPrefix(t, "assay-config: REFUSED") {
			continue
		}
		if strings.HasPrefix(t, "desk-tools WARNING: running UNPINNED") {
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) == 0 {
		return "(no output)"
	}
	return strings.Join(kept, "\n")
}

// SaidAll is every line the child said on stderr that is the child's OWN message — preamble
// stripped, control sequences stripped, credentials redacted. It falls back to stdout when
// stderr carried nothing but preamble, because a tool that reports on stdout (the claim
// tool's dedup lines are one) has still said something.
func (r ToolRun) SaidAll() string {
	msg := ToolMessage(r.Stderr)
	if msg == "(no output)" && strings.TrimSpace(r.Stdout) != "" {
		msg = strings.TrimSpace(r.Stdout)
	}
	return Scrub(msg)
}

// Said is the FIRST line of SaidAll — the one-line form a single-line refusal message ends
// on. The rest of the message is never lost: it is carried on the DeskError's Stderr field
// and printed in full under DESK_TRACE.
//
// git is the exception: its message is EVERY line of SaidAll, joined onto one line with
// " | ". git prints progress on stderr ahead of its diagnosis — `Preparing worktree
// (checking out '<branch>')`, `branch '<b>' set up to track '<u>'.`, `Cloning into '<dir>'...`
// — so its first line is often not the reason it failed. Cut to that line, a failed
// `git worktree add` reached the operator as "git said: Preparing worktree (…)", without the
// `fatal:` line that names the cause (#6115). A desk tool's own first line is still its
// message (ToolMessage strips the preamble ahead of it), so other children keep the short form.
func (r ToolRun) Said() string {
	msg := r.SaidAll()
	if !strings.Contains(msg, "\n") {
		return msg
	}
	if isGitTool(r.Name) {
		lines := strings.Split(msg, "\n")
		kept := lines[:0]
		for _, l := range lines {
			if t := strings.TrimSpace(l); t != "" {
				kept = append(kept, t)
			}
		}
		return strings.Join(kept, " | ")
	}
	return strings.TrimSpace(msg[:strings.IndexByte(msg, '\n')])
}

// isGitTool reports whether a ToolCall name is git, by bare name or by path, with or
// without the Windows .exe suffix.
func isGitTool(name string) bool {
	base := name
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(base), ".exe") == "git"
}

// Fail builds the DeskError for a failed run: the caller's context sentence, then the
// child's own first line (for git, every line — see Said), in the fixed shape
//
//	<context> — <tool> said: <first stderr line>
//
// The VERDICT stays the caller's: code is whatever the caller decided this failure means
// (typically ExitRefused when the child's own exit code says it refused, ExitUnverifiable
// otherwise — see ExitStatusOf). The runner never upgrades or downgrades a refusal.
//
// The full stderr, the command line as executed and the child's exit status ride along on
// the error's Stderr / Cmd / ExitStatus fields for DESK_TRACE to print, and the raw exec
// error stays the Cause so errors.Is / errors.As still reach *exec.ExitError.
func (r ToolRun) Fail(code int, format string, a ...any) *DeskError {
	return r.FailVerbatim(code, fmt.Sprintf(format, a...)+" — "+r.Name+" said: "+r.Said())
}

// FailVerbatim is Fail for a call site that has already composed the WHOLE message,
// including the child's own words in a shape of its own.
//
// Some steps say more than "<tool> said: <line>" can carry — the worktree-create step
// forwards deskwt's message in full and then explains what a branch collision usually MEANS
// (the brief is already delivered, look for a merged PR) rather than sending the operator to
// repair a tree. Appending a second copy of the first stderr line to that would be noise, so
// this constructor takes the message exactly as given and attaches only the out-of-band
// detail DESK_TRACE prints. Same verdict rule as Fail: code is the caller's.
//
// msg is Scrubbed before it becomes DeskError.Msg. Fail's one-line message is already safe
// by construction — it is built from Said(), which is Scrub(ToolMessage(...)) — but a
// FailVerbatim caller composes msg itself, often by splicing in a tool's raw stderr (via
// ToolMessage, not SaidAll), and Error() renders Msg UNCONDITIONALLY, whether DESK_TRACE is
// on or off. A caller that forgets to scrub its own composition would otherwise put an
// unredacted credential on the one line every operator and transcript reads. Scrubbing here,
// at the single point every FailVerbatim message passes through on its way into the error, is
// the choke point: it holds regardless of what a caller — this one or a future one — hands in.
func (r ToolRun) FailVerbatim(code int, msg string) *DeskError {
	return &DeskError{
		Code:       code,
		Msg:        Scrub(msg),
		Err:        r.Err,
		Cmd:        r.CommandLine(),
		Stderr:     r.SaidAll(),
		ExitStatus: r.ExitCode,
	}
}
