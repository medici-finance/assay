package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
)

// TestUserHomeAsksTheListOfUsers puts a list of users that answers wrongly in place of the machine's.
// The tool has a fixed path, so the test starts itself again where that path is a script of its own.
// There it is user 0, HOME names a folder of somebody else, and Go's own lookup knows another home.
func TestUserHomeAsksTheListOfUsers(t *testing.T) {
	type answer struct {
		Line string
		Exit int
		Want string // no home means an error
	}
	type said struct{ Home, Err, Args, Env string }
	answers := map[string]answer{
		"a home":                        {Line: "me:x:0:0:Me:/stand-in/me:/bin/sh\n", Want: "/stand-in/me"},
		"no shell":                      {Line: "me:x:0:0::/stand-in/me:\n", Want: "/stand-in/me"},
		"no such user":                  {Exit: 2},
		"a line, but it failed":         {Line: "me:x:0:0:Me:/stand-in/me:/bin/sh\n", Exit: 1},
		"nothing":                       {},
		"another user":                  {Line: "you:x:4242:0:You:/stand-in/you:/bin/sh\n"},
		"a number that starts the same": {Line: "you:x:00:0:You:/stand-in/you:/bin/sh\n"},
		"an empty home":                 {Line: "me:x:0:0:Me::/bin/sh\n"},
		"a relative home":               {Line: "me:x:0:0:Me:stand-in/me:/bin/sh\n"},
		"a line cut short":              {Line: "me:x:0:0:Me:/stand-in/me\n"},
		"two lines":                     {Line: "me:x:0:0:Me:/stand-in/me:/bin/sh\nand more\n"},
	}

	if dir := os.Getenv("SG_USER_LIST"); dir != "" {
		if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		for _, tool := range []string{"/usr/bin/getent", "/bin/getent"} {
			if !exists(tool) {
				continue
			}
			if err := unix.Mount(filepath.Join(dir, "getent"), tool, "", unix.MS_BIND, ""); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(3)
			}
		}
		got := map[string]said{}
		for name, a := range answers {
			for file, text := range map[string]string{"line": a.Line, "exit": fmt.Sprintln(a.Exit), "args": "", "env": ""} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var s said
			home, err := userHome(t.Context())
			if s.Home = home; err != nil {
				s.Err = err.Error()
			}
			for file, to := range map[string]*string{"args": &s.Args, "env": &s.Env} {
				text, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil {
					t.Fatal(err)
				}
				*to = string(text)
			}
			got[name] = s
		}
		text, err := json.Marshal(got)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "said"), text, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
		return
	}

	dir := t.TempDir()
	script := "#!/bin/sh\ncd '" + dir + "' || exit 9\n/bin/cat /proc/$$/environ >env\necho \"$*\" >args\n/bin/cat line\nread code <exit\nexit \"$code\"\n"
	if err := os.WriteFile(filepath.Join(dir, "getent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sandboxtest.Need(t, func(ctx context.Context) error {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUserHomeAsksTheListOfUsers$")
		cmd.Env = append(os.Environ(), "SG_USER_LIST="+dir, "HOME="+dir)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
			UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
			GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
		}
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() != 3 && err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return err
	})
	text, err := os.ReadFile(filepath.Join(dir, "said"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]said{}
	if err := json.Unmarshal(text, &got); err != nil {
		t.Fatal(err)
	}
	for name, a := range answers {
		s, ok := got[name]
		if !ok || s.Home != a.Want || (s.Err == "") != (a.Want != "") {
			t.Errorf("%s: home %q, error %q, want %q", name, s.Home, s.Err, a.Want)
		}
		env := strings.Split(strings.Trim(s.Env, "\x00"), "\x00")
		if s.Args != "passwd 0\n" || len(env) != 1 || env[0] != "LC_ALL=C" {
			t.Errorf("%s: asked with %q, in %q", name, s.Args, env)
		}
	}
}
