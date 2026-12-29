//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func tmuxSays(out string) func(string, ...string) ([]byte, error) {
	return func(string, ...string) ([]byte, error) { return []byte(out), nil }
}

// regression: tmux-window-fields
func TestTmuxWindowsFields(t *testing.T) {
	ws, err := tmuxWindows(tmuxSays("@3:90:sample-cell:a:name: with\tseparators\n@4:91:other cell:\n"))
	want := []tmuxWindow{{"@3", "sample-cell", "a:name: with\tseparators", 90}, {"@4", "other cell", "", 91}}
	if err != nil || fmt.Sprint(ws) != fmt.Sprint(want) {
		t.Fatalf("got %v (%v), want %v", ws, err, want)
	}
	if ws, err := tmuxWindows(tmuxSays("")); err != nil || len(ws) != 0 {
		t.Fatalf("no window at all: %v, %v", ws, err)
	}
	if _, err := tmuxWindows(func(string, ...string) ([]byte, error) { return nil, errors.New("no server running") }); err == nil {
		t.Fatal("a failed tmux read as an empty list")
	}
	for _, out := range []string{
		"@3_sample-cell_sample-worker-desk_90\n",              // a format tmux rewrote the separators of
		"@3:90:sample-cell:worker\nsecond line of the name\n", // a name broken over two lines
		"@3:90:sample-cell\n", "3:90:sample-cell:worker\n", "@3:pid:sample-cell:worker\n", "@3:90:s:w\n\n",
	} {
		if ws, err := tmuxWindows(tmuxSays(out)); err == nil || !strings.Contains(err.Error(), "does not split") {
			t.Errorf("%q read as %v, %v; want an error saying it does not split", out, ws, err)
		}
	}
}

// Both callers decide "gone" from the list, so both must report an unreadable answer as one.
// regression: tmux-unreadable-not-absent
func TestTmuxUnreadableIsNotAbsent(t *testing.T) {
	const unreadable = "@3_sample-cell_sample-worker-desk_90\n"

	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.lc.probes.cockpit = liveCockpit{run: tmuxSays(unreadable)}
	_, err := w.down("worker-desk")
	if err == nil || !strings.Contains(err.Error(), "does not split") || strings.Contains(err.Error(), "is live") {
		t.Errorf("down: %v; want the unreadable answer named, not an absent window", err)
	}

	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\necho '@42_comms'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	err = (&Cell{Name: "sample"}).closeCommsSurface(&commsSurface{Cockpit: "tmux", Handle: "@42", Label: "comms"})
	if err == nil || !strings.Contains(err.Error(), "does not split") {
		t.Errorf("comms down: %v; want an error, not a window taken for closed", err)
	}
}

// From tmux 3.7a somebody else's session may keep a ":" in its name, and its line then splits at the
// wrong place. Whatever the pieces are, the window is never taken for the cell's own: here the ids
// match, as after a restart of the tmux server, and the session reads as the cell's.
// regression: tmux-foreign-colon
func TestTmuxForeignColonNotOurs(t *testing.T) {
	for _, line := range []string{
		"@7:90:sample-cell:x:sample-worker-desk\n",  // session "sample-cell:x"
		"@7:90:sample-cell:sample-worker-desk:sh\n", // session "sample-cell:sample-worker-desk"
		"@7:90:sample-cell::sample-worker-desk\n",   // session "sample-cell:"
	} {
		w := newLCWorld(t)
		w.cadenceRole("worker-desk", "tmux")
		var calls []string
		w.lc.probes.cockpit = liveCockpit{run: func(name string, args ...string) ([]byte, error) {
			calls = append(calls, args[0])
			return []byte(line), nil
		}}
		if _, err := w.down("worker-desk"); err == nil || !strings.Contains(err.Error(), "is named") {
			t.Errorf("%q: down: %v; want the window refused by its name", line, err)
		}
		if strings.Join(calls, " ") != "list-windows" {
			t.Errorf("%q: tmux was asked for %v, want the list only", line, calls)
		}
	}

	bin, killed := t.TempDir(), filepath.Join(t.TempDir(), "killed")
	stub := "#!/bin/sh\ncase $1 in list-windows) echo '@42:90:other:cell:comms' ;; *) echo \"$@\" >" + killed + " ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	err := (&Cell{Name: "sample"}).closeCommsSurface(&commsSurface{Cockpit: "tmux", Handle: "@42", Label: "comms"})
	if err == nil || !strings.Contains(err.Error(), "identity changed") {
		t.Errorf("comms down: %v; want the window refused by its name", err)
	}
	if _, err := os.Stat(killed); !os.IsNotExist(err) {
		t.Errorf("comms down closed a window that is not its own (%v)", err)
	}
}

// The real tmux, asked by a client without a UTF-8 locale and by one with it.
// regression: tmux-locale
func TestTmuxWindowsAnyLocale(t *testing.T) {
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	dir, err := os.MkdirTemp("/tmp", "tmuxlist") // short: a socket path has a length limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("removing the scratch folder: %v", err)
		}
	})
	run := func(locale string) func(string, ...string) ([]byte, error) {
		return func(_ string, args ...string) ([]byte, error) {
			cmd := exec.Command(tmux, append([]string{"-S", filepath.Join(dir, "s"), "-f", "/dev/null"}, args...)...)
			cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "TERM=xterm"}
			if locale != "" {
				cmd.Env = append(cmd.Env, "LC_ALL="+locale)
			}
			return cmd.Output()
		}
	}
	start := []string{"new-session", "-d", "-P", "-F", "#{window_id}", "-s", "sample-cell", "-n", "sample:worker-desk", "sleep 60"}
	id, err := run("C")("tmux", start...)
	if err != nil {
		t.Fatalf("starting a private tmux server: %v", err)
	}
	t.Cleanup(func() { _, _ = run("C")("tmux", "kill-server") })
	for _, locale := range []string{"C", "", "C.UTF-8"} {
		ws, err := tmuxWindows(run(locale))
		if err != nil || len(ws) != 1 {
			t.Fatalf("locale %q: %v, %v", locale, ws, err)
		}
		w := ws[0]
		if w.ID != strings.TrimSpace(string(id)) || w.Name != "sample:worker-desk" || w.Session != "sample-cell" || w.PanePID <= 1 {
			t.Errorf("locale %q: %+v", locale, w)
		}
		l, err := liveCockpit{run: run(locale)}.Live(surfaceReceipt{Cockpit: "tmux", Surface: w.ID})
		if err != nil || !l.Found {
			t.Errorf("locale %q: the open window is reported gone: %+v, %v", locale, l, err)
		}
	}
}

// Every read of more than one tmux field goes through tmuxWindows.
// regression: tmux-one-reader
func TestTmuxFieldsReadInOnePlace(t *testing.T) {
	several := regexp.MustCompile(`#\{[a-z_]+\}[^#]*#\{[a-z_]+\}`)
	seen := false
	for _, root := range []string{"../..", "../../../cellctl"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") || strings.HasSuffix(p, ".test.sh") {
				return err
			}
			if ext := filepath.Ext(p); ext != ".go" && ext != ".sh" && filepath.Base(p) != "cellctl" {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(raw), "\n") {
				if !several.MatchString(line) {
					continue
				}
				if filepath.Base(p) == "tmux_list.go" {
					seen = true
					continue
				}
				t.Errorf("%s:%d reads several tmux fields itself; use tmuxWindows: %s", p, i+1, strings.TrimSpace(line))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !seen {
		t.Fatal("the scan did not find tmuxWindows' own format, so it proves nothing")
	}
}
