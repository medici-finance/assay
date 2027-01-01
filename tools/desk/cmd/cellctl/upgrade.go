package main

// upgrade.go — `cellctl upgrade`: one command that takes a cell to the newest release, or finishes
// an upgrade that was broken off. Where it stands it reads from facts: the release that is
// installed, what main pins, whether main's briefs are records, what the forge says of the request.
// The few things no fact holds (that the person agreed, where the copy is) are in one small file.
// The person merges, and types the root password; everything else is done here.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// upgradeState is what an upgrade that was broken off cannot find out again.
type upgradeState struct {
	From   string   `json:"from"`
	To     string   `json:"to"`
	Main   string   `json:"main"`   // what main was before
	Old    string   `json:"old"`    // the folder of the old programs
	Config string   `json:"config"` // the Claude configuration the desks ran with
	Moved  []string `json:"moved"`  // folders with the old programs that now stand aside
	Number int      `json:"number"` // the request
	URL    string   `json:"url"`
	Back   bool     `json:"back"`   // on the way back
	Early  bool     `json:"early"`  // nothing was merged or exchanged when that began
	Opened bool     `json:"opened"` // this upgrade opened the request; else it found one that was open
	// Changes are what the merged requests changed: main before, and the commit.
	Changes [][2]string `json:"changes"`
	Pushed  []pushed    `json:"pushed"` // what this program put on the branches of its requests
	Lines   []wrote     `json:"lines"`
	Cockpit string      `json:"cockpit"` // where the desks had their windows
	Stopped []string    `json:"stopped"` // desks that were closed while others still worked
	Known   []string    `json:"known"`   // desks that worked when they were paused
	Ends    []string    `json:"ends"`    // the programs of ended desks that the yes was for
}

// pushed is a head of a branch, and the commit with this content that was made on Main.
type pushed struct{ Head, Main, Commit string }

// wrote is a line that the upgrade put into a settings file, and the one that was there.
type wrote struct{ File, Key, Was, Now string }

type upgrade struct {
	c        *Cell
	to       string // the release that the first-time line fetched; "" asks for the newest
	dir      string // of the upgrade, in the cell
	beside   string // the programs that belong to this one
	programs string // those of the release To
	platform string
	st       upgradeState
	agreed   bool // the file was there: the person said yes before

	installed, main string   // the release in use, the commit of main
	pinned          string   // the release that main pins, "" for none or a mix
	pins            []byte   // main's pin file
	convert         bool     // main keeps briefs in tables
	approves        int      // of these, those whose changed checks a merge commit on GitHub approves
	behind          bool     // the person's own checkout has work in it, so it stays as it is
	closed          bool     // its desks do not run now
	absent          []string // desks that did not run when the pause was lifted
	stale           []string // folders with old programs that this person may not change
	missing         string   // what the new version's check says the cell lacks
	jobs            bool     // the request brings GitLab's job file up to this release
	linked          string   // the plugin's release in project settings that are a link, when it is not the new one
	jobLines        []string // the lines that it needs and that only the person can put in
	jobsElse        bool     // the project's jobs come from other files, which are not read here
	records         bool     // GitLab's job for the board records what was merged
	oldGitLab       string   // GitLab's version, where it is too old to give the text of a request's diff
	recordsNot      bool     // this version's does, and the one in the project does not
	jobsBack        string   // the lines that the way back could not change in it
	blocked         string   // where GitLab is told not to merge while a check is red
	settings        [][2]string
	roster          string // the new text of the roster file, "" when it stays
	models          string // to be named as strong, "" when somebody did
	person          []string
	ended           []string           // desks that ended by themselves and left something behind
	toldEnded       []string           // of these, those the person heard of
	left            []leftover         // programs whose desk is gone
	toldLate        []string           // of these, those that the upgrade waits for
	cockpit         *cockpitResolution // where the desks have their windows
	known           bool               // the desks have their windows there now, or the cell's settings say so
	unseen          error              // why the programs of this machine cannot be listed just now
	looks           map[string]*looked // what the looks at each desk said
	claimsRead      bool               // the claims could be read once
	toldBlind       bool
	toldGrace       bool
	toldBusy        []string        // the desks that the person heard work
	toldPrograms    map[string]bool // and the programs in them
	seenPrograms    map[string]bool // those that ran there at the last look
	asked           bool            // the person said yes, now or before a break
	back            bool            // it was typed with --back
	child           *exec.Cmd       // the program that has a session of its own now
	handed          bool            // the cellctl of the new release does the rest
}

