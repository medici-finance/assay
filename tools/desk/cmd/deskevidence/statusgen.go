package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/gitcore"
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
	credential, err := mintTokenFn(repo)
	if err != nil {
		return options, err
	}
	options.credential = credential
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
)

var resolveAuditTool = deskkit.InstalledTool
var auditChildEnv = auditEnvironment

func auditEnvironment() []string {
	env := []string{"PATH=" + deskkit.DeskPath, "KUBECONFIG=" + os.DevNull}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "TMPDIR", "LANG", "DESK_LOOP", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_SYSTEM"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// statusgenAudit is the only statusgen child constructor. Its closed vocabulary
// contains closure audits, never row execution. Forge custody is scoped to this
// child and to explicit approval permission; Git configuration remains observable.
func statusgenAudit(ctx context.Context, kind closureAudit, root string, options childOptions, args ...string) *auditCmd {
	var argv []string
	switch kind {
	case auditLint, auditDecision:
		argv = []string{"--root", root, string(kind)}
	case auditBrief, auditClosure, auditFlip, auditVerdict:
		argv = []string{string(kind), "--root", root}
	default:
		return &auditCmd{Cmd: &exec.Cmd{Err: deskkit.Unverifiable("unsupported statusgen closure audit", nil)}}
	}
	bin, err := resolveAuditTool("statusgen")
	if err != nil {
		return &auditCmd{Cmd: &exec.Cmd{Err: deskkit.Unverifiable("cannot verify installed statusgen", err)}}
	}
	argv = append(argv, args...)
	permitted := options.acceptanceForge
	argv = options.args(argv...)
	cmd := exec.CommandContext(ctx, bin, argv...)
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
		if options.credential.Resolution.Kind != deskkit.ForgeGitHub {
			cmd.Err = deskkit.Unverifiable("host audit requires GitHub verifier custody; an unknown or foreign-forge credential is not forwarded", nil)
			return &auditCmd{Cmd: cmd}
		}
		cmd.Env = append(env, "GH_TOKEN="+options.credential.Token, "GH_HOST=github.com")
	} else {
		// A child outside verify-desk may otherwise ask gh's stored login even
		// after token variables are removed. The noncredential refusal marker
		// follows statusgen's own ghGuard convention and cannot authenticate.
		cmd.Env = append(env, "GH_TOKEN=stored-login-refused", "GH_HOST=github.com")
	}
	return &auditCmd{Cmd: cmd, forwarded: permitted}
}

// auditCmd is a statusgen audit child whose result is judged before a caller sees it: an
// approval read the forge refused for the forwarded credential makes the whole run
// could-not-check, so its lines are never parsed, counted or diffed as findings.
type auditCmd struct {
	*exec.Cmd
	forwarded bool // the verifier credential is in this child's environment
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
	err := c.Cmd.Run()
	if refused := c.refusedRead(out.Bytes(), errOut.Bytes()); refused != nil {
		return refused
	}
	return err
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
	if refused := c.refusedRead(out, errOut.Bytes()); refused != nil {
		return out, refused
	}
	return out, err
}

func (c *auditCmd) CombinedOutput() ([]byte, error) {
	out, err := c.Cmd.CombinedOutput()
	if refused := c.refusedRead(out); refused != nil {
		return out, refused
	}
	return out, err
}

// Start is closed: a child collected through Start and Wait would skip the judgment above.
func (c *auditCmd) Start() error {
	return deskkit.Unverifiable("a statusgen audit runs through Run, Output or CombinedOutput", nil)
}
