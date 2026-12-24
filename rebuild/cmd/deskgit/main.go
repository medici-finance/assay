// deskgit fetches refs from origin and pushes the current branch, with fixed refspecs and a role's own token.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	kit.Main(kit.Command{Name: "deskgit", Usage: usage, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	verb := map[string]func(*kit.Entry, []string) error{"heads": heads, "fetch": fetch, "push": push}[args[0]]
	if verb == nil {
		fmt.Fprintf(os.Stderr, "deskgit: unknown subcommand %q\n\n%s\n", args[0], usage)
		return kit.Exit(kit.ExitRefused)
	}
	row := &kit.Entry{Tool: "deskgit", Verb: args[0], ArgsDigest: kit.ArgsDigest(args)}
	err := verb(row, args[1:])
	if row.Result == "" || err != nil {
		row.Result = kit.ResultForError(err)
	}
	if err != nil {
		row.Detail = err.Error()
	}
	if args[0] == "push" {
		_ = kit.LogOutwardAct(*row)
	} else {
		_ = kit.Log(*row)
	}
	return err
}

func heads(row *kit.Entry, args []string) error {
	cmd := &cobra.Command{Use: "heads", Args: cobra.NoArgs, SilenceUsage: true, SilenceErrors: true}
	set := cli.Declare(cmd, cli.Binding{Key: "repo", Flag: "repo", Kind: cli.String, Default: "", Usage: "expected owner/name repository"})
	repo, ran := "", false
	cmd.RunE = func(*cobra.Command, []string) error {
		ran = true
		v, err := set.Resolve(cli.Inputs{})
		if err == nil {
			repo = v.String("repo")
		}
		return err
	}
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return kit.Refused("bad heads arguments: " + err.Error())
	}
	if !ran {
		return nil
	}
	if !kit.ValidRepoSlug(repo) {
		return kit.Refused("heads requires --repo owner/name")
	}
	role, _, err := cred.SessionRole("deskgit heads")
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return kit.Unverifiable("cannot resolve heads checkout", err)
	}
	remote, err := forge.CheckoutRemote(dir, repo, role)
	if err != nil {
		return err
	}
	names, err := remote.Heads()
	if err != nil {
		return kit.Unverifiable("cannot read complete origin heads", err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Schema   int      `json:"schema"`
		Repo     string   `json:"repo"`
		Complete bool     `json:"complete"`
		Heads    []string `json:"heads"`
	}{1, repo, true, names}); err != nil {
		return fmt.Errorf("cannot emit heads: %w", err)
	}
	row.Repo, row.Detail = repo, "complete origin heads"
	return nil
}

const roleHelp = "authenticate as <role> using that role's token file (must match this session's bound role)"

func parse(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return kit.Refused("refused: bad flags — " + err.Error())
	}
	return nil
}

func requireRole(verb, role string) error {
	bound, _, err := cred.SessionRole(verb)
	if err == nil && role != bound {
		err = kit.Refusedf("refused: --as %q does not match this session's bound token role %q — a session may act "+
			"only as the role its loop identity binds; it cannot borrow another role's token by naming it", role, bound)
	}
	return err
}

