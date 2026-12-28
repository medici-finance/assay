//go:build unix

package pgroup

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

// Git starts other programs, and it is those that hold the locks: each of them is asked to end and has time to tidy up.
func TestAllOfTheGroupIsAskedToEndFirst(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	out := &told{when: "up\n", do: cancel}
	cmd := exec.CommandContext(ctx, "sh", "-c", `(trap 'echo tidy; exit' TERM; echo up; while :; do sleep 0.01; done) & wait`)
	cmd.Stdout = out
	at := time.Now()
	if err := Run(ctx, cmd); err == nil || out.text.String() != "up\ntidy\n" || time.Since(at) > 30*time.Second {
		t.Errorf("%v after %s, it said %q", err, time.Since(at), out.text.String())
	}
}

type told struct {
	text bytes.Buffer // not embedded: it would read by itself, and Write would not be called
	when string
	do   func()
}

func (t *told) Write(b []byte) (int, error) {
	n, err := t.text.Write(b)
	if t.text.String() == t.when {
		t.do()
	}
	return n, err
}
