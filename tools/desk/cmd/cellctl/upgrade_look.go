package main

// upgrade_look.go — what `cellctl upgrade` looks at before it changes anything, and the change of
// the repository that it proposes.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func (u *upgrade) need(format string, a ...any) {
	u.person = append(u.person, fmt.Sprintf(format, a...))
}

func (u *upgrade) slug() string {
	url, _ := gitOut(u.c.Repo, "remote", "get-url", "origin")
	_, slug := remoteParts(url)
	return slug
}

func (u *upgrade) repo() deskkit.ForgeRepo {
	owner, name, _ := strings.Cut(u.slug(), "/")
	return deskkit.ForgeRepo{Owner: owner, Name: name}
}

// fetch brings refs of origin into dir the way the desks do, and else as the person would.
func (u *upgrade) fetch(dir string, args ...string) error {
	args = append([]string{"-C", dir, "fetch", "--quiet", "--no-tags"}, args...)
	if u.c.Forge == "gitlab" && isReadable(u.c.Env.Get("DESKD_GITLAB_TOKEN_FILE")) && u.c.gitlabGit(args...).Run() == nil {
		return nil
	}
	if out, err := shEnv(dir, []string{"GIT_TERMINAL_PROMPT=0"}, "git", args...); err != nil {
		url, _ := gitOut(dir, "remote", "get-url", "origin")
		return plainf("%s does not let this shell fetch (%s). When this works, the upgrade does too: git -C %s fetch origin", url, ending(out, 1), bashQuote(dir))
	}
	return nil
}

const mainRef = "refs/remotes/origin/main"

func (u *upgrade) readMain() error {
	if err := u.fetch(u.c.Repo, "origin", "+refs/heads/main:"+mainRef); err != nil {
		return err
	}
	var err error
	if u.main, err = gitOut(u.c.Repo, "rev-parse", mainRef); err != nil {
		return err
	}
	pins, err := gitOut(u.c.Repo, "show", u.main+":"+deskkit.AssayVersionsFile)
	if err != nil {
		return plainf("The main branch of %s has no file %s, so it does not say which release it uses. docs/adopting-assay.md says how a repository begins.", u.slug(), deskkit.AssayVersionsFile)
	}
	u.pins = []byte(pins + "\n")
	files, err := gitOut(u.c.Repo, "ls-tree", "-r", "--name-only", u.main, "docs/streams/")
	if err != nil {
		return err
	}
	u.convert = inTables(strings.Split(files, "\n"))
	return nil
}

var streamFile = regexp.MustCompile(`^docs/streams/(?:_archive/|archive/)?([^/]+)/(README\.md|records/|brief-)`)

// inTables: some stream has briefs and no records, so it may still keep a table. The conversion knows.
func inTables(files []string) bool {
	briefs, records := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		if m := streamFile.FindStringSubmatch(f); m != nil && m[2] == "records/" {
			records[m[1]] = true
		} else if m != nil && m[2] == "brief-" {
			briefs[m[1]] = true
		}
	}
	for s := range briefs {
		if !records[s] {
			return true
		}
	}
	return false
}

// tool is one of the programs that came with this one, or else of the release.
func (u *upgrade) tool(name string) string {
	if p := filepath.Join(u.beside, name); isExecFile(p) {
		return p
	}
	return filepath.Join(u.programs, name)
}

// oldPrograms is the folder of the tools that the desks use now.
func (u *upgrade) oldPrograms() string {
	dirs := []string{deskToolsBin(u.c.Env)}
	if p, err := exec.LookPath("deskboot"); err == nil {
		dirs = append(dirs, filepath.Dir(p))
	}
	for _, d := range dirs {
		if isExecFile(filepath.Join(d, "deskboot")) && !strings.HasPrefix(d, u.c.Dir+"/") {
			return d
		}
	}
	return ""
}

func releaseOf(program string) string {
	out, err := exec.Command(program, "--version").Output()
	if m := reInstalledRelease.FindSubmatch(out); err == nil && m != nil {
		return string(m[1])
	}
	return ""
}

