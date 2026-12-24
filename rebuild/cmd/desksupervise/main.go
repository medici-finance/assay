// desksupervise watches the dispatched runs of a repository: it stops the ones whose work is settled, frees the claims of
// those that never started or went silent, and reports the rest.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	verbs := map[string]func(*options) (string, error){"tick": tick, "run": watch, "stop": stop, "status": status}
	kit.Main(kit.Command{Name: "desksupervise", Usage: usage, Report: kit.PrintError, Run: func(args []string) error {
		verb := verbs[args[0]]
		if verb == nil {
			fmt.Fprintf(os.Stderr, "desksupervise: unknown subcommand %q\n\n%s\n", args[0], usage)
			return kit.Exit(kit.ExitRefused)
		}
		if args[0] == "stop" && wantsHelp(args[1:]) {
			fmt.Println(stopUsage)
			return nil
		}
		o := newOptions(args[0], args[1:])
		detail, err := verb(o)
		result := kit.ResultForError(err)
		if err != nil {
			detail = err.Error()
		} else if o.idle {
			result = kit.ResultNoop
		}
		_ = kit.Log(kit.Entry{Tool: "desksupervise", Verb: args[0], Result: result, Detail: detail, Repo: o.audited,
			ArgsDigest: kit.ArgsDigest(os.Args[1:])})
		return err
	}})
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			return true
		}
	}
	return false
}

// options are the arguments of one verb, and what its audit line says of the run.
type options struct {
	*flag.FlagSet
	args    []string
	root    string
	repo    string
	dry     bool
	limit   int
	clock   string
	now     time.Time
	claims  string // files that stand in for the live reads
	seen    string
	audited string // the repository, once the arguments are known to be good
	idle    bool   // there was nothing to look at
}

func newOptions(verb string, args []string) *options {
	o := &options{FlagSet: flag.NewFlagSet(verb, flag.ContinueOnError), args: args}
	o.SetOutput(io.Discard)
	if verb == "stop" {
		return o
	}
	o.StringVar(&o.root, "root", "", "repo root to read a live claim tool against (default: cwd)")
	o.StringVar(&o.repo, "repo", "", "owner/name of the repo whose dispatch claims to read")
	if verb != "status" {
		o.BoolVar(&o.dry, "dry-run", false, "classify and print only")
		o.IntVar(&o.limit, "limit", 50, "maximum live claim payloads at a time (1..500)")
	}
	if verb != "run" {
		o.StringVar(&o.clock, "now", "", "RFC3339 clock override, for the Verify fixtures only")
		o.StringVar(&o.claims, "claims-fixture", "", "JSON array of claim records")
		o.StringVar(&o.seen, "observations-fixture", "", "JSON object keyed by claim key")
	}
	return o
}

func (o *options) parse(verb string) error {
	if err := o.Parse(o.args); err != nil {
		return kit.Refused("refused: bad flags: " + err.Error())
	}
	if o.NArg() != 0 {
		return kit.Refused("refused: " + verb + " takes no positional arguments")
	}
	if (o.claims == "") != (o.seen == "") {
		return kit.Refused("refused: --claims-fixture and --observations-fixture are given together or not at all")
	}
	return nil
}

func (o *options) checkLimit() error {
	if o.limit < 1 || o.limit > 500 {
		return kit.Refused("refused: --limit must be between 1 and 500")
	}
	return nil
}

func (o *options) readClock() error {
	o.audited, o.now = o.repo, time.Now().UTC()
	if o.clock == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, o.clock)
	if err != nil {
		return kit.Refused("refused: --now " + o.clock + " is not RFC3339")
	}
	o.now = t
	return nil
}

func (o *options) dir() (string, error) {
	if o.root != "" {
		return o.root, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", kit.Unverifiable("cannot resolve working directory", err)
	}
	return wd, nil
}

func tick(o *options) (string, error) {
	after := o.String("after", "", "resume strictly after this claim key")
	if err := o.parse("tick"); err != nil {
		return "", err
	}
	if err := o.checkLimit(); err != nil {
		return "", err
	}
	if o.claims == "" && strings.TrimSpace(o.repo) == "" {
		return "", kit.Refused("refused: tick needs --repo OWNER/NAME")
	}
	if err := o.readClock(); err != nil {
		return "", err
	}
	pol, err := loadPolicy()
	if err != nil {
		return "", err
	}
	p := pass{now: o.now, dry: o.dry, policy: pol}
	var claims []claimRecord
	part := false
	if o.claims != "" {
		if claims, err = loadClaims(o.claims); err != nil {
			return "", err
		}
		if p.look, err = fixtureLook(o.seen); err != nil {
			return "", err
		}
		p.judge = fixtureJudge
	} else {
		dir, err := o.dir()
		if err != nil {
			return "", err
		}
		live, next, err := liveClaims(o.repo, o.limit, *after)
		if next != "" {
			fmt.Fprintf(os.Stderr, "claims-page incomplete: resume with --after %s --limit %d\n", next, o.limit)
		}
		if err != nil {
			return "", err
		}
		claims, part = live, next != "" || *after != ""
		p.look, p.judge = newProbes().look, liveJudge(dir)
	}
	if err := p.run(claims); err != nil {
		return "", err
	}
	total, blind := len(p.reconciled)+len(p.swept), p.blind()
	o.idle = total == 0
	if blind > 0 {
		return "", kit.Unverifiable(fmt.Sprintf("%d of %d claim(s) were COULD-NOT-CHECK — the tick ran, the reading is incomplete", blind, total), nil)
	}
	if part {
		return "", kit.Unverifiable("claim inventory was a partial page; use the reported continuation when present", nil)
	}
	return fmt.Sprintf("%d claim(s) classified (%d reconciled), blind=false, dry-run=%t", total, len(p.reconciled), o.dry), nil
}

