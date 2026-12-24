package main

import (
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const label = "wrote-to-the-test"

type request struct {
	repo   string
	number int
	dryRun bool
	kind   kit.TargetKind
}

func parseCheck(args []string) (req request, err error) {
	refuse := func(format string, a ...any) (request, error) {
		return request{}, kit.Refusedf("check: "+format, a...)
	}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.BoolVar(&req.dryRun, "dry-run", false, "resolve the verdict and print it, but never write the label")
	kind := fs.String("kind", "", "force the object kind for <number>: mr (pr is accepted as an alias of mr) — matters when GitLab's separate issue/MR sequences both have a match at this number; default resolves automatically. issue is refused: an issue has no diff to check")
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return refuse("%s", err)
		}
		if args = fs.Args(); len(args) == 0 {
			break
		}
		pos, args = append(pos, args[0]), args[1:]
	}
	if len(pos) != 2 {
		return refuse("want exactly two positionals <owner/repo> <number>, got %d", len(pos))
	}
	req.repo = strings.TrimSpace(pos[0])
	if owner, name, _ := strings.Cut(req.repo, "/"); owner == "" || name == "" || strings.Contains(name, "/") {
		return refuse("repo %q is not <owner/repo>", kit.StripControl(req.repo))
	}
	if req.number, err = strconv.Atoi(strings.TrimLeft(strings.TrimSpace(pos[1]), "#!")); err != nil || req.number <= 0 {
		return refuse("number %q is not a positive integer", kit.StripControl(pos[1]))
	}
	if *kind != "" {
		if req.kind, err = kit.ParseTargetKind(*kind); err != nil {
			return request{}, err
		}
		if req.kind == kit.TargetIssue {
			return request{}, kit.Refused("refused: --kind issue: an issue has no diff — " +
				"check evaluates a pull/merge request's protected-path touch (use --kind mr)")
		}
	}
	return req, nil
}

// touched is one path of the change. verify: it is a brief whose Verify section the change edits, or may edit.
type touched struct {
	path   string
	verify bool
}

func check(args []string) error {
	req, err := parseCheck(args)
	if err != nil {
		return err
	}
	if !kit.IsAllowedRepo(req.repo) {
		return kit.Refusedf("repo %q is outside the desk-tools repo set", kit.StripControl(req.repo))
	}
	role, _, err := cred.SessionRole("deskpathguard")
	if err != nil {
		return kit.Refused("refused: deskpathguard could not resolve which App role this session acts under (" + err.Error() +
			") — run inside a booted desk window (DESK_LOOP set) whose role the roster binds to an App.")
	}
	f, res, err := forge.OpenAs("deskpathguard", role, req.repo)
	if err != nil {
		return err
	}
	at := fmt.Sprintf("%s#%d", req.repo, req.number)
	var subject *forge.Issue
	if req.kind == "" {
		subject, err = f.GetIssue(res.Repo, req.number)
	} else {
		subject, err = f.GetIssueTyped(res.Repo, req.number, req.kind)
	}
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("could-not-check: cannot read %s before evaluating its protected-path touch", at), err)
	}
	c := comparison{forge: f, repo: res.Repo, number: req.number}
	c.before = c.revisions()
	entries, unclear, err := changedPaths(f, res.Repo, req.number)

	exempt := ""
	if err == nil {
		exempt = exemption(subject)
	}
	reason := "no protected path was touched alongside a non-brief, non-fixture file"
	if exempt != "" {
		reason = exempt
	}
	found := ""
	var outcomes []string
	if err == nil && exempt == "" {
		if found = conflict(entries); found != "" && len(unclear) > 0 {
			outcomes = c.settle(entries, unclear)
			found = conflict(entries)
		}
	}
	state := "checked-clean"
	switch {
	case err != nil:
		state, reason = "could-not-check", "the PR's diff could not be read — could-not-check is never rendered as clean"
	case found != "":
		state, reason = "checked-failed", found
	}
	fmt.Printf("deskpathguard: %s state=%s reason=%q\n", at, state, reason)
	for _, o := range outcomes {
		fmt.Println(o)
	}
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("could-not-check: %s's diff could not be read — %s", at, reason), nil)
	}
	if found == "" {
		fmt.Println("label: none")
		return nil
	}
	fmt.Printf("label: %s\ngate-forced: %[1]s\n", label)
	if req.dryRun {
		fmt.Printf("dry-run: would apply %q to %s and force gate: human\n", label, at)
		return nil
	}
	if err := kit.AllowWrite("deskpathguard", req.repo, req.number); err != nil {
		return err
	}
	change := forge.LabelChange{Target: kit.TargetChange, Add: []forge.LabelSpec{{Name: label}}}
	if _, err := f.ApplyLabels(res.Repo, req.number, change); kit.IsRefused(err) {
		return err
	} else if err != nil {
		return kit.Unverifiable(fmt.Sprintf("cannot apply %q to %s", label, at), err)
	}
	fmt.Printf("applied: %s on %s\n", label, at)
	return nil
}

// changedPaths lists both names of every changed file. unclear are the briefs whose diff does not say whether their
// Verify section changed.
func changedPaths(f forge.Forge, repo forge.Repo, number int) (entries []touched, unclear []pendingBrief, err error) {
	changed, err := f.ListChangedFiles(repo, number)
	if err != nil {
		return nil, nil, err
	}
	diff := ""
	if slices.ContainsFunc(changed, func(f forge.ChangedFile) bool { return isBrief(f.Filename) || isBrief(f.PreviousFilename) }) {
		if diff, err = f.ChangeDiff(repo, number); err != nil {
			return nil, nil, err
		}
	}
	for _, file := range changed {
		now, before := file.Filename, file.PreviousFilename
		verify := isBrief(before) && !isBrief(now)
		if isBrief(now) {
			impact := verifyImpact(diff, now, before)
			if impact == impactUnclear {
				unclear = append(unclear, pendingBrief{len(entries), now, before})
			}
			verify = impact != impactNone
		}
		for i, p := range []string{now, before} {
			if p != "" && (i == 0 || p != now) {
				entries = append(entries, touched{p, isBrief(p) && verify})
			}
		}
	}
	return entries, unclear, nil
}

func exemption(subject *forge.Issue) string {
	author := strings.ToLower(strings.TrimSpace(subject.Author.Login))
	for _, role := range []string{"desk", "verifier"} {
		bot, _ := kit.EffectiveConfig().RoleBotIdentity(role)
		if author != "" && slices.ContainsFunc(bot.AcceptedLogins(), func(l string) bool {
			return strings.ToLower(strings.TrimSpace(l)) == author
		}) {
			return "author is the " + role + " identity — exempt"
		}
	}
	if slices.ContainsFunc(subject.Labels, func(l string) bool {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(l)), "regen:")
	}) {
		return "PR carries a regen: label — exempt"
	}
	return ""
}

// conflict says which protected paths changed next to which ordinary ones, or "".
func conflict(entries []touched) string {
	var protected, other []string
	for _, e := range entries {
		if isProtected(e.path) || isBrief(e.path) && e.verify {
			protected = append(protected, e.path)
		}
		if !isBrief(e.path) && !isFixture(e.path) {
			other = append(other, e.path)
		}
	}
	if len(protected) == 0 || len(other) == 0 {
		return ""
	}
	return "touches a protected path (" + strings.Join(protected, ", ") +
		") alongside a non-brief, non-fixture file (" + strings.Join(other, ", ") + ")"
}
