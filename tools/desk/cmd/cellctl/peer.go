package main

// peer.go — the peer cell kind (#5877): the house mechanics under the cell's OWN
// identities. A peer cell's config home is a real directory holding its own roster, apps.env and
// App keys; its window is composed with every operator identity name removed, the cell's paths
// set, and the fail-closed marker (deskkit.EnvCellIdentityHome) that makes every desk verb refuse
// any other config home.
//
// The boundary is accidental use. The window still runs as the operator's OS user: a process
// that calls git by absolute path, reads the operator's files directly or talks to the keychain
// is out of reach here. Isolation from such a process is a per-role OS identity,
// a separate change.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// peerKeepList is the harness-login keep-list: the only harness sign-in names that match the
// identity pattern, passed through the composition. It never names a forge or App variable
// (TestOwnIdentityWindowEnvironment pins its shape). Adding a name is a reviewed change.
var peerKeepList = []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN"}

// peerIdentityPattern is the identity-name suffix every peer window strips.
var peerIdentityPattern = regexp.MustCompile(`_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$`)

// peerIdentityNames are the identity names stripped by name. ASSAY_CONFIG_HOME is stripped and
// then set to the cell's own config home. It names the operator context only to strip it, so it
// is a function: the operator-context guard (operator_context_test.go) allows this one site.
func peerIdentityNames() []string {
	return []string{
		"ASSAY_CONFIG_HOME", operatorConfigKey, "CELLCTL_GH_AMBIENT",
		"GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_TOKEN",
	}
}

// peerGitNames are the git, ssh and netrc names stripped by name (deskgit/exec.go names these as
// execution and config-injection vectors). Every name beginning GIT_CONFIG is stripped as well.
var peerGitNames = []string{
	"SSH_AUTH_SOCK", "SSH_AGENT_PID", "GIT_ASKPASS", "SSH_ASKPASS",
	"GIT_SSH", "GIT_SSH_COMMAND", "GIT_PROXY_COMMAND", "NETRC",
}

// peerSSHCommand is the window's GIT_SSH_COMMAND: no config file, no agent, no default key.
const peerSSHCommand = "ssh -F /dev/null -o IdentityAgent=none -o IdentitiesOnly=yes -o IdentityFile=/dev/null -o BatchMode=yes"

// peerKept reports whether name is on the harness-login keep-list.
func peerKept(name string) bool {
	for _, k := range peerKeepList {
		if name == k {
			return true
		}
	}
	return false
}

// peerIdentityName reports whether name is an identity name a peer window must not inherit.
func peerIdentityName(name string) bool {
	if peerKept(name) {
		return false
	}
	for _, n := range peerIdentityNames() {
		if name == n {
			return true
		}
	}
	return peerIdentityPattern.MatchString(name)
}

// peerGitName reports whether name is a git, ssh or netrc name a peer window must not inherit.
func peerGitName(name string) bool {
	if strings.HasPrefix(name, "GIT_CONFIG") {
		return true
	}
	for _, n := range peerGitNames {
		if name == n {
			return true
		}
	}
	return false
}

// peerStripName reports whether the composition removes name from the launching shell.
func peerStripName(name string) bool { return peerIdentityName(name) || peerGitName(name) }

// peerGitWrapDir holds the cell's git wrapper, first on a peer window's PATH.
func (c *Cell) peerGitWrapDir() string { return filepath.Join(c.Dir, "shim-git") }

// peerGitconfig is the cell's own global git config.
func (c *Cell) peerGitconfig() string { return filepath.Join(c.Home, ".gitconfig") }

// peerGhConfig is the cell's own gh config directory.
func (c *Cell) peerGhConfig() string { return filepath.Join(c.Home, ghConfigRelPath) }

// peerWindowValues are the names a peer window carries with the cell's values, in order.
func (c *Cell) peerWindowValues() [][2]string {
	return [][2]string{
		{"ASSAY_CONFIG_HOME", c.Config},
		{"GH_CONFIG_DIR", c.peerGhConfig()},
		{deskkit.EnvCellIdentityHome, c.Config},
		{"GIT_CONFIG_GLOBAL", c.peerGitconfig()},
		{"GIT_CONFIG_NOSYSTEM", "1"},
		{"GIT_TERMINAL_PROMPT", "0"},
		{"NETRC", os.DevNull},
		{"GIT_SSH_COMMAND", peerSSHCommand},
	}
}

