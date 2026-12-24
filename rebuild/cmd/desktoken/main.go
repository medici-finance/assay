// desktoken mints or reuses a role's forge credential and prints the path of its file.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const pathNotice = `desktoken: NOTICE — stdout above is the token FILE PATH, not the token itself. Using it ` +
	`directly as a credential is what produces a bare "401 Bad credentials" from the next forge call. ` +
	"Read the value with: cat \"$(desktoken <role> --repo <owner/name>)\""

const custodyNotice = "desktoken: NOTICE — stdout above is this role's GitLab CUSTODY FILE: it holds the " +
	"ONLY copy of the credential. Never delete, move or overwrite it, and never treat it as a " +
	"temporary file. Read-only callers use `desktoken --no-rotate <role> --repo <slug>`; " +
	"recovery from a lost file: docs/adopting-assay-gitlab.md §5."

func main() {
	if !kit.Startup(os.Stderr) {
		os.Exit(kit.ExitUnverifiable)
	}
	verbs := []string{"coverage", "--version", "--help", "desk", "worker", "reviewer", "verifier", "issue-loop"}
	os.Exit(kit.PerfRunMeasured("desktoken", verbs, os.Args[1:], func(args []string, s *perfrec.Session) (int, perfrec.Context) {
		c := &call{verb: "mint", ctx: perfrec.ResolveContext(perfrec.ContextInput{}), session: s}
		return c.main(args), c.ctx
	}))
}

// call is one invocation and what its audit row will say.
type call struct {
	ctx     perfrec.Context
	session *perfrec.Session
	client  *http.Client

	verb, detail, override string
	recorded, silent       bool // silent: a success or an unrecorded failure that leaves no row
}

func (c *call) main(args []string) int {
	args = kit.TakeTraceFlag(args)
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("desktoken"))
		var bound []string
		for _, r := range cred.Roles {
			bound = append(bound, r+"="+kit.AppBinding(r))
		}
		fmt.Println("bindings=" + strings.Join(bound, " "))
		return kit.ExitOK
	}
	if len(args) == 0 || kit.UsageHelp(args) {
		fmt.Fprintln(os.Stderr, usage)
		if len(args) == 0 {
			return kit.ExitRefused
		}
		return kit.ExitOK
	}
	if err := kit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return kit.ExitCodeOf(err)
	}
	kit.WarnIfUnpinned(os.Stderr)
	run := c.token
	if args[0] == "coverage" {
		c.verb, args, run = "coverage", args[1:], c.coverage
	}
	err := run(args)
	if kit.IsHelpRequest(err) {
		fmt.Fprintln(os.Stderr, usage)
		return kit.ExitOK
	}
	c.audit(err)
	kit.ReportError(os.Stderr, err)
	return kit.ExitCodeOf(err)
}

func (c *call) audit(err error) {
	if c.silent && c.override == "" {
		return
	}
	detail := c.detail
	if err != nil {
		detail = err.Error()
	}
	parts := slices.DeleteFunc([]string{c.override, detail}, func(s string) bool { return s == "" })
	_ = kit.Log(kit.Entry{Tool: "desktoken", Verb: c.verb, ArgsDigest: kit.ArgsDigest(os.Args[1:]), Result: kit.ResultForError(err),
		Detail: strings.Join(parts, "; ")})
}

// parse reads flags given before or after the one role argument, and makes the client the requests go through.
func (c *call) parse(fs *flag.FlagSet, args []string) (role string, err error) {
	selected := cli.GoPerformance(fs, func(ctx perfrec.Context) {
		if c.ctx = ctx; c.session != nil {
			c.session.SelectContext(ctx)
		}
	})
	defer func() { selected(); c.client = forge.ObserveAuth(cred.Client, c.ctx, c.session) }()
	fs.SetOutput(new(strings.Builder))
	var roles []string
	for rest := args; ; rest = rest[1:] {
		if err := fs.Parse(rest); err != nil {
			if kit.IsHelpRequest(err) {
				return "", kit.ErrHelpRequested
			}
			return "", kit.Refused("bad flags: " + err.Error())
		}
		if rest = fs.Args(); len(rest) == 0 {
			break
		}
		roles = append(roles, rest[0])
	}
	valid := strings.Join(cred.Roles, ", ")
	if len(roles) != 1 {
		return "", kit.Refused("exactly one <role> argument required, one of: " + valid)
	}
	if !cred.KnownRole(roles[0]) {
		return "", kit.Refused("unknown role " + roles[0] + "; valid: " + valid)
	}
	return roles[0], nil
}

