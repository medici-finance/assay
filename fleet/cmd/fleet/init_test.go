//go:build unix

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The tests start this program as the fleet, and the init starts it once more. It must never go on from there: should the init take itself
// for the controller's parent for ever, the machine would be full of them within a minute.
const depth = "FLEET_TEST_DEPTH"

func TestMain(m *testing.M) {
	n, _ := strconv.Atoi(os.Getenv(depth))
	if n > 3 {
		fmt.Fprintln(os.Stderr, "this program starts itself again and again")
		os.Exit(99)
	}
	_ = os.Setenv(depth, strconv.Itoa(n+1))
	switch {
	case os.Getenv("FLEET_TEST_MAIN") != "":
		main()
		os.Exit(0)
	case os.Getenv("FLEET_TEST_INIT") == "":
		os.Exit(m.Run())
	case os.Getpid() == 1:
		os.Exit(asInit())
	case os.Getenv("FLEET_TEST_INIT") == "killed":
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		select {}
	case os.Getenv("FLEET_TEST_INIT") == "says":
		os.Exit(says())
	}
	os.Exit(underInit())
}

// underInit stands for the controller: it makes orphans while it waits for children of its own.
func underInit() int {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	for i := range 100 {
		err := exec.Command("sh", "-c", fmt.Sprintf("(sleep 0.01 &) ; exit %d", i%2)).Run()
		if (err == nil) != (i%2 == 0) || err != nil && err.Error() != "exit status 1" {
			fmt.Println("exit status lost:", err)
			return 1
		}
	}
	for end := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
		left := ""
		stats, _ := filepath.Glob("/proc/[0-9]*/stat")
		for _, f := range stats {
			if b, _ := os.ReadFile(f); bytes.Contains(b, []byte(") Z ")) || bytes.Contains(b, []byte("(sleep)")) {
				left += string(b)
			}
		}
		if left == "" {
			break
		}
		if time.Now().After(end) {
			fmt.Printf("not gone: %s", left)
			return 1
		}
	}
	_ = syscall.Kill(1, syscall.SIGTERM)
	select {
	case <-term:
		return 7
	case <-time.After(time.Minute):
		fmt.Println("no SIGTERM")
		return 1
	}
}

// says stands for the controller too: it tells what it was given and which signals reach it.
func says() int {
	in, _ := io.ReadAll(os.Stdin)
	fmt.Printf("%q %s\n", os.Args[1:], in)
	fmt.Fprintln(os.Stderr, "to stderr", os.Args[0] == os.Getenv("FLEET_TEST_NAME"))
	all := []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT}
	got := make(chan os.Signal, 1)
	signal.Notify(got, all...)
	for _, s := range all {
		_ = syscall.Kill(1, s.(syscall.Signal))
		select {
		case g := <-got:
			fmt.Println(g)
		case <-time.After(20 * time.Second):
			fmt.Println("no", s)
		}
	}
	// The init does nothing while it waits. A tick is a hundredth of a second.
	ticks := func() int {
		b, _ := os.ReadFile("/proc/1/stat")
		f := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:])
		user, _ := strconv.Atoi(string(f[11]))
		kernel, _ := strconv.Atoi(string(f[12]))
		return user + kernel
	}
	before := ticks()
	time.Sleep(500 * time.Millisecond)
	if n := ticks() - before; n > 5 {
		fmt.Println("the init is busy:", n)
	}
	return 3
}

// What is told to the init, and what the controller says, goes through it unchanged, and so does the way in which it ended.
func TestTheInitStandsInNobodysWay(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root for a new PID namespace")
	}
	t.Parallel()
	for _, c := range []struct {
		mode, first, out, errs string
		code                   int
	}{
		{"says", "true", `["controller" "a b"] input` + "\nterminated\ninterrupt\nhangup\nquit\n", "to stderr true\n", 3},
		{"killed", "true", "", "", 128 + 9},
		{"says", "mount -t tmpfs none /proc", "", "fleet: fork/exec /proc/self/exe: no such file or directory\n", 1},
	} {
		var out, errs strings.Builder
		cmd := exec.Command("unshare", "--mount", "--pid", "--fork", "--kill-child", "--mount-proc", "sh", "-ec", c.first+`; exec "$@"`, "sh", os.Args[0], "controller", "a b")
		cmd.Env = append(os.Environ(), "FLEET_TEST_INIT="+c.mode, "FLEET_TEST_NAME="+os.Args[0])
		cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader("input"), &out, &errs
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != c.code || out.String() != c.out || errs.String() != c.errs {
			t.Errorf("%s: exit %d, want %d\n%q, want %q\n%q, want %q", c.mode, code, c.code, out.String(), c.out, errs.String(), c.errs)
		}
	}
}

func TestControllerAsPID1(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root for a new PID namespace")
	}
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("unshare", "--mount", "--pid", "--fork", "--kill-child", "--mount-proc", self)
	cmd.Env = append(os.Environ(), "FLEET_TEST_INIT=1")
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit %d, want the child's 7: %s", code, out)
	}
}

// `fleet controller` as the first process of its container works in a child, so that somebody is there to wait for orphans.
func TestTheFirstProcessOnlyWatches(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root for a new PID namespace")
	}
	t.Parallel()
	cmd := exec.Command("unshare", "--mount", "--pid", "--fork", "--kill-child", "--mount-proc", os.Args[0], "controller")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "FLEET_TEST_MAIN=1", "DATABASE_URL=postgres://x@127.0.0.1:1/x", "OPERATOR_TOKEN=o", "ATTEMPT_SECRET=" + strings.Repeat("s", 32), "FLEET_REPO=o/r",
		"WORKER_IMAGE=i", "MODEL_URL=http://m.invalid", "MODEL_KEY=k", "FLEET_URL=http://c", "FORGE_URL=http://f.invalid", "FORGE_PLAIN_HTTP=on", "FORGE_TOKEN=t"} // it waits for its database
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	child := func(of int) int {
		all, _ := filepath.Glob("/proc/[0-9]*/stat")
		for _, file := range all {
			b, _ := os.ReadFile(file)
			if f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:])); len(f) > 1 && f[1] == strconv.Itoa(of) {
				pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(file)))
				return pid
			}
		}
		return 0
	}
	for end := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		if first := child(cmd.Process.Pid); first != 0 && child(first) != 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the first process does the work itself")
		}
	}
}
