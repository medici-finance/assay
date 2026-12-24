package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Case is one recorded command run: everything the command could observe.
type Case struct {
	ID     string            `json:"id"`
	Tool   string            `json:"tool"`
	Args   []string          `json:"args"`
	Stdin  string            `json:"stdin,omitempty"`
	Env    map[string]string `json:"env,omitempty"`
	Commit string            `json:"commit,omitempty"` // checkout of the assay repo at /w/assay; empty = no repo
	Dir    string            `json:"dir,omitempty"`    // working directory under /w, default assay
	Home   map[string]string `json:"home,omitempty"`   // files under /w/home, laid down before the run
	Files  map[string]string `json:"files,omitempty"`  // files under /w, laid down before the run
	Setup  string            `json:"setup,omitempty"`  // shell run in the workspace before the command
	Source string            `json:"source"`           // real | replay-commit | made-up
	Note   string            `json:"note,omitempty"`
	Clock  int64             `json:"clock,omitempty"` // unix time the run happened at; replays start there
	Tape   []Exchange        `json:"tape,omitempty"`
	Expect *Result           `json:"expect,omitempty"` // what the old build did, when replaying it is too dear to repeat
}

type Result struct {
	Stdout, Stderr string
	Exit           int
	Files          map[string]string // path under /w -> content (or sha256 when large/binary), "deleted" for a removal
	Reads, Writes  []string          // forge requests; reads sorted, writes in order
	Misses         []string
	Wall, CPU      time.Duration
	Start, End     time.Time
	Shift          time.Duration // lab clock minus wall clock
}

type Lab struct{ Mirror, Trees, Scratch string }

func sh(dir string, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Dir = dir
	if b, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, b)
	}
	return nil
}