func fetch(row *kit.Entry, args []string) error {
	if err := refuseNamed(args, programFlags); err != nil {
		return err
	}
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	prune := fs.Bool("prune", false, "also drop remote-tracking refs deleted on origin")
	pr := fs.String("pr", "", "fetch pull/<N>/head into local branch pr<N> (digits only)")
	branch := fs.String("branch", "", "fetch origin's <B> into local branch <B> (not main/master in any case)")
	as := fs.String("as", "", roleHelp)
	if err := parse(fs, args); err != nil {
		return err
	}
	if *as != "" {
		if err := requireRole("fetch", *as); err != nil {
			return err
		}
	}
	if fs.NArg() != 0 {
		return kit.Refusedf("refused: fetch takes no positional operands (got %q); use --pr/--branch for a specific ref", strings.Join(fs.Args(), " "))
	}
	if *pr != "" && strings.Trim(*pr, "0123456789") != "" {
		return kit.Refused("refused: --pr must be digits only, got " + *pr)
	}
	spec, detail := "+refs/heads/*:refs/remotes/origin/*", "fetched origin"
	target, option := "", "--branch" // the local branch this fetch writes, if it writes one
	if b := *branch; b != "" {
		if !branchName.MatchString(b) || protected(b) {
			return kit.Refused("refused: --branch must be a ref-ish name and not main/master, got " + b)
		}
		if why := badBranch(b); why != "" {
			return kit.Refused("refused: --branch " + why + ", got " + b)
		}
		target, spec, detail = b, "refs/heads/"+b+":refs/heads/"+b, "fetched origin "+b+" -> "+b
	}
	if *prune && (*pr != "" || *branch != "") || *pr != "" && *branch != "" {
		return kit.Refused("refused: --prune, --pr, and --branch are mutually exclusive")
	}
	if *prune {
		detail += " --prune"
	}
	if *pr != "" {
		target, option = "pr"+*pr, "--pr"
	}
	repo, err := here()
	if err != nil {
		return err
	}
	origin, originErr := soleOrigin(repo)
	if target != "" {
		if why := collision(repo, target); why != "" {
			if originErr == nil {
				row.Repo, _ = slugOf(origin)
			}
			return kit.Refused("refused: " + option + " " + why + ", got " + target)
		}
	}
	if err := gateOrigin(row, origin, originErr, "cannot read origin's URL"); err != nil {
		return err
	}
	if target != "" {
		used, err := repo.BranchesInUse()
		if err != nil {
			return kit.Unverifiable("cannot tell which branches are checked out, so "+option+" "+target+" is not written", err)
		}
		if used["refs/heads/"+target] {
			return kit.Unverifiable("refusing to fetch into a checked-out branch ("+target+") — "+option+
				" would rewrite a branch some worktree has checked out", nil)
		}
	}
	res, err := forge.KindForRemote(forge.RepoOf(row.Repo), origin)
	gitlab := err == nil && res.Kind == forge.KindGitLab
	if *pr != "" {
		from := "pull/" + *pr + "/head"
		if gitlab {
			from = "merge-requests/" + *pr + "/head"
		}
		spec, detail = "refs/"+from+":refs/heads/"+target, "fetched "+from+" -> "+target
	}
	remote := git.Remote{URL: origin}
	switch {
	case *as == "":
	case gitlab:
		if remote, err = forge.CheckoutRemote(".", row.Repo, *as); err != nil {
			return err
		}
		if remote.URL != origin {
			return kit.Refused("refused: the GitLab credential was bound to a different origin URL than the one the repo gate decided on")
		}
	default:
		token, _, err := forge.AppTokenForDestinations(*as, row.Repo, []string{origin})
		if err != nil {
			return err
		}
		if takesToken(origin) {
			remote.Token = token
		}
	}
	if err := repo.Fetch(remote, spec, *prune); err != nil {
		return kit.Unverifiable("fetch failed", err)
	}
	row.Detail = detail + " [origin " + forge.RedactUserinfo(origin) + "]"
	return nil
}

func here() (*git.Repo, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, kit.Unverifiable("cannot determine working directory", err)
	}
	repo, err := git.Open(dir)
	if err == nil && !repo.InsideWorkTree() {
		err = errors.New("not inside a git working tree (bare repository)")
	}
	if err != nil {
		return nil, kit.Unverifiable("not inside a git worktree", err)
	}
	return repo, nil
}

var errManyURLs = errors.New("multi-valued origin url list")

func onlyURL(urls []string) (string, error) {
	if len(urls) != 1 {
		return "", fmt.Errorf("%w: origin resolves to %d URLs (a multi-valued remote.origin.url list); "+
			"refusing to gate on one of them — set exactly one", errManyURLs, len(urls))
	}
	return urls[0], nil
}

func soleOrigin(r *git.Repo) (string, error) {
	urls, err := r.RemoteURLs("origin")
	if err != nil {
		return "", err
	}
	return onlyURL(urls)
}

// gateOrigin names the row's repository from origin and refuses one outside the roster.
func gateOrigin(row *kit.Entry, origin string, err error, unread string) error {
	if errors.Is(err, errManyURLs) {
		return kit.Refused("refused: " + err.Error())
	}
	if err != nil {
		return kit.Unverifiable(unread, err)
	}
	slug, err := slugOf(origin)
	if err != nil {
		return kit.Refused("refused: cannot parse origin repo from " + forge.RedactUserinfo(origin) + ": " + err.Error())
	}
	row.Repo = slug
	if !kit.IsAllowedRepo(slug) {
		return kit.Refused("refused: origin " + slug + " is not in the desk-tools repo set")
	}
	return nil
}

func takesToken(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Scheme == "https" && u.Hostname() == "github.com" && (u.Port() == "" || u.Port() == "443")
}

