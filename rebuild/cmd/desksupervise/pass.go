package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/loop"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
)

const (
	actReclaim = "RECLAIM-ELIGIBLE"
	actBlocked = "BLOCKED-TIMEOUT"
)

// pass judges a page of claims. First it stops the runs whose work is settled; then it looks for signs of the others.
type pass struct {
	now    time.Time
	dry    bool
	policy policy
	look   look
	judge  func(claimRecord) (verdict, error)

	reconciled, swept []outcome
}

// outcome is what became of one claim.
type outcome struct {
	claim    claimRecord
	blind    bool
	liveness string
	action   string
	last     sign
}

func (p *pass) blind() (n int) {
	for _, list := range [][]outcome{p.reconciled, p.swept} {
		for _, r := range list {
			if r.blind {
				n++
			}
		}
	}
	return n
}

func (p *pass) run(claims []claimRecord) error {
	var eligible []claimRecord
	for _, c := range claims {
		goesOn, err := p.reconcile(c)
		if err != nil {
			return err
		}
		if goesOn {
			eligible = append(eligible, c)
		}
	}
	for _, c := range eligible {
		if err := p.sweep(c); err != nil {
			return err
		}
	}
	return nil
}

func (p *pass) reconcile(c claimRecord) (goesOn bool, err error) {
	keep := func(o outcome) { o.claim = c; p.reconciled = append(p.reconciled, o) }
	var v verdict
	if why := c.unusable(p.now); why != "" {
		err = blind(why)
	} else {
		v, err = p.judge(c)
	}
	var source blind
	if errors.As(err, &source) {
		keep(outcome{blind: true})
		fmt.Printf("%s  RECONCILE-BLIND last=none via=reconcile action=BLIND(%s)\n", c.Key, string(source))
		return false, nil
	} else if err != nil {
		return false, kit.Unverifiable("claim "+c.Key+": reconcile read failed", err)
	}
	if v.reason == "" {
		return true, nil
	}
	action := "STOP"
	free := v.terminal && v.reason != "claim-released"
	if free {
		action = "STOP+RELEASE"
	}
	err = p.settle(c, v.reason, free)
	if errors.As(err, &source) {
		keep(outcome{blind: true})
		fmt.Printf("%s  RECONCILE-BLIND via=%s action=STOP+BLIND (release not confirmed)\n", c.Key, string(source))
		return false, nil
	} else if err != nil {
		return false, kit.Unverifiable("claim "+c.Key+": reconcile action failed", err)
	}
	keep(outcome{action: action})
	fmt.Printf("%s  INELIGIBLE(%s) via=reconcile action=%s\n", c.Key, v.reason, action)
	return false, nil
}

// settle stops a run whose work is settled, and frees its claim when nobody else is to take it up as it is.
func (p *pass) settle(c claimRecord, reason string, free bool) error {
	if p.dry {
		if free {
			fmt.Fprintf(os.Stderr, "[dry-run] would arm STOP.run.%s, release dispatch claim %s, journal SUPERSEDED reason=%s\n", c.Key, c.Key, reason)
		} else {
			fmt.Fprintf(os.Stderr, "[dry-run] would arm STOP.run.%s, journal SUPERSEDED reason=%s (claim NOT released)\n", c.Key, reason)
		}
		c.afterRun(true)
		return nil
	}
	if err := kit.ArmRunStop(c.Key, fmt.Sprintf("desksupervise reconcile: INELIGIBLE(%s) %s (%s)", reason, c.Key, p.tag())); err != nil {
		return err
	}
	if free {
		if err := c.release(); err != nil {
			return err
		}
	}
	p.journal(c, "land", "SUPERSEDED", "reason="+reason)
	c.afterRun(false)
	return nil
}

// seen is one claim judged by the clock.
type seen struct {
	sign
	liveness   string
	unseen     string // why it could not be checked
	dispatched time.Time
	tier       string
}

func (c claimRecord) check(pol policy, look look, now time.Time) (s seen, err error) {
	if s.tier, err = tierOf(c.Tier); err != nil {
		return s, kit.Unverifiable("claim "+c.Key+": "+err.Error(), err)
	}
	if s.dispatched, err = time.Parse(time.RFC3339, c.DispatchedAt); err != nil {
		return s, kit.Unverifiable("claim "+c.Key+": dispatchedAt "+c.DispatchedAt+" is not RFC3339", err)
	}
	if s.sign, s.unseen, err = look(c, s.dispatched); err != nil {
		return s, lookFailed{err}
	}
	s.liveness = notChecked
	if s.unseen == "" {
		s.liveness = pol.judge(s.tier, s.dispatched, s.sign, now)
	}
	return s, nil
}

// lookFailed is worded by each caller in its own way.
type lookFailed struct{ error }

