// Package kit is what every desk command does around its own work: refusing with the right exit code, reading the
// roster, echoing it, honouring stop flags, metering writes, auditing and measuring. See README.md.
package kit

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	ExitOK           = 0
	ExitUsage        = 2
	ExitDisabled     = 3
	ExitRateLimited  = 4
	ExitRefused      = 5
	ExitUnverifiable = 6 // "could not check": never reported as a pass
)

// DeskError is a failure with an exit code. When a child process failed, Cmd, Stderr and ExitStatus describe it
// and the cause is left out of Error, because Msg already quotes the child.
type DeskError struct {
	Code       int
	Msg        string
	Err        error
	RetryAfter time.Duration
	Finding    *ScanFinding

	Cmd        string
	Stderr     string
	ExitStatus int

	ReadClass string // how a forge read failed
	Contended bool   // the audit lock stayed busy
}

func (e *DeskError) Error() string {
	if e.Err != nil && e.Cmd == "" {
		return fmt.Sprintf("%s: %v", e.Msg, e.Err)
	}
	return e.Msg
}

func (e *DeskError) Unwrap() error { return e.Err }
func (e *DeskError) ExitCode() int { return e.Code }

// As lets errors.As find the scan finding behind a refusal.
func (e *DeskError) As(target any) bool {
	f, ok := target.(**ScanFinding)
	if ok && e.Finding != nil {
		*f = e.Finding
		return true
	}
	return false
}

func Disabled(msg string) *DeskError { return &DeskError{Code: ExitDisabled, Msg: msg} }
func Refused(msg string) *DeskError  { return &DeskError{Code: ExitRefused, Msg: msg} }

func Refusedf(format string, a ...any) *DeskError { return Refused(fmt.Sprintf(format, a...)) }

func RefusedWithCause(msg string, err error) *DeskError {
	return &DeskError{Code: ExitRefused, Msg: msg, Err: err}
}

func RefusedFinding(msg string, f *ScanFinding) *DeskError {
	return &DeskError{Code: ExitRefused, Msg: msg, Finding: f}
}

func Unverifiable(msg string, err error) *DeskError {
	return &DeskError{Code: ExitUnverifiable, Msg: msg, Err: err}
}

func Unverifiablef(err error, format string, a ...any) *DeskError {
	return Unverifiable(fmt.Sprintf(format, a...), err)
}

func RateLimitedAfter(msg string, retryAfter time.Duration) *DeskError {
	return &DeskError{Code: ExitRateLimited, Msg: msg, RetryAfter: retryAfter}
}

func deskError(err error) *DeskError {
	var de *DeskError
	if errors.As(err, &de) {
		return de
	}
	return &DeskError{Code: ExitUnverifiable}
}

// ExitCodeOf is the exit code for err; an error nobody classified is "could not check".
func ExitCodeOf(err error) int {
	if err == nil {
		return ExitOK
	}
	if code, ok := exitOf(err); ok {
		return code
	}
	return deskError(err).Code
}

func codeIs(err error, code int) bool {
	var de *DeskError
	return errors.As(err, &de) && de.Code == code
}

func IsDisabled(err error) bool     { return codeIs(err, ExitDisabled) }
func IsRateLimited(err error) bool  { return codeIs(err, ExitRateLimited) }
func IsRefused(err error) bool      { return codeIs(err, ExitRefused) }
func IsUnverifiable(err error) bool { return codeIs(err, ExitUnverifiable) }

func RetryAfterOf(err error) time.Duration { return deskError(err).RetryAfter }
func ReadClassOf(err error) string         { return deskError(err).ReadClass }

// LockStepResult is the audit result for a failed step that may only have lost the audit lock.
func LockStepResult(err error, other string) string {
	if deskError(err).Contended {
		return ResultContended
	}
	return other
}

const traceStepCap = 200

// trace keeps the child processes this invocation ran, for DESK_TRACE diagnostics.
var trace struct {
	sync.Mutex
	set, on bool
	steps   []ToolRun
	dropped int
}

func SetTrace(on bool) {
	trace.Lock()
	defer trace.Unlock()
	trace.set, trace.on = true, on
}