func push(row *kit.Entry, args []string) error {
	if err := refuseNamed(args, pushFlags); err != nil {
		return err
	}
	if err := refuseNamed(args, programFlags); err != nil {
		return err
	}
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	as := fs.String("as", "", roleHelp)
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return kit.Refusedf("refused: push takes no positional operands (got %q); it pushes the current branch to origin", strings.Join(fs.Args(), " "))
	}
	if *as == "" {
		return kit.Refused("refused: push requires --as <role> — the authenticated transport reads that role's token file")
	}
	if err := requireRole("push", *as); err != nil {
		return err
	}
	repo, err := here()
	if err != nil {
		return err
	}
	branch, err := repo.Branch()
	if err != nil || branch == "" {
		return kit.Refused("refused: HEAD is detached — there is no current branch to push; check out a branch first")
	}
	if !branchName.MatchString(branch) || protected(branch) {
		return kit.Refused("refused: current branch must be a ref-ish name and not main/master, got " + branch)
	}
	if why := badBranch(branch); why != "" {
		return kit.Refused("refused: current branch " + why + ", got " + branch)
	}
	origin := ""
	urls, err := remoteURLs(false)
	if err == nil {
		origin, err = onlyURL(urls)
	}
	if err := gateOrigin(row, origin, err, "cannot resolve effective origin URL"); err != nil {
		return err
	}
	dests, err := remoteURLs(true)
	if err != nil {
		return kit.Unverifiable("cannot resolve the URLs git will connect to for origin", err)
	}
	for i, d := range dests {
		d = strings.TrimSpace(d)
		dests[i] = d
		what := fmt.Sprintf("push destination %d of %d (%s)", i+1, len(dests), forge.RedactUserinfo(d))
		slug, err := slugOf(d)
		if err != nil {
			return kit.Refused("refused: cannot parse " + what + ": " + err.Error())
		}
		if slug != row.Repo {
			return kit.Refusedf("refused: %s is %s, not the origin repo %s — no credential is "+
				"offered to a destination the origin gate did not decide on", what, slug, row.Repo)
		}
	}
	if err := kit.AllowWrite("deskgit", row.Repo, 0); err != nil {
		return err
	}
	token, _, err := forge.AppTokenForDestinations(*as, row.Repo, dests)
	if err != nil {
		return err
	}
	helper, cleanup, err := credentialHelper()
	if err != nil {
		return kit.Unverifiable("cannot stage credential supply", err)
	}
	defer cleanup()
	ref := "refs/heads/" + branch
	out, err := runGit([]string{"DESKGIT_TOKEN=" + token}, "-c", "credential.helper=", "-c", "credential.https://github.com.helper=!'"+helper+"'",
		"push", "--porcelain", "--receive-pack=git-receive-pack", "--no-recurse-submodules", "origin", ref+":"+ref)
	if err != nil {
		return kit.Unverifiable("git push failed", err)
	}
	row.Detail = "pushed " + branch + " -> origin/" + branch + " as " + *as
	if !movedRef.MatchString(out) {
		row.Result, row.Detail = kit.ResultNoop, "up to date: "+branch+" already at origin/"+branch+" as "+*as
	}
	row.Detail += " [origin " + forge.RedactUserinfo(origin) + "]"
	if out != "" {
		fmt.Fprintln(os.Stderr, out)
	}
	return nil
}

var (
	movedRef   = regexp.MustCompile(`(?m)^[ +*-]\t`)
	branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	helperForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+.-]*::`)
	urlScheme  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*)://`)
)

func protected(b string) bool { return strings.EqualFold(b, "main") || strings.EqualFold(b, "master") }

func badBranch(b string) string {
	switch {
	case strings.EqualFold(b, "HEAD"):
		return "must not be the literal 'HEAD' (creates refs/heads/HEAD — an ambiguous refname)"
	case strings.HasPrefix(strings.ToLower(b), "refs/"):
		return "must not start with 'refs/' (creates a nested refs/heads/refs/… ref)"
	case strings.Contains(b, ".."):
		return "must not contain '..'"
	case strings.Contains(b, "//"):
		return "must not contain '//'"
	}
	for _, end := range []string{"/", ".", ".lock"} {
		if strings.HasSuffix(b, end) {
			return "must not end in '" + end + "'"
		}
	}
	return ""
}

func collision(repo *git.Repo, target string) string {
	names, err := repo.LocalBranches()
	if err != nil {
		return "cannot enumerate local branches to check for a case-collision"
	}
	for _, n := range names {
		if n != target && strings.EqualFold(n, target) {
			return "differs only by case from existing local branch " + n + " (a case-insensitive filesystem would silently rewrite it)"
		}
	}
	return ""
}

