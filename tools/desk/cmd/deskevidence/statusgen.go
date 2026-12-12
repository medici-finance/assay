package main

import (
	"context"
	"os"
	"os/exec"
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
func statusgenAudit(ctx context.Context, kind closureAudit, root string, options childOptions, args ...string) *exec.Cmd {
	var argv []string
	switch kind {
	case auditLint, auditDecision:
		argv = []string{"--root", root, string(kind)}
	case auditBrief, auditClosure, auditFlip, auditVerdict:
		argv = []string{string(kind), "--root", root}
	default:
		return &exec.Cmd{Err: deskkit.Unverifiable("unsupported statusgen closure audit", nil)}
	}
	bin, err := resolveAuditTool("statusgen")
	if err != nil {
		return &exec.Cmd{Err: deskkit.Unverifiable("cannot verify installed statusgen", err)}
	}
	argv = append(argv, args...)
	permitted := options.acceptanceForge
	argv = options.args(argv...)
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Dir = os.TempDir()
	env := auditChildEnv()
	cmd.Env = env
	if permitted {
		if strings.TrimSpace(options.credential.Token) == "" {
			cmd.Err = deskkit.Unverifiable("host audit requires a minted verifier credential; ambient forge credentials are not used", nil)
			return cmd
		}
		if options.credential.Resolution.Kind != deskkit.ForgeGitHub {
			cmd.Err = deskkit.Unverifiable("host audit requires GitHub verifier custody; an unknown or foreign-forge credential is not forwarded", nil)
			return cmd
		}
		cmd.Env = append(env, "GH_TOKEN="+options.credential.Token, "GH_HOST=github.com")
	} else {
		// A child outside verify-desk may otherwise ask gh's stored login even
		// after token variables are removed. The noncredential refusal marker
		// follows statusgen's own ghGuard convention and cannot authenticate.
		cmd.Env = append(env, "GH_TOKEN=stored-login-refused", "GH_HOST=github.com")
	}
	return cmd
}
