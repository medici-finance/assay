package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A local flip has no outward admission/mint. Only an existing verifier session
// may obtain its own read credential, and only after the origin is provable.
func prepareFlipApproval(root string, options childOptions) (childOptions, error) {
	if !options.acceptanceForge {
		return options, nil
	}
	role, _, err := deskkit.SessionTokenRole("deskevidence flip approval")
	if err != nil {
		return options, err
	}
	if role != "verifier" {
		return options, deskkit.Refused("flip approval requires the verifier session's own forge-read authority")
	}
	origin, err := gitcore.OriginAuthority(root)
	if err != nil {
		return options, deskkit.Unverifiable("flip approval requires proven repository authority", err)
	}
	repo, err := deskkit.RemoteRepoSlug(origin)
	if err != nil || !deskkit.IsAllowedRepo(repo) {
		return options, deskkit.Refused("flip approval repository is not authorized")
	}
	// The mint sees the roster but not the origin: unless the roster names GitLab, it returns
	// the GitHub credential, which the child uses on github.com only.
	owner, name, _ := strings.Cut(repo, "/")
	forge, _ := deskkit.ForgeKindForRepoRemote(deskkit.ForgeRepo{Owner: owner, Name: name}, "")
	if host, err := deskkit.HostOfRemote(origin); forge.Kind != deskkit.ForgeGitLab && (err != nil || host != "github.com") {
		return options, deskkit.Refused("flip approval requires an origin on github.com for a repository that the " +
			"roster does not map to GitLab: set it to https://github.com/<owner>/<repo>.git (an SSH host alias is not resolved)")
	}
	credential, err := mintTokenFn(repo)
	if err != nil {
		return options, err
	}
	options.credential, options.repo = credential, repo
	return options, nil
}

type closureAudit string

const (
	auditLint     closureAudit = "--lint"
	auditBrief    closureAudit = "brief"
	auditClosure  closureAudit = "verifyclosure"
	auditFlip     closureAudit = "verifyflip"
	auditVerdict  closureAudit = "evidenceverdict"
	auditDecision closureAudit = "--decision-gate"
	auditInputs   closureAudit = "gate-inputs"
)

var resolveAuditTool = deskkit.InstalledTool
var auditChildEnv = auditEnvironment

func auditEnvironment() []string {
	env := []string{"PATH=" + deskkit.DeskPath, "KUBECONFIG=" + os.DevNull}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "TMPDIR", "LANG", "DESK_LOOP", "GITLAB_API_BASE", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_SYSTEM"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// installedCommand is one of our programs, started by its path in the install folder and never found
// on PATH.
func installedCommand(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	bin, err := resolveAuditTool(name)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot verify installed "+name, err)
	}
	return exec.CommandContext(ctx, bin, args...), nil
}

// statusgenAudit is the only statusgen child constructor. Its closed vocabulary
// contains closure audits, never row execution. Forge custody is scoped to this
// child and to explicit approval permission; Git configuration remains observable.
func statusgenAudit(ctx context.Context, kind closureAudit, root string, options childOptions, args ...string) *auditCmd {
	var argv []string
	switch kind {
	case auditLint, auditDecision:
		argv = []string{"--root", root, string(kind)}
	case auditBrief, auditClosure, auditFlip, auditVerdict, auditInputs:
		argv = []string{string(kind), "--root", root}
	default:
		return &auditCmd{Cmd: &exec.Cmd{Err: deskkit.Unverifiable("unsupported statusgen closure audit", nil)}}
	}
	argv = append(argv, args...)
	permitted := options.acceptanceForge
	argv = options.args(argv...)
	cmd, err := installedCommand(ctx, "statusgen", argv...)
	if err != nil {
		return &auditCmd{Cmd: &exec.Cmd{Err: err}}
	}
	cmd.Dir = os.TempDir()
	env := auditChildEnv()
	if options.roots != "" {
		env = append(env, deskkit.RootsEnv+"="+options.roots)
	}
	cmd.Env = env
	if permitted {
		if options.renew != nil {
			// An earlier child of the same check may have outlasted the credential (#9484).
			if options.credential, err = options.renew(); err != nil {
				cmd.Err = deskkit.Unverifiable("cannot renew the verifier credential for a host audit", err)
				return &auditCmd{Cmd: cmd}
			}
		}
		if strings.TrimSpace(options.credential.Token) == "" {
			cmd.Err = deskkit.Unverifiable("host audit requires a minted verifier credential; ambient forge credentials are not used", nil)
			return &auditCmd{Cmd: cmd}
		}
		switch options.credential.Resolution.Kind {
		case deskkit.ForgeGitHub:
			cmd.Env = append(env, "GH_TOKEN="+options.credential.Token, "GH_HOST=github.com")
		case deskkit.ForgeGitLab:
			// That this session holds the verifier's credential is the permission. The child does not get
			// it: statusgen asks GitLab through deskread, which takes the credential itself.
			cmd.Env = append(env, noStoredLogin...)
		default:
			cmd.Err = deskkit.Unverifiable("host audit requires the verifier's credential on a known forge; an unknown one is not used", nil)
			return &auditCmd{Cmd: cmd}
		}
	} else {
		// A child outside verify-desk may otherwise ask gh's stored login even
		// after token variables are removed. The noncredential refusal marker
		// (noStoredLogin) follows statusgen's own ghGuard convention and cannot authenticate.
		cmd.Env = append(env, noStoredLogin...)
	}
	audit := &auditCmd{Cmd: cmd, forwarded: permitted}
	if permitted || options.asksForge {
		// Never the forwarded credential: deskread takes its own.
		audit.reads = func() error {
			return forgeReads(ctx, root, options.repo, slices.Concat(env, noStoredLogin))
		}
	}
	return audit
}

