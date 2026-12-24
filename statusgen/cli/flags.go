package cli

import (
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Options is every flag. One command reads a few of them; its row says which.
type Options struct {
	Roots                                               []string
	Repo, Rev, Base, Snapshot, By                       string
	JSON, Forge, Claims, DryRun, Check, AllowEmpty      bool
	Since, Until, Cadence, Slug, Format                 string
	Weekly, Daily                                       bool
	Limit, Span, Standing, Flood                        int
	Budget                                              []string
	Brief, Delivery, PRs, Record, Ref                   string
	Sha, Runner, Outcome, Path, After, Before, Verdict  string
	Login, Target, Only, Lane, Image, Delivered         string
	Apply, Offline, Readmes, Verified, Attribution, All bool
	Token                                               string
	FailFirst, CI, Consume                              bool
	Grant, Beside                                       []string
	Timeout                                             time.Duration
	ModCache                                            string
	Interactive, Fetch                                  bool
	Text                                                map[string]string   // flags of one command, by name
	Many                                                map[string][]string // the repeatable ones
}

// common flags mean the same to every command that reads the repository.
const common = "root repo rev forge acceptance-forge forge-snapshot forge-file now"

type list struct{ to *[]string }

func (l list) String() string { return "" }
func (l list) Set(v string) error {
	if v = strings.TrimSpace(v); v == "" {
		return fmt.Errorf("the value is empty")
	}
	if !slices.Contains(*l.to, v) {
		*l.to = append(*l.to, v)
	}
	return nil
}

// flags builds the set anew: a parse writes into the call.
func (c *Call) flags(table []Command) *flag.FlagSet {
	o := &c.Options
	fs := flag.NewFlagSet("statusgen", flag.ContinueOnError)
	fs.SetOutput(c.Err)
	fs.Usage = func() {}
	str := func(p *string, names, use string) {
		for name := range strings.FieldsSeq(names) {
			fs.StringVar(p, name, *p, use)
			use = ""
		}
	}
	yes := func(p *bool, names, use string) {
		for name := range strings.FieldsSeq(names) {
			fs.BoolVar(p, name, *p, use)
			use = ""
		}
	}
	fs.Var(list{&o.Roots}, "root", "repository root; repeat it to check several together")
	str(&o.Repo, "repo", "owner/name, when the origin remote does not say it")
	str(&o.Rev, "rev", "read this commit instead of the working tree")
	o.Text, o.Many = map[string]string{}, map[string][]string{}
	for _, f := range own {
		if f.many {
			fs.Func(f.name, f.use, func(v string) error { o.Many[f.name] = append(o.Many[f.name], v); return nil })
		} else {
			fs.Func(f.name, f.use, func(v string) error { o.Text[f.name] = v; return nil })
		}
	}
	const online = "read the forge once; without it whatever needs the forge is unknown"
	if c.Command != nil && c.Command.Name == "init" {
		fs.Func("forge", "github or gitlab; without it the origin remote decides", func(v string) error { o.Text["forge"] = v; return nil })
	} else {
		yes(&o.Forge, "forge", online)
	}
	yes(&o.Forge, "acceptance-forge", online)
	str(&o.Snapshot, "forge-snapshot forge-file", "use this saved read of the forge")

	str(&o.Base, "base diff-base base-ref decision-gate-base", "compare with the merge base of this ref")
	yes(&o.JSON, "json", "answer in JSON")
	yes(&o.DryRun, "dry-run", "say what would be written and write nothing")
	yes(&o.Check, "check", "compare instead of writing; with --auto-flip-model, exit 2 when a brief is held")
	yes(&o.All, "all", "list every notice instead of counting them")
	yes(&o.AllowEmpty, "allow-empty-root", "a root without streams is not an error")
	fs.Func("now", "decide as of this time, RFC 3339", func(v string) (err error) {
		c.Now, err = time.Parse(time.RFC3339, v)
		return err
	})
	fs.Var(list{&o.Budget}, "budget", "word budget as path:words; repeatable")
	yes(&o.Interactive, "interactive", "ask the four risk questions")
	yes(&o.Fetch, "fetch", "fetch origin first")
	str(&o.By, "actor", "who is acting, as a login")

	str(&o.Since, "since", "start of the window, YYYY-MM-DD")
	str(&o.Until, "until", "end of the window, YYYY-MM-DD, not included")
	yes(&o.Weekly, "weekly", "one period a week")
	yes(&o.Daily, "daily", "one period a day")
	str(&o.Cadence, "cadence", "weekly or monthly: the last period that is over")
	fs.IntVar(&o.Limit, "dora-limit", 0, "how many of the latest timing records to read")
	fs.IntVar(&o.Standing, "standing-age-days", 0, "a finding older than this is standing")
	fs.IntVar(&o.Flood, "flood-threshold", 0, "more open findings than this is a flood")
	fs.IntVar(&o.Span, "span", 0, "how many briefs the queue shows")
	yes(&o.Claims, "role-claims", "read claims as the bound desk role")
	yes(&o.Consume, "consumer-receipts by-size", "")

	str(&o.Brief, "brief ruling-brief close-verify", "the brief, as <stream>/<NN>")
	str(&o.Ref, "ref", "the brief, in any form the repository's alias list knows")
	str(&o.Path, "brief-path", "the brief's file")
	str(&o.Delivery, "delivery delivering-commit", "the commit that delivered the work")
	str(&o.PRs, "pr", "pull request numbers, separated by commas")
	str(&o.Record, "ruling-record", "one decision record to check instead of a change")
	str(&o.Sha, "sha", "the commit that was tested")
	str(&o.Runner, "runner", "who ran the checks")
	str(&o.Outcome, "plan-outcome", "print the record that would be written as JSON")
	str(&o.Verdict, "verdict", "the verdict of a run")
	str(&o.After, "after", "the brief file as it would land")
	str(&o.Before, "before", "the brief file before this landing")
	yes(&o.Verified, "check-verified", "also require that the brief is verified and that every check allows it")
	yes(&o.Attribution, "check-attribution", "also require that somebody else ran its checks")
	str(&o.Login, "login", "the forge account to look up")
	str(&o.Target, "launch-target", "the brief everything must be ready for")
	yes(&o.Apply, "apply", "write what was found; without it nothing is written")
	yes(&o.Consume, "backfill", "")
	str(&o.Token, "token-file", "")
	yes(&o.Offline, "offline", "do not read the forge")
	yes(&o.Readmes, "readmes", "write the brief table of every stream")
	str(&o.Slug, "drive-snapshot", "")
	str(&o.Format, "graph", "")

	str(&o.Only, "rows", "ids of the checks to run, separated by commas")
	str(&o.Lane, "sandbox", "netns, container, sealed or none")
	str(&o.Image, "container-image-digest image", "repository@sha256:<digest> of the container")
	yes(&o.FailFirst, "fail-first", "refuse to run unless the checks that must first fail can be run without the delivery too")
	yes(&o.CI, "ci", "run only the checks that need no special place")
	fs.Var(list{&o.Grant}, "grant", "what a check may have when it declares it: a variable, or forge, cluster, database, containers or network; repeatable")
	fs.Var(list{&o.Beside}, "beside", "read a neighbouring repository at this commit and not its default branch: name@<full commit>; repeatable")
	fs.DurationVar(&o.Timeout, "timeout", 0, "limit for one check")
	str(&o.ModCache, "module-cache", "Go module cache to use")

	for _, x := range table {
		if x.Flag != "" && fs.Lookup(x.Flag) == nil {
			fs.Bool(x.Flag, false, x.Doc)
		}
	}
	for _, r := range replaced {
		for name := range strings.FieldsSeq(r.names + " " + r.takes) {
			if fs.Lookup(name) == nil {
				fs.Var(gone(r.instead), name, "")
			}
		}
	}
	return fs
}

// gone is a flag that is refused by name, so it takes a value or none. It holds what to do instead.
type gone string

func (g gone) String() string { return "is gone: " + string(g) }
func (gone) IsBoolFlag() bool { return true }
func (gone) Set(string) error { return nil }
