package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"github.com/medici-finance/assay/tools/desk/internal/cellrunner"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func (c *Cell) cachePolicy() (*cellcache.Policy, error) {
	if c.Env == nil {
		return nil, nil
	}
	return cellcache.Resolve(c.Dir, c.Env.Get)
}
func (c *Cell) cacheEnv(env []string) []string {
	env, err := c.cacheEnvErr(env)
	if err != nil {
		die("%v", err)
	}
	return env
}

// cachePolicyError is an unresolvable cache policy. Its text is the one cacheEnv has always
// died with, and the policy's own error stays reachable through Unwrap.
type cachePolicyError struct{ err error }

func (e cachePolicyError) Error() string { return "Go cache policy: " + e.err.Error() }
func (e cachePolicyError) Unwrap() error { return e.err }

// cacheEnvErr is cacheEnv returning an unresolvable cache policy instead of dying.
func (c *Cell) cacheEnvErr(env []string) ([]string, error) {
	p, err := c.cachePolicy()
	if err != nil {
		return nil, cachePolicyError{err}
	}
	// An ambient policy is not an opt-in for a different cell.
	env = envUnset(env, cellcache.EnvPolicy)
	if p == nil {
		return env, nil
	}
	ambient := ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "GOFLAGS" {
			ambient = v
		}
	}
	for _, kv := range p.WithAmbientGoFlags(ambient).Env() {
		k, v, _ := strings.Cut(kv, "=")
		env = envSet(env, k, v)
	}
	return env, nil
}
func (c *Cell) printCachePolicy() {
	p, err := c.cachePolicy()
	if err != nil {
		die("Go cache policy: %v", err)
	}
	if p != nil {
		b, _ := json.Marshal(p)
		fmt.Printf("[go-cache] %s (logical bytes; checked before each managed launch and dispatch)\n", deskkit.GraphicJSON(b))
	}
}

// cacheAdmission performs bounded preparation and never falls through into a
// cache walk itself. Dirty or corrupt accounting requires explicit
// maintenance; a missing, unstamped or future-dated measurement, one past the
// policy's freshness bound, or a stale one another check refused is
// re-measured once by the caller's prepareLaunchOnce, never here. A
// measurement that is only stale admits, reported stale with its age.
func (c *Cell) cacheAdmission() error {
	p, err := c.cachePolicy()
	if err != nil {
		return err
	}
	if p == nil {
		return nil
	}
	r, err := cellcache.Prepare(*p)
	b, _ := json.Marshal(r)
	fmt.Fprintf(os.Stderr, "storage-admission %s\n", deskkit.GraphicJSON(b))
	return err
}

// upPrepareLaunch is prepareLaunch for `cellctl up`. When bounded admission
// defers on a refusal one clean can clear (the recorded size or free-space
// margin, or an unstamped, future-dated, missing or overtaken measurement, or
// one past the policy's freshness bound), it runs that clean once and prepares
// again; a measurement that is only stale admits with no clean; a second deferral
// refuses exactly as before. Every other refusal (ownership, domain, corrupt or
// dirty accounting) is returned untouched and stays with the operator.
func (c *Cell) upPrepareLaunch() (bool, error) {
	return c.prepareLaunchOnce("up cache clean", cellcache.Report.Reclaimable)
}

// launchPrepareLaunch is prepareLaunch for `cellctl desk` and scratch
// launches. It re-measures only when the refusal is that the recorded
// measurement is unstamped, future-dated, missing or past the policy's
// freshness bound, or is older than five minutes and another check refused it
// (#6593); a measurement that is only stale admits with no re-measure. One Check,
// then one more bounded preparation that admits or refuses on the fresh
// numbers. Size or free-space pressure on a fresh measurement, and every
// operator-only refusal, are returned untouched: on a fresh measurement those
// launches never clean for pressure. The one re-measure is the full, not-dry
// Check, so when its fresh walk finds pressure or a cache past high water it
// reclaims (a compiler-cache trim, or whole-root removal with no live
// consumer) before the second preparation decides.
func (c *Cell) launchPrepareLaunch() (bool, error) {
	return c.prepareLaunchOnce("launch cache re-measure", cellcache.Report.Stale)
}

// prepareLaunchOnce runs bounded preparation and, when it defers for a reason
// acts accepts, runs one clean and prepares once more. The second result is
// final: there is no further clean and no loop.
func (c *Cell) prepareLaunchOnce(label string, acts func(cellcache.Report) bool) (bool, error) {
	fresh, err := c.prepareLaunch()
	var d *cellcache.Deferred
	if err == nil || !errors.As(err, &d) || !acts(d.Report) {
		return fresh, c.namesCell(err)
	}
	if err := c.launchCacheClean(label, d.Report.Reason); err != nil {
		return false, c.namesCell(err)
	}
	fresh, err = c.prepareLaunch()
	if errors.As(err, &d) {
		d.AfterClean()
	}
	return fresh, c.namesCell(err)
}

// cellNamed is an error whose text has this cell's name where the cache, which
// does not know it, wrote <cell>: a command in it can be pasted.
type cellNamed struct {
	err  error
	cell string
}

func (e cellNamed) Error() string { return strings.ReplaceAll(e.err.Error(), "<cell>", e.cell) }
func (e cellNamed) Unwrap() error { return e.err }

func (c *Cell) namesCell(err error) error {
	if err == nil || c.Name == "" {
		return err
	}
	return cellNamed{err, c.Name}
}

// cacheSettles waits until what changed the cache's folders just now is outside that margin. Tests make
// the folders that much older instead.
var cacheSettles = func(cellcache.Policy) { time.Sleep(cellcache.AdmitMtimeSlack) }

