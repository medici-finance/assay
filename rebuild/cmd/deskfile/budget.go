package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/knob"
)

const (
	filedBound  = kit.PRBoundVerbNew
	attachBound = kit.PRBoundVerbAttach
	knobCap     = "issue.file.bound_per_pr"
	knobWindow  = "issue.file.window"
	knobCeiling = "write.bound.repo_hour"

	envRate       = "ASSAY_DESKFILE_NEW_RATE"
	envWindow     = "ASSAY_DESKFILE_NEW_WINDOW"
	defaultRate   = 3
	defaultWindow = 24 * time.Hour
)

// filedFor is how the audit line of a filing for a change begins. The cap below reads it back.
var filedFor = regexp.MustCompile(`(?s)^for-pr (\S+)#([0-9]+) role ([a-z0-9][a-z0-9._-]*) brief (\S+) \| (.*)$`)

// charge holds the filing to its budget: the session's own, or that of the change it is for.
func (r *request) charge(a *act) (b *binding, rates string, err error) {
	rate, window := sessionRate()
	if rate != defaultRate || window != defaultWindow {
		rates = fmt.Sprintf("rate-config: %d per %s (env)", rate, window)
	}
	if r.pr == nil {
		if !r.forceFile {
			if err := sessionBudget(r.repo, rate, window); err != nil {
				return nil, "", err
			}
		}
		return nil, rates, kit.AllowWriteRepoWide("deskfile", r.repo)
	}
	if b, err = a.bind(*r.pr, r.brief); err != nil {
		return nil, "", err
	}
	if !changeRef.MatchString(b.pr.String()) {
		return nil, "", kit.Refusedf("refused: --for-pr %q cannot be recorded", b.pr.String())
	}
	if b.brief != noBrief && !briefShown.MatchString(b.brief) {
		return nil, "", kit.Refusedf("refused: brief id %q is not well formed "+
			"(lower-case segments joined by ':' or '/', no spaces or '|')", b.brief)
	}
	if !roleShown.MatchString(r.role) {
		return nil, "", kit.Unverifiable(fmt.Sprintf("deskfile new --for-pr: counted role %q is not well formed", r.role), nil)
	}
	a.row.Verb, a.row.PR = filedBound, &b.pr.number
	a.bound = fmt.Sprintf("for-pr %s role %s brief %s | ", b.pr, r.role, b.brief)
	limit, err := setting("deskfile new --for-pr", knobCap, r.role)
	if err != nil {
		return nil, "", err
	}
	span, err := setting("deskfile new --for-pr", knobWindow, r.role)
	if err != nil {
		return nil, "", err
	}
	ceiling, err := repoCeiling()
	if err != nil {
		return nil, "", err
	}
	b.limits = "bound-config: " + limit.String() + "; " + span.String() + "; " + ceiling.String()
	a.notes[noteLimits] = b.limits
	if limit.N > 0 {
		if err := boundBudget(b.pr, r.role, limit.N, span.Duration()); err != nil {
			return nil, "", err
		}
	}
	if err := kit.AllowWrite("deskfile", b.pr.repo, b.pr.number); err != nil {
		return nil, "", err
	}
	return b, "", kit.AllowPRBoundWrite(r.repo, int(ceiling.N))
}

func setting(who, name, role string) (v knob.Value, err error) {
	set, err := knob.Read()
	if err == nil {
		v, err = set.Get(name, role)
	}
	if err != nil {
		return v, kit.Unverifiable(who+": cannot resolve "+name, err)
	}
	return v, nil
}

// repoCeiling is the last limit on all writes for changes of one repository. It cannot be off.
func repoCeiling() (knob.Value, error) {
	v, err := setting("deskfile", knobCeiling, "")
	if err == nil && v.N < 1 {
		err = kit.Unverifiable(fmt.Sprintf("deskfile: %s resolved to %d — the backstop is never off", knobCeiling, v.N), nil)
	}
	return v, err
}

func sessionRate() (rate int, window time.Duration) {
	rate, window = defaultRate, defaultWindow
	if v := strings.TrimSpace(os.Getenv(envRate)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			rate = n
		} else {
			fmt.Fprintf(os.Stderr, "NOTICE: %s=%q is not a positive integer — using the shipped default rate of %d filings per window\n",
				envRate, v, defaultRate)
		}
	}
	if v := strings.TrimSpace(os.Getenv(envWindow)); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			window = d
		} else {
			fmt.Fprintf(os.Stderr, "NOTICE: %s=%q is not a valid positive Go duration (e.g. 24h) — using the shipped default window of %s\n",
				envWindow, v, defaultWindow)
		}
	}
	return rate, window
}

