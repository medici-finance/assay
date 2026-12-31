package main

import (
	"os"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Desk helpers run before the harness has applied its command environment. Give
// them the same cell roster, credential home, role and session at that boundary.
func (c *Cell) deskHelperEnv(parent []string, role, session string) []string {
	values := map[string]string{
		"HOME": c.Home, "USERPROFILE": c.Home, "ASSAY_CONFIG_HOME": c.Config,
		"DESK_LOOP": role, "DESK_SESSION": session, "DESK_ROOTS": c.Env.Get("CELL_ROOTS"),
	}
	env := parent
	if c.Kind == "peer" {
		// A peer cell's helpers are composed as its window is: every identity, git, ssh and
		// netrc name the launching shell carries is removed and the cell's own values are set,
		// so neither a forge credential nor a git or ssh credential exported there reaches
		// deskwt, gc or deskd (#5877).
		env = nil
		for _, kv := range parent {
			if key, _, _ := strings.Cut(kv, "="); !peerStripName(key) {
				env = append(env, kv)
			}
		}
		for _, v := range c.peerWindowValues() {
			env = envSet(env, v[0], v[1])
		}
	}
	// Empty cell roots deliberately clear inherited operator roots. envSet also
	// removes case variants on Windows without changing the parent's slice.
	for key, value := range values {
		env = envSet(env, key, value)
	}
	// deskwt opens the forge connection for the role it prepares, and the token tools have no
	// default GitLab address: without the cell's own, a GitLab desk stops before it starts.
	return c.telemetryEnv(c.forgeEndpointEnv(env))
}

// deskd resolves credentials in-process. Its CLI is single threaded; scope the
// process home and working directory to the loaded cell and invalidate the
// roster cache on both sides. Restore even when a refusal unwinds through die.
func (c *Cell) enterDeskCustody() func() {
	previous := map[string]*string{}
	wd, err := os.Getwd()
	if err != nil {
		die("deskd: cannot save working directory: %v", err)
	}
	restore := func() {
		for key, value := range previous {
			if value == nil {
				_ = os.Unsetenv(key)
			} else {
				_ = os.Setenv(key, *value)
			}
		}
		_ = os.Chdir(wd)
		deskkit.ReloadConfig()
	}
	pairs := c.deskHelperEnv(nil, "the-desk", c.Name+"-deskd")
	if c.Kind == "peer" {
		// A peer cell's deskd mints only as the cell's own Apps (#5877), and neither it nor the
		// deskd it starts holds a name the cell's helper composition removes.
		pairs = append(pairs, deskkit.EnvCellIdentityHome+"="+c.Config)
		set := map[string]bool{}
		for _, pair := range pairs {
			key, _, _ := strings.Cut(pair, "=")
			set[key] = true
		}
		for _, kv := range os.Environ() {
			key, old, _ := strings.Cut(kv, "=")
			if !peerStripName(key) || set[key] {
				continue
			}
			if _, done := previous[key]; done {
				continue
			}
			previous[key] = &old
			if err := os.Unsetenv(key); err != nil {
				restore()
				die("deskd: cannot select cell custody: %v", err)
			}
		}
	}
	for _, pair := range pairs {
		key, value, _ := strings.Cut(pair, "=")
		// A name set twice keeps the value from before the first set, so restore returns it.
		if _, done := previous[key]; !done {
			if old, ok := os.LookupEnv(key); ok {
				previous[key] = &old
			} else {
				previous[key] = nil
			}
		}
		if err := os.Setenv(key, value); err != nil {
			restore()
			die("deskd: cannot select cell custody: %v", err)
		}
	}
	if err := os.Chdir(c.Repo); err != nil {
		restore()
		die("deskd: cannot enter cell repository: %v", err)
	}
	deskkit.ReloadConfig()
	if c.Kind == "peer" {
		if err := deskkit.CheckCellIdentityHome(); err != nil {
			restore()
			die("deskd: %v", err)
		}
	}
	return restore
}
