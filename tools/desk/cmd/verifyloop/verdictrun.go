package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/confinement"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
	"github.com/medici-finance/assay/tools/desk/internal/verifycmd"
)

// This process only composes unsigned results. An unsigned verdict body is never emitted;
// an unsigned PAYLOAD is written only to an explicit `--unsigned-out` file. A separate host
// holds the signing key and verifies the dispatch record after the composer exits.

// rowExec runs one Verify command from `root` and returns its exit code and combined output.
// It is the runner's single side-effecting primitive, injectable so the batch/payload logic
// is unit-testable without spawning shells.
type rowExec func(root, command string) (exit int, output string)

// Both check classes run in the same offline sandbox. No fallback shell
// may inherit the parent process environment or access its home directory.
func shellExec(root, command string) (int, string) {
	return (offlineGo{}).run(root, command)
}

type offlineGo struct{ root, cache string }

// The caller chooses a preinstalled toolchain and a prefilled, credential-free
// module cache. Neither input can be a writable part of the reviewed checkout.
func (g offlineGo) valid(work string) bool {
	if g.root == "" && g.cache == "" {
		return true
	}
	for _, p := range []string{g.root, g.cache} {
		clean, err := filepath.EvalSymlinks(p)
		if err != nil || !filepath.IsAbs(p) || clean != p || filepath.Dir(p) == p || strings.ContainsRune(p, os.PathListSeparator) {
			return false
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return false
		}
		for _, pair := range [][2]string{{work, p}, {p, work}} {
			rel, err := filepath.Rel(pair[0], pair[1])
			if err != nil || filepath.IsLocal(rel) {
				return false
			}
		}
	}
	tool, err := os.Stat(filepath.Join(g.root, "bin", "go"))
	return err == nil && tool.Mode().IsRegular() && tool.Mode().Perm()&0111 != 0
}

func (g offlineGo) run(root, command string) (int, string) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return couldNotRunExit, "invalid runner root"
	}
	work, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return couldNotRunExit, "cannot resolve runner root"
	}
	if !g.valid(work) {
		return couldNotRunExit, "invalid offline toolchain or module cache"
	}
	tmp, err := os.MkdirTemp("", "verify-row-")
	if err != nil {
		return couldNotRunExit, "cannot create verifier scratch"
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	scratch, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return couldNotRunExit, "cannot resolve verifier scratch"
	}
	scope := confinement.Scope{Worktree: work, Scratch: scratch}
	if g.root != "" {
		scope.ReadOnly = []string{g.root, g.cache}
	}
	argv, err := scope.Command([]string{"/bin/sh", "-c", command})
	if err != nil {
		return couldNotRunExit, "cannot isolate verifier row"
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = work
	env := confinement.OfflineEnv(scratch)
	if g.root != "" {
		for i, kv := range env {
			if path, ok := strings.CutPrefix(kv, "PATH="); ok {
				env[i] = "PATH=" + filepath.Join(g.root, "bin") + string(os.PathListSeparator) + path
			}
		}
		env = append(env, "GOROOT="+g.root, "GOMODCACHE="+g.cache, "GOCACHE="+filepath.Join(scratch, "build"), "GOPATH="+filepath.Join(scratch, "go"), "GOENV=off")
	}
	cmd.Env = deskkit.VerifierGitEnv(env)
	out, err := cmd.CombinedOutput()
	return exitCodeOf(err), string(out)
}

// exitCodeOf extracts a process exit code from an exec error: 0 when nil, the real code for
// an *exec.ExitError, and 1 for any other failure (command not found, etc.) — a non-zero
// verdict either way, never a silent PASS.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return 1
}

// verdictRunConfig is the parsed invocation.
type verdictRunConfig struct {
	performance verifyPerformance
	goInputs    offlineGo
	root        string
	repo        string  // owner/name; derived from git origin when empty
	head        string  // commit SHA the rows ran against; derived from git HEAD when empty
	runner      string  // runner identity stamped into provenance (an App bot login)
	session     string  // runner session id
	exec        rowExec // nil => shellExec
	now         func() time.Time
	out         io.Writer // nil => os.Stdout

	// unsignedOut, when set, selects the keyless compose-only mode (--unsigned-out): the
	// canonical payload is written to this NEW file unsigned and no key is ever resolved.
	unsignedOut string
	// writeHook writes the unsigned payload bytes to the file the composer just created.
	// nil => f.Write. Tests set it to fail the write after the create; production never does.
	writeHook func(f *os.File, b []byte) error
	// statHook identifies the file the composer just created. nil => f.Stat. Tests set it to
	// fail so the post-create failure path is exercised; production never does.
	statHook func(f *os.File) (os.FileInfo, error)
}