const upgradeLong = `Upgrade a cell to the newest Assay release: the desk tools, the pins, the briefs' storage, the
plugin and the settings. Type it again after anything went wrong or was broken off: it sees by itself
where it is and goes on.

It first looks at everything and changes nothing. What only you can do it lists, all at once. Then it
says what will change and asks once. It opens one request on the forge and waits until you have merged
it; until then the old version is whole. Then it asks for the root password, through sudo, to put the
new tools into /opt/desk-tools/bin, and starts the desks again.

It never merges, never changes a role's token and never kills a desk that is working. The new tools
are checked by hash and by the release's signature before root places them.

  --plan   only say what would be done; works without a terminal
  --back   go back to the version before the last upgrade`

func upgradeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:         "upgrade [cell]",
		Short:       "upgrade a cell to the newest release, with one command",
		Long:        upgradeLong,
		Annotations: map[string]string{leadingArgsKey: "0", noEcho: "1"},
		Args:        cobra.MaximumNArgs(1),
	}
	set := declare(cmd,
		bBool("plan", "only say what would be done; changes nothing and works off a terminal"),
		bBool("json", "with --plan: print the report as cell-op-v1 JSON"),
		bBool("back", "go back to the version before the last upgrade"),
		bStr("to", "the release that the first-time line fetched"),
	)
	_ = cmd.Flags().MarkHidden("to")
	markStateChanging(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		v := resolve(set, nil)
		u, err := newUpgrade(args, v.String("to"), v.Bool("back"))
		if err == nil {
			stop := make(chan os.Signal, 1)
			signal.Notify(stop, os.Interrupt)
			go func() {
				for range stop {
					if u.handed {
						continue
					}
					if c := u.child; c != nil && c.Process != nil {
						endSession(c)
					}
					if u.agreed {
						say("\nStopped. Type `cellctl upgrade` to go on from here.%s", u.closedNow())
					}
					u.remind()
					os.Exit(130)
				}
			}()
			if cmd.Flags().Changed("plan") { // --plan=false too: the gate for a terminal lets every --plan pass
				u.report(cmd)
				return nil
			}
			err = u.whole(v.Bool("back"))
		}
		if err != nil {
			exitBecause(5, plain(again(err.Error())))
		}
		return nil
	}
	return cmd
}

func (u *upgrade) whole(back bool) error {
	do := u.run
	if u.back = back; back {
		do = u.goBack
	}
	u.closed = u.agreed && !u.running() // a run before this one closed them
	err := do()
	if !exists(u.statePath()) { // it looked and has nothing to go on with
		err = errors.Join(err, u.sweep())
	}
	u.remind()
	if err != nil {
		return plain(err.Error() + u.closedNow())
	}
	return nil
}

// closedNow is what a person has to know whenever the program ends before its work does. On the way
// back it does not offer the way back.
func (u *upgrade) closedNow() string {
	is, back := "closed", "starts them again with the old version"
	if !u.closed {
		if is, back = "paused and take nothing new", "lifts that"; !u.paused() {
			return ""
		}
	}
	if is = "\nUntil then the desks of this cell are " + is + "."; u.back || u.st.Back {
		return is
	}
	return is + " The same command with --back at its end " + back + "."
}

// paused: a pause that this command set still holds.
func (u *upgrade) paused() bool {
	rec, err := (&interimLifecycle{c: u.c}).readPauseRecord()
	return err == nil && slices.ContainsFunc(rec.Flags, func(f createdFlag) bool { return f.By == upgradeOwner && exists(f.Path) })
}

// atOldDesks says how to look at the desks when an old version of a k8s cell runs again, "" for every
// other cell. Up to v1.0.112 `cellctl up` does not see that they run.
func (u *upgrade) atOldDesks() string {
	if u.c.Kind != "k8s" || newer(u.st.From, "v1.0.112") {
		return ""
	}
	where := "the terminals " + surfaceName(u.c.Name, "<role>") + " in Orca"
	switch u.st.Cockpit {
	case "tmux":
		where = "tmux attach -t " + paneShellFor(runtime.GOOS, "tmux").quote(tmuxTarget(u.c.Session))
	case "herdr":
		where = "the tabs of the workspace " + u.c.Name + " in Herdr"
	}
	return fmt.Sprintf("To look at them: %s\nDon't type `cellctl up` on %s, it opens the desks a second time.", where, orWord(u.st.From, "the old version"))
}

