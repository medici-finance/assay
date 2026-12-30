package main

// upgrade_do.go — the steps of `cellctl upgrade` that change something, and the way back. Each one
// looks first whether it is done already, so that a second run may start at any of them.

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const upgradeOwner = "upgrade" // of the pauses that this command sets, and lifts again

var (
	upgradePoll  = 20 * time.Second // between two looks at the request
	upgradeGrace = 2 * time.Minute  // for a desk that cannot say whether it works

	// The tests put their own in place of these.
	toolsDir  = deskkit.DefaultDeskToolsBin
	rootOwned = deskkit.HotfixRootOwned()
	forgeFor  = deskkit.ForgeFor
	pushTo    = deskkit.ForgeGitEndpointForCheckout
)

// child runs one of the cell's own commands and returns what it said.
func (u *upgrade) child(dir string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(dir, "cellctl"), args...) // without a terminal, so `up` does not attach
	for _, kv := range os.Environ() {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "DESK_TOOLS_BIN", "PATH", "CELLS_ROOT", "CLAUDE_CONFIG_DIR":
		default:
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "CELLS_ROOT="+u.c.Root, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if u.st.Config != "" {
		cmd.Env = append(cmd.Env, "CLAUDE_CONFIG_DIR="+u.st.Config)
	}
	if dir == u.st.Old { // the person's profile may be what named this folder to the desks
		cmd.Env = append(cmd.Env, "DESK_TOOLS_BIN="+dir)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (u *upgrade) running() bool {
	if exec.Command("tmux", "has-session", "-t", tmuxTarget(u.c.Session)).Run() == nil {
		return true
	}
	return slices.ContainsFunc(u.c.upRoles(false), func(role string) bool {
		r, err := u.c.liveCadence(role)
		return err != nil || r.Held
	})
}

// rest lets running work finish and closes the desks.
func (u *upgrade) rest() error {
	if !u.running() {
		u.closed = true
		return nil
	}
	say("Letting running work finish; the desks take nothing new.")
	u.c.Env.Put("DESK_TOOLS_BIN", u.programs) // the new tools read the claims
	busy := ""
	for wait := drainDefaultHandoffWait + 30*time.Second; ; wait = drainDefaultTimeout {
		rep := u.c.lifecycleVerbs().drain(drainOpts{Roles: u.c.upRoles(false), Timeout: wait, HandoffWait: drainDefaultHandoffWait, Owner: upgradeOwner})
		r := rep.Result
		if r.Outcome == cellop.OK {
			break
		}
		why := ""
		if r.Detail != nil {
			why = *r.Detail
		}
		if r.Reason != nil && *r.Reason == cellop.ReasonRoleBusy {
			now := ""
			for _, a := range r.Actions {
				if role, ok := strings.CutPrefix(a.ID, "wait:"); ok {
					now += " " + role
				}
			}
			if now != busy {
				say("Still at work:%s. I wait as long as that takes. To stay with the old version instead: Ctrl-C, and then the same command with --back at its end.", now)
			}
			busy = now
			continue
		}
		if r.Outcome != cellop.CouldNotCheck {
			return plainf("The desks could not be closed: %s\nNothing else was changed. Type `cellctl upgrade` again.", why)
		}
		say("Whether every desk is idle cannot be read here (%s). They get %s to finish, and then I close them.", why, upgradeGrace)
		time.Sleep(upgradeGrace)
		break
	}
	if said, err := u.child(u.beside, "down", u.c.Name); err != nil {
		if u.pinned != u.st.To { // nothing is merged, so the old desks may go on
			_ = u.c.lifecycleVerbs().liftOwnStops(u.c.upRoles(false), upgradeOwner)
		}
		return plainf("%s\nThe desks could not be closed; the lines above say why. When that is mended, type `cellctl upgrade` again.", ending(said, 8))
	}
	// A desk without a window ends when its present pass does.
	for end := time.Now().Add(upgradeGrace); u.running(); time.Sleep(upgradePoll / 4) {
		if time.Now().After(end) {
			return plain("A desk of this cell is still at work, so its tools stay as they are. Type `cellctl upgrade` again in some minutes.")
		}
	}
	u.closed = true
	return nil
}

// keep saves the settings as they were: never a token, and never what can be made again.
func (u *upgrade) keep() error {
	if u.st.Copy != "" {
		return nil
	}
	to := filepath.Join(u.dir, "before-"+u.st.To)
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	for name, from := range map[string]string{"cell": u.c.Dir, "config": configOf(u.c)} {
		if err := copySettings(from, filepath.Join(to, name)); err != nil {
			return plainf("The settings could not be saved, so nothing is changed: %v", err)
		}
	}
	u.st.Copy = to
	return u.save()
}

func copySettings(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst, name := filepath.Join(to, rel), strings.ToLower(d.Name())
		if d.IsDir() {
			if rel != "." && slices.Contains([]string{"upgrade", "worktrees", "worktree", "run", "logs", "cells", ".git"}, name) {
				return filepath.SkipDir
			}
			return os.MkdirAll(dst, 0o700)
		}
		if d.Type() == fs.ModeSymlink {
			link, err := os.Readlink(p)
			if err == nil {
				_, err = newLinker().link(link, dst)
			}
			return err
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > 10<<20 || strings.Contains(name, "token") || strings.Contains(name, "secret") || strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key") {
			return err
		}
		b, err := os.ReadFile(p)
		return errors.Join(err, os.WriteFile(dst, b, fi.Mode().Perm()&^0o077))
	})
}

