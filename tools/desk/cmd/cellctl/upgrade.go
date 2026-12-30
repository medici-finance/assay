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
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// upgradeState is what an upgrade that was broken off cannot find out again.
type upgradeState struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Main   string `json:"main"`   // what main was before
	Old    string `json:"old"`    // the folder of the old programs
	Config string `json:"config"` // the Claude configuration the desks ran with
	Copy   string `json:"copy"`   // the saved settings
	Number int    `json:"number"` // the request
	URL    string `json:"url"`
	Back   bool   `json:"back"` // on the way back
	// Changes are what the requests changed: main before, and the commit.
	Changes [][2]string `json:"changes"`
	Keys    []string    `json:"keys"` // the roster's lines that are new
}

type upgrade struct {
	c        *Cell
	to       string // the release that the first-time line fetched; "" asks for the newest
	dir      string // of the upgrade, in the cell
	beside   string // the programs that belong to this one
	programs string // those of the release To
	platform string
	st       upgradeState
	agreed   bool // the file was there: the person said yes before

	installed, main string // the release in use, the commit of main
	pinned          string // the release that main pins, "" for none or a mix
	pins            []byte // main's pin file
	convert         bool   // main keeps briefs in tables
	approves        int    // of these, those whose changed checks a merge commit on GitHub approves
	missing         string // what the new version's check says the cell lacks
	blocked         string // where GitLab is told not to merge while a check is red
	settings        [][2]string
	roster          string // the new text of the roster file, "" when it stays
	models          string // to be named as strong, "" when somebody did
	person          []string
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
		u, err := newUpgrade(args, v.String("to"))
		if err == nil {
			stop := make(chan os.Signal, 1)
			signal.Notify(stop, os.Interrupt)
			go func() {
				<-stop
				if u.agreed {
					say("\nStopped. Type `cellctl upgrade` to go on from here.")
				}
				os.Exit(130)
			}()
			switch {
			case v.Bool("plan"):
				u.report(cmd)
				return nil
			case v.Bool("back"):
				err = u.goBack()
			default:
				err = u.run()
			}
		}
		if err != nil {
			exitBecause(5, plain(again(err.Error())))
		}
		return nil
	}
	return cmd
}

