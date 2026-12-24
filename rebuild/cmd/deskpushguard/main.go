// deskpushguard is the git pre-push hook: it refuses a push to a finished pull request, of commits taken from
// another branch, of a colliding register id, or of text that must not leave this machine.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const usage = `deskpushguard — git pre-push hook: refuse push to MERGED/CLOSED PR branch
usage: deskpushguard <remote-name> <remote-url>   (hook invocation; stdin carries the ref lines)
       deskpushguard hook-install [--dir <githooks-dir>] [--force]
                                     write the platform-correct pre-push shim(s) into <dir>
                                     (default .githooks) -- sh on unix; pre-push + pre-push.cmd
                                     on windows. Both shims resolve the deskpushguard binary
                                     from PATH -- no absolute install-location literal.
`

func main() {
	kit.Main(kit.Command{Name: "deskpushguard", NoStartup: true, NoGuard: true, Run: run})
}

func run(args []string) error {
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	switch first {
	case "--version", "-version":
		fmt.Println(kit.VersionLine("deskpushguard"))
		return nil
	case "-h", "--help", "help":
		fmt.Fprint(os.Stderr, usage)
		return nil
	case "hook-install":
		return hookInstall(args[1:])
	}
	kit.WarnIfUnpinned(os.Stderr)
	refs := readRefs()
	if len(refs) == 0 {
		return nil
	}
	if os.Getenv("DESKPUSHGUARD_OFF") == "1" {
		var names []string
		for _, r := range refs {
			say("DESKPUSHGUARD_OFF=1 — skipping guard for branch %s", r.branch)
			names = append(names, r.branch)
		}
		audit(kit.ResultOK, "override skip: branches="+strings.Join(names, ","))
		return nil
	}
	g := &guard{remote: strings.TrimSpace(first), shown: strings.TrimSpace(first), refs: refs}
	if g.shown == "" {
		g.shown = "<remote>"
	}
	url := ""
	if len(args) > 1 {
		url = args[1]
	}
	top, err := kit.Toplevel("")
	if err == nil {
		g.repo, err = git.Open(top)
	}
	g.openErr = err
	for _, r := range refs {
		g.registerIDs(r)
	}
	repo := g.finishedPRs(url)
	for _, r := range refs {
		g.commits(r)
	}
	g.outbound(repo)
	return g.verdict()
}

func say(format string, a ...any) { fmt.Fprintf(os.Stderr, "deskpushguard: "+format+"\n", a...) }

func audit(result, detail string) {
	if err := kit.Log(kit.Entry{Tool: "deskpushguard", Verb: "pre-push", Result: result, Detail: detail}); err != nil {
		say("audit log error: %v", err)
	}
}

// pushed is one ref of the push: the branch it goes to and the commit it carries.
type pushed struct{ branch, sha string }

// readRefs reads git's lines: <local ref> <local id> <remote ref> <remote id>.
func readRefs() (refs []pushed) {
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		if len(f) < 2 {
			continue
		}
		name := f[0]
		if len(f) > 2 {
			name = f[2]
		}
		branch, ok := strings.CutPrefix(name, "refs/heads/")
		if !ok {
			branch = filepath.Base(name)
		}
		if branch != "." && branch != "/" && branch != "" && branch != "HEAD" {
			refs = append(refs, pushed{branch, f[1]})
		}
	}
	return refs
}

// findings of one kind: a line for the terminal and a part of the audit entry for each.
type findings struct{ said, logged []string }

func (f *findings) add(said, logged string) {
	f.said, f.logged = append(f.said, "refusing: "+said), append(f.logged, logged)
}

type guard struct {
	remote, shown string // the remote's name, and how messages write it
	refs          []pushed
	repo          *git.Repo
	openErr       error
	ancestors     map[string]map[string]bool

	unchecked                                           findings
	text, finished, foreign, stray, masquerade, claimed findings
}

func (g *guard) verdict() error {
	for _, line := range g.unchecked.said {
		say("COULD-NOT-CHECK the base of %s. This is NOT a clean bill of health — the base was never verified. Allowing the push "+
			"(fail-open, brief-10); re-check by hand with `git log refs/remotes/%s/main..HEAD`.", line, g.shown)
	}
	if len(g.unchecked.said) > 0 {
		audit(kit.ResultUnwritten, "base NOT verified (could-not-check), push allowed fail-open: "+strings.Join(g.unchecked.said, "; "))
	}
	refused := false
	for _, f := range []findings{g.text, g.finished, g.foreign, g.stray, g.masquerade, g.claimed} {
		for _, line := range f.said {
			fmt.Fprintln(os.Stderr, line)
			refused = true
		}
	}
	if !refused {
		return nil
	}
	for _, e := range []struct {
		what  string
		parts []string
	}{
		{"push to merged/closed PR branch", g.finished.logged},
		{"push carrying foreign/laundered commits", append(append(g.foreign.logged, g.masquerade.logged...), g.stray.logged...)},
		{"push introducing colliding register id", g.claimed.logged},
	} {
		if len(e.parts) > 0 {
			audit(kit.ResultRefused, "refused "+e.what+": "+strings.Join(e.parts, ", "))
		}
	}
	return kit.Exit(kit.ExitRefused)
}

func (g *guard) cannotCheck(branch, format string, a ...any) {
	g.unchecked.said = append(g.unchecked.said, branch+": "+fmt.Sprintf(format, a...))
}

// finishedPRs refuses a branch whose pull request is merged or closed. It returns the repository, or "" when unknown.
func (g *guard) finishedPRs(url string) string {
	repo, err := g.repoName(url)
	if err != nil {
		say("cannot derive repo from remote %q: %v — skipping PR-state check (fail-open)", forge.RedactUserinfo(url), err)
		return ""
	}
	var failed []string
	for _, r := range g.refs {
		state, number, err := pullRequest(repo, r.branch)
		switch {
		case err != nil:
			say("LOOKUP-FAILED for %s: the merged/closed PR-state check did NOT run (%v). "+
				"This is NOT a pass. Allowing the push for now (fail-open); check by hand with "+
				"`gh pr list --repo %s --head %s --state all`.", r.branch, err, repo, r.branch)
			failed = append(failed, fmt.Sprintf("%s: %v", r.branch, err))
		case state == "MERGED" || state == "CLOSED":
			g.finished.add(fmt.Sprintf("PR #%d for %s is %s — a merged/closed PR is DONE; open a NEW branch for follow-up.", number, r.branch, state),
				fmt.Sprintf("%s=#%d/%s", r.branch, number, state))
		}
	}
	if len(failed) > 0 {
		audit(kit.ResultUnwritten, "PR lookup failed (could-not-check), merged/closed check did not run, push allowed fail-open: "+
			strings.Join(failed, "; "))
	}
	return repo
}

func (g *guard) repoName(url string) (string, error) {
	if url == "" {
		if g.remote == "" {
			return "", errors.New("the hook was given neither a remote name nor a remote URL")
		}
		err := g.openErr
		if err == nil {
			url, err = forge.SlugURL(g.repo, g.remote, false)
		}
		if err != nil {
			return "", fmt.Errorf("cannot get %s URL: %w", g.remote, err)
		}
		url = strings.TrimSpace(url)
	}
	scheme, rest, _ := strings.Cut(url, "://")
	sep := "/"
	switch {
	case strings.HasPrefix(url, "git@"):
		rest, sep = url, ":"
	case scheme == "ssh":
		if _, after, ok := strings.Cut(rest, "@"); ok {
			rest = after
		}
	case scheme != "https" && scheme != "http":
		rest = ""
	}
	if _, path, ok := strings.Cut(rest, sep); ok {
		return strings.TrimSuffix(path, ".git"), nil
	}
	return "", fmt.Errorf("cannot parse repo from URL: %s", forge.RedactUserinfo(url))
}

// pullRequest asks gh, which a git hook can count on more than on a role's token. No state means no pull request.
func pullRequest(repo, branch string) (state string, number int, err error) {
	if fake := os.Getenv("DESKPUSHGUARD_FAKE_STATE"); fake == "NONE" {
		return "", 0, nil
	} else if fake != "" {
		return fake, 42, nil
	}
	cmd := exec.Command("gh", "pr", "view", branch, "--repo", repo, "--json", "state,number")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	out := strings.TrimSpace(stdout.String())
	if err != nil {
		if strings.Contains(stderr.String()+"\n"+out, "no pull requests found") {
			return "", 0, nil
		}
		return "", 0, fmt.Errorf("gh pr view: %w (stderr: %s)", err, strings.TrimSpace(stderr.String()))
	}
	var pr struct {
		State  string `json:"state"`
		Number int    `json:"number"`
	}
	if out == "" {
		return "", 0, errors.New("gh pr view: empty answer")
	}
	if err := json.Unmarshal([]byte(out), &pr); err != nil {
		return "", 0, fmt.Errorf("gh pr view: unparseable answer: %w", err)
	}
	if pr.State == "" {
		return "", 0, errors.New("gh pr view: answer names no PR state")
	}
	if pr.Number == 0 && pr.State != "MERGED" && pr.State != "CLOSED" {
		return "", 0, errors.New("gh pr view: answer names no PR number")
	}
	return pr.State, pr.Number, nil
}

// outbound runs the check every text that leaves this machine passes.
func (g *guard) outbound(repo string) {
	scan.SetNoticeWriter(os.Stderr)
	_, badReason := scan.PushGuardContext("deskpushguard", "pre-push")
	role, _, _ := cred.SessionRole("deskpushguard")
	base := "refs/remotes/" + g.remote + "/main"
	for _, r := range g.refs {
		if badReason != nil {
			g.text.add(r.branch+": "+scan.EnvOverride+" is set but not a usable override reason: "+badReason.Error(), r.branch)
			continue
		}
		if strings.Trim(r.sha, "0") == "" {
			continue // a deletion publishes nothing
		}
		err := scan.CheckPush(scan.Push{Repo: repo, Base: base, Head: r.sha, Branch: r.branch, Role: role})
		if kit.IsRefused(err) {
			g.text.add(r.branch+": "+err.Error(), r.branch)
		} else if err != nil {
			g.cannotCheck(r.branch, "the outbound-write check could not read the pushed range against %s (%v)", base, err)
		}
	}
	if len(g.text.logged) > 0 {
		audit(kit.ResultRefused, "refused push: the outbound-write check refused "+strings.Join(g.text.logged, ", "))
	}
}