func newer(a, b string) bool {
	order, ok := deskkit.CompareReleaseTags(a, b)
	return ok && order > 0
}

// lookOnly finds out which release to go to and what stands in the way. It writes only below the
// cell's upgrade folder.
func (u *upgrade) lookOnly() error {
	if err := u.readMain(); err != nil {
		return err
	}
	if u.st.Old == "" {
		u.st.Old = u.oldPrograms()
	}
	u.installed = releaseOf(filepath.Join(u.st.Old, "deskboot"))
	if u.agreed { // the new ones may be there already
		u.installed = releaseOf(filepath.Join(toolsDir, "deskboot"))
	}
	if u.st.From == "" {
		u.st.From = u.installed
	}
	if u.st.Main == "" {
		u.st.Main = u.main
	}
	tmp := filepath.Join(u.dir, "pins")
	if err := errors.Join(os.RemoveAll(tmp), os.MkdirAll(tmp, 0o700), os.WriteFile(filepath.Join(tmp, deskkit.AssayVersionsFile), u.pins, 0o600)); err != nil {
		return err
	}
	pinned, _, err := deskkit.UmbrellaPin(tmp)
	if err != nil {
		return err
	}
	if pinned == "" {
		pinned, _, _ = deskkit.ComponentPinTag(tmp, "statusgen")
	}
	u.pinned = pinned
	to := orWord(u.st.To, u.to)
	if u.installed != "" && newer(pinned, u.installed) {
		to = pinned // it is merged already: that is the release this cell is to have
	}
	if to != "" && newer(pinned, to) {
		to = pinned
	}
	if err := u.pin(tmp, to); err != nil {
		if reaches() {
			return err
		}
		u.need("%s", u.noWay())
	} else if u.st.To, _, err = deskkit.UmbrellaPin(tmp); err != nil {
		return err
	}
	u.look1()
	return nil
}

// pin moves the pins below root to the release to, or the newest, and pins a whole install.
func (u *upgrade) pin(root, to string) error {
	args := []string{"--root", root, "--fetch", "--adopt-umbrella-from-pins", "--install-platform", u.platform}
	if to != "" {
		args = append(args, "--to", to)
	}
	if local := filepath.Join(releaseCache(), "releases"); isDir(local) {
		args = append(args, "--releases", local)
	}
	out, err := sh(root, u.tool("upgrade-assay"), args...)
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 11 {
		return plainf("The release that was fetched does not carry the right signature, so it is not used and nothing was changed. Please report it at %s with these lines:\n%s", reportAt, ending(out, 4))
	}
	return err
}

const reportAt = "https://github.com/medici-finance/assay/security"

const releaseHome = "https://github.com/medici-finance/assay/releases"

func reaches() bool {
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Head(releaseHome)
	if err != nil {
		return false
	}
	return resp.Body.Close() == nil && resp.StatusCode < 400
}

func (u *upgrade) noWay() string {
	return fmt.Sprintf("This machine does not reach github.com, where the releases are. Let it through to github.com and release-assets.githubusercontent.com, or bring the files by hand: docs/adopting-assay-gitlab.md, \"Without a way to github.com\", names them; they go into %s", releaseCache())
}

// releaseCache is where the first-time line puts the release too.
func releaseCache() string {
	return filepath.Join(hostHome(newEnvFromProcess()), ".cache", "assay")
}

