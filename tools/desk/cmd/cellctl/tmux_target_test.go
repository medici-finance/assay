//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// tmuxFlagInText is a -t inside a longer piece of text: a command line for a person or a shell.
// tmuxFlag is one that is an argument of its own. Any flags can stand before the t; in a text that
// does not name tmux first, only the usual ones, since -gt or -select there is something else.
var (
	tmuxFlagInText = regexp.MustCompile(`(^|\s)-[adkpP]*t(\s|%|=|$)|tmux.*\s-[A-Za-z]*t(\s|%|=|$)`)
	tmuxFlag       = regexp.MustCompile(`^-[A-Za-z]*t$`)
)

// looseTmuxTargets lists the places of a Go source that hand tmux a -t whose value is not built by
// tmuxTarget or tmuxWindowTarget. The id tmux itself gave a window (a receipt's Surface, the comms
// surface's Handle) is exact, too.
func looseTmuxTargets(name, src string) ([]string, error) {
	if !strings.Contains(src, "tmux") {
		return nil, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return nil, err
	}
	built := func(e ast.Node) bool {
		found := false
		ast.Inspect(e, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if f, ok := c.Fun.(*ast.Ident); ok && (f.Name == "tmuxTarget" || f.Name == "tmuxWindowTarget") {
					found = true
				}
			}
			return !found
		})
		return found
	}
	exact := func(e ast.Expr) bool {
		if s, ok := e.(*ast.SelectorExpr); ok {
			return s.Sel.Name == "Surface" || s.Sel.Name == "Handle"
		}
		_, call := e.(*ast.CallExpr)
		return call && built(e)
	}
	text := func(e ast.Node) string {
		if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
			if s, err := strconv.Unquote(l.Value); err == nil {
				return s
			}
		}
		return ""
	}
	good := map[ast.Node]bool{}
	list := func(es []ast.Expr) {
		for i, e := range es {
			if tmuxFlag.MatchString(text(e)) && i+1 < len(es) && exact(es[i+1]) {
				good[e] = true
			}
		}
	}
	var loose []string
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		switch x := n.(type) {
		case *ast.CallExpr:
			list(x.Args)
		case *ast.CompositeLit:
			list(x.Elts)
		case *ast.BasicLit:
			s := text(x)
			if good[x] || !tmuxFlag.MatchString(s) && !tmuxFlagInText.MatchString(s) {
				return true
			}
			if !tmuxFlag.MatchString(s) {
				// The value stands in the same expression: the rest of a sum, or a format's arguments.
				for i := len(stack) - 2; i >= 0; i-- {
					_, isExpr := stack[i].(ast.Expr)
					if !isExpr {
						break
					}
					if built(stack[i]) {
						return true
					}
				}
			}
			loose = append(loose, fmt.Sprintf("%s: -t in %q without tmuxTarget", fset.Position(x.Pos()), s))
		}
		return true
	})
	return loose, nil
}

// A target in a script is exact when it starts with "=", or is one of tmux's own ids.
var (
	scriptTarget = regexp.MustCompile(`(?i)tmux.*?\s(?:-[a-z]*t|detach-client.*?-s)(?:\s+|["'])(\S+)`)
	exactTarget  = regexp.MustCompile(`^["']?(=[^:]+:|[@%][0-9])`)
)

func looseScriptTargets(name, src string) []string {
	var loose []string
	for i, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == ';' || r == '|' || r == '&' }) {
			if m := scriptTarget.FindStringSubmatch(part); m != nil && !exactTarget.MatchString(m[1]) {
				loose = append(loose, fmt.Sprintf("%s:%d: target %s is not exact", name, i+1, m[1]))
			}
		}
	}
	return loose
}