// peerWindowEnv composes a peer window from env (the launching shell, as the launch has
// composed it so far): every identity, git, ssh and netrc name is removed, the cell's values are
// set, and the git wrapper directory goes first on PATH. XDG_CONFIG_HOME is left as it is. It
// returns the composed environment and the sorted names it removed (names only, never values).
// The claude and codex launches and the custody check all compose through this one function.
func (c *Cell) peerWindowEnv(env []string) (out, stripped []string) {
	seen := map[string]bool{}
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if peerStripName(k) {
			if !seen[k] {
				seen[k] = true
				stripped = append(stripped, k)
			}
			continue
		}
		out = append(out, kv)
	}
	for _, v := range c.peerWindowValues() {
		out = envSet(out, v[0], v[1])
	}
	path := ""
	for _, kv := range out {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "PATH" {
			path = v
		}
	}
	out = envSet(out, "PATH", c.peerGitWrapDir()+string(filepath.ListSeparator)+path)
	sort.Strings(stripped)
	return out, stripped
}

// peerShellEnv is the launching shell as deskLaunch composes it for a non-codex window before
// the peer composition: role secrets removed and the cell's shim directory first on PATH.
func (c *Cell) peerShellEnv(shell []string) []string {
	env := unsetRoleSecretEnv(shell)
	return envSet(env, "PATH", filepath.Join(c.Dir, "shim")+string(filepath.ListSeparator)+c.Env.Get("PATH"))
}

// peerGitWrapTemplate runs the real git with HOME and XDG_CONFIG_HOME at the cell home, so the
// $HOME/.netrc and $XDG_CONFIG_HOME/git/config git's own layers read are the cell's.
const peerGitWrapTemplate = `#!/bin/sh
# cellctl git wrapper (__CELL__): a peer cell's raw git reads the cell's home, never the
# operator's (#5877).
HOME='__CELL_HOME__' XDG_CONFIG_HOME='__CELL_HOME__/.config' exec '__GIT__' "$@"
`

// realGit is the git a peer cell's wrapper runs: the first git on PATH that is not a wrapper.
func (c *Cell) realGit() (string, error) {
	wrap := c.peerGitWrapDir()
	for _, d := range filepath.SplitList(c.Env.Get("PATH")) {
		if d == "" || filepath.Clean(d) == wrap {
			continue
		}
		p := filepath.Join(d, "git")
		if isExecFile(p) {
			return p, nil
		}
	}
	return "", errors.New("no git on PATH")
}

// writePeerGitWrapper writes <cell>/shim-git/git. A path holding a single quote is refused:
// it would end the quoted word.
func (c *Cell) writePeerGitWrapper() error {
	git, err := c.realGit()
	if err != nil {
		return err
	}
	for _, v := range []string{c.Name, c.Home, git} {
		if strings.ContainsAny(v, "'\n\r\x00") {
			return fmt.Errorf("git wrapper: %q holds a quote or line break", v)
		}
	}
	body := strings.NewReplacer("__CELL__", c.Name, "__CELL_HOME__", c.Home, "__GIT__", git).Replace(peerGitWrapTemplate)
	if err := os.MkdirAll(c.peerGitWrapDir(), 0o755); err != nil {
		return err
	}
	// Replaced by a rename, never truncated in place: the cell's other windows exec this file.
	return writeFileAtomic(filepath.Join(c.peerGitWrapDir(), "git"), []byte(body), 0o755)
}

// custodyRow is one peer custody row: ok, or a MISS with its own text. A stripped row is an
// informational ok line naming the shell variables the composition removes.
type custodyRow struct {
	ok   bool
	text string
}

