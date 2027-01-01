// Package gowatch notices a go test that ran no test, which go counts as a success, wherever its
// output goes. This same program stands in front of the real go on a check's PATH under the name
// go. It hands everything through and leaves a note for whoever runs the check.
//
// A note can only cost a check its pass. So a check that goes past this program, or that spoils
// the notes, is judged by its output alone.
package gowatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	Name  = "go"
	Notes = "notes" // the file beside Name that notes are added to; without one there are none
)

// In init, so that every program that imports the package can stand in, a test's too.
func init() {
	if filepath.Base(os.Args[0]) == Name {
		os.Exit(stand())
	}
}

// Hollow says that go test was given a filter for which no test ran anywhere.
func Hollow(notes []byte) bool { return len(Empty(notes)) > 0 }

// Empty lists the filters given to go test for which no test ran anywhere. A filter may well find
// nothing in some of the packages.
func Empty(notes []byte) (filters []string) {
	ran := map[string]bool{}
	for l := range strings.Lines(string(notes)) {
		how, quoted, _ := strings.Cut(strings.TrimSuffix(l, "\n"), " ")
		if filter, err := strconv.Unquote(quoted); err == nil && (how == "ran" || how == "none") {
			ran[filter] = ran[filter] || how == "ran"
		}
	}
	for filter, yes := range ran {
		if !yes {
			filters = append(filters, filter)
		}
	}
	slices.Sort(filters)
	return filters
}

func stand() int {
	beside, real := beyond(filepath.SplitList(os.Getenv("PATH")))
	if real == "" {
		fmt.Fprintln(os.Stderr, "go: not found")
		return 127
	}
	filter, watch := asked(os.Args[1:])
	if !watch {
		err := syscall.Exec(real, os.Args, os.Environ())
		fmt.Fprintln(os.Stderr, "go:", err)
		return 126
	}
	out := &tee{to: os.Stdout}
	cmd := &exec.Cmd{Path: real, Args: os.Args, Stdin: os.Stdin, Stdout: out, Stderr: os.Stderr}
	if same(os.Stdout, os.Stderr) {
		cmd.Stderr = out // one pipe for both, or their lines could change places
	}
	cmd.WaitDelay = 2 * time.Second // a program that a test left behind may hold the pipe
	signals := make(chan os.Signal, 8)
	for _, s := range []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGPIPE} {
		if !signal.Ignored(s) {
			signal.Notify(signals, s)
		}
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "go:", err)
		return 126
	}
	go func() {
		for s := range signals {
			if s != syscall.SIGPIPE { // ours alone: go meets the closed pipe by itself
				_ = cmd.Process.Signal(s)
			}
		}
	}()
	_ = cmd.Wait()
	switch code := cmd.ProcessState.ExitCode(); {
	case out.ran:
		note(beside, "ran", filter)
	case code == 0:
		note(beside, "none", filter)
	}
	return leave(cmd.ProcessState)
}

// leave ends this program the way go ended.
func leave(p *os.ProcessState) int {
	ws, ok := p.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() {
		return p.ExitCode()
	}
	// The others would print a trace of this program.
	if s := ws.Signal(); slices.Contains([]syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL}, s) {
		signal.Reset(s)
		if self, err := os.FindProcess(os.Getpid()); err == nil && self.Signal(s) == nil {
			time.Sleep(time.Second)
		}
	}
	return 128 + int(ws.Signal())
}

// beyond finds the directory of path that this program was started from and the next go after it.
// It never looks back, so two of these on one path cannot call each other for ever.
func beyond(path []string) (beside, real string) {
	beside = filepath.Dir(os.Args[0])
	self, err := os.Executable()
	if err != nil {
		return beside, ""
	}
	me, err := os.Stat(self)
	if err != nil {
		return beside, ""
	}
	for i, d := range slices.Backward(path) {
		if st, err := os.Stat(filepath.Join(d, Name)); err == nil && os.SameFile(st, me) {
			beside, path = d, path[i+1:]
			break
		}
	}
	for _, d := range path {
		p := filepath.Join(d, Name)
		if st, err := os.Stat(p); err == nil && filepath.IsAbs(p) && st.Mode().IsRegular() && st.Mode()&0o111 != 0 && !os.SameFile(st, me) {
			return beside, p
		}
	}
	return beside, ""
}

// asked returns the filter of a go test. watch is false for every other command, and for a go
// test that is not meant to run one.
func asked(args []string) (filter string, watch bool) {
	switch {
	case len(args) > 1 && strings.TrimLeft(args[0], "-") == "C":
		args = args[2:]
	case len(args) > 0 && strings.HasPrefix(strings.TrimLeft(args[0], "-"), "C="):
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "test" {
		return "", false
	}
	for i, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, value, has := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-"), "=")
		switch strings.TrimPrefix(name, "test.") {
		case "args":
			return filter, filter != "^$"
		case "c", "list", "n":
			return "", false
		case "run":
			if filter = value; !has && i+1 < len(args) {
				filter = args[i+1]
			}
		}
	}
	return filter, filter != "^$"
}

func same(a, b *os.File) bool {
	x, err := a.Stat()
	y, err2 := b.Stat()
	return err == nil && err2 == nil && os.SameFile(x, y)
}

func note(dir, how, filter string) {
	line := how + " " + strconv.Quote(filter) + "\n"
	f, err := os.OpenFile(filepath.Join(dir, Notes), os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return
	}
	// Once is enough, and a container's message has little room.
	if have, _ := io.ReadAll(io.LimitReader(f, 1<<20)); !slices.Contains(strings.SplitAfter(string(have), "\n"), line) {
		_, _ = f.WriteString(line)
	}
	_ = f.Close()
}

// tee hands go's output on and looks for the line about each package.
type tee struct {
	to   io.Writer
	line []byte
	none map[string]bool // package → the test program itself said so
	ran  bool            // in one package at least
}

const longest = 4096 // the lines looked for are short

func (t *tee) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		part, after, ended := bytes.Cut(rest, []byte("\n"))
		t.line = append(t.line, part[:min(len(part), longest-len(t.line))]...)
		if rest = after; ended {
			t.look()
			t.line = t.line[:0]
		}
	}
	return t.to.Write(p)
}

func (t *tee) look() {
	var e struct{ Package, Output string }
	if e.Output = string(t.line); strings.HasPrefix(e.Output, "{") { // go test -json
		e.Output = ""
		_ = json.Unmarshal(t.line, &e)
	}
	switch l := strings.TrimSpace(e.Output); {
	case strings.HasPrefix(l, "--- PASS: "), strings.HasPrefix(l, "--- FAIL: "), strings.HasPrefix(l, "--- SKIP: "):
		t.ran = true // whatever go says at the end: it takes the words of a started program for the test's own
	case strings.HasPrefix(e.Output, "ok  \t"):
		// Without a package among its arguments, go leaves the end of the line out.
		t.ran = t.ran || !t.none[e.Package] && !strings.HasSuffix(l, "[no tests to run]")
		delete(t.none, e.Package)
	case l == "testing: warning: no tests to run":
		if t.none == nil {
			t.none = map[string]bool{}
		}
		t.none[e.Package] = true
	case l != "" && l != "PASS" && !strings.HasPrefix(l, "coverage: "):
		delete(t.none, e.Package) // those were the words of a program that a test started
	}
}
