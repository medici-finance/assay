// Command deskkube is the desk's kubectl verb: a thin convenience-and-record layer in front of
// the real kubectl, for desks that read cluster state and run tests in one scratch namespace.
//
// USAGE:
//
//	deskkube [--role <desk role>] -- <kubectl args...>
//	deskkube doctor [--json]
//	deskkube whoami
//
// It is not itself a security control. The boundary is server-side: a dedicated service
// account, read-only role bindings per namespace, one test namespace with its own role, and
// admission policies. deskkube checks the credential, refuses identity and endpoint overrides
// and the verbs outside its lists, runs kubectl by an absolute path against the checked
// kubeconfig, and records each call. Every cluster-specific value comes from the adopter's
// deskkube.env in the config home; the tool names no cluster.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const toolName = "deskkube"

const rootLong = `deskkube — the desk kubectl verb.

  deskkube [--role <desk role>] -- <kubectl args...>
  deskkube doctor [--json]
  deskkube whoami

Runs the real kubectl (DESKKUBE_KUBECTL, an absolute path) against one checked
kubeconfig (DESKKUBE_KUBECONFIG), both named in deskkube.env in the config home.
The kubeconfig must be mode 0600, owned by the invoking user, hold exactly one
cluster, user and context, name that context as current-context, set no TLS
skip, proxy or TLS server name on the cluster, and authenticate with an inline
bearer token whose expiry has not passed.

The kubectl verb comes first after --. Read verbs (get, describe, logs, events,
top, explain, api-resources, api-versions, version, wait, auth can-i, auth
whoami, rollout status, rollout history) run in any namespace. Write verbs
(apply, create, delete, run, patch, replace, label, annotate, scale, rollout
restart) run only with DESKKUBE_WRITES=on (off by default), an explicit
-n <DESKKUBE_TEST_NAMESPACE> and a listed namespaced kind. Shorthand flags are
read with each verb's own kubectl table; an unknown shorthand, a flag value
that begins with -, an empty -x= value, and a long flag of unknown arity
followed by a flag or -- are refused. kubectl is handed the argv as deskkube
read it, each flag in --name=value or -x=value form. A write's -f manifests
are decoded with kubectl's own YAML reader, checked, and handed to kubectl as
the checked objects, staged as JSON; kubectl never reads the caller's file.
Identity, endpoint and TLS flags, --raw, --prune, --edit, --cache-dir and every
other verb are refused. Output is never redacted.

doctor asserts the service account's RBAC through SelfSubjectAccessReview and
SelfSubjectRulesReview. While a failed doctor's drift state stands, every other
call is refused.

Each call appends a start and an end line to deskkube.log in the config home.
That log is non-authoritative: the uid it records can write it.

Exit codes:
  0  kubectl succeeded (doctor: every assertion holds)
  1  kubectl failed
  3  stop or disabled flag
  5  refused shape; never fall back to bare kubectl
  6  unverifiable: config or credential missing, bad mode, expired, or RBAC drift`

type exitErr int

func (e exitErr) Error() string { return "exit " + strconv.Itoa(int(e)) }
func (e exitErr) ExitCode() int { return int(e) }

func codeErr(code int) error {
	if code == deskkit.ExitOK {
		return nil
	}
	return exitErr(code)
}

var roleRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func versionLine() string {
	sha, built := deskkit.Version()
	return fmt.Sprintf("%s sourceSHA=%s builtAt=%s releaseTag=%s", toolName, sha, built, deskkit.ReleaseTagOrDev())
}

func main() {
	os.Exit(deskkit.PerfRun("deskkube", []string{"doctor", "whoami"}, os.Args[1:], func(a []string) int {
		return execute(a, os.Stdout, os.Stderr)
	}))
}

