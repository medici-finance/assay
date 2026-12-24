// scanloop drains the inbound issues of the intake desk: it writes placeholder briefs for the new ones, hands the rest to a
// model, and records by which exit each left.
package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const loopName = "intake-desk"

func main() {
	declared := os.Getenv(kit.EnvLoop)
	if declared == "" {
		_ = os.Setenv(kit.EnvLoop, loopName)
	}
	verbs := map[string]func([]string) error{
		"plan": plan,
		"run":  drain,
		"land": func(args []string) error { return land(args, declared) },
	}
	kit.Main(kit.Command{Name: "scanloop", Usage: usage, Report: kit.PrintError, Run: func(args []string) error {
		if verb := verbs[args[0]]; verb != nil {
			return verb(args[1:])
		}
		fmt.Fprintf(os.Stderr, "scanloop: unknown subcommand %q\n\n%s\n", args[0], usage)
		return kit.Exit(kit.ExitRefused)
	}})
}

// options are the arguments of plan and run.
type options struct {
	root, stateDir, monitor, inbound, worktrees string
	target                                      string // where the placeholders go
	window                                      time.Duration
	now                                         time.Time
	offline, dry                                bool
	pr                                          scanPR // as the arguments name it
}

func parse(verb string, args []string) (o *options, scope []string, err error) {
	o = &options{}
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.root, "root", ".", "")
	fs.StringVar(&o.stateDir, "state-dir", "", "")
	fs.StringVar(&o.monitor, "monitor", "", "")
	fs.StringVar(&o.inbound, "inbound", "", "")
	fs.StringVar(&o.target, "scan-target", "", "")
	fs.DurationVar(&o.window, "coalesce-window", defaultWindow, "")
	fs.IntVar(&o.pr.number, "scan-pr", 0, "")
	fs.StringVar(&o.pr.branch, "scan-branch", "", "")
	now, created := fs.String("now", "", ""), fs.String("scan-pr-created", "", "")
	state := fs.String("scan-pr-state", "", "")
	if verb == "run" {
		fs.StringVar(&o.worktrees, "worktree-base", "", "")
		fs.BoolVar(&o.dry, "dry-run", false, "")
		fs.BoolVar(&o.offline, "offline", false, "")
	}
	if err := fs.Parse(args); err != nil {
		return nil, nil, kit.Refused("scanloop " + verb + ": bad flags: " + err.Error())
	}
	o.now = time.Now().UTC()
	if strings.TrimSpace(*now) != "" {
		t, err := time.Parse(time.RFC3339, *now)
		if err != nil {
			return nil, nil, kit.Refused("scanloop: --now is not RFC3339: " + err.Error())
		}
		o.now = t.UTC()
	}
	o.pr.created, o.pr.state = utc(*created), strings.TrimSpace(*state)
	if o.pr.state != "" && o.pr.state != "draft" && o.pr.state != "ready" {
		return nil, nil, kit.Refused("scanloop: --scan-pr-state must be 'draft', 'ready', or empty (unread), got " + *state)
	}
	if err := kit.ScanScopeError(); err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(o.stateDir) == "" {
		o.stateDir = cmp.Or(strings.TrimSpace(os.Getenv(envStateDir)), filepath.Join(os.TempDir(), "assay-inbound-monitor"))
	}
	return o, kit.ScanRepos(), nil
}

func (o *options) named() *scanPR {
	if o.pr.number <= 0 {
		return nil
	}
	return &o.pr
}

var targetSlug = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// findTarget settles the repository that the placeholders go to: the named one, or the origin of the checkout.
func (o *options) findTarget() error {
	if o.target = strings.TrimSpace(o.target); o.target != "" {
		if !targetSlug.MatchString(o.target) {
			return kit.Refused("scanloop: --scan-target " + o.target + " is not an owner/name repo slug")
		}
		return nil
	}
	out, err := runTool(o.root, "git", "remote", "get-url", "origin")
	if err != nil {
		return kit.Unverifiable("scanloop: cannot resolve the scan target — "+
			o.root+" has no readable `origin` remote, and a scan with no known destination is "+
			"COULD-NOT-CHECK. Pass --scan-target <owner/name>.", err)
	}
	path := strings.TrimSuffix(strings.TrimSpace(out), ".git")
	if _, rest, ok := strings.Cut(path, "://"); ok {
		if _, after, ok := strings.Cut(rest, "/"); ok {
			rest = after
		}
		path = rest
	} else {
		path = path[strings.LastIndex(path, ":")+1:]
	}
	if o.target = strings.Trim(path, "/"); !targetSlug.MatchString(o.target) {
		return kit.Unverifiable("scanloop: cannot resolve the scan target — the `origin` of "+
			o.root+" does not parse as an owner/name repo. Pass --scan-target <owner/name>.", nil)
	}
	return nil
}

func (o *options) captured(verb string) (*report, error) {
	var raw []byte
	var err error
	if o.inbound == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(o.inbound)
	}
	if err != nil {
		return nil, kit.Unverifiable("scanloop "+verb+": cannot read the captured monitor output", err)
	}
	return parseReport(string(raw)), nil
}

func (o *options) heading(scope []string, what string) (baselines, error) {
	fmt.Printf("%s\nscan scope: %d repo(s) — %s\n", what, len(scope), strings.Join(scope, ", "))
	return readBaselines(o.stateDir, scope)
}