// tree returns a read-only lower layer holding the repo at commit, made once per commit.
func (l Lab) tree(commit string) (string, error) {
	if commit == "" {
		d := filepath.Join(l.Trees, "empty")
		return d, os.MkdirAll(filepath.Join(d, "home"), 0o755)
	}
	d := filepath.Join(l.Trees, commit)
	if _, err := os.Stat(d + ".ok"); err == nil {
		return d, nil
	}
	if err := os.MkdirAll(l.Trees, 0o755); err != nil {
		return "", err
	}
	lock, err := os.OpenFile(d+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	if _, err := os.Stat(d + ".ok"); err == nil {
		return d, nil
	}
	os.RemoveAll(d)
	r := filepath.Join(d, "assay")
	for _, c := range [][]string{
		{"clone", "-q", "--shared", "--no-checkout", l.Mirror, r},
		{"-C", r, "remote", "set-url", "origin", "https://github.com/medici-finance/assay.git"},
		{"-C", r, "for-each-ref", "--format=delete %(refname)", "refs/remotes", "refs/tags"},
		{"-C", r, "update-ref", "refs/remotes/origin/main", commit},
		{"-C", r, "checkout", "-q", "-B", "main", commit},
	} {
		if c[2] == "for-each-ref" { // drop every other ref so a run at an old commit cannot see the future
			out, err := exec.Command("git", c...).Output()
			if err != nil {
				return "", err
			}
			u := exec.Command("git", "-C", r, "update-ref", "--stdin", "--no-deref")
			u.Stdin = bytes.NewReader(out)
			if b, err := u.CombinedOutput(); err != nil {
				return "", fmt.Errorf("drop refs: %w: %s", err, b)
			}
			continue
		}
		if err := sh("", "git", c...); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Join(d, "home"), 0o755); err != nil {
		return "", err
	}
	return d, os.WriteFile(d+".ok", nil, 0o644)
}

// run executes c with the given bin directories first on PATH. Every run sees the same
// absolute paths (/w/assay, /w/home, /w/bin) through a private mount namespace, and what it
// writes is exactly the overlay's upper layer.
func (l Lab) run(c Case, bins []string, replay bool, timeout time.Duration) (*Result, []Exchange, error) {
	lower, err := l.tree(c.Commit)
	if err != nil {
		return nil, nil, err
	}
	os.MkdirAll(l.Scratch, 0o755)
	d, err := os.MkdirTemp(l.Scratch, "run")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(d)
	for _, s := range []string{"seed", "up", "work", "bin", "tmp"} {
		os.MkdirAll(filepath.Join(d, s), 0o755)
	}
	put := func(rel, body string) error {
		p := filepath.Join(d, "seed", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if strings.HasPrefix(body, "#!") {
			mode = 0o755
		}
		return os.WriteFile(p, []byte(body), mode)
	}
	os.MkdirAll(filepath.Join(d, "seed/home"), 0o700)
	os.Chmod(filepath.Join(d, "seed/home"), 0o700)
	if err := put("home/.gitconfig", "[safe]\n\tdirectory = *\n[user]\n\tname = lab\n\temail = lab@example.invalid\n"); err != nil {
		return nil, nil, err
	}
	for k, v := range c.Home {
		if err := put(filepath.Join("home", k), v); err != nil {
			return nil, nil, err
		}
	}
	for k, v := range c.Files {
		if err := put(k, v); err != nil {
			return nil, nil, err
		}
	}
	seen := map[string]bool{}
	for _, b := range bins {
		es, err := os.ReadDir(b)
		if err != nil {
			return nil, nil, err
		}
		for _, e := range es {
			if abs, _ := filepath.Abs(filepath.Join(b, e.Name())); !seen[e.Name()] {
				seen[e.Name()] = true
				if err := os.Link(abs, filepath.Join(d, "bin", e.Name())); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	p, err := newProxy(c.Tape, replay)
	if err != nil {
		return nil, nil, err
	}
	p.clock = time.Now()
	if c.Clock != 0 {
		p.clock = time.Unix(c.Clock, 0)
	}
	defer p.ln.Close()
	if err := p.writeCA(filepath.Join(d, "tmp/ca.pem")); err != nil {
		return nil, nil, err
	}
	dir := c.Dir
	if dir == "" {
		dir = "assay"
		if c.Commit == "" {
			dir = "home"
		}
	}
	script := `set -e
mount -t overlay overlay -o "lowerdir=$D/seed:$LOWER,upperdir=$D/up,workdir=$D/work" /w
mkdir -p /w/bin /w/tmp; mount --bind "$D/bin" /w/bin; mount --bind "$D/tmp" /w/tmp; mount --bind /w/tmp /tmp
# Some commands start git without the proxy setting. The forges' own names lead nowhere in here, so such a request cannot leave the lab.
{ cat /etc/hosts; echo 127.0.0.1 github.com api.github.com ssh.github.com uploads.github.com codeload.github.com raw.githubusercontent.com objects.githubusercontent.com gitlab.com; } > /w/tmp/hosts
mount --bind /w/tmp/hosts /etc/hosts; rm /w/tmp/hosts
cd "/w/$DIR"
if [ -n "$SETUP" ]; then sh -ec "$SETUP" >/w/tmp/setup.log 2>&1; fi
unset D LOWER DIR SETUP
exec "$@"`
	args := append([]string{"-m", "--pid", "--fork", "--mount-proc", "sh", "-c", script, "sh", c.Tool}, c.Args...)
	cmd := exec.Command("unshare", args...)
	now := time.Now()
	if c.Clock == 0 {
		c.Clock = now.Unix()
	}
	shift := time.Unix(c.Clock, 0).Sub(time.Unix(now.Unix(), 0))
	env := map[string]string{
		"LAB_CLOCK": fmt.Sprint(c.Clock), "LAB_CLOCK_BASE": fmt.Sprint(now.Unix()),
		"PATH": "/w/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin", "HOME": "/w/home", "TMPDIR": "/w/tmp", "LANG": "C.UTF-8", "TZ": "UTC", "USER": "lab",
		"HTTPS_PROXY": p.addr(), "HTTP_PROXY": p.addr(), "SSL_CERT_FILE": "/w/tmp/ca.pem", "GIT_SSL_CAINFO": "/w/tmp/ca.pem", "CURL_CA_BUNDLE": "/w/tmp/ca.pem",
		"GIT_TERMINAL_PROMPT": "0", "GH_NO_UPDATE_NOTIFIER": "1",
		"D": d, "LOWER": lower, "DIR": dir, "SETUP": c.Setup,
	}
	for k, v := range c.Env {
		if v == "$LAB_TOKEN" { // the live credential when recording, a dummy when replaying
			v = "ghs_" + strings.Repeat("0", 36)
			if !replay {
				v = os.Getenv("GH_TOKEN")
			}
		}
		env[k] = v
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	sort.Strings(cmd.Env)
	cmd.Stdin = strings.NewReader(c.Stdin)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r := &Result{Start: now.Add(shift), Shift: shift, Files: map[string]string{}}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	timer := time.AfterFunc(timeout, func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	cmd.WaitDelay = 5 * time.Second
	cmd.Wait()
	timedOut := !timer.Stop()
	r.Wall = time.Since(now)
	r.End = r.Start.Add(r.Wall)
	if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
		r.CPU = time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
	}
	r.Exit = cmd.ProcessState.ExitCode()
	if timedOut {
		return nil, nil, fmt.Errorf("%s: no answer within %s", c.ID, timeout)
	}
	r.Stdout, r.Stderr = so.String(), se.String()
	p.mu.Lock()
	tape := append([]Exchange(nil), p.Seen...)
	r.Misses = append(r.Misses, p.Misses...)
	p.mu.Unlock()
	for _, e := range tape {
		if e.Method == "GET" || e.Method == "HEAD" || strings.HasSuffix(e.URL, "/graphql") && !strings.Contains(e.Body, `"mutation`) || strings.Contains(e.URL, "/git-upload-pack") {
			r.Reads = append(r.Reads, e.key())
		} else {
			r.Writes = append(r.Writes, e.key())
		}
	}
	sort.Strings(r.Reads)
	for _, root := range []string{"up", "tmp"} {
		base := filepath.Join(d, root)
		filepath.WalkDir(base, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(base, path)
			if root == "tmp" {
				rel = filepath.Join("tmp", rel)
			}
			switch {
			case rel == "tmp/ca.pem" || rel == "tmp/setup.log" || strings.Contains(rel, "assay/.git/") || strings.Contains(rel, ".cache/go-build"):
			case e.Type()&fs.ModeCharDevice != 0:
				r.Files[rel] = "deleted"
			case e.Type().IsRegular():
				b, _ := os.ReadFile(path)
				fi, _ := e.Info()
				s := string(b)
				if len(b) > 1<<20 || bytes.IndexByte(b, 0) >= 0 {
					h := sha256.Sum256(b)
					s = "sha256:" + hex.EncodeToString(h[:])
				}
				r.Files[rel] = fmt.Sprintf("%v\n%s", fi.Mode(), s)
			case e.Type()&fs.ModeSymlink != 0:
				t, _ := os.Readlink(path)
				r.Files[rel] = "-> " + t
			}
			return nil
		})
	}
	return r, tape, nil
}

var (
	rfcRE  = regexp.MustCompile(`\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:?\d\d)?|\b\d{8}T\d{6}Z`)
	durRE  = regexp.MustCompile(`("(?:duration|elapsed|wall|cpu)[A-Za-z_]*"\s*:\s*)[0-9.eE+-]+|\b(?:\d+(?:\.\d+)?(?:ns|µs| ?ms))\b|\b\d+\.\d+s\b`)
	uuidRE = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	tmpRE  = regexp.MustCompile(`(tmp/[A-Za-z_.\-]*?)\d{6,}`)
)

// mask removes the allowed differences and nothing else (see ALLOWED.md): a timestamp
// that falls inside this run's own window, a measured duration, a random identifier.
func (r *Result) mask(s string) string {
	s = rfcRE.ReplaceAllStringFunc(s, func(m string) string {
		for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "20060102T150405Z"} {
			if t, err := time.Parse(f, m); err == nil {
				in := func(t time.Time) bool {
					return t.After(r.Start.Add(-2*time.Second)) && t.Before(r.End.Add(2*time.Second))
				}
				if in(t) || in(t.Add(r.Shift)) { // a child started with a cleaned environment has the wall clock
					return "<now>"
				}
				return m
			}
		}
		return m
	})
	s = durRE.ReplaceAllString(s, "${1}<dur>")
	s = uuidRE.ReplaceAllString(s, "<uuid>")
	return tmpRE.ReplaceAllString(s, "${1}<rand>")
}

// diff lists every way b differs from a after masking; empty means the same behaviour.
func diff(a, b *Result) []string {
	var out []string
	cmp := func(what, x, y string) {
		x, y = a.mask(x), b.mask(y)
		if x == y {
			return
		}
		xl, yl := strings.Split(x, "\n"), strings.Split(y, "\n")
		for i := 0; i < len(xl) || i < len(yl); i++ {
			l, r := "<end>", "<end>"
			if i < len(xl) {
				l = xl[i]
			}
			if i < len(yl) {
				r = yl[i]
			}
			if l != r {
				out = append(out, fmt.Sprintf("%s line %d\n  old: %.600s\n  new: %.600s", what, i+1, l, r))
				return
			}
		}
	}
	if a.Exit != b.Exit {
		out = append(out, fmt.Sprintf("exit old %d new %d", a.Exit, b.Exit))
	}
	cmp("stdout", a.Stdout, b.Stdout)
	cmp("stderr", a.Stderr, b.Stderr)
	cmp("reads", strings.Join(a.Reads, "\n"), strings.Join(b.Reads, "\n"))
	cmp("writes", strings.Join(a.Writes, "\n"), strings.Join(b.Writes, "\n"))
	fa, fb := map[string]string{}, map[string]string{}
	for k, v := range a.Files {
		fa[a.mask(k)] = v
	}
	for k, v := range b.Files {
		fb[b.mask(k)] = v
	}
	names := map[string]bool{}
	for k := range fa {
		names[k] = true
	}
	for k := range fb {
		names[k] = true
	}
	var ks []string
	for k := range names {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		x, okx := fa[k]
		y, oky := fb[k]
		if okx != oky {
			out = append(out, fmt.Sprintf("file %s written by old=%v new=%v", k, okx, oky))
			continue
		}
		cmp("file "+k, x, y)
	}
	return out
}

func loadCase(path string) (c Case, err error) {
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return c, err
	}
	return c, json.NewDecoder(z).Decode(&c)
}

func saveCase(path string, c Case) error {
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	if err := json.NewEncoder(z).Encode(c); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Close()
}
