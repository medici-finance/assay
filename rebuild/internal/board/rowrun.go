package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// Running one Verify row: in a fresh shell, without the network where its class says so, and never longer than the
// time given. What could not run is told apart from what failed, with the reason.

const (
	rowShellEnv     = "ASSAY_VERIFY_SHELL"
	shellProbeWait  = 30 * time.Second
	tailLines       = 20
	tailBytes       = 2048
	OfflineVerb     = "__verifyrun-netns"
	netnsRefusal    = 125
	netnsRefuseMark = "verifyrun-netns: REFUSED: "
)

var wslLauncherRe = regexp.MustCompile(`(?i)execvpe\(/bin/bash\)|CreateProcessCommon`)

// rowRunner is how the rows of one run are run.
type rowRunner struct {
	bash, noShell string // the shell, or why there is none
	timeout       time.Duration
	sandbox       string
	ci            bool
	env           []string // nil is the caller's own
	stop          context.Context
	capture       func(id string, output []byte) error
	streams       [2]*bytes.Buffer // where a row's two outputs go when they are kept apart
	reads         *readRecorder
	admitted      *admittedRun // nil outside one
	rules         *standingRules
	forgeLint     bool
	servers       bool   // rows may have a database server started for them
	image         string // the container's, for their record
	approved      bool   // this container was found to have no way out
	refused       string // why it was not
}

// rowResult is what became of a command.
type rowResult struct {
	exit     int
	output   []byte
	unrun    bool
	why      string
	stages   []int // the exits of the last pipeline
	reads    string
	redact   *strings.Replacer
	serviced bool // it ran beside a database server of its own

	forge, service, origin string // what goes before the verdict's note
}

func unrun(format string, a ...any) rowResult {
	return rowResult{exit: -1, unrun: true, why: fmt.Sprintf(format, a...)}
}

func (p *rowRunner) environ() []string {
	if p.env != nil {
		return p.env
	}
	return os.Environ()
}

// with is a copy of the runner that gives its rows another environment.
func (p rowRunner) with(env []string) *rowRunner {
	p.env = env
	return &p
}

func probeShell(bash string) (ok bool, said string) {
	ctx, cancel := context.WithTimeout(context.Background(), shellProbeWait)
	defer cancel()
	out, err := exec.CommandContext(ctx, bash, "-o", "pipefail", "-c", "exit 0").CombinedOutput()
	return err == nil && ctx.Err() == nil, shellSaid(out)
}

func shellSaid(out []byte) string {
	s := strings.Join(strings.Fields(string(out)), " ")
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	switch {
	case s == "":
		return ""
	case wslLauncherRe.MatchString(s):
		return " (looks like the Windows WSL launcher with no distro installed): " + s
	}
	return ": " + s
}

// findShell settles on a bash that knows pipefail: the one on PATH, a named one, or Git for Windows's.
func (p *rowRunner) findShell() {
	var tried []string
	try := func(bash, failed string) bool {
		ok, said := probeShell(bash)
		if ok {
			p.bash = bash
		} else {
			tried = append(tried, failed+said)
		}
		return ok
	}
	if path, err := exec.LookPath("bash"); err != nil {
		tried = append(tried, "`bash` is not on PATH")
	} else if try("bash", fmt.Sprintf("`bash` on PATH (%s): probe `bash -o pipefail -c 'exit 0'` failed", path)) {
		return
	}
	if named := strings.TrimSpace(os.Getenv(rowShellEnv)); named == "" {
		tried = append(tried, rowShellEnv+" is unset")
	} else if try(named, fmt.Sprintf("%s=%q: probe failed", rowShellEnv, named)) {
		return
	}
	if runtime.GOOS == "windows" {
		for _, bash := range []string{`C:\Program Files\Git\bin\bash.exe`, `C:\Program Files\Git\usr\bin\bash.exe`, `C:\Program Files (x86)\Git\bin\bash.exe`} {
			if _, err := os.Stat(bash); err != nil {
				tried = append(tried, bash+": not present")
			} else if try(bash, bash+": present but probe failed") {
				return
			}
		}
	}
	p.noShell = "no pipefail-capable POSIX shell could be started (never falling back to PowerShell/cmd): " + strings.Join(tried, "; ")
}