func newUpgrade(args []string, to string, back bool) (*upgrade, error) {
	e := newEnvFromProcess()
	if euid() == 0 && os.Getenv("SUDO_USER") != "" {
		return nil, plain("Type it without sudo, as yourself: it asks for the root password when it needs it.")
	}
	name, err := theCell(e, args, back)
	if err != nil {
		return nil, err
	}
	if err := upgradeLoadable(name); err != nil {
		return nil, err
	}
	if len(args) > 0 {
		named = " " + bashQuote(name)
	}
	c := loadCell(name)
	if !c.houseMechanics() && (c.Kind != "k8s" || c.Env.Get("CELL_KUBERNETES_CONFIG") != "") {
		return nil, plainf("The desks of the cell %s bring their tools with them (it is of the kind %s), so there is nothing on this machine to upgrade. Start it from the newest image: docs/docker.md names it.", c.Name, c.Kind)
	}
	// What talks to the forge here reads these from the process, as in a role window.
	if c.Forge == "gitlab" {
		_ = os.Setenv("GITLAB_API_BASE", c.ForgeAPIBase)
	}
	_ = os.Setenv("ASSAY_CONFIG_HOME", configOf(c))
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return nil, err
	}
	u := &upgrade{c: c, to: to, dir: upgradeDir(c), beside: filepath.Dir(self), platform: runtime.GOOS + "-" + runtime.GOARCH}
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(u.statePath())
	if err == nil {
		err, u.agreed = json.Unmarshal(raw, &u.st), true
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return u, err
}

// configOf is where the desks of the cell read their settings: its own folder, which in most cells
// is a link to the person's.
func configOf(c *Cell) string {
	if at, err := filepath.EvalSymlinks(c.Config); err == nil && exists(filepath.Join(at, "roster.env")) {
		return at
	}
	return realConfigHome(c.Env)
}

// cellRoots are the folders in which the cells of this machine are looked for. The first is the one that
// is set, or else the usual one.
func cellRoots(e *Env) []string {
	roots := []string{cellsRoot(e), usualCellsRoot(e)}
	here, _ := os.Getwd()
	for _, p := range []string{here, filepath.Join(hostHome(e), "cells"), filepath.Join(hostHome(e), "*/cells"), filepath.Join(hostHome(e), "*/*/cells")} {
		more, _ := filepath.Glob(p)
		roots = append(roots, more...)
	}
	return roots
}

// theCell is the one cell of this machine, or the named one. The folder of the cells is looked up
// where a person usually has it, so that nobody has to type CELLS_ROOT.
func theCell(e *Env, args []string, back bool) (string, error) {
	roots := cellRoots(e)
	if e.Get("CELLS_ROOT") != "" {
		roots = roots[:1]
	}
	var found [][2]string
	left := ""
	for _, root := range roots {
		envs, _ := filepath.Glob(filepath.Join(root, "*", "cell.env"))
		for _, p := range envs {
			name := filepath.Base(filepath.Dir(p))
			if root != roots[0] && !ours(root, cellDefaultsFor(p), filepath.Dir(p), p) { // nobody named that root
				left = "\nThere is one in " + root + ". I left it alone, because it belongs to another user."
				continue
			}
			if at := [2]string{root, name}; (len(args) == 0 || args[0] == name) && !slices.Contains(found, at) {
				found = append(found, at)
			}
		}
	}
	switch len(found) {
	case 1:
		if e.Get("CELLS_ROOT") == "" && found[0][0] != cellsRoot(e) {
			selectCellsRoot(found[0][0])
		}
		return found[0][1], nil
	case 0:
		return "", plainf("I found no cell in %s. Go into the folder that holds the folder of your cell, and type there: cellctl upgrade%s", roots[0], left)
	}
	msg := "There is more than one cell here. Type one of these:"
	for _, f := range found {
		msg += "\n  cellctl upgrade " + f[1]
		if back {
			msg += " --back"
		}
		if n := slices.IndexFunc(found, func(o [2]string) bool { return o[1] == f[1] && o != f }); n >= 0 {
			msg += "   (in " + f[0] + ": go into that folder first, there are two of this name)"
		}
	}
	return "", plain(msg)
}

