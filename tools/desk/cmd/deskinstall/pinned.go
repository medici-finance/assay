package main

// pinned.go — MODE 3: the operator types one command, always the same, and gets the release his
// repository's main pins. The sudo password stays the gate it always was. The only program root
// starts is the system's su, by its full path; git, the plugin sync and the version checks run
// through it as the user. What they answer is only a pin, which the checks of mode 1 then judge.

import (
	"bytes"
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
	stdout, stderr           io.Writer
}

func newPinnedInstall(stdout, stderr io.Writer) *pinnedInstall {
	return &pinnedInstall{
		bin: deskkit.DefaultDeskToolsBin, platform: detectPlatform(), installed: deskkit.ReleaseTag,
		uid: os.Geteuid(), user: os.Getenv("SUDO_USER"), owned: deskkit.HotfixRootOwned(),
		asUser: loginShell, isolate: isolateEnv, stdout: stdout, stderr: stderr,
	}
}

var (
	reUser   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._-]*$`)
	reCommit = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
)

func (p *pinnedInstall) run(checkout string, allowOlder bool) error {
	if p.uid == 0 {
		p.isolate()
	}
	if p.uid != 0 || p.user == "root" || !reUser.MatchString(p.user) {
		return errors.New("run this with sudo from your own account")
	}
	if err := p.owned(p.bin); err != nil {
		return fmt.Errorf("the install directory is not safe to install into: %w", err)
	}
	checkout, err := filepath.Abs(checkout)
	if err != nil {
		return err
	}
	git := "git -C " + deskkit.ShellQuote(checkout) + " "
	const main = "refs/remotes/origin/main"
	var commit, body bytes.Buffer
	if err := p.asUser(p.user, git+"fetch --quiet --no-tags origin +refs/heads/main:"+main+" >&2 && "+git+"rev-parse "+main, &commit, p.stderr); err != nil {
		return fmt.Errorf("nothing was installed: fetching main in %s: %w", checkout, err)
	}
	// A login shell may print a greeting first; the answer is the last word.
	words := strings.Fields(commit.String())
	if len(words) == 0 || !reCommit.MatchString(words[len(words)-1]) {
		return fmt.Errorf("nothing was installed: git named no commit for main in %s", checkout)
	}
	at := words[len(words)-1]
	if err := p.asUser(p.user, git+"show "+at+":"+deskkit.AssayVersionsFile, &body, p.stderr); err != nil {
		return fmt.Errorf("nothing was installed: reading %s at %.12s: %w", deskkit.AssayVersionsFile, at, err)
	}
	pins, err := releasePins(body.Bytes(), p.platform)
	if err != nil {
		return fmt.Errorf("nothing was installed: %s at %.12s: %w", deskkit.AssayVersionsFile, at, err)
	}
	tag := pins[0].tag
	_, _ = fmt.Fprintf(p.stdout, "installed: %s; pinned by main at %.12s: %s\n", p.installed, at, tag)
	if order, ok := deskkit.CompareReleaseTags(tag, p.installed); ok && order < 0 && !allowOlder {
		return errors.New("nothing was installed: the pin is older than the installed release; add --allow-older if you mean to go back")
	}
	if p.starts(p.bin, tag) != nil {
		if err := p.replace(pins, tag); err != nil {
			return fmt.Errorf("nothing was installed: %w", err)
		}
		_, _ = fmt.Fprintf(p.stdout, "%s is installed\n", tag)
	}
	// A copy earlier on the user's PATH would go on answering in place of the installed one.
	hidden := "for t in deskinstall statusgen qualgen; do w=$(command -v $t); [ -z \"$w\" ] || [ \"$w\" = " + deskkit.ShellQuote(p.bin) +
		"/$t ] || echo \"WARNING: your shell runs $w, not the installed $t\"; done"
	if err := p.asUser(p.user, hidden, p.stdout, p.stderr); err != nil {
		_, _ = fmt.Fprintf(p.stderr, "WARNING: could not check which programs your shell runs: %v\n", err)
	}
	sync := at + ":tools/plugin-sync.sh"
	if err := p.asUser(p.user, "if "+git+"cat-file -e "+sync+" 2>/dev/null; then bash -c \"$("+git+"show "+sync+")\" plugin-sync --repo "+
		deskkit.ShellQuote(checkout)+" --at "+at+"; fi", p.stdout, p.stderr); err != nil {
		return fmt.Errorf("%s is installed, but the plugin sync did not finish clean (see above); the same command tries it again: %w", tag, err)
	}
	return nil
}

// releasePins resolves the three assets of an install. They must be one release.
func releasePins(body []byte, platform string) ([]pin, error) {
	var pins []pin
	for _, c := range []struct{ component, ext, name string }{{"desk-tools", ".tar.gz", ""}, {"statusgen", "", "statusgen"}, {"qualgen", "", "qualgen"}} {
		line := c.component + "-" + platform
		tag, sum, found, err := deskkit.ArtifactPinFrom(body, "the pin file", line)
		if err == nil && !found && line == "statusgen-linux-amd64" {
			tag, sum, found, err = deskkit.ArtifactPinFrom(body, "the pin file", "statusgen") // its older spelling
		}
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
	if err := os.RemoveAll(next); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(next) }() // the new one after a failure, the old one after success
	_, _ = fmt.Fprintln(p.stdout, "downloading and checking it; this can take some minutes")
	// Its messages say "installed" about the new directory, which is not in place yet.
	if err := installFn(Options{DestDir: next, Fetch: p.fetch, Out: io.Discard, TrustedRoot: p.trust, pins: pins, noHooks: true}); err != nil {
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
		if !e.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file; remove it first", from)
		}
		if err := os.Link(from, to); err != nil { // the same bytes, owner and mode
			return err
		}
		_, _ = fmt.Fprintf(p.stdout, "kept %s, which this release does not ship\n", e.Name())
	}
	return swapDirs(next, p.bin)
}

// starts checks that one program of each of the three assets in dir runs for the user and names tag.
func (p *pinnedInstall) starts(dir, tag string) error {
	for _, name := range []string{"deskinstall", "statusgen", "qualgen"} {
		var said bytes.Buffer
		err := p.asUser(p.user, deskkit.ShellQuote(filepath.Join(dir, name))+" --version", &said, io.Discard)
		out := said.String()
		if err != nil || !slices.Contains(strings.FieldsFunc(out, func(r rune) bool { return strings.ContainsRune(" =\t\r\n", r) }), tag) {
			return fmt.Errorf("%s does not start as %s (it said %q, error %v)", filepath.Join(dir, name), tag, strings.TrimSpace(out), err)
		}
	}
	return nil
}

// loginShell runs script as user, in the login environment where his git credentials work.
func loginShell(user, script string, stdout, stderr io.Writer) error {
	cmd := loginCommand(user, script)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

func loginCommand(user, script string) *exec.Cmd {
	cmd := su("-l", user, "-c", script)
	cmd.Dir, cmd.Env = "/", []string{"PATH=" + deskkit.DeskPath}
	return cmd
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