// peerCustodyRows is the ONE custody function a peer cell runs: `check` prints it, `up` and
// `desk` refuse on any MISS before a window opens, and `set --kind peer` refuses on any MISS
// before it writes. shell is the launching environment (os.Environ()).
func (c *Cell) peerCustodyRows(shell []string) []custodyRow {
	var rows []custodyRow
	row := func(ok bool, format string, args ...any) {
		rows = append(rows, custodyRow{ok, fmt.Sprintf(format, args...)})
	}
	cellReal, cellErr := filepath.EvalSymlinks(c.Dir)
	inCell := func(p string) bool {
		if cellErr != nil {
			return false
		}
		r, err := filepath.EvalSymlinks(p)
		return err == nil && pathWithin(r, cellReal)
	}

	// The config home: a real directory, 0700, never the operator's.
	ops := c.peerOperatorConfigHomes()
	st, lerr := os.Lstat(c.Config)
	real := lerr == nil && st.Mode().IsDir()
	row(real, "peer config home is a REAL directory (never a link): %s", c.Config)
	row(real && st.Mode().Perm() == 0o700, "peer config home mode 0700: %s", c.Config)
	notOperator := real
	if real {
		rc, _ := filepath.EvalSymlinks(c.Config)
		for _, op := range ops {
			ro, _ := filepath.EvalSymlinks(op)
			if ost, err := os.Stat(op); err == nil && (os.SameFile(st, ost) || (ro != "" && pathWithin(rc, ro))) {
				notOperator = false
			}
		}
	}
	row(notOperator, "peer config home is not the operator's config home, nor inside it: %s", c.Config)

	// No entry of the config home resolves outside the cell (so none into the operator's).
	if real {
		var outside []string
		if ents, err := os.ReadDir(c.Config); err == nil {
			for _, en := range ents {
				if !inCell(filepath.Join(c.Config, en.Name())) {
					outside = append(outside, en.Name())
				}
			}
		}
		sort.Strings(outside)
		row(len(outside) == 0, "every config home entry resolves inside the cell%s", listSuffix(outside))
	}

	// roster.env: present, 0600, parses.
	roster := filepath.Join(c.Config, "roster.env")
	row(isRegular(roster) && !isSymlink(roster) && modeIs(roster, 0o600), "roster.env present, regular, mode 0600: %s", roster)
	row(c.peerRosterParses(), "roster parses under the cell home: deskroster repos --scope scan")

	// apps.env and every role key.
	apps := filepath.Join(c.Config, "apps.env")
	row(isRegular(apps) && !isSymlink(apps) && inCell(apps) && modeIs(apps, 0o600), "apps.env present inside the cell, regular, mode 0600: %s", apps)
	keyInCell := func(key string) bool {
		if r, err := filepath.EvalSymlinks(key); err == nil && inCell(key) {
			if kst, err := os.Stat(r); err == nil && kst.Mode().IsRegular() && kst.Mode().Perm() == 0o600 {
				return true
			}
		}
		return false
	}
	for _, key := range c.peerKeyPaths() {
		row(keyInCell(key), "role key resolves to a regular 0600 file inside the cell: %s", key)
	}
	if c.Deskd == "1" {
		dk := c.Env.Get("DESKD_APP_PEM")
		row(dk != "" && keyInCell(dk), "deskd read App key resolves to a regular 0600 file inside the cell: %s", dk)
	}

	// gh config: a real directory that is not the operator's.
	gh := c.peerGhConfig()
	gst, gerr := os.Lstat(gh)
	ghOK := gerr == nil && gst.Mode().IsDir()
	if ghOK {
		if ost, err := os.Stat(ghLinkSource(runtime.GOOS, c.Env, hostHome(c.Env))); err == nil && os.SameFile(gst, ost) {
			ghOK = false
		}
	}
	row(ghOK, "gh config is a REAL directory, not the operator's: %s", gh)

	// .gitconfig: a regular file, never a link, with the empty credential helper.
	gc := c.peerGitconfig()
	gcst, gcerr := os.Lstat(gc)
	row(gcerr == nil && gcst.Mode().IsRegular(), ".gitconfig is a regular file (never a link): %s", gc)
	row(gcerr == nil && gcst.Mode().IsRegular() && gitconfigEmptyHelper(gc), ".gitconfig sets the empty credential.helper: %s", gc)

	// The generated desk-verb shims are the peer form: none reads the operator's gh login.
	shimDir := filepath.Join(c.Dir, "shim")
	if bad := c.peerForeignShims(); len(bad) > 0 {
		row(false, "desk-verb shims are the peer form: %s (not peer form%s; remove them, the next launch regenerates them)", shimDir, listSuffix(bad))
	} else {
		row(true, "desk-verb shims are the peer form: %s", shimDir)
	}

	// The window, composed by the launch's own function from this shell.
	composed, stripped := c.peerWindowEnv(c.peerShellEnv(shell))
	if len(stripped) > 0 {
		row(true, "launching-shell names the window composition strips: %s", strings.Join(stripped, " "))
	}
	rows = append(rows, c.peerComposedRows(composed)...)

	// Worktrees land under a sanctioned prefix.
	deskwt := lookupEnv(composed, "CELLCTL_DESKWT")
	row(deskwt != "0" && c.Env.Get("CELLCTL_DESKWT") != "0", "CELLCTL_DESKWT is not 0")
	row(isExecFile(filepath.Join(deskToolsBin(c.Env), "deskwt")), "deskwt on the window PATH: %s/deskwt", deskToolsBin(c.Env))
	return rows
}

// peerComposedRows are the rows read from a composed window: its identity names, what its
// git reads outside any repository, and the repository-scope config of every checkout it works in.
func (c *Cell) peerComposedRows(composed []string) []custodyRow {
	rows := c.peerEnvRows(composed)
	cellReal, cellErr := filepath.EvalSymlinks(c.Dir)
	entries, err := c.peerEffectiveGitConfig(composed, "")
	if err != nil {
		rows = append(rows, custodyRow{false, fmt.Sprintf("window git config readable (git config --list --show-origin, outside any repository): %v", err)})
	} else {
		var outside []string
		seen := map[string]bool{}
		for _, e := range entries {
			if seen[e.origin] {
				continue
			}
			seen[e.origin] = true
			p, isFile := strings.CutPrefix(e.origin, "file:")
			r, rerr := filepath.EvalSymlinks(p)
			if !isFile || cellErr != nil || rerr != nil || !pathWithin(r, cellReal) {
				outside = append(outside, e.origin)
			}
		}
		helper := false
		for _, e := range entries {
			helper = helper || gitConfigHelper(e.key, e.value)
		}
		rows = append(rows,
			custodyRow{len(outside) == 0, "window git config names only files in the cell" + listSuffix(outside)},
			custodyRow{!helper, "window git config sets no non-empty credential.helper"})
	}
	return append(rows, c.peerRepoConfigRows(composed)...)
}

