//go:build darwin || linux

package main

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

func kubeTTY(t *testing.T, w *cliWorld, limit time.Duration, args ...string) (int, string) {
	t.Helper()
	master, slave, e := openPTY()
	if e != nil {
		t.Fatal(e)
	}
	defer master.Close()
	defer slave.Close()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, cellctlBinary(t), args...)
	cmd.Env = w.baseEnv()
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	collected := make(chan string, 1)
	go func() {
		var all strings.Builder
		buf := make([]byte, 4096)
		sent := false
		re := regexp.MustCompile(`confirm code: ([a-z]{3,8})`)
		for {
			n, e := master.Read(buf)
			if n > 0 {
				all.Write(buf[:n])
				text := all.String()
				if !sent && strings.Contains(text, "Type the confirm code") {
					hit := re.FindStringSubmatch(text)
					if len(hit) == 2 {
						_, _ = master.Write([]byte(hit[1] + "\n"))
						sent = true
					}
				}
			}
			if e != nil {
				collected <- all.String()
				return
			}
		}
	}()
	e = cmd.Wait()
	// With the last slave closed, the reader drains what the terminal still holds and then stops.
	// Closing the master first would drop output it has not read yet. The limit covers a
	// descendant that keeps the slave open.
	_ = slave.Close()
	var out string
	select {
	case out = <-collected:
	case <-time.After(10 * time.Second):
		_ = master.Close()
		out = <-collected
	}
	if e == nil {
		return 0, out
	}
	if ex, ok := e.(*exec.ExitError); ok {
		return ex.ExitCode(), out
	}
	return 1, out
}