// look looks at everything and fetches the release. Afterwards the programs are those of the
// release To; without them, its own cellctl has done the rest.
func (u *upgrade) look() error {
	if err := u.lookOnly(); err != nil || len(u.person) > 0 {
		if err == nil {
			err = plain(u.list() + "\n\nNothing was changed. Do these, then type `cellctl upgrade` again.")
		}
		return err
	}
	if !u.agreed && u.installed == u.st.To && u.pinned == u.st.To && releaseOf(filepath.Join(toolsDir, "deskboot")) == u.st.To {
		u.programs = toolsDir // nothing to fetch
		return nil
	}
	stage := filepath.Join(releaseCache(), u.st.To)
	if !isExecFile(filepath.Join(stage, "bin", "cellctl")) {
		if isDir(filepath.Join(stage, "first")) {
			say("Checking the hash and the signature.")
		} else {
			say("Fetching Assay %s, about 800 MB, and checking its hash and signature.", u.st.To)
		}
	}
	u.programs = filepath.Join(stage, "bin")
	cmd := exec.Command(u.tool("deskinstall"), "--stage", stage, "--pins", filepath.Join(u.dir, "pins", deskkit.AssayVersionsFile))
	var said strings.Builder
	cmd.Stdout, cmd.Stderr = os.Stdout, &said
	if err := cmd.Run(); err != nil {
		if strings.Contains(said.String(), "sha256 mismatch") {
			return plainf("A file that was fetched is not the one that was released, so nothing of it is used and nothing was changed. If that stays so when you try again later, report it at %s with these lines:\n%s", reportAt, ending(said.String(), 4))
		}
		fmt.Fprintln(os.Stderr, ending(said.String(), 12))
		return plainf("The release could not be fetched and checked; the lines above say why. Nothing was changed. Type `cellctl upgrade` again to try it again.")
	}
	if !newer(u.st.To, cellctlVersion) {
		return nil
	}
	// The new release knows best what it needs.
	next := exec.Command(filepath.Join(u.programs, "cellctl"), "upgrade", u.c.Name, "--to", u.st.To)
	next.Stdin, next.Stdout, next.Stderr, next.Env = os.Stdin, os.Stdout, os.Stderr, append(os.Environ(), "CELLS_ROOT="+u.c.Root)
	u.programs = ""
	err := next.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		exitWith(ee.ExitCode())
	}
	return err
}

// look1 fills the list of what only a person can do, and what this program mends itself.
func (u *upgrade) look1() {
	c := u.c
	if runtime.GOOS == "linux" && runtime.GOARCH != "amd64" {
		u.need("There is no release for linux on %s. Move the cell to a machine with an amd64 processor.", runtime.GOARCH)
	}
	// The one that the programs of root use, and the one that gives a role its worktree.
	system := map[string]int{"gitlab": 46}[c.Forge]
	if !gitIs("/usr/bin/git", max(38, system)) || !gitIs("git", 46) {
		how := "Install a newer git in the image or with the package manager"
		if runtime.GOOS == "darwin" {
			how = "Install the Command Line Tools for Xcode in System Settings > General > Software Update, and with Homebrew: brew upgrade git"
		} else if raw, _ := os.ReadFile("/etc/os-release"); strings.Contains(string(raw), "ID=ubuntu") {
			how = "Update it with: sudo add-apt-repository -y ppa:git-core/ppa && sudo apt-get update && sudo apt-get install -y git"
		}
		u.need("/usr/bin/git must be version 2.%d or later, and the git on your PATH 2.46 or later. %s", max(38, system), how)
	}
	for _, r := range rootEntries(c.Env.Get("CELL_ROOTS")) {
		if err := u.fetch(r[1], "origin", "+refs/heads/main:"+mainRef); err != nil {
			u.need("%v", err)
			continue
		}
		if s, _ := gitOut(r[1], "rev-parse", "--is-shallow-repository"); s == "true" { // adds history, changes none
			if err := u.fetch(r[1], "--unshallow", "origin"); err != nil {
				u.need("The history of %s in %s is cut short, and the rest could not be fetched. %v", r[0], r[1], err)
			}
		}
	}
	if v := os.Getenv("CELL_ROOTS"); v != "" && c.Env.Source("CELL_ROOTS") != layerCellEnv {
		u.settings = append(u.settings, [2]string{"CELL_ROOTS", v})
	}
	if v := os.Getenv("GITLAB_API_BASE"); v != "" && c.forgeEndpointBase() == "" {
		u.settings = append(u.settings, [2]string{"GITLAB_API_BASE", v})
	}
	if v := deskToolsBin(c.Env); v != toolsDir {
		u.settings = append(u.settings, [2]string{"DESK_TOOLS_BIN", toolsDir})
	}
	if c.Harness == "claude" {
		u.config() // it stops here, and not after the merge, where there is none
	}
	if c.Harness == "claude" && !onPath("claude") {
		u.need("The program claude is not on your PATH, so the plugin cannot be updated. Open a shell where `claude --version` works.")
	}
	if u.inOwnWindow() {
		u.need("This window belongs to the cell, and the upgrade closes the cell's desks. Open another terminal window and type it there.")
	}
	u.lookRoot()
	u.lookCells()
	if c.Forge == "gitlab" && strings.Count(u.slug(), "/") != 1 {
		u.need("The project %s is not directly under one group, and Assay reads only GROUP/PROJECT. Move it in GitLab: Settings > General > Advanced > Transfer project.", u.slug())
		return
	}
	u.lookRoster()
	if c.Forge == "gitlab" {
		u.lookGitLab()
	} else if u.pinned != u.st.To || u.convert { // there will be a request
		f, err := forgeFor(u.repo(), "worker")
		if err == nil {
			_, err = f.OpenChangeForBranch(u.repo(), u.branch())
		}
		if err != nil {
			u.need("GitHub does not let the worker app of this cell read the pull requests of %s: %v", u.slug(), ending(err.Error(), 3))
		}
	}
}

