package main

import (
	"os"
	"runtime"
	"testing"
)

// regression: #9174
//
// TestCaptureRestoresOnFatal pins that every stream-capture helper puts the real stream back
// when the captured function never returns. t.Fatal ends the test goroutine with
// runtime.Goexit; a helper that restored only after fn returned left os.Stdout on a pipe nobody
// read, and a LATER test's write failed with "write |1: broken pipe" (TestWorldRecheckRuntime).
func TestCaptureRestoresOnFatal(t *testing.T) {
	helpers := map[string]func(){
		"captureStdout":           func() { captureStdout(t, runtime.Goexit) },
		"captureStdoutOf":         func() { captureStdoutOf(t, runtime.Goexit) },
		"captureStdoutConcurrent": func() { captureStdoutConcurrent(t, runtime.Goexit) },
		"captureStderr":           func() { captureStderr(t, runtime.Goexit) },
	}
	for name, capture := range helpers {
		stdout, stderr := os.Stdout, os.Stderr
		done := make(chan struct{})
		go func() {
			defer close(done)
			capture()
		}()
		<-done
		if os.Stdout != stdout || os.Stderr != stderr {
			os.Stdout, os.Stderr = stdout, stderr
			t.Errorf("%s left a pipe installed as a standard stream after its fn exited early", name)
		}
	}
}
