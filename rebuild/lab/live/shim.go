package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	inside = "ASSAY_RECORD_INSIDE" // set for the command and everything it starts, which belong to its own record
	most   = 32 << 20              // a larger run is not saved
	system = "linux"
)

// shim runs the real command in place of the caller's, and records it when it may. It does not return.
func shim(name string) {
	c, err := readConfig()
	if err != nil {
		os.Stderr.WriteString("assay-record: cannot read its settings, so it cannot find the real " + name + "; take the link directory off PATH\n")
		os.Exit(127)
	}
	real := filepath.Join(c.Real, name)
	env := withoutDir(os.Environ(), c.Shim)
	direct := func(why string) {
		if why != "" {
			note(why)
		}
		err := syscall.Exec(real, os.Args, env)
		os.Stderr.WriteString("assay-record: cannot start " + real + ": " + err.Error() + "\n")
		os.Exit(127)
	}
	switch {
	case !isOn(c), os.Getenv(inside) != "", slices.Contains(never, name):
		direct("")
	case runtime.GOOS != system:
		direct("this system is not supported")
	case terminal(os.Stdin) || terminal(os.Stdout) || terminal(os.Stderr):
		direct("run by hand in a terminal")
	case count(name) >= c.Max:
		direct("enough runs of this command")
	}
	r, err := prepare(c, name, env)
	if err != nil {
		direct("could not prepare: " + err.Error())
	}
	os.Exit(r.run(real, direct))
}

func count(name string) int {
	m, _ := filepath.Glob(filepath.Join(store(), "runs", name+"-live-*.json.gz"))
	return len(m)
}

func terminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0 && !sameAsNull(fi)
}

func sameAsNull(fi os.FileInfo) bool {
	n, err := os.Stat(os.DevNull)
	return err == nil && os.SameFile(fi, n)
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

type recording struct {
	cfg   Config
	rec   Record
	clean *cleaner
	proxy *Proxy
	env   []string
	bad   error // why this run cannot be saved, found before it started
	tmp   string
}

var caFiles = []string{"/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt", "/etc/ssl/ca-bundle.pem", "/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem", "/etc/ssl/cert.pem"}

// prepare looks at the caller's situation without changing it.
func prepare(cfg Config, name string, env []string) (*recording, error) {
	k, err := salt()
	if err != nil {
		return nil, errors.New("no salt")
	}
	r := &recording{cfg: cfg, clean: &cleaner{salt: k}}
	r.rec = Record{ID: newID(name), Tool: name, Args: slices.Clone(os.Args[1:]), Env: map[string]string{}, Home: map[string]string{}, Source: "real", Clock: time.Now().Unix()}
	if r.rec.Args == nil {
		r.rec.Args = []string{}
	}
	roots, git := "", ""
	for _, kv := range env {
		n, v, _ := strings.Cut(kv, "=")
		switch {
		case n == "SSL_CERT_FILE":
			roots = v
		case n == "GIT_SSL_CAINFO":
			git = v
		}
		if nameRE.MatchString(n) {
			r.clean.learn(v)
			if (n == "GH_TOKEN" || n == "GITHUB_TOKEN") && v != "" {
				r.rec.Env[n] = "$LAB_TOKEN"
			}
			continue
		}
		if n != "ASSAY_RECORD_DIR" && (strings.HasPrefix(n, "DESK_") || strings.HasPrefix(n, "ASSAY_") || strings.HasPrefix(n, "WRITEGUARD_") || n == "CLAUDE_PROJECT_DIR") {
			r.rec.Env[n] = v
		}
	}
	for _, n := range []string{"NO_PROXY", "no_proxy"} {
		for _, h := range strings.Split(os.Getenv(n), ",") {
			h = strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "*"), ".")
			if n := strings.TrimSpace(os.Getenv(n)); n == "*" || h != "" && slices.ContainsFunc(cfg.Hosts, func(f string) bool { return f == h || strings.HasSuffix(f, "."+h) }) {
				return nil, errors.New("the forge is exempt from the proxy")
			}
		}
	}
	if git != "" && git != roots {
		return nil, errors.New("git has its own certificate file")
	}
	for _, f := range caFiles {
		if roots == "" {
			if _, err := os.Stat(f); err == nil {
				roots = f
			}
		}
	}
	ca, err := os.ReadFile(roots)
	if err != nil {
		return nil, errors.New("no certificate file")
	}
	r.home()
	if err := r.checkout(env); err != nil {
		r.bad = err
	}
	if r.proxy, err = newProxy(cfg, r.clean); err != nil {
		return nil, errors.New("no proxy")
	}
	if r.tmp, err = os.MkdirTemp("", "assay-record"); err != nil {
		return nil, errors.New("no temporary directory")
	}
	bundle := filepath.Join(r.tmp, "ca.pem")
	if err := os.WriteFile(bundle, append(append(ca, '\n'), r.proxy.pem()...), 0o600); err != nil {
		os.RemoveAll(r.tmp)
		return nil, errors.New("no certificate copy")
	}
	set := map[string]string{"HTTPS_PROXY": r.proxy.addr(), "https_proxy": r.proxy.addr(), "SSL_CERT_FILE": bundle, "GIT_SSL_CAINFO": bundle, "CURL_CA_BUNDLE": bundle, inside: "1"}
	r.env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool { n, _, _ := strings.Cut(kv, "="); _, ok := set[n]; return ok })
	for k, v := range set {
		r.env = append(r.env, k+"="+v)
	}
	return r, nil
}