// upgradeLoadable fills in what an old cell may lack and this program needs to read it at all.
// It is written down only after the person agreed.
func upgradeLoadable(name string) error {
	e := newEnvFromProcess()
	if err := parseCellEnv(e, filepath.Join(cellDir(e, name), "cell.env")); err != nil {
		return err
	}
	repo := e.Get("CELL_REPO")
	url, err := originURL(repo)
	if err != nil {
		return fmt.Errorf("the origin of %s cannot be read: %w", repo, err)
	}
	host, slug := remoteParts(url)
	if slug == "" {
		return fmt.Errorf("CELL_REPO in the cell's settings must be a checkout whose origin has the whole address of the project; it is %q", repo)
	}
	if e.Get("CELL_ROOTS") == "" {
		_ = os.Setenv("CELL_ROOTS", slug+"="+repo)
	}
	if e.Get("CELL_FORGE") == "gitlab" && e.Get("GITLAB_API_BASE")+e.Get("FORGE_API_BASE") == "" {
		_ = os.Setenv("GITLAB_API_BASE", "https://"+host+"/api/v4")
	}
	return nil
}

var remoteForm = regexp.MustCompile(`^(?:https?://(?:[^@/]*@)?|ssh://(?:[^@/]*@)?|[^@/]+@)([^:/]+)(?::\d+)?[:/](.+?)(?:\.git)?/?$`)

func remoteParts(url string) (host, slug string) {
	if m := remoteForm.FindStringSubmatch(url); m != nil {
		return m[1], m[2]
	}
	return "", ""
}

func upgradeDir(c *Cell) string { return filepath.Join(c.Dir, "upgrade") }

func (u *upgrade) statePath() string { return filepath.Join(u.dir, "state.json") }

// saving is called right before and right after each change of the state file; tests break off there.
var saving = func() {}

func (u *upgrade) save() error {
	raw, err := json.MarshalIndent(u.st, "", "  ")
	if err != nil {
		return err
	}
	saving()
	defer saving()
	return writePrivateFile(u.statePath(), append(raw, '\n'))
}

// plain is a sentence for the person, which ends the run.
type plain string

func (p plain) Error() string { return strings.TrimLeft(string(p), "\n") }

func plainf(format string, a ...any) error { return plain(fmt.Sprintf(format, a...)) }

func say(format string, a ...any) { fmt.Println(again(fmt.Sprintf(format, a...))) }

const pasted = `f=$(mktemp) && curl -fsSLo "$f" https://raw.githubusercontent.com/medici-finance/assay/main/scripts/upgrade.sh && sh "$f"`

var (
	named = "" // the cell, where the person had to name it
	wayIn = regexp.MustCompile("cellctl upgrade(`| --)")
)

var userinfo = regexp.MustCompile(`(://)[^/\s]*@`)

// clean is text for the screen: without a name or token in an address, and with no character that
// moves the cursor, whoever wrote it.
func clean(s string) string {
	lines := strings.Split(strings.ReplaceAll(userinfo.ReplaceAllString(s, "$1"), "\t", " "), "\n")
	for i, l := range lines {
		lines[i] = deskkit.GraphicText(l)
	}
	return strings.Join(lines, "\n")
}

// again names the way back in. As long as the cellctl on the person's PATH is from before this
// command, that is the line the person pasted.
func again(s string) string {
	s = wayIn.ReplaceAllString(clean(s), "cellctl upgrade"+strings.ReplaceAll(named, "$", "$$")+"$1")
	if !strings.Contains(s, "cellctl upgrade") || exec.Command("cellctl", "upgrade", "--help").Run() == nil {
		return s
	}
	return strings.ReplaceAll(s, "cellctl upgrade", pasted)
}