func (c verdictRunConfig) execFn() rowExec {
	if c.exec != nil {
		return c.exec
	}
	return c.goInputs.run
}

func (c verdictRunConfig) nowFn() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c verdictRunConfig) emit() io.Writer {
	if c.out != nil {
		return c.out
	}
	return os.Stdout
}

// cmdVerdict parses the `verdict` subcommand flags and runs the deterministic runner.
func cmdVerdict(args []string) int {
	return cmdVerdictMeasured(args, verifyPerformance{})
}

func cmdVerdictMeasured(args []string, performance verifyPerformance) int {
	cfg, err := parseVerdictFlags(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}
	cfg.performance = performance
	if err := runVerdict(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}
	return deskkit.ExitOK
}

func parseVerdictFlags(args []string) (verdictRunConfig, error) {
	fs := flag.NewFlagSet("verdict", flag.ContinueOnError)
	root := fs.String("root", ".", "repo root to scan for the Awaiting queue")
	repo := fs.String("repo", "", "owner/name (default: derived from git origin)")
	sha := fs.String("sha", "", "commit SHA the rows ran against (default: git HEAD)")
	runner := fs.String("runner", "", "runner identity stamped into provenance")
	session := fs.String("session", "", "runner session id (default: CLAUDE_SESSION_ID)")
	goRoot := fs.String("go-root", "", "absolute path to the preinstalled offline Go toolchain, paired with --module-cache")
	moduleCache := fs.String("module-cache", "", "absolute path to a prefilled read-only Go module cache, paired with --go-root")
	unsignedOut := fs.String("unsigned-out", "", "write the canonical verdict-v1 payload to this new file UNSIGNED and print its sha256; resolves and reads no key; sign it on the key-holding host with deskverdict sign --expect-sha256")
	if err := fs.Parse(args); err != nil {
		return verdictRunConfig{}, deskkit.RefusedWithCause("verifyloop verdict: bad flags", err)
	}
	if fs.NArg() != 0 || *unsignedOut == "" {
		return verdictRunConfig{}, deskkit.Refused("verifyloop verdict requires --unsigned-out <new file> and no positional arguments")
	}
	if (*goRoot == "") != (*moduleCache == "") {
		return verdictRunConfig{}, deskkit.Refused("specify both --go-root and --module-cache")
	}
	return verdictRunConfig{
		goInputs:    offlineGo{root: *goRoot, cache: *moduleCache},
		root:        *root,
		repo:        *repo,
		head:        *sha,
		runner:      *runner,
		session:     *session,
		unsignedOut: *unsignedOut,
	}, nil
}

// runIdentity derives the repo, head and provenance the payload is stamped with — the explicit
// flag values, else git origin / git HEAD / the session tag / the engine's default runner name.
func runIdentity(cfg verdictRunConfig) (repo, head string, meta sessionMeta) {
	repo = cfg.repo
	if repo == "" {
		repo = deriveRepo(cfg.root)
	}
	head = cfg.head
	if head == "" {
		head = deriveHead(cfg.root)
	}
	session := cfg.session
	if session == "" {
		session = deskkit.SessionTag()
	}
	runner := cfg.runner
	if runner == "" {
		runner = "verify-desk-engine"
	}
	return repo, head, sessionMeta{ID: session, Runner: runner}
}

