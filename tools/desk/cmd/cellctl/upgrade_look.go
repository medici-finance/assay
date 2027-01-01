package main

// upgrade_look.go — what `cellctl upgrade` looks at before it changes anything, and the change of
// the repository that it proposes.

import (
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
	"syscall"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func (u *upgrade) need(format string, a ...any) {
	u.person = append(u.person, fmt.Sprintf(format, a...))
}

// repoAt reads something from the repository in dir as it is now.
func repoAt[T any](dir string, read func(*gitcore.Repo) (T, error)) (T, error) {
	r, err := gitcore.Open(dir)
	if err != nil {
		var none T
		return none, err
	}
	return read(r)
}

func originURL(dir string) (string, error) {
	return repoAt(dir, func(r *gitcore.Repo) (string, error) { return deskkit.SlugRemoteURL(r, "origin") })
}

// origin is where the forge has the repository in dir.
func origin(dir string) (host, slug string) {
	url, _ := originURL(dir)
	return remoteParts(url)
}

func commitAt(dir, rev string) (string, error) {
	return repoAt(dir, func(r *gitcore.Repo) (string, error) {
		id, err := r.Resolve(rev)
		return id.String(), err
	})
}

func filesAt(dir, rev string) ([]string, error) {
	return repoAt(dir, func(r *gitcore.Repo) ([]string, error) { return r.Files(rev) })
}

func fileAt(dir, rev, path string) (string, error) {
	return repoAt(dir, func(r *gitcore.Repo) (string, error) { return r.FileAt(rev, path) })
}

// changed lists what a commit changes against another one, each file with its content before or after.
func changed(dir, from, to string) ([]string, error) {
	return repoAt(dir, func(r *gitcore.Repo) (out []string, err error) {
		was, err := r.TreeEntries(from, true, false)
		if err != nil {
			return nil, err
		}
		now, err := r.TreeEntries(to, true, false)
		if err != nil {
			return nil, err
		}
		had := map[gitcore.TreeEntry]bool{}
		for _, e := range was {
			had[e] = true
		}
		for _, e := range now {
			if !had[e] {
				out = append(out, "+ "+e.Mode+" "+e.Hash+" "+e.Path)
			}
			delete(had, e)
		}
		for e := range had {
			out = append(out, "- "+e.Mode+" "+e.Hash+" "+e.Path)
		}
		slices.Sort(out)
		return out, nil
	})
}

// same: both commits hold the same files.
func same(dir, a, b string) bool {
	list, err := changed(dir, a, b)
	return err == nil && len(list) == 0
}

func (u *upgrade) slug() string {
	_, slug := origin(u.c.Repo)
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
		host, slug := origin(dir)
		return plainf("%s does not let this shell fetch %s (%s). When this works, the upgrade does too: git -C %s fetch origin", host, slug, ending(out, 1), bashQuote(dir))
	}
	return nil
}

const mainRef = "refs/remotes/origin/main"

func (u *upgrade) readMain() error {
	if err := u.fetch(u.c.Repo, "origin", "+refs/heads/main:"+mainRef); err != nil {
		return err
	}
	var err error
	if u.main, err = commitAt(u.c.Repo, mainRef); err != nil {
		return err
	}
	pins, err := fileAt(u.c.Repo, u.main, deskkit.AssayVersionsFile)
	if err != nil {
		return plainf("The main branch of %s has no file %s, so it does not say which release it uses (%v). docs/adopting-assay.md says how a repository begins.", u.slug(), deskkit.AssayVersionsFile, err)
	}
	u.pins = []byte(pins)
	files, err := filesAt(u.c.Repo, u.main)
	if err != nil {
		return err
	}
	u.convert = inTables(files)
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
		if at, err := filepath.EvalSymlinks(d); err == nil && isExecFile(filepath.Join(d, "deskboot")) && !inCell(at) {
			if at == toolsAt() {
				return toolsDir
			}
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

var reaches = func() bool {
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Head(releaseHome)
	if err != nil {
		return false
	}
	return resp.Body.Close() == nil && resp.StatusCode < 400
}

// lost is the error of something that needed github.com, or that github.com does not answer now.
func lost(err error) error {
	if err == nil || reaches() {
		return err
	}
	return noAnswer
}

const noAnswer = plain("github.com does not answer now, and the release comes from there. Type `cellctl upgrade` again when it answers.")

func (u *upgrade) noWay() string {
	return fmt.Sprintf("This machine does not reach github.com, where the releases are. Let it through to github.com and release-assets.githubusercontent.com, or bring the files by hand: docs/adopting-assay-gitlab.md, \"Without a way to github.com\", names them; they go into %s", releaseCache())
}

// gitLocks are the files of a git folder that git replaces through a lock beside them, and that a fetch,
// a push, a commit or a worktree needs. Every branch has such a lock too. Those that hold up only git's
// housekeeping (gc.pid, objects/*) are left out. Other programs have lock files of their own in the same
// folder that nobody may remove, such as Assay's assay-maintenance.lock; so only these names count.
var gitLocks = []string{"index", "HEAD", "ORIG_HEAD", "config", "config.worktree", "packed-refs", "shallow"}

// locks are the leftover locks of git in a checkout and in the worktrees that the desks have of it, quoted.
func (u *upgrade) locks(repo string) []string {
	g, err := gitcore.CommonDir(repo)
	if err != nil {
		return nil // the fetch says it
	}
	var out []string
	look := func(dir string) {
		for _, name := range gitLocks {
			if p := filepath.Join(dir, name+".lock"); exists(p) {
				out = append(out, p)
			}
		}
	}
	look(g)
	_ = filepath.WalkDir(filepath.Join(g, "refs"), func(p string, _ os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".lock") {
			out = append(out, p)
		}
		return nil
	})
	for _, role := range knownRoles {
		wt := roleStatePath(filepath.Join(u.c.Dir, "worktrees"), role)
		if common, err := gitcore.CommonDir(wt); err == nil && common == g {
			if own, err := gitcore.GitDir(wt); err == nil {
				look(own)
			}
		}
	}
	for i := range out {
		out[i] = bashQuote(out[i])
	}
	return out
}

// releaseCache is where the first-time line puts the release too.
func releaseCache() string {
	return filepath.Join(hostHome(newEnvFromProcess()), ".cache", "assay")
}

// look looks at everything and fetches the release. Afterwards the programs are those of the
// release To; without them, its own cellctl has done the rest.
func (u *upgrade) look() error {
	if err := errors.Join(u.lookOnly(), u.onlyYou()); err != nil {
		return err
	}
	if !u.agreed && u.installed == u.st.To && u.pinned == u.st.To && releaseOf(filepath.Join(toolsDir, "deskboot")) == u.st.To {
		u.programs = toolsDir // nothing to fetch
		return nil
	}
	u.tryRoot()
	if err := u.stage(); err != nil && !u.agreed {
		return plainf("%v\nNothing was changed.", err)
	} else if err != nil || !newer(u.st.To, cellctlVersion) {
		return err
	}
	// The new release knows best what it needs.
	next := exec.Command(filepath.Join(u.programs, "cellctl"), "upgrade", u.c.Name, "--to", u.st.To)
	next.Stdin, next.Stdout, next.Stderr, next.Env = os.Stdin, os.Stdout, os.Stderr, append(os.Environ(), "CELLS_ROOT="+u.c.Root)
	u.handed = true
	err := next.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		return err
	}
	exitWith(next.ProcessState.ExitCode())
	return nil
}