func newTree(stdout, stderr io.Writer) *cobra.Command {
	root := cli.NewRoot(toolName, "the desk kubectl verb")
	root.Long = rootLong
	root.Use = toolName + " [--role <desk role>] -- <kubectl args...>"
	set := cli.Declare(root, cli.Binding{Key: "role", Kind: cli.String, Flag: "role", Default: "", Usage: "desk `role` recorded in the audit line"})
	root.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 && cmd.ArgsLenAtDash() != 0 {
			return fmt.Errorf("unknown command %q; kubectl arguments follow --", args[0])
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.ArgsLenAtDash() < 0 {
			_, _ = fmt.Fprintf(stderr, "%s: refused: choose doctor, whoami, or -- <kubectl args...>\n", toolName)
			return exitErr(deskkit.ExitRefused)
		}
		v, err := set.Resolve(cli.Inputs{})
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "%s: refused: %v\n", toolName, err)
			return exitErr(deskkit.ExitRefused)
		}
		role := v.String("role")
		if role != "" && !roleRE.MatchString(role) {
			_, _ = fmt.Fprintf(stderr, "%s: refused: --role %q is not a desk role name\n", toolName, role)
			return exitErr(deskkit.ExitRefused)
		}
		return codeErr(runKubectl(role, args, stdout, stderr))
	}

	doctor := &cobra.Command{Use: "doctor", Short: "Assert the service account's RBAC; exit 6 on drift", Args: cobra.NoArgs}
	dset := cli.Declare(doctor, cli.Binding{Key: "json", Kind: cli.Bool, Flag: "json", Default: false, Usage: "print the report as JSON"})
	doctor.RunE = func(*cobra.Command, []string) error {
		v, err := dset.Resolve(cli.Inputs{})
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "%s: refused: %v\n", toolName, err)
			return exitErr(deskkit.ExitRefused)
		}
		c, cr, code := preflight(stderr, false)
		if code != deskkit.ExitOK {
			return exitErr(code)
		}
		return codeErr(runDoctor(c, cr, v.Bool("json"), stdout, stderr))
	}

	whoami := &cobra.Command{Use: "whoami", Short: "Show the checked identity deskkube would use", Args: cobra.NoArgs}
	whoami.RunE = func(*cobra.Command, []string) error {
		c, cr, code := preflight(stderr, false)
		if code != deskkit.ExitOK {
			return exitErr(code)
		}
		writes := "off"
		if c.writes {
			writes = "on"
		}
		token := "valid"
		if cr.soon() {
			token = "valid, expires within 24h"
		}
		_, _ = fmt.Fprintf(stdout, "kubeconfig: %s\nuser: %s\nserver: %s\ntoken: %s\ntest namespace: %s\nwrites: %s\nnamespace globs: %s\n",
			cr.path, cr.user, cr.server, token, c.testNS, writes, strings.Join(c.globs, ","))
		return nil
	}
	root.AddCommand(doctor, whoami)
	return root
}

// execute runs one invocation against a fresh command tree.
func execute(args []string, stdout, stderr io.Writer) int {
	return cli.Run(func() *cobra.Command { return newTree(stdout, stderr) }, args, cli.Options{
		IO:              cli.IO{Out: stdout, Err: stderr},
		Version:         versionLine(),
		VersionTemplate: "{{.Version}}\n",
		UsageExit:       deskkit.ExitRefused,
	})
}

// preflight runs the stop flags (exit 3), the config and credential checks (exit 6) and, for
// a non-doctor call, the drift state (exit 6). It prints the one expiry warning.
func preflight(stderr io.Writer, refuseOnDrift bool) (*config, *cred, int) {
	if err := deskkit.Guard(); err != nil {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return nil, nil, deskkit.ExitCodeOf(err)
	}
	c, err := loadConfig()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", toolName, err)
		return nil, nil, deskkit.ExitCodeOf(err)
	}
	if refuseOnDrift {
		armed, err := driftArmed()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "%s: cannot read the drift state: %v\n", toolName, err)
			return nil, nil, deskkit.ExitUnverifiable
		}
		if armed {
			_, _ = fmt.Fprintf(stderr, "%s: refused: the last doctor found RBAC drift; run %s doctor until it passes\n", toolName, toolName)
			return nil, nil, deskkit.ExitUnverifiable
		}
	}
	cr, err := checkCred(c.kubeconfig)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", toolName, err)
		return nil, nil, deskkit.ExitCodeOf(err)
	}
	if cr.soon() {
		_, _ = fmt.Fprintf(stderr, "%s: warning: the kubeconfig token expires within 24h\n", toolName)
	}
	return c, cr, deskkit.ExitOK
}