// runVerdict emits a single canonical payload and digest after all rows exit.
// The host checks the digest against its own dispatch record.
func runVerdict(cfg verdictRunConfig) error {
	if cfg.unsignedOut == "" {
		return deskkit.Refused("verifyloop verdict requires --unsigned-out")
	}
	if cfg.exec == nil {
		if os.Geteuid() <= 0 {
			return deskkit.Refused("run the composer as a dedicated unprivileged account")
		}
		probe := "true"
		if cfg.goInputs.root != "" {
			probe = "go version"
		}
		if code, _ := cfg.execFn()(cfg.root, probe); code != 0 {
			return deskkit.Unverifiable("offline verifier sandbox unavailable", nil)
		}
	}
	path := cfg.unsignedOut
	// Refuse an existing entry (a file, a link, a FIFO — anything) before the queue is read or
	// any row runs, and leave it untouched.
	if _, err := os.Lstat(path); err == nil {
		return deskkit.Refused(fmt.Sprintf(
			"verdict runner: --unsigned-out %s already exists — refusing to replace it; nothing composed, nothing written", path))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return deskkit.Unverifiable(fmt.Sprintf(
			"verdict runner: cannot check --unsigned-out %s before composing; nothing composed, nothing written", path), err)
	}

	repo, head, meta := runIdentity(cfg)

	stopScan := cfg.performance.phase("queue-scan")
	items, err := scanAwaiting(cfg.root, head)
	stopScan()
	if err != nil {
		return deskkit.Unverifiable("cannot read the Awaiting queue", err)
	}
	execFn := cfg.execFn()
	var rows []rowResult
	for _, it := range items {
		stop := cfg.performance.phase("rows")
		rows = append(rows, runBriefRows(cfg.root, it, execFn)...)
		stop()
	}
	out := cfg.emit()
	if len(rows) == 0 {
		if _, err := fmt.Fprintln(out, "verdict runner: no runner-executed (check/check:ci) rows in the Awaiting queue — nothing to compose"); err != nil {
			return deskkit.Unverifiable("cannot report empty verdict queue", err)
		}
		return nil
	}

	payload := composePayload(repo, head, cfg.nowFn(), meta, rows)
	canonical, err := canonicalPayloadBytes(payload)
	if err != nil {
		return deskkit.Unverifiable("cannot canonicalise the verdict payload; nothing written", err)
	}
	data := append(canonical, '\n')
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return deskkit.RefusedWithCause(fmt.Sprintf(
				"verdict runner: --unsigned-out %s appeared while the rows ran — refusing to replace it; the existing entry is untouched and nothing was written", path), err)
		}
		return deskkit.Unverifiable(fmt.Sprintf("verdict runner: cannot create --unsigned-out %s; nothing written", path), err)
	}
	stat := cfg.statHook
	if stat == nil {
		stat = (*os.File).Stat
	}
	created, statErr := stat(f)
	if statErr != nil {
		// Nothing has been written yet, so the file it created is still empty.
		_ = f.Close()
		return removeUnidentifiedEmpty(path, statErr)
	}
	write := cfg.writeHook
	if write == nil {
		write = func(f *os.File, b []byte) error { _, err := f.Write(b); return err }
	}
	werr := write(f, data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		cause := werr
		if cause == nil {
			cause = cerr
		}
		return removeUnsignedPartial(path, created, cause)
	}

	briefs := map[string]bool{}
	for _, r := range rows {
		briefs[r.BriefPath] = true
	}
	if _, err := fmt.Fprintf(out, "unsigned verdict payload for %d row(s) across %d brief(s) written to %s sha256=%s — NOT signed; "+
		"sign it on the key-holding host with deskverdict sign --expect-sha256 <this digest>, "+
		"taking repo, head and time bounds from the host's own dispatch record\n",
		len(rows), len(briefs), path, digest); err != nil {
		return deskkit.Unverifiable(fmt.Sprintf("unsigned payload written to %s but cannot report its digest", path), err)
	}
	return nil
}

// removeUnsignedPartial cleans up after a write or close failure on a file the composer itself
// created: it removes the path only while it still names that same file (os.SameFile), so it
// never deletes an entry something else put there. It always returns an exit-6 error naming the
// path, and the caller prints no digest.
func removeUnsignedPartial(path string, created os.FileInfo, cause error) error {
	msg := fmt.Sprintf("verdict runner: writing --unsigned-out %s failed; nothing signed, no digest printed", path)
	cur, err := os.Lstat(path)
	if err != nil || !os.SameFile(created, cur) {
		return deskkit.Unverifiable(msg+fmt.Sprintf(" — %s no longer names the file it created, so it removed nothing", path), cause)
	}
	if err := os.Remove(path); err != nil {
		return deskkit.Unverifiable(msg+fmt.Sprintf(" — and removing the partial file %s failed (%v); remove it by hand", path, err), cause)
	}
	return deskkit.Unverifiable(msg+" — the partial file it created was removed", cause)
}

