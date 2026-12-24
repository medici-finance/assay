package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

// checkout is the worktree a verb runs in.
type checkout struct {
	dir      string
	git      *git.Repo
	repo     string
	branch   string // "" on a detached HEAD
	head     string
	origin   string // the URL git fetches from
	mainRef  string // the remote-tracking ref of the default branch
	mainName string
}

const tracking = "refs/remotes/origin/"

func isMain(branch string) bool { return branch == "main" || branch == "master" }

func short(sha string) string { return sha[:min(8, len(sha))] }

// run runs git in the worktree.
func (c checkout) run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = c.dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("git %s: %w (%s)", forge.RedactArgs(args), err, forge.RedactUserinfo(kit.StripControl(strings.TrimSpace(errb.String()))))
	}
	return strings.TrimSpace(out.String()), err
}

func nonBlankLines(out string) (lines []string) {
	for l := range strings.SplitSeq(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func (a *act) enter() (err error) {
	if a.dir, err = os.Getwd(); err != nil {
		return kit.Unverifiable("cannot resolve working directory", err)
	}
	return nil
}

// preflight reads the worktree and refuses one that cannot publish. base is the branch to be ahead of, the default
// when empty. detached is the failure for a detached HEAD, which is allowed when it is empty.
func (a *act) preflight(base, detached string, ahead bool) (err error) {
	if a.git, err = git.Open(a.dir); err != nil || !a.git.InsideWorkTree() {
		return kit.Unverifiable("not inside a git worktree", err)
	}
	if a.branch, err = a.git.Branch(); err != nil {
		return kit.Unverifiable("cannot resolve current branch", err)
	}
	if a.branch == "HEAD" {
		a.branch = ""
	}
	if a.branch == "" && detached != "" {
		return kit.Unverifiable(detached, nil)
	}
	if isMain(a.branch) {
		return kit.Refused("refused: on the default branch (" + a.branch + ") — deskpr only pushes feature branches")
	}
	if a.mainRef, err = a.git.SymbolicTarget(tracking + "HEAD"); err != nil {
		return kit.Unverifiable("cannot read origin/HEAD (default branch unverifiable) — run `git remote set-head origin --auto`", err)
	}
	var ok bool
	if a.mainName, ok = strings.CutPrefix(a.mainRef, tracking); !ok || a.mainName == "" {
		return kit.Unverifiable("origin/HEAD resolved to an unexpected target: "+a.mainRef, nil)
	}
	if a.branch == a.mainName {
		return kit.Refused("refused: on the default branch (" + a.branch + ")")
	}
	if a.origin, err = a.fetchURL(); err != nil {
		return err
	}
	if a.repo, err = forge.RemoteSlug(a.origin); err != nil {
		return kit.Unverifiable("cannot parse origin repo", err)
	}
	if !kit.IsAllowedRepo(a.repo) {
		return kit.Refused("refused: origin " + a.repo + " is not in the desk-tools repo set")
	}
	switch staged, err := a.git.Staged(); {
	case errors.Is(err, git.ErrObjectsMissing):
		return kit.Unverifiable("cannot check staged changes: part of this checkout's object store is unreadable — "+
			"if it borrows objects from another repository (`git clone --shared`/`--reference`), "+
			"materialise them with `git repack -a` in this checkout, or use a full clone", err)
	case err != nil:
		return kit.Unverifiable("cannot check staged changes", err)
	case staged:
		return kit.Refused("refused: staged-but-uncommitted changes — commit them first")
	}
	from := a.mainRef
	if base != "" {
		from = tracking + base
	}
	if !a.git.HasCommit(from) {
		return kit.Unverifiable("base ref "+from+" does not resolve — fetch the base branch (`git fetch origin`) first", nil)
	}
	if ahead {
		n, err := a.git.AheadCount(from, "HEAD")
		if err != nil {
			return kit.Unverifiable("cannot count commits ahead of "+from, err)
		}
		if n == 0 {
			return kit.Refused("refused: branch has no commits ahead of " + from)
		}
	}
	if a.head, err = a.git.Resolve("HEAD"); err != nil {
		return kit.Unverifiable("cannot resolve HEAD sha", err)
	}
	a.row.Repo, a.row.HeadSHA = a.repo, &a.head
	return nil
}

func (c checkout) fetchURL() (string, error) {
	out, err := c.run("remote", "get-url", "--all", "origin")
	if err != nil {
		return "", kit.Unverifiable("cannot resolve origin's URL as git does (`git remote get-url --all origin`)", err)
	}
	urls := nonBlankLines(out)
	switch len(urls) {
	case 0:
		return "", kit.Unverifiable("git resolved no URL for origin", nil)
	case 1:
		return urls[0], nil
	}
	msg := fmt.Sprintf("refused: origin resolves to %d fetch URLs (a multi-valued remote.origin.url list), "+
		"so no single URL names the repo this PR belongs to — set exactly one:\n", len(urls))
	for i, u := range urls {
		msg += fmt.Sprintf("  %d. %s\n", i+1, forge.RedactUserinfo(u))
	}
	return "", kit.Refused(strings.TrimRight(msg+c.urlSources(), "\n"))
}

const isHTTPS = "https"

// urlKind says what git would do with a push URL.
func urlKind(raw string) string {
	const (
		local  = "a local repository (no forge, no credential)"
		ssh    = "an SSH transport — authenticates with this machine's SSH agent key, not the App's credential"
		notURL = "not an absolute URL or path (a disabled-push sentinel, a relative path, or a typo); git " +
			"would fail late with \"does not appear to be a git repository\""
	)
	u := strings.TrimSpace(raw)
	if i := strings.Index(u, "::"); i > 0 && !strings.Contains(u[:i], "/") {
		return "a remote-helper transport (<transport>::<address>) — refused"
	}
	if scheme, _, ok := strings.Cut(u, "://"); ok {
		switch strings.ToLower(scheme) {
		case "https":
			if urlHost(u) == "" {
				return notURL
			}
			return isHTTPS
		case "http":
			return "cleartext http — refused"
		case "file":
			return local
		case "ssh", "git+ssh", "ssh+git":
			return ssh
		}
		return "a transport deskpr does not push over"
	}
	if filepath.IsAbs(u) || strings.HasPrefix(u, "/") {
		return local
	}
	host, _, ok := strings.Cut(u, ":")
	switch {
	case !ok || host == "" || strings.Contains(host, "/"):
		return notURL
	case len(host) == 1 && runtime.GOOS == "windows":
		return local
	}
	return ssh
}

func urlHost(u string) string {
	_, rest, _ := strings.Cut(u, "://")
	rest, _, _ = strings.Cut(rest, "/")
	rest = rest[strings.LastIndexByte(rest, '@')+1:]
	if strings.HasPrefix(rest, "[") {
		return strings.ToLower(rest[:strings.IndexByte(rest, ']')+1])
	}
	if port := strings.LastIndexByte(rest, ':'); port >= 0 {
		rest = rest[:port]
	}
	return strings.ToLower(rest)
}

// checkDestination refuses unless a push to origin goes to one https URL of the same repository.
func (a *act) checkDestination() error {
	verb := a.row.Verb
	out, err := a.run("remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("deskpr %s: cannot resolve where `git push origin` would push (`git remote get-url --push --all "+
			"origin` failed), so the push destination cannot be established", verb), err)
	}
	dests := nonBlankLines(out)
	if len(dests) == 0 {
		return kit.Unverifiable(fmt.Sprintf(
			"deskpr %s: git resolved no push URL for origin, so the push destination cannot be established", verb), nil)
	}
	reason := ""
	if len(dests) > 1 {
		reason = fmt.Sprintf("git resolves origin's push URL list to %d values, and `git push` pushes to EVERY "+
			"one of them — deskpr pushes to exactly one", len(dests))
	} else if urlKind(dests[0]) != isHTTPS {
		reason = "the one push destination git resolves is not an https URL"
	} else if slug, err := forge.RemoteSlug(dests[0]); err != nil {
		reason = "the push destination does not parse to an owner/repo (" + err.Error() + ")"
	} else if slug != a.repo {
		reason = fmt.Sprintf("the push destination names %s, but origin's fetch URL names %s — deskpr pushes "+
			"only to the repo the origin gate decided on", slug, a.repo)
	} else {
		return nil
	}
	msg := fmt.Sprintf("refused: deskpr %s will not push: %s. deskpr pushes only as a role App, so git's "+
		"resolved push URL list for origin must be exactly one https URL naming %s.\n  git would push to:\n", verb, reason, a.repo)
	for i, d := range dests {
		msg += fmt.Sprintf("    %d. %s — %s\n", i+1, forge.RedactUserinfo(d), urlKind(d))
	}
	return kit.Refused(strings.TrimRight(msg+a.urlSources()+a.pushRemedy(), "\n"))
}

// urlSources lists the settings that decide origin's URLs, and where each is made.
func (c checkout) urlSources() string {
	out, err := c.run("config", "--show-scope", "--show-origin", "--get-regexp", `^remote\.origin\.(push)?url$|^url\..*\.(push)?insteadof$`)
	if err != nil && out == "" {
		return "  where git reads it from: COULD NOT BE READ (" + forge.RedactUserinfo(kit.StripControl(err.Error())) + ")\n"
	}
	msg := "  where git reads it from (scope, key = value, file):\n"
	for line := range strings.SplitSeq(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			msg += "    " + forge.RedactUserinfo(kit.StripControl(line)) + "\n"
			continue
		}
		key, val, _ := strings.Cut(f[2], " ")
		shown := forge.RedactUserinfo(val)
		if val == "" {
			shown = "(empty — resets the list inherited from the scopes above)"
		}
		msg += fmt.Sprintf("    %-8s %s = %s   (%s)\n", f[0], forge.RedactConfigKey(key), shown, f[1])
	}
	return msg
}

func (c checkout) pushRemedy() string {
	target, enable := c.suggestURL(), ""
	if v, err := c.run("config", "--bool", "--get", "extensions.worktreeConfig"); err != nil || v != "true" {
		enable = "git -C " + c.dir + " config extensions.worktreeConfig true && "
	}
	msg := fmt.Sprintf("  Remedy (one line; worktree-scoped — it never touches the shared checkout's remote config):\n"+
		"    %sgit -C %s config --worktree --replace-all remote.origin.pushurl '' && "+
		"git -C %s config --worktree --add remote.origin.pushurl %s\n"+
		"  deskpr then pushes in-process with the role App's minted token; no credential helper is needed.\n", enable, c.dir, c.dir, target)
	out, err := c.run("config", "--get-regexp", `^url\..*\.insteadof$`)
	if err != nil {
		return msg
	}
	for line := range strings.SplitSeq(out, "\n") {
		const key = ".insteadof "
		i := strings.LastIndex(line, key)
		if i < 0 {
			continue
		}
		if from := strings.TrimSpace(line[i+len(key):]); from != "" && strings.HasPrefix(target, from) {
			msg += fmt.Sprintf("  NOTE: a url.<base>.insteadOf rule rewrites URLs starting %q, which includes that "+
				"URL — git would still not push to it as written. Use a spelling the rule does not match, or "+
				"remove the rule.\n", forge.RedactUserinfo(from))
		}
	}
	return msg
}

// suggestURL is an https URL for the repository, on origin's host when that shows one.
func (c checkout) suggestURL() string {
	if urlKind(c.origin) == isHTTPS && forge.RedactUserinfo(c.origin) == c.origin {
		return c.origin
	}
	host := ""
	if strings.Contains(c.origin, "://") {
		host = urlHost(c.origin)
	} else if before, _, ok := strings.Cut(c.origin, ":"); ok {
		host = before[strings.LastIndexByte(before, '@')+1:]
	}
	if !strings.Contains(host, ".") {
		host = "<forge-host>"
	}
	return "https://" + host + "/" + c.repo + ".git"
}

func (a *act) checkTransport() error {
	return forge.PushGate{Tool: "deskpr", Verb: a.row.Verb, Dir: a.dir, Notices: os.Stderr,
		Config:   func() (string, error) { return a.run("config", "--list", "-z") },
		PushURLs: func() (string, error) { return a.run("remote", "get-url", "--push", "--all", "origin") },
	}.Check()
}

// checkIdentity judges the commits of HEAD beyond base and the remote's tip, which why explains when it is missing.
func (a *act) checkIdentity(base, tip, why string) error {
	role, _, err := cred.SessionRole("deskpr")
	if err != nil {
		return err
	}
	return change.Publish{Dir: a.dir, Role: role, Source: a.head, Base: base, RemoteTip: tip, TipWhy: why}.CheckIdentity()
}

// scanPush scans what a push to branch would publish, and hands the override to the pre-push hook.
func (a *act) scanPush(title, branch string) error {
	if title != "" {
		if err := a.scan("PR title", title, scan.Surface); err != nil {
			return err
		}
	}
	if err := a.scan("branch name", branch, scan.Surface); err != nil {
		return err
	}
	var diff string
	base, err := a.git.MergeBase(a.mainRef, "HEAD")
	if err == nil {
		diff, err = a.git.Diff(base, "HEAD", 3)
	}
	if err != nil {
		return kit.Unverifiable("cannot compute diff vs "+a.mainRef+" for the secret scan", err)
	}
	stripped, refs := scan.DiffLineIndex(diff)
	surface := "branch diff vs " + a.mainRef
	if err := a.scan(surface, stripped, func(surface string, text []byte) error { return scan.DiffSecrets(surface, text, refs) }); err != nil {
		return locate(err, refs)
	}
	if err := a.scan("added lines of "+surface, addedLines(diff), scan.RulingClaim); err != nil {
		return err
	}
	scan.SetContext(scan.Context{Tool: "deskpr", Verb: a.row.Verb, OverrideReason: a.reason})
	if strings.TrimSpace(a.reason) != "" {
		err = os.Setenv(scan.EnvOverride, a.reason)
	} else {
		err = os.Unsetenv(scan.EnvOverride)
	}
	if err != nil {
		return kit.Unverifiable("cannot hand the override reason to the pre-push hook", err)
	}
	return scan.CheckPush(scan.Push{Dir: a.dir, Repo: a.repo, Base: a.mainRef, Head: "HEAD", Branch: branch, Role: a.role})
}

func addedLines(diff string) string {
	var added []string
	header := false
	for line := range strings.SplitSeq(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			header = true
		} else if header && strings.HasPrefix(line, "@@ ") {
			header = false
		} else if text, ok := strings.CutPrefix(line, "+"); ok && !header {
			added = append(added, text)
		}
	}
	return strings.Join(added, "\n")
}
