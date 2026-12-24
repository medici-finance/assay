package main

import (
	"fmt"
	"slices"
)

// answer is what one read of a repository gave.
type answer struct {
	lines  []string
	cut    string // how many it gave, when that is not all there is
	advice string // what to change then, before a baseline can exist
}

// poll is one pass over repositories against their baselines.
type poll struct {
	state baselines
	unit  string
	pace  int
	fetch func(repo string) (answer, error)
	// doubt says why an answer cannot be trusted against a baseline of prev lines, or "".
	doubt func(now, prev int) string
	// tell prints what changed since prev.
	tell func(repo string, prev, now []string) error
	// seeded, when set, follows a first baseline.
	seeded func(repo string, now []string) error

	armed, lines int // repositories and lines seeded
	degraded     bool
	fresh        bool // no repository had a baseline
	stopped      int  // the index at which the forge limited us, or -1
}

func (p *poll) bad(repo, format string, a ...any) {
	p.degraded = true
	fmt.Printf("MONITOR-DEGRADED: %s "+format+"\n", append([]any{repo}, a...)...)
}

func (p *poll) run(repos []string) error {
	p.fresh, p.stopped = !slices.ContainsFunc(repos, p.state.has), -1
	for i, repo := range repos {
		if i > 0 {
			pause(p.pace)
		}
		got, err := p.fetch(repo)
		if rateLimited(err) {
			p.stopped = i
			for _, r := range repos[i:] {
				p.bad(r, "rate-limited, skipped")
			}
			return nil
		}
		if !p.state.has(repo) {
			if err := p.seed(repo, got, err); err != nil {
				return err
			}
			continue
		}
		prev, readErr := p.state.read(repo)
		if readErr != nil {
			return refuse("cannot read state file '%s': %v", p.state.path(repo), readErr)
		}
		var why string
		if err != nil {
			why = fmt.Sprintf("read FAILED (forge: %s) —", diagnostic(err))
		} else if got.cut != "" {
			why = fmt.Sprintf("returned %s — results TRUNCATED, treating as could-not-check;", got.cut)
		} else if p.doubt != nil {
			why = p.doubt(len(got.lines), len(prev))
		}
		if why != "" {
			p.bad(repo, "%s keeping its previous %d %s(s)", why, len(prev), p.unit)
			continue
		}
		if err := p.tell(repo, prev, got.lines); err != nil {
			return err
		}
		if err := p.save(repo, got.lines); err != nil {
			return err
		}
	}
	return nil
}

func (p *poll) seed(repo string, got answer, err error) error {
	if err != nil {
		p.bad(repo, "seed read FAILED (forge: %s) — no baseline established, will retry next cycle", diagnostic(err))
		return nil
	}
	if got.cut != "" {
		p.bad(repo, "seed returned %s — results TRUNCATED, no baseline established; %s", got.cut, got.advice)
		return nil
	}
	if err := p.save(repo, got.lines); err != nil {
		return err
	}
	p.armed++
	p.lines += len(got.lines)
	if p.seeded != nil {
		return p.seeded(repo, got.lines)
	}
	return nil
}

func (p *poll) save(repo string, lines []string) error {
	if err := p.state.write(repo, lines); err != nil {
		return refuse("cannot write state file '%s': %v", p.state.path(repo), err)
	}
	return nil
}

func (p *poll) result(armed string) error {
	if p.degraded {
		return errDegraded
	}
	if p.fresh {
		fmt.Println("MONITOR-ARMED: " + armed)
	}
	return nil
}