func (u *upgrade) requestText() string {
	text := "Moves this repository to Assay " + u.st.To + ": the pins in `" + deskkit.AssayVersionsFile + "` and what goes with them.\n\n" +
		"`cellctl upgrade` made this change. It waits for the merge and then goes on by itself.\n"
	if u.approves > 0 && u.c.Forge != "gitlab" {
		text += fmt.Sprintf("\nPlease use \"Create a merge commit\": that also approves the checks of %d briefs that were changed after the work. After a squash each of them needs an approval of its own.\n", u.approves)
	}
	if u.convert {
		text += "\nThe second commit moves the checks and results of the briefs from tables into records. No check is changed. " +
			"`statusgen --lint` stays red on this request with the finding `gate-conversion`: only a person can let a conversion through, and the merge does it.\n"
	}
	return text
}

func (u *upgrade) branch() string {
	if u.st.Back {
		return "assay-upgrade-" + u.st.To + "-back"
	}
	return "assay-upgrade-" + u.st.To
}

// request brings commit to the forge as one request and waits until a person has merged or closed
// it. When main moves on meanwhile and the change no longer fits, it is made anew on the same branch.
func (u *upgrade) request(commit, title, body string) (bool, error) {
	repo, branch := u.repo(), u.branch()
	f, err := forgeFor(repo, "worker")
	if err != nil {
		return false, err
	}
	ask := func() (*deskkit.PullRequest, error) { return f.GetPullRequest(repo, u.st.Number) }
	if u.st.Number != 0 {
		if pr, err := ask(); err != nil {
			return false, err
		} else if pr.Merged {
			u.st.Number = 0 // what main lacks now is another change
			return true, u.save()
		} else if pr.State == "closed" {
			return false, nil
		}
	}
	if err := u.push(commit, branch); err != nil {
		return false, err
	}
	if u.st.Number == 0 {
		pr, err := f.OpenChangeForBranch(repo, branch)
		if err != nil {
			return false, err
		}
		if pr == nil {
			quiet := deskkit.SetOutboundNoticeWriter(io.Discard) // the text is this program's own
			ref, err := f.CreateDraftChange(repo, deskkit.DraftChangeInput{Title: title, Body: body, Head: branch, Base: "main"})
			quiet()
			if err != nil {
				return false, err
			}
			pr = &deskkit.PullRequest{Number: ref.Number, NodeID: ref.NodeID, URL: ref.URL, Draft: true}
		}
		if pr.Draft {
			if err := f.MarkReadyForReview(pr.NodeID); err != nil {
				return false, err
			}
		}
		u.st.Number, u.st.URL = pr.Number, pr.URL
		u.st.Changes = append(u.st.Changes, [2]string{})
	}
	u.st.Changes[len(u.st.Changes)-1] = [2]string{u.main, commit}
	if err := u.save(); err != nil {
		return false, err
	}
	say("\nMerge this: %s", u.st.URL)
	if u.convert && u.blocked != "" {
		u.st.Red = u.blocked
		if err := u.save(); err != nil {
			return false, err
		}
		say("One check stays red, because only a person may let the conversion of the briefs through. For this merge switch off \"Pipelines must succeed\" at %s, and on again after it; I remind you.", u.blocked)
	}
	say("I'm waiting and go on by myself.")
	silent := false
	for n := 1; ; n++ {
		time.Sleep(upgradePoll)
		pr, err := ask()
		if err != nil {
			if !silent {
				say("The forge does not answer; I keep trying. (%v)", ending(err.Error(), 1))
			}
			silent = true
			continue
		}
		silent = false
		if pr.Merged || pr.State == "closed" {
			return pr.Merged, nil
		}
		if was := u.main; n%3 == 0 && u.readMain() == nil && u.main != was {
			again, err := u.build()
			if err != nil || again == "" || len(u.person) > 0 {
				return false, errors.Join(err, plain(strings.Join(u.person, "\n")))
			}
			if tree, err := gitOut(u.c.Repo, "merge-tree", "--write-tree", u.main, commit); err == nil && tree == u.tree(again) {
				continue // the change still says all
			}
			if err := u.push(again, branch); err != nil {
				return false, err
			}
			commit, u.st.Changes[len(u.st.Changes)-1] = again, [2]string{u.main, again}
			if err := u.save(); err != nil {
				return false, err
			}
			say("Somebody changed main, so I brought the request up to date. I'm still waiting for its merge.")
		}
	}
}