var noStoredLogin = []string{"GH_TOKEN=stored-login-refused", "GH_HOST=github.com"}

// auditCmd is a statusgen audit child whose result is judged before a caller sees it: an
// read of the forge that was refused, or that is not possible right after the run, makes the whole
// run could-not-check, so its lines are never parsed, counted or diffed as findings.
type auditCmd struct {
	*exec.Cmd
	forwarded bool         // the verifier credential is in this child's environment
	reads     func() error // whether the forge can be read as the child reads it; nil when it does not
}

// probeLimit bounds one probe of forgeReads, within the time that the audit itself has.
const probeLimit = time.Minute

// forgeReads asks the forge for the open pull requests and the open issues with one label, and
// refuses as could-not-check when either is not answered, whatever the reason. It asks through the
// installed deskread, in the environment of the audit but for the forwarded credential: every read
// of statusgen goes that way, with the credential that deskread takes for the session's role. The
// repositories are the one that is written to and the one of root: that of its origin, else the
// home repository of the roster.
func forgeReads(ctx context.Context, root, repo string, env []string) error {
	own := deskkit.EffectiveConfig().HomeRepo
	if origin, err := gitcore.OriginAuthority(root); err == nil {
		if r, err := deskkit.RemoteRepoSlug(origin); err == nil && deskkit.IsAllowedRepo(r) { // the origin may be a folder
			own = r
		}
	}
	var repos []string
	for _, r := range []string{repo, own} {
		if r != "" && !slices.ContainsFunc(repos, func(x string) bool { return strings.EqualFold(x, r) }) {
			repos = append(repos, r)
		}
	}
	if len(repos) == 0 {
		return deskkit.Unverifiable("could-not-check: nothing says which repository "+root+" is a checkout of, "+
			"so nobody can tell whether this audit could read the forge", nil)
	}
	probes := []struct{ what, args string }{
		{"pull requests", "changes --state open"},
		{"issues", "issue-list --state open --label question"},
	}
	failed := make([]error, len(probes))
	var wait sync.WaitGroup
	for i, p := range probes {
		wait.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, probeLimit)
			defer cancel()
			args := strings.Fields(p.args)
			for _, r := range repos {
				args = append(args, "--repo", r)
			}
			cmd, err := installedCommand(ctx, "deskread", args...)
			if err != nil {
				failed[i] = err
				return
			}
			cmd.Dir, cmd.Env, cmd.WaitDelay = os.TempDir(), env, 2*time.Second
			out, err := cmd.Output()
			if at, why := unanswered(repos, out, err); why != "" {
				if ctx.Err() != nil {
					why = "no answer in time"
				}
				failed[i] = deskkit.Unverifiable("could-not-check: the "+p.what+" of "+at+" could not be read right after this audit: "+
					readercaps.Diagnostic(why)+". What the audit itself read may be incomplete, so none of its lines are counted as findings. "+
					"Re-run; if it fails again, check the App installation, its credential and its access to the repository", nil)
			}
		})
	}
	wait.Wait()
	return cmp.Or(failed...)
}