// ending is the last n lines of what a program said, without the settings that ours begin with.
func ending(s string, n int) string {
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l = strings.TrimRight(l, "\r "); l != "" && !strings.HasPrefix(l, "assay-config:") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// killed: the program was ended with SIGKILL, as a system without memory does it. When a shell started
// that program, the shell ends with 137.
func killed(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	ws, ok := ee.Sys().(syscall.WaitStatus)
	return ok && ws.Signaled() && ws.Signal() == syscall.SIGKILL || ee.ExitCode() == 137
}

const tooLittle = "the program was killed; the machine may have too little memory"

// whyNot says where the reason of a failure is.
func whyNot(err error) string {
	if killed(err) {
		return tooLittle
	}
	return "the lines above say why"
}

// sh runs a program and returns what it printed; the error carries the end of it.
func sh(dir, name string, args ...string) (string, error) { return shEnv(dir, nil, name, args...) }

func shEnv(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if killed(err) {
		err = fmt.Errorf("%w: %s", err, tooLittle)
	}
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w\n%s", filepath.Base(name), strings.Join(args, " "), err, ending(string(out), 12))
	}
	return string(out), nil
}

// run is the whole upgrade, from wherever the last one stopped.
func (u *upgrade) run() error {
	if u.st.Back {
		return u.goBack()
	}
	u.asked = u.agreed
	say("Looking at the cell %s. Nothing is changed yet.", u.c.Name)
	if err := u.look(); err != nil {
		return err
	}
	want, err := u.build()
	if err = errors.Join(err, u.onlyYou()); err != nil {
		return err
	}
	if want == "" && u.installed == u.st.To && len(u.settings) == 0 && u.roster == "" && !u.agreed {
		say("Assay %s is already here, in the tools and in the pins. There is nothing to upgrade.", u.st.To)
		if len(u.ended) > 0 {
			say("%s ended without `cellctl down`. This clears what is left of that, with a line that it prints: cellctl up %s --plan", listed(u.ended), u.c.Name)
		} else if !u.running() {
			say("The desks of this cell are closed. To start them: cellctl up %s", u.c.Name)
		}
		if u.jobsElse { // that was said when the version changed
			u.jobLines, u.recordsNot = nil, false
		}
		u.tellLeft()
		return nil
	}
	if u.agreed {
		say("Going on with the upgrade to %s.", u.st.To)
	} else if err := u.ask(want != ""); err != nil {
		return err
	}
	if err := u.save(); err != nil {
		return err
	}
	u.agreed = true
	for want != "" {
		if u.convert {
			if err := u.rest(); err != nil {
				return err
			}
		}
		merged, err := u.request(want, "Upgrade Assay to "+u.st.To, u.requestText())
		if err != nil {
			return err
		}
		if !merged {
			say("The request was closed and not merged. The old version stays.")
			if err := u.asBefore(); err != nil {
				return err
			}
			if at := u.atOldDesks(); at != "" || len(u.absent) > 0 {
				say("The cell stays at Assay %s, and %s %s", orWord(u.st.From, "the version it has"), u.desksRun(), at)
			}
			return nil
		}
		if err = u.readMain(); err == nil {
			want, err = u.build() // nothing, unless somebody merged other work meanwhile
		}
		if err != nil {
			return err
		}
	}
	for _, step := range []func() error{u.follow, u.rest, u.tools, u.set, u.plugin, u.start} {
		if err := step(); err != nil {
			return err
		}
	}
	return u.tidy()
}

// follow brings the person's own checkout to the new main where no work of his stands in the way.
func (u *upgrade) follow() error {
	if on, _ := repoAt(u.c.Repo, (*gitcore.Repo).SymbolicRefShortHEAD); on == "main" {
		_, err := sh(u.c.Repo, "git", "merge", "--ff-only", "--quiet", u.main)
		u.behind = err != nil
	}
	return nil
}

// onlyYou ends the run where something is in the way that this program cannot mend.
func (u *upgrade) onlyYou() error {
	if len(u.person) == 0 {
		return nil
	}
	msg := u.list() + "\n\nDo that, then type `cellctl upgrade` again."
	if u.back {
		msg = u.list() + "\n\nDo that, then type `cellctl upgrade --back` again."
	}
	if !u.agreed {
		msg += " Nothing was changed."
	}
	return plain(msg)
}

func (u *upgrade) list() string {
	msg := "Before the upgrade can go on, only you can do this:"
	for i, p := range u.person {
		msg += fmt.Sprintf("\n%d. %s", i+1, strings.ReplaceAll(p, "\n", "\n   "))
	}
	return msg
}

