package kit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// ToolCall is a child process to run. Env defaults to this process's environment.
type ToolCall struct {
	Name string
	Args []string
	Dir  string
	Env  []string
	Perf *perfrec.Context // the context to measure the child under
	Ctx  context.Context  // ends the child, if set
}

type ToolRun struct {
	Name           string
	Args           []string
	Dir            string
	Stdout, Stderr string // trimmed
	ExitCode       int
	Elapsed        time.Duration
	Err            error
}

func Run(c ToolCall) ToolRun {
	cmd := exec.Command(c.Name, c.Args...)
	if c.Ctx != nil {
		cmd = exec.CommandContext(c.Ctx, c.Name, c.Args...)
		cmd.WaitDelay = time.Second
	}
	cmd.Dir = c.Dir
	env := c.Env
	if env == nil {
		env = os.Environ()
	}
	if c.Perf != nil {
		env = perfrec.ContextEnv(env, *c.Perf, true)
	} else {
		env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
			k, _, _ := strings.Cut(kv, "=")
			const parent = "ASSAY_PERF_PARENT_INVOCATION_ID"
			return k == parent || runtime.GOOS == "windows" && strings.EqualFold(k, parent)
		})
	}
	cmd.Env = UnsurfacedEchoEnv(env)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	began := time.Now()
	err := RunProcess(cmd)
	r := ToolRun{Name: c.Name, Args: slices.Clone(c.Args), Dir: c.Dir, Stdout: strings.TrimSpace(out.String()),
		Stderr: strings.TrimSpace(errb.String()), ExitCode: ExitStatusOf(err), Elapsed: time.Since(began), Err: err}
	traceRecord(r)
	return r
}

// RunProcess and OutputProcess run cmd and count it in the performance record.
func RunProcess(cmd *exec.Cmd) error {
	defer countChild(time.Now())
	return cmd.Run()
}

func OutputProcess(cmd *exec.Cmd) ([]byte, error) {
	defer countChild(time.Now())
	return cmd.Output()
}

// ExitStatusOf is a child's exit status; one that never ran is "could not check".
func ExitStatusOf(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err != nil {
		return ExitUnverifiable
	}
	return ExitOK
}

func (r ToolRun) Failed() bool { return r.Err != nil }

func (r ToolRun) CommandLine() string {
	parts := []string{r.Name}
	for _, a := range r.Args {
		if a == "" || strings.ContainsAny(a, " \t\"'") {
			a = fmt.Sprintf("%q", a)
		}
		parts = append(parts, a)
	}
	return Scrub(strings.Join(parts, " "))
}

const noOutput = "(no output)"

// ToolMessage is a desk tool's stderr without its roster echo and unpinned warning.
func ToolMessage(stderr string) string {
	var kept []string
	for line := range strings.SplitSeq(stderr, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, echoPrefix) && !strings.HasPrefix(t, echoPrefix+"REFUSED") ||
			strings.HasPrefix(t, "desk-tools WARNING: running UNPINNED") {
			continue
		}
		kept = append(kept, t)
	}
	return or(strings.Join(kept, "\n"), noOutput)
}

// SaidAll is what the child said on stderr, or on stdout when stderr says nothing.
func (r ToolRun) SaidAll() string {
	msg := ToolMessage(r.Stderr)
	if msg == noOutput && r.Stdout != "" {
		msg = r.Stdout
	}
	return Scrub(msg)
}