func (u *upgrade) assets() string { return filepath.Join(releaseCache(), u.st.To, "assets") }

// stage fetches what is missing of the release To, checks all of it and unpacks its programs anew.
func (u *upgrade) stage() error {
	if isDir(u.assets()) {
		say("Checking the hash and the signature of Assay %s.", u.st.To)
	} else {
		say("Fetching Assay %s, about 800 MB, and checking its hash and signature.", u.st.To)
	}
	stage := filepath.Dir(u.assets())
	u.programs = filepath.Join(stage, "bin")
	cmd := exec.Command(u.tool("deskinstall"), "--stage", stage, "--pins", filepath.Join(u.dir, "pins", deskkit.AssayVersionsFile))
	var said strings.Builder
	cmd.Stdout, cmd.Stderr = os.Stdout, &said
	if err := cmd.Run(); err != nil {
		if strings.Contains(said.String(), "sha256 mismatch") {
			return plainf("A file that was fetched is not the one that was released, so nothing of it is used. If that stays so when you try again later, report it at %s with these lines:\n%s", reportAt, ending(said.String(), 4))
		}
		if !reaches() {
			return noAnswer
		}
		return plainf("%s\nThe release could not be fetched and checked; %s. Type `cellctl upgrade` again to try it again.", ending(said.String(), 12), whyNot(err))
	}
	return nil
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
		if locks := u.locks(r[1]); len(locks) > 0 {
			time.Sleep(upgradePoll / 10) // one of a git that works goes away
			if again := u.locks(r[1]); slices.ContainsFunc(locks, func(l string) bool { return slices.Contains(again, l) }) {
				u.need("A git that was cut off left a lock in %s. When no git works there, remove it with: rm %s", r[1], strings.Join(again, " "))
				continue
			}
		}
		if err := u.fetch(r[1], "origin", "+refs/heads/main:"+mainRef); err != nil {
			u.need("%v", err)
			continue
		}
		g, err := gitcore.CommonDir(r[1])
		if err == nil && exists(filepath.Join(g, "shallow")) { // adds history, changes none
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
	u.lookEnded()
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
	return atLeast(strings.TrimPrefix(string(said), "git version "), 2, minor)
}

// atLeast says whether version is major.minor or later.
func atLeast(version string, major, minor int) bool {
	var a, b int
	_, err := fmt.Sscanf(version, "%d.%d", &a, &b)
	return err == nil && (a > major || a == major && b >= minor)
}

// tryRoot tries whether anything can be written where the tools go. A report doesn't, because it writes nothing.
func (u *upgrade) tryRoot() {
	if releaseOf(filepath.Join(toolsDir, "deskboot")) == u.st.To || euid() != 0 && !onPath("sudo") { // lookRoot has said it
		return
	}
	try, err := os.MkdirTemp(u.rootFolder(), ".assay-")
	if err == nil {
		err = os.Remove(try)
	}
	if errors.Is(err, syscall.EROFS) || euid() == 0 && err != nil {
		u.need("The new tools go into %s, and nothing can be written there: %v. Put this line into the image of the pod instead, and start the pod again:\n%s", filepath.Dir(toolsDir), err, u.imageLine())
	}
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
	if euid() != 0 && !onPath("sudo") {
		u.need("The new tools must be placed by root, and there is no sudo here. Put this line into the image of the pod instead, and start the pod again:\n%s", u.imageLine())
	}
	cache, desks := "", 0 // what `up` wants to find free, in MB, in a cell that keeps its own Go cache
	if p, err := u.c.cachePolicy(); err == nil && p != nil {
		cache, desks = p.Root, int((p.Floor+uint64(p.Budget)/4)>>20)
		if !exists(cache) {
			cache = u.c.Dir
		}
	}
	disk, free, need := map[string]string{}, map[string]int{}, map[string]int{}
	for _, dir := range []string{"/opt", hostHome(u.c.Env), cache} {
		// POSIX df: the second line begins with the disk, and its fourth word is what is free, in KB.
		out, _ := exec.Command("df", "-Pk", dir).Output()
		if w := strings.Fields(string(out)); dir != "" && len(w) > 10 {
			kb, err := strconv.Atoi(w[10])
			if err != nil {
				continue
			}
			if d := w[7]; dir == cache {
				need[d] += desks
			} else {
				need[d] = 4000
			}
			disk[w[7]], free[w[7]] = dir, kb>>10
		}
	}
	for d, dir := range disk {
		if free[d] < need[d] {
			u.need("There are %d MB free on the disk of %s, and the upgrade and the desks need about %d. Free some space there.", free[d], dir, need[d])
		}
	}
}

// rootFolder is where root can prepare the exchange of the tools: the folder nearest to them that is
// there and that nobody else can change.
func (u *upgrade) rootFolder() string {
	dir := filepath.Dir(toolsDir)
	for dir != filepath.Dir(dir) && (!isDir(dir) || rootOwned(dir) != nil) {
		dir = filepath.Dir(dir)
	}
	return dir
}

// others ends the run where another cell runs with the tools that are to be exchanged.
func (u *upgrade) others() error {
	u.person = nil
	u.lookCells()
	return u.onlyYou()
}

// lookCells: programs that are exchanged under a running desk make it fail in the middle of its work.
// A cell of which it cannot be told counts as running.
func (u *upgrade) lookCells() {
	others, err := u.otherCells()
	if err != nil {
		u.need("Whether another cell runs cannot be told, because the programs of this machine cannot be listed: %v. This has to work: ps -A", err)
	}
	for _, o := range others {
		switch {
		case o.unread != nil && len(o.desks) > 0:
			u.need("The cell %s runs with the same tools, and no command can stop it, because its settings cannot be read: %v\nWhen its work is done, end it with: kill %s", o.Ref, o.unread, pids(o.desks))
		case o.unread != nil:
			u.need("Whether the cell %s runs cannot be told, because its settings cannot be read: %v", o.Ref, o.unread)
		case o.unsure != "":
			u.need("Whether the cell %s runs cannot be told. %s", o.Ref, o.unsure)
		case o.runs:
			u.need("The cell %s runs with the same tools. When its work is done, stop it with: %s", o.Ref, o.command("down"))
		}
	}
}

// tellClosed names the cells that may have been stopped for this.
func (u *upgrade) tellClosed() {
	others, err := u.otherCells()
	for _, o := range others {
		if err == nil && o.unread == nil && !o.runs {
			say("The cell %s is still closed: %s", o.Ref, o.command("up"))
		}
	}
}

// otherCell is a cell of this machine beside the one that is upgraded.
type otherCell struct {
	Cell              // what its settings say
	unread error      // they cannot be read
	desks  []leftover // the programs of its desks, without what these started
	unsure string     // why it cannot be told whether it runs, and what settles that
	runs   bool
}

// command is a line that works for this cell, whatever root it is in and wherever its desks are.
func (o *otherCell) command(verb string) string {
	line := "CELLS_ROOT=" + bashQuote(o.Root) + " cellctl " + verb + " " + bashQuote(o.Ref)
	if at := o.deskCockpit(); verb == "down" && (at == "herdr" || at == "orca") && o.Kind != "container" && o.Kind != "scrubbed" {
		line += " --cockpit " + at
	}
	return line
}

// markedCells is what the running programs say of the cells they belong to.
var markedCells = cellstop.AllMarked

// ownerOf is who owns a file or link, and onlyMine refuses a folder that others could change, or one above it.
var (
	ownerOf  = fileOwnerUID
	onlyMine = deskkit.HotfixOwnedBy(uint32(os.Geteuid())) //nolint:gosec // a uid
)

// ours: each of these that is there belongs to the person or to root, and so does what it leads to.
func ours(paths ...string) bool {
	return !slices.ContainsFunc(paths, func(p string) bool {
		return slices.ContainsFunc([]string{p, realPath(p)}, func(p string) bool {
			uid, err := ownerOf(p)
			return err == nil && uid != 0 && uid != os.Geteuid() || err != nil && !errors.Is(err, os.ErrNotExist)
		})
	})
}

// otherCells are those of the person in all the folders where cells are looked for, and those that a running
// desk names as its own, wherever they are. Two roots may hold the same name, so a cell is known by its folder.
// The error says that the running programs cannot be listed; then the cells are those of the folders.
func (u *upgrade) otherCells() ([]otherCell, error) {
	desks := map[string][]leftover{}
	marked, err := markedCells()
	var dirs []string
	for _, root := range append([]string{u.c.Root}, cellRoots(newEnvFromProcess())...) {
		envs, _ := filepath.Glob(filepath.Join(root, "*", "cell.env"))
		for _, p := range envs {
			dirs = append(dirs, filepath.Dir(p))
		}
	}
	var named []string
	for m, procs := range marked {
		for _, p := range procs {
			if dir := realPath(m.Dir); !p.Orphan && !slices.ContainsFunc(procs, func(o cellstop.Marked) bool { return o.PID == p.Parent }) {
				desks[dir] = append(desks[dir], leftover{Marked: p})
				named = append(named, m.Dir)
			}
		}
	}
	slices.Sort(named)
	seen := map[string]bool{realPath(u.c.Dir): true}
	var out []otherCell
	for _, dir := range append(dirs, named...) {
		if at := realPath(dir); !seen[at] {
			seen[at] = true
			if len(desks[at]) == 0 && !ours(dir, filepath.Join(dir, "cell.env")) {
				continue
			}
			out = append(out, readOther(dir, desks[at], u.c.Session))
		}
	}
	return out, err
}

// readOther reads the cell in dir, whose desks run these programs, and whether it runs: its session of tmux
// is there and is not ours, or the one on a socket of its own that a scrubbed cell has, a role of it is held,
// or a desk of it is among the programs. What cannot be told counts as running. Nothing is opened that
// belongs to another user.
func readOther(dir string, desks []leftover, session string) otherCell {
	o := otherCell{Cell: Cell{Dir: dir}, desks: desks}
	o.Root, o.Ref = cellAddress(filepath.Dir(dir), filepath.Base(dir))
	p := filepath.Join(dir, "cell.env")
	env, err := (*Env)(nil), errors.New("they belong to another user")
	if ours(dir, p, cellDefaultsFor(p)) {
		env, err = readCellEnv(p)
	}
	if err != nil {
		o.Env, o.unread, o.runs = &Env{}, err, true
		return o
	}
	o.Env = fileLayers(env)
	o.Kind, o.Name = o.Env.Get("CELL_KIND"), o.Env.GetOr("CELL", o.Ref)
	o.Session = o.Env.GetOr("TMUX_SESSION", o.Name+"-cell")
	run, cadence := filepath.Join(dir, "run"), filepath.Join(dir, "run", "cadence")
	if !ours(run, cadence) {
		o.unsure, o.runs = fmt.Sprintf("%s or what is in it belongs to another user, so I asked nothing there. When the cell is closed, this settles it: mv %[2]s %[2]s.old", run, bashQuote(run)), true
		return o
	}
	private, err := privateSession(run, o.Name+"-cell")
	if err != nil {
		o.unsure, o.runs = fmt.Sprintf("Others could answer at %s, so I did not ask there: %v. When the cell is closed, this settles it: rm -f %s", filepath.Join(run, "tmux.sock"), err, bashQuote(filepath.Join(run, "tmux.sock"))), true
		return o
	}
	held := func() bool {
		roles, err := os.ReadDir(cadence)
		return err != nil && !errors.Is(err, os.ErrNotExist) || slices.ContainsFunc(roles, func(role os.DirEntry) bool {
			if role.Type().IsRegular() { // what a file manager leaves is no role
				return false
			}
			at := o.cadenceDir(role.Name())
			if !ours(at, filepath.Join(at, "owner.lock")) {
				return true
			}
			busy, err := cellcadence.Probe(at)
			return busy || err != nil
		})
	}
	o.runs = len(desks) > 0 || o.Session != session && sessionRuns(o.Session) || private || held()
	return o
}

func sessionRuns(name string) bool {
	return exec.Command("tmux", "has-session", "-t", tmuxTarget(name)).Run() == nil
}

// privateSession: the tmux that answers in the folder run, if one does, has this session. It is asked only
// where nobody but the person can have put it there, and by its name in the folder that was looked at.
func privateSession(run, name string) (bool, error) {
	at := realPath(run)
	fi, err := os.Lstat(filepath.Join(at, "tmux.sock"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case fi.Mode().Type() != os.ModeSocket:
		return false, errors.New("it is no socket")
	case !ours(filepath.Join(at, "tmux.sock")):
		return false, errors.New("it belongs to another user")
	case fi.Mode().Perm()&0o002 != 0:
		return false, errors.New("everybody may use it")
	}
	if err := onlyMine(at); err != nil {
		return false, err
	}
	ask := exec.Command("tmux", "-S", "tmux.sock", "has-session", "-t", tmuxTarget(name))
	ask.Dir = at
	return ask.Run() == nil, nil
}

func (u *upgrade) rosterPath() string {
	p := filepath.Join(configOf(u.c), "roster.env")
	if at, err := filepath.EvalSymlinks(p); err == nil {
		return at
	}
	return p
}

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

// mergeSettings is what GitLab says about merging in a project.
type mergeSettings struct {
	Web    string `json:"web_url"`
	Strict bool   `json:"only_allow_merge_if_pipeline_succeeds"` // it does not merge while a check is red
	Text   string `json:"merge_commit_template"`
}

// page is where a person changes them.
func (m mergeSettings) page() string { return m.Web + "/-/settings/merge_requests" }

func (u *upgrade) mergeSettings() (m mergeSettings, err error) {
	f, err := forgeFor(u.repo(), "worker")
	if err != nil {
		return m, err
	}
	raw, err := f.RepoHardeningRead(u.repo(), deskkit.HardeningReadProject)
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	return m, err
}

// lookGitLab: what the new release needs of the project and of the accounts of the roles.
func (u *upgrade) lookGitLab() {
	set, err := u.mergeSettings()
	if err != nil {
		u.need("GitLab at %s could not be asked about %s: %v", u.c.ForgeAPIBase, u.slug(), err)
		return
	}
	if set.Strict {
		u.blocked = set.page()
	}
	if f, err := forgeFor(u.repo(), "worker"); err == nil {
		if v, err := versionOf(f); err == nil && atLeast(v, 1, 0) && !atLeast(v, 17, 9) {
			u.oldGitLab = v
		}
	}
	jobs, _ := fileAt(u.c.Repo, u.main, jobFile)
	runs := regexp.MustCompile(`(?m)^[^#\n]*\bstatusgen -`).MatchString(jobs) // the project has Assay's jobs
	var low []string
	tokens, _ := filepath.Glob(filepath.Join(u.c.Env.Get("GITLAB_TOKEN_STORE"), "gitlab-*.token"))
	for _, t := range tokens {
		role := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(t), "gitlab-"), ".token")
		who, err := u.account(role)
		if err != nil {
			u.need("The account behind %s could not be read: %v. Give the role a new token: tools/renew-fleet-gitlab-tokens.sh in the assay repository", t, err)
		} else if who.Type != "Bot" {
			u.need("The role of %s uses the ordinary account %s, which counts as a person. Make a service account for it: docs/adopting-assay-gitlab.md, step 2.", filepath.Base(t), who.Login)
		} else if role == "board-writer" && runs && !u.namesWriter() {
			u.needWriter("From this version on, a job of "+u.slug()+" records what you merge, and your roster does not name the account that does it.", who, who.Email)
		} else if role == "issue-loop" || role == "intake-loop" { // once they only wrote comments
			if level, err := u.level(role); err != nil {
				u.need("What the account %s may do in %s could not be read: %v", who.Login, u.slug(), err)
			} else if level < deskkit.GitLabDeveloper {
				low = append(low, who.Login)
			}
		}
	}
	if len(low) > 0 {
		u.need("The new version lets %s open merge requests, and for that GitLab wants the role Developer. Give it to them at %s/-/project_members, or in the group that this page names as their source.", strings.Join(low, " and "), u.webBase())
	}
}

