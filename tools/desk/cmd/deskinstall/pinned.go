package main

// pinned.go — MODE 3: the operator types one command, always the same, and gets the release his
// repository's main pins. The sudo password stays the gate it always was. The only program root
// starts is the system's su, by its full path; git, the plugin sync and the version checks run
// through it as the user. What they answer is only a pin, which the checks of mode 1 then judge.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

// pinnedInstall is one run's view of the machine; the tests replace its fields.
type pinnedInstall struct {
	bin, platform, installed string
	uid                      int
	user                     string
	owned                    deskkit.HotfixOwnerCheck
	asUser                   func(user, script string, stdout, stderr io.Writer) error
	fetch                    Fetcher
	trust                    releaseattest.Root
	isolate                  func()
	swap                     func(a, b string) error
	self                     func() (string, error) // the running program
	configDirs, cellsRoot    string                 // the user's words, only ever passed on to his own sync
	assets                   string                 // the folder of a staged release: this run is `cellctl upgrade`'s
	commit                   string                 // the main that `cellctl upgrade` fetched
	env                      []string               // of a caller that is root itself
	stdout, stderr           io.Writer
}

func newPinnedInstall(stdout, stderr io.Writer) *pinnedInstall {
	return &pinnedInstall{
		env: os.Environ(),
		bin: deskkit.DefaultDeskToolsBin, platform: detectPlatform(), installed: deskkit.ReleaseTagOrDev(),
		uid: os.Geteuid(), user: os.Getenv("SUDO_USER"), owned: deskkit.HotfixRootOwned(),
		asUser: loginShell, isolate: isolateEnv, swap: swapDirs, self: os.Executable, stdout: stdout, stderr: stderr,
	}
}