// Said is SaidAll on one line: all of git's lines, the first line of anything else.
func (r ToolRun) Said() string {
	msg := r.SaidAll()
	base := strings.ToLower(r.Name[strings.LastIndexAny(r.Name, `/\`)+1:])
	if !strings.Contains(msg, "\n") {
		return msg
	}
	if strings.TrimSuffix(base, ".exe") != "git" {
		return firstLine(msg)
	}
	var kept []string
	for line := range strings.SplitSeq(msg, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			kept = append(kept, t)
		}
	}
	return strings.Join(kept, " | ")
}

// Fail turns a failed run into an error that quotes the child.
func (r ToolRun) Fail(code int, format string, a ...any) *DeskError {
	return r.FailVerbatim(code, fmt.Sprintf(format, a...)+" — "+r.Name+" said: "+r.Said())
}

func (r ToolRun) FailVerbatim(code int, msg string) *DeskError {
	return &DeskError{Code: code, Msg: Scrub(msg), Err: r.Err, Cmd: r.CommandLine(), Stderr: r.SaidAll(), ExitStatus: r.ExitCode}
}

const CalloutOutputLimit = 64 << 10

// Callout is an operator's own policy program. It must be an executable only its owner could have changed.
type Callout struct {
	Path    string
	Timeout time.Duration // DefaultCalloutTimeout when zero
	Env     []string      // this process's environment when nil
}

type CalloutResult struct {
	Stdout, Stderr string
	Truncated      bool // stdout went over the limit
}

func (c Callout) Run(stdin string, args ...string) (CalloutResult, error) {
	if strings.TrimSpace(c.Path) == "" {
		return CalloutResult{}, errors.New("callout: no path configured")
	}
	if !filepath.IsAbs(c.Path) {
		return CalloutResult{}, fmt.Errorf("callout %q is not an absolute path", c.Path)
	}
	if err := checkCallout(c.Path); err != nil {
		return CalloutResult{}, err
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultCalloutTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Path, args...)
	cmd.Stdin, cmd.Env = strings.NewReader(stdin), c.Env
	var out, errb limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	// A grandchild that keeps the pipes open must not outlive the timeout.
	cmd.WaitDelay = 250 * time.Millisecond
	err := RunProcess(cmd)
	res := CalloutResult{Stdout: strings.TrimSpace(out.String()), Stderr: strings.TrimSpace(errb.String()), Truncated: out.over}
	if ctx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("callout %q did not answer within %s", c.Path, timeout)
	}
	if err != nil {
		return res, fmt.Errorf("callout %q failed: %w", c.Path, err)
	}
	return res, nil
}

type limitedBuffer struct {
	bytes.Buffer
	over bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	n := min(len(p), CalloutOutputLimit-l.Len())
	l.over = l.over || n < len(p)
	l.Buffer.Write(p[:n])
	return len(p), nil
}

func checkCallout(path string) error {
	resolved, dirs, err := resolveLinks(path)
	if err != nil {
		return fmt.Errorf("callout %q cannot be read: %w", path, err)
	}
	fi, err := os.Lstat(resolved)
	if err != nil {
		return fmt.Errorf("callout %q cannot be read: %w", path, err)
	}
	name := fmt.Sprintf("%q", path)
	if resolved != path {
		name = fmt.Sprintf("%q (resolved to %q)", path, resolved)
	}
	switch m := fi.Mode(); {
	case m.IsDir():
		return fmt.Errorf("callout %s is a directory", name)
	case !m.IsRegular():
		return fmt.Errorf("callout %s is not a regular file", name)
	case m.Perm()&0o111 == 0:
		return fmt.Errorf("callout %s is not executable (mode %04o)", name, m.Perm())
	case m.Perm()&0o022 != 0:
		return fmt.Errorf("callout %s is group- or world-writable (mode %04o): anything that can "+
			"write it chooses what this gate decides. Fix with `chmod 0755 %s`", name, m.Perm(), resolved)
	}
	for _, dir := range append(dirs, filepath.Dir(path), filepath.Dir(resolved)) {
		fi, err := os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("callout directory %q does not exist", dir)
		}
		if err != nil {
			return fmt.Errorf("callout directory %q cannot be read: %w", dir, err)
		}
		if m := fi.Mode().Perm(); m&0o022 != 0 {
			return fmt.Errorf("callout directory %q is group- or world-writable (mode %04o): the "+
				"executable in it can be REPLACED without ever changing its own mode. "+
				"Fix with `chmod 0755 %s`", dir, m, dir)
		}
	}
	return nil
}

// resolveLinks follows path one component at a time and also returns every directory that holds a link on the way,
// because whoever can write one of those chooses the target.
func resolveLinks(path string) (dest string, linkDirs []string, err error) {
	const maxHops = 40
	separator := func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) }
	volume, root := filepath.VolumeName(path), string(filepath.Separator)
	dest = volume + root
	hops := 0
	for rest := path[len(volume):]; ; {
		rest = strings.TrimLeftFunc(rest, separator)
		if rest == "" {
			return dest, linkDirs, nil
		}
		comp, isDir := rest, false
		if i := strings.IndexFunc(rest, separator); i >= 0 {
			comp, isDir = rest[:i], true
		}
		rest = rest[len(comp):]
		if comp == "." {
			continue
		}
		if comp == ".." {
			dest = filepath.Dir(dest)
			continue
		}
		next := filepath.Join(dest, comp)
		fi, err := os.Lstat(next)
		if err != nil {
			return "", nil, err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			if isDir && !fi.IsDir() {
				return "", nil, fmt.Errorf("%q is not a directory", next)
			}
			dest = next
			continue
		}
		if hops++; hops > maxHops {
			return "", nil, fmt.Errorf("more than %d symbolic links", maxHops)
		}
		linkDirs = append(linkDirs, dest)
		target, err := os.Readlink(next)
		if err != nil {
			return "", nil, err
		}
		if v := filepath.VolumeName(target); v != "" || target != "" && os.IsPathSeparator(target[0]) {
			dest = or(v, volume) + root
			target = target[len(v):]
		}
		rest = target + rest
	}
}

func isAskpass(kv string) bool {
	name, _, _ := strings.Cut(kv, "=")
	return name == "SSH_ASKPASS" || runtime.GOOS == "windows" && strings.EqualFold(name, "SSH_ASKPASS")
}

// IsolatedGitEnv is the environment for a git that must see the repository alone: no inherited git setting, no system file, no prompt.
func IsolatedGitEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(strings.ToUpper(kv), "GIT_") || isAskpass(kv)
	})
	return append(env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_ATTR_NOSYSTEM=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=")
}