// removeUnidentifiedEmpty cleans up when the composer cannot identify the file it just created
// (its stat failed), so os.SameFile has nothing to compare against. It runs before any byte is
// written, so it removes the path only while it is still an EMPTY regular file: an entry with
// any content, or of any other type, was not left by this run and is never deleted. It always
// returns an exit-6 error naming the path, and the caller prints no digest.
func removeUnidentifiedEmpty(path string, cause error) error {
	msg := fmt.Sprintf("verdict runner: could not identify the --unsigned-out %s it created; nothing written, nothing signed, no digest printed", path)
	cur, err := os.Lstat(path)
	if err != nil || !cur.Mode().IsRegular() || cur.Size() != 0 {
		return deskkit.Unverifiable(msg+fmt.Sprintf(" — %s is no longer the empty file it created, so it removed nothing", path), cause)
	}
	if err := os.Remove(path); err != nil {
		return deskkit.Unverifiable(msg+fmt.Sprintf(" — and removing the empty file %s failed (%v); remove it by hand", path, err), cause)
	}
	return deskkit.Unverifiable(msg+" — the empty file it created was removed", cause)
}

// runBriefRows reads the brief for an Awaiting item, parses its Verify table, and runs every
// runner-executed (check/check:ci) row from the repo root. gate:model / gate:human rows are
// skipped — they stay on their judgment lanes. A brief with no resolvable path yields nothing.
func runBriefRows(root string, it loopengine.Item, execFn rowExec) []rowResult {
	if strings.TrimSpace(it.BriefPath) == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(root, it.BriefPath))
	if err != nil {
		return nil
	}
	var results []rowResult
	for _, row := range parseVerifyRows(string(raw)) {
		if !row.runnerExecuted() {
			continue
		}
		var exit int
		var output string
		if why := rowRefusal(row); why != "" {
			// A shell comment or no-op exits 0 having looked at nothing, and a prose
			// mention or blank lift is not the check, so running any of them could
			// record a PASS for a check that never ran (#2684, #3147). Fail closed
			// without executing, exactly as an unrunnable command does.
			exit, output = couldNotRunExit, "could-not-run: "+why
		} else {
			exit, output = execFn(root, row.Command)
		}
		results = append(results, rowResult{
			BriefPath: it.BriefPath,
			Row:       row.Num,
			Class:     row.Class,
			Command:   row.Command,
			Exit:      exit,
			Output:    output,
		})
	}
	return results
}

// rowRefusal is why row must not run, or "": the reason parseVerifyRows recorded
// from the raw cell, else the lifted command itself judged (a row built without
// a cell): blank, a shell comment or a no-op.
func rowRefusal(row verifyRow) string {
	if row.Refused != "" {
		return row.Refused
	}
	return verifycmd.CommandRefused(row.Command)
}

// couldNotRunExit is the exit code recorded for a refused Verify command: 127,
// the shell's own "nothing runnable" code, so the row is a non-zero verdict and
// never a silent pass.
const couldNotRunExit = 127

// deriveRepo returns owner/name from the git origin URL of root, or "" when it cannot be
// determined (the payload then carries an empty repo, which a consumer treats as a refuse).
func deriveRepo(root string) string {
	git, err := deskkit.SystemGit()
	if err != nil {
		return ""
	}
	cmd := exec.Command(git, "-C", root, "config", "--get", "remote.origin.url")
	cmd.Env = deskkit.VerifierGitEnv(confinement.OfflineEnv(root))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return repoFromRemote(strings.TrimSpace(string(out)))
}

// repoFromRemote extracts owner/name from an https or ssh git remote URL.
func repoFromRemote(url string) string {
	url = strings.TrimSuffix(url, ".git")
	if i := strings.Index(url, "github.com"); i >= 0 {
		rest := url[i+len("github.com"):]
		rest = strings.TrimLeft(rest, ":/")
		parts := strings.Split(rest, "/")
		if len(parts) >= 2 {
			return parts[len(parts)-2] + "/" + parts[len(parts)-1]
		}
	}
	return ""
}

// deriveHead returns the current git HEAD SHA of root, or "" when unavailable.
func deriveHead(root string) string {
	git, err := deskkit.SystemGit()
	if err != nil {
		return ""
	}
	cmd := exec.Command(git, "-C", root, "rev-parse", "HEAD")
	cmd.Env = deskkit.VerifierGitEnv(confinement.OfflineEnv(root))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