// home saves the desk's settings files. Keys and tokens are not opened for saving, but their values are learned so that they can be removed.
func (r *recording) home() {
	h, err := os.UserHomeDir()
	if err != nil {
		return
	}
	root := filepath.Join(h, ".config/assay")
	if d := os.Getenv("ASSAY_CONFIG_HOME"); d != "" {
		root = d
	}
	n := 0
	filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return nil
		}
		fi, err := e.Info()
		if err != nil || fi.Size() > 256<<10 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		ext := strings.ToLower(filepath.Ext(p))
		cached := tokenRE.Match(b) && !pemRE.Match(b) // a stored forge token: saved with a dummy in its place, so that a replay finds one too
		if nameRE.MatchString(rel) || slices.Contains([]string{".pem", ".key", ".p12", ".jwt", ".age"}, ext) || pemRE.Match(b) || tokenRE.Match(b) {
			if fi.Size() < 16<<10 {
				r.clean.learn(string(b))
				for _, l := range strings.Split(string(b), "\n") {
					if _, v, ok := strings.Cut(l, "="); ok {
						l = v
					}
					if l = strings.Trim(strings.TrimSpace(l), `"'`); len(l) >= 16 && !strings.HasPrefix(l, "-----") {
						r.clean.learn(l)
					}
				}
			}
			if !cached {
				return nil
			}
		}
		if !strings.HasSuffix(rel, ".log") && !strings.HasPrefix(rel, "perf") && utf8.Valid(b) && n+len(b) < 2<<20 {
			if s, ok := onlyListed(string(b), ext, r.cfg.Repos); ok {
				n += len(s)
				r.rec.Home[".config/assay/"+filepath.ToSlash(rel)] = s
				if ext == ".env" {
					r.clean.others(s, r.cfg.Repos)
				}
			}
		}
		return nil
	})
	r.clean.paths = append(r.clean.paths, h, "/w/home")
}

var repoField = regexp.MustCompile(`"repo[A-Za-z_]*"\s*:\s*"([^"]*/[^"]*)"`)

// onlyListed takes out what a settings file says about repositories not on the list: whole lines of a line-by-line log, and any other
// file that has such a field altogether.
func onlyListed(s, ext string, repos []string) (string, bool) {
	foreign := func(s string) bool {
		return slices.ContainsFunc(repoField.FindAllStringSubmatch(s, -1), func(m []string) bool { return !slices.Contains(repos, strings.ToLower(m[1])) })
	}
	if ext != ".jsonl" {
		return s, !foreign(s)
	}
	return strings.Join(slices.DeleteFunc(strings.SplitAfter(s, "\n"), foreign), ""), true
}

// checkout notes which commit the command ran at. Local changes are never saved, only the fact that there were some.
func (r *recording) checkout(env []string) error {
	git := func(args ...string) (string, error) {
		c := exec.Command("git", args...)
		c.Env = append(slices.Clone(env), "GIT_OPTIONAL_LOCKS=0")
		b, err := c.Output()
		return strings.TrimSpace(string(b)), err
	}
	r.rec.Dir = "home"
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil // not in a checkout
	}
	remote, err := git("config", "--get", "remote.origin.url")
	if err != nil {
		return errors.New("the checkout has no origin")
	}
	remote = strings.TrimSuffix(strings.ToLower(remote), ".git")
	if !slices.ContainsFunc(r.cfg.Repos, func(n string) bool { return strings.HasSuffix(remote, "/"+n) || strings.HasSuffix(remote, ":"+n) }) {
		return errors.New("the checkout is of a repository not on the list")
	}
	if r.rec.Commit, err = git("rev-parse", "--verify", "HEAD"); err != nil {
		return errors.New("the checkout has no commit")
	}
	on, err := git("branch", "-r", "--contains", r.rec.Commit)
	r.rec.Live.Unpushed = err != nil || on == ""
	st, err := git("status", "--porcelain")
	r.rec.Live.Dirty = err != nil || st != ""
	dir, _ := os.Getwd()
	rel, err := filepath.Rel(top, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = "."
	}
	r.rec.Dir = filepath.ToSlash(filepath.Join("assay", rel))
	r.clean.paths = append([]string{top, "/w/assay"}, r.clean.paths...)
	return nil
}