// charged reports an audit line that used up budget: the issue was filed, or may have been.
func charged(result, detail string) bool {
	if result == kit.ResultUnverifiable {
		return strings.HasPrefix(detail, createSent)
	}
	return !slices.Contains([]string{kit.ResultRefused, kit.ResultNoop, kit.ResultRateLimited, kit.ResultDisabled, kit.ResultDryRun}, result)
}

// ledger collects the filings of a window that count.
type ledger struct {
	now    time.Time
	window time.Duration
	times  []time.Time
}

// stamp reads the time of an audit line, and whether it is in the window.
func (l *ledger) stamp(e kit.Entry, unreadable string) (ts time.Time, inside bool, err error) {
	if ts, err = time.Parse(time.RFC3339, e.TS); err != nil {
		return ts, false, kit.Unverifiable(fmt.Sprintf(unreadable, e.TS), err)
	}
	return ts, !ts.Before(l.now.Add(-l.window)), nil
}

// wait is how long until the oldest filing leaves the window, as a duration and as the refusals word it.
func (l *ledger) wait() (time.Duration, string) {
	free := slices.MinFunc(l.times, time.Time.Compare).Add(l.window + time.Second)
	d := free.Sub(l.now)
	if d <= 0 {
		d = time.Second
	}
	return d, fmt.Sprintf("retry-after: %ds (free at %s)", int(d/time.Second), free.UTC().Format(time.RFC3339))
}

func sessionBudget(repo string, rate int, window time.Duration) error {
	session, l := kit.SessionTag(), ledger{now: time.Now(), window: window}
	entries, err := kit.LoadEntries()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Tool != "deskfile" || e.Verb != "new" || e.Repo != repo || e.SessionTag != session || !charged(e.Result, e.Detail) {
			continue
		}
		ts, inside, err := l.stamp(e, "deskfile budget: audit entry has an unparseable ts %q — run `deskaudit recover` (quarantines the bad line and "+
			"carries good entries forward; a plain move resets the budget + idempotency)")
		if err != nil {
			return err
		}
		if inside {
			l.times = append(l.times, ts)
		}
	}
	if len(l.times) < rate {
		return nil
	}
	after, when := l.wait()
	return kit.RateLimitedAfter(fmt.Sprintf(
		"refused: deskfile new-issue rate exhausted (%d `new` on %s within the last %s for session %q; "+
			"rate %d per %s) — %s. Attach further observations to an existing "+
			"issue instead of filing new ones, or wait for the window to roll. This is YOUR agent's rate, not "+
			"the whole fan-out's. Raise the pace with %s / %s, or file one issue now with `--force-file "+
			"--reason <r>` (audit-logged, does not reset the count). DO NOT retry-loop by varying $DESK_SESSION "+
			"(or the harness session id): each `new` audit line records the sessionTag it charged, so rotating "+
			"the ID leaves a trail, it does not erase one.",
		len(l.times), repo, window, session, rate, window, when, envRate, envWindow), after)
}

func boundBudget(pr pullRef, role string, limit int64, window time.Duration) error {
	l := ledger{now: time.Now(), window: window}
	entries, err := kit.LoadEntries()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Tool != "deskfile" || e.Verb != filedBound {
			continue
		}
		ts, inside, err := l.stamp(e, "deskfile bound-filing cap: audit entry has an unparseable ts %q — run `deskaudit recover`")
		if err != nil {
			return err
		}
		if !inside {
			continue
		}
		m, n := filedFor.FindStringSubmatch(e.Detail), 0
		if m == nil {
			err = fmt.Errorf("bound audit entry has an unreadable prefix")
		} else {
			n, err = strconv.Atoi(m[2])
		}
		if err != nil {
			return kit.Unverifiable("deskfile bound-filing cap: a "+filedBound+" audit entry in the window cannot be read — run `deskaudit recover`", err)
		}
		if charged(e.Result, m[5]) && m[3] == role && n == pr.number && strings.EqualFold(m[1], pr.repo) {
			l.times = append(l.times, ts)
		}
	}
	if int64(len(l.times)) < limit {
		return nil
	}
	after, when := l.wait()
	return kit.RateLimitedAfter(fmt.Sprintf(
		"refused: bound-filing cap reached (%d filings bound to %s by role %s within the last %s; %s = %d) — "+
			"%s. Attach further observations to an issue already filed for this change request instead.",
		len(l.times), pr, role, window, knobCap, limit, when), after)
}
