package main

import (
	"fmt"
	"strconv"
	"strings"
)

// tmuxWindow is one line of `tmux list-windows -a`.
type tmuxWindow struct {
	ID      string // @<n>
	Session string
	Name    string
	PanePID int // the pid of the window's active pane
}

// tmuxWindowsFormat is the one format cellctl reads several tmux fields from. The separator is
// printable, because tmux prints a tab (and any other control character) as "_" to a client
// without a UTF-8 locale, where LC_ALL is C or no locale is set at all. An id and a pid
// never hold a ":", and the window name, which may hold anything, comes last. The session name of
// a cell holds none either: loadCell refuses a TMUX_SESSION with one (sessionNameRefused), and the
// default is <cell>-cell with a cell name of [a-z0-9-]. tmux gives no such guarantee: from 3.7a
// it keeps a ":" in a session name, where older versions put "_" or refuse the name. So the line of
// somebody else's session may split at the wrong ":". Its window id and pid are right even then,
// and its window name comes out with a ":" in it, which no window cellctl opens has: a caller
// that finds its window by id and compares the name refuses such a line.
const tmuxWindowsFormat = "#{window_id}:#{pane_pid}:#{session_name}:#{window_name}"

// tmuxWindows lists every window of the tmux server. Each caller decides from the list that a
// window is gone, so a line that does not split into the four fields is an error, never a window
// left out: an answer that could not be read is not an absence.
func tmuxWindows(run func(name string, args ...string) ([]byte, error)) ([]tmuxWindow, error) {
	out, err := run("tmux", "list-windows", "-a", "-F", tmuxWindowsFormat)
	if err != nil {
		return nil, fmt.Errorf("tmux list-windows: %w", err)
	}
	text := strings.TrimSuffix(string(out), "\n")
	if text == "" {
		return nil, nil
	}
	var ws []tmuxWindow
	for _, line := range strings.Split(text, "\n") {
		w, ok := splitTmuxWindow(line)
		if !ok {
			return nil, fmt.Errorf("tmux list-windows: the line %q does not split into window id, pane pid, session and name, so which windows are open is unknown", line)
		}
		ws = append(ws, w)
	}
	return ws, nil
}

func splitTmuxWindow(line string) (tmuxWindow, bool) {
	f := strings.SplitN(line, ":", 4)
	if len(f) != 4 || !strings.HasPrefix(f[0], "@") {
		return tmuxWindow{}, false
	}
	pid, err := strconv.Atoi(f[1])
	if err != nil {
		return tmuxWindow{}, false
	}
	return tmuxWindow{ID: f[0], Session: f[2], Name: f[3], PanePID: pid}, true
}
