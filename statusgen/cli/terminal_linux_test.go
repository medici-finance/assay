package cli

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// atTerminal starts cmd in front of a terminal of its own and returns the end where the person sits.
func atTerminal(t *testing.T, cmd *exec.Cmd) *os.File {
	t.Helper()
	person, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no terminal can be made here: %v", err)
	}
	t.Cleanup(func() { _ = person.Close() })
	if err := unix.IoctlSetPointerInt(int(person.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(int(person.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	screen, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no terminal can be made here: %v", err)
	}
	defer func() { _ = screen.Close() }()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = screen, screen, screen
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := time.AfterFunc(50*time.Second, func() { _ = cmd.Process.Kill() }) // before the read gives up by itself
	t.Cleanup(func() { stop.Stop() })
	return person
}

// What a read starts may ask the person at the terminal and gets the answer.
func TestATransportMayAskAtTheTerminal(t *testing.T) {
	asProgram()
	r := newRepo(t)
	bin := repo{T: t, dir: t.TempDir()}
	bin.write("git-remote-ask", "#!/bin/sh\nprintf 'Which word? ' > /dev/tty\nread word < /dev/tty\necho \"$word\" > '"+bin.dir+"/word'\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin.dir, "git-remote-ask"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("config", "remote.origin.url", "ask://example.invalid/acme/app.git")
	t.Setenv("PATH", bin.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := program(t, "--next-up", "--root", r.dir)
	person := atTerminal(t, cmd)
	screen := bufio.NewReader(person)
	for seen := ""; !strings.HasSuffix(seen, "Which word? "); {
		b, err := screen.ReadByte()
		if err != nil {
			t.Fatalf("nobody asks: %v\n%s", err, seen)
		}
		seen += string(b)
	}
	if _, err := person.WriteString("sesame\n"); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = screen.WriteTo(new(strings.Builder)) }()
	if err := cmd.Wait(); err != nil {
		t.Errorf("it ended with %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(bin.dir, "word")); string(b) != "sesame\n" {
		t.Errorf("the answer that came through: %q", b)
	}
}

// A Ctrl-C at the terminal ends the read, what it started and the program.
func TestCtrlCAtTheTerminal(t *testing.T) {
	asProgram()
	r, size := hangs(t)
	cmd := program(t, "--next-up", "--root", r.dir)
	person := atTerminal(t, cmd)
	started(size)
	if _, err := person.WriteString("\x03"); err != nil {
		t.Fatal(err)
	}
	endedBy(t, cmd, syscall.SIGINT, size)
}