// shellFor is the command line a row's text is given to, or why there is none here.
func (p *rowRunner) shellFor(shell string) (argv []string, why string) {
	const never = " Windows; could-not-run here, never a product-check `fail` and never silently rewritten for another shell (issue #1424)"
	other := runtime.GOOS != "windows"
	switch {
	case shell == "cmd" && other:
		return nil, "cmd not available on this OS (" + runtime.GOOS + ") — the row is marked `cmd` (Windows cmd.exe), which runs only on" + never
	case shell == "pwsh" && other:
		return nil, "pwsh not available on this OS (" + runtime.GOOS + ") — the row is marked `pwsh` (PowerShell), which this fix dispatches only on" + never
	case shell == "cmd":
		return []string{"cmd", "/d", "/s", "/c"}, ""
	case shell == "pwsh":
		return []string{"powershell", "-NoProfile", "-Command"}, ""
	case p.bash == "":
		return nil, "shell bootstrap failed: " + p.noShell
	}
	return []string{p.bash, "-o", "pipefail", "-c"}, ""
}

// runRow runs a row's command in root, inside wrapper when it has one.
func (p *rowRunner) runRow(root string, r VerifyRow, wrapper []string) rowResult {
	if strings.TrimSpace(r.Command) == "" {
		return unrun("the Verify row has no command")
	}
	if left := readLine(r.Command).placeholders(); len(left) > 0 {
		return unrun("unsubstituted placeholder(s) %s — the row cannot run as written", strings.Join(left, ", "))
	}
	if p.admitted != nil {
		return p.runAdmitted(root, r, wrapper)
	}
	return p.start(root, r, wrapper)
}