var (
	reUser   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._-]*$`)
	reCommit = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
)

// exitNotSynced tells a caller that the release is in place, which no refusal's code does.
const exitNotSynced = 7

var errNotSynced = errors.New("the plugin sync did not finish clean")

// fetchHint follows a failed fetch. The cause is not known here, only what git ran without.
const fetchHint = "If git printed a message, it is above. git runs as you, but in a new login session without a terminal, where it cannot ask " +
	"for a user name or password and a credential helper that needs the keychain or a prompt may not work. " +
	"If that message is about a login, give the checkout an origin that works there, such as an SSH URL " +
	"with a key file that needs neither an agent nor a passphrase, and run the same command again."

// exit runs the install that o asks for and returns the command's exit code.
func (p *pinnedInstall) exit(o options) int {
	p.configDirs, p.cellsRoot, p.assets, p.commit = o.configDirs, o.cellsRoot, o.assets, o.commit
	var err error
	if o.back {
		err = p.goBack()
	} else {
		err = p.run(o.pinned, o.allowOlder)
	}
	if err == nil {
		return deskkit.ExitOK
	}
	_, _ = fmt.Fprintf(p.stderr, "deskinstall: %v\n", err)
	if errors.Is(err, errNotSynced) {
		return exitNotSynced
	}
	return deskkit.ExitRefused
}

// admit makes sure that root may install here, for whom, and that it is alone. place is nil on the way
// back, which makes no folder and asks no program for its release: whoever asked for it does.
func (p *pinnedInstall) admit(place func() error) (*os.File, error) {
	if p.uid == 0 {
		p.isolate()
	}
	if p.uid == 0 && p.assets != "" && p.user == "" {
		// A container whose desks run as root has no other account to go back to.
		p.user, p.asUser = "root", func(_, script string, stdout, stderr io.Writer) error { return asRoot(p.env, script, stdout, stderr) }
	} else if p.uid != 0 || p.user == "root" || !reUser.MatchString(p.user) {
		return nil, errors.New("run this with sudo from your own account")
	}
	if p.assets != "" && place != nil {
		if err := place(); err != nil {
			return nil, fmt.Errorf("nothing was installed: %w", err)
		}
	}
	// The owner check looks at where a path leads; without links that is every folder in it.
	if real, err := filepath.EvalSymlinks(p.bin); err != nil || real != p.bin {
		return nil, fmt.Errorf("the install directory %s must be there and be reached without a link (it leads to %q, error %v)", p.bin, real, err)
	}
	if err := p.owned(p.bin); err != nil {
		return nil, fmt.Errorf("the install directory is not safe to install into: %w", err)
	}
	// Held to the end, the plugin sync included: two runs would share the new directory and the
	// user's plugin files.
	lock, err := lockInstall(p.bin)
	if err != nil {
		return nil, fmt.Errorf("nothing was installed: %w", err)
	}
	if err := finishRebuild(p.bin); err != nil {
		return nil, errors.Join(fmt.Errorf("nothing was installed: %w", err), lock.Close())
	}
	if err := p.isInstalled(); err != nil {
		if p.assets == "" {
			return nil, errors.Join(fmt.Errorf("nothing was installed: only the installed deskinstall does this, so start %s: %w", filepath.Join(p.bin, "deskinstall"), err), lock.Close())
		}
		// An upgrade starts the new program, from a place where root alone can change it.
		self, err := p.self()
		if err == nil {
			err = p.owned(self)
		}
		if err != nil {
			return nil, errors.Join(fmt.Errorf("nothing was installed: others can change this program: %w", err), lock.Close())
		}
		if place == nil {
			return lock, nil
		}
		if p.installed, err = p.release(); err != nil {
			return nil, errors.Join(fmt.Errorf("nothing was installed: %w", err), lock.Close())
		}
	}
	return lock, nil
}

func (p *pinnedInstall) goBack() error {
	lock, err := p.admit(nil)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	return p.back()
}

func (p *pinnedInstall) run(checkout string, allowOlder bool) error {
	checkout, err := filepath.Abs(checkout)
	if err != nil {
		return err
	}
	git := "git -C " + deskkit.ShellQuote(checkout) + " "
	var at string
	var pins []pin
	read := func() (err error) { // once, whoever needs them first
		if pins == nil {
			at, pins, err = p.pins(checkout, git)
		}
		return err
	}
	lock, err := p.admit(func() error {
		return p.place(func() error {
			if err := read(); err != nil || allowOlder {
				return err
			}
			return p.notBefore(pins[0].tag)
		})
	})
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := os.RemoveAll(p.bin + ".next"); err != nil { // of a run that was cut off
		return fmt.Errorf("nothing was installed: %w", err)
	}
	if err := read(); err != nil {
		return fmt.Errorf("nothing was installed: %w", err)
	}
	tag := pins[0].tag
	if p.assets == "" {
		_, _ = fmt.Fprintf(p.stdout, "installed: %s; pinned by main at %.12s: %s\n", cmp.Or(p.installed, "nothing"), at, tag)
	}
	if order, ok := deskkit.CompareReleaseTags(tag, p.installed); p.installed != "" && tag != p.installed && !allowOlder {
		if !ok {
			return fmt.Errorf("nothing was installed: %s has no place in the release order, so %s may be a step back; add --allow-older to install it anyway", p.installed, tag)
		}
		if order < 0 {
			return errors.New("nothing was installed: the pin is older than the installed release; add --allow-older if you mean to go back")
		}
	}
	// This program is the installed one, so its own tag says whether that release is the pinned
	// one, and the installed files say whether it is whole.
	var broken error
	if tag == p.installed {
		if broken = p.complete(); errors.Is(broken, errKept) {
			return fmt.Errorf("nothing was installed: %w", broken) // another install would refuse it too
		} else if broken != nil {
			_, _ = fmt.Fprintf(p.stdout, "installing it again: %v\n", broken)
		} else {
			_, _ = fmt.Fprintf(p.stdout, "%s is already installed: its files match %s; the signature is checked only when a release is installed, so not in this run\n",
				tag, filepath.Join(p.bin, destManifestName))
		}
	}
	if tag != p.installed || broken != nil {
		if err := p.replace(pins, tag); err != nil {
			return fmt.Errorf("nothing was installed: %w", err)
		}
		_, _ = fmt.Fprintf(p.stdout, "%s is installed\n", tag)
	}
	// A copy earlier on the user's PATH would go on answering in place of the installed one.
	hidden := "for t in deskinstall statusgen qualgen; do w=$(command -v $t); [ -z \"$w\" ] || [ \"$w\" = " + deskkit.ShellQuote(p.bin) +
		"/$t ] || echo \"WARNING: your shell runs $w, not the installed $t\"; done"
	if err := p.asUser(p.user, hidden, p.stdout, p.stderr); errors.Is(err, errInterrupted) {
		return fmt.Errorf("%s is installed, but %w: %w", tag, errNotSynced, err)
	} else if err != nil {
		_, _ = fmt.Fprintf(p.stderr, "WARNING: could not check which programs your shell runs: %v\n", err)
	}
	sync, env, without := at+":tools/plugin-sync.sh", "", ""
	for _, v := range [][2]string{{"CLAUDE_CONFIG_DIRS", p.configDirs}, {"CELLS_ROOT", p.cellsRoot}} {
		if v[1] != "" {
			env += v[0] + "=" + deskkit.ShellQuote(v[1]) + " "
			without = " else echo 'main has no tools/plugin-sync.sh for the directories you named' >&2; false;"
		}
	}
	if err := p.asUser(p.user, "if "+git+"cat-file -e "+sync+" 2>/dev/null; then s=$("+git+"show "+sync+") && "+env+"bash -c \"$s\" plugin-sync --repo "+
		deskkit.ShellQuote(checkout)+" --at "+at+";"+without+" fi", p.stdout, p.stderr); err != nil {
		return fmt.Errorf("%s is installed, but %w (see above); the same command tries it again: %w", tag, errNotSynced, err)
	}
	return nil
}

// pins are what main says to install, and the commit that says it.
func (p *pinnedInstall) pins(checkout, git string) (string, []pin, error) {
	at, err := p.main(checkout, git)
	if err != nil {
		return "", nil, err
	}
	var body answer
	if err := p.asUser(p.user, git+"show "+at+":"+deskkit.AssayVersionsFile, &body, p.stderr); err != nil {
		return "", nil, fmt.Errorf("reading %s at %.12s: %w", deskkit.AssayVersionsFile, at, err)
	}
	pins, err := releasePins(body, p.platform)
	if err != nil {
		return "", nil, fmt.Errorf("%s at %.12s: %w", deskkit.AssayVersionsFile, at, err)
	}
	return at, pins, nil
}

// notBefore refuses tag when it is older than what the programs in the install directory say they are.
// The user's own account asks them, never root, and their answer only ever refuses. Where that account
// is root, nobody asks and their release counts as unknown.
func (p *pinnedInstall) notBefore(tag string) error {
	if p.user == "root" {
		return nil
	}
	var said answer
	_ = p.asUser(p.user, deskkit.ShellQuote(filepath.Join(p.bin, "deskboot"))+" --version", &said, io.Discard)
	for _, w := range strings.Fields(string(said)) {
		is, ok := strings.CutPrefix(w, "releaseTag=")
		if order, known := deskkit.CompareReleaseTags(tag, is); ok && known && order < 0 {
			return fmt.Errorf("the pin %s is older than %s, which the programs in %s say they are; add --allow-older if you mean to go back", tag, is, p.bin)
		}
	}
	return nil
}

// main is the commit whose pins count. What root takes from the user is only which commit that is:
// his account chooses the checkout and its origin, and git answers as him. The release itself has to
// carry the hash of those pins and the release's signature, and must not be older than the installed one.
// `cellctl upgrade` has fetched main as him, with a login that this session need not have, and names the
// commit by its hash, so nothing is fetched here and no branch is looked up.
func (p *pinnedInstall) main(checkout, git string) (string, error) {
	if p.assets != "" {
		if !reCommit.MatchString(p.commit) {
			return "", fmt.Errorf("--commit takes the whole hash of a commit, not %q", p.commit)
		}
		return p.commit, nil
	}
	const main = "refs/remotes/origin/main"
	var commit answer
	if err := p.asUser(p.user, git+"fetch --quiet --no-tags origin +refs/heads/main:"+main+" >&2 && "+git+"rev-parse "+main, &commit, p.stderr); errors.Is(err, errInterrupted) {
		return "", fmt.Errorf("fetching main in %s: %w", checkout, err)
	} else if err != nil {
		return "", fmt.Errorf("fetching main in %s: %w\n%s", checkout, err, fetchHint)
	}
	// A login shell may print a greeting first; the answer is the last word.
	words := strings.Fields(string(commit))
	if len(words) == 0 || !reCommit.MatchString(words[len(words)-1]) {
		return "", fmt.Errorf("git named no commit for main in %s", checkout)
	}
	return words[len(words)-1], nil
}

// releasePins resolves the three assets of an install. They must be one release.
func releasePins(body []byte, platform string) ([]pin, error) {
	var pins []pin
	for _, c := range []struct{ component, ext, name string }{{"desk-tools", ".tar.gz", ""}, {"statusgen", "", "statusgen"}, {"qualgen", "", "qualgen"}} {
		line := c.component + "-" + platform
		tag, sum, found, err := deskkit.ReleaseAssetPin(body, "the pin file", c.component, platform)
		if err != nil {
			return nil, err
		}
		if !found || !reTag.MatchString(tag) || !reSHA256.MatchString(sum) {
			return nil, fmt.Errorf("no usable %s line", line)
		}
		if len(pins) > 0 && tag != pins[0].tag {
			return nil, fmt.Errorf("%s is pinned at %s and %s at %s; a release is installed as a whole", pins[0].component, pins[0].tag, c.component, tag)
		}
		pins = append(pins, pin{component: c.component, asset: line + c.ext, tag: tag, sha256: sum, home: deskkit.HotfixRepoSlug, name: c.name})
	}
	return pins, nil
}

// replace builds the complete new directory beside the installed one and exchanges the two.
func (p *pinnedInstall) replace(pins []pin, tag string) error {
	next := p.bin + ".next"
	if err := os.Mkdir(next, 0o755); err != nil { // never one that somebody else made
		return err
	}
	defer func() { _ = os.RemoveAll(next) }() // the new one after a failure, the old one after success
	if p.assets == "" {
		_, _ = fmt.Fprintln(p.stdout, "downloading and checking it; this can take some minutes")
	}
	// Its messages say "installed" about the new directory, which is not in place yet.
	fetch := p.fetch
	if p.assets != "" {
		fetch = kept{dir: p.assets, pins: pins, get: p.fetch}.fetch
	}
	if err := installFn(Options{DestDir: next, Fetch: fetch, Out: io.Discard, TrustedRoot: p.trust, pins: pins, noHooks: true}); err != nil {
		return err
	}
	if err := os.Chmod(next, 0o755); err != nil { // whatever the caller's umask
		return err
	}
	if err := p.starts(next, tag); err != nil {
		return err
	}
	entries, err := os.ReadDir(p.bin)
	if err != nil {
		return err
	}
	for _, e := range entries {
		from, to := filepath.Join(p.bin, e.Name()), filepath.Join(next, e.Name())
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		_, err := p.sound(from)
		if err != nil && p.assets != "" {
			if !e.IsDir() {
				_, _ = fmt.Fprintf(p.stdout, "left out %s: %v; it is still in %s\n", e.Name(), err, p.bin+beforeExt)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errKept, err)
		}
		if err := os.Link(from, to); err != nil { // the same bytes, owner and mode
			return err
		}
		_, _ = fmt.Fprintf(p.stdout, "kept %s, which this release does not ship\n", e.Name())
	}
	if p.assets == "" || len(entries) == 0 { // of an empty folder nothing is kept
		return p.exchange(next)
	}
	// The new folder gets the name of the kept one first, so that the exchange, which is one step, ends it all.
	before := p.bin + beforeExt
	if err := os.RemoveAll(before); err != nil {
		return err
	}
	if err := renameDir(next, before); err != nil {
		return err
	}
	if err := p.exchange(before); err != nil {
		return errors.Join(err, os.RemoveAll(before)) // it is the new one still
	}
	return nil
}

// starts checks that one program of each of the three assets in dir runs for the user and names tag.
func (p *pinnedInstall) starts(dir, tag string) error {
	for _, name := range []string{"deskinstall", "statusgen", "qualgen"} {
		var said answer
		err := p.asUser(p.user, deskkit.ShellQuote(filepath.Join(dir, name))+" --version", &said, io.Discard)
		out := string(said)
		if err != nil || !slices.Contains(strings.FieldsFunc(out, func(r rune) bool { return strings.ContainsRune(" =\t\r\n", r) }), tag) {
			return fmt.Errorf("%s does not start as %s (it said %q, error %v)", filepath.Join(dir, name), tag, strings.TrimSpace(out), err)
		}
	}
	return nil
}

// isInstalled checks that the running program is the installed deskinstall, whose own tag is
// then the installed release.
func (p *pinnedInstall) isInstalled() error {
	path, err := p.self()
	if err != nil {
		return err
	}
	self, err := os.Stat(path)
	if err != nil {
		return err
	}
	installed, err := os.Stat(filepath.Join(p.bin, "deskinstall"))
	if err == nil && !os.SameFile(self, installed) {
		err = fmt.Errorf("this is %s", path)
	}
	return err
}

// errKept is about a file in the install directory that the release does not ship.
var errKept = errors.New("only a plain file that root alone can change is kept; correct or remove this one first")

// sound checks that file is a plain file, without setuid and the like, that only root can
// change, and returns its mode.
func (p *pinnedInstall) sound(file string) (os.FileMode, error) {
	fi, err := os.Lstat(file)
	if err != nil {
		return 0, err
	}
	if fi.Mode()&^0o755 != 0 {
		return 0, fmt.Errorf("%s has the mode %v", file, fi.Mode())
	}
	if err := p.owned(file); err != nil {
		return 0, fmt.Errorf("others can change an installed file: %w", err)
	}
	return fi.Mode(), nil
}

// complete checks that every program the install listed in its manifest still has the bytes and
// the mode it was placed with, so that none is missing or of another release, and that every file
// in the directory, the manifest included, is sound. It starts nothing.
func (p *pinnedInstall) complete() error {
	list := filepath.Join(p.bin, destManifestName)
	if mode, err := p.sound(list); err != nil {
		return err
	} else if mode != 0o644 { // as it is placed
		return fmt.Errorf("%s has the mode %v", list, mode)
	}
	manifest, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	listed := map[string]bool{}
	for line := range strings.Lines(string(manifest)) {
		sum, name, _ := strings.Cut(strings.TrimSpace(line), "  ")
		if name == "" || name != filepath.Base(name) {
			return fmt.Errorf("%s has a line this install does not write: %q", list, line)
		}
		file := filepath.Join(p.bin, name)
		mode, err := p.sound(file)
		if err != nil {
			return err
		}
		if mode != 0o755 { // as every program is placed
			return fmt.Errorf("%s has the mode %v", file, mode)
		}
		body, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if sha256Hex(body) != sum {
			return fmt.Errorf("%s is not the program that was installed", file)
		}
		listed[name] = true
	}
	if !listed["deskinstall"] || !listed["statusgen"] || !listed["qualgen"] {
		return fmt.Errorf("%s does not list the whole release", list)
	}
	entries, err := os.ReadDir(p.bin)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if listed[e.Name()] || e.Name() == destManifestName {
			continue
		}
		if _, err := p.sound(filepath.Join(p.bin, e.Name())); err != nil {
			return fmt.Errorf("%w: %w", errKept, err)
		}
	}
	return nil
}

// answer collects what a program of the user prints, up to maxAnswer bytes. More is an error.
type answer []byte

const maxAnswer = 1 << 20

func (a *answer) Write(b []byte) (int, error) {
	if len(*a)+len(b) > maxAnswer {
		*a = nil
		return 0, errors.New("a program started as you printed more than 1 MiB as its answer")
	}
	*a = append(*a, b...)
	return len(b), nil
}

// loginShell runs script as user, in a new login session without a terminal. His login files are
// read there, but a git credential that needs the keychain or a prompt may be out of reach.
func loginShell(user, script string, stdout, stderr io.Writer) error {
	return runApart(func(ctx context.Context, line string) *exec.Cmd { return loginCommand(ctx, user, line) }, script, stdout, stderr)
}

func loginCommand(ctx context.Context, user, script string) *exec.Cmd {
	cmd := su(ctx, "-l", user, "-c", script)
	cmd.Dir, cmd.Env = "/", []string{"PATH=" + deskkit.DeskPath}
	return cmd
}

// asRoot runs script for a caller who is root and nobody else, in the environment he had.
func asRoot(env []string, script string, stdout, stderr io.Writer) error {
	return runApart(func(ctx context.Context, line string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
		cmd.Dir, cmd.Env = "/", env
		return cmd
	}, script, stdout, stderr)
}

// isolateEnv leaves this process only what a download may need. Without HOME nothing it does,
// the optional performance log included, writes into the user's folders.
func isolateEnv() {
	for _, kv := range os.Environ() {
		switch name, _, _ := strings.Cut(kv, "="); strings.ToUpper(name) {
		case "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR":
		default:
			_ = os.Unsetenv(name)
		}
	}
	_ = os.Setenv("PATH", deskkit.DeskPath)
}