func (u *upgrade) tree(commit string) string {
	t, _ := gitOut(u.c.Repo, "rev-parse", commit+"^{tree}")
	return t
}

// push brings commit's content to branch, always forwards: what is there already stays in its history.
func (u *upgrade) push(commit, branch string) error {
	url, err := gitOut(u.c.Repo, "remote", "get-url", "origin")
	if err != nil {
		return err
	}
	end, err := pushTo(u.slug(), "worker", url)
	if err != nil {
		return err
	}
	const seen = "refs/assay-upgrade/seen"
	// Without the branch the fetch fails; for any other reason the push fails too, and says it.
	if u.fetch(u.c.Repo, "origin", "+refs/heads/"+branch+":"+seen) == nil {
		if u.tree(seen) == u.tree(commit) {
			return nil
		}
		if _, err := gitOut(u.c.Repo, "merge-base", "--is-ancestor", seen, commit); err != nil {
			out, err := sh(u.c.Repo, "git", append(u.identity(u.c.Repo), "commit-tree", commit+"^{tree}", "-p", commit, "-p", seen, "-m", "Bring the request up to date with main")...)
			if err != nil {
				return err
			}
			commit = strings.TrimSpace(out)
		}
	}
	// So that the way back finds it.
	if _, err := sh(u.c.Repo, "git", "update-ref", "refs/assay-upgrade/"+branch, commit); err != nil {
		return err
	}
	g, err := gitcore.Open(u.c.Repo)
	if err != nil {
		return err
	}
	if _, err := g.PushUpdated(gitcore.PushOpts{URL: end.Opts.URL, RefSpecs: []string{commit + ":refs/heads/" + branch}, Auth: end.Opts.Auth}); err != nil {
		return plainf("The branch %s could not be brought to %s: %v", branch, u.slug(), err)
	}
	return nil
}

// asRootScript gives root a program that no user can change while it runs: a copy in a folder of
// root's own, which is started only when it is the one that was checked before.
const asRootScript = `set -e; umask 077; PATH=/usr/bin:/bin:/usr/sbin:/sbin; mkdir -p "$3"; d=$(mktemp -d "$3/.assay-upgrade.XXXXXX")
trap 'rm -rf "$d"' EXIT; cp "$1" "$d/deskinstall"; chmod 755 "$d" "$d/deskinstall"
have=$( (sha256sum "$d/deskinstall" 2>/dev/null || shasum -a 256 "$d/deskinstall") | cut -d' ' -f1)
[ "$have" = "$2" ] || { echo "the program changed while it was copied; nothing was installed" >&2; exit 5; }
shift 3; "$d/deskinstall" "$@"`