// level is what the account of a role may do in the project.
func (u *upgrade) level(role string) (int, error) {
	f, err := forgeFor(u.repo(), role)
	if err != nil {
		return 0, err
	}
	return levelOf(f, u.repo())
}

// account is the one that a role's token belongs to.
func (u *upgrade) account(role string) (deskkit.Account, error) {
	f, err := forgeFor(u.repo(), role)
	if err != nil {
		return deskkit.Account{}, err
	}
	return accountOf(f)
}

// build makes the change of the repository on top of main, in a checkout of its own, and names its
// commit; "" when main has it all.
func (u *upgrade) build() (string, error) {
	wt := filepath.Join(u.dir, "repo")
	if err := u.checkout(wt); err != nil {
		return "", err
	}
	if err := u.pin(wt, u.st.To); err != nil {
		return "", lost(err)
	}
	statusgen := filepath.Join(u.programs, "statusgen")
	if _, err := sh(wt, statusgen, "migrate", "gitlab-anchors", "--root", "."); err != nil {
		return "", err
	}
	if err := u.job(wt); err != nil {
		return "", err
	}
	settings, linked := filepath.Join(wt, ".claude", "settings.json"), false
	u.linked = ""
	for _, p := range []string{filepath.Dir(settings), settings} { // what a link names may lie outside of the checkout
		linked = linked || isLink(p)
	}
	if raw, err := os.ReadFile(settings); err == nil {
		if ref, err := marketplacePin(wt); err == nil && linked {
			if "v"+ref != u.st.To {
				u.linked = ref
			}
		} else if err == nil {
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
		if _, err := sh(wt, statusgen, "migrate", "records-v1", "--root", "."); err != nil && strings.Contains(err.Error(), "held-unread") {
			who, mail := u.boardWriter()
			u.needWriter("The board of "+u.slug()+" lists work that has no record, and your roster does not name the account that keeps it, so that list cannot be read.", who, mail)
			return "", nil
		} else if err != nil {
			u.need("The briefs could not be turned into records. %s", ending(err.Error(), 12))
			return "", nil
		}
		before := headID(wt)
		if err := u.commit(wt, "Keep the briefs' checks and results as records"); err != nil {
			return "", err
		}
		u.convert = before != headID(wt)
		files, err := filesAt(wt, "HEAD")
		if err != nil {
			return "", err
		}
		u.approves = 0
		for _, f := range files {
			if importFile.MatchString(f) {
				if raw, _ := os.ReadFile(filepath.Join(wt, f)); strings.Contains(string(raw), `"kind":"approval"`) {
					u.approves++
				}
			}
		}
	}
	head, err := commitAt(wt, "HEAD")
	if err != nil || head == u.main {
		return "", err
	}
	return head, nil
}

var (
	importFile = regexp.MustCompile(`^docs/streams/.+/records/[^/]+/import\.jsonl$`)
	authorMail = regexp.MustCompile(`(?m)^author .*<([^<>]*)> `)
	commitTime = regexp.MustCompile(`(?m)^committer .*> (\d+) `)
)

func isLink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

// lastBoard is the newest commit, by its date, of the job that keeps the board, and the address of its
// author.
func (u *upgrade) lastBoard() (sha, mail string) {
	sha, _ = repoAt(u.c.Repo, func(r *gitcore.Repo) (string, error) {
		all, err := r.Log(u.main)
		newest, last := "", int64(-1)
		for _, id := range all {
			if s, _ := r.CommitSubject(id); !strings.HasPrefix(s, "chore(board): reconcile ") {
				continue
			}
			raw, err := r.RawCommit(id)
			if err != nil {
				return "", err
			}
			who, when := authorMail.FindSubmatch(raw), commitTime.FindSubmatch(raw)
			if who == nil || when == nil {
				continue
			}
			if at, _ := strconv.ParseInt(string(when[1]), 10, 64); at > last {
				newest, last, mail = id, at, string(who[1])
			}
		}
		return newest, err
	})
	return sha, mail
}

// job brings GitLab's job file up to this release. statusgen writes the file only into a new project,
// so an old project has the one of its first day. What the installed release would write and what this
// one writes differ in some lines; those are changed and the project's own lines stay. Where both
// changed the same lines, the file stays as it is and the person gets the ones that run statusgen.
const jobFile = ".gitlab-ci.yml"

func (u *upgrade) job(wt string) error {
	u.jobs, u.jobLines, u.jobsElse, u.records, u.recordsNot = false, nil, false, false, false
	file := filepath.Join(wt, jobFile)
	had, err := os.ReadFile(file)
	if u.c.Forge != "gitlab" || errors.Is(err, os.ErrNotExist) || isLink(file) {
		return nil
	} else if err != nil {
		return err
	}
	dir := filepath.Join(u.dir, "jobs")
	defer func() { _ = os.RemoveAll(dir) }()
	writes := func(statusgen, in string) ([]byte, error) {
		in = filepath.Join(dir, in)
		if err := errors.Join(os.RemoveAll(in), os.MkdirAll(in, 0o700)); err != nil {
			return nil, err
		}
		if _, err := sh(in, statusgen, "init", "--forge", "gitlab", "--root", "."); err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(filepath.Join(in, jobFile))
		return raw, err
	}
	want, err := writes(filepath.Join(u.programs, "statusgen"), "now")
	if err != nil {
		return err
	}
	onPath, _ := exec.LookPath("statusgen")
	for _, old := range []string{filepath.Join(u.st.Old, "statusgen"), onPath, filepath.Join(toolsDir+".before", "statusgen")} {
		before, err := writes(old, "was")
		if err != nil || string(before) == string(want) {
			continue // none there, or the new one already
		}
		out, err := merge3(dir, string(had), string(before), string(want))
		if err != nil {
			return err
		}
		if out != "" {
			if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
				return err
			}
		}
		break
	}
	has, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	u.jobs = string(has) != string(had)
	u.jobsElse = regexp.MustCompile(`(?m)^include:`).Match(has) && !regexp.MustCompile(`(?m)^[^#\n]*\bstatusgen -`).Match(has)
	records := regexp.MustCompile(`(?m)^[^#\n]*\bstatusgen reconcile `)
	u.records = records.Match(has)
	u.recordsNot = !u.records && records.Match(want)
	for l := range strings.Lines(string(want)) {
		if l = strings.TrimSpace(l); !strings.HasPrefix(l, "- ") {
			continue // a line within a longer script
		}
		command, _, project := strings.Cut(strings.TrimPrefix(l, "- "), " --repo ")
		if project && strings.HasPrefix(command, "statusgen ") && !regexp.MustCompile(`(?m)^[^#\n]*`+regexp.QuoteMeta(command)+` [^#\n]*--repo[ =]`).Match(has) {
			u.jobLines = append(u.jobLines, l)
		}
	}
	return nil
}