func TraceEnabled() bool {
	trace.Lock()
	defer trace.Unlock()
	if !trace.set {
		trace.set = true
		trace.on = in(strings.ToLower(strings.TrimSpace(os.Getenv("DESK_TRACE"))), "1", "true", "yes", "on")
	}
	return trace.on
}

// TakeTraceFlag removes --trace from args and turns tracing on. Arguments after "--" are left alone.
func TakeTraceFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for i, a := range args {
		if a == "--" {
			return append(out, args[i:]...)
		}
		if a == "--trace" || a == "-trace" {
			SetTrace(true)
			continue
		}
		out = append(out, a)
	}
	return out
}

func traceRecord(r ToolRun) {
	if !TraceEnabled() {
		return
	}
	trace.Lock()
	defer trace.Unlock()
	trace.steps = append(trace.steps, r)
	if n := len(trace.steps) - traceStepCap; n > 0 {
		trace.steps = trace.steps[n:]
		trace.dropped += n
	}
}

// renamed is a decoder's error with the names that types had where operators have always seen them.
type renamed struct {
	error
	text string
}

func (r renamed) Error() string { return r.text }
func (r renamed) Unwrap() error { return errors.Unwrap(r.error) }

// OldNames replaces type names in a decoder's error; names are pairs of new and old.
func OldNames(err error, names ...string) error {
	if err == nil {
		return nil
	}
	return renamed{err, strings.NewReplacer(names...).Replace(err.Error())}
}

// ReportError prints err and, under DESK_TRACE, its cause chain and every child process.
func ReportError(w io.Writer, err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(w, err.Error())
	if TraceEnabled() {
		writeTrace(w, err)
	}
}

func writeTrace(w io.Writer, err error) {
	say := func(format string, a ...any) { fmt.Fprintf(w, "desk-trace: "+format+"\n", a...) }
	say("---- DESK_TRACE diagnostics ----")
	say("cause chain:")
	var child *DeskError
	depth := 0
	for e := err; e != nil && depth <= 32; e = errors.Unwrap(e) {
		depth++
		kind := fmt.Sprintf("%T", e)
		if r, ok := e.(renamed); ok {
			kind = fmt.Sprintf("%T", r.error)
		}
		// The type is printed under the package name operators have always seen.
		say("  %d. (%s) %s", depth, strings.Replace(kind, "*kit.", "*deskkit.", 1), Scrub(e.Error()))
		if depth > 32 {
			say("  … chain truncated at 32")
		}
	}
	for e := err; e != nil && child == nil; e = errors.Unwrap(e) {
		if de, ok := e.(*DeskError); ok && de.Cmd != "" {
			child = de
		}
	}
	if child != nil {
		say("failing command: %s", child.Cmd)
		if child.ExitStatus != 0 {
			say("child exit status: %d", child.ExitStatus)
		}
		if child.Stderr != "" {
			say("child stderr (full):")
			for _, line := range strings.Split(child.Stderr, "\n") {
				say("  | %s", line)
			}
		}
	}
	trace.Lock()
	defer trace.Unlock()
	switch {
	case len(trace.steps) == 0:
		say("child processes: none recorded (no subprocess ran through the shared runner)")
	case trace.dropped > 0:
		say("child processes (%d shown, %d older entries dropped):", len(trace.steps), trace.dropped)
	default:
		say("child processes (%d):", len(trace.steps))
	}
	for i, s := range trace.steps {
		where := ""
		if s.Dir != "" {
			where = " [dir " + Scrub(s.Dir) + "]"
		}
		say("  [%d] exit %d in %s%s — %s", i+1, s.ExitCode, s.Elapsed.Round(time.Millisecond), where, s.CommandLine())
		if s.Failed() {
			for _, line := range strings.Split(s.SaidAll(), "\n") {
				say("      | %s", line)
			}
		}
	}
}

// PrintError prints the message alone, for the commands that never honoured DESK_TRACE.
func PrintError(w io.Writer, err error) { fmt.Fprintln(w, err.Error()) }
