package main

import (
	"fmt"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// act is one outward write: what was asked, and, below entries, what is known so far of the row it leaves in the audit log.
type act struct {
	args         []string
	repo         string
	target       forge.Repo
	number       int
	verdict      string
	shape        shape
	wantHead     string
	bodyFile     string
	body         []byte
	kind         forge.Target // as --kind states it, or ""
	dry, explain bool
	wait         time.Duration

	entries            []kit.Entry
	forge              *backend
	verb, head, digest string
}

// outcome is how a run ended: the class that the audit log and its meters count, what to print, and the error if any.
type outcome struct {
	class, detail string
	err           error
}

func refuse(format string, args ...any) outcome {
	detail := fmt.Sprintf(format, args...)
	return outcome{kit.ResultRefused, detail, kit.Refused("refused: " + detail)}
}

// unsure ends a run that could not check something and has written nothing; unsureAfter one that may have written.
func unsure(cause error, format string, args ...any) outcome {
	detail := fmt.Sprintf(format, args...)
	return outcome{kit.ResultUnwritten, detail, kit.Unverifiable(detail, cause)}
}

func unsureAfter(cause error, format string, args ...any) outcome {
	out := unsure(cause, format, args...)
	out.class = kit.ResultUnverifiable
	return out
}

func failedAfter(err error) outcome { return outcome{kit.ResultForError(err), err.Error(), err} }

func failed(err error) outcome {
	out := failedAfter(err)
	if out.class == kit.ResultUnverifiable {
		out.class = kit.ResultUnwritten
	}
	return out
}

func noop(detail string) outcome { return outcome{class: kit.ResultNoop, detail: detail} }
func rehearsed(detail string) outcome {
	return outcome{class: kit.ResultDryRun, detail: "DRY RUN: " + detail}
}
func done(detail string) outcome { return outcome{class: kit.ResultOK, detail: detail} }

// run makes the attempt that plan describes, and with --wait another once the budget has room. It returns the exit code.
func (a *act) run(plan func() outcome) int {
	deadline := time.Now().Add(a.wait)
	for attempt := 1; ; attempt++ {
		code, err := a.attempt(plan)
		if a.wait <= 0 || !kit.IsRateLimited(err) {
			return code
		}
		free := kit.RetryAfterOf(err)
		if free <= 0 {
			return code
		}
		if time.Now().Add(free).After(deadline) {
			note(": rate-limited; the budget frees in %s, which is past the "+
				"--wait budget of %s — not waiting. Re-run with a longer --wait rather than "+
				"falling back to a raw `gh pr review` (it has no --head pin).", free, a.wait)
			return code
		}
		note(": rate-limited (attempt %d); --wait is set, sleeping %s for the "+
			"budget to free rather than dropping to an unpinned fallback", attempt, free)
		time.Sleep(free + time.Second)
	}
}

// attempt holds the audit lock from the budget check until the row is written.
func (a *act) attempt(plan func() outcome) (int, error) {
	a.verb, a.head, a.digest = "deskpost", "", ""
	dir, err := kit.StateDir()
	if err != nil {
		return a.record(failed(kit.Unverifiable("cannot resolve desk-tools dir (HOME missing?)", err)))
	}
	lock, err := kit.AcquireAuditLock(dir, kit.AuditLockWait)
	if err != nil {
		return a.record(outcome{kit.LockStepResult(err, kit.ResultUnwritten), err.Error(), err})
	}
	defer lock.Release()
	if a.entries, err = kit.LoadEntries(); err != nil {
		return a.record(outcome{kit.ResultUnwritten, err.Error(), err})
	}
	if err := kit.AllowWriteAt("deskpost", a.repo, a.number, time.Now()); err != nil {
		return a.record(failedAfter(err))
	}
	return a.record(plan())
}

func (a *act) row() kit.Entry {
	e := kit.Entry{Tool: "deskpost", Verb: a.verb, ArgsDigest: kit.ArgsDigest(a.args), BodyDigest: a.digest, Repo: a.repo, PR: &a.number}
	if a.head != "" {
		head := a.head
		e.HeadSHA = &head
	}
	return e
}

func (a *act) record(out outcome) (int, error) {
	e := a.row()
	e.Result, e.Detail = out.class, out.detail
	if err := kit.LogOutwardAct(e); err != nil {
		note(": WARNING: could not write audit line: %v", err)
	}
	if out.err != nil {
		note(": %s", out.detail)
	} else if out.detail != "" {
		fmt.Fprintln(stdout, "deskpost: "+out.detail)
	}
	return kit.ExitCodeOf(out.err), out.err
}

// postedBefore looks for this write in the audit log.
func (a *act) postedBefore(match func(kit.Entry) bool) bool {
	for _, e := range a.entries {
		head := ""
		if e.HeadSHA != nil {
			head = *e.HeadSHA
		}
		if e.Repo == a.repo && e.Verb == a.verb && e.PR != nil && *e.PR == a.number && head == a.head && match(e) {
			return true
		}
	}
	return false
}
