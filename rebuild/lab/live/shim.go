package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	inside   = "ASSAY_RECORD_INSIDE" // set for the command and everything it starts, which belong to its own record
	role     = "ASSAY_RECORD_ROLE"   // set only for this program's own helper
	settings = ".assay-record.json"
	spare    = 200             // where the caller's input waits in case the helper is gone
	patience = 3 * time.Second // longest wait for the helper before the command runs without it
)

// ready is what the helper tells the shim once it can pass traffic on, or why this run is not recorded.
type ready struct{ ID, Addr, Bundle, Why string }

// shim becomes the real command. When the run is to be recorded, a separate helper passes its forge traffic on; the command itself is
// started in this very process, so its output, signals, exit and children are its own. It does not return.
func shim(name string) {
	env := os.Environ()
	c, err := findConfig(name)
	if err != nil {
		become(next(name), env)
	}
	real := filepath.Join(c.Real, name)
	env = withoutDir(env, c.Shim)
	if !isOn(c) || os.Getenv(inside) != "" || slices.Contains(never, name) || runtime.GOOS != "linux" ||
		terminal(os.Stdin) || terminal(os.Stdout) || terminal(os.Stderr) {
		become(real, env)
	}
	r, input, begin := launch(name)
	if r.Addr == "" {
		become(real, env)
	}
	set := map[string]string{"HTTPS_PROXY": r.Addr, "https_proxy": r.Addr, "SSL_CERT_FILE": r.Bundle, "GIT_SSL_CAINFO": r.Bundle, "CURL_CA_BUNDLE": r.Bundle, inside: r.ID}
	env = slices.DeleteFunc(env, func(kv string) bool { n, _, _ := strings.Cut(kv, "="); _, ok := set[n]; return ok })
	for k, v := range set {
		env = append(env, k+"="+v)
	}
	plain := withoutDir(os.Environ(), c.Shim)
	if input != nil {
		if moveInput(int(os.Stdin.Fd()), spare, syscall.O_CLOEXEC) != nil || moveInput(int(input.Fd()), 0, 0) != nil {
			become(real, plain)
		}
	}
	// The helper touches nothing of the caller's until it reads this and then sees the pipe close, which the start of the command does.
	if _, err := begin.Write([]byte{1}); err != nil {
		if input != nil {
			moveInput(spare, 0, 0)
		}
		become(real, plain)
	}
	become(real, env)
}

func become(real string, env []string) {
	args := slices.Clone(os.Args)
	if strings.Contains(args[0], "/") {
		args[0] = real
	}
	err := syscall.Exec(real, args, env)
	os.Stderr.WriteString("assay-record: cannot start " + real + ": " + err.Error() + "\n")
	os.Exit(127)
}

// findConfig looks beside the link that was called, so it does not depend on the caller's home.
func findConfig(name string) (Config, error) {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	if strings.Contains(os.Args[0], "/") {
		dirs = append([]string{filepath.Dir(os.Args[0])}, dirs...)
	}
	for _, d := range dirs {
		if fi, err := os.Lstat(filepath.Join(d, name)); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			continue
		}
		var c Config
		if b, err := os.ReadFile(filepath.Join(d, settings)); err == nil && json.Unmarshal(b, &c) == nil && c.Real != "" {
			storeDir = c.Store
			return c, nil
		}
	}
	return Config{}, os.ErrNotExist
}

// next finds the command that would have run without the links.
func next(name string) string {
	self, _ := os.Stat("/proc/self/exe")
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 && !os.SameFile(fi, self) {
			return p
		}
	}
	return name
}

func terminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	n, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(fi, n)
}

// withoutDir takes the link directory off PATH, so the command finds only real ones.
func withoutDir(env []string, dir string) []string {
	out := slices.Clone(env)
	for i, kv := range out {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			ps := slices.DeleteFunc(filepath.SplitList(v), func(p string) bool { return filepath.Clean(p) == dir })
			out[i] = "PATH=" + strings.Join(ps, string(os.PathListSeparator))
		}
	}
	return out
}

// readsInput names the calls that read their input to its end anyway. For any other call the input is left alone: reading it here
// would take it away from whatever shares it, such as the rest of a shell loop.
func readsInput(tool string, args []string) bool {
	return tool == "writeguard" || tool == "deskpushguard" || slices.ContainsFunc(args, func(a string) bool { return a == "-" || strings.HasSuffix(a, "=-") })
}

// launch starts the helper as nobody's child: the command must not find one it did not start.
func launch(name string) (r ready, input, begin *os.File) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return
	}
	br, begin, err := os.Pipe()
	if err != nil {
		return
	}
	files := []*os.File{pw, br}
	var feed *os.File
	if readsInput(name, os.Args[1:]) {
		if input, feed, err = os.Pipe(); err != nil {
			return
		}
		files = append(files, os.Stdin, feed)
	}
	c := exec.Command(self, os.Args[1:]...)
	c.Args[0] = "assay-record"
	c.Env = append(os.Environ(), role+"=launch "+name, "ASSAY_RECORD_DIR="+store())
	c.ExtraFiles = files
	err = c.Run()
	pw.Close()
	br.Close()
	if feed != nil {
		feed.Close()
	}
	if err != nil {
		return ready{}, nil, nil
	}
	got := make(chan ready, 1)
	go func() {
		var r ready
		if l, err := bufio.NewReader(pr).ReadBytes('\n'); err == nil {
			json.Unmarshal(l, &r)
		}
		got <- r
	}()
	select {
	case r = <-got:
	case <-time.After(patience):
	}
	return r, input, begin
}