func newUpgrade(args []string, to string) (*upgrade, error) {
	e := newEnvFromProcess()
	if os.Geteuid() == 0 && os.Getenv("SUDO_USER") != "" {
		return nil, plain("Type it without sudo, as yourself: it asks for the root password when it needs it.")
	}
	name, err := theCell(e, args)
	if err != nil {
		return nil, err
	}
	if err := upgradeLoadable(name); err != nil {
		return nil, err
	}
	c := loadCell(name)
	if !c.houseMechanics() {
		return nil, plainf("The cell %s is of the kind %s. `cellctl upgrade` can only do cells of the kind house; the tools of the others come with their image.", c.Name, c.Kind)
	}
	// What talks to the forge here reads these from the process, as in a role window.
	if c.Forge == "gitlab" {
		_ = os.Setenv("GITLAB_API_BASE", c.ForgeAPIBase)
	}
	if home := c.Env.Get("ASSAY_CONFIG_HOME"); home != "" {
		_ = os.Setenv("ASSAY_CONFIG_HOME", home)
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return nil, err
	}
	u := &upgrade{c: c, to: to, dir: filepath.Join(c.Dir, "upgrade"), beside: filepath.Dir(self), platform: runtime.GOOS + "-" + runtime.GOARCH}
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

// theCell is the one cell of this machine, or the named one. The folder of the cells is looked up
// where a person usually has it, so that nobody has to type CELLS_ROOT.
func theCell(e *Env, args []string) (string, error) {
	roots := []string{cellsRoot(e)}
	if e.Get("CELLS_ROOT") == "" {
		for _, p := range []string{"cells", "*/cells", "*/*/cells"} {
			more, _ := filepath.Glob(filepath.Join(hostHome(e), p))
			roots = append(roots, more...)
		}
	}
	var found [][2]string
	for _, root := range roots {
		envs, _ := filepath.Glob(filepath.Join(root, "*", "cell.env"))
		for _, p := range envs {
			name := filepath.Base(filepath.Dir(p))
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
		return "", plainf("I found no cell in %s. If yours is in another folder: CELLS_ROOT=/path/to/cells cellctl upgrade", roots[0])
	}
	msg := "There is more than one cell here. Type one of these:"
	for _, f := range found {
		at := ""
		if f[0] != cellsRoot(e) {
			at = "CELLS_ROOT=" + bashQuote(f[0]) + " "
		}
		msg += "\n  " + at + "cellctl upgrade " + f[1]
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
	url, err := gitOut(repo, "remote", "get-url", "origin")
	if err != nil {
		return fmt.Errorf("CELL_REPO in the cell's settings must be a checkout with an origin; it is %q", repo)
	}
	host, slug := remoteParts(url)
	if e.Get("CELL_ROOTS") == "" && slug != "" {
		_ = os.Setenv("CELL_ROOTS", slug+"="+repo)
	}
	if e.Get("CELL_FORGE") == "gitlab" && e.Get("GITLAB_API_BASE")+e.Get("FORGE_API_BASE") == "" && host != "" {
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

func (u *upgrade) statePath() string { return filepath.Join(u.dir, "state.json") }

func (u *upgrade) save() error {
	raw, err := json.MarshalIndent(u.st, "", "  ")
	if err != nil {
		return err
	}
	return writePrivateFile(u.statePath(), append(raw, '\n'))
}

// plain is a sentence for the person, which ends the run.
type plain string

func (p plain) Error() string { return string(p) }

func plainf(format string, a ...any) error { return plain(fmt.Sprintf(format, a...)) }

func say(format string, a ...any) { fmt.Println(again(fmt.Sprintf(format, a...))) }

// again names the way back in. As long as the installed cellctl is from before this command, that is
// the line the person pasted.
func again(s string) string {
	const typed = "type `cellctl upgrade`"
	if !strings.Contains(strings.ToLower(s), typed) || exec.Command("cellctl", "upgrade", "--help").Run() == nil {
		return s
	}
	return strings.NewReplacer(typed, "paste the same line", "T"+typed[1:], "Paste the same line").Replace(s)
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

// sh runs a program and returns what it printed; the error carries the end of it.
func sh(dir, name string, args ...string) (string, error) { return shEnv(dir, nil, name, args...) }

func shEnv(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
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
	say("Looking at the cell %s. Nothing is changed yet.", u.c.Name)
	if err := u.look(); err != nil {
		return err
	}
	if u.programs == "" { // another program took over
		return nil
	}
	want, err := u.build()
	if err != nil {
		return err
	}
	if len(u.person) > 0 {
		return plain(u.list() + "\n\nNothing was changed. Do these, then type `cellctl upgrade` again.")
	}
	if want == "" && u.installed == u.st.To && len(u.settings) == 0 && u.roster == "" && !u.agreed {
		say("Assay %s is already here, in the tools and in the pins. There is nothing to upgrade.", u.st.To)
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
		if err := u.keep(); err != nil {
			return err
		}
		merged, err := u.request(want, "Upgrade Assay to "+u.st.To, u.requestText())
		if err != nil {
			return err
		}
		if !merged {
			say("The request was closed and not merged. The old version stays.")
			return errors.Join(os.Remove(u.statePath()), u.sweep(), u.startOld())
		}
		if err = u.readMain(); err == nil {
			want, err = u.build() // nothing, unless somebody merged other work meanwhile
		}
		if err != nil {
			return err
		}
	}
	// The person's own checkout follows main where nothing of his stands in the way.
	if on, _ := gitOut(u.c.Repo, "symbolic-ref", "--short", "HEAD"); on == "main" {
		_, _ = sh(u.c.Repo, "git", "merge", "--ff-only", "--quiet", u.main)
	}
	for _, step := range []func() error{u.rest, u.keep, u.tools, u.set, u.plugin, u.start} {
		if err := step(); err != nil {
			return err
		}
	}
	return u.tidy()
}

func (u *upgrade) list() string {
	msg := "Before the upgrade can start, only you can do this:"
	for i, p := range u.person {
		msg += fmt.Sprintf("\n%d. %s", i+1, strings.ReplaceAll(p, "\n", "\n   "))
	}
	return msg
}

// plan says in a few lines what will happen.
func (u *upgrade) plan(request bool) []string {
	out := []string{"the desk tools in " + deskkit.DefaultDeskToolsBin}
	if request && u.convert {
		out = append(out, "the pins of "+u.slug()+", and how it stores its briefs: each check and result becomes a record. Old versions cannot read that")
	} else if request {
		out = append(out, "the pins of "+u.slug())
	}
	out = append(out, "the Assay plugin")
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
		r.Finish(cellop.CouldNotCheck, cellop.ReasonUnmeasured, err.Error(), time.Now())
	case len(u.person) > 0:
		r.Finish(cellop.Refused, cellop.ReasonUnmeasured, u.list(), time.Now())
	default:
		r.Finish(cellop.OK, "", fmt.Sprintf("%s -> %s; type `cellctl upgrade` in a terminal", orWord(u.st.From, "(unknown)"), u.st.To), time.Now())
		for i, l := range u.plan(u.st.To != u.pinned || u.convert) {
			r.Actions = append(r.Actions, actionResult(u.c.Name, fmt.Sprintf("change-%d", i+1), cellop.ActionNotRun, l))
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