// peerRepoConfigRows read the repository and worktree scope of CELL_REPO and every CELL_ROOTS
// checkout, the config the window's git adds inside them, and refuse one that carries a
// credential: a credential helper, an extra HTTP header, a cookie file, an askpass program, or
// a URL with userinfo. A row names the checkout and the key names only, never a value, and a
// checkout whose config cannot be read fails closed.
func (c *Cell) peerRepoConfigRows(composed []string) []custodyRow {
	var rows []custodyRow
	seen := map[string]bool{}
	repos := []string{c.Repo}
	for _, e := range rootEntries(c.Env.Get("CELL_ROOTS")) {
		repos = append(repos, e[1])
	}
	for _, repo := range repos {
		id := repo
		if r, err := filepath.EvalSymlinks(repo); err == nil {
			id = r
		}
		if repo == "" || seen[id] {
			continue
		}
		seen[id] = true
		const text = "repository git config (local and worktree scope) holds no credential: %s"
		if !isGitCheckout(repo) {
			rows = append(rows, custodyRow{false, fmt.Sprintf(text+" (not a git checkout)", repo)})
			continue
		}
		entries, err := c.peerEffectiveGitConfig(composed, repo)
		if err != nil {
			rows = append(rows, custodyRow{false, fmt.Sprintf(text+" (unreadable: %v)", repo, err)})
			continue
		}
		var held []string
		named := map[string]bool{}
		for _, e := range entries {
			if e.scope != "local" && e.scope != "worktree" {
				continue
			}
			if name := e.scope + " " + gitConfigKeyShape(e.key); gitConfigCredential(e.key, e.value) && !named[name] {
				named[name] = true
				held = append(held, name)
			}
		}
		sort.Strings(held)
		rows = append(rows, custodyRow{len(held) == 0, fmt.Sprintf(text, repo) + listSuffix(held)})
	}
	return rows
}

// peerRosterParses is rosterParses with the config home pinned to the cell's own as well as
// HOME, so the row never reads an operator ASSAY_CONFIG_HOME the checking shell carries.
func (c *Cell) peerRosterParses() bool {
	prev, had := os.LookupEnv("ASSAY_CONFIG_HOME")
	_ = os.Setenv("ASSAY_CONFIG_HOME", c.Config)
	defer func() {
		if had {
			_ = os.Setenv("ASSAY_CONFIG_HOME", prev)
		} else {
			_ = os.Unsetenv("ASSAY_CONFIG_HOME")
		}
		deskkit.ReloadConfig()
	}()
	deskkit.ReloadConfig()
	return c.rosterParses()
}

// peerEnvRows are the composed-window identity rows: names only, never values.
func (c *Cell) peerEnvRows(composed []string) []custodyRow {
	var held []string
	for _, kv := range composed {
		k, v, _ := strings.Cut(kv, "=")
		switch {
		case k == "ASSAY_CONFIG_HOME":
			if v != c.Config {
				held = append(held, k)
			}
		case peerIdentityName(k):
			held = append(held, k)
		}
	}
	var gitWrong []string
	want := map[string]string{}
	for _, v := range c.peerWindowValues() {
		want[v[0]] = v[1]
	}
	for _, kv := range composed {
		k, v, _ := strings.Cut(kv, "=")
		if !peerGitName(k) {
			continue
		}
		if w, set := want[k]; !set || w != v {
			gitWrong = append(gitWrong, k)
		}
	}
	for _, k := range []string{"ASSAY_CONFIG_HOME", "GH_CONFIG_DIR", deskkit.EnvCellIdentityHome} {
		if lookupEnv(composed, k) != want[k] {
			gitWrong = append(gitWrong, k)
		}
	}
	sort.Strings(held)
	sort.Strings(gitWrong)
	return []custodyRow{
		{len(held) == 0, "window holds no operator identity name" + listSuffix(held)},
		{len(gitWrong) == 0, "window git, ssh, netrc and config-home names carry only the cell's values" + listSuffix(gitWrong)},
	}
}

// gitConfigEntry is one `git config --list --show-scope --show-origin` entry.
type gitConfigEntry struct{ scope, origin, key, value string }

