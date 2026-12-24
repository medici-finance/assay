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
	realDir  = ".assay-record.real" // where the real commands are, should the settings be damaged
	patience = 3 * time.Second      // longest wait for the helper before the command runs without it
)

// ready is what the helper tells the shim once it can pass traffic on, or why this run is not recorded.
type ready struct{ ID, Addr, Bundle, Why string }

// shim becomes the real command. When the run is to be recorded, a separate helper passes its forge traffic on; the command itself is
// started in this very process, so its output, signals, exit and children are its own. It does not return.
func shim() {
	env := os.Environ()
	c, name, err := findConfig()
	if c.Real == "" {
		become(next(name), env)
	}
	real := filepath.Join(c.Real, name)
	env = withoutDir(env, c.Shim)
	if err != nil || !isOn(c) || os.Getenv(inside) != "" || slices.Contains(never, name) || runtime.GOOS != "linux" ||
		terminal(os.Stdin) || terminal(os.Stdout) || terminal(os.Stderr) {
		become(real, env)
	}
	var input *os.File
	if readsInput(name, os.Args[1:]) {
		if input, err = takeInput(); err != nil {
			become(real, env)
		}
	}
	r, begin := launch(name, input)
	if r.Addr == "" {
		become(real, env)
	}
	set := map[string]string{"HTTPS_PROXY": r.Addr, "https_proxy": r.Addr, "SSL_CERT_FILE": r.Bundle, "GIT_SSL_CAINFO": r.Bundle, "CURL_CA_BUNDLE": r.Bundle, inside: r.ID}
	env = slices.DeleteFunc(env, func(kv string) bool { n, _, _ := strings.Cut(kv, "="); _, ok := set[n]; return ok })
	for k, v := range set {
		env = append(env, k+"="+v)
	}
	// The helper goes on once it has read this and the pipe is closed, which the start of the command does.
	if _, err := begin.Write([]byte{1}); err != nil {
		env = withoutDir(os.Environ(), c.Shim)
	}
	become(real, env)
}

func become(real string, env []string) {
	args := slices.Clone(os.Args)
	if strings.Contains(args[0], "/") && filepath.Base(args[0]) == filepath.Base(real) {
		args[0] = real
	}
	keepIgnored()
	err := syscall.Exec(real, args, env)
	os.Stderr.WriteString("assay-record: cannot start " + real + ": " + err.Error() + "\n")
	os.Exit(127)
}

// findConfig looks beside the link that was called, so it does not depend on the caller's home. A link may itself have been reached
// through links with other names. The name it gives is the command's own.
func findConfig() (Config, string, error) {
	called, name := os.Args[0], filepath.Base(os.Args[0])
	if !strings.Contains(called, "/") {
		for _, d := range filepath.SplitList(os.Getenv("PATH")) {
			p := filepath.Join(d, name)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
				called = p
				break
			}
		}
	}
	for range 40 {
		d := filepath.Dir(called)
		var c Config
		if b, err := os.ReadFile(filepath.Join(d, settings)); err == nil && json.Unmarshal(b, &c) == nil && c.Real != "" {
			storeDir = c.Store
			return c, filepath.Base(called), nil
		}
		if b, err := os.ReadFile(filepath.Join(d, realDir)); err == nil && len(b) > 0 {
			return Config{Real: string(b), Shim: d}, filepath.Base(called), os.ErrInvalid
		}
		to, err := os.Readlink(called)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(d, to)
		}
		called = to
	}
	return Config{}, name, os.ErrNotExist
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
func launch(name string, input *os.File) (r ready, begin *os.File) {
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
	c := exec.Command(self, os.Args[1:]...)
	c.Args[0] = "assay-record"
	c.Env = append(os.Environ(), role+"=launch "+name, "ASSAY_RECORD_DIR="+store())
	c.ExtraFiles = []*os.File{pw, br}
	if input != nil {
		c.ExtraFiles = append(c.ExtraFiles, input)
	}
	err = c.Start()
	pw.Close()
	br.Close()
	if err != nil {
		return
	}
	got, gone := make(chan ready, 1), make(chan error, 1)
	go func() { gone <- c.Wait() }()
	go func() {
		var r ready
		if l, err := bufio.NewReader(pr).ReadBytes('\n'); err == nil {
			json.Unmarshal(l, &r)
		}
		got <- r
	}()
	late := time.After(patience)
	select {
	case <-gone: // the command must not find a child that it did not start
	case <-late:
		c.Process.Kill()
		<-gone
		return
	}
	select {
	case r = <-got:
	case <-late:
	}
	return r, begin
}
