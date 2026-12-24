package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

var branchName = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]*$`)

const detachedHead = "detached HEAD — check out a feature branch first"

func (a *act) create(args []string) error {
	fs := a.flags()
	title := fs.String("title", "", "")
	bodyFile := fs.String("body-file", "", "")
	bodyMin := fs.String("body-min", "", "")
	base := fs.String("base", "main", "")
	decided := fs.String("decided", "", "")
	online := fs.Bool("check-remote", false, "")
	apply, reason := scan.RegisterOverride(fs, "deskpr", "create")
	if err := parse(fs, args); err != nil {
		return err
	}
	if a.offline && *online {
		return kit.Refused("refused: --check and --check-remote are mutually exclusive")
	}
	if fs.NArg() != 0 {
		return kit.Refused("refused: create takes no positional arguments")
	}
	if err := a.allowOverride(apply, *reason); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(*title) == "":
		return kit.Refused("refused: --title is required" + change.OfflineHint("deskpr", "--check"))
	case (*bodyFile == "") == (*bodyMin == ""):
		return kit.Refused("refused: provide exactly one of --body-file or --body-min")
	case !branchName.MatchString(*base):
		return kit.Refused("refused: --base must be a plain branch name")
	}
	body, err := *bodyMin, error(nil)
	if *bodyFile != "" {
		body, err = readBody(*bodyFile)
	} else if len(body) > maxBody {
		err = kit.Refusedf("refused: --body-min exceeds %d bytes", maxBody)
	}
	if err == nil {
		body, err = a.decide(body, *decided)
	}
	if err == nil {
		err = a.scan("PR body", body, scan.Surface)
	}
	if err == nil {
		err = a.enter()
	}
	if err != nil {
		return err
	}
	issue, err := a.checkTrailer(body)
	if err != nil {
		return err
	}
	if t := titled(*title, body); t != *title {
		*title = t
		notice("PR title prefixed with its brief id: %s", t)
	}
	body, added := a.withBanner(body)
	if added {
		notice("added the gate: human decision banner to the PR body (lifecycle-v1 §4.5; informs, blocks nothing)")
	}
	if err := a.preflight(*base, detachedHead, true); err != nil {
		return err
	}
	if err := a.checkDestination(); err != nil {
		return err
	}
	if err := a.checkAuthoring(body, tracking+*base); err != nil {
		return err
	}
	if err := a.checkTransport(); err != nil {
		return err
	}
	if a.offline {
		fmt.Fprintln(os.Stderr, "publish-identity: remote branch head was not checked (offline); judging the whole base-to-HEAD range. "+
			"A real create confirms the destination before checking new commits.")
		if err := a.checkIdentity(*base, "", ""); err != nil {
			return err
		}
	}
	if err := a.scanPush(*title, a.branch); err != nil {
		return err
	}
	if err := a.selfContained(issue, scan.Field{Name: "PR body", Text: body}, scan.Field{Name: "PR title", Text: *title}); err != nil {
		return err
	}
	if a.offline {
		fmt.Printf("check: title: %s\n", *title)
		return a.done(kit.ResultDryRun, "check: every local gate passed",
			"check: ok — every local gate passed; no connection opened, nothing pushed. "+
				"Not checked (needs the forge, not run here): an existing open PR on this branch, "+
				"the outward-write rate limit, the public-repo authorization gate (--check-remote runs it, read-only), "+
				"and the publish-identity range against the live destination branch.")
	}
	if *online {
		fmt.Fprintf(os.Stderr, "check-remote: reading %s branch %s through the session App and push destination; no outward write\n", a.repo, a.branch)
	}
	if err := a.connect(); err != nil {
		return err
	}
	open, err := a.forge.OpenChangeForBranch(a.target, a.branch)
	if err != nil {
		return kit.Unverifiable("cannot check for an existing PR on the branch", err)
	}
	if open != nil {
		a.row.PR = &open.Number
		return a.done(kit.ResultNoop, "open PR already exists "+open.URL, "noop: open PR already exists for %s: %s", a.branch, open.URL)
	}
	if err := change.PublicRepoGate(a.forge, a.target); err != nil {
		return err
	}
	p := push{source: "refs/heads/" + a.branch, branch: a.branch}
	if err := a.prove(&p, *base); err != nil {
		return err
	}
	if *online {
		return a.done(kit.ResultDryRun, "check-remote: confirmed destination and immutable source; no write",
			"check-remote: ok — local gates and credentialed destination/source proof passed; nothing pushed, no PR created, "+
				"no write budget spent. A later create rechecks all state; this is not a reusable authorization.")
	}
	if err := kit.AllowPRCreate(a.repo); err != nil {
		return err
	}
	a.wrote = true
	if _, err := a.push(p); err != nil {
		return err
	}
	a.follow(a.branch, p.ref())
	if body, err = change.WithOnBehalfOf(body, "", a.repo); err != nil {
		return err
	}
	ref, err := change.OpenDraft(a.forge, a.target, forge.DraftChangeInput{Title: *title, Body: body, Head: a.branch, Base: *base})
	if ref != nil && ref.Number > 0 {
		a.row.PR = &ref.Number
	}
	if err != nil && ref == nil {
		return kit.Unverifiable("create draft change failed", err)
	}
	if err != nil {
		return err
	}
	if *decided != "" {
		if err := a.labelDecided(ref.Number, ref.URL, "the PR was opened with its Desk-decided block"); err != nil {
			return err
		}
	}
	return a.done(kit.ResultOK, "created "+ref.URL+a.warnIfConflicting(ref.Number), "%s", ref.URL)
}
