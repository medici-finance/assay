package board

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// The program that runs a view may time its parts. Both hooks may be unset.
var (
	Stage     func(name string)               // the lint and the board: a stage ends when the next one starts, "" ends the last
	Span      func(name string) (stop func()) // a part of any command; the one it lies in stands still meanwhile
	PerfFlags func() []string                 // what a deskread run is told of the measurement; nil when nothing is measured
)

var requests atomic.Int64

func countRequest() { requests.Add(1) }

// Requests is how many times this process has asked a forge.
func Requests() int64 { return requests.Load() }

func stage(name string) {
	if Stage != nil {
		Stage(name)
	}
}

func clocked(name string) (stop func()) {
	if Span == nil {
		return func() {}
	}
	return Span(name)
}

// deskreadMeasures is whether the deskread on the path knows the flags that name the work a run is for.
var deskreadMeasures = sync.OnceValue(func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "deskread", "--help")
	cmd.Env, cmd.WaitDelay = []string{}, time.Second
	help, _ := cmd.CombinedOutput()
	for _, name := range []string{"profile", "session-id", "agent-id", "parent-agent-id", "parent-invocation-id", "role", "work"} {
		if !bytes.Contains(help, []byte("--perf-"+name)) {
			return false
		}
	}
	return true
})

func runDeskread(verb string, args ...string) ([]byte, error) {
	if os.Getenv("ASSAY_TELEMETRY") == "1" && PerfFlags != nil {
		if flags := PerfFlags(); deskreadMeasures() {
			args = append(flags, args...)
		}
	}
	defer clocked("deskread")()
	return exec.Command("deskread", append([]string{verb}, args...)...).Output()
}
