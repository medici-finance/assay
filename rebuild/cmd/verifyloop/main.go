// verifyloop plans what the verify desk may dispatch now, and runs the Verify rows that need no judgement.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

const role = "verifier"

var verbs = []string{"plan", "verdict"}

var phases = strings.Fields(`startup guard preflight queue-scan blocker pending-discovery pending-evidence attestation base-queue
	classify render rows sign association association-root association-registry`)

func main() {
	ctx := perfrec.ResolveContext(perfrec.ContextInput{})
	os.Exit(kit.PerfRunMeasured("verifyloop", verbs, os.Args[1:], func(args []string, s *perfrec.Session) (int, perfrec.Context) {
		if s != nil {
			s.SelectContext(ctx)
		}
		return run(args, s, ctx), ctx
	}, phases...))
}

func run(args []string, s *perfrec.Session, ctx perfrec.Context) int {
	stop := s.Phase("startup")
	active := kit.Startup(os.Stderr)
	stop()
	if !active {
		return kit.ExitUnverifiable
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("verifyloop"))
		return kit.ExitOK
	}
	if len(args) == 0 || slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		fmt.Fprintln(os.Stderr, usage)
		if len(args) == 0 {
			return kit.ExitRefused
		}
		return kit.ExitOK
	}
	stop = s.Phase("guard")
	err := kit.Guard()
	stop()
	if err == nil {
		kit.WarnIfUnpinned(os.Stderr)
		err = dispatch(args, s, ctx)
	}
	if err == nil {
		return kit.ExitOK
	}
	fmt.Fprintln(os.Stderr, err)
	return kit.ExitCodeOf(err)
}

func dispatch(args []string, s *perfrec.Session, ctx perfrec.Context) error {
	switch args[0] {
	case "--dry-run", "-dry-run":
		kit.PerfCommand(verbs, "verdict")
		return verdict(args, s)
	case "verdict":
		return verdict(args[1:], s)
	case "plan":
		return plan(args[1:], s, ctx)
	}
	return kit.Refusedf("verifyloop: unknown subcommand %q\n\n%s", args[0], usage)
}

// planner reads the queue of one root, or of every configured one.
type planner struct {
	session     *perfrec.Session
	root, home  string // the root that was named and its repository
	sha, runner string
	now         time.Time
	states      states
	reads       *reads // nil when the forge may not be read
	pass        *verifier.Pass
	worlds      map[string]*preflight.World // what each root was admitted with
}

func plan(args []string, s *perfrec.Session, ctx perfrec.Context) error {
	p := &planner{session: s, states: offline{}, pass: &verifier.Pass{Session: s}, worlds: map[string]*preflight.World{}}
	named, given := rootFlag(args)
	all := !given && strings.TrimSpace(os.Getenv(kit.EnvRoots)) != ""
	stop := s.Phase("preflight")
	var err error
	if !all {
		err = p.admit(named)
	}
	if err == nil {
		err = checkRunners()
	}
	stop()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.StringVar(&p.root, "root", ".", "repo root to scan for the Awaiting queue")
	fs.StringVar(&p.sha, "sha", "", "merged-main target SHA verifiers run against")
	fs.StringVar(&p.runner, "runner", "", "this session's runner identity (author!=runner guard)")
	noForge := fs.Bool("no-forge", false, "read neither blockers nor pending Evidence: unread observations are could-not-check")
	asJSON := fs.Bool("json", false, "emit the plan as one JSON document on stdout (diagnostics go to stderr)")
	baseQueue := fs.Bool("base-queue", false, "compose statusgen's canonical queue classification under the overlays (it can only demote)")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("bad flags: " + err.Error())
	}
	p.home = preflight.RepoAt(p.root)
	if !*noForge {
		p.reads = &reads{session: s, watch: forge.ObserverFor(ctx, s, perfrec.OriginDirect), forges: map[forge.Repo]opened{},
			states: map[outcome.Blocker]seen{}, changes: map[forge.Repo]*changes{}}
		p.states = p.reads
	}
	doc, err := p.document(all, *baseQueue)
	if err != nil {
		return err
	}
	defer s.Phase("render")()
	if *asJSON {
		out, err := json.MarshalIndent(doc, "", "  ")
		if err == nil {
			_, err = fmt.Printf("%s\n", out)
		}
		if err != nil {
			return kit.Unverifiable("cannot render the plan as JSON", err)
		}
		for _, g := range doc.Gaps {
			fmt.Fprintln(os.Stderr, "verifyloop plan: "+field(g))
		}
	} else {
		doc.print()
	}
	switch {
	case doc.Skipped > 0:
		return kit.Unverifiable(fmt.Sprintf("%d configured root(s) skipped (preflight red or unreadable) — this plan is not the whole queue", doc.Skipped), nil)
	case !doc.Complete:
		return kit.Unverifiable(fmt.Sprintf("the plan is incomplete (%d gap(s): %s) — this plan is not the whole queue",
			len(doc.Gaps), field(strings.Join(doc.Gaps, "; "))), nil)
	}
	return nil
}

