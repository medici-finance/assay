// deskrebaseline moves the pinned Expect or path of one Verify row when git proves that the work is intact.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const tool = "deskrebaseline"

const helpLong = `deskrebaseline — re-baseline a provably-intact-but-stale Verify row via a one-row PR.

  deskrebaseline <brief> --row K [--root DIR] [--repo owner/name] [--open]
  deskrebaseline --version

<brief> is a brief file path, or a <stream>/<NN> id (resolved under --root, then --repo's root).

Both preview and --open execute rows. They first require HEAD at refs/remotes/origin/main
and a clean, tracked brief inside --root matching that base. A failed check exits 6.

Without --open the verb is a DRY-RUN: it prints the classification and git evidence, creates
no branch, and exits 0. --open pushes rebaseline/<stream>-<NN>-row-K and opens a DRAFT PR via
deskpr create (verifier App under DESK_LOOP=verify-desk); it refuses before any write unless
the brief is inside --root, HEAD is the fetched refs/remotes/origin/main, and the checkout is
clean.

The verb never merges and never lands on main; the re-baseline PR is reviewed and merged
by a human. It fails CLOSED: a row is re-baselined only when git PROVES the work intact.`

func main() { cli.Main(tool, command) }

func say(format string, a ...any) { fmt.Fprintf(os.Stderr, tool+": "+format+"\n", a...) }

func command() *cobra.Command {
	root := cli.NewRoot(tool, "re-baseline a provably-intact-but-stale Verify row via a one-row PR")
	root.Use, root.Long = tool+" <brief> --row K", helpLong
	set := cli.Declare(root,
		cli.Binding{Key: "row", Kind: cli.Int, Flag: "row", Default: 0, Usage: "the 1-based row number `K` in the brief's ## Verify table (required)"},
		cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: "",
			Usage: "checkout root the row resolves against (default: git toplevel of the working directory)"},
		cli.Binding{Key: "repo", Kind: cli.String, Flag: "repo", Default: "", Usage: "`owner/name` for <stream>/<NN> resolution (default: derived from origin)"},
		cli.Binding{Key: "open", Kind: cli.Bool, Flag: "open", Default: false,
			Usage: "push the one-row branch and open a DRAFT PR via deskpr create (default: dry-run)"})
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 1 {
			return fmt.Errorf("unexpected extra argument %q (one <brief> only)", args[1])
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && cmd.Flags().NFlag() == 0 {
			cmd.SetOut(os.Stderr)
			_ = cmd.Help()
			return kit.Exit(kit.ExitRefused)
		}
		v, err := set.Resolve(cli.Inputs{})
		if err != nil {
			say("%v", err)
			return kit.Exit(kit.ExitRefused)
		}
		problem, row := "", v.Int("row")
		switch {
		case len(args) == 0 || args[0] == "":
			problem = "a <brief> (path or <stream>/<NN>) is required"
		case v.Source("row") != cli.Flag:
			problem = "--row K is required"
		case row < 1:
			problem = fmt.Sprintf("--row must be a positive integer, got %q", strconv.Itoa(row))
		}
		if problem != "" {
			say("%s\nRun '%s --help' for usage.", problem, tool)
			return kit.Exit(kit.ExitRefused)
		}
		kit.WarnIfUnpinned(os.Stderr)
		code, err := rebaseline(v.String("root"), v.String("repo"), args[0], row, v.Bool("open"))
		if err != nil {
			say("%v", err)
			code = kit.ExitCodeOf(err)
		}
		if code != 0 {
			return kit.Exit(code)
		}
		return nil
	}
	return root
}

func rebaseline(root, repo, name string, number int, open bool) (int, error) {
	if root == "" {
		top, ok := gitOutput(".", "rev-parse", "--show-toplevel")
		if !ok {
			return 0, kit.Refused("--root not given and the working directory is not a git checkout")
		}
		root = top
	}
	if repo == "" {
		repo = originRepo(root)
	}
	b, err := loadBrief(repo, root, name)
	if err != nil {
		return 0, kit.Unverifiable(err.Error(), nil)
	}
	r, ok := b.row(number)
	if !ok {
		return 0, kit.Refusedf("brief %s has no Verify row %d", b.path, number)
	}
	f := gather(root, b, r)
	verdict, reason := classify(f, b.risk)
	printPlan(b, r, f, verdict, reason, open)
	if !open {
		return 0, nil
	}
	if !safe(verdict) {
		return 0, kit.Refusedf("%s — not re-baselineable; file the issue as today (%s)", verdict, reason)
	}
	return openChange(root, b, r, f, verdict, reason)
}

func originRepo(root string) string {
	url, ok := inRepo(root, "remote", "get-url", "origin")
	if !ok {
		return ""
	}
	url = strings.TrimSuffix(strings.TrimSuffix(url, ".git"), "/")
	if _, rest, found := strings.Cut(url, "github.com"); found {
		if rest = strings.TrimLeft(rest, ":/"); strings.Count(rest, "/") == 1 {
			return rest
		}
	}
	if parts := strings.Split(url, "/"); len(parts) >= 2 {
		return strings.Join(parts[len(parts)-2:], "/")
	}
	return ""
}

func printPlan(b brief, r row, f facts, verdict, reason string, open bool) {
	fmt.Printf("brief: %s\nrow: %d (class %s)\ncommand: %s\n", b.path, r.number, r.class, r.command)
	if r.expect != "" {
		fmt.Printf("expect: %s\n", r.expect)
	}
	fmt.Printf("verdict: %s\nreason: %s\n", verdict, reason)
	if f.path != "" {
		fmt.Printf("evidence: pinned-path=%s exists=%t", f.path, f.exists)
		if f.movedTo != "" {
			fmt.Printf(" rename-hop=%s", f.movedTo)
		}
		if f.moved != "" {
			fmt.Printf(" rename-rerun=%s", f.moved)
		}
		fmt.Println()
	}
	if f.probed {
		fmt.Printf("evidence: command-probed ran=%t fails-expect=%t\n", f.ran, f.fails)
	}
	if f.idiom.Idiom != "" {
		fmt.Printf("evidence: retired-idiom=%s ruling=%s rewrite-rerun=%s\n", f.idiom.Idiom, f.idiom.Ruling, f.reworded)
	}
	if f.count > 0 {
		fmt.Printf("evidence: count-now=%d additions-only=%t", f.count, f.growth != "")
		if f.growth != "" {
			fmt.Printf(" (%s)", f.growth)
		}
		fmt.Println()
	}
	switch {
	case !safe(verdict):
		fmt.Printf("plan: file the issue as today with reason %q\n", verdict)
	case open:
		fmt.Printf("plan: open draft PR on branch %s (one row re-baselined)\n", b.branch(r))
	default:
		fmt.Printf("plan: --open would push branch %s and open a draft PR (dry-run: no branch created)\n", b.branch(r))
	}
}