func (p *pass) sweep(c claimRecord) error {
	keep := func(o outcome) { o.claim = c; p.swept = append(p.swept, o) }
	s, err := c.check(p.policy, p.look, p.now)
	if f, ok := err.(lookFailed); ok {
		return kit.Unverifiable("claim "+c.Key+": cannot resolve its observation", f.error)
	} else if err != nil {
		return err
	}
	if s.unseen != "" {
		keep(outcome{blind: true})
		fmt.Printf("%s  COULD-NOT-CHECK last=none via=- action=BLIND\n", c.Key)
		return nil
	}
	action, err := p.act(c, s.liveness)
	var source blind
	if errors.As(err, &source) {
		keep(outcome{blind: true})
		fmt.Printf("%s  COULD-NOT-CHECK via=%s action=STOP+BLIND (release not confirmed)\n", c.Key, string(source))
		return nil
	} else if err != nil {
		return kit.Unverifiable("claim "+c.Key+": action "+action+" failed", err)
	}
	last := sign{s.at, "-"}
	at := "none"
	if !s.at.IsZero() {
		at, last.what = stamp(s.at), or(s.what, "-")
	}
	keep(outcome{liveness: s.liveness, action: action, last: last})
	fmt.Printf("%s  %s last=%s via=%s action=%s\n", c.Key, s.liveness, at, last.what, action)
	return nil
}

func (p *pass) act(c claimRecord, liveness string) (action string, err error) {
	switch liveness {
	case neverStarted, silent:
		if p.dry {
			fmt.Fprintf(os.Stderr, "[dry-run] would arm STOP.run.%s then release dispatch claim %s (%s)\n", c.Key, c.Key, liveness)
			break
		}
		if err := kit.ArmRunStop(c.Key, fmt.Sprintf("desksupervise reclaim: %s %s (%s)", liveness, c.Key, p.tag())); err != nil {
			return actReclaim, err
		}
		if err := c.release(); err != nil {
			return actReclaim, err
		}
		p.journal(c, "reclaim", "", liveness)
	case overCap:
		if p.dry {
			fmt.Fprintf(os.Stderr, "[dry-run] would file a help-wanted issue for %s (blocked-timeout)\n", c.Key)
			break
		}
		if err := c.fileTimeout(); err != nil {
			return actBlocked, err
		}
		p.journal(c, "land", "blocked-timeout", liveness)
	default:
		return "none", nil
	}
	c.afterRun(p.dry)
	if liveness == overCap {
		return actBlocked, nil
	}
	return actReclaim, nil
}

func (p *pass) tag() string { return fmt.Sprintf("desksupervise-%d", p.now.UnixNano()) }

func (p *pass) journal(c claimRecord, verb, outcome, note string) {
	loop.Event{Loop: "desksupervise", Item: c.Item, RunID: p.tag(), Tier: c.Tier, Outcome: outcome, Note: note}.Journal(verb, kit.ResultOK)
}

func (c claimRecord) afterRun(dry bool) {
	if dry {
		if line, err := kit.HookDryRunLine(kit.HookAfterRun); err != nil {
			fmt.Fprintf(os.Stderr, "[dry-run] after_run hook plan unreadable for %s: %v\n", c.Key, err)
		} else {
			fmt.Fprintf(os.Stderr, "[dry-run] %s (%s)\n", line, c.Key)
		}
		return
	}
	if _, err := kit.RunHook(kit.HookAfterRun, kit.HookEnv{RunKey: c.Key, Repo: c.Repo}); err != nil {
		fmt.Fprintf(os.Stderr, "desksupervise: after_run hook failed for %s (action already completed): %v\n", c.Key, err)
	}
}

// fileTimeout raises an issue for a run past its cap. An issue that is there already will do.
func (c claimRecord) fileTimeout() error {
	fail := func(what string, err error) error {
		return fmt.Errorf("file blocked-timeout for %s: %s: %w", c.Key, what, err)
	}
	title := fmt.Sprintf("desksupervise: %s blocked-timeout (wall-cap exceeded)", c.Key)
	f, err := os.CreateTemp("", "desksupervise-blocked-timeout-*.md")
	if err != nil {
		return fail("cannot create a body file", err)
	}
	defer os.Remove(f.Name())
	_, err = fmt.Fprintf(f, "Dispatch claim `%s` for `%s` on branch `%s` exceeded its start-to-close budget. "+
		"It was dispatched at %s. The worker may still be running. Check the run before "+
		"retrying. The observer does not reclaim or redispatch this claim automatically.\n\n"+
		"### Evidence\n\n```\ndesksupervise tick --repo %s --dry-run\n%s  %s\n```\n",
		c.Key, c.Item, c.Branch, c.DispatchedAt, kit.ShellSingleQuote(c.Repo), c.Key, overCap)
	closed := f.Close()
	if err != nil {
		return fail("cannot write the body file", err)
	} else if closed != nil {
		return fail("cannot close the body file", closed)
	}
	out, err := exec.Command("deskfile", "new", "-R", c.Repo, "--title", title,
		"--body-file", f.Name(), "--label", "help wanted", "--raised-by", "verifier").CombinedOutput()
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == kit.ExitRefused && alreadyFiled(string(out), title) {
		return nil
	}
	return fmt.Errorf("%w (%s)", fail("deskfile new failed", err), strings.TrimSpace(string(out)))
}

// alreadyFiled reads deskfile's refusal: only a duplicate with this very title counts.
func alreadyFiled(out, title string) bool {
	for line := range strings.Lines(out) {
		if match, ok := strings.CutPrefix(line, preflight.DedupeRefusalPrefix); ok {
			number, rest, _ := strings.Cut(match, " ")
			issue, err := strconv.ParseUint(number, 10, 64)
			if err == nil && issue > 0 && strings.HasPrefix(rest, strconv.Quote(title)+" (score ") {
				return true
			}
		}
		if strings.HasPrefix(line, "refused:") {
			return false
		}
	}
	return false
}