// launchCacheClean is the one clean a launch may run: the same Check, not dry,
// that `cellctl cache <cell> clean` runs, under the same lock and entry budget.
// It prints one line naming why it ran and the logical bytes before and after.
func (c *Cell) launchCacheClean(label, why string) error {
	p, err := c.cachePolicy()
	if err != nil || p == nil {
		return err
	}
	// A just-finished build can stamp a top-level directory inside the
	// admission clock margin; settle it before measuring, as maintenance does.
	cacheSettles(*p)
	r, err := cellcache.Check(*p, false)
	// The refusal's remedy text is not this line's subject; keep the cause.
	why, _, _ = strings.Cut(why, "; ")
	fmt.Fprintf(os.Stderr, "%s: %s; logical bytes before %s, after %s, reclaimed %d; outcome %s\n",
		label, why, logicalBytes(r.Before), logicalBytes(r.After), r.Reclaimed, r.Outcome)
	return err
}

func logicalBytes(m cellcache.Measurement) string {
	if m.LogicalBytes == nil {
		return "unknown"
	}
	return strconv.FormatInt(*m.LogicalBytes, 10)
}

// cadenceCacheMaintenance belongs to the existing supervisor between completed
// passes. Interactive launches, startup and Finish never call this lifecycle.
func (c *Cell) cadenceCacheMaintenance(ctx context.Context) error {
	p, err := c.cachePolicy()
	if err != nil || p == nil {
		return err
	}
	r, err := cellcache.Maintain(ctx, *p)
	if err != nil && r.Outcome == "" {
		r.Policy, r.Outcome, r.Reason = *p, "could-not-check", "cache maintenance did not complete"
	}
	b, _ := json.Marshal(r)
	fmt.Fprintf(os.Stderr, "cadence-cache-maintenance %s\n", deskkit.GraphicJSON(b))
	return err
}

func cmdCache(cell string, args []string) {
	c := loadCell(cell)
	p, err := c.cachePolicy()
	if len(args) == 1 && args[0] == "wipe" {
		p, err = c.maintenanceCachePolicy()
	}
	if err != nil {
		die("Go cache policy: %v", err)
	}
	if p == nil {
		die("cache requires CELL_GO_CACHE=on in cell.env, or in the cells root's %s (%s)", cellDefaultsFile, c.goCacheSupply())
	}
	if len(args) == 2 && args[0] == "recover" && args[1] == "--confirm-stopped" {
		if err = cellcache.Recover(*p, true); err != nil {
			die("cache recover: %v", err)
		}
		return
	}
	if len(args) != 1 || (args[0] != "status" && args[0] != "clean" && args[0] != "wipe") {
		die("cache <cell> status|clean|wipe|recover --confirm-stopped (status is dry-run)")
	}
	if args[0] == "wipe" {
		if _, err := os.Lstat(p.Root); os.IsNotExist(err) {
			fmt.Println("[go-cache] no managed cache to wipe")
			return
		} else if err != nil {
			die("cache wipe: %v", err)
		}
	}
	var report cellcache.Report
	if args[0] == "wipe" {
		report, err = cellcache.Wipe(*p, c.Env.Get("DRY_RUN") == "1")
	} else {
		report, err = cellcache.Check(*p, args[0] == "status")
	}
	b, e := json.Marshal(report)
	if e == nil {
		_, e = fmt.Printf("%s\n", deskkit.GraphicJSON(b))
	}
	if e != nil {
		die("cache report: %v", e)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, c.namesCell(err))
		exitWith(6)
	}
}

// Detached tmux panes must retain a supervisor for the cache-consumer lifetime;
// the parent cellctl returning from new-session cannot release that custody.
func cmdCacheRun(args []string) {
	if len(args) == 0 {
		die("cache-run requires an executable")
	}
	runCachedForeground(args, os.Environ(), "")
}
func runCachedForeground(args, env []string, dir string) {
	ctx, stop := cellrunner.NotifyContext(context.Background())
	defer stop()
	code, uncertain, err := cellrunner.RunInteractive(ctx, args, env, dir, os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if uncertain || code < 0 || (err != nil && code == 0) {
		code = 6
	}
	exitWith(code)
}

// Maintenance resolves retained cache custody even after launch opt-in is off.
func (c *Cell) maintenanceCachePolicy() (*cellcache.Policy, error) {
	return cellcache.Resolve(c.Dir, func(k string) string {
		switch k {
		case "CELL_GO_CACHE":
			return "on"
		case "CELL_GO_CACHE_ROOT":
			return c.Env.Get("CELL_GO_CACHE_ROOT")
		case "CELL_GO_CACHE_BYTES":
			return c.Env.Get("CELL_GO_CACHE_BYTES")
		case "CELL_GO_CACHE_MIN_FREE":
			return c.Env.Get("CELL_GO_CACHE_MIN_FREE")
		case "CELL_GO_CACHE_BUILD_MAX_AGE":
			return c.Env.Get("CELL_GO_CACHE_BUILD_MAX_AGE")
		case "CELL_GO_CACHE_LOW_WATER_PERCENT":
			return c.Env.Get("CELL_GO_CACHE_LOW_WATER_PERCENT")
		case "CELL_GO_CACHE_TRIM_MIN_AGE":
			return c.Env.Get("CELL_GO_CACHE_TRIM_MIN_AGE")
		case "CELL_GO_TRIMPATH":
			return c.Env.Get("CELL_GO_TRIMPATH")
		}
		return ""
	})
}