// slugOf is stricter than forge.RemoteSlug: the path must be owner/repo exactly, and a local path a known checkout.
func slugOf(raw string) (string, error) {
	u, shown := strings.TrimSpace(raw), forge.RedactUserinfo(raw)
	if helperForm.MatchString(u) {
		return "", fmt.Errorf("remote-helper transport form is not allowed: %q", shown)
	}
	local := func(path, what string) (string, error) {
		if slug, ok := kit.RepoAtPath(path); ok {
			return slug, nil
		}
		return "", fmt.Errorf("%s path %q is not a configured desk root (set DESK_ROOTS to your trusted local checkouts)", what, shown)
	}
	path := strings.TrimSuffix(u, ".git")
	if m := urlScheme.FindStringSubmatch(u); m != nil {
		rest := strings.TrimPrefix(path, m[0])
		if strings.EqualFold(m[1], "file") {
			_, p, ok := strings.Cut(strings.TrimPrefix(u, m[0]), "/")
			if !ok {
				return "", fmt.Errorf("file:// path %q is not a configured desk root (set DESK_ROOTS to your trusted local checkouts)", shown)
			}
			return local("/"+p, "file://")
		}
		end := strings.IndexAny(rest+"/", "/?#")
		if end == len(rest) || rest[end] != '/' {
			return "", fmt.Errorf("no path in url %q", shown)
		}
		path = rest[end+1:]
		if i := strings.IndexAny(path, "?#"); i >= 0 {
			path = path[:i]
		}
	} else if host, rest, ok := strings.Cut(path, ":"); ok && !strings.Contains(host, "/") {
		path = rest
	} else {
		return local(u, "bare local")
	}
	path = strings.Trim(path, "/")
	if owner, name, ok := strings.Cut(path, "/"); !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", fmt.Errorf("expected exactly owner/repo, got %q", forge.RedactUserinfo(path))
	}
	return path, nil
}

// remoteURLs asks git itself, because git does the push.
func remoteURLs(push bool) ([]string, error) {
	args := []string{"remote", "get-url", "--all", "origin"}
	if push {
		args = slices.Insert(args, 2, "--push")
	}
	out, err := runGit(nil, args...)
	if err != nil {
		return nil, err
	}
	urls := slices.DeleteFunc(strings.Split(out, "\n"), func(l string) bool { return l == "" })
	if len(urls) == 0 {
		return nil, errors.New("git resolved no URL for origin")
	}
	return urls, nil
}

var childEnv = strings.Fields("HOME USER LOGNAME SHELL TERM TMPDIR TMP TEMP LANG LANGUAGE TZ SSH_AUTH_SOCK")

func runGit(extra []string, args ...string) (string, error) {
	const program = "/usr/bin/git"
	if err := kit.TrustedExecutable(program); err != nil {
		return "", kit.Unverifiable("cannot verify system Git", err)
	}
	cmd := exec.Command(program, args...)
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); slices.Contains(childEnv, k) || strings.HasPrefix(k, "LC_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(append(cmd.Env, "PATH="+kit.SystemPath, "GIT_TERMINAL_PROMPT=0"), extra...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("git %s: %w (%s)", forge.RedactArgs(args), err, forge.RedactUserinfo(kit.StripControl(strings.TrimSpace(errs.String()))))
	}
	return strings.TrimSpace(out.String()), err
}

const helperScript = `#!/bin/sh
[ "$1" = get ] || exit 0
proto=
host=
while IFS= read -r line; do
  [ -n "$line" ] || break
  case "$line" in
    protocol=*) proto=${line#protocol=} ;;
    host=*) host=${line#host=} ;;
  esac
done
[ "$proto" = https ] || exit 0
case "$host" in
  github.com|github.com:443) ;;
  *) exit 0 ;;
esac
echo username=x-access-token
printf 'password=%s\n' "$DESKGIT_TOKEN"
`

// credentialHelper writes a script that gives git the token from the environment, for github.com only.
func credentialHelper() (path string, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "deskgit-cred-*")
	if err != nil {
		return "", nil, fmt.Errorf("cannot create credential helper temp dir: %w", err)
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	path = filepath.Join(dir, "credential-helper.sh")
	if strings.ContainsAny(path, "'\n") {
		err = fmt.Errorf("credential helper path %q cannot be quoted into a helper command", path)
	} else if err = os.WriteFile(path, []byte(helperScript), 0o700); err != nil {
		err = fmt.Errorf("cannot write credential helper script: %w", err)
	}
	if err != nil {
		cleanup()
	}
	return path, cleanup, err
}
