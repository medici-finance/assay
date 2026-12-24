// deskroster keeps the record of which session works on what, the width of each loop's pool, and prints the
// repositories and Apps the desk tools act for.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	envelope "github.com/medici-finance/assay/rebuild/internal/preflight"
	"github.com/medici-finance/assay/rebuild/internal/topology"
)

func main() {
	forge.Minter = func(role string, on forge.Repo) (string, error) {
		token, _, err := cred.RoleToken(role, on.Slug())
		return token, err
	}
	verbs := map[string]func([]string) error{
		"set": set, "drop": drop, "list": func([]string) error { return list() }, "mine": mine, "repos": repos, "apps": apps,
		"width": showWidth, "capacity": capacity, "preflight": preflight, "liveness": liveness,
	}
	kit.Main(kit.Command{Name: "deskroster", Usage: usage, Report: kit.PrintError, Run: func(args []string) error {
		if run := verbs[args[0]]; run != nil {
			return run(args[1:])
		}
		fmt.Fprintf(os.Stderr, "deskroster: unknown subcommand %q\n\n%s\n", args[0], usage)
		return kit.Exit(kit.ExitRefused)
	}})
}

func flagSet(verb string, out io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	fs.SetOutput(out)
	return fs
}

func asksHelp(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return a == "-h" || a == "--help" || a == "help" })
}

func session(flag string) (string, error) {
	s := kit.ResolveSessionName(flag)
	if s == "" {
		return "", kit.Unverifiable("cannot resolve session identity: set $DESK_SESSION, $CLAUDE_SESSION_ID, or pass --session", nil)
	}
	return s, nil
}

// repos prints the repository sets the tools enforce, so that nobody keeps a copy.
func repos(args []string) error {
	fs := flagSet("repos", os.Stderr)
	scope := fs.String("scope", "all", "which set to print: write | scan | topology | roots | all")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("refused: " + err.Error())
	}
	if fs.NArg() > 0 {
		return kit.Refusedf("refused: `repos` takes no positional arguments (got %q)", fs.Arg(0))
	}
	printed := 0
	section := func(lines []string) {
		for _, l := range lines {
			fmt.Println(l)
		}
		if printed += len(lines); len(lines) == 0 {
			fmt.Println("# (empty)")
		}
	}
	write := func() {
		fmt.Printf("# write-authorisation set (%s) — a tool acting outside it refuses (exit 5)\n", kit.EnvAllowedRepos)
		section(kit.AllowedRepoScope())
	}
	scan := func() {
		fmt.Printf("# intake READ scope (%s) — distinct from the write boundary on purpose\n", kit.EnvScanRepos)
		section(kit.ScanRepos())
	}
	stated := func() {
		fmt.Printf("# stated topology of cell %q (%s) — visibility/CI/root/risk-triggers/relationship;\n"+
			"# NOT an authorisation set: `owned` is a topology claim, the write boundary is %s above\n",
			topology.Cell, topology.SourceFile, kit.EnvAllowedRepos)
		section(topologyLines())
	}
	switch *scope {
	case "roots":
		return printRoots()
	case "write":
		write()
	case "scan":
		scan()
	case "topology":
		stated()
	case "all":
		write()
		fmt.Println()
		scan()
		fmt.Println()
		stated()
	default:
		return kit.Refusedf("refused: unknown --scope %q (want write|scan|topology|roots|all)", *scope)
	}
	if printed == 0 {
		cfg := kit.EffectiveConfig()
		return kit.Unverifiable(fmt.Sprintf("COULD-NOT-CHECK: every requested repo set is EMPTY, so this printed nothing and knows nothing.\n"+
			"  An empty print is not an empty world — a caller that copies this output would be "+
			"recording a blind spot as coverage.\n"+
			"Source consulted: %s (class %s).\n"+
			"CI: set the repository or organization Actions variables %s / %s.\n"+
			"Locally: add them to %s, mode 0600 — write-class tools do NOT read the environment.",
			cfg.Source, cfg.Class, kit.EnvAllowedRepos, kit.EnvScanRepos, kit.ConfigHomePath()), nil)
	}
	return nil
}

func printRoots() error {
	roots, err := kit.Roots()
	if err != nil {
		return err
	}
	fmt.Printf("# configured board roots (%s overrides compiled defaults) — not an authorisation set\n", kit.EnvRoots)
	for _, r := range roots {
		fmt.Printf("%s\troot=%s\n", r.Repo, r.Path)
	}
	return nil
}

func topologyLines() (lines []string) {
	for _, r := range topology.Repos {
		ci := "ci"
		if !r.CIRequired {
			ci = "no-ci"
		}
		line := strings.Join([]string{r.Slug, r.Visibility, ci, r.Relationship}, "\t")
		if r.Root != "" {
			line += "\troot=" + r.Root
		}
		if len(r.RiskPaths) > 0 {
			line += "\trisk-triggers=" + strings.Join(r.RiskPaths, ",")
		}
		lines = append(lines, line)
	}
	return lines
}

func apps(args []string) error {
	if len(args) > 0 {
		return kit.Refusedf("refused: `apps` takes no arguments (got %q)", args[0])
	}
	fmt.Printf("# desk App roles (%s) — binding comes from %s; ids are NEVER stated here\n", topology.SourceFile, kit.EnvTrustedBotSlugs)
	bound := 0
	for _, role := range topology.AppRoles {
		login, ok := kit.RoleAppLogin(role)
		if ok {
			bound++
		} else {
			login = "UNBOUND"
		}
		fmt.Printf("%s\t%s\n", role, login)
	}
	if bound == 0 {
		return kit.Unverifiable(fmt.Sprintf("COULD-NOT-CHECK: no App role is bound — %s carries no `role=` prefixes (or the roster is "+
			"unconfigured), so this output states which roles EXIST and nothing about which App answers "+
			"for them. Source consulted: %s.", kit.EnvTrustedBotSlugs, kit.EffectiveConfig().Source), nil)
	}
	return nil
}

// preflight checks the envelope a role works in, before it claims anything.
func preflight(args []string) error {
	if len(args) == 1 && asksHelp(args) {
		fmt.Println(preflightUsage)
		return nil
	}
	var req envelope.Request
	fs := flagSet("preflight", io.Discard)
	fs.StringVar(&req.Role, "role", "", "")
	fs.StringVar(&req.Root, "root", ".", "")
	fs.StringVar(&req.Remote, "remote", "origin", "")
	fs.StringVar(&req.Repo, "repo", "", "")
	fs.StringVar(&req.ClaimedBrief, "claimed-brief", "", "")
	fs.String("branch", "", "") // accepted, used by nothing
	verbose := fs.Bool("verbose", false, "")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("bad flags: " + err.Error())
	}
	if strings.TrimSpace(req.Role) == "" {
		return kit.Refused("preflight requires --role: the envelope is checked FOR a role, and " +
			"guessing which one is how a desk passes a preflight it never ran")
	}
	rep := req.Run()
	for _, c := range rep.Checks {
		if !*verbose {
			break
		}
		row := func(name, state, text string) { fmt.Printf("%-22s %-16s %s\n", name, state, text) }
		row(c.Name, string(c.State), c.Detail)
		if c.Remediation != "" {
			refs := ""
			if c.Refs != "" {
				refs = " [" + c.Refs + "]"
			}
			row("", "", "fix: "+c.Remediation+refs)
		}
		if c.Notice != "" {
			row("", "", "notice: "+c.Notice)
		}
	}
	if err := rep.Err(); err != nil {
		return err
	}
	fmt.Println(rep.Summary())
	return nil
}
