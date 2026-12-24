// deskprovenance prints the facts of a change's shape and timing, never a judgement of its author.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const helpLong = `deskprovenance — gather the contributor provenance signals for a pull request and
print or post the resulting card. Facts only: no score, no rating, no verdict.

  deskprovenance --dry-run --fixture <path.json>
  deskprovenance --dry-run --repo <owner/name> --pr <N>
  deskprovenance --repo <owner/name> --pr <N> [--role <desk-role>]
  deskprovenance --repo <owner/name> --pr <N> --post [--role <desk-role>]
  deskprovenance --version

Naming a target with --repo/--pr alone never writes: without --post a live run only gathers
and prints the card, same as --dry-run. A live run with --post is currently refused
unconditionally — see the package doc comment. --fixture requires --dry-run: fixture data is
never posted to a real pull request.

Exit: 0 clean · 1 flagged · 6 could-not-check · 2 usage error.`

const usageError = 2

func main() { os.Exit(kit.PerfRun("deskprovenance", nil, os.Args[1:], execute)) }

type exit int

func (e exit) Error() string { return fmt.Sprintf("exit %d", int(e)) }
func (e exit) ExitCode() int { return int(e) }

func say(format string, a ...any) { fmt.Fprintf(os.Stderr, "deskprovenance: "+format+"\n", a...) }

func execute(args []string) int {
	build := func() *cobra.Command {
		root := cli.NewRoot("deskprovenance", "gather the contributor provenance signals for a pull request and print the card")
		root.Long = helpLong
		str := func(name, def, usage string) cli.Binding {
			return cli.Binding{Key: name, Kind: cli.String, Flag: name, Default: def, Usage: usage}
		}
		set := cli.Declare(root,
			cli.Binding{Key: "dry-run", Kind: cli.Bool, Flag: "dry-run", Default: false, Usage: "gather and print the card; post nothing"},
			str("fixture", "", "load a JSON deskkit.ProvenanceInput from `path` instead of reading the forge (requires --dry-run)"),
			str("repo", "", "the target repository `owner/name` (required unless --fixture is given)"),
			cli.Binding{Key: "pr", Kind: cli.Int, Flag: "pr", Default: 0, Usage: "the pull request number `N` (required unless --fixture is given)"},
			cli.Binding{Key: "post", Kind: cli.Bool, Flag: "post", Default: false,
				Usage: "required, IN ADDITION to omitting --dry-run, to post/edit a live comment on a real pull request; currently refused unconditionally"},
			str("role", "worker", "the desk role identity to post as on a live run"),
			str(scan.OverrideFlag, "", scan.OverrideHelp))
		root.Args = func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unexpected argument %q — deskprovenance takes flags only", args[0])
			}
			return nil
		}
		root.RunE = func(*cobra.Command, []string) error {
			v, err := set.Resolve(cli.Inputs{})
			if err != nil {
				say("%v", err)
				return exit(usageError)
			}
			if code := probe(v); code != 0 {
				return exit(code)
			}
			return nil
		}
		return root
	}
	return cli.Run(build, args, cli.Options{IO: cli.IO{Out: os.Stdout, Err: os.Stderr}, Version: kit.VersionLine("deskprovenance"), VersionTemplate: "{{.Version}}\n",
		UsageExit: usageError, GoFlagCompat: true})
}

func probe(v *cli.Values) int {
	fixture, repo, pr, dryRun := v.String("fixture"), v.String("repo"), v.Int("pr"), v.Bool("dry-run")
	if reason := v.String(scan.OverrideFlag); strings.TrimSpace(reason) != "" {
		if err := scan.OverrideByFlag.Validate(reason); err != nil {
			say("%s", err)
			return kit.ExitCodeOf(err)
		}
	}
	var in ProvenanceInput
	var err error
	switch {
	case fixture == "" && repo == "" && pr == 0:
		fmt.Fprintln(os.Stderr, helpLong)
		return usageError
	case fixture != "" && !dryRun:
		say("--fixture requires --dry-run — fixture data is never posted to a real pull request")
		return usageError
	case fixture != "":
		in, err = readFixture(fixture)
	case repo != "" && pr > 0:
		in, err = readChange(repo, pr, v.String("role"))
	default:
		say("--repo and --pr are both required for a live run (or use --fixture)")
		return usageError
	}
	if err != nil {
		say("%s", err)
		return usageError
	}
	text, code := card(in)
	if v.Bool("post") && !dryRun {
		say("refusing to post: the design record DR-provenance-card " +
			"is still PROPOSED — no human ruling is recorded yet on whether this card may be posted " +
			"to a real pull request. Use --dry-run (or --fixture) to gather and print the card without " +
			"posting; this refusal holds even with --post until the DR is ratified.")
		return usageError
	}
	if !dryRun {
		say("--post was not given — gathering and printing the card without posting (pass --post to write it; see --help)")
	}
	fmt.Print(text)
	return code
}

func readFixture(path string) (in ProvenanceInput, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return in, fmt.Errorf("reading fixture %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return in, fmt.Errorf("parsing fixture %s: %w", path, err)
	}
	return in, nil
}

func readChange(slug string, pr int, role string) (in ProvenanceInput, err error) {
	owner, name, _ := strings.Cut(slug, "/")
	if owner == "" || name == "" {
		return in, fmt.Errorf("%q is not a valid owner/name repository slug", slug)
	}
	repo := forge.Repo{Owner: owner, Name: name}
	f, _, err := forge.Open(repo, role)
	if err != nil {
		return in, fmt.Errorf("resolving forge for %s: %w", slug, err)
	}
	change, err := f.GetPullRequest(repo, pr)
	if err != nil {
		return in, fmt.Errorf("reading %s#%d: %w", slug, pr, err)
	}
	files, err := f.ListChangedFiles(repo, pr)
	if err != nil {
		return in, fmt.Errorf("reading changed files for %s#%d: %w", slug, pr, err)
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Filename
	}
	return ProvenanceInput{ThisBody: &change.Body, ChangedPaths: &paths}, nil
}