// runOffline runs a row without the network, or not at all.
func (p *rowRunner) runOffline(root string, r VerifyRow) rowResult {
	wrapper, why := offlineWrapper()
	if why != "" {
		return unrun("check:ci hermetic execution requires a network-off sandbox, unavailable on this host: %s. check:ci rows are re-executed network-off by design (verdict-lane/02, R-6 c.6) — run on a Linux runner that provides `unshare --net`", why)
	}
	return netnsRefused(p.runRow(root, r, wrapper))
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// start gives the command to its shell, with a trap that leaves the exits of its last pipeline in a file.
func (p *rowRunner) start(root string, r VerifyRow, wrapper []string) rowResult {
	shell, why := p.shellFor(r.Shell)
	if why != "" {
		return unrun("%s", why)
	}
	posix := !in(r.Shell, "cmd", "pwsh")
	ctx, cancel := context.WithTimeout(p.parent(), p.timeout)
	defer cancel()
	text, stages := strings.ReplaceAll(r.Command, `\|`, "|"), ""
	if posix && runtime.GOOS != "windows" {
		dir := ""
		if p.admitted != nil {
			dir = p.admitted.row
		}
		if f, err := os.CreateTemp(dir, "verifyrun-stages-*"); err == nil {
			f.Close()
			stages = f.Name()
			defer os.Remove(stages)
			text = "__assay_stages=" + shellQuote(stages) + `; trap '{ echo "${PIPESTATUS[*]}" >"$__assay_stages"; } 2>/dev/null' EXIT; ` + text
		}
	}
	argv := append(slices.Concat(wrapper, shell), text)
	var out []byte
	var err error
	reads, traced := "", false
	if p.reads != nil && posix {
		out, err, reads, traced = p.reads.trace(ctx, p.command(ctx, root, argv, r.Shell), len(wrapper) > 0)
	}
	if !traced {
		out, err = p.finish(ctx, p.command(ctx, root, argv, r.Shell))
	}
	res := p.outcome(ctx, posix, out, err)
	if !res.unrun {
		res.reads, res.stages = reads, readStages(stages, res.exit)
	}
	return res
}

func (p *rowRunner) command(ctx context.Context, root string, argv []string, shell string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append([]string{}, p.environ()...)
	cmd.Dir = root
	killWithChildren(cmd)
	if shell == "cmd" {
		plainCommandLine(cmd, argv)
	}
	return cmd
}

// finish runs a command to its end. The kill at the deadline reaches what the command left behind too.
func (p *rowRunner) finish(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
	var both bytes.Buffer
	cmd.Stdout, cmd.Stderr = &both, &both
	if p.streams[0] != nil {
		cmd.Stdout, cmd.Stderr = p.streams[0], p.streams[1]
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	release := context.AfterFunc(ctx, func() { cmd.Cancel() })
	defer release()
	err := cmd.Wait()
	return both.Bytes(), err
}

// exitCode is the exit of a command the recorder ran.
type exitCode int

func (e exitCode) Error() string { return "exit status " + strconv.Itoa(int(e)) }

func (p *rowRunner) outcome(ctx context.Context, posix bool, out []byte, err error) rowResult {
	res := rowResult{exit: -1, output: out, unrun: true}
	var exited *exec.ExitError
	var traced exitCode
	switch {
	case p.interrupted() != "":
		res.why = p.interrupted() + " — the row was stopped and no verdict was produced"
		return res
	case ctx.Err() == context.DeadlineExceeded:
		res.why = fmt.Sprintf("timed out after %s — no verdict was produced", p.timeout)
		return res
	case err == nil:
		res.exit = 0
	case errors.As(err, &exited):
		res.exit = exited.ExitCode()
	case errors.As(err, &traced):
		res.exit = int(traced)
	default:
		res.why = "could not start a shell: " + err.Error()
		return res
	}
	switch {
	case posix && (res.exit == 126 || res.exit == 127):
		res.why = fmt.Sprintf("the shell could not execute the command (exit %d)", res.exit)
	case posix && res.exit != 0 && wslLauncherRe.Match(out):
		res.why = "shell bootstrap failed (Windows WSL launcher, no distro installed)" + shellSaid(out)
	default:
		res.unrun = false
	}
	return res
}

// readStages reads the exits the trap wrote; none when they do not add up to the row's own.
func readStages(file string, exit int) (stages []int) {
	if file == "" {
		return nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	last := 0
	for _, f := range strings.Fields(string(raw)) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 || n > 255 {
			return nil
		}
		if stages = append(stages, n); n != 0 {
			last = n
		}
	}
	if last != exit {
		return nil
	}
	return stages
}

// interrupted by a signal: the run stops, and its context says by which.
type interruption struct{ os.Signal }

func (s interruption) Error() string {
	names := map[os.Signal]string{os.Interrupt: "SIGINT", syscall.SIGTERM: "SIGTERM", syscall.SIGHUP: "SIGHUP"}
	if name := names[s.Signal]; name != "" {
		return "interrupted by " + name
	}
	return "interrupted by " + s.Signal.String()
}

// watchSignals ends the context at the first signal; a second one has its usual effect.
func watchSignals() (ctx context.Context, release func()) {
	ctx, cancel := context.WithCancelCause(context.Background())
	came, done := make(chan os.Signal, 1), make(chan struct{})
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			signal.Notify(came, s)
		}
	}
	go func() {
		select {
		case s := <-came:
			signal.Stop(came)
			cancel(interruption{s})
		case <-done:
		}
	}()
	return ctx, func() {
		signal.Stop(came)
		close(done)
		cancel(nil)
	}
}

func (p *rowRunner) parent() context.Context {
	if p.stop != nil {
		return p.stop
	}
	return context.Background()
}

func (p *rowRunner) interrupted() string {
	var by interruption
	if errors.As(context.Cause(p.parent()), &by) {
		return by.Error()
	}
	return ""
}