// watch is tick again and again, one page of claims at a time.
func watch(o *options) (string, error) {
	every := o.String("interval", "", "sweep every interval (e.g. 5m) — required")
	if err := o.parse("run"); err != nil {
		return "", err
	}
	if *every == "" {
		return "", kit.Refused("refused: run needs --interval (e.g. 5m)")
	}
	interval, err := time.ParseDuration(*every)
	if err != nil {
		return "", kit.Refused("refused: --interval " + *every + " is not a valid duration (e.g. 5m)")
	}
	if interval <= 0 {
		return "", kit.Refused("refused: --interval must be positive: " + *every)
	}
	if strings.TrimSpace(o.repo) == "" {
		return "", kit.Refused("refused: run needs --repo OWNER/NAME")
	}
	if err := o.checkLimit(); err != nil {
		return "", err
	}
	o.audited = o.repo
	dir, err := o.dir()
	if err != nil {
		return "", err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	probes := newProbes() // remembers where each branch was, from one tick to the next
	after := ""
	var alive, reclaimed, blocked, blind, stopped int
	for ticks := 1; ; ticks++ {
		if err := kit.Guard(); err != nil {
			fmt.Printf("%s desksupervise run: halting loop — %s\n", stamp(time.Now()), err)
			return "", err
		}
		pol, err := loadPolicy()
		if err != nil {
			return "", err
		}
		p := pass{now: time.Now().UTC(), dry: o.dry, policy: pol, look: probes.look, judge: liveJudge(dir)}
		claims, next, err := liveClaims(o.repo, o.limit, after)
		if err != nil {
			return "", err
		}
		if err := p.run(claims); err != nil {
			return "", err
		}
		part := after != "" || next != ""
		if after = next; part {
			fmt.Fprintf(os.Stderr, "claims-page partial: next_after=%q limit=%d; continuing next interval\n", next, o.limit)
		}
		if err := p.save(part); err != nil {
			fmt.Fprintf(os.Stderr, "%s desksupervise run: WARNING: %v\n", stamp(time.Now()), err)
		}
		blind += p.blind()
		for _, r := range p.reconciled {
			if !r.blind {
				stopped++
			}
		}
		for _, r := range p.swept {
			switch {
			case r.blind:
			case r.action == actReclaim:
				reclaimed++
			case r.action == actBlocked:
				blocked++
			default:
				alive++
			}
		}
		total := len(p.swept) + len(p.reconciled)
		resolved := fmt.Sprintf("all %d resolved", total)
		if part || p.blind() > 0 {
			resolved = fmt.Sprintf("some of %d unresolved (BLIND)", total)
		}
		fmt.Printf("%s desksupervise run tick %d: %d claim(s), %s\n", stamp(time.Now()), ticks, total, resolved)
		select {
		case <-signals:
			fmt.Printf("%s desksupervise run: shutdown signal — exiting after %d tick(s)\n", stamp(time.Now()), ticks)
			return fmt.Sprintf("interval=%s: %d tick(s), alive=%d reclaimed=%d blocked-timeout=%d blind=%d reconciled-stopped=%d, stopped by signal",
				interval, ticks, alive, reclaimed, blocked, blind, stopped), nil
		case <-time.After(interval):
		}
	}
}

func stop(o *options) (string, error) {
	if len(o.args) == 0 || strings.HasPrefix(o.args[0], "-") {
		return "", kit.Refused("refused: stop needs a <key> as its first argument (the run's claim key)")
	}
	key := o.args[0]
	reason := o.String("reason", "", "why this run is stopped (required)")
	if err := o.Parse(o.args[1:]); err != nil {
		return "", kit.Refused("refused: bad flags: " + err.Error())
	}
	if o.NArg() != 0 {
		return "", kit.Refused("refused: stop takes exactly one <key> and --reason: unexpected " + strings.Join(o.Args(), " "))
	}
	why := strings.TrimSpace(*reason)
	if why == "" {
		return "", kit.Refused("refused: stop needs --reason \"...\" — a per-run stop with no stated cause is one nobody can act on")
	}
	if err := kit.ArmRunStop(key, *reason); err != nil {
		return "", kit.Unverifiable("could not arm the per-run stop for "+key, err)
	}
	fmt.Printf("armed per-run stop for %s (%s) — deskkit.Guard refuses this run's next verb\n", key, kit.RunStopFlagName(key))
	first, _, _ := strings.Cut(why, "\n")
	return fmt.Sprintf("armed STOP.run.%s: %s", key, strings.TrimSpace(first)), nil
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