// unanswered names the first repository that a deskread run gives no answer about, and why.
func unanswered(repos []string, out []byte, err error) (repo, why string) {
	var env struct {
		Schema int `json:"schema"`
		Repos  []struct {
			Repo string `json:"repo"`
		} `json:"repos"`
		Partial []forgeread.Unavailable `json:"partial"`
	}
	if bad := json.Unmarshal(out, &env); bad != nil || env.Schema != forgeread.EnvelopeSchema {
		return repos[0], "deskread gave no usable answer" + exitText(err)
	}
	for _, r := range repos {
		for _, p := range env.Partial {
			if strings.EqualFold(p.Repo, r) {
				return r, cmp.Or(p.Reason, "deskread gave no reason")
			}
		}
		answered := false
		for _, x := range env.Repos {
			answered = answered || strings.EqualFold(x.Repo, r)
		}
		if !answered {
			return r, "deskread said nothing about it"
		}
	}
	return repos[0], exitText(err)
}

func exitText(err error) string {
	if err == nil {
		return ""
	}
	return " (deskread: " + err.Error() + ")"
}

// refusedReadRe matches statusgen's report that the forge answered 401 where an approval, a
// review or a delivery is read. The answer is worded by deskkit.ForgeAPIError, which deskread
// hands to statusgen; behind it stands the reason of the gate, as the rule that ends a lint line
// (`: could-not-check: … forge API POST /graphql returned HTTP 401 [gate-forge-unread]`) or in
// brackets with the one whose turn it is (`… HTTP 401 (card-unread, operator)`). Both are
// required, so content that only mentions a 401 is not mistaken for one.
var refusedReadRe = regexp.MustCompile(`: could-not-check: .*` + refusedAnswer + `.* \[gate-[a-z-]+\]\s*$|` +
	refusedAnswer + `[^()]* \([a-z]+(?:-[a-z]+)+, operator\)`)

const refusedAnswer = `\bforge API [A-Z]+ [^\s:]+ returned HTTP 401\b`

func (c *auditCmd) refusedRead(outputs ...[]byte) error {
	if !c.forwarded {
		return nil
	}
	for _, out := range outputs {
		for _, line := range bytes.Split(out, []byte("\n")) {
			if refusedReadRe.Match(line) {
				// No wrapped cause: the child's exit status must not read as a verdict.
				return deskkit.Unverifiable("could-not-check: the verifier App installation credential was refused "+
					"on a read that approvals depend on, so this audit is incomplete and none of its lines are counted as "+
					"findings. Re-run; if a fresh credential is refused too, check the verifier App installation. "+
					"statusgen said: "+string(bytes.TrimSpace(line)), nil)
			}
		}
	}
	return nil
}

// judged is err, the end of the child, unless what the child read of the forge does not count. A
// refusal that statusgen quotes is named by its own line; of any other the probe tells.
func (c *auditCmd) judged(err error, outputs ...[]byte) error {
	if refused := c.refusedRead(outputs...); refused != nil {
		return refused
	}
	var exit *exec.ExitError
	if c.reads == nil || err != nil && !errors.As(err, &exit) || exit != nil && !exit.Exited() {
		return err // it asks nothing, did not run, or was stopped
	}
	if unread := c.reads(); unread != nil {
		return unread
	}
	return err
}

// Run, Output and CombinedOutput are the only ways to run an audit child.
func (c *auditCmd) Run() error {
	var out, errOut bytes.Buffer
	also := func(w io.Writer, b *bytes.Buffer) io.Writer {
		if w == nil {
			return b
		}
		return io.MultiWriter(w, b)
	}
	if c.Stdout != nil && c.Stdout == c.Stderr {
		c.Stdout = also(c.Stdout, &out)
		c.Stderr = c.Stdout // one writer for both streams keeps the writes serialized
	} else {
		c.Stdout, c.Stderr = also(c.Stdout, &out), also(c.Stderr, &errOut)
	}
	return c.judged(c.Cmd.Run(), out.Bytes(), errOut.Bytes())
}

func (c *auditCmd) Output() ([]byte, error) {
	var errOut bytes.Buffer
	if c.Stderr != nil {
		c.Stderr = io.MultiWriter(c.Stderr, &errOut)
	}
	out, err := c.Cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		errOut.Write(exit.Stderr) // Output keeps stderr here when the caller set none
	}
	return out, c.judged(err, out, errOut.Bytes())
}

func (c *auditCmd) CombinedOutput() ([]byte, error) {
	out, err := c.Cmd.CombinedOutput()
	return out, c.judged(err, out)
}

// Start is closed: a child collected through Start and Wait would skip the judgment above.
func (c *auditCmd) Start() error {
	return deskkit.Unverifiable("a statusgen audit runs through Run, Output or CombinedOutput", nil)
}
