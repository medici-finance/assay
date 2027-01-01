package main

// upgrade_do.go — the steps of `cellctl upgrade` that change something, and the way back. Each one
// looks first whether it is done already, so that a second run may start at any of them.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

const upgradeOwner = "upgrade" // of the pauses that this command sets, and lifts again

var (
	upgradePoll  = 20 * time.Second // between two looks at the request
	upgradeGrace = 2 * time.Minute  // between two looks at who still works, and for a desk that cannot say it

	// The tests put their own in place of these.
	euid      = os.Geteuid
	toolsDir  = deskkit.DefaultDeskToolsBin
	rootOwned = deskkit.HotfixRootOwned()
	forgeFor  = deskkit.ForgeFor
	accountOf = deskkit.SelfAccount
	levelOf   = deskkit.SelfLevel
	versionOf = deskkit.GitLabVersion
	pushTo    = deskkit.ForgeGitEndpointForCheckout
	signed    = func(bundle []byte, sum, tag string) error {
		_, err := releaseattest.Verify(bundle, sum, tag, releaseattest.Embedded())
		return err
	}
)

// child runs one of the cell's own commands and returns what it said.
func (u *upgrade) cellctl(dir string, args ...string) (string, error) {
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
	return u.apart(cmd)
}

// apart runs a program of the person without this terminal.
func (u *upgrade) apart(cmd *exec.Cmd) (string, error) {
	ownSession(cmd)
	u.child = cmd
	defer func() { u.child = nil }()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (u *upgrade) running() bool {
	return exec.Command("tmux", "has-session", "-t", tmuxTarget(u.c.Session)).Run() == nil || len(u.working()) > 0
}

// inCockpit makes `cellctl up` and `down` use the cockpit in which the desks are, whatever else is
// installed.
func (u *upgrade) inCockpit(args ...string) []string {
	if u.cockpit != nil && u.cockpit.Cockpit != "" {
		args = append(args, "--cockpit", u.cockpit.Cockpit)
	}
	return args
}

// ownPrograms takes the release that is fetched already, and what is beside this program without one.
func (u *upgrade) ownPrograms() {
	if !isDir(u.assets()) || u.stage() != nil {
		u.programs = u.beside
	}
}

// rest lets running work finish and closes the desks.
func (u *upgrade) rest() error {
	if u.programs == "" { // on the way back
		u.ownPrograms()
	}
	u.c.Env.Put("DESK_TOOLS_BIN", u.programs) // the new tools read the claims
	// While it waited for one program, the other desks may have got work.
	for again := true; again; {
		late, err := u.finish()
		if err != nil {
			return err
		}
		waited, err := u.outlast()
		if err != nil {
			return err
		}
		again = late || waited // also for one that ended between the two
	}
	// Without a desk there may be windows left: a session of tmux, or tabs of Herdr.
	if u.running() || !u.closed && exists(filepath.Join(u.c.herdrDir(), "workspace.json")) {
		if err := u.closeDesks(); err != nil {
			if u.pinned != u.st.To { // nothing is merged, so the old desks may go on
				_ = u.c.lifecycleVerbs().liftOwnStops(knownRoles, upgradeOwner)
			}
			return err
		}
	}
	u.closed = true
	_, err := u.outlast()
	return err
}

// still is the step right before the programs change, forward and back: everything of this cell rests,
// and, where other cells share what changes, no other one runs.
func (u *upgrade) still(shared bool) error {
	if err := u.rest(); err != nil || !shared {
		return err
	}
	return u.others()
}

// closeDesks closes them, and looks that each one is gone.
func (u *upgrade) closeDesks() error {
	down := func() (string, error) {
		return u.cellctl(u.beside, append(u.inCockpit("down", u.c.Name), "--only-desks")...)
	}
	was := u.st.Stopped
	for _, role := range u.working() {
		if !slices.Contains(u.st.Stopped, role) {
			u.st.Stopped = append(slices.Clone(u.st.Stopped), role)
		}
	}
	if err := u.save(); err != nil { // so that the way back starts them, wherever this is broken off
		return err
	}
	out, err := down()
	if err != nil {
		if _, e := u.outlast(); e == nil && len(u.ended) > 0 { // one ended by itself just before
			out, err = down()
		}
	}
	if err != nil {
		live := u.working()
		u.st.Stopped = slices.DeleteFunc(slices.Clone(u.st.Stopped), func(role string) bool {
			return !slices.Contains(was, role) && slices.Contains(live, role)
		})
		if err := u.save(); err != nil {
			return err
		}
		return plainf("%s\nThe desks could not be closed; %s. When that is mended, type `cellctl upgrade` again.", ending(out, 8), whyNot(err))
	}
	told := false
	for end := time.Now().Add(upgradeGrace); ; time.Sleep(upgradePoll / 4) {
		late := time.Now().After(end) // the last look begins after the end, however long a look takes
		if !u.running() {
			break
		}
		if late {
			return plainf("%s after `cellctl down`, so the tools stay as they are. Close what is left yourself, then type `cellctl upgrade` again.", u.stillRun())
		}
		if !told && len(u.working()) > 0 && time.Until(end) < upgradeGrace-upgradePoll/2 {
			told = true
			say("%s\n`cellctl down` ran, but %s. If a window is open, close it now; I look again until %s.", ending(out, 6), u.stillRun(), end.Format("15:04"))
		}
	}
	return nil
}

func (u *upgrade) stillRun() string {
	switch desks := u.working(); len(desks) {
	case 0:
		return "The tmux session " + u.c.Session + " still runs"
	case 1:
		return desks[0] + " still runs"
	default:
		return listed(desks) + " still run"
	}
}

func (u *upgrade) requestText() string {
	text := "Moves this repository to Assay " + u.st.To + ": the pins in `" + deskkit.AssayVersionsFile + "` and what goes with them.\n\n" +
		"`cellctl upgrade` made this change. It waits for the merge and then goes on by itself.\n"
	if u.approves > 0 && u.c.Forge != "gitlab" {
		text += fmt.Sprintf("\nPlease use \"Create a merge commit\": that also approves the checks of %d briefs that were changed after the work. After a squash each of them needs an approval of its own.\n", u.approves)
	}
	if u.jobs {
		text += "\nIt also brings the lines in `.gitlab-ci.yml` that Assay wrote up to this version. Your own lines there stay.\n"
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

var upgradeBranch = regexp.MustCompile(`^assay-upgrade-v\d+\.\d+\.\d+(-back)?$`)

// requestLead begins the text of every request that openReady opens.
const requestLead = "Opened by `cellctl upgrade`. No reviewer has seen this request.\n" +
	"Merge it only if you started the upgrade yourself and its screen shows the number of this request.\n\n"

// openReady opens the request of the upgrade's own branch to main, or finds the one it opened before
// a break. Other requests of the desk tools stay drafts with a merge hold until a reviewer approves.
// This one is ready at once: the person who ordered it at the terminal looks at it and merges it.
// Two guards in internal/deskkit name this function as their one exception.
func (u *upgrade) openReady(f deskkit.Forge, title, body string) error {
	repo, branch := u.repo(), u.branch()
	if !upgradeBranch.MatchString(branch) {
		return plainf("%s is not a branch of an upgrade, so no request is opened for it.", branch)
	}
	pr, err := f.OpenChangeForBranch(repo, branch)
	if err != nil {
		return err
	} else if mine, err := u.mine(f, pr); err != nil {
		return err
	} else if pr != nil && !mine {
		return plainf("The request %s comes from the branch %s, but it does not go to main or `cellctl upgrade` did not open it. Close it, then type `cellctl upgrade` again.", pr.URL, branch)
	}
	if pr == nil {
		u.st.Opened = true // if this is broken off right after it, the next run finds the request
		if err := u.save(); err != nil {
			return err
		}
		quiet := deskkit.SetOutboundNoticeWriter(io.Discard) // the text is this program's own
		ref, err := f.CreateDraftChange(repo, deskkit.DraftChangeInput{Title: title, Body: requestLead + body, Head: branch, Base: "main"})
		quiet()
		if err != nil {
			if there, e := f.OpenChangeForBranch(repo, branch); e == nil && there == nil { // else it may be there all the same
				u.st.Opened = false
				err = errors.Join(err, u.save())
			}
			return err
		}
		pr = &deskkit.PullRequest{Number: ref.Number, NodeID: ref.NodeID, URL: ref.URL, Draft: true}
	}
	u.st.Number, u.st.URL = pr.Number, pr.URL
	if err := u.save(); err != nil {
		return err
	}
	if pr.Draft { // a break may have left it so
		if err := deskkit.HoldUntilGate(pr.Body, repo, f); err != nil {
			return err
		}
		if err := f.MarkReadyForReview(pr.NodeID); err != nil {
			return err
		}
	}
	return nil
}

// mine: the request goes to main, has the text of this command, and is the one whose number is kept or
// was opened by the account that asks.
func (u *upgrade) mine(f deskkit.Forge, pr *deskkit.PullRequest) (bool, error) {
	if pr == nil || pr.BaseRef != "main" || !strings.HasPrefix(pr.Body, strings.TrimSpace(requestLead)) {
		return false, nil
	} else if pr.Number == u.st.Number {
		return true, nil
	}
	me, err := accountOf(f)
	return err == nil && me.Login != "" && strings.EqualFold(me.Login, pr.Author.Login), err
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
	draft := false
	if u.st.Number != 0 {
		if pr, err := ask(); err != nil {
			return false, err
		} else if draft = pr.Draft; pr.Merged {
			return u.merged(pr)
		} else if pr.State == "closed" {
			return false, nil
		}
	}
	if err := u.push(commit, branch); err != nil {
		return false, err
	}
	if u.st.Number == 0 || draft {
		if err := u.openReady(f, title, body); err != nil {
			return false, err
		}
	}
	base, build := u.main, u.build
	if u.st.Back {
		build = u.undo
	}
	silent, offline, told := false, false, false
	for n, strange := 0, 0; ; n++ {
		if n > 0 {
			time.Sleep(upgradePoll)
		}
		pr, err := ask()
		if err != nil {
			if !silent {
				say("The forge does not answer; I keep trying. (%v)", ending(err.Error(), 1))
			}
			silent = true
			continue
		}
		silent = false
		if pr.Merged {
			return u.merged(pr)
		} else if pr.State == "closed" {
			return false, nil
		}
		if !u.ours(pr) { // a forge may need a moment to see what was pushed
			if strange++; strange < 4 {
				continue
			}
			return false, plainf("The newest commit of the request %s is %.12s, and I did not put it there. Don't merge it. Type `cellctl upgrade` again: then the request holds the upgrade alone.", u.st.URL, pr.HeadSHA)
		}
		strange = 0
		if !told {
			if err := u.tell(); err != nil {
				return false, err
			}
			told = true
		}
		if was := u.main; n%3 == 0 && u.readMain() == nil && u.main != was {
			again, err := build()
			if err == error(noAnswer) { // the request can wait for that
				if u.main = was; !offline {
					say("Somebody changed main, and github.com does not answer now. I keep trying.")
				}
				offline = true
				continue
			}
			offline = false
			if err == nil && again == "" && len(u.person) == 0 { // merged just now; the next look says so
				u.main = was
				continue
			}
			if err != nil || len(u.person) > 0 {
				return false, errors.Join(err, plain(strings.Join(u.person, "\n")))
			}
			had, err := changed(u.c.Repo, base, commit)
			if has, err2 := changed(u.c.Repo, u.main, again); errors.Join(err, err2) == nil && slices.Equal(had, has) {
				continue // the change still says all
			}
			if err := u.push(again, branch); err != nil {
				return false, err
			}
			base, commit = u.main, again
			say("Somebody changed main, so I brought the request up to date. I'm still waiting for its merge.")
		}
	}
}

// tell sends the person to the request.
func (u *upgrade) tell() error {
	say("\nMerge this, number %d: %s", u.st.Number, u.st.URL)
	if u.convert && u.blocked != "" {
		if err := writePrivateFile(u.redPath(), []byte(u.blocked)); err != nil {
			return err
		}
		say("One check stays red, because only a person may let the conversion of the briefs through. For this merge switch off \"Pipelines must succeed\" at %s, and on again after it; I remind you.", u.blocked)
	}
	say("I'm waiting and go on by myself.")
	return nil
}

// redPath is there while GitLab may have been told to merge although a check is red.
func (u *upgrade) redPath() string { return filepath.Join(u.dir, "merges-red") }

// remind ends every run, until GitLab says that it is strict again.
func (u *upgrade) remind() {
	at, err := os.ReadFile(u.redPath())
	if err != nil {
		return
	}
	strict := make(chan bool, 1)
	go func() {
		set, err := u.mergeSettings()
		strict <- err == nil && set.Strict
	}()
	select {
	case on := <-strict:
		if on {
			if !exists(u.statePath()) { // else the merge may still be to come
				_ = os.Remove(u.redPath())
			}
			return
		}
	case <-time.After(10 * time.Second):
	}
	say("\nSwitch \"Pipelines must succeed\" on again at %s", at)
}

// ours: the request brings to main what this program put on its branch.
func (u *upgrade) ours(pr *deskkit.PullRequest) bool {
	return slices.ContainsFunc(u.st.Pushed, func(p pushed) bool { return p.Head == pr.HeadSHA }) && pr.BaseRef == "main" && pr.CrossRepo != deskkit.CrossRepoFork
}

// merged ends the wait. What main lacks after it is another change, of another request.
func (u *upgrade) merged(pr *deskkit.PullRequest) (bool, error) {
	u.keep(pr)
	u.st.Number, u.st.Opened = 0, false
	if err := u.save(); err != nil {
		return false, err
	}
	if !u.ours(pr) {
		return false, plainf("The request %s was merged with the commit %.12s, and I did not put that there. Look at what came into main with it. To go on with main as it is now, type `cellctl upgrade` again.", u.st.URL, pr.HeadSHA)
	}
	return true, nil
}

// keep notes what the merged request changed: with the head it had then, else with the last one from here.
func (u *upgrade) keep(pr *deskkit.PullRequest) {
	i := slices.IndexFunc(u.st.Pushed, func(p pushed) bool { return p.Head == pr.HeadSHA })
	if i < 0 {
		i = len(u.st.Pushed) - 1
	}
	if i >= 0 {
		u.st.Changes = append(u.st.Changes, [2]string{u.st.Pushed[i].Main, u.st.Pushed[i].Commit})
	}
}

// push brings commit's content to branch, always forwards: what is there already stays in its history.
func (u *upgrade) push(commit, branch string) error {
	url, err := originURL(u.c.Repo)
	if err != nil {
		return err
	}
	end, err := pushTo(u.slug(), "worker", url)
	if err != nil {
		return err
	}
	note := func(head, commit string) error { // before it is there: a person may merge it at once
		u.st.Pushed = append(u.st.Pushed, pushed{Head: head, Main: u.main, Commit: commit})
		return u.save()
	}
	const seen = "refs/assay-upgrade/seen"
	head := commit
	// Without the branch the fetch fails; for any other reason the push fails too, and says it.
	if u.fetch(u.c.Repo, "origin", "+refs/heads/"+branch+":"+seen) == nil {
		// What main has already, from an upgrade that was taken back since, brings it nothing.
		had, err := repoAt(u.c.Repo, func(r *gitcore.Repo) (bool, error) { return r.IsAncestor(seen, u.main) })
		if err != nil {
			return err
		}
		if !had && same(u.c.Repo, seen, commit) {
			at, err := commitAt(u.c.Repo, seen)
			if err != nil {
				return err
			}
			return note(at, commit)
		}
		if on, err := repoAt(u.c.Repo, func(r *gitcore.Repo) (bool, error) { return r.IsAncestor(seen, commit) }); err != nil {
			return err
		} else if !on {
			out, err := namedGit(u.c.Repo, "commit-tree", commit+"^{tree}", "-p", commit, "-p", seen, "-m", "Bring the request up to date with main")
			if err != nil {
				return err
			}
			head = strings.TrimSpace(out)
		}
	}
	// So that the way back finds it.
	if _, err := sh(u.c.Repo, "git", "update-ref", "refs/assay-upgrade/"+branch, head); err != nil {
		return err
	}
	if err := note(head, commit); err != nil {
		return err
	}
	g, err := gitcore.Open(u.c.Repo)
	if err != nil {
		return err
	}
	if _, err := g.PushUpdated(gitcore.PushOpts{URL: end.Opts.URL, RefSpecs: []string{head + ":refs/heads/" + branch}, Auth: end.Opts.Auth}); err != nil {
		return plainf("The branch %s could not be brought to %s: %v", branch, u.slug(), err)
	}
	return nil
}

// asRootScript gives root the deskinstall of a release: out of a copy of the archive that no user
// can change, and only when that one is what main pins. sudo itself ends with 1.
const asRootScript = `set -e; PATH=/usr/bin:/bin:/usr/sbin:/sbin; d=; trap 'r=$?; [ -z "$d" ] || rm -rf "$d"; [ $r != 1 ] || r=5; exit $r' EXIT
umask 022; mkdir -p "$3"; umask 077; d=$(mktemp -d "$4/.assay-upgrade.XXXXXX"); cp "$1" "$d/release"
have=$( (sha256sum "$d/release" 2>/dev/null || shasum -a 256 "$d/release") | cut -d' ' -f1)
[ "$have" = "$2" ] || { echo "$1 is not the file that main pins; nothing was installed" >&2; exit 5; }
tar -xzOf "$d/release" ./deskinstall > "$d/deskinstall"; rm "$d/release"; chmod 755 "$d" "$d/deskinstall"
shift 4; "$d/deskinstall" "$@"`

// rootLine starts deskinstall as root does it: the installed one, which is root's own, where it knows
// this mode, and else the one in the release that main pins, whose signature is checked here.
func (u *upgrade) rootLine() ([]string, error) {
	installed := filepath.Join(toolsDir, "deskinstall")
	if exists(installed) && rootOwned(installed) == nil {
		if help, _ := exec.Command(installed, "--help").CombinedOutput(); strings.Contains(string(help), "--commit") {
			return []string{installed}, nil
		}
	}
	tag, sum, _, err := deskkit.ReleaseAssetPin(u.pins, deskkit.AssayVersionsFile, "desk-tools", u.platform)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(u.assets(), "desk-tools-"+u.platform+".tar.gz")
	bundle, err := os.ReadFile(file + releaseattest.BundleAssetExt)
	if err == nil {
		err = signed(bundle, sum, tag)
	}
	if err != nil {
		return nil, plainf("The release %s that main pins does not carry the right signature here, so root does not start it: %v", tag, err)
	}
	return []string{"/bin/sh", "-c", asRootScript, "sh", file, sum, filepath.Dir(filepath.Dir(toolsDir)), u.rootFolder()}, nil
}

// asRoot runs deskinstall as root. sudo asks the person for the password every time, and what he
// types counts for this one program.
func (u *upgrade) asRoot(args ...string) error {
	line, err := u.rootLine()
	if err != nil {
		return err
	}
	line = append(line, args...)
	if euid() != 0 {
		line = append([]string{"sudo", "-k"}, line...)
		forget := func() { _ = exec.Command("sudo", "-k").Run() }
		forget()
		defer forget()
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
			return plainf("The tools in %s were not exchanged; %s. When that is mended, type `cellctl upgrade` again.", toolsDir, whyNot(err))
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
	if u.placed() {
		u.programs = toolsDir
		return nil
	}
	if err := u.readMain(); err != nil {
		return err
	}
	if tag, _, _, err := deskkit.ReleaseAssetPin(u.pins, deskkit.AssayVersionsFile, "desk-tools", u.platform); err != nil || tag != u.st.To {
		return errors.Join(err, plainf("The main branch of %s pins %s now and not %s. Type `cellctl upgrade` again.", u.slug(), orWord(tag, "no release"), u.st.To))
	}
	if err := errors.Join(os.WriteFile(filepath.Join(u.dir, "pins", deskkit.AssayVersionsFile), u.pins, 0o600), u.stage()); err != nil {
		return err
	}
	// Root reads the pins at this very commit, here on the disk. It fetches nothing, as its session may have no login.
	args := []string{"--pinned", u.c.Repo, "--assets", u.assets(), "--commit", u.main}
	if u.syncs() {
		root, err := u.syncRoot()
		if err != nil {
			return err
		}
		args = append(args, "--cells-root", root, "--claude-config-dirs", u.config())
	}
	if err := u.still(true); err != nil {
		return err
	}
	say("\nThe tools to place are %s, which the main branch of %s pins at %.12s.", u.st.To, u.slug(), u.main)
	if err := u.asRoot(args...); err != nil {
		return err
	}
	if now := releaseOf(filepath.Join(toolsDir, "deskboot")); now != u.st.To {
		err := plainf("The tools in %s say that they are %s and not %s, so the desks are not started. Please report it at %s", toolsDir, orWord(now, "of no release"), u.st.To, reportAt)
		if !u.kept() {
			return err
		}
		return errors.Join(err, plain("The old tools come back."), u.asRoot("--pinned", u.c.Repo, "--assets", u.dir, "--back"))
	}
	u.programs = toolsDir
	return nil
}

// syncs: the project brings its own plugin sync, which writes into the Claude folder whatever the desks run.
func (u *upgrade) syncs() bool {
	_, err := fileAt(u.c.Repo, u.main, "tools/plugin-sync.sh")
	return err == nil
}

// syncRoot is the folder of cells for the project's own plugin sync, which also writes into the desks'
// checkouts of codex and cursor cells. Where another cell is such a one, it is a folder with this cell alone.
func (u *upgrade) syncRoot() (string, error) {
	alone := true
	for name := range u.otherCells() {
		alone = alone && envWithFileForCursor(filepath.Join(u.c.Root, name, "cell.env"), nil).GetOr("CELL_HARNESS", "claude") == "claude"
	}
	if alone {
		return u.c.Root, nil
	}
	root := filepath.Join(u.dir, "cells")
	if err := errors.Join(os.RemoveAll(root), os.MkdirAll(root, 0o700)); err != nil {
		return "", err
	}
	_, err := newLinker().link(u.c.Dir, filepath.Join(root, u.c.Ref))
	return root, err
}

// placed: the tools are those of the release To, and root's own.
func (u *upgrade) placed() bool {
	p := filepath.Join(toolsDir, "deskboot")
	return releaseOf(p) == u.st.To && rootOwned(p) == nil
}

// kept: root has the programs of the version before for the way back.
func (u *upgrade) kept() bool {
	before := toolsDir + ".before"
	return deskkit.OwnToolsFolder(before, rootOwned) && releaseOf(filepath.Join(before, "deskboot")) == u.st.From
}

// toolsAt is where the folder of root's tools is when the folder above both, /opt, is behind a link. What
// a link in place of the folder itself leads to is somebody else's.
func toolsAt() string {
	up := filepath.Dir(filepath.Dir(toolsDir))
	return realPath(up) + strings.TrimPrefix(toolsDir, up)
}

func realPath(dir string) string {
	if at, err := filepath.EvalSymlinks(dir); err == nil {
		return at
	}
	return dir
}

// foreign is the folder of the tools that others than root can change, or a link; root sets that one aside.
func foreign() string {
	for _, dir := range []string{filepath.Dir(toolsDir), toolsDir} {
		if _, err := os.Lstat(dir); err == nil && !deskkit.OwnToolsFolder(dir, rootOwned) {
			return dir
		}
	}
	return ""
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
	dirs := u.oldFolders()
	for _, old := range u.st.Moved { // it was broken off, and what makes it one of them may be moved already
		if dir := filepath.Dir(old); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range dirs {
		var move []string
		for _, e := range ours {
			p := filepath.Join(dir, e.Name())
			if at, _ := os.Readlink(p); !e.IsDir() && at != filepath.Join(toolsDir, e.Name()) {
				move = append(move, e.Name())
			}
		}
		at := slices.IndexFunc(u.st.Moved, func(old string) bool { return filepath.Dir(old) == dir })
		if at < 0 {
			if !slices.ContainsFunc(move, func(name string) bool { return exists(filepath.Join(dir, name)) }) {
				continue
			}
			old := filepath.Join(dir, oldDir)
			for n := 2; exists(old); n++ { // an earlier upgrade left it, and its programs may be nowhere else
				old = filepath.Join(dir, fmt.Sprintf("%s%d", oldDir, n))
			}
			at, u.st.Moved = len(u.st.Moved), append(u.st.Moved, old)
			if err := u.save(); err != nil {
				return err
			}
		}
		old := u.st.Moved[at]
		if err := os.MkdirAll(old, 0o755); err != nil {
			u.st.Moved, u.stale = slices.Delete(u.st.Moved, at, at+1), append(u.stale, dir)
			continue
		}
		for _, name := range move {
			p, kept := filepath.Join(dir, name), exists(filepath.Join(old, name))
			if exists(p) == kept { // it was never here, or somebody put another one here since
				continue
			}
			if !kept {
				if err := os.Rename(p, filepath.Join(old, name)); err != nil {
					return err
				}
			}
			if _, err := newLinker().link(filepath.Join(toolsDir, name), p); err != nil {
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
	own, _ := filepath.EvalSymlinks(u.st.Old)
	for _, dir := range append(filepath.SplitList(os.Getenv("PATH")), u.st.Old) {
		dir, err := filepath.EvalSymlinks(dir)
		if err != nil || inCell(dir) || dir != own && u.belongs(dir) || !filepath.IsAbs(dir) || dir == toolsAt() || strings.HasPrefix(dir, realPath(releaseCache())) || slices.Contains(out, dir) {
			continue
		}
		if exists(filepath.Join(dir, "deskboot")) || exists(filepath.Join(dir, "statusgen")) || exists(filepath.Join(dir, "cellctl")) {
			out = append(out, dir)
		}
	}
	return out
}

// belongs: another cell's settings name dir as the folder of its tools.
func (u *upgrade) belongs(dir string) bool {
	for name := range u.otherCells() {
		tools := envWithFileForCursor(filepath.Join(u.c.Root, name, "cell.env"), nil).Get("DESK_TOOLS_BIN")
		if at, err := filepath.EvalSymlinks(tools); err == nil && at == dir {
			return true
		}
	}
	return false
}

// tellFolders names all that the upgrade and the way back write into, besides the project on the forge.
func (u *upgrade) tellFolders() {
	dirs := append([]string{u.c.Dir, u.c.Repo, filepath.Dir(u.rosterPath()), releaseCache()}, u.oldFolders()...)
	if u.c.Harness == "claude" || !u.back && !u.placed() && u.syncs() {
		dirs = append(dirs, u.config())
	}
	msg := "\n  " + filepath.Dir(toolsDir) + ", as root, and temporary files beside it"
	for i, dir := range dirs {
		if !slices.ContainsFunc(dirs[:i], func(in string) bool { return strings.HasPrefix(dir+"/", in+"/") }) {
			msg += "\n  " + dir
		}
	}
	say("It writes only into these folders and the ones for temporary files; the desks work where they always do:%s", msg)
}

// inCell: dir is a cell's folder or in one. The wrappers there are the cell's own, and `cellctl up` makes
// them anew for the tools of the day.
func inCell(dir string) bool {
	for ; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if exists(filepath.Join(dir, "cell.env")) {
			return true
		}
	}
	return false
}

// aback puts the old programs back.
func (u *upgrade) aback() error {
	for _, old := range u.st.Moved {
		olds, err := os.ReadDir(old)
		if errors.Is(err, os.ErrNotExist) { // nothing was moved yet, or it is back already
			continue
		} else if err != nil {
			return err
		}
		for _, e := range olds {
			if err := os.Rename(filepath.Join(old, e.Name()), filepath.Join(filepath.Dir(old), e.Name())); err != nil {
				return err
			}
		}
		if err := os.Remove(old); err != nil {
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
	if err := os.RemoveAll(filepath.Join(u.c.Dir, "shim")); err != nil { // the old wrappers
		return err
	}
	for _, kv := range u.settings {
		if err := u.put(filepath.Join(u.c.Dir, "cell.env"), kv[0], kv[0]+"="+kv[1]); err != nil {
			return err
		}
	}
	u.roster, u.models = "", ""
	u.lookRoster() // as the file is now
	if u.roster != "" {
		at := lineOf(u.roster, "ASSAY_ALLOWED_REPOS")
		if err := u.put(u.rosterPath(), "ASSAY_ALLOWED_REPOS", u.roster[at[0]:at[1]]); err != nil {
			return err
		}
	}
	if u.models != "" {
		return u.put(u.rosterPath(), "ASSAY_STRONG_MODELS", "ASSAY_STRONG_MODELS="+u.models)
	}
	return nil
}

func (u *upgrade) plugin() error { return u.pluginTo(u.st.To) }

func (u *upgrade) pluginTo(tag string) error {
	if u.c.Harness != "claude" {
		return nil
	}
	claude := func(args ...string) (string, error) {
		cmd := exec.Command("claude", append([]string{"plugin"}, args...)...)
		cmd.Dir, cmd.Env = u.c.Repo, append(os.Environ(), "CLAUDE_CONFIG_DIR="+u.config())
		out, err := u.apart(cmd)
		if killed(err) {
			err = fmt.Errorf("%w: %s", err, tooLittle)
		}
		if err != nil {
			err = fmt.Errorf("claude plugin %s: %w\n%s", strings.Join(args, " "), err, ending(out, 6))
		}
		return out, err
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
	if err = lost(err); err == error(noAnswer) {
		return err
	} else if err != nil {
		return plainf("The tools are at %s, but Claude Code did not take the plugin: %v\nType `cellctl upgrade` again to try it again.", tag, ending(err.Error(), 6))
	}
	return nil
}

// start brings the desks up with the new version, and asks its own check what the cell lacks.
func (u *upgrade) start() error {
	if err := u.up(toolsDir, u.st.To); err != nil {
		return err
	}
	if said, err := u.cellctl(toolsDir, "check", u.c.Name); err != nil {
		if u.missing = strings.Join(regexp.MustCompile(`(?m)^ +MISS .*$`).FindAllString(said, -1), "\n"); u.missing == "" {
			u.missing = ending(said, 8)
		}
	}
	return nil
}

// up starts the desks with the programs in bin, and looks which release they really got.
func (u *upgrade) up(bin, want string) error {
	refused := u.reopened()
	if refused {
		say("Some desks were opened while the upgrade held them back, so they do nothing. I close the desks and start them again.")
	}
	// An old `cellctl up` would open the desks that run a second time.
	if refused || want != u.st.To && u.atOldDesks() != "" && len(u.working()) > 0 {
		if err := u.rest(); err != nil {
			return err
		}
	}
	if r := u.c.lifecycleVerbs().liftOwnStops(knownRoles, upgradeOwner); r.Outcome != cellop.ActionOK {
		return plainf("The desks could not be let go again: %s", *r.Detail)
	}
	if _, err := u.outlast(); err != nil {
		return err
	}
	say("\nStarting the desks, one after the other.")
	done, watched := make(chan struct{}), make(chan []string, 1)
	go func() { watched <- u.watchStart(done) }()
	said, err := u.cellctl(bin, u.inCockpit("up", u.c.Name, "--no-attach")...)
	said = strings.ReplaceAll(said, u.c.unfinishedUpgrade(), "") // it is this one
	close(done)
	ran := <-watched
	failed := regexp.MustCompile(`(?m)^\[up\] (\S+ +failed .*)$`).FindAllStringSubmatch(said, -1)
	time.Sleep(upgradePoll / 10)
	alive := u.working()
	gone := slices.DeleteFunc(ran, func(role string) bool { return slices.Contains(alive, role) })
	if failed != nil || len(gone) > 0 {
		msg, look := "No desk runs:", ""
		if u.closed = len(alive) == 0; !u.closed {
			msg = "Not every desk runs, only " + listed(alive) + ". These do not:"
		}
		for _, f := range failed {
			msg += "\n  " + f[1]
			look, _, _ = strings.Cut(f[1], " ")
		}
		for _, role := range gone {
			if !strings.Contains(msg, "\n  "+role+" ") {
				msg += "\n  " + role + "  ended again right after its start"
			}
			look = role
		}
		return plainf("%s\nA window shows what the program in it said last. The one of %s: %s\nWhen that is mended, type `cellctl upgrade` again.", msg, look, u.c.windowOf(u.cockpit.Cockpit, look))
	}
	if u.closed = err != nil; err == nil {
		if got := releaseOf(filepath.Join(u.c.Dir, "shim", "deskboot")); got != want && got != "" && want != "" {
			return plainf("The desks were started with the tools of %s and not with those of %s. Close them with: cellctl down %s\nAnd please report it with these lines at https://github.com/medici-finance/assay/issues", got, want, u.c.Name)
		}
		return nil
	}
	return plainf("%s\nThe desks did not start; %s. Then type `cellctl upgrade` again.", ending(said, 8), whyNot(err))
}

func (u *upgrade) startOld() error {
	if live := u.working(); len(live) > 0 && len(u.st.Stopped) == 0 && !u.reopened() { // they were only paused
		if r := u.c.lifecycleVerbs().liftOwnStops(knownRoles, upgradeOwner); r.Outcome != cellop.ActionOK {
			return plainf("The desks could not be let go again: %s", *r.Detail)
		}
		u.absent = slices.DeleteFunc(u.c.upRoles(false), func(role string) bool { return slices.Contains(live, role) })
		return nil
	}
	return u.up(u.st.Old, u.st.From)
}

// held lists the roles that a pause of this upgrade holds back.
func (u *upgrade) held() ([]string, error) {
	l := &interimLifecycle{c: u.c}
	rec, err := l.readPauseRecord()
	var held []string
	for _, f := range rec.Flags {
		for _, role := range knownRoles {
			if f.By == upgradeOwner && f.Path == l.pauseFlag(role) && exists(f.Path) {
				held = append(held, role)
			}
		}
	}
	return held, err
}

// know notes, right before the pause, the desks that it finds. One that cannot be read is not noted, so
// it counts as opened later.
func (u *upgrade) know(roles []string) error {
	held, _ := u.held()
	roles = slices.DeleteFunc(slices.Clone(roles), func(role string) bool { return slices.Contains(held, role) })
	if len(roles) == 0 {
		return nil
	}
	desks, _ := u.c.desks()
	for _, role := range roles {
		u.st.Known = append(u.st.Known, desks[role]...)
	}
	return u.save()
}

// reopened: a desk was opened while a pause of this upgrade held it back. Such a desk was refused at its
// start and stands still, also when the pause is lifted. What cannot be read counts as one.
func (u *upgrade) reopened() bool {
	held, err := u.held()
	if err != nil || len(held) == 0 {
		return err != nil
	}
	desks, err := u.c.desks()
	if err != nil {
		return true
	}
	return slices.ContainsFunc(held, func(role string) bool {
		return slices.ContainsFunc(desks[role], func(desk string) bool { return !slices.Contains(u.st.Known, desk) })
	})
}

// desksRun says of the desks what is so. Those that did not run when the pause was lifted are named.
func (u *upgrade) desksRun() string {
	if len(u.absent) == 0 {
		return "its desks run."
	}
	name := bashQuote(u.c.Name)
	start := "cellctl up " + name
	if u.atOldDesks() != "" {
		start = "cellctl down " + name + " && " + start
	}
	return "its desks run, but not " + listed(u.absent) + ". To start what is missing: " + start
}

// asBefore ends an upgrade of which nothing is merged or exchanged.
func (u *upgrade) asBefore() error {
	if err := u.startOld(); err != nil {
		return err
	}
	return u.end(os.Remove)
}

func (u *upgrade) lastPath() string { return filepath.Join(u.dir, "last.json") }

// end lets go of the state, by removing or renaming it. That comes last: as long as the state is there,
// the same command goes on from here.
func (u *upgrade) end(state func(path string) error) error {
	if err := u.sweep(); err != nil {
		return err
	}
	saving()
	defer saving()
	return state(u.statePath())
}

// sweep removes what can be made again.
func (u *upgrade) sweep() error {
	_, _ = sh(u.c.Repo, "git", "worktree", "remove", "--force", filepath.Join(u.dir, "repo"))
	var err error
	for _, name := range []string{"repo", "pins", "back.patch", "cells"} {
		err = errors.Join(err, os.RemoveAll(filepath.Join(u.dir, name)))
	}
	return err
}

// tidy ends the upgrade. What the way back needs stays.
func (u *upgrade) tidy() error {
	say("\nAssay %s is running. The desks need a moment to boot; to look at them: cellctl up %s", u.st.To, u.c.Name)
	if left := regexp.MustCompile(`(?m)^ +MISS +desk(d|cli) .*\n?`).ReplaceAllString(u.missing, ""); left != u.missing {
		u.missing = strings.TrimSuffix(left, "\n")
		say("`cellctl check` misses deskd. That is a read service of the console, no part of a release, and the desks work without it. There is nothing to do; DESKD=0 in %s says that this cell has none.", filepath.Join(u.c.Dir, "cell.env"))
	}
	if u.missing != "" {
		say("But the cell lacks something, so not every desk may do all its work:\n%s", u.missing)
	}
	if u.behind {
		say("Your checkout %s is still at the old main, because there is work of yours in it. When that is done: git -C %s pull", u.c.Repo, bashQuote(u.c.Repo))
	}
	for _, dir := range u.stale {
		say("Your shell still finds the old programs in %s. This replaces them: sudo ln -sf %s/* %s/", dir, toolsDir, bashQuote(dir))
	}
	path := filepath.SplitList(os.Getenv("PATH"))
	if i := slices.IndexFunc(path, func(dir string) bool { return exists(filepath.Join(dir, "cellctl")) }); i >= 0 {
		at := filepath.Dir(realPath(filepath.Join(path[i], "cellctl"))) // with the links that were put there
		if at != toolsAt() && (inCell(at) && !strings.HasPrefix(at, realPath(u.c.Dir)+"/") || u.belongs(at)) {
			say("Your shell finds the cellctl in %s first. That folder belongs to another cell, so I left it as it is.", path[i])
		}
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
	u.tellClosed()
	if slices.ContainsFunc(u.st.Lines, func(l wrote) bool { return l.File == u.rosterPath() }) {
		say("One thing can wait: the checks on the forge have their own copy of the settings. Until it is new too, they count briefs with a risk as not verified.\n%s", u.copyHint())
	}
	u.tellLeft()
	if lostWithThePod() {
		say("This pod has its tools from an image, so they are the old ones again when the pod is made anew. This line in its Dockerfile keeps the new ones:\n%s", u.imageLine())
	}
	return errors.Join(os.RemoveAll(filepath.Join(releaseCache(), u.st.To)), u.end(u.asLast))
}

// asLast keeps the state for the way back.
func (u *upgrade) asLast(state string) error { return os.Rename(state, u.lastPath()) }

func (u *upgrade) copyHint() string {
	web := u.webBase()
	if u.c.Forge == "gitlab" {
		return fmt.Sprintf("Open %s/-/settings/ci_cd > Variables > STATUSGEN_ROSTER_ENV and put in the text of %s", web, u.rosterPath())
	}
	msg := fmt.Sprintf("Open %s/settings/variables/actions and set:", web)
	for _, l := range u.st.Lines {
		if l.File == u.rosterPath() {
			msg += "\n  " + strings.TrimSpace(l.Now)
		}
	}
	return msg
}

func (u *upgrade) webBase() string {
	host, slug := origin(u.c.Repo)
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
	u.asked = u.st.Back
	var pr *deskkit.PullRequest
	var f deskkit.Forge
	look := func() (err error) { // the person may merge it at any moment, and then the way back is another one
		was := pr
		if pr, err = f.GetPullRequest(u.repo(), u.st.Number); err == nil && was != nil && pr.Merged != was.Merged {
			return plain("The request was merged just now. Nothing else was changed. Type the same command again.")
		}
		return err
	}
	if (u.st.Number != 0 || u.st.Opened) && !u.st.Back {
		var err error
		if f, err = forgeFor(u.repo(), "worker"); err == nil && u.st.Number == 0 { // it was broken off right then
			var there *deskkit.PullRequest
			if there, err = f.OpenChangeForBranch(u.repo(), u.branch()); err == nil {
				var mine bool
				if mine, err = u.mine(f, there); mine {
					u.st.Number, u.st.URL = there.Number, there.URL
				}
			}
		}
		if err == nil && u.st.Number != 0 {
			err = look()
		}
		if err != nil {
			return plainf("The forge does not say how the request of the upgrade stands: %s\nNothing was changed. Type the same command again.", ending(err.Error(), 1))
		}
	}
	exchange := func() bool {
		return u.st.Old == toolsDir && releaseOf(filepath.Join(toolsDir, "deskboot")) != u.st.From
	}
	if exchange() && !u.kept() {
		return plainf("This upgrade can't be undone with --back: root keeps only programs that were its own, and there are none of %s in %s.before. Nothing was changed.", orWord(u.st.From, "the version before"), toolsDir)
	}
	shared := func() bool { return exchange() || len(u.st.Moved) > 0 } // the folders of the old programs too
	if !u.st.Back {
		merged := len(u.st.Changes)
		if pr != nil && pr.Merged {
			merged++
		}
		u.st.Early = merged == 0 && !shared() && len(u.st.Lines) == 0
	}
	if u.st.Early && !u.st.Back {
		say("Nothing is merged or exchanged yet, so this only withdraws the upgrade to %s, and the desks take new work again.", u.st.To)
		if !u.yes() {
			return plain("Nothing was changed.")
		}
	} else if !u.st.Back {
		say("Assay %s -> %s. I put back the tools, the plugin and the settings of before.", u.st.To, orWord(u.st.From, "the version before"))
		if len(u.st.Changes) > 0 {
			say("If the request of the upgrade is merged already, I open one that takes it back, and you merge it. What the desks recorded in the briefs since that merge, such as results of checks, goes with it, because %s cannot read it: those checks have to run again.", orWord(u.st.From, "the old version"))
		}
		u.tellFolders()
		u.lookEnded()
		if err := u.onlyYou(); err != nil {
			return err
		}
		if !u.yes() {
			return plain("Nothing was changed.")
		}
	}
	if pr != nil {
		if err := look(); err != nil {
			return err
		}
		if !pr.Merged {
			if !u.st.Opened && pr.State != "closed" {
				say("%s stays open, because this upgrade did not open it. Another cell of the project may wait for it.", u.st.URL)
			} else if pr.State != "closed" {
				failed := f.CloseIssueTyped(u.repo(), u.st.Number, deskkit.TargetChange, "")
				if err := look(); err != nil {
					return err
				} else if failed != nil {
					return plainf("The forge did not let me close %s: %s\nClose it in the browser, then type `cellctl upgrade --back` again.", u.st.URL, ending(failed.Error(), 1))
				}
				say("Closed %s; it was not merged.", u.st.URL)
			}
		} else {
			u.keep(pr)
		}
		u.st.Number, u.st.URL, u.st.Opened = 0, "", false
	}
	u.st.Back, u.agreed = true, true
	if err := u.save(); err != nil {
		return err
	}
	if u.st.Early {
		if err := u.asBefore(); err != nil {
			return err
		}
		say("\nThe upgrade is withdrawn. The cell stays at Assay %s, and %s %s", orWord(u.st.From, "the version it has"), u.desksRun(), u.atOldDesks())
		return nil
	}
	if err := u.readMain(); err != nil {
		return err
	}
	switch {
	case u.placed():
		u.programs = toolsDir
	default:
		u.ownPrograms()
	}
	if shared() {
		if err := u.others(); err != nil {
			return err
		}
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
			return u.stay("The request was closed.")
		}
		if err := errors.Join(u.readMain(), u.follow()); err != nil {
			return err
		}
	}
	say("\nNow the old programs come back, and they may not know how to go on with this. If it is broken off from here on, paste this line:\n%s%s --back", pasted, named)
	if err := u.still(shared()); err != nil {
		return err
	}
	if exchange() {
		if err := u.asRoot("--pinned", u.c.Repo, "--assets", u.dir, "--back"); err != nil {
			return err
		}
		if now := releaseOf(filepath.Join(toolsDir, "deskboot")); now != u.st.From {
			return plainf("The tools in %s say that they are %s and not %s, so the desks are not started. Please report it at %s", toolsDir, orWord(now, "of no release"), orWord(u.st.From, "the ones of before"), reportAt)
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
	if u.jobsBack != "" {
		say("Somebody changed the same lines of %s in %s since the upgrade, so I left that file as it is. For %s it has to change like this:\n%s", jobFile, u.slug(), u.st.From, u.jobsBack)
	}
	say("\nAssay %s is back, and its desks are starting. %s", orWord(u.st.From, "as before"), orWord(u.atOldDesks(), "To look at them: cellctl up "+u.c.Name))
	u.tellClosed()
	if strings.Contains(string(u.pins), "assay "+u.st.To+"\n") {
		say("The main branch of %s still pins %s, because it was not this upgrade that changed it. As long as it does, `cellctl upgrade` goes there again.", u.slug(), u.st.To)
	}
	return errors.Join(os.RemoveAll(u.lastPath()), u.end(os.Remove))
}

// stay ends a way back that did not work out: forwards is open again, and what is new runs.
func (u *upgrade) stay(why string) error {
	u.st.Back, u.st.Number, u.st.URL, u.st.Opened = false, 0, "", false
	if err := u.save(); err != nil {
		return err
	}
	if releaseOf(filepath.Join(toolsDir, "deskboot")) != u.st.To {
		return plainf("%s\nThe cell is between two versions. Type `cellctl upgrade` to go forward to %s.", why, u.st.To)
	}
	if err := u.up(toolsDir, u.st.To); err != nil {
		return err
	}
	if err := u.end(u.asLast); err != nil {
		return err
	}
	return plainf("%s\nThe cell stays at %s, and its desks run.", why, u.st.To)
}

// yes asks the one question, right after what it also is about: the desks that are gone.
func (u *upgrade) yes() bool {
	u.tellEnded()
	u.tellLeftovers()
	fmt.Print("Go on? [y/N] ")
	a, _ := readLine()
	a = strings.ToLower(strings.TrimSpace(a))
	if u.asked = a == "y" || a == "yes"; u.asked {
		for _, l := range u.left {
			u.st.Ends = append(u.st.Ends, l.key())
		}
	}
	return u.asked
}

var unmerged = regexp.MustCompile(`(?m)^U (.+)$`)

// undo makes a commit on main without what the merged requests of the upgrade changed.
func (u *upgrade) undo() (string, error) {
	wt := filepath.Join(u.dir, "repo")
	if err := u.checkout(wt); err != nil {
		return "", err
	}
	for i := len(u.st.Changes) - 1; i >= 0; i-- {
		base, commit := u.st.Changes[i][0], u.st.Changes[i][1]
		// Records that came later are of no use to the old version, and stand in the way.
		if had, err := filesAt(wt, base); err != nil {
			return "", err
		} else if inTables(had) {
			if _, err := sh(wt, "git", "rm", "-r", "-q", "--ignore-unmatch", "--", ":(glob)docs/streams/**/records/**"); err != nil {
				return "", err
			}
			if err := u.commit(wt, "Remove the records"); err != nil {
				return "", err
			}
		}
		if err := u.jobBack(wt, commit, base); err != nil {
			return "", err
		}
		patch := filepath.Join(u.dir, "back.patch")
		if _, err := sh(wt, "git", "diff", "--binary", "--full-index", "--output="+patch, commit, base, "--", ".", ":(exclude,glob)docs/streams/**/records/**", ":(exclude)"+jobFile); err != nil {
			return "", err
		}
		if fi, err := os.Stat(patch); err != nil {
			return "", err
		} else if fi.Size() == 0 {
			// the job file alone
		} else if out, err := sh(wt, "git", "apply", "--index", "--3way", patch); err != nil {
			var files []string
			for _, m := range unmerged.FindAllStringSubmatch(out, -1) {
				files = append(files, m[1])
			}
			return "", u.stay("These files were changed since the upgrade, and I cannot take it back in them:\n  " + strings.Join(files, "\n  ") + "\nTake that later change back on main with a request of your own, then type `cellctl upgrade --back` again.")
		}
		if err := u.commit(wt, "Go back to Assay "+u.st.From); err != nil {
			return "", err
		}
	}
	head, err := commitAt(wt, "HEAD")
	if err != nil || same(wt, head, u.main) {
		return "", err
	}
	return head, nil
}

// put writes one line of a settings file, and keeps the one that it takes the place of.
func (u *upgrade) put(file, key, now string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	fi, err := os.Stat(file)
	if err != nil {
		return err
	}
	text, was := string(raw), ""
	if at := lineOf(text, key); at != nil {
		was, text = text[at[0]:at[1]], text[:at[0]]+now+text[at[1]:]
	} else {
		text = strings.TrimRight(text, "\n") + "\n" + now + "\n"
	}
	if was == now {
		return nil
	}
	i := slices.IndexFunc(u.st.Lines, func(l wrote) bool { return l.File == file && l.Key == key })
	if i < 0 {
		i, u.st.Lines = len(u.st.Lines), append(u.st.Lines, wrote{File: file, Key: key, Was: was})
	} else if was != u.st.Lines[i].Now {
		u.st.Lines[i].Was = was
	}
	u.st.Lines[i].Now = now
	if err := u.save(); err != nil {
		return err
	}
	return writeFileAtomic(file, []byte(text), fi.Mode().Perm())
}

// restore puts back the lines that the upgrade wrote, where they are still as it wrote them. The
// wrappers of the tools go; the old version makes its own when it starts.
func (u *upgrade) restore() error {
	var kept []string
	for _, l := range u.st.Lines {
		raw, err := os.ReadFile(l.File)
		if err != nil {
			return err
		}
		fi, err := os.Stat(l.File)
		if err != nil {
			return err
		}
		text, have := string(raw), ""
		at := lineOf(text, l.Key)
		if at != nil {
			have = text[at[0]:at[1]]
		}
		if have == l.Was {
			continue
		} else if have != l.Now {
			kept = append(kept, l.Key+" in "+l.File)
			continue
		}
		after := text[at[1]:]
		if l.Was == "" {
			after = strings.TrimPrefix(after, "\n")
		}
		if err := writeFileAtomic(l.File, []byte(text[:at[0]]+l.Was+after), fi.Mode().Perm()); err != nil {
			return err
		}
	}
	if len(kept) > 0 {
		say("These settings were changed after the upgrade, so I leave them as they are now: %s", strings.Join(kept, ", "))
	}
	return os.RemoveAll(filepath.Join(u.c.Dir, "shim"))
}