func (c *call) token(args []string) error {
	fs := flag.NewFlagSet("desktoken", flag.ContinueOnError)
	repo := fs.String("repo", "", "")
	backend := fs.String("forge", "", "")
	ttl := fs.Bool("ttl", false, "")
	fresh := fs.Bool("fresh", false, "")
	crossRole := fs.String("cross-role", "", "")
	noRotate := fs.Bool("no-rotate", false, "")
	readOnly := fs.String("read-only-out", "", "")
	role, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if err := c.admit(role, *crossRole); err != nil {
		return err
	}
	kind := strings.ToLower(strings.TrimSpace(*backend))
	gitlab := kind == "gitlab" || kind == "" && servedByGitLab(*repo)
	owner, name, slashed := strings.Cut(*repo, "/")
	if *readOnly != "" {
		switch {
		case !slashed || owner == "" || name == "" || strings.Contains(name, "/"):
			return kit.Refused("--read-only-out narrows the credential to one repository: --repo owner/name is required")
		case *ttl || *fresh:
			return kit.Refused("--read-only-out mints a credential that is never cached: --ttl and --fresh do not apply")
		case gitlab:
			return kit.Refused("--read-only-out has no GitLab arm: a read-only run-scoped credential is minted for GitHub only")
		}
	}
	if gitlab {
		return c.gitlab(role, !*noRotate)
	}
	if kind != "" && kind != "github" {
		return kit.Refused("unknown --forge " + *backend + "; valid: github (default), gitlab")
	}
	m, err := cred.RoleMint(role)
	if err != nil {
		return err
	}
	if m.Owner, err = mintOwner(*repo); err != nil && m.InstallID == "" {
		return err
	}
	m.Fresh, m.PathOnly = *fresh, *ttl
	if *readOnly != "" {
		m.Scope, m.Repository, m.TokenPath = cred.ScopeReadOnly, name, *readOnly
	}
	got, err := cred.GitHub(m, c.client, c.record)
	if err != nil {
		c.silent = !c.recorded
		return err
	}
	if *ttl {
		return printTTL(got.Path)
	}
	fmt.Println(got.Path)
	fmt.Fprintln(os.Stderr, pathNotice)
	c.silent = got.Reused
	return nil
}

func (c *call) record(verb string, err error, detail string) {
	c.recorded, c.verb = true, verb
	if err == nil {
		c.detail = detail
	}
}

// admit refuses a role another loop acts as, unless a reason is given for the audit log.
func (c *call) admit(role, reason string) error {
	loop, own, err := cred.RequireLoopRole("desktoken "+role, role)
	reason = strings.Join(strings.Fields(reason), " ")
	if err == nil || kit.ExitCodeOf(err) != kit.ExitRefused || reason == "" {
		return err
	}
	c.override = cred.CrossRoleOverride(loop, own, role, reason)
	fmt.Fprintf(os.Stderr, "desktoken: %s (recorded in the audit log)\n", c.override)
	return nil
}

func servedByGitLab(slug string) bool {
	repo := forge.RepoOf(slug)
	if repo.Owner == "" || repo.Name == "" {
		return false
	}
	res, err := forge.KindFor(repo)
	return err == nil && res.Kind == forge.KindGitLab
}

func (c *call) gitlab(role string, rotate bool) error {
	c.verb = "custody-read"
	if rotate {
		c.verb = "rotate"
	}
	got, err := cred.GitLab(role, os.Getenv("GITLAB_API_BASE"), rotate, c.client, c.record)
	if err != nil {
		c.silent = !c.recorded
		return err
	}
	fmt.Println(got.Path)
	if rotate {
		fmt.Fprintln(os.Stderr, "desktoken: rotated — the previous value is now invalid.")
	}
	fmt.Fprintln(os.Stderr, custodyNotice)
	return nil
}

// mintOwner names the account to mint for: the repository's, else the only one the roster allows.
func mintOwner(repo string) (string, error) {
	if strings.TrimSpace(repo) != "" {
		owner, _, _ := strings.Cut(repo, "/")
		return owner, nil
	}
	var owners []string
	for _, r := range kit.AllowedRepos() {
		if o, _, _ := strings.Cut(r, "/"); o != "" && !slices.Contains(owners, o) {
			owners = append(owners, o)
		}
	}
	slices.Sort(owners)
	switch len(owners) {
	case 1:
		return owners[0], nil
	case 0:
		return "", kit.Unverifiable(fmt.Sprintf("COULD-NOT-CHECK: no --repo was given and the allowed-repo roster (%s) names no account, so "+
			"the owner cannot be resolved. The mint would otherwise fall back to the shipped placeholder "+
			"%q, which is not a real installation — a mint against it fails as if the credential were bad "+
			"when the real cause is that no owner is configured. Pass --repo <owner>/<name>, or set %s in %s.",
			kit.EnvAllowedRepos, "example-org", kit.EnvAllowedRepos, kit.ConfigHomePath()), nil)
	}
	return "", kit.Unverifiable(fmt.Sprintf("COULD-NOT-CHECK: no --repo was given and the allowed-repo roster names more than one account "+
		"(%s), so the owner is ambiguous. An installation token is per account and this process will "+
		"not guess which one — pass --repo <owner>/<name> to name the account.", strings.Join(owners, ", ")), nil)
}

func printTTL(path string) error {
	_, fi, err := cred.Lstat(path, false)
	var link *cred.LinkError
	switch {
	case errors.As(err, &link):
		return kit.Unverifiable(link.Error(), nil)
	case os.IsNotExist(err):
		return kit.Unverifiable("no cached token at "+path, nil)
	case err != nil:
		return kit.Unverifiable("cannot stat cached token", err)
	case !fi.Mode().IsRegular():
		return kit.Unverifiable("cached token at "+path+" is not a regular file", nil)
	}
	expires, recorded, err := cred.CacheExpiry(path)
	if err != nil {
		return kit.Unverifiable("cannot read cached token expiry", err)
	}
	source := "bound"
	if recorded {
		source = "recorded"
	}
	now := time.Now()
	fmt.Printf("TTL=%dm age=%dm path=%s expiry=%s\n", max(0, int(expires.Sub(now).Minutes())), int(now.Sub(fi.ModTime()).Minutes()), path, source)
	return nil
}
