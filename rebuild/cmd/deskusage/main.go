// deskusage keeps local token, cost and time counts per dispatched run.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

func main() {
	args := os.Args[1:]
	selected := perfrec.ResolveContext(perfrec.ContextInput{})
	handled := false
	// perform audits the action, whatever came of it, and records its time.
	perform := func(verb string, code int, operation func() error) int {
		return kit.PerfRunSelected("deskusage", []string{"record", "summary"}, args, selected, func([]string) int {
			err := kit.Guard()
			if kit.ExitCodeOf(err) == kit.ExitDisabled {
				fmt.Fprintln(os.Stderr, "deskusage:", err)
				return kit.ExitDisabled
			}
			if err == nil && operation != nil {
				err = operation()
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "deskusage:", err)
				code = kit.ExitCodeOf(err)
			}
			result := kit.ResultLocal
			if code == kit.ExitRefused {
				result = kit.ResultRefused
			} else if code != 0 {
				result = kit.ResultUnverifiable
			}
			if kit.Log(kit.Entry{Tool: "deskusage", Verb: verb, Result: result, Detail: "local usage counts"}) != nil {
				fmt.Fprintln(os.Stderr, "deskusage: cannot audit local usage action")
				return kit.ExitUnverifiable
			}
			return code
		})
	}
	rc := cli.Run(func() *cobra.Command {
		root := cli.NewRoot("deskusage", "Local counts only; never reads transcripts, prompts, stdin or tool output")
		root.Version = kit.Command{Name: "deskusage", NoRelease: true}.VersionLine()
		root.Args = cobra.NoArgs
		root.RunE = func(*cobra.Command, []string) error { return kit.Refused("choose record or summary") }
		root.AddCommand(recordCommand(), summaryCommand())
		for _, cmd := range append(root.Commands(), root) {
			run, verb := cmd.RunE, cmd.Name()
			if cmd == root {
				verb = "other"
			}
			cmd.RunE = func(cmd *cobra.Command, argv []string) error {
				handled = true
				if code := perform(verb, 0, func() error { return run(cmd, argv) }); code != 0 {
					return kit.Exit(code)
				}
				return nil
			}
		}
		return root
	}, args, cli.Options{Performance: func(c perfrec.Context) { selected = c }, IO: cli.IO{Out: os.Stdout, Err: os.Stderr},
		UsageExit: kit.ExitRefused, ExitCode: kit.ExitCodeOf})
	if !handled && rc != 0 {
		rc = perform("other", rc, nil)
	}
	os.Exit(rc)
}

func recordCommand() *cobra.Command {
	var r record
	var claim string
	given := map[string]*string{}
	cmd := &cobra.Command{Use: "record [dispatch_ref]", Short: "Record only counts supplied by the completion notification", Args: cobra.MaximumNArgs(1)}
	f := cmd.Flags()
	f.StringVar(&claim, "claim-key", "", "Resolve the latest dispatched event for this claim")
	f.StringVar(&r.Repo, "repo", "", "Repository owner/name")
	f.StringVar(&r.Item, "item", "", "Brief stream/NN or issue-N")
	f.StringVar(&r.Tier, "tier", "", "Dispatch tier")
	for _, name := range countNames {
		given[name] = f.String(strings.ReplaceAll(name, "_", "-"), "", "Reported nonnegative integer or could-not-check; omit if unknown")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if (len(args) == 1) == (claim != "") {
			return kit.Refused("supply exactly one dispatch_ref or --claim-key")
		}
		if claim != "" {
			d, err := dispatch.Latest(claim)
			if err != nil {
				return err
			}
			if d.Repo != r.Repo {
				return kit.Refused("usage repo differs from dispatched record")
			}
			r.DispatchRef = *d.DispatchRef
		} else {
			r.DispatchRef = args[0]
		}
		for _, name := range countNames {
			if f.Changed(strings.ReplaceAll(name, "_", "-")) {
				c, err := parseCount(*given[name])
				if err != nil {
					return err
				}
				*r.count(name) = c
			}
		}
		if err := appendRecord(&r); err != nil {
			return err
		}
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "recorded usage counts")
		return err
	}
	return cmd
}

type countSummary struct {
	Measured  int      `json:"measured"`
	Sum       int64    `json:"sum"`
	Median    *float64 `json:"median"`
	Null      int      `json:"null"`
	Unchecked int      `json:"could_not_check"`
	values    []int64
}

type group struct {
	Group   string                   `json:"group"`
	Records int                      `json:"records"`
	Counts  map[string]*countSummary `json:"counts"`
}

func summaryCommand() *cobra.Command {
	var by string
	var asJSON bool
	cmd := &cobra.Command{Use: "summary", Short: "Aggregate by item or tier; never prints individual runs", Args: cobra.NoArgs}
	cmd.Flags().StringVar(&by, "by", "item", "item or tier")
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON aggregates")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if by != "item" && by != "tier" {
			return kit.Refused("summary --by must be item or tier")
		}
		rows, err := readRecords()
		if err != nil {
			return kit.Unverifiable("cannot read usage store", err)
		}
		groups, err := summarise(rows, by == "tier")
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(groups)
		}
		for _, g := range groups {
			g.print(cmd.OutOrStdout())
		}
		return nil
	}
	return cmd
}

func summarise(rows []*record, byTier bool) ([]*group, error) {
	groups := map[string]*group{}
	for _, r := range rows {
		key := r.Item
		if byTier {
			key = r.Tier
		}
		g := groups[key]
		if g == nil {
			g = &group{Group: key, Counts: map[string]*countSummary{}}
			for _, name := range countNames {
				g.Counts[name] = &countSummary{}
			}
			groups[key] = g
		}
		g.Records++
		for _, name := range countNames {
			s, c := g.Counts[name], *r.count(name)
			switch {
			case c == nil:
				s.Null++
			case c.unchecked:
				s.Unchecked++
			case s.Sum > math.MaxInt64-c.n:
				return nil, kit.Unverifiable("usage aggregate exceeds int64", nil)
			default:
				s.Measured++
				s.Sum += c.n
				s.values = append(s.values, c.n)
			}
		}
	}
	out := []*group{}
	for _, key := range kit.SortedKeys(groups) {
		for _, s := range groups[key].Counts {
			if n := len(s.values); n > 0 {
				slices.Sort(s.values)
				m := float64(s.values[n/2])
				if n%2 == 0 {
					m = float64(s.values[n/2-1])/2 + m/2
				}
				s.Median = &m
			}
		}
		out = append(out, groups[key])
	}
	return out, nil
}

func (g *group) print(w io.Writer) {
	fmt.Fprintf(w, "%s: %d records\n", g.Group, g.Records)
	for _, name := range countNames {
		s, median := g.Counts[name], "unknown"
		if s.Median != nil {
			median = fmt.Sprint(*s.Median)
		}
		fmt.Fprintf(w, "  %s measured=%d sum=%d median=%s null=%d could-not-check=%d\n", name, s.Measured, s.Sum, median, s.Null, s.Unchecked)
	}
}