// peerEffectiveGitConfig reads what the window's git reads: `git config --list --show-scope
// --show-origin` under the composed environment as the cell's git wrapper runs it (HOME and
// XDG_CONFIG_HOME at the cell home). With repo empty it runs from the cell home with discovery
// stopped there, so no repository config is read; with repo set it runs inside that checkout, so
// its repository and worktree scope are read as well. The caller never prints a value.
func (c *Cell) peerEffectiveGitConfig(composed []string, repo string) ([]gitConfigEntry, error) {
	git, gerr := c.realGit()
	if gerr != nil {
		return nil, gerr
	}
	env := envSet(composed, "HOME", c.Home)
	env = envSet(env, "XDG_CONFIG_HOME", filepath.Join(c.Home, ".config"))
	env = envUnset(env, "GIT_DIR")
	env = envUnset(env, "GIT_WORK_TREE")
	dir := repo
	if repo == "" {
		dir = c.Home
		env = envSet(env, "GIT_CEILING_DIRECTORIES", c.Home)
	} else {
		env = envUnset(env, "GIT_CEILING_DIRECTORIES")
	}
	cmd := exec.Command(git, "config", "--list", "--show-scope", "--show-origin", "-z")
	cmd.Env = env
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		// Exit 1 with no output is an empty config.
		if errors.As(err, &ee) && ee.ExitCode() == 1 && len(out) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("git config: %v", err)
	}
	// -z: scope NUL origin NUL key NEWLINE value NUL ...
	fields := strings.Split(string(out), "\x00")
	var entries []gitConfigEntry
	for i := 0; i+2 < len(fields); i += 3 {
		key, value, _ := strings.Cut(fields[i+2], "\n")
		entries = append(entries, gitConfigEntry{fields[i], fields[i+1], strings.ToLower(key), value})
	}
	return entries, nil
}

// gitConfigHelper reports a non-empty credential.helper or credential.<url>.helper.
func gitConfigHelper(key, value string) bool {
	return strings.HasPrefix(key, "credential.") && strings.HasSuffix(key, ".helper") && strings.TrimSpace(value) != ""
}

// gitConfigCredential reports a repository config entry that hands git a credential: a helper,
// an extra HTTP header or cookie file, an askpass program, or a URL carrying userinfo in a
// remote, an insteadOf rewrite (either side) or a URL-scoped section name.
func gitConfigCredential(key, value string) bool {
	section, rest, _ := strings.Cut(key, ".")
	sub, name := "", rest
	if i := strings.LastIndex(rest, "."); i >= 0 {
		sub, name = rest[:i], rest[i+1:]
	}
	nonEmpty := strings.TrimSpace(value) != ""
	switch {
	case gitConfigHelper(key, value):
		return true
	case section == "http" && (name == "extraheader" || name == "cookiefile") && nonEmpty:
		return true
	case key == "core.askpass" && nonEmpty:
		return true
	case section == "remote" && (name == "url" || name == "pushurl") && urlHasUserinfo(value):
		return true
	case section == "url" && (urlHasUserinfo(sub) || ((name == "insteadof" || name == "pushinsteadof") && urlHasUserinfo(value))):
		return true
	}
	return sub != "" && urlHasUserinfo(sub)
}

// urlHasUserinfo reports a URL that carries a credential: any userinfo on http(s) or ftp(s), or a
// password on any scheme. A value without "://" (an scp-like remote or a local path) is not a URL and
// reports false, as does an ssh user with no password.
func urlHasUserinfo(raw string) bool {
	raw = strings.TrimSpace(raw)
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return false
	}
	host, _, _ := strings.Cut(rest, "/")
	at := strings.LastIndex(host, "@")
	if at < 0 {
		return false
	}
	user, pass, hasPass := strings.Cut(host[:at], ":")
	switch strings.ToLower(scheme) {
	case "http", "https", "ftp", "ftps":
		return user != "" || hasPass
	}
	return hasPass && pass != ""
}

// gitConfigKeyShape is a key with its URL subsection elided, so a row never prints a URL that
// may hold the credential it reports.
func gitConfigKeyShape(key string) string {
	section, rest, _ := strings.Cut(key, ".")
	if i := strings.LastIndex(rest, "."); i >= 0 {
		return section + ".<subsection>." + rest[i+1:]
	}
	return key
}

// gitconfigEmptyHelper reports whether file sets credential.helper, and every value it sets is
// empty (the empty value resets git's helper list).
func gitconfigEmptyHelper(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // read-only: a close error loses nothing
	section, set, nonEmpty := "", false, false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.TrimSpace(strings.Trim(line, "[]")))
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "helper" && strings.HasPrefix(section, "credential") {
			set = true
			if strings.TrimSpace(v) != "" && strings.TrimSpace(v) != `""` {
				nonEmpty = true
			}
		}
	}
	return set && !nonEmpty
}