// rootFlag finds --root before the arguments are parsed.
func rootFlag(args []string) (root string, given bool) {
	for i, a := range args {
		name, v, inline := strings.Cut(a, "=")
		if name != "--root" && name != "-root" {
			continue
		}
		if given = true; inline {
			return v, true
		}
		if i+1 < len(args) {
			return args[i+1], true
		}
	}
	return ".", given
}

func abs(root string) string {
	if a, err := filepath.Abs(cmp.Or(root, ".")); err == nil {
		return a
	}
	return root
}

// admit checks a root before anything is read of it, and keeps what it was admitted with.
func (p *planner) admit(root string) error {
	report := preflight.Request{Role: role, Root: root, Dir: root, Remote: "origin", World: &preflight.WorldSpec{}}.Run()
	p.worlds[abs(root)] = report.World
	return report.Err()
}

const runnersFile = "ASSAY_RUNNER_TABLE"

// tiers a runner may be configured for, by the end of their variable's name.
var tiers = []string{"cheap", "local", "session"}

type RunnerEntry struct {
	Cmd     []string `json:"cmd"`
	Model   string   `json:"model"`
	Pin     string   `json:"pin"`
	Isolate *bool    `json:"isolate,omitempty"`
}

// checkRunners refuses a configured table of runners that is not safe to use, or has none for the tier this desk dispatches.
func checkRunners() error {
	refuse := func(format string, a ...any) error { return kit.Refusedf("runner table: "+format, a...) }
	entries := map[string]RunnerEntry{}
	decode := func(what string, raw []byte, v any) error {
		if err := json.Unmarshal(raw, v); err != nil {
			return refuse("%s is not valid JSON: %s", what, kit.OldNames(err, "main.", "runnertable."))
		}
		return nil
	}
	if file := strings.TrimSpace(os.Getenv(runnersFile)); file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			return kit.Unverifiable("runner table: cannot read "+runnersFile+" file "+file, err)
		}
		if err := decode(file, raw, &entries); err != nil {
			return err
		}
		if len(entries) == 0 {
			return refuse("no runner entries configured (set %s or ASSAY_RUNNER_<TIER>)", runnersFile)
		}
	} else {
		for _, tier := range tiers {
			name := "ASSAY_RUNNER_" + strings.ToUpper(tier)
			if raw := strings.TrimSpace(os.Getenv(name)); raw != "" {
				var e RunnerEntry
				if err := decode(name, []byte(raw), &e); err != nil {
					return err
				}
				entries[tier] = e
			}
		}
		if len(entries) == 0 {
			return nil
		}
	}
	for _, tier := range kit.SortedKeys(entries) {
		switch e := entries[tier]; {
		case !slices.Contains(tiers, tier):
			return refuse("unknown/non-dispatchable tier key %q — refusing (dispatchable tiers are local, cheap, session; human is "+
				"non-dispatchable and routes via Land)", tier)
		case len(e.Cmd) == 0 || strings.TrimSpace(e.Cmd[0]) == "":
			return refuse("tier %q has no cmd — refusing (a runner that reaches the network needs an explicit command)", tier)
		case strings.TrimSpace(e.Pin) == "":
			return refuse("tier %q runner %v has no version pin — refusing (pinning is mandatory; an unpinned runner is a config error, "+
				"spec §7.3, same posture as .assay-versions)", tier, e.Cmd)
		case e.Isolate != nil && !*e.Isolate:
			return refuse("tier %q runner %v declares isolate=false — REFUSED (a runner that cannot isolate the implementer refuses the "+
				"work; isolation never silently degrades to a shared checkout — C floor)", tier, e.Cmd)
		}
	}
	if _, ok := entries["local"]; !ok {
		return refuse("tier %q is reachable (a TierPolicy decision can emit it) but has no configured runner — refusing to boot (an "+
			"unconfigured reachable tier is a startup error, not a dispatch-time surprise)", "local")
	}
	return nil
}

var errOffline = errors.New("forge reads disabled; pending Evidence could not be checked")
