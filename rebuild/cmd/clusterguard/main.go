// clusterguard stands on PATH in front of the cluster CLIs. Desk sessions are refused unless an operator opted in.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const usage = `clusterguard — exec-boundary shim for cluster CLIs

Installed as a directory of symlinks (one per shimmed CLI) that desk sessions
put on the FRONT of PATH. Every shimmed CLI then resolves to this binary, which
refuses the call unless an operator shell exported the opt-in, records both
verdicts, and otherwise execs the real CLI further along PATH.

  ASSAY_ALLOW_CLUSTER unset    every shimmed CLI is refused (exit 5)
  ASSAY_ALLOW_CLUSTER=1        read-only verbs pass; mutating verbs are refused
  ASSAY_ALLOW_CLUSTER=mutate   every verb passes

Exit: 0 passed through · 3 stop flag armed · 5 refused · 6 unverifiable.
`

const optIn = "ASSAY_ALLOW_CLUSTER"

// guardedCLI says which calls of one CLI only read. Whatever it does not list counts as mutating.
type guardedCLI struct {
	readOnly   []string
	bareOnly   []string            // read-only verbs that mutate when given a positional argument
	verbFlags  map[string][]string // read-only verbs that take only these flags, besides valueFlags
	valueFlags []string            // global flags that consume the next argument
}

var (
	shimmed = []string{"kubectl", "flux", "helm", "talosctl", "k9s"}

	guards = map[string]guardedCLI{
		"kubectl": {
			readOnly: words("get describe logs top explain events api-resources api-versions cluster-info version diff"),
			valueFlags: words("-n --namespace --context --cluster --kubeconfig --user --server -s --as --as-group --token " +
				"--request-timeout --cache-dir --tls-server-name"),
		},
		"helm": {
			readOnly: words("list status get show search history template lint env version"),
			valueFlags: words("-n --namespace --kube-context --kubeconfig --kube-apiserver --kube-token --registry-config " +
				"--repository-config"),
		},
		"flux": {
			readOnly:   words("get logs check diff tree events stats version"),
			valueFlags: words("-n --namespace --context --kubeconfig --timeout --cluster --kube-api-burst --kube-api-qps"),
		},
		"talosctl": {
			readOnly: words("get list read dmesg health containers logs memory disks services stats time version"),
			bareOnly: words("services"),
			verbFlags: map[string][]string{
				"health": words("--wait-timeout --control-plane-nodes --worker-nodes --init-node --k8s-endpoint")},
			valueFlags: words("-n --nodes -e --endpoints --context --talosconfig --cluster"),
		},
		"k9s": {valueFlags: words("-n --namespace --context --kubeconfig -c --command")},
	}
)

func words(s string) []string { return strings.Fields(s) }

func main() {
	os.Exit(kit.PerfRun("clusterguard", nil, os.Args[1:], func(args []string) int { return run(filepath.Base(os.Args[0]), args) }))
}

func run(name string, args []string) int {
	if name == "clusterguard" || strings.HasPrefix(name, "clusterguard.") {
		if len(args) > 0 && (args[0] == "--version" || args[0] == "-version") {
			fmt.Println(kit.VersionLine("clusterguard"))
		} else {
			fmt.Printf("%sshimmed CLIs: %s\n", usage, strings.Join(shimmed, " "))
		}
		return kit.ExitOK
	}
	say := func(format string, a ...any) { fmt.Fprintf(os.Stderr, "clusterguard: "+format+"\n", a...) }
	guard, ok := guards[name]
	if !ok {
		say("invoked as %q, which is not one of the CLIs this guard stands in front of (%s). Refusing to exec anything: a shim "+
			"symlink the guard cannot classify is a misconfiguration, and guessing which binary was meant is exactly the "+
			"pass-through this control exists to deny.", name, strings.Join(shimmed, ", "))
		return kit.ExitUnverifiable
	}
	call := classify(guard, args)
	if err := kit.Guard(); err != nil {
		record(name, "refused", scanned{})
		say("%v. A stop flag NEVER opens this guard — cluster CLIs stay refused while it is armed. To uninstall the guard, "+
			"take the shim directory off PATH.", err)
		return kit.ExitCodeOf(err)
	}
	if why := refusal(name, guard, call); why != "" {
		record(name, "refused", call)
		say("refused %s %s — %s", name, strings.Join(redacted(args), " "), why)
		say("this is exit %d, a REFUSAL. It is not a fallback trigger: do not reach the same CLI by absolute path, by a rebuilt "+
			"PATH, or through another tool. Recorded in %s.", kit.ExitRefused, logPath())
		return kit.ExitRefused
	}
	self, err := os.Executable()
	if err != nil {
		record(name, "refused", call)
		say("cannot resolve this executable (%v) — refusing rather than risking a pass-through that re-execs the guard itself", err)
		return kit.ExitUnverifiable
	}
	real, err := realCLI(name, self)
	if err != nil {
		record(name, "refused", call)
		say("%v", err)
		return kit.ExitCodeOf(err)
	}
	record(name, "allowed", call)
	cmd := exec.Command(real, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err == nil {
		return kit.ExitOK
	} else if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	say("%s could not be started: %v", real, err)
	return kit.ExitUnverifiable
}

// scanned is what the arguments say about a call.
type scanned struct {
	verb     string
	readOnly bool
	unlisted string // a flag of unknown arity before the verb, which is then unknown too
	badArg   string // an argument that a verb with a flag list does not take
}

func classify(g guardedCLI, args []string) (c scanned) {
	at := 0
	for ; at < len(args); at++ {
		a := args[at]
		if a == "--" {
			return c
		}
		if !strings.HasPrefix(a, "-") {
			c.verb = a
			break
		}
		if strings.Contains(a, "=") {
			continue
		}
		if !slices.Contains(g.valueFlags, a) {
			c.unlisted = a
			return c
		}
		at++
	}
	if at >= len(args) {
		return scanned{}
	}
	c.readOnly = slices.Contains(g.readOnly, c.verb)
	if slices.Contains(g.bareOnly, c.verb) && g.hasPositional(args[at+1:]) {
		c.readOnly = false
	}
	if flags, listed := g.verbFlags[c.verb]; listed {
		for _, part := range [][]string{args[:at], args[at+1:]} {
			if c.badArg == "" {
				c.badArg = g.unknownArg(flags, part)
			}
		}
		c.readOnly = c.readOnly && c.badArg == ""
	}
	return c
}

func (g guardedCLI) hasPositional(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return i+1 < len(args)
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			return true
		}
		if slices.Contains(g.valueFlags, a) {
			i++
		}
	}
	return false
}

func (g guardedCLI) unknownArg(flags, args []string) string {
	for i := 0; i < len(args); i++ {
		name, _, inline := strings.Cut(args[i], "=")
		if !slices.Contains(flags, name) && !slices.Contains(g.valueFlags, name) {
			return args[i]
		}
		if !inline && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
		}
	}
	return ""
}

// refusal weighs the call against the opt-in, and is empty when it may pass.
func refusal(cli string, g guardedCLI, c scanned) string {
	const operator = "An operator who means to mutate the cluster exports " + optIn + "=mutate deliberately."
	switch strings.ToLower(strings.TrimSpace(os.Getenv(optIn))) {
	case "mutate", "rw", "write":
		return ""
	case "1", "ro", "read-only", "readonly":
	case "":
		return "desk sessions are offline-by-default: the cluster CLIs on this PATH resolve to clusterguard, which refuses unless " +
			"an OPERATOR shell exported " + optIn + " (=1 for read-only verbs, =mutate for everything). A desk window, a " +
			"dispatched worker, or a script they run must never export it."
	default:
		return optIn + " is set to a value this guard does not recognise. Accepted: 1 (or read-only) for read-only verbs, mutate " +
			"for everything. An unrecognised value is refused rather than read as either yes or no."
	}
	const level = optIn + " is exported at the read-only level, and "
	switch {
	case c.readOnly:
		return ""
	case c.unlisted != "" && len(g.readOnly) > 0:
		return fmt.Sprintf(level+"the flag %q comes before the subcommand but is not one whose arity this guard knows: it may "+
			"consume the next argument, so the subcommand cannot be established and the call is treated as mutating. Write it as "+
			"%s=<value> (or move it after the subcommand) to have the call classified; an operator who means to mutate the "+
			"cluster exports %s=mutate deliberately.", c.unlisted, c.unlisted, optIn)
	case slices.Contains(g.bareOnly, c.verb):
		return fmt.Sprintf(level+"%q is on %s's read-only allowlist only in its bare form: a positional argument after it is not "+
			"classified, so the call is treated as mutating. "+operator, c.verb, cli)
	case c.badArg != "":
		return fmt.Sprintf(level+"%q is on %s's read-only allowlist only with the flags this guard classifies for it: the argument "+
			"%q (before or after it) is not one of them, so the call is treated as mutating. "+operator, c.verb, cli, c.badArg)
	}
	return fmt.Sprintf(level+"%q is not on %s's read-only allowlist (a verb the guard does not classify is treated as mutating). "+
		operator, c.shown(), cli)
}

func (c scanned) shown() string {
	if c.verb == "" {
		return "(no subcommand)"
	}
	return c.verb
}

// realCLI is the first match on PATH that is not this guard.
func realCLI(cli, self string) (string, error) {
	guard, err := os.Stat(self)
	if err != nil {
		return "", kit.Unverifiable("cannot identify this executable, so pass-through cannot be proven not to re-exec the guard itself", err)
	}
	skipped, plural := 0, "ies"
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		path := filepath.Join(dir, cli)
		info, err := os.Stat(path)
		if dir == "" || err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		if !os.SameFile(info, guard) {
			return path, nil
		}
		skipped++
	}
	if skipped == 1 {
		plural = "y"
	}
	return "", kit.Unverifiable(fmt.Sprintf("no %s found on PATH past this guard (skipped %d shim director%s). The opt-in is exported "+
		"but there is nothing to run — refusing rather than exiting 0 on a call that never happened", cli, skipped, plural), nil)
}

// redacted hides the value of every flag whose name sounds like a credential.
func redacted(argv []string) []string {
	out := slices.Clone(argv)
	for i := 0; i < len(out); i++ {
		name, _, inline := strings.Cut(out[i], "=")
		if !strings.HasPrefix(name, "-") || !slices.ContainsFunc(words("token password secret passwd key credential"),
			func(w string) bool { return strings.Contains(strings.ToLower(name), w) }) {
			continue
		}
		if inline {
			out[i] = name + "=REDACTED"
		} else if i++; i < len(out) {
			out[i] = "REDACTED"
		}
	}
	return out
}

func logPath() string { return kit.ConfigHomeWritePath("clusterguard.log") }

func record(cli, verdict string, c scanned) {
	path := logPath()
	fail := func(what string, err error) {
		fmt.Fprintf(os.Stderr, "clusterguard: cannot %s (%v) — the verdict stands, the record does not\n", what, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fail("create the log directory", err)
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		fail("append to "+path, err)
		return
	}
	defer f.Close()
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "?"
	}
	fmt.Fprintf(f, "%s cli=%s verdict=%s verb=%s read-only=%t cwd=%s argv=%q\n", time.Now().UTC().Format(time.RFC3339),
		cli, verdict, c.shown(), c.readOnly, cwd, strings.Join(redacted(os.Args), " "))
}