// merge3 brings the change from was to now into mine; "" when both changed the same lines.
func merge3(dir, mine, was, now string) (string, error) {
	dir = filepath.Join(dir, "merge")
	defer func() { _ = os.RemoveAll(dir) }()
	err := os.MkdirAll(dir, 0o700)
	for name, text := range map[string]string{"mine": mine, "was": was, "now": now} {
		err = errors.Join(err, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
	}
	if err != nil {
		return "", err
	}
	_, _ = sh(dir, "git", "merge-file", "--quiet", "--diff3", "mine", "was", "now") // it fails on a conflict too
	both, err := os.ReadFile(filepath.Join(dir, "mine"))
	return settled(string(both)), err
}

// jobBack takes out of GitLab's job file what the upgrade put in. The file itself asks for a runner's
// tag, so it is often changed after an upgrade; that stays. Where somebody changed the same lines the
// file stays as it is, and the person hears of the lines.
func (u *upgrade) jobBack(wt, commit, base string) error {
	u.jobsBack = ""
	file := filepath.Join(wt, jobFile)
	had, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) || isLink(file) {
		return nil
	} else if err != nil {
		return err
	}
	was, err := fileAt(wt, commit, jobFile)
	old, err2 := fileAt(wt, base, jobFile)
	if err != nil || err2 != nil || was == old { // it had none then
		return nil
	}
	out, err := merge3(u.dir, string(had), was, old)
	if err != nil {
		return err
	}
	if out != "" {
		if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
			return err
		}
		_, err := sh(wt, "git", "add", "--", jobFile)
		return err
	}
	u.jobsBack = "Take out:" + onlyIn(was, old) + "\nPut in:" + onlyIn(old, was)
	return nil
}