// offlineWrapper is the command that runs another in a network of its own, by way of this program's helper.
func offlineWrapper() (argv []string, why string) {
	if runtime.GOOS != "linux" {
		return nil, "the network sandbox uses `unshare --net`, a Linux facility, and this host is " + runtime.GOOS
	}
	unshare, err := exec.LookPath("unshare")
	if err != nil {
		return nil, "`unshare` is not on PATH"
	}
	argv = []string{unshare, "--net", "--map-root-user"}
	if err := exec.Command(argv[0], append(argv[1:], "true")...).Run(); err != nil {
		return nil, "`unshare --net --map-root-user` failed on this host (" + err.Error() + ") — unprivileged user namespaces may be disabled"
	}
	self, err := os.Executable()
	if err != nil {
		return nil, "cannot locate the statusgen executable to run the in-namespace helper: " + err.Error()
	}
	outside, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		return nil, "cannot read this process's network namespace id: " + err.Error()
	}
	argv = append(argv, self, OfflineVerb, outside)
	if out, err := exec.Command(argv[0], append(slices.Clone(argv[1:]), "true")...).CombinedOutput(); err != nil {
		return nil, "the network-off sandbox helper failed its probe (" + err.Error() + "): " + strings.TrimSpace(string(out))
	}
	return argv, ""
}

func netnsRefused(res rowResult) rowResult {
	_, said, found := strings.Cut(string(res.output), netnsRefuseMark)
	if res.unrun || res.exit != netnsRefusal || !found {
		return res
	}
	said, _, _ = strings.Cut(said, "\n")
	res.unrun = true
	res.why = "the check:ci network-off sandbox refused to run the row: " + strings.TrimSpace(said) + " — no verdict was produced, and the row is never re-run outside the sandbox"
	return res
}

// onlyLoopback is why this process may still reach a network, or "".
func onlyLoopback() string {
	all, err := net.Interfaces()
	if err != nil {
		return "the network interfaces could not be read (" + err.Error() + ")"
	}
	var up []string
	for _, i := range all {
		if i.Flags&net.FlagUp != 0 && i.Flags&net.FlagLoopback == 0 {
			up = append(up, i.Name)
		}
	}
	if len(up) == 0 {
		return ""
	}
	return "non-loopback interface(s) up: " + strings.Join(up, ", ")
}

var (
	lastNumberRe = regexp.MustCompile(`(\d+)\D*$`)
	testResultRe = regexp.MustCompile(`^--- (?:PASS|FAIL|SKIP): (\S+)$`)
)

// verdict holds a result to the row's Expect cell.
func (e expectation) verdict(res rowResult) (state, note string) {
	owed := e.owed()
	switch {
	case res.unrun:
		return stateNotRun, res.why
	case e.invalid:
		return stateNotRun, "Expect names a number too large to read; the row is not decided on the rest of the cell"
	case e.undecided():
		return stateNotRun, fmt.Sprintf("expect: names %s only in prose, not as a leading or marked exit clause, and nothing else in the Expect cell is decidable — the required exit is undecided; lead the cell with the exit the command must return, or quote a code the program under test returns and add an output assertion (#8389)", e.loose)
	case res.exit != owed && slices.Contains(e.unknowns, res.exit):
		return stateNotRun, fmt.Sprintf("exit %d, which the Expect cell declares as could-not-check — the command ran and reported that it did not look, so the row has no verdict", res.exit)
	case res.exit != owed:
		if n, ok := lastNumber(res.output); owed == 0 && e.atLeast >= 0 && ok && n == 0 {
			if note := stageNotRun(res.stages, e.atLeast); note != "" {
				return stateNotRun, note
			}
		}
		return stateFail, fmt.Sprintf("exit %d, expected %d", res.exit, owed)
	case e.line != "" && !hasLine(res.output, e.line):
		return stateFail, fmt.Sprintf("no output line equals %q", e.line)
	}
	if e.atLeast >= 0 {
		n, ok := lastNumber(res.output)
		if !ok {
			return stateNotRun, fmt.Sprintf("Expect requires a count ≥ %d but the output carries no number to read", e.atLeast)
		}
		if n < e.atLeast {
			return stateFail, fmt.Sprintf("count %d is below the expected minimum %d", n, e.atLeast)
		}
	}
	for _, c := range e.claims {
		if c.absent && bytes.Contains(res.output, []byte(c.literal)) {
			return stateFail, fmt.Sprintf("output contains %q, which Expect forbids", c.literal)
		}
		if !c.absent && !c.shown(res.output) {
			return stateFail, fmt.Sprintf("output does not contain %q", c.literal)
		}
	}
	if e.unread {
		return stateNotRun, "Expect states an output-contains clause whose literal cannot be read (quote it in backticks), so the row is not decided on its exit status"
	}
	if !e.decidable() {
		return statePass, "expect: exit-status only (nothing else in the Expect cell is machine-decidable — the output hash is the record a reviewer weighs)"
	}
	return statePass, ""
}