// Every tmux target in tools/desk and in the scripts of tools/cellctl names one session or none.
// The recorded shell original under testdata is left as it was: nothing runs it but the comparison.
// regression: tmux-exact-target
func TestTmuxTargetsAreExact(t *testing.T) {
	for src, want := range map[string]int{
		`exec.Command("tmux", "has-session", "-t", tmuxTarget(s))`:                0,
		`exec.Command("tmux", "kill-window", "-t", rec.Surface)`:                  0,
		`run([]string{"tmux", "attach", "-t", tmuxTarget(s)})`:                    0,
		`fmt.Printf("tmux attach -t %s\n", quote(tmuxTarget(s)))`:                 0,
		`run("tmux attach -t " + quote(tmuxTarget(s)))`:                           0,
		`exec.Command("tmux", "has-session", "-t", s)`:                            1,
		`exec.Command("tmux", "has-session", "-t", "="+s)`:                        1,
		`exec.Command("tmux", "select-window", "-t", s+":w")`:                     1,
		`exec.Command("tmux", append([]string{"new-window", "-t"}, s)...)`:        1,
		`exec.Command("tmux", "has-session", "-t"+s)`:                             1,
		`run([]string{"tmux", "attach", "-t", s})`:                                1,
		`fmt.Printf("tmux attach -t %s\n", s)`:                                    1,
		`run("tmux attach -t " + quote(s))`:                                       1,
		`exec.Command("tmux", "new-window", "-dt", s)`:                            1,
		`exec.Command("tmux", "new-window", "-dt", tmuxTarget(s))`:                0,
		`exec.Command("tmux", "capture-pane", "-pt", s)`:                          1,
		`run("tmux capture-pane -pt " + quote(s))`:                                1,
		`exec.Command("tmux", "capture-pane", "-pt", tmuxTarget(s))`:              0,
		`exec.Command("tmux", "split-window", "-lt", s)`:                          1,
		`exec.Command("tmux", "x", "-pt", s, "-t", tmuxTarget(r))`:                1,
		`run("tmux capture-pane -ept " + quote(s))`:                               1,
		`exec.Command("tmux", "a", "-t", tmuxTarget(s), "b", "-t", other(s))`:     1,
		`exec.Command("tmux", "has-session", "-t", s); run("x", tmuxTarget(s))`:   1,
		`if ok { run("tmux attach -t "+s) } else { run("tmux ", tmuxTarget(s)) }`: 1,
	} {
		got, err := looseTmuxTargets("planted.go", "package p\nfunc f() { "+src+" }\n")
		if err != nil || len(got) != want {
			t.Errorf("%s: found %v (%v), want %d", src, got, err, want)
		}
	}
	for src, want := range map[string]int{
		`tmux kill-session -t "=$name:"`: 0, `"$REAL_TMUX" -L "$S" send-keys -t "=$1:" Enter`: 0, `tmux kill-window -t @7`: 0,
		`tmux detach-client -s "=$s:"`: 0, `tmux new-session -d -s "$name"`: 0,
		`tmux kill-session -t "$name"`: 1, `"$REAL_TMUX" -L "$S" send-keys -t "$1" Enter`: 1, `tmux has-session -t "=$name"`: 1,
		`tmux kill-session -t"$s"`: 1, `tmux kill-session -t"=$s:"`: 0, `tmux new-window -dt "$s"`: 1, `tmux capture-pane -pt "$s"`: 1, `tmux capture-pane -ept "$s"`: 1,
		`tmux detach-client -s "$s"`: 1, `x -t "=$a:"; tmux list-panes -t $b`: 1,
	} {
		if got := looseScriptTargets("planted.sh", src); len(got) != want {
			t.Errorf("%s: found %v, want %d", src, got, want)
		}
	}

	if got := tmuxWindowTarget("cell", "desk"); got != "=cell:=desk" {
		t.Errorf("the target of a window is %q: the window's name is not exact", got)
	}

	goFiles, scripts := 0, 0
	for _, root := range []string{"../..", "../../../cellctl"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(p)
			if strings.HasSuffix(p, "_test.go") || ext != ".go" && ext != ".sh" {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			var loose []string
			if ext == ".go" {
				if loose, err = looseTmuxTargets(p, string(raw)); err != nil {
					return err
				}
				goFiles += strings.Count(string(raw), "tmuxTarget(")
			} else {
				loose = looseScriptTargets(p, string(raw))
				scripts += len(scriptTarget.FindAllString(string(raw), -1))
			}
			for _, l := range loose {
				t.Error(l)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if goFiles < 10 || scripts < 5 {
		t.Fatalf("the scan saw %d targets in Go and %d in scripts, so it proves nothing", goFiles, scripts)
	}
}

// realTmux puts a tmux on a path of its own that talks to a private server, and returns the folder
// and a runner for it. A pane stays after its program ends, so a window opened is a window seen.
func realTmux(t *testing.T) (string, func(args ...string) (string, error)) {
	t.Helper()
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	dir, err := os.MkdirTemp("/tmp", "tmuxexact") // short: a socket path has a length limit
	if err != nil {
		t.Fatal(err)
	}
	conf, sock, shim := filepath.Join(dir, "conf"), filepath.Join(dir, "s"), filepath.Join(dir, "tmux")
	script := fmt.Sprintf("#!/bin/sh\nunset TMUX TMUX_PANE\nexec %s -S %s -f %s \"$@\"\n", cockpitQuote(tmux), sock, conf)
	if err := errors.Join(os.WriteFile(conf, []byte("set -wg remain-on-exit on\n"), 0o600), os.WriteFile(shim, []byte(script), 0o755)); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		out, err := exec.Command(shim, args...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	t.Cleanup(func() {
		_, _ = run("kill-server")
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("removing the scratch folder: %v", err)
		}
	})
	return dir, run
}

// A neighbour whose session name starts with the cell's: with the cell's own session gone, tmux
// takes the neighbour for a bare name. No verb may see, extend or end it.
// regression: tmux-neighbour-session
func TestTmuxNeighbourSessionUntouched(t *testing.T) {
	const own, neighbour = "example-cell", "example-cell2"
	dir, tmux := realTmux(t)
	must := func(args ...string) string {
		t.Helper()
		out, err := tmux(args...)
		if err != nil {
			t.Fatalf("tmux %v: %v\n%s", args, err, out)
		}
		return out
	}
	must("new-session", "-d", "-s", neighbour, "-n", "example-the-desk", "sleep 600")
	// The control: a bare name does reach the neighbour.
	must("has-session", "-t", own)
	windows := func(session string) (n int) {
		for _, s := range strings.Split(must("list-windows", "-a", "-F", "#{session_name}"), "\n") {
			if s == session {
				n++
			}
		}
		return n
	}
	check := func(what string, wantOwn int) {
		t.Helper()
		if got := windows(neighbour); got != 1 {
			t.Fatalf("%s: the neighbour has %d windows, want its one", what, got)
		}
		if got := windows(own); got != wantOwn {
			t.Fatalf("%s: the cell has %d windows, want %d", what, got, wantOwn)
		}
	}
	w := newCLIWorld(t, "ROLES=\"the-desk worker-desk\"\n")
	run := func(args ...string) cliRun {
		t.Helper()
		return w.run(t, []string{"PATH=" + dir + ":" + w.binDir + ":/usr/bin:/bin"}, args...)
	}

	if r := run("down", "example", "--cockpit", "tmux"); !strings.Contains(r.Stdout, "no session "+own) {
		t.Errorf("down saw a session of the cell:\n%s%s", r.Stdout, r.Stderr)
	}
	check("down without a session", 0)
	for _, args := range [][]string{{"status", "example"}, {"cadence", "example", "status"}, {"show", "example"}, {"check", "example"}} {
		if r := run(args...); strings.Contains(r.Stdout+r.Stderr, neighbour) {
			t.Errorf("%v names the neighbour:\n%s%s", args, r.Stdout, r.Stderr)
		}
	}
	check("the reading verbs", 0)

	r := run("up", "example", "--cockpit", "tmux", "--no-attach", "--lease-wait", "1s")
	if strings.Contains(r.Stdout, "already running") || !strings.Contains(r.Stdout, "tmux attach -t '="+own+":'") {
		t.Errorf("up took the neighbour for the cell, or names a loose target:\n%s%s", r.Stdout, r.Stderr)
	}
	check("up", 2)

	// The comms window goes to the cell's session only, and only that window is closed.
	c := &Cell{Name: "example", Dir: w.cellDir, Session: own}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	comms := &commsSurface{Cockpit: "tmux", Label: "example-comms-fixture"}
	if err := c.openCommsSurface(comms); err != nil {
		t.Fatal(err)
	}
	check("comms in the running session", 3)
	if err := c.closeCommsSurface(comms); err != nil {
		t.Fatal(err)
	}
	check("comms closed", 2)

	if r := run("down", "example", "--cockpit", "tmux"); !strings.Contains(r.Stdout, own+" killed") {
		t.Errorf("down did not end the cell's session:\n%s%s", r.Stdout, r.Stderr)
	}
	check("down", 0)
	if err := c.openCommsSurface(comms); err != nil {
		t.Fatal(err)
	}
	check("comms in a session of its own", 1)
}

// What sessionNameOK takes, tmux keeps and finds again, and no other session with it.
// regression: session-name-refused
func TestTmuxFindsAcceptedNames(t *testing.T) {
	_, tmux := realTmux(t)
	list := func() string {
		t.Helper()
		out, err := tmux("-u", "list-sessions", "-F", "#{session_name}")
		if err != nil {
			t.Fatalf("list-sessions: %v\n%s", err, out)
		}
		return out
	}
	if out, err := tmux("new-session", "-d", "-s", "other", "sleep 600"); err != nil {
		t.Fatalf("new-session: %v\n%s", err, out)
	}
	for _, name := range acceptedSessionNames {
		if out, err := tmux("new-session", "-d", "-s", name, "sleep 600"); err != nil {
			t.Errorf("%q: new-session: %v\n%s", name, err, out)
			continue
		}
		if got := "\n" + list() + "\n"; !strings.Contains(got, "\n"+name+"\n") {
			t.Errorf("%q: tmux named the session differently:%s", name, got)
		}
		for _, args := range [][]string{{"has-session", "-t", tmuxTarget(name)}, {"kill-session", "-t", tmuxTarget(name)}} {
			if out, err := tmux(args...); err != nil {
				t.Errorf("%q: tmux %v: %v\n%s", name, args, err, out)
			}
		}
		if got := list(); got != "other" {
			t.Fatalf("%q: want only the other session left, got:\n%s", name, got)
		}
	}
}

// The line printed for a cell with a private socket works as pasted, with a space in the cells root.
// regression: attach-line-socket-unquoted
func TestPrivateAttachLinePastes(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\nprintf '[%s]' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", privateAttachLine("/my cells/demo/run/tmux.sock", "demo-cell"))
	cmd.Env = []string{"PATH=" + bin}
	out, err := cmd.CombinedOutput()
	if want := "[-S][/my cells/demo/run/tmux.sock][attach][-t][=demo-cell:]"; err != nil || string(out) != want {
		t.Fatalf("got %s (%v), want %s", out, err, want)
	}
}