// peerKeyPaths are the key files the desk verbs read for each role in ROLES: `<role>-app.pem`
// and the bound `<slug>.pem`, plus every `_PEM=` path apps.env names.
func (c *Cell) peerKeyPaths() []string {
	appsVals := map[string]string{}
	var pemOverrides []string
	if f, err := os.Open(filepath.Join(c.Config, "apps.env")); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "))
			k, v, ok := strings.Cut(line, "=")
			if !ok || strings.HasPrefix(line, "#") {
				continue
			}
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			appsVals[strings.TrimSpace(k)] = v
			if strings.HasSuffix(strings.TrimSpace(k), "_PEM") && v != "" {
				if !filepath.IsAbs(v) {
					v = filepath.Join(c.Config, v)
				}
				pemOverrides = append(pemOverrides, v)
			}
		}
		_ = f.Close() // read-only: a close error loses nothing
	}
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, role := range c.Roles {
		app, ok := deskkit.TokenRoleForLoop(role)
		if !ok {
			continue
		}
		add(filepath.Join(c.Config, app+"-app.pem"))
		if slug := appsVals[strings.ToUpper(strings.ReplaceAll(app, "-", "_"))+"_APP"]; slug != "" {
			add(filepath.Join(c.Config, slug+".pem"))
		}
	}
	for _, p := range pemOverrides {
		add(p)
	}
	return out
}