// asRoot runs deskinstall as root. sudo asks the person for the password.
func (u *upgrade) asRoot(args ...string) error {
	program, err := os.ReadFile(filepath.Join(u.programs, "deskinstall"))
	if err != nil {
		return err
	}
	line := []string{"/bin/sh", "-c", asRootScript, "sh", filepath.Join(u.programs, "deskinstall"), fmt.Sprintf("%x", sha256.Sum256(program)), filepath.Dir(filepath.Dir(toolsDir))}
	if installed := filepath.Join(toolsDir, "deskinstall"); u.beside == toolsDir && rootOwned(installed) == nil {
		line = []string{installed}
	}
	line = append(line, args...)
	if os.Geteuid() != 0 {
		line = append([]string{"sudo"}, line...)
		say("\nNow the tools in %s are exchanged. For that, sudo asks for your password.", toolsDir)
	}
	for asked := 1; ; asked++ {
		cmd := exec.Command(line[0], line[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		err := cmd.Run()
		var ee *exec.ExitError
		if err == nil || errors.As(err, &ee) && ee.ExitCode() == 7 { // installed; the plugin is this program's next step
			return nil
		}
		if line[0] != "sudo" || !errors.As(err, &ee) || ee.ExitCode() != 1 || asked == 100 {
			return plainf("The tools in %s were not exchanged; the lines above say why. When that is mended, type `cellctl upgrade` again.", toolsDir)
		}
		fmt.Print("The password was not given. Press Enter when you have it at hand, or Ctrl-C to go on another time. ")
		if _, err := readLine(); err != nil {
			return plainf("The new tools wait for the root password. Type `cellctl upgrade` when you have it.")
		}
	}
}

func readLine() (string, error) {
	var line []byte
	for b := make([]byte, 1); ; {
		n, err := os.Stdin.Read(b)
		if n == 1 && b[0] == '\n' {
			return string(line), nil
		} else if n == 1 {
			line = append(line, b[0])
		} else if err != nil {
			return string(line), err
		}
	}
}

// tools puts the new programs in place.
func (u *upgrade) tools() error {
	if releaseOf(filepath.Join(toolsDir, "deskboot")) == u.st.To && rootOwned(filepath.Join(toolsDir, "deskboot")) == nil {
		return nil
	}
	u.person = nil
	u.lookCells()
	if err := u.onlyYou(); err != nil {
		return err
	}
	from, err := u.pinCheckout()
	if err != nil {
		return err
	}
	args := []string{"--pinned", from, "--assets", filepath.Join(filepath.Dir(u.programs), "assets")}
	if _, err := gitOut(u.c.Repo, "cat-file", "-e", u.main+":tools/plugin-sync.sh"); err == nil {
		args = append(args, "--cells-root", u.c.Root, "--claude-config-dirs", u.config())
	}
	if err := u.asRoot(args...); err != nil {
		return err
	}
	if now := releaseOf(filepath.Join(toolsDir, "deskboot")); now != u.st.To {
		return errors.Join(plainf("The tools in %s say that they are %s and not %s, so the desks are not started and the old tools come back. Please report it at %s", toolsDir, orWord(now, "of no release"), u.st.To, reportAt),
			u.asRoot("--pinned", from, "--assets", u.dir, "--back"))
	}
	return nil
}

// pinCheckout is where the install reads what main pins. It fetches main itself and cannot answer a
// question, so where the person's checkout would ask for a password, it gets an empty one that reads
// the cell's own token file.
func (u *upgrade) pinCheckout() (string, error) {
	quiet := []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true", "SSH_ASKPASS=true"}
	if _, err := shEnv(u.c.Repo, quiet, "git", "fetch", "--quiet", "--no-tags", "origin", "+refs/heads/main:"+mainRef); err == nil {
		return u.c.Repo, nil
	} else if u.c.Forge != "gitlab" {
		return "", plainf("`git fetch origin` in %s must work without a question: %v", u.c.Repo, err)
	}
	dir := filepath.Join(u.dir, "main.git")
	url, err := gitOut(u.c.Repo, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	args := [][]string{{"init", "--quiet", "--bare", dir}, {"-C", dir, "remote", "add", "origin", url}}
	for _, a := range u.c.gitlabCredArgs() {
		if k, v, ok := strings.Cut(a, "="); ok {
			args = append(args, []string{"-C", dir, "config", "--add", k, strings.ReplaceAll(v, `"$DESKD_GITLAB_TOKEN_FILE"`, deskkit.ShellQuote(u.c.Env.Get("DESKD_GITLAB_TOKEN_FILE")))})
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	for _, a := range args {
		if _, err := sh(u.dir, "git", a...); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func (u *upgrade) config() string {
	if u.st.Config == "" {
		u.st.Config = resolveCfg(u.c.Env, "")
	}
	return u.st.Config
}

// aside makes the old programs that a shell of the person would still find links to the new ones. They
// stand in a folder beside them, for the way back.
func (u *upgrade) aside() error {
	ours, err := os.ReadDir(toolsDir)
	if err != nil {
		return err
	}
	for _, dir := range u.oldFolders() {
		old := filepath.Join(dir, oldDir)
		if !slices.Contains(u.st.Moved, dir) {
			if err := errors.Join(os.RemoveAll(old), os.MkdirAll(old, 0o755)); err != nil {
				u.stale = append(u.stale, dir)
				continue
			}
			u.st.Moved = append(u.st.Moved, dir)
			if err := u.save(); err != nil {
				return err
			}
		}
		for _, e := range ours {
			p, now := filepath.Join(dir, e.Name()), filepath.Join(toolsDir, e.Name())
			if at, _ := os.Readlink(p); e.IsDir() || at == now || !exists(p) {
				continue
			}
			if err := os.Rename(p, filepath.Join(old, e.Name())); err != nil {
				return err
			}
			if _, err := newLinker().link(now, p); err != nil {
				return err
			}
		}
	}
	return nil
}

const oldDir = ".assay-before"

// oldFolders are the folders outside of /opt from which the person's shell or the desks run Assay.
func (u *upgrade) oldFolders() []string {
	var out []string
	for _, dir := range append(filepath.SplitList(os.Getenv("PATH")), u.st.Old) {
		dir, err := filepath.EvalSymlinks(dir)
		if err != nil || !filepath.IsAbs(dir) || dir == toolsDir || strings.HasPrefix(dir, releaseCache()) || slices.Contains(out, dir) {
			continue
		}
		if exists(filepath.Join(dir, "deskboot")) || exists(filepath.Join(dir, "statusgen")) || exists(filepath.Join(dir, "cellctl")) {
			out = append(out, dir)
		}
	}
	return out
}

// aback puts the old programs back.
func (u *upgrade) aback() error {
	for _, dir := range u.st.Moved {
		olds, err := os.ReadDir(filepath.Join(dir, oldDir))
		if err != nil {
			return err
		}
		for _, e := range olds {
			if err := os.Rename(filepath.Join(dir, oldDir, e.Name()), filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
		if err := os.Remove(filepath.Join(dir, oldDir)); err != nil {
			return err
		}
	}
	u.st.Moved = nil
	return u.save()
}

// set writes the settings that the new version needs.
func (u *upgrade) set() error {
	if err := u.aside(); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(u.c.Dir, "shim")); err != nil { // the old wrappers; the copy has them
		return err
	}
	for _, kv := range u.settings {
		if _, err := shEnv(u.c.Dir, []string{"CELLS_ROOT=" + u.c.Root}, filepath.Join(u.programs, "cellctl"), "set", u.c.Name, kv[0]+"="+kv[1]); err != nil {
			return err
		}
	}
	u.roster, u.models = "", ""
	u.lookRoster() // as the file is now
	if u.roster == "" && u.models == "" {
		return nil
	}
	raw, err := os.ReadFile(u.rosterPath())
	if err != nil {
		return err
	}
	text := string(raw)
	if u.roster != "" {
		text, u.st.Keys = u.roster, append(u.st.Keys, "ASSAY_ALLOWED_REPOS")
	}
	if u.models != "" {
		text, u.st.Keys = strings.TrimRight(text, "\n")+"\nASSAY_STRONG_MODELS="+u.models+"\n", append(u.st.Keys, "ASSAY_STRONG_MODELS")
	}
	return errors.Join(u.save(), os.WriteFile(u.rosterPath(), []byte(text), 0o600))
}

func (u *upgrade) plugin() error { return u.pluginTo(u.st.To) }

func (u *upgrade) pluginTo(tag string) error {
	if u.c.Harness != "claude" {
		return nil
	}
	env := []string{"CLAUDE_CONFIG_DIR=" + u.config()}
	claude := func(args ...string) (string, error) {
		return shEnv(u.c.Repo, env, "claude", append([]string{"plugin"}, args...)...)
	}
	said, err := claude("list", "--json")
	if err == nil && regexp.MustCompile(`"id":\s*"assay@assay"`).MatchString(said) && strings.Count(said, `"assay@assay"`) == strings.Count(said, `"`+strings.TrimPrefix(tag, "v")+`"`) {
		return nil
	}
	if _, err = claude("marketplace", "add", deskkit.HotfixRepoSlug+"@"+tag); err == nil {
		if _, err = claude("update", "assay@assay"); err != nil {
			_, err = claude("install", "assay@assay")
		}
	}
	if err != nil {
		return plainf("The tools are at %s, but Claude Code did not take the plugin: %v\nType `cellctl upgrade` again to try it again.", tag, ending(err.Error(), 6))
	}
	return nil
}

// start brings the desks up with the new version, and asks its own check what the cell lacks.
func (u *upgrade) start() error {
	if err := u.up(toolsDir, u.st.To); err != nil {
		return err
	}
	if said, err := u.child(toolsDir, "check", u.c.Name); err != nil {
		if u.missing = strings.Join(regexp.MustCompile(`(?m)^ +MISS .*$`).FindAllString(said, -1), "\n"); u.missing == "" {
			u.missing = ending(said, 8)
		}
	}
	return nil
}

// up starts the desks with the programs in bin, and looks which release they really got.
func (u *upgrade) up(bin, want string) error {
	if r := u.c.lifecycleVerbs().liftOwnStops(u.c.upRoles(false), upgradeOwner); r.Outcome != cellop.ActionOK {
		return plainf("The desks could not be let go again: %s", *r.Detail)
	}
	said, err := u.child(bin, "up", u.c.Name, "--no-attach")
	failed := regexp.MustCompile(`(?m)^\[up\] (\S+ +failed .*)$`).FindAllStringSubmatch(said, -1)
	if u.closed = err != nil && failed == nil; err == nil {
		if got := releaseOf(filepath.Join(u.c.Dir, "shim", "deskboot")); got != want && got != "" && want != "" {
			return plainf("The desks were started with the tools of %s and not with those of %s. Close them with: cellctl down %s\nAnd please report it with these lines at https://github.com/medici-finance/assay/issues", got, want, u.c.Name)
		}
		return nil
	}
	if failed != nil {
		msg := "These desks did not start; the others run:"
		for _, f := range failed {
			msg += "\n  " + f[1]
		}
		return plain(msg + "\nWhen that is mended, type `cellctl upgrade` again.")
	}
	return plainf("%s\nThe desks did not start; the lines above say why. Then type `cellctl upgrade` again.", ending(said, 8))
}

func (u *upgrade) startOld() error {
	if u.running() { // they were only paused
		u.c.lifecycleVerbs().liftOwnStops(u.c.upRoles(false), upgradeOwner)
		return nil
	}
	return u.up(u.st.Old, u.st.From)
}

func (u *upgrade) lastPath() string { return filepath.Join(u.dir, "last.json") }

// sweep removes what can be made again.
func (u *upgrade) sweep() error {
	_, _ = sh(u.c.Repo, "git", "worktree", "remove", "--force", filepath.Join(u.dir, "repo"))
	var err error
	for _, name := range []string{"repo", "pins", "main.git", "back.patch"} {
		err = errors.Join(err, os.RemoveAll(filepath.Join(u.dir, name)))
	}
	return err
}

// tidy ends the upgrade. What the way back needs stays.
func (u *upgrade) tidy() error {
	err := errors.Join(u.save(), os.Rename(u.statePath(), u.lastPath()), os.RemoveAll(filepath.Join(releaseCache(), u.st.To)), u.sweep())
	say("\nAssay %s is running. The desks need a moment to boot; to look at them: cellctl up %s", u.st.To, u.c.Name)
	if u.missing != "" {
		say("But the cell lacks something, so not every desk may do all its work:\n%s", u.missing)
	}
	if u.behind {
		say("Your checkout %s is still at the old main, because there is work of yours in it. When that is done: git -C %s pull", u.c.Repo, bashQuote(u.c.Repo))
	}
	for _, dir := range u.stale {
		say("Your shell still finds the old programs in %s. This replaces them: sudo ln -sf %s/* %s/", dir, toolsDir, bashQuote(dir))
	}
	envs, _ := filepath.Glob(filepath.Join(u.c.Root, "*", "cell.env"))
	for _, p := range envs {
		var had upgradeState
		raw, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "upgrade", "last.json"))
		_ = json.Unmarshal(raw, &had)
		if name := filepath.Base(filepath.Dir(p)); had.To != u.st.To && name != u.c.Ref {
			say("The cell %[1]s has the new tools too, and wants its own upgrade now: cellctl upgrade %[1]s", name)
		}
	}
	if u.st.Red != "" {
		say("Switch \"Pipelines must succeed\" on again at %s", u.st.Red)
	}
	if len(u.st.Keys) > 0 {
		say("One thing can wait: the checks on the forge have their own copy of the settings. Until it is new too, they count briefs with a risk as not verified.\n%s", u.copyHint())
	}
	if lostWithThePod() {
		say("This pod has its tools from an image, so they are the old ones again when the pod is made anew. This line in its Dockerfile keeps the new ones:\n%s", u.imageLine())
	}
	return err
}

func (u *upgrade) copyHint() string {
	web := u.webBase()
	if u.c.Forge == "gitlab" {
		return fmt.Sprintf("Open %s/-/settings/ci_cd > Variables > STATUSGEN_ROSTER_ENV and put in the text of %s", web, u.rosterPath())
	}
	raw, _ := os.ReadFile(u.rosterPath())
	msg := fmt.Sprintf("Open %s/settings/variables/actions and set:", web)
	for _, k := range u.st.Keys {
		if m := regexp.MustCompile(`(?m)^\s*(?:export\s+)?` + k + `=.*$`).Find(raw); m != nil {
			msg += "\n  " + strings.TrimSpace(string(m))
		}
	}
	return msg
}

func (u *upgrade) webBase() string {
	url, _ := gitOut(u.c.Repo, "remote", "get-url", "origin")
	host, slug := remoteParts(url)
	return "https://" + host + "/" + slug
}

func (u *upgrade) imageLine() string {
	return "COPY --from=ghcr.io/medici-finance/assay/desk-tools:" + u.st.To + " /usr/local/bin/ /opt/desk-tools/bin/"
}

// lostWithThePod: this is a container, and the tools do not lie on a volume of their own.
func lostWithThePod() bool {
	if hosts, _ := os.ReadFile("/etc/hosts"); !exists("/.dockerenv") && !exists("/run/.containerenv") && !strings.Contains(string(hosts), "Kubernetes-managed") {
		return false
	}
	mounts, _ := os.ReadFile("/proc/self/mounts")
	return !regexp.MustCompile(`(?m)^\S+ /opt(/desk-tools(/bin)?)? `).Match(mounts)
}

// goBack returns the cell to the version before the last upgrade, from wherever that one stands.
func (u *upgrade) goBack() error {
	if !u.agreed {
		raw, err := os.ReadFile(u.lastPath())
		if err != nil {
			return plain("There is no upgrade to take back.")
		}
		if err := json.Unmarshal(raw, &u.st); err != nil {
			return err
		}
	}
	if !u.st.Back {
		say("Assay %s -> %s. I put back the tools, the plugin and the settings of before.", u.st.To, orWord(u.st.From, "the version before"))
		if len(u.st.Changes) > 0 {
			say("If the request of the upgrade is merged already, I open one that takes it back, and you merge it. What the desks recorded in the briefs since that merge, such as results of checks, goes with it, because %s cannot read it: those checks have to run again.", orWord(u.st.From, "the old version"))
		}
		if !u.yes() {
			return plain("Nothing was changed.")
		}
	}
	if err := u.readMain(); err != nil {
		return err
	}
	u.programs = filepath.Join(releaseCache(), u.st.To, "bin")
	if !isExecFile(filepath.Join(u.programs, "deskinstall")) {
		u.programs = u.beside
	}
	if u.st.Number != 0 && !u.st.Back {
		f, err := forgeFor(u.repo(), "worker")
		if err != nil {
			return err
		}
		pr, err := f.GetPullRequest(u.repo(), u.st.Number)
		if err != nil {
			return err
		}
		if !pr.Merged {
			if pr.State != "closed" {
				if err := f.CloseIssueTyped(u.repo(), u.st.Number, deskkit.TargetChange, ""); err != nil {
					return err
				}
				say("Closed %s; it was not merged.", u.st.URL)
			}
			u.st.Changes = u.st.Changes[:len(u.st.Changes)-1]
		}
		u.st.Number, u.st.URL = 0, ""
	}
	u.st.Back, u.agreed = true, true
	if err := u.save(); err != nil {
		return err
	}
	if err := u.rest(); err != nil {
		return err
	}
	if commit, err := u.undo(); err != nil {
		return err
	} else if commit != "" {
		merged, err := u.request(commit, "Go back to Assay "+u.st.From, "Takes back the upgrade to "+u.st.To+". `cellctl upgrade --back` made this change and goes on when it is merged.\n")
		if err != nil {
			return err
		}
		if !merged {
			u.st.Changes = u.st.Changes[:len(u.st.Changes)-1]
			return u.stay("The request was closed.")
		}
		if err := errors.Join(u.readMain(), u.follow()); err != nil {
			return err
		}
	}
	if u.st.Old == toolsDir && releaseOf(filepath.Join(u.st.Old, "deskboot")) != u.st.From {
		if err := u.asRoot("--pinned", u.c.Repo, "--assets", u.dir, "--back"); err != nil {
			return err
		}
	}
	if err := errors.Join(u.aback(), u.restore()); err != nil {
		return err
	}
	if err := u.pluginTo(u.st.From); err != nil {
		return err
	}
	if err := u.startOld(); err != nil {
		return err
	}
	say("\nAssay %s is back, and its desks are starting. To look at them: cellctl up %s", orWord(u.st.From, "as before"), u.c.Name)
	if strings.Contains(string(u.pins), "assay "+u.st.To+"\n") {
		say("The main branch of %s still pins %s, because it was not this upgrade that changed it. As long as it does, `cellctl upgrade` goes there again.", u.slug(), u.st.To)
	}
	return errors.Join(os.Remove(u.statePath()), os.RemoveAll(u.lastPath()), u.sweep())
}

// stay ends a way back that did not work out: forwards is open again, and what is new runs.
func (u *upgrade) stay(why string) error {
	u.st.Back, u.st.Number, u.st.URL = false, 0, ""
	if err := u.save(); err != nil {
		return err
	}
	if releaseOf(filepath.Join(toolsDir, "deskboot")) != u.st.To {
		return plainf("%s\nThe cell is between two versions. Type `cellctl upgrade` to go forward to %s.", why, u.st.To)
	}
	if err := errors.Join(os.Rename(u.statePath(), u.lastPath()), u.up(toolsDir, u.st.To)); err != nil {
		return err
	}
	return plainf("%s\nThe cell stays at %s, and its desks run.", why, u.st.To)
}

func (u *upgrade) yes() bool {
	fmt.Print("Go on? [y/N] ")
	a, _ := readLine()
	a = strings.ToLower(strings.TrimSpace(a))
	return a == "y" || a == "yes"
}

// undo makes a commit on main without what the merged requests of the upgrade changed.
func (u *upgrade) undo() (string, error) {
	wt := filepath.Join(u.dir, "repo")
	if err := u.checkout(wt); err != nil {
		return "", err
	}
	for i := len(u.st.Changes) - 1; i >= 0; i-- {
		base, commit := u.st.Changes[i][0], u.st.Changes[i][1]
		// Records that came later are of no use to the old version, and stand in the way.
		if had, _ := gitOut(wt, "ls-tree", "-r", "--name-only", base, "docs/streams/"); inTables(strings.Split(had, "\n")) {
			if _, err := sh(wt, "git", "rm", "-r", "-q", "--ignore-unmatch", "--", ":(glob)docs/streams/**/records/**"); err != nil {
				return "", err
			}
			if err := u.commit(wt, "Remove the records"); err != nil {
				return "", err
			}
		}
		patch := filepath.Join(u.dir, "back.patch")
		if _, err := sh(wt, "git", "diff", "--binary", "--full-index", "--output="+patch, commit, base, "--", ".", ":(exclude,glob)docs/streams/**/records/**"); err != nil {
			return "", err
		}
		if fi, err := os.Stat(patch); err != nil || fi.Size() == 0 {
			continue
		}
		if _, err := sh(wt, "git", "apply", "--index", "--3way", patch); err != nil {
			files, _ := gitOut(wt, "diff", "--name-only", "--diff-filter=U")
			return "", u.stay("These files were changed since the upgrade, and I cannot take it back in them:\n  " + strings.ReplaceAll(files, "\n", "\n  "))
		}
		if err := u.commit(wt, "Go back to Assay "+u.st.From); err != nil {
			return "", err
		}
	}
	head, err := gitOut(wt, "rev-parse", "HEAD")
	if err != nil || u.tree(head) == u.tree(u.main) {
		return "", err
	}
	return head, nil
}

// restore puts back the settings that the upgrade changed.
func (u *upgrade) restore() error {
	if u.st.Copy == "" {
		return nil
	}
	for from, to := range map[string]string{
		filepath.Join(u.st.Copy, "cell", "cell.env"):     filepath.Join(u.c.Dir, "cell.env"),
		filepath.Join(u.st.Copy, "config", "roster.env"): u.rosterPath(),
	} {
		b, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			return err
		}
	}
	shim := filepath.Join(u.st.Copy, "cell", "shim")
	if isDir(shim) && !exists(filepath.Join(u.c.Dir, "shim")) {
		return copySettings(shim, filepath.Join(u.c.Dir, "shim"))
	}
	return nil
}