// plan says in a few lines what will happen.
func (u *upgrade) plan(request bool) []string {
	var out []string
	if u.installed != u.st.To {
		out = append(out, "the desk tools in "+toolsDir)
		if dir := foreign(); dir != "" && u.st.Old == toolsDir {
			out[0] += ". " + dir + " isn't root's own, so it becomes " + dir + ".old, and this upgrade can't be undone with --back"
		}
		if old := u.oldFolders(); len(old) > 0 {
			out[0] += "; those in " + strings.Join(old, " and ") + " become links to them"
		}
		out = append(out, "the Assay plugin")
	}
	if request && u.convert {
		out = append(out, "the pins of "+u.slug()+", and how it stores its briefs: each check and result becomes a record. Old versions cannot read that")
	} else if request {
		out = append(out, "the pins of "+u.slug())
	}
	if request && u.jobs {
		out = append(out, "in its .gitlab-ci.yml, the lines that Assay wrote; your own lines stay")
	}
	for _, kv := range u.settings {
		out = append(out, "the cell's setting "+kv[0]+": "+kv[1])
	}
	if u.roster != "" {
		out = append(out, "the word private, internal or public after each repository in ASSAY_ALLOWED_REPOS")
	}
	if u.models != "" {
		out = append(out, "ASSAY_STRONG_MODELS="+u.models+", so that these models, which your desks use now, may do briefs with a risk")
	}
	return out
}

func (u *upgrade) ask(request bool) error {
	say("\nAssay %s -> %s. This changes:", orWord(u.st.From, "(unknown)"), u.st.To)
	for _, l := range u.plan(request) {
		say("  - %s", l)
	}
	u.tellFolders()
	if u.oldGitLab != "" {
		say("GitLab %s is older than 17.9: review desks can't judge merge requests that touch a brief there, as before.", u.oldGitLab)
	}
	switch {
	case request && u.convert:
		say("I let running work finish, close the desks and open one request. You merge it, then I put the new tools in place and start the desks again.")
	case request:
		say("I open one request. When you have merged it, I let running work finish, put the new tools in place and start the desks again.")
	default:
		say("I let running work finish, close the desks, put the new tools in place and start the desks again.")
	}
	if !u.yes() {
		return plain("Nothing was changed.")
	}
	return nil
}

func orWord(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// report is what a program gets, and an agent: what would be done, and nothing done.
func (u *upgrade) report(cmd *cobra.Command) {
	now := time.Now()
	r := cellop.NewResult("upgrade", u.c.Name, now)
	err := u.lookOnly()
	switch {
	case err != nil:
		r.Finish(cellop.CouldNotCheck, cellop.ReasonUnmeasured, clean(err.Error()), time.Now())
	case len(u.person) > 0:
		r.Finish(cellop.Refused, cellop.ReasonUnmeasured, clean(u.list()), time.Now())
	default:
		what := fmt.Sprintf("%s -> %s; a person types `cellctl upgrade` in a terminal", orWord(u.st.From, "(unknown)"), u.st.To)
		if len(u.plan(u.st.To != u.pinned || u.convert)) == 0 {
			what = u.st.To + " is here; there is nothing to upgrade"
		}
		r.Finish(cellop.OK, "", what, time.Now())
		for i, l := range u.plan(u.st.To != u.pinned || u.convert) {
			r.Actions = append(r.Actions, actionResult(u.c.Name, fmt.Sprintf("change-%d", i+1), cellop.ActionNotRun, clean(l)))
		}
		for _, role := range u.ended {
			r.Actions = append(r.Actions, actionResult(u.c.Name, "clear-"+role, cellop.ActionNotRun, "what "+role+" left behind when it ended by itself"))
		}
		for _, l := range u.left {
			r.Actions = append(r.Actions, actionResult(u.c.Name, fmt.Sprintf("end-%d", l.PID), cellop.ActionNotRun, clean("end "+l.what)))
		}
	}
	emitResult(cmd, r)
	if !jsonOutput(cmd) {
		for _, a := range r.Actions {
			say("  - %s", *a.Detail)
		}
	}
	exitWith(r.ExitCode())
}