// runKubectl is the pass-through: preflight, argv policy, audit, exec.
func runKubectl(role string, args []string, stdout, stderr io.Writer) int {
	c, cr, code := preflight(stderr, true)
	if code != deskkit.ExitOK {
		return code
	}
	cl, perr := classify(args, c)
	line := auditLine{Phase: "start", Role: role, Argv: args, TokenExpiry: cr.expiryLabel()}
	if cl != nil {
		line.Namespace, line.VerbClass = cl.namespace, cl.class
	}
	if perr != nil {
		line.VerbClass = classRefused // a refused read or write is recorded as refused, not by its verb
	}
	var kargv []string
	var serr error
	if perr == nil {
		var cleanup func()
		if kargv, cleanup, serr = kubectlArgv(cl); serr == nil {
			defer cleanup()
			line.KubectlArgv = kargv
		}
	}
	if err := writeAudit(line); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: cannot write %s: %v\n", toolName, logName, err)
		return deskkit.ExitUnverifiable
	}
	exit := deskkit.ExitOK
	var rf *refusal
	switch {
	case errors.As(perr, &rf):
		_, _ = fmt.Fprintf(stderr, "%s: refused: %s\n", toolName, rf.msg)
		exit = deskkit.ExitRefused
	case perr != nil:
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", toolName, perr)
		exit = deskkit.ExitRefused
	case serr != nil:
		_, _ = fmt.Fprintf(stderr, "%s: cannot stage the checked manifests: %v\n", toolName, serr)
		exit = deskkit.ExitUnverifiable
	default:
		exit = passThrough(c, cr, kargv, stdout, stderr)
	}
	line.Phase, line.Exit = "end", &exit
	if err := writeAudit(line); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: cannot write %s: %v\n", toolName, logName, err)
		if exit == deskkit.ExitOK {
			return deskkit.ExitUnverifiable
		}
	}
	return exit
}

// kubectlArgv builds the argv kubectl runs with, from deskkube's own reading of the caller's
// argv. A read runs with that reading as it is. A write's checked -f objects are staged, one per
// file, in a fresh private directory, and named by --filename where the caller's first -f was,
// in place of every caller -f value; the write also gets a discovery cache of its own in that
// directory. kubectl so acts on the objects deskkube checked, read once. cleanup removes the
// directory.
func kubectlArgv(cl *call) (argv []string, cleanup func(), err error) {
	if cl.class != classWrite {
		return cl.argv, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "deskkube-")
	if err != nil {
		return nil, nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	// kubectl reads a -f value as a CSV list, so a staging path must hold no comma or quote.
	if strings.ContainsAny(dir, ",\"\r\n") {
		cleanup()
		return nil, nil, fmt.Errorf("staging directory %q holds a comma, quote or line break", dir)
	}
	var staged []string
	for k, obj := range cl.objects {
		p := filepath.Join(dir, fmt.Sprintf("%03d.json", k))
		if err := os.WriteFile(p, obj, 0o600); err != nil {
			cleanup()
			return nil, nil, err
		}
		staged = append(staged, "--filename="+p)
	}
	skip := map[int]bool{}
	for _, k := range cl.files {
		skip[k] = true
	}
	argv = append(append([]string{}, cl.argv[:cl.nverb]...), "--cache-dir="+filepath.Join(dir, "cache"))
	for k := cl.nverb; k < len(cl.argv); k++ {
		if len(cl.files) > 0 && k == cl.files[0] {
			argv = append(argv, staged...)
		}
		if !skip[k] {
			argv = append(argv, cl.argv[k])
		}
	}
	return argv, cleanup, nil
}

// passThrough runs the configured kubectl with the checked kubeconfig and a scrubbed
// environment. kubectl's own failure is exit 1; a kubectl that cannot start is exit 6.
func passThrough(c *config, cr *cred, args []string, stdout, stderr io.Writer) int {
	cmd := exec.Command(c.kubectl, args...) // #nosec G204 -- the adopter-configured absolute kubectl path; no shell
	cmd.Env = kubectlEnv(os.Environ(), cr.path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	err := cmd.Run()
	if err == nil {
		return deskkit.ExitOK
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return 1
	}
	_, _ = fmt.Fprintf(stderr, "%s: cannot run %s: %v\n", toolName, c.kubectl, err)
	return deskkit.ExitUnverifiable
}

// kubectlEnv drops every KUBECTL_* variable, KUBECONFIG and the proxy overrides, turns off
// kubectl's user preferences file (which can add default flags), and sets KUBECONFIG to the
// checked file.
func kubectlEnv(env []string, kubeconfig string) []string {
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		u := strings.ToUpper(k)
		switch {
		case strings.HasPrefix(u, "KUBECTL_"), u == "KUBECONFIG", u == "KUBERC",
			u == "HTTP_PROXY", u == "HTTPS_PROXY", u == "NO_PROXY", u == "ALL_PROXY":
			continue
		case u == "SSL_CERT_FILE", u == "SSL_CERT_DIR":
			continue // trust roots: with no CA in the kubeconfig they would pick the server's anchor
		case u == "KUBECACHEDIR":
			continue // a discovery cache the caller chose would decide how kubectl maps kinds
		case u == "KUBE_EDITOR", u == "EDITOR":
			continue // no editor may change an object after the check (--edit is refused too)
		}
		out = append(out, kv)
	}
	return append(out, "KUBECONFIG="+kubeconfig, "KUBERC=off")
}