// gitIs says whether the program is git 2.minor or later.
var gitIs = func(program string, minor int) bool {
	said, _ := exec.Command(program, "version").Output()
	var major, has int
	_, err := fmt.Sscanf(string(said), "git version %d.%d", &major, &has)
	return err == nil && (major > 2 || major == 2 && has >= minor)
}

// lookRoot: the tools must be root's own, so somebody has to be able to become root here.
func (u *upgrade) lookRoot() {
	if releaseOf(filepath.Join(toolsDir, "deskboot")) == u.st.To {
		return
	}
	if err := rootOwned("/usr/bin"); err != nil {
		u.need("The desk tools must belong to root and this machine cannot show that: %v. A pod needs its own user namespace switched off (hostUsers: true).", err)
	} else if err := rootOwned("/opt"); err != nil && exists("/opt") {
		u.need("Nobody but root may change /opt, where the desk tools go: %v. Correct it with: sudo chown root /opt && sudo chmod go-w /opt", err)
	}
	if os.Geteuid() != 0 && !onPath("sudo") {
		u.need("The new tools must be placed by root, and there is no sudo here. Put this line into the image of the pod instead, and start the pod again:\n%s", u.imageLine())
	}
	seen := ""
	for _, dir := range []string{"/opt", hostHome(u.c.Env)} {
		// POSIX df: the second line begins with the disk, and its fourth word is what is free, in KB.
		out, _ := exec.Command("df", "-Pk", dir).Output()
		if w := strings.Fields(string(out)); len(w) > 10 && w[7] != seen {
			seen = w[7]
			if free, err := strconv.Atoi(w[10]); err == nil && free < 4000<<10 {
				u.need("There are %d MB free on the disk of %s, and the upgrade needs about 4000. Free some space there.", free>>10, dir)
			}
		}
	}
}

// lookCells: programs that are exchanged under a running desk make it fail in the middle of its work.
// A cell of which it cannot be told counts as running.
func (u *upgrade) lookCells() {
	envs, _ := filepath.Glob(filepath.Join(u.c.Root, "*", "cell.env"))
	for _, p := range envs {
		dir := filepath.Dir(p)
		name := filepath.Base(dir)
		if name == u.c.Ref {
			continue
		}
		roles, _ := filepath.Glob(filepath.Join(dir, "run", "cadence", "*"))
		if exec.Command("tmux", "has-session", "-t", tmuxTarget(name+"-cell")).Run() == nil || slices.ContainsFunc(roles, func(role string) bool {
			busy, err := cellcadence.Probe(role)
			return busy || err != nil
		}) {
			u.need("The cell %s runs with the same tools. When its work is done, stop it with: CELLS_ROOT=%s cellctl down %s", name, bashQuote(u.c.Root), name)
		}
	}
}

func (u *upgrade) rosterPath() string { return filepath.Join(configOf(u.c), "roster.env") }

