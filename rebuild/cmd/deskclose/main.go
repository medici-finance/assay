// deskclose closes issues and changes, and only to carry out something a human authorized.
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const (
	duplicate     = "duplicate"
	superseded    = "superseded"
	reviewRequest = "review-request"
	manifestVerb  = "manifest"
	selfWithdraw  = "self-withdraw"
	refire        = "verify-gate-refire"
	triage        = "triage"
)

var lanes = []struct {
	name string
	run  func([]string) error
}{{duplicate, runDuplicate}, {superseded, runSuperseded}, {reviewRequest, runReviewRequest}, {manifestVerb, runManifest},
	{selfWithdraw, runSelfWithdraw}, {refire, runRefire}, {triage, runTriage}}

func main() {
	kit.Main(kit.Command{Name: "deskclose", Usage: usage, Report: kit.PrintError, Run: func(args []string) error {
		if err := dispatch(args); err != nil {
			fmt.Fprintln(os.Stderr, "deskclose:", err.Error())
			return kit.Exit(kit.ExitCodeOf(err))
		}
		return nil
	}})
}

func dispatch(args []string) error {
	var names []string
	for _, l := range lanes {
		if l.name == args[0] {
			return l.run(args[1:])
		}
		names = append(names, l.name)
	}
	return kit.Refusedf("refused: unknown mode %q — the mode set is CLOSED: %s. "+
		"A close outside these lanes is not a missing feature; it is the thing R-1 declines to grant.",
		kit.StripControl(args[0]), strings.Join(names, " | "))
}

// call is one command line. The kind is empty when nothing states it.
type call struct {
	*flag.FlagSet
	repo, rulings, kindFlag string
	kind                    kit.TargetKind
	number                  int
	dry                     bool
	override                func() error
}

func newCall(verb string) *call {
	c := &call{FlagSet: flag.NewFlagSet(verb, flag.ContinueOnError)}
	c.SetOutput(os.Stderr)
	c.StringVar(&c.repo, "R", "", "owner/repo")
	c.BoolVar(&c.dry, "dry-run", false, "validate and read the remote; write nothing")
	c.StringVar(&c.rulings, "rulings", "docs/streams/issue-flow/rulings.md", "path to the rulings register carrying "+rulingID)
	c.StringVar(&c.kindFlag, "kind", "",
		"which kind of object the item number names: issue | mr (pr is an alias of mr). "+
			"Equivalent to writing the number as `!N`; required only where a project carries both kinds at one number")
	c.override, _ = scan.RegisterOverride(c, "deskclose", verb)
	return c
}

// A flag missing here has its value taken for a flag or an item when it follows as an argument of its own.
var takesValue = strings.Fields("R of by file rulings resume-from max-wait mined dispute kind by-kind of-kind because reason disposition tracker")

var itemArg = regexp.MustCompile(`^(?:[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?[#!]?\d+$`)

// split parses the flags wherever they stand and returns the item arguments.
func (c *call) split(args []string) (items []string, err error) {
	var flags []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "-") && slices.Contains(takesValue, strings.TrimLeft(a, "-")) && i+1 < len(args):
			i++
			flags = append(flags, a, args[i])
		case !strings.HasPrefix(a, "-") && itemArg.MatchString(a):
			items = append(items, a)
		default:
			flags = append(flags, a)
		}
	}
	if err := c.Parse(flags); err != nil {
		return nil, kit.Refused(c.Name() + ": " + err.Error())
	}
	return append(items, c.Args()...), c.override()
}

// item parses a command line that names one item.
func (c *call) item(args []string) error {
	items, err := c.split(args)
	if err != nil {
		return err
	}
	if len(items) != 1 {
		return kit.Refusedf("refused: %s takes exactly one item number, got %d %v", c.Name(), len(items), items)
	}
	ref, err := itemref.Parse(items[0])
	if err != nil {
		return err
	}
	if ref.Repo != "" {
		return kit.Refusedf("refused: the item number takes no owner/repo prefix (%s) — the repository is named by -R",
			kit.StripControl(items[0]))
	}
	if c.kind, err = statedKind("the item number", ref, "--kind", c.kindFlag); err != nil {
		return err
	}
	c.number = ref.Number
	return requireRepo(c.repo)
}

func statedKind(what string, ref itemref.Ref, flagName, value string) (kit.TargetKind, error) {
	var kind kit.TargetKind
	if strings.TrimSpace(value) != "" {
		var err error
		if kind, err = kit.ParseTargetKind(value); err != nil {
			return "", kit.Refusedf("refused: %s: %s", flagName, strings.TrimPrefix(err.Error(), "refused: "))
		}
	}
	return itemref.ResolveKind(what, ref, kind)
}

func requireRepo(repo string) error {
	if strings.TrimSpace(repo) == "" {
		return kit.Refused("refused: -R <owner/repo> is required")
	}
	if !kit.IsAllowedRepo(repo) {
		return kit.Refusedf("refused: %s is not in the desk's allowed repo set %v — deskclose introduces no repo list of "+
			"its own and has no flag that widens one", kit.StripControl(repo), kit.AllowedRepos())
	}
	return nil
}

// resolve reads a reference to another item, in repo unless it names its own.
func resolve(repo, ref string, kind kit.TargetKind) (itemref.Ref, error) {
	r, err := itemref.Parse(ref)
	if err == nil {
		r.Kind, err = itemref.ResolveKind(ref, r, kind)
	}
	if err != nil {
		return r, err
	}
	if r.Repo == "" {
		r.Repo = repo
	}
	return r, requireRepo(r.Repo)
}

// shown spells an item as its own forge does: a change on GitHub takes "#" too.
func shown(repo string, n int, kind kit.TargetKind) string {
	if kind == kit.TargetChange {
		if res, err := forge.KindFor(forge.RepoOf(repo)); err == nil && res.Kind == forge.KindGitHub {
			kind = ""
		}
	}
	return itemref.Ref{Repo: kit.StripControl(repo), Number: n, Kind: kind}.String()
}

func shownRef(r itemref.Ref) string { return shown(r.Repo, r.Number, r.Kind) }

const unparseable = "(an unparseable reference)"

// echo repeats a reference somebody wrote on the forge only once it parses whole.
func echo(repo, ref string) string {
	r, err := itemref.Parse(ref)
	if err != nil {
		return unparseable
	}
	if r.Repo == "" {
		r.Repo = repo
	}
	return shownRef(r)
}