// onlyIn lists the lines of a that b lacks, without comments.
func onlyIn(a, b string) string {
	out := ""
	for l := range strings.Lines(a) {
		if l = strings.TrimRight(l, " \n"); l != "" && !strings.HasPrefix(strings.TrimSpace(l), "#") && !strings.Contains("\n"+b+"\n", "\n"+l+"\n") {
			out += "\n  " + l
		}
	}
	return orWord(out, " nothing")
}

var conflict = regexp.MustCompile(`(?ms)^<{7} [^\n]*\n(.*?)^\|{7} [^\n]*\n(.*?)^={7}\n(.*?)^>{7} [^\n]*(?:\n|\z)`)

// settled is the merged file without its conflicts, or "" when both changed the same line. A comment
// of Assay is not worth one: a runner's tag, say, goes right beside.
func settled(merged string) string {
	acts := func(s string) string {
		var out []string
		for l := range strings.Lines(s) {
			if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	open := false
	merged = conflict.ReplaceAllStringFunc(merged, func(s string) string {
		m := conflict.FindStringSubmatch(s)
		if acts(m[2]) == acts(m[3]) {
			return m[1]
		}
		mine, was, now := strings.SplitAfter(m[1], "\n"), strings.SplitAfter(m[2], "\n"), strings.SplitAfter(m[3], "\n")
		both := len(mine) != len(was) || len(now) != len(was)
		for i := 0; !both && i < len(was); i++ { // git takes neighbours for one place
			if mine[i] == was[i] {
				mine[i] = now[i]
			} else {
				both = now[i] != was[i]
			}
		}
		if !both {
			return strings.Join(mine, "")
		}
		open = true
		return s
	})
	if open {
		return ""
	}
	return merged
}

// tellLeft names what the person has to change in the repository himself.
func (u *upgrade) tellLeft() {
	if u.linked != "" {
		say("In %s, .claude/settings.json is a link, so I left the file. It names the plugin of v%s; put %s there.", u.slug(), u.linked, u.st.To)
	}
	if len(u.jobLines) > 0 {
		where := "I could not bring .gitlab-ci.yml of %s up to this version by myself, so I left it."
		if u.jobsElse {
			where = "The jobs of %s come from the files that its .gitlab-ci.yml includes, and I did not touch those."
		}
		say(where+" Each of these lines has to take the place of the line there that runs the same command without --repo, or briefs may stay at `todo`:\n  %s", u.slug(), strings.Join(u.jobLines, "\n  "))
	}
	const more = "https://github.com/medici-finance/assay/blob/main/docs/adopting-assay-gitlab.md#2f-1-how-the-board-learns-of-a-merge"
	if u.recordsNot {
		say("The job in GitLab that keeps the board does not record what you merge yet, so a merged brief stays at `todo` and the verify desk is not offered it. How to bring the new lines into .gitlab-ci.yml: %s", more)
	} else if u.records {
		if !u.namesWriter() {
			say("GitLab does not record what you merge yet, so a merged brief stays at `todo` and the verify desk is not offered it: the roster has to name the account of the board. How to get one: %s", more)
		}
		page := u.webBase() + "/-/settings/merge_requests"
		if set, err := u.mergeSettings(); err != nil || set.Text == "" {
			say("One setting of the project is yours: GitLab records what you merge only when the text of the merge request is in the merge commit. Until then a merged brief stays at `todo` and the verify desk is not offered it. Open %s and put this into \"Merge commit message template\":\n%s", page, deskkit.GitLabMergeText)
		} else if lacks := deskkit.GitLabMergeTextLacks(set.Text); lacks != "" {
			say("One setting of the project is yours, \"Merge commit message template\" on %s: %s.", page, lacks)
		}
	}
}

// namesWriter: the roster names the account that keeps the board, and on GitLab the address of its commits.
func (u *upgrade) namesWriter() bool {
	raw, _ := os.ReadFile(u.rosterPath())
	for _, key := range []string{deskkit.EnvTrustedBotSlugs, deskkit.EnvGitLabRoleEmails} {
		if at := lineOf(string(raw), key); at == nil || !strings.Contains(string(raw)[at[0]:at[1]], "board-writer=") {
			return false
		}
	}
	return true
}

// boardWriter is the account that kept the board until now, as far as the forge says so, and the address
// in its commits. Anybody whose request was merged can have made a commit with such a title, so it is
// known only if it is a bot: on GitHub the forge says so, on GitLab only the token that the cell has for
// this role.
func (u *upgrade) boardWriter() (who deskkit.Account, mail string) {
	sha, mail := u.lastBoard()
	if u.c.Forge == "gitlab" {
		if me, err := u.account("board-writer"); err == nil && mail != "" && strings.EqualFold(me.Email, mail) {
			who = me
		}
	} else if f, err := forgeFor(u.repo(), "worker"); err == nil && sha != "" {
		if read := deskkit.ReadCommits(f, u.repo(), []string{sha}, 1); len(read) == 1 && read[0].Err == nil {
			if who = read[0].Author; who.ID == 0 && len(read[0].Changes) == 1 {
				who = read[0].Changes[0].Author
			}
		}
	}
	return who, mail
}

// needWriter asks for the line of the roster that names the account of the board.
func (u *upgrade) needWriter(why string, who deskkit.Account, mail string) {
	const bots, mails = deskkit.EnvTrustedBotSlugs, deskkit.EnvGitLabRoleEmails
	if who.Type != "Bot" {
		who = deskkit.Account{}
	}
	name, number := strings.TrimSuffix(who.Login, "[bot]"), strconv.FormatInt(who.ID, 10)
	known := "It was " + who.Login // the forge says so of the last commit
	if u.c.Forge == "gitlab" {
		known = "Your token for it belongs to " + who.Login
	}
	known += ". If you trust that account with the board, type:"
	if safe := regexp.MustCompile(`^[\w.+@-]+$`).MatchString; who.ID == 0 || !safe(name) || !safe(mail) {
		page := "https://api.github.com/users/NAME%5Bbot%5D"
		if u.c.Forge == "gitlab" {
			page = u.webBase() + "/-/project_members (its page has \"Copy user ID\")"
		}
		if !safe(mail) {
			mail = "it"
		}
		known = "I do not know which bot account " + mail + " belongs to. Look it up at " + page + " and, if you trust it with the board, type this with its name for NAME and its number for NUMBER"
		name, number = "NAME", "NUMBER"
		if u.c.Forge == "gitlab" { // anybody can put any address into a commit
			known += ", and the address of its commits for ADDRESS"
		}
		known, mail = known+":", "ADDRESS"
	}
	add := [][2]string{{bots, fmt.Sprintf("board-writer=%s:%s:%s", orWord(u.c.Forge, "github"), name, number)}}
	if u.c.Forge == "gitlab" {
		add = append(add, [2]string{mails, "board-writer=" + mail})
	}
	file := u.rosterPath()
	raw, _ := os.ReadFile(file)
	var edits, new []string
	replaces := ""
	for _, kv := range add {
		at := lineOf(string(raw), kv[0])
		switch {
		case at == nil:
			new = append(new, "echo "+bashQuote(kv[0]+"="+kv[1])+" >> "+bashQuote(file))
		case strings.Contains(string(raw)[at[0]:at[1]], "board-writer="):
			if old := regexp.MustCompile(`board-writer=[A-Za-z0-9:.@+_-]*`).FindString(string(raw)[at[0]:at[1]]); old != kv[1] {
				replaces += "\nIn " + kv[0] + " it takes the place of the entry " + old + "."
			}
			edits = append(edits, "-e "+bashQuote("s/^\\([^#]*"+kv[0]+"=.*\\)board-writer=[A-Za-z0-9:.@+_-]*/\\1"+kv[1]+"/"))
		default:
			edits = append(edits, "-e "+bashQuote("s/^\\([^#]*"+kv[0]+"=[^A-Za-z]*\\)/\\1"+kv[1]+",/"))
		}
	}
	if len(edits) > 0 {
		new = append([]string{"sed -i.bak " + strings.Join(edits, " ") + " " + bashQuote(file)}, new...)
	}
	text := why + " " + known + "\n" + strings.Join(new, " && ") + replaces
	if u.c.Forge == "gitlab" && u.roster == "" && u.models == "" { // else the last lines say it, when the upgrade has written there too
		text += "\nThe jobs on GitLab have their own copy of that file. " + u.copyHint()
	}
	u.need("%s", text)
}

// lineOf finds the line that sets key; the last one counts.
func lineOf(text, key string) []int {
	all := regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?`+key+`=.*$`).FindAllStringIndex(text, -1)
	if len(all) == 0 {
		return nil
	}
	return all[len(all)-1]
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
	_, err := namedGit(wt, "commit", "--quiet", "-m", message)
	return err
}

// namedGit makes a commit as the person. Where git has no name for him, as in many pods, the commit
// gets a name of its own and not that of the machine.
func namedGit(dir string, args ...string) (string, error) {
	out, err := sh(dir, "git", append([]string{"-c", "user.useConfigOnly=true"}, args...)...)
	if err != nil {
		out, err = sh(dir, "git", append([]string{"-c", "user.name=cellctl upgrade", "-c", "user.email=cellctl@localhost"}, args...)...)
	}
	return out, err
}

// inOwnWindow: this terminal is one of the cell's own windows.
func (u *upgrade) inOwnWindow() bool {
	tty := exec.Command("tty")
	tty.Stdin = os.Stdin
	mine, err := tty.Output()
	panes, _ := exec.Command("tmux", "list-panes", "-s", "-F", "#{pane_tty}", "-t", tmuxTarget(u.c.Session)).Output()
	return err == nil && slices.Contains(strings.Fields(string(panes)), strings.TrimSpace(string(mine)))
}