var allowedLine = regexp.MustCompile(`(?m)^(\s*(?:export\s+)?ASSAY_ALLOWED_REPOS=)(.*)$`)

// lookRoster adds the visibility that each repository of the roster lacks, as the forge has it.
func (u *upgrade) lookRoster() {
	raw, err := os.ReadFile(u.rosterPath())
	if err != nil {
		u.need("The settings of the desks could not be read: %v", err)
		return
	}
	text := allowedLine.ReplaceAllStringFunc(string(raw), func(line string) string {
		m := allowedLine.FindStringSubmatch(line)
		return m[1] + regexp.MustCompile(`[^\s,"']+`).ReplaceAllStringFunc(m[2], func(entry string) string {
			parts := strings.Split(entry, ":")
			if strings.HasSuffix(parts[0], "/*") || !strings.Contains(parts[0], "/") || slices.ContainsFunc(parts[1:], func(w string) bool { return deskkit.ParseVisibility(w) != deskkit.VisibilityUnknown }) {
				return entry
			}
			owner, name, _ := strings.Cut(parts[0], "/")
			repo := deskkit.ForgeRepo{Owner: owner, Name: name}
			if f, err := forgeFor(repo, "worker"); err == nil {
				if v, err := f.RepoVisibility(repo); err == nil && deskkit.ParseVisibility(v) != deskkit.VisibilityUnknown {
					return entry + ":" + v
				}
			}
			u.need("The forge did not say whether %s is private, internal or public. Add that word to it in ASSAY_ALLOWED_REPOS in %s, as in %s:private", parts[0], u.rosterPath(), entry)
			return entry
		})
	})
	if text != string(raw) {
		u.roster = text
	}
	if regexp.MustCompile(`(?m)^\s*(export\s+)?ASSAY_STRONG_MODELS=`).Match(raw) {
		return
	}
	var strong []string
	weak := []string{u.c.Env.Get("TIER_MODEL_MID_CLAUDE"), u.c.Env.Get("TIER_MODEL_FAST_CLAUDE")}
	for _, r := range u.c.upRoles(false) {
		if m := u.c.resolveRoleModel(r, u.c.Harness); m.OK && !slices.Contains(weak, m.Model) && !slices.Contains(strong, m.Model) {
			strong = append(strong, m.Model)
		}
	}
	u.models = strings.Join(strong, ",")
}

