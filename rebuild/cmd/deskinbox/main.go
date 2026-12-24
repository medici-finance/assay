// deskinbox shows the open issues that wait for the human who drives the desks, and how work flows.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

var (
	verbs   = strings.Fields("table walk show changes html flow discovery version --version --help -h")
	started = time.Now()
	session *perfrec.Session
	watch   forge.Observer // counts forge requests for the performance record
)

func main() {
	os.Exit(kit.PerfRunMeasured("deskinbox", verbs, os.Args[1:], func(args []string, s *perfrec.Session) (int, perfrec.Context) {
		session = s
		selected := perfrec.ResolveContext(perfrec.ContextInput{})
		code := cli.Run(command, args, cli.Options{IO: cli.IO{Out: os.Stdout, Err: os.Stderr}, UsageExit: kit.ExitRefused,
			Version: kit.VersionLine("deskinbox") + " issue-discovery-v1", VersionTemplate: "{{.Version}}\n",
			Performance: func(c perfrec.Context) {
				if s != nil {
					s.SelectContext(c)
				}
				watch = forge.ObserverFor(c, s, perfrec.OriginDirect)
				selected = c
			}})
		return code, selected
	}))
}

// say prints one line on stderr.
func say(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }

// fail prints err as it is and exits with its code.
func fail(err error) error {
	fmt.Fprintln(os.Stderr, err)
	return kit.Exit(kit.ExitCodeOf(err))
}

func refuse(format string, args ...any) error {
	say(format, args...)
	return kit.Exit(kit.ExitRefused)
}

// begin is the startup every verb that reads something makes once its flags are known to be good.
func begin(verb string) error {
	kit.PerfCommand(verbs, verb)
	if !kit.Startup(os.Stderr) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	if err := kit.Guard(); err != nil {
		return fail(err)
	}
	return nil
}

func command() *cobra.Command {
	root := cli.NewRoot("deskinbox [owner/repo ...]", "the escalation-label inbox and the pipeline flow model")
	root.Long, root.Args = helpLong, cobra.ArbitraryArgs
	set := queueFlags(root)
	root.RunE = func(_ *cobra.Command, args []string) error { return runQueue("table", "", args, set) }

	walk := &cobra.Command{Use: "walk [--item K] [owner/repo ...]", Short: "print ONE item in the five-part decision format",
		Args: cobra.ArbitraryArgs}
	walkSet := queueFlags(walk)
	walk.RunE = func(_ *cobra.Command, args []string) error { return runQueue("walk", "", args, walkSet) }

	html := &cobra.Command{Use: "html OUT.html [owner/repo ...]", Short: "write the whole queue to OUT.html as decision cards plus the Flow section",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return fmt.Errorf("html needs an output path")
			}
			return nil
		}}
	htmlSet := queueFlags(html)
	html.RunE = func(_ *cobra.Command, args []string) error { return runQueue("html", args[0], args[1:], htmlSet) }

	flow := &cobra.Command{Use: "flow [--root PATH ...] [--since YYYY-MM-DD] [--html OUT.html]",
		Short: "the pipeline flow model (a terminal table, or --html a stage-diagram page)", Args: cobra.ArbitraryArgs}
	flowSet := cli.Declare(flow,
		cli.Binding{Key: "root", Kind: cli.StringArray, Flag: "root", Usage: "a cell root to read (`PATH`, repeatable)"},
		cli.Binding{Key: "since", Kind: cli.String, Flag: "since", Usage: "count from this `YYYY-MM-DD` date"},
		cli.Binding{Key: "html", Kind: cli.String, Flag: "html", Usage: "write the model as a self-contained inline-SVG page to `OUT.html`"})
	flow.RunE = func(*cobra.Command, []string) error { return runFlow(flowSet) }

	version := &cobra.Command{Use: "version", Short: "print the version", Hidden: true, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kit.PerfCommand(verbs, "version")
			fmt.Println(cmd.Root().Version)
			return nil
		}}
	discovery := &cobra.Command{Use: "discovery owner/repo ...", Args: cobra.MinimumNArgs(1),
		Short: "complete escalation-label discovery as issue-discovery-v1 JSON (no detail reads)",
		RunE:  func(_ *cobra.Command, repos []string) error { return runDiscovery(repos) }}
	root.AddCommand(showCommand(), changesCommand(), walk, html, flow, version, discovery)
	return root
}

func queueFlags(cmd *cobra.Command) *cli.Set {
	return cli.Declare(cmd,
		cli.Binding{Key: "item", Kind: cli.String, Flag: "item", Usage: "walk the `K`th item (1-based); selects walk"},
		cli.Binding{Key: "walk", Kind: cli.Bool, Flag: "walk", Usage: "walk mode (item 1 unless --item)"})
}

const helpLong = `deskinbox — open issues across the configured repos carrying an
escalation-contract label (urgent, needs-decision, question, help wanted),
sorted urgency-then-age — plus the pipeline flow model (how is the system performing).

  deskinbox [owner/repo ...]               the terminal table — one row per item.
  deskinbox show owner/repo#issue            show who owns the next action on one issue.
  deskinbox changes [owner/repo ...]       report actionable changes until acknowledged.
  deskinbox walk [--item K] [owner/repo ...]
                                           print ONE item in the five-part decision
                                           format (Header/Context/Options/Reply shape/
                                           Verification). Prints item 1 and exits.
  deskinbox html OUT.html [owner/repo ...] write the whole queue to OUT.html as cards in
                                           that same format, plus the Flow section.
  deskinbox flow [--root PATH ...] [--since YYYY-MM-DD]
                                           the pipeline flow model as a terminal table.
  deskinbox flow --html OUT.html [--root PATH ...] [--since YYYY-MM-DD]
                                           the same model as a self-contained inline-SVG
                                           stage-diagram page.

--item K (or --walk) selects walk from the table or html forms too.

Repo resolution order (no repo args; table/walk/html): ./.assay/repos.txt, else the
current repo's origin remote.

Cell resolution order (flow): --root PATH (repeatable), else ./.assay/cells.txt, else
the current directory.

Exit codes: 0 every query/reader succeeded · 5 refused (bad arguments) · 6 unverifiable
(at least one read failed — the printed output, if any, is PARTIAL; in html mode a blind
Flow section alone does not redden the exit — see plugins/assay/commands/inbox.md).`