// peerOperatorConfigHomes are the operator config homes a peer config home must not be: the
// resolved operator config home and $HOME/.config/assay, each skipped when it lies inside this
// cell (a launch from inside a peer window already names the cell's own).
func (c *Cell) peerOperatorConfigHomes() []string {
	var out []string
	cands := []string{filepath.Join(hostHome(c.Env), ".config", "assay")}
	if p, err := operatorConfigHomeFor(runtime.GOOS, c.Env); err == nil {
		cands = append(cands, p)
	}
	for _, p := range cands {
		// The candidate is skipped only when it NAMES a path in this cell (a check run from
		// inside a peer window). A candidate elsewhere that resolves into the cell is an alias
		// of the cell's config home, and the SameFile row catches it.
		if pathWithin(filepath.Clean(p), filepath.Clean(c.Dir)) {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

// peerCustodyMisses is peerCustodyRows reduced to the failing rows' text.
func (c *Cell) peerCustodyMisses(shell []string) []string {
	var miss []string
	for _, r := range c.peerCustodyRows(shell) {
		if !r.ok {
			miss = append(miss, r.text)
		}
	}
	return miss
}

// peerForeignShims names every file in <cell>/shim that carries the shim marker but is not the
// peer form for this cell: another kind's template, or an exec line naming another home. The
// peer form, plain or hotfix, execs through `env -u CELLCTL_GH_AMBIENT HOME="<cell home>"` and
// never assigns CELLCTL_GH_AMBIENT. Links (the cell's own bin entries) are not shims.
func (c *Cell) peerForeignShims() []string {
	dir := filepath.Join(c.Dir, "shim")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	peerExec := `exec env -u CELLCTL_GH_AMBIENT HOME="` + c.Home + `" `
	var bad []string
	for _, en := range ents {
		p := filepath.Join(dir, en.Name())
		// A link is read through: genShims links <cell>/bin into this directory, and a link to a
		// house-form shim runs exactly as one. A dangling link runs nothing.
		st, serr := os.Stat(p)
		if serr != nil {
			if !errors.Is(serr, os.ErrNotExist) {
				bad = append(bad, en.Name())
			}
			continue
		}
		if !st.Mode().IsRegular() {
			continue
		}
		b, rerr := readShimCandidate(p)
		if rerr != nil {
			bad = append(bad, en.Name())
			continue
		}
		body := string(b)
		if !strings.Contains(body, "\n"+deskkit.CellctlShimMarker) {
			continue
		}
		if strings.Contains(body, "CELLCTL_GH_AMBIENT=") || !strings.Contains(body, peerExec) {
			bad = append(bad, en.Name())
		}
	}
	sort.Strings(bad)
	return bad
}

// readShimCandidate reads p unless it opens with a native executable's magic number (ELF,
// Mach-O, PE), which is never a shim, so a linked desk-tools binary is not read whole.
func readShimCandidate(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: a close error loses nothing
	head := make([]byte, 4)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:n]
	for _, magic := range [][]byte{{0x7f, 'E', 'L', 'F'}, {0xfe, 0xed, 0xfa, 0xce}, {0xfe, 0xed, 0xfa, 0xcf},
		{0xce, 0xfa, 0xed, 0xfe}, {0xcf, 0xfa, 0xed, 0xfe}, {0xca, 0xfe, 0xba, 0xbe}, {'M', 'Z'}} {
		if bytes.HasPrefix(head, magic) {
			return nil, nil
		}
	}
	rest, err := io.ReadAll(f)
	return append(head, rest...), err
}

// requirePeerCustody refuses verb on a peer cell that fails any custody row, before any window
// opens and before anything is printed about a launch. Every other kind returns at once. The
// persisted kind counts as well as the loaded one.
func (c *Cell) requirePeerCustody(verb string) {
	if c.Kind != "peer" && c.Env.GetOr("CELL_KIND", "k8s") != "peer" {
		return
	}
	if miss := c.peerCustodyMisses(os.Environ()); len(miss) > 0 {
		die("%s: refused: peer cell %s fails its custody rows (cellctl check %s):\n  MISS  %s", verb, c.Name, c.Name, strings.Join(miss, "\n  MISS  "))
	}
}

// checkPeer: house's mechanics rows, then the custody rows.
func (c *Cell) checkPeer(k *checker, cfgArg string) {
	k.chk(isGitCheckout(c.Repo), "cell.env CELL_REPO is a git checkout: %s", c.Repo)
	k.chk(rootsValid(c.Env.Get("CELL_ROOTS")), "CELL_ROOTS well-formed: %s", c.Env.Get("CELL_ROOTS"))
	for _, e := range rootEntries(c.Env.Get("CELL_ROOTS")) {
		k.chk(isDir(e[1]), "root %s exists: %s", e[0], e[1])
		k.chk(isDir(filepath.Join(e[1], "docs", "streams")), "root %s carries docs/streams/", e[0])
	}
	for _, v := range strings.Fields(houseVerbs) {
		k.chk(isExecFile(filepath.Join(deskToolsBin(c.Env), v)), "desk verb: %s/%s", deskToolsBin(c.Env), v)
	}
	if c.Harness == "codex" && c.Env.Get("CELL_MODEL_POLICY") == "" {
		k.na("Claude config/plugin — not required by Codex")
	} else {
		cfg := resolveCfg(c.Env, cfgArg)
		k.chk(onPath("claude"), "claude on PATH")
		k.chk(c.pluginEnabled(cfg), "plugin assay@assay enabled for %s (config %s)", c.Repo, cfg)
	}
	runDir := filepath.Join(c.Dir, "run")
	k.chk(os.MkdirAll(runDir, 0o700) == nil && isWritableDir(runDir), "lock/run dir writable: %s", runDir)
	if c.Deskd == "1" {
		k.chk(isReadable(c.Env.GetOr("DESKD_APP_PEM", "/nonexistent")), "deskd read App key: %s", c.Env.GetOr("DESKD_APP_PEM", "unset"))
	} else {
		k.na("deskd — not applicable with DESKD=0 (no deskd on this cell)")
	}
	for _, r := range c.peerCustodyRows(os.Environ()) {
		k.chk(r.ok, "%s", r.text)
	}
}

// newPeer scaffolds a peer cell. Nothing is read, copied or linked from the operator's config
// home, gh config or gitconfig: the config home, gh config and gitconfig are the cell's own.
func newPeer(e *Env, root, cell, repo, roots, port string) {
	if repo == "" || roots == "" {
		die("new: --kind peer needs --repo <checkout> and --roots '<owner>/<repo>=<abs path>,...'")
	}
	if cell == "" {
		die("new: a cell name is required (cellctl new <cell> --kind peer …)")
	}
	if !rootsValid(roots) {
		die("new: --roots is malformed")
	}
	if !isGitCheckout(repo) {
		die("new: --repo is not a git checkout: %s", repo)
	}
	for _, en := range rootEntries(roots) {
		if !isDir(en[1]) {
			die("new: --roots path does not exist: %s (%s)", en[1], en[0])
		}
	}
	d := filepath.Join(root, cell)
	if _, err := os.Lstat(d); err == nil {
		die("%s already exists (cellctl new never overwrites a cell — remove it yourself, or pick another name)", d)
	}
	home := filepath.Join(d, "home")
	cfg := filepath.Join(home, ".config", "assay")
	gh := filepath.Join(home, ghConfigRelPath)
	mustMkdirAll(cfg, gh, filepath.Join(d, "worktrees"), filepath.Join(d, "shim"))
	chmod700(home, filepath.Join(home, ".config"), cfg, gh)
	repos := labelRepos(roots)
	writeFileMode(filepath.Join(cfg, "roster.env"), 0o600,
		"# peer cell roster — this cell's OWN roster, never a copy of the operator's. It lists only\n"+
			"# the CELL_ROOTS repos.\n"+
			deskkit.EnvAllowedRepos+"="+strings.Join(repos, ",")+"\n"+
			"# Fill in by hand: ASSAY_TRUSTED_LOGINS, ASSAY_BLESS_LOGIN, ASSAY_TRUSTED_BOT_SLUGS (this cell's\n"+
			"# own App bindings), ASSAY_SCAN_REPOS.\n")
	if err := os.Chmod(filepath.Join(cfg, "roster.env"), 0o600); err != nil {
		die("new: cannot chmod %s: %v", filepath.Join(cfg, "roster.env"), err)
	}
	writeFileMode(filepath.Join(home, ".gitconfig"), 0o600,
		"# peer cell git config: the empty helper resets git's credential helper list, so raw git in a\n"+
			"# role window never reaches the operator's credential store.\n[credential]\n\thelper =\n")
	if err := os.Chmod(filepath.Join(home, ".gitconfig"), 0o600); err != nil {
		die("new: cannot chmod %s: %v", filepath.Join(home, ".gitconfig"), err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	writeFile(filepath.Join(d, "cell.env"), fmt.Sprintf(`# cellctl cell.env — %s (peer, scaffolded %s)
CELL=%s
CELL_KIND=peer
CELL_FORGE=github
CELL_REPO=%s
# The stream-root map, exported to every role window as DESK_ROOTS.
CELL_ROOTS=%s
FORGE_API_BASE=https://api.%s
ROLES="%s"
`+houseCellEnvTail, cell, today, cell, repo, roots, e.GetOr("GITHUB_HOST", "github.com"), strings.Join(knownRoles, " "), cell, cell, port))
	writeFile(filepath.Join(d, "README.md"), fmt.Sprintf(peerReadme, cell, cfg, cell, cell, cell))
	fmt.Printf("[new] scaffolded %s (peer cell) — see %s/README.md for the hand steps\n", d, d)
}

const peerReadme = "# %s cell (peer) — scaffolded by cellctl\n" + `
A peer cell runs the house mechanics (every role, cadence, status, down, reset, reconcile) under
its OWN identities. ` + "`%s`" + ` is a real directory: the desk verbs read this cell's roster,
apps.env and App keys, never yours. Every role window carries ` + "`ASSAY_CELL_IDENTITY_HOME`" + `, so a
desk verb run by absolute path refuses rather than mint as your Apps.

Hand steps before ` + "`cellctl check %s`" + `:

1. Fill ` + "`home/.config/assay/apps.env`" + ` with this cell's App ids (and ` + "`<ROLE>_APP=<slug>`" + `
   bindings, if any). Keep it mode 0600.
2. Put each role's App key in ` + "`home/.config/assay/`" + ` under both names the desk verbs read,
   ` + "`<slug>.pem`" + ` and ` + "`<role>-app.pem`" + `, as regular 0600 files, or as links that resolve
   inside this cell directory. Never a link into your own config home.
3. Fill the roster's trust lines in ` + "`home/.config/assay/roster.env`" + `.

The harness login stays yours, as in a house cell. The boundary is accidental use: the window
still runs as your OS user, so a process that calls git by absolute path, reads your files
directly or talks to the keychain is out of reach here. Per-role OS identity is a
separate change. Within that boundary:

- The custody rows refuse a credential in the repository config of CELL_REPO or any
  CELL_ROOTS checkout (a helper, an extra header, a URL with userinfo).
- The marker refusals apply only where the marker is set, as in this cell's windows.
- Helpers cellctl starts for this cell (deskwt, gc, deskd) are composed as the window is:
  the shell's identity, git, ssh and netrc variables are removed.
- A per-run ` + "`--kind`" + ` other than peer is refused for this cell, and no kind change leads out of
  peer: scaffold a new cell of the kind you want.

Then ` + "`cellctl desk %s <role>`" + ` or ` + "`cellctl up %s`" + `.
`

// peerCellForSet is the cell as `set --kind peer` would leave it, for the custody rows: the
// cell's own paths, the effective ROLES and the launching environment with this call's pairs.
func peerCellForSet(envfile string, kvs []string) *Cell {
	// The process layer (HOME, for the operator's config home) from the boot environment, with
	// the two file layers and this call's pairs as effectiveCellEnv reads them over it.
	e := bootCellEnv(envfile)
	files := effectiveCellEnv(envfile, kvs)
	for k, layer := range files.src {
		e.putFrom(k, files.vals[k], layer)
	}
	dir := filepath.Dir(envfile)
	c := &Cell{Env: e, Dir: dir, Kind: "peer", Name: e.GetOr("CELL", filepath.Base(dir))}
	c.Home = filepath.Join(dir, "home")
	c.Config = filepath.Join(c.Home, ".config", "assay")
	roles := e.Get("ROLES")
	if roles == "" {
		roles = rolesDefault
	}
	c.Roles = strings.Fields(roles)
	return c
}

// identityShown is the identity field of the [dry-run] and [launch] lines: a peer cell's desks
// act as the cell's own Apps. Empty on every other kind, so their lines are unchanged.
func (c *Cell) identityShown() string {
	if c.Kind != "peer" {
		return ""
	}
	return " identity=cell (home/.config/assay)"
}

// listSuffix renders names as ": a, b" for a row, or "" when there are none.
func listSuffix(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return ": " + strings.Join(names, ", ")
}

// lookupEnv is the value of k in env, or "".
func lookupEnv(env []string, k string) string {
	v := ""
	for _, kv := range env {
		if key, val, ok := strings.Cut(kv, "="); ok && key == k {
			v = val
		}
	}
	return v
}
