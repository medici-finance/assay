package main

// humanname.go — `statusgen human-name --login LOGIN`: print the roster's neutral name for a
// login, the `<name>` a `human:<name>` stamp carries.
//
// THE DEFECT CLASS IT CLOSES. The verify-gate close workflow wrote the closer's account login
// into its commit subject. The first fix parsed ASSAY_HUMAN_LOGIN_MAP in the workflow's own
// shell, and that second parser disagreed with the canonical one: a spaced name ("Ada
// Lovelace:ada") stamped the fragment "Lovelace", the name's case was kept, and a login mapped
// by two names took the last one. A pushed subject on main cannot be corrected. So a workflow
// never parses the map itself: it asks this verb, which reads the roster through the same
// loader and the same reverse lookup (humanNeutralName) as every other neutral-name stamp
// statusgen writes. TestHumanNameWorkflowGuard pins that no workflow shell reads the map.
//
// Exit: 0 the login is mapped, and its neutral name is printed on stdout; 1 the roster was read
// and maps no name to this login (stdout empty); 2 usage; 6 could-not-check, the roster has
// problems so no map could be read (stdout empty). Nothing is printed on stdout except a name.

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

const (
	humanNameExitMapped        = 0
	humanNameExitUnmapped      = 1
	humanNameExitUsage         = 2
	humanNameExitCouldNotCheck = 6
)

func runHumanName(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("human-name", flag.ContinueOnError)
	fs.SetOutput(stderr)
	login := fs.String("login", "", "the account login to resolve to its neutral name")
	if err := fs.Parse(args); err != nil {
		return humanNameExitUsage
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "statusgen human-name: unexpected argument %q (the login is passed as --login)\n", fs.Arg(0))
		return humanNameExitUsage
	}
	if strings.TrimSpace(*login) == "" {
		_, _ = fmt.Fprintln(stderr, "statusgen human-name: --login is required")
		return humanNameExitUsage
	}

	// The class comes from the mode, as for every other read-only mode: the environment in CI,
	// the config file elsewhere.
	scanSetToolClass(scanClassForMode(false))
	cfg := scanEffectiveConfig()
	if len(cfg.Problems) > 0 {
		_, _ = fmt.Fprintf(stderr, "statusgen human-name: could-not-check — the roster (%s) has %d problem(s), so no name map was read\n", cfg.Source, len(cfg.Problems))
		return humanNameExitCouldNotCheck
	}
	name, ok := humanNeutralName(*login)
	if !ok {
		// The login is not echoed: this line lands in a CI log.
		_, _ = fmt.Fprintf(stderr, "statusgen human-name: %s maps no name to this login\n", scanEnvHumanLoginMap)
		return humanNameExitUnmapped
	}
	if _, err := fmt.Fprintln(stdout, name); err != nil {
		// The name never reached the caller, so nothing was resolved.
		return humanNameExitCouldNotCheck
	}
	return humanNameExitMapped
}