// lookGitLab: what the new release needs of the project and of the accounts of the roles.
func (u *upgrade) lookGitLab() {
	slug := u.slug()
	f, err := forgeFor(u.repo(), "worker")
	var raw json.RawMessage
	if err == nil {
		raw, err = f.RepoHardeningRead(u.repo(), deskkit.HardeningReadProject)
	}
	if err != nil {
		u.need("GitLab at %s could not be asked about %s: %v", u.c.ForgeAPIBase, slug, err)
		return
	}
	var p struct {
		Web      string `json:"web_url"`
		Pipeline bool   `json:"only_allow_merge_if_pipeline_succeeds"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		u.need("GitLab answered something else than the project %s: %v", slug, err)
		return
	}
	if p.Pipeline {
		u.blocked = p.Web + "/-/settings/merge_requests"
	}
	tokens, _ := filepath.Glob(filepath.Join(u.c.Env.Get("GITLAB_TOKEN_STORE"), "gitlab-*.token"))
	for _, t := range tokens {
		name, bot, err := u.account(t)
		if err != nil {
			u.need("The account behind %s could not be read: %v. Give the role a new token: tools/renew-fleet-gitlab-tokens.sh in the assay repository", t, err)
		} else if !bot {
			u.need("The role of %s uses the ordinary account %s, which counts as a person. Make a service account for it: docs/adopting-assay-gitlab.md, step 2.", filepath.Base(t), name)
		}
	}
}

func (u *upgrade) account(tokenFile string) (name string, bot bool, err error) {
	token, err := os.ReadFile(tokenFile)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(u.c.ForgeAPIBase, "/")+"/user", nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("PRIVATE-TOKEN", strings.TrimSpace(string(token)))
	resp, err := (&http.Client{Transport: gitcore.GatewayTransport(nil), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("GitLab answered %s", resp.Status)
	}
	var said struct {
		Username string `json:"username"`
		Bot      bool   `json:"bot"`
	}
	err = json.NewDecoder(resp.Body).Decode(&said)
	return said.Username, said.Bot, err
}

// build makes the change of the repository on top of main, in a checkout of its own, and names its
// commit; "" when main has it all.
func (u *upgrade) build() (string, error) {
	wt := filepath.Join(u.dir, "repo")
	if err := u.checkout(wt); err != nil {
		return "", err
	}
	if err := u.pin(wt, u.st.To); err != nil {
		return "", err
	}
	statusgen := filepath.Join(u.programs, "statusgen")
	if _, err := sh(wt, statusgen, "migrate", "gitlab-anchors", "--root", "."); err != nil {
		return "", err
	}
	settings := filepath.Join(wt, ".claude", "settings.json")
	if raw, err := os.ReadFile(settings); err == nil {
		if ref, err := marketplacePin(wt); err == nil {
			raw = []byte(strings.ReplaceAll(string(raw), `"v`+ref+`"`, `"`+u.st.To+`"`))
			if err := os.WriteFile(settings, raw, 0o644); err != nil {
				return "", err
			}
		}
	}
	if err := u.commit(wt, "Upgrade Assay to "+u.st.To); err != nil {
		return "", err
	}
	if u.convert {
		if _, err := sh(wt, statusgen, "migrate", "records-v1", "--root", "."); err != nil {
			u.need("The briefs could not be turned into records. %s", ending(err.Error(), 12))
			return "", nil
		}
		before, _ := gitOut(wt, "rev-parse", "HEAD")
		if err := u.commit(wt, "Keep the briefs' checks and results as records"); err != nil {
			return "", err
		}
		after, _ := gitOut(wt, "rev-parse", "HEAD")
		u.convert = before != after
		approved, _ := gitOut(wt, "grep", "--cached", "-l", `"kind":"approval"`, "--", ":(glob)docs/streams/**/records/*/import.jsonl")
		u.approves = len(strings.Fields(approved))
	}
	head, err := gitOut(wt, "rev-parse", "HEAD")
	if err != nil || head == u.main {
		return "", err
	}
	return head, nil
}

// checkout makes a fresh working tree of main at wt.
func (u *upgrade) checkout(wt string) error {
	_, _ = sh(u.c.Repo, "git", "worktree", "remove", "--force", wt)
	if err := os.RemoveAll(wt); err != nil {
		return err
	}
	if _, err := sh(u.c.Repo, "git", "worktree", "prune"); err != nil {
		return err
	}
	_, err := sh(u.c.Repo, "git", "worktree", "add", "--detach", "--quiet", wt, u.main)
	return err
}

func (u *upgrade) commit(wt, message string) error {
	if _, err := sh(wt, "git", "add", "-A"); err != nil {
		return err
	}
	if _, err := sh(wt, "git", "diff", "--cached", "--quiet"); err == nil {
		return nil
	}
	_, err := sh(wt, "git", append(u.identity(wt), "commit", "--quiet", "-m", message)...)
	return err
}

// identity is needed only where git has no name for the person, as in many pods.
func (u *upgrade) identity(wt string) []string {
	if mail, err := gitOut(wt, "config", "user.email"); err == nil && mail != "" {
		return nil
	}
	return []string{"-c", "user.name=cellctl upgrade", "-c", "user.email=cellctl@localhost"}
}

// inOwnWindow: this terminal is one of the cell's own windows.
func (u *upgrade) inOwnWindow() bool {
	tty := exec.Command("tty")
	tty.Stdin = os.Stdin
	mine, err := tty.Output()
	panes, _ := exec.Command("tmux", "list-panes", "-s", "-F", "#{pane_tty}", "-t", tmuxTarget(u.c.Session)).Output()
	return err == nil && slices.Contains(strings.Fields(string(panes)), strings.TrimSpace(string(mine)))
}
