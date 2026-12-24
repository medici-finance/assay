package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const (
	lifecycleApp      = "github-actions"
	lifecycleWorkflow = ".github/workflows/lifecycle-preflight.yml"
)

// delivers reports a description that says it delivers a brief; one whose trailers cannot be read might.
func delivers(body string) bool {
	ts, err := workref.ParseTrailers(body)
	return err != nil || slices.ContainsFunc(ts, func(t workref.Trailer) bool {
		return t.Kind == workref.TrailerBrief || t.Kind == workref.TrailerCrossRepoBrief
	})
}

func (g *gate) lifecycleBinds() (bool, error) {
	required, err := g.requiredChecks()
	if err != nil {
		return false, unknown(lifecycle, err, "cannot read the base branch's required status checks, so whether %s is adopted "+
			"there cannot be established — could-not-check is never 'not adopted'", lifecycle)
	}
	return slices.ContainsFunc(required, func(c string) bool { return strings.TrimSpace(c) == lifecycle }), nil
}

// checkLifecycle wants a green lifecycle check of this pull request, from the workflow on the base branch, where that
// branch requires one.
func (g *gate) checkLifecycle() (binds bool, err error) {
	if !delivers(g.pr.Body) {
		return false, nil
	}
	if binds, err = g.lifecycleBinds(); err != nil || !binds {
		return false, err
	}
	for _, t := range workref.ScanTrailers(g.pr.Body) {
		if t.Kind == workref.TrailerCrossRepoBrief {
			return false, unknown(lifecycle, nil, "the PR declares a Cross-repo-brief: delivery, which this repository's %s never "+
				"judges — maintainer lane: confirm the brief's lifecycle in its own repository, then flip by hand "+
				"(docs/lifecycle-preflight.md)", lifecycle)
		}
	}
	runsCI := func(path string) bool {
		path = strings.TrimPrefix(strings.TrimSpace(path), "./")
		return strings.HasPrefix(path, ".github/workflows/") || strings.HasPrefix(path, ".github/actions/")
	}
	for _, f := range g.files {
		if runsCI(f.Filename) || runsCI(f.PreviousFilename) {
			return false, unknown(lifecycle, nil, "the PR changes %s, a workflow or action definition — a %s run at %s may come from "+
				"the PR's own workflow, so it cannot vouch for this PR; a maintainer must verify the delivery", f.Filename, lifecycle, short(g.head))
		}
	}
	i := slices.IndexFunc(g.checks, func(c change.Check) bool { return c.Name == lifecycle })
	if i < 0 || g.checks[i].IsStatus {
		note := ""
		if i >= 0 {
			note = " (a commit status with that context is not accepted: only a check run created by " + lifecycleApp + ")"
		}
		return false, unknown(lifecycle, nil, "delivering PR has no successful %s check run at %s%s; an absent or previous-head result is not a pass",
			lifecycle, short(g.head), note)
	}
	return true, g.checkLifecycleRun(g.checks[i])
}

func (g *gate) checkLifecycleRun(c change.Check) error {
	if c.AppSlug != lifecycleApp {
		return unknown(lifecycle, nil, "the latest %s check run at %s was created by App %q, not %s — a check run "+
			"from any other producer is not the lifecycle verdict", lifecycle, short(g.head), kit.StripControl(c.AppSlug), lifecycleApp)
	}
	title, err := g.lifecycleSubject(c.RunID)
	if err != nil {
		return err
	}
	if title != fmt.Sprintf("lifecycle-preflight PR #%d", g.number) {
		return unknown(lifecycle, nil, "the 1 %s run(s) at %s judged another PR at the same head commit, not PR #%d — "+
			"a by-commit result for a different change is not this PR's verdict; rerun lifecycle-preflight for this PR", lifecycle, short(g.head), g.number)
	}
	if !strings.EqualFold(c.Status, "completed") || !strings.EqualFold(c.Conclusion, "success") {
		return unknown(lifecycle, nil, "the mandatory lifecycle check at %s has not completed successfully; statusgen must validate "+
			"the proposed implementation transition before ready-flip", short(g.head))
	}
	stamp, err := g.bodyEditedAt()
	if err != nil {
		return unknown(lifecycle, err, "cannot read the current PR body edit time")
	}
	if stamp == "" {
		return nil
	}
	edited, err := time.Parse(time.RFC3339Nano, stamp)
	started, startErr := time.Parse(time.RFC3339Nano, c.StartedAt)
	if err != nil || startErr != nil || started.Before(edited) {
		return unknown(lifecycle, nil, "the successful check predates the current delivery declaration, or its time cannot be proven; "+
			"rerun lifecycle-preflight after the PR body edit")
	}
	return nil
}

// lifecycleSubject is the title of the workflow run behind the check, once that is the right workflow at this head.
func (g *gate) lifecycleSubject(id string) (title string, err error) {
	unbound := func(err error, why string, args ...any) (string, error) {
		return "", unknown(lifecycle, err, "the %s check run at %s cannot be bound to PR #%d (%s) — a by-commit result whose "+
			"change is unproven is not this PR's verdict", lifecycle, short(g.head), g.number, fmt.Sprintf(why, args...))
	}
	if id == "" {
		return unbound(nil, "the forge reported no workflow run for it")
	}
	run, err := forge.RunSubject(g.forge, g.target, forge.RunRef{ID: id})
	switch {
	case err != nil:
		return unbound(err, "its workflow run %s could not be read", id)
	case run == nil:
		return unbound(nil, "its workflow run %s returned nothing", id)
	case run.Event != "pull_request" || run.Path != lifecycleWorkflow:
		return unbound(nil, "workflow run %s is %q on event %q, not %s on pull_request",
			id, kit.StripControl(run.Path), kit.StripControl(run.Event), lifecycleWorkflow)
	case !strings.EqualFold(run.HeadSHA, g.head):
		return unbound(nil, "workflow run %s ran at %s, not at the head", id, short(kit.StripControl(run.HeadSHA)))
	}
	return run.DisplayTitle, nil
}