func hasLine(output []byte, want string) bool {
	for line := range strings.SplitSeq(string(output), "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// shown is whether the output holds the literal. A test's result line must be that test's own.
func (c outputClaim) shown(output []byte) bool {
	m := testResultRe.FindStringSubmatch(c.literal)
	if m == nil {
		return bytes.Contains(output, []byte(c.literal))
	}
	for line := range strings.SplitSeq(string(output), "\n") {
		if strings.Contains(m[1], "/") {
			line = strings.TrimLeft(line, " \t")
		}
		if strings.HasPrefix(line, c.literal+" (") {
			return true
		}
	}
	return false
}

// lastNumber is the last number of the last line that is not blank.
func lastNumber(output []byte) (int, bool) {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	m := lastNumberRe.FindStringSubmatch(strings.TrimSpace(lines[len(lines)-1]))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// stageNotRun explains a count of nothing by an earlier stage of the pipeline that never ran.
func stageNotRun(stages []int, least int) string {
	for i := 0; i+1 < len(stages); i++ {
		meaning := map[int]string{126: "execute", 127: "find"}[stages[i]]
		if meaning == "" {
			continue
		}
		all := strings.ReplaceAll(strings.Trim(fmt.Sprint(stages), "[]"), " ", ",")
		return fmt.Sprintf("pipeline stage %d of %d exited %d (stage exits %s) and the last stage counted 0 against a minimum of %d: exit %d is the status a POSIX shell gives a command it could not %s",
			i+1, len(stages), stages[i], all, least, stages[i], meaning)
	}
	return ""
}

// tail is the end of a failing row's output for the console, with nothing in it a terminal would act on.
func (res rowResult) tail(state string) string {
	if res.exit < 2 && state != stateFail || len(res.output) == 0 {
		return ""
	}
	out := string(res.output)
	if res.redact != nil {
		out = res.redact.Replace(out)
	}
	if out = strings.TrimRight(out, "\n"); len(out) > tailBytes {
		out = out[len(out)-tailBytes:]
		for len(out) > 0 && !utf8.RuneStart(out[0]) {
			out = out[1:]
		}
	}
	lines := strings.Split(out, "\n")
	lines = lines[max(0, len(lines)-tailLines):]
	var b strings.Builder
	fmt.Fprintf(&b, "output tail (exit=%d; last %d line(s) of combined stdout+stderr):\n", res.exit, len(lines))
	for _, l := range lines {
		b.WriteString("  | ")
		for _, r := range l {
			if r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError) {
				fmt.Fprintf(&b, "\\u%04X", r)
			} else {
				b.WriteRune(r)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

func outputSum(output []byte) string { return hexSum(string(output))[:12] }

// removeScratch removes a tree even where a row took its own write permission away.
func removeScratch(dir string) {
	if os.RemoveAll(dir) == nil {
		return
	}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(p, 0o700)
		}
		return nil
	})
	os.RemoveAll(dir)
}

// EnterOffline is the internal verb that runs a command inside the network sandbox. It returns only to refuse.
func EnterOffline(args []string, _, stderr io.Writer) int {
	fmt.Fprintln(stderr, netnsRefuseMark+enterOffline(args))
	return netnsRefusal
}