// readsInput names the calls that read their input to its end anyway. For any other call the input is left alone: reading it here
// would take it away from whatever shares it, such as the rest of a shell loop.
func readsInput(tool string, args []string) bool {
	return tool == "writeguard" || tool == "deskpushguard" || slices.ContainsFunc(args, func(a string) bool { return a == "-" || strings.HasSuffix(a, "=-") })
}

// tee passes everything on as it comes, and keeps a copy up to the limit.
type tee struct {
	to   io.Writer
	mu   sync.Mutex
	b    bytes.Buffer
	over bool
}

func (t *tee) Write(p []byte) (int, error) {
	n, err := t.to.Write(p)
	t.mu.Lock()
	if t.b.Len()+len(p) > most {
		t.over = true
	} else {
		t.b.Write(p)
	}
	t.mu.Unlock()
	return n, err
}

func (r *recording) run(real string, direct func(string)) int {
	defer os.RemoveAll(r.tmp)
	defer r.proxy.close()
	// The kernel ties the death signal to the thread that starts the command, so this one must stay.
	runtime.LockOSThread()
	cmd := &exec.Cmd{Path: real, Args: os.Args, Env: r.env}
	dieWithParent(cmd)
	in := &tee{to: io.Discard}
	out, errs := &tee{to: os.Stdout}, &tee{to: os.Stderr}
	if readsInput(r.rec.Tool, os.Args[1:]) {
		pr, pw, err := os.Pipe()
		if err != nil {
			os.RemoveAll(r.tmp)
			direct("no pipe")
		}
		cmd.Stdin = pr
		defer pr.Close()
		go func() { io.Copy(pw, io.TeeReader(os.Stdin, in)); pw.Close() }()
	} else {
		cmd.Stdin = os.Stdin
	}
	cmd.Stdout, cmd.Stderr = out, errs
	sig := make(chan os.Signal, 8)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGUSR1, syscall.SIGUSR2)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(r.tmp)
		direct("could not start under the recorder")
	}
	go func() {
		for s := range sig {
			cmd.Process.Signal(s)
		}
	}()
	cmd.Wait()
	signal.Reset()
	code := cmd.ProcessState.ExitCode()
	func() {
		defer func() {
			if recover() != nil {
				note("the recorder failed")
			}
		}()
		if why := r.finish(code, in, out, errs); why != "" {
			note(why)
		}
	}()
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		os.RemoveAll(r.tmp)
		syscall.Kill(os.Getpid(), ws.Signal()) // end the way the command ended
		time.Sleep(time.Second)
		return 128 + int(ws.Signal())
	}
	return code
}

// finish cleans the run and saves it, or says why it did not.
func (r *recording) finish(code int, in, out, errs *tee) string {
	in.mu.Lock()
	defer in.mu.Unlock()
	p := r.proxy
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case r.bad != nil:
		return r.bad.Error()
	case p.bad != "":
		return p.bad
	case code < 0:
		return "stopped by a signal"
	case in.over || out.over || errs.over:
		return "too large"
	case !utf8.Valid(in.b.Bytes()) || !utf8.Valid(out.b.Bytes()) || !utf8.Valid(errs.b.Bytes()):
		return "not text"
	}
	c := r.clean
	if u := os.Getenv("USER"); len(u) > 3 {
		c.paths = append(c.paths, "/"+u+"/", "/lab/")
	}
	if h, err := os.Hostname(); err == nil && len(h) > 3 && h != "localhost" {
		c.paths = append(c.paths, h, "lab-host")
	}
	for _, e := range p.seen { // what was minted during the run must be known before anything is cleaned
		e.learn(c)
	}
	v := &r.rec
	known := &nodes{}
	for i := range v.Args {
		v.Args[i] = c.text(v.Args[i])
	}
	v.Stdin, v.Live.Stdout, v.Live.Stderr, v.Live.Exit = c.text(in.b.String()), c.text(out.b.String()), c.text(errs.b.String()), code
	for _, m := range []map[string]string{v.Env, v.Home} {
		for k, s := range m {
			if s != "$LAB_TOKEN" {
				m[k] = c.text(s)
			}
		}
	}
	for _, e := range p.seen {
		if why := e.finish(r.cfg.Repos, c, known); why != "" {
			return why
		}
		v.Tape = append(v.Tape, e.Exchange)
	}
	v.Live.Tunnels = slices.Sorted(keysOf(p.tunnels))
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "could not be written"
	}
	if c.leaks(b.Bytes()) {
		return "a secret was still there after cleaning"
	}
	if save(*v, b.Bytes()) != nil {
		return "could not be written"
	}
	return ""
}
