// deskautolane runs the auto-approve lane: a pull request enters by its category and leaves for good by its score.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	tool        = "deskautolane"
	laneLoop    = "review-desk"
	laneLabel   = "auto-lane"
	ejectMarker = "<!-- deskautolane:eject -->"
)

type lane struct {
	config
	verb, slug, root, fpyFile string
	rulings, rulingsSlug      string // the register's path and repository
	number                    int
	dry, quiet                bool
	repo, rulingsRepo         forge.Repo
	forge                     forge.Forge
	defaults                  map[string]string // the default branch by lower-case repository
	head                      string
	wrote                     bool
}

func main() {
	kit.Main(kit.Command{Name: tool, Usage: usage, NoRelease: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	l, err := parse(args)
	if err == nil {
		err = refusedf("unknown verb %q — the verb set is CLOSED: check, recompute, merge", kit.StripControl(l.verb))
		if verb := map[string]func() error{"check": l.check, "recompute": l.recompute, "merge": l.merge}[l.verb]; verb != nil {
			err = verb()
		}
		l.audit(err)
	}
	if err != nil {
		fmt.Fprint(os.Stderr, tool+": ") // which a stop flag's refusal goes without
	}
	return err
}

func refusedf(format string, a ...any) error {
	return kit.Refused("refused: " + fmt.Sprintf(format, a...))
}

func refused(condition, format string, a ...any) error {
	return kit.Refused("refused: " + condition + " — " + fmt.Sprintf(format, a...))
}

func unknown(condition string, err error, format string, a ...any) error {
	return kit.Unverifiable("could-not-check: "+condition+" — "+fmt.Sprintf(format, a...), err)
}

func short(sha string) string { return sha[:min(7, len(sha))] }

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// ok tells that a condition holds, which --quiet leaves out.
func (l *lane) ok(condition, format string, a ...any) {
	if !l.quiet {
		fmt.Printf(condition+" OK"+format+"\n", a...)
	}
}

func (l *lane) name() string { return fmt.Sprintf("%s#%d", l.slug, l.number) }

func parse(args []string) (*lane, error) {
	l := &lane{verb: args[0], defaults: map[string]string{}}
	args = args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		var err error
		if l.number, err = strconv.Atoi(args[0]); err != nil || l.number <= 0 {
			return nil, refusedf("the PR argument must be a positive number, got %s", kit.StripControl(args[0]))
		}
		args = args[1:]
	}
	fs := flag.NewFlagSet(tool, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&l.slug, "repo", "", "")
	fs.StringVar(&l.root, "root", ".", "")
	fs.StringVar(&l.rulings, "rulings", "docs/streams/issue-flow/rulings.md", "")
	fs.StringVar(&l.rulingsSlug, "rulings-repo", "", "")
	fs.StringVar(&l.fpyFile, "fpy-file", "", "")
	fs.BoolVar(&l.dry, "dry-run", false, "")
	fs.BoolVar(&l.quiet, "quiet", false, "")
	if err := fs.Parse(args); err != nil {
		return nil, refusedf("bad flags: %v", err)
	}
	if fs.NArg() != 0 {
		return nil, refusedf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	l.slug, l.rulings = strings.TrimSpace(l.slug), strings.TrimSpace(l.rulings)
	if l.slug == "" {
		return nil, refusedf("--repo <owner/repo> is required")
	}
	if l.rulingsSlug = strings.TrimSpace(l.rulingsSlug); l.rulingsSlug == "" {
		l.rulingsSlug = l.slug
	}
	l.repo, l.rulingsRepo = split(l.slug), split(l.rulingsSlug)
	if l.rulings == "" || l.rulings[0] == '/' || path.Clean(l.rulings) != l.rulings || l.rulings == ".." || strings.HasPrefix(l.rulings, "../") {
		return nil, refusedf("--rulings must be a clean repo-relative path, got %s", kit.StripControl(l.rulings))
	}
	if !anyGlob([]string{rulingsGlob}, l.rulings) {
		return nil, refusedf("--rulings %s is not a rulings register on the lane's compiled never-admit set (%s), so a lane merge could edit its own "+
			"enactment line", kit.StripControl(l.rulings), rulingsGlob)
	}
	if l.verb != "check" && l.number == 0 {
		return nil, refusedf("%s requires a PR number", kit.StripControl(l.verb))
	}
	if l.dry && l.verb != "merge" {
		return nil, refusedf("--dry-run applies to merge only")
	}
	return l, nil
}

func split(slug string) forge.Repo {
	owner, name, _ := strings.Cut(slug, "/")
	return forge.Repo{Owner: owner, Name: name}
}

func (l *lane) checkCaller() error {
	const condition = "caller-role"
	raw := strings.TrimSpace(os.Getenv("DESK_LOOP"))
	if raw == "" {
		return refused(condition, "$DESK_LOOP is unset; the lane belongs to %s", laneLoop)
	}
	names, known := kit.LoopFlagNames(raw)
	if !known {
		return unknown(condition, nil, "$DESK_LOOP=%q is not a loop name the kill switch recognises", raw)
	}
	if names[0] != laneLoop {
		return refused(condition, "this session presents loop %q; the lane belongs to %s", names[0], laneLoop)
	}
	l.ok(condition, ": caller presents %s", laneLoop)
	return nil
}

// open checks who asks, the lane's settings and the token, and connects to the forge.
func (l *lane) open() error {
	if err := l.checkCaller(); err != nil {
		return err
	}
	if !kit.IsAllowedRepo(l.slug) {
		return refusedf("%s is not in the desk repo set", kit.StripControl(l.slug))
	}
	if err := l.configure(); err != nil {
		return err
	}
	for _, role := range []string{"reviewer", "worker"} {
		if err := kit.RequireRole(role); err != nil {
			return unknown("area-admit", nil, "%v", err)
		}
	}
	if l.repo.Owner == "" || l.repo.Name == "" {
		return refusedf("--repo must be owner/name")
	}
	if r := l.rulingsRepo; r.Owner == "" || r.Name == "" || !kit.IsAllowedRepo(l.rulingsSlug) || !strings.EqualFold(r.Owner, l.repo.Owner) {
		return refusedf("--rulings-repo %s must be an owner/name in the desk repo set, under %s",
			kit.StripControl(l.rulingsSlug), kit.StripControl(l.repo.Owner))
	}
	const condition = "app-token"
	role, found := cred.RoleForLoop(laneLoop)
	if !found {
		return unknown(condition, nil, "loop %s has no App role", laneLoop)
	}
	if _, file, err := cred.RoleToken(role, l.slug); err != nil {
		if strings.TrimSpace(file) == "" {
			file = "(the minter named no token path)"
		}
		return refused(condition, "the %s App installation token for %s could not be minted or read (%s): %v. deskautolane never falls back to an "+
			"ambient credential.", role, l.repo.Owner, file, err)
	}
	var err error
	if l.forge, _, err = forge.Open(l.repo, role); err != nil {
		return err
	}
	l.ok(condition, ": reads and writes authenticate as the %s App", role)
	return nil
}

func readDefaultBranch(f forge.Forge, repo forge.Repo) (string, error) {
	raw, err := f.RepoHardeningRead(repo, "repo")
	if err != nil {
		return "", fmt.Errorf("the repo document of %s could not be read: %w", repo.Slug(), err)
	}
	var doc struct {
		Branch string `json:"default_branch"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || strings.TrimSpace(doc.Branch) == "" {
		return "", errors.New("the repo document of " + repo.Slug() + " names no default branch")
	}
	return strings.TrimSpace(doc.Branch), nil
}

// readOpen connects and gathers the facts of an open pull request.
func (l *lane) readOpen() (*facts, error) {
	if err := l.open(); err != nil {
		return nil, err
	}
	f, err := l.gather()
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(f.pr.State, "open") {
		return nil, refused("pr-open-ready", "PR #%d is %s", l.number, f.pr.State)
	}
	return f, nil
}

// checkBase refuses a pull request that is not for the default branch, and areas that the repository's surfaces forbid.
func (l *lane) checkBase(f *facts) error {
	const condition = "area-admit"
	if f.baseErr != nil {
		return unknown(condition, f.baseErr, "the default branch of %s could not be resolved, so the PR's base cannot be checked against it", l.slug)
	}
	if strings.TrimSpace(f.pr.BaseRef) != f.base {
		return refused(condition, "PR #%d targets %q, not the default branch %q; the lane admits and merges only into the default branch",
			l.number, kit.StripControl(f.pr.BaseRef), f.base)
	}
	if f.surfacesErr != nil {
		return unknown(condition, f.surfacesErr, "the base branch's .assay-surfaces could not be read")
	}
	if l.areasIn(l.slug) == nil {
		return nil
	}
	if !f.declared {
		return l.refuseConfig(fmt.Sprintf("refused: area repo declares no surfaces: %s has no .assay-surfaces file on its base branch, so the surface "+
			"tier is absent and the lane admits nothing there", l.slug))
	}
	if err := l.refuseConfig(l.surfaceProblem(l.slug, f.surfaces)); err != nil {
		return err
	}
	return l.refuseConfig(l.areaProblem(l.slug))
}

func (l *lane) check() error {
	if err := l.open(); err != nil {
		return err
	}
	var problems []error
	if err := l.checkEnacted(); err != nil {
		fmt.Printf("enactment: not enacted — %s\n", firstLine(err.Error()))
		problems = append(problems, err)
	} else {
		fmt.Printf("enactment: %s signed by the blessing authority\n", rulingID)
	}
	if err := l.checkArmed(); err != nil {
		problems = append(problems, err)
	}
	if l.number > 0 {
		f, err := l.gather()
		if err != nil {
			return err
		}
		ejected, err := l.ejected(f)
		if err != nil {
			return err
		}
		if err := l.checkBase(f); err != nil {
			return err
		}
		v := l.decide(f)
		v.print(l.ejectLine)
		in := "yes"
		if f.notInLane != "" {
			in = "no — " + f.notInLane
		}
		fmt.Printf("prior-ejection: %t\nin-lane: %s\n", ejected, in)
		switch {
		case ejected:
			problems = append(problems, refusedf("prior-ejection"))
		case v.onlyUnread():
			problems = append(problems, kit.Unverifiable("could-not-check: "+v.unreadCondition(), nil))
		case v.reasons != nil:
			problems = append(problems, kit.Refused("would eject: "+strings.Join(v.reasons, ", ")))
		}
	}
	if problems == nil {
		return nil
	}
	if i := slices.IndexFunc(problems, kit.IsRefused); i >= 0 {
		return problems[i]
	}
	return problems[0]
}

func (l *lane) recompute() error {
	f, err := l.readOpen()
	if err != nil {
		return err
	}
	ejected, err := l.ejected(f)
	if err != nil {
		return err
	}
	if err := l.checkBase(f); err != nil {
		return err
	}
	v := l.decide(f)
	v.print(l.ejectLine)
	inLane := f.notInLane == ""
	switch {
	case inLane && v.onlyUnread():
		return unknown(v.unreadCondition(), nil, "unreadable input(s): %s", strings.Join(v.unread, ", "))
	case inLane && ejected:
		return l.eject(f, append([]string{"prior-ejection"}, v.reasons...))
	case inLane && v.reasons != nil:
		return l.eject(f, v.reasons)
	case inLane:
		fmt.Printf("in lane: %s at %s — no signal\n", l.name(), short(f.head))
		return nil
	case ejected:
		return refused("prior-ejection", "%s was ejected earlier; nothing re-admits it", l.name())
	case v.reasons != nil:
		return refused("area-admit", "not admitted: %s", strings.Join(v.reasons, ", "))
	case hasLabel(f.pr.Labels, laneLabel):
		return refused("area-admit", "%s", f.notInLane)
	}
	if err := l.checkEnacted(); err != nil {
		return kit.Refusedf("admit: %s is admissible (NOT written — the lane is not enacted: %s)", l.name(), firstLine(err.Error()))
	}
	l.wrote = true
	if _, err := l.forge.ApplyLabels(l.repo, l.number, forge.LabelChange{Add: []forge.LabelSpec{{Name: laneLabel, Color: "5319e7"}}}); err != nil {
		return kit.Unverifiable("could-not-check: the admission label write on "+l.name()+" failed", err)
	}
	l.log("autolane:admit", kit.ResultOK, "admitted")
	fmt.Printf("admitted: %s at %s\n", l.name(), short(f.head))
	return nil
}

func (l *lane) merge() error {
	f, err := l.readOpen()
	if err != nil {
		return err
	}
	if f.pr.Draft {
		return refused("pr-open-ready", "PR #%d is still a draft; a lane merge follows the ready flip, never precedes it", l.number)
	}
	if f.head == "" {
		return unknown("pr-open-ready", nil, "PR #%d reports no head", l.number)
	}
	l.ok("pr-open-ready", ": open, ready, at %s", short(f.head))
	ejected, err := l.ejected(f)
	if err != nil {
		return err
	}
	if ejected {
		return refused("prior-ejection", "%s was ejected from the lane earlier. The ejection is one-way: a later clean recompute does not re-admit it.",
			l.name())
	}
	l.ok("prior-ejection", ": no ejection recorded for %s", l.name())
	if err := l.checkBase(f); err != nil {
		return err
	}
	if f.notInLane != "" {
		return refused("area-admit", "not admitted: %s", f.notInLane)
	}
	v := l.decide(f)
	if v.onlyUnread() {
		return unknown(v.unreadCondition(), nil, "unreadable input(s): %s; nothing merges on an unread input", strings.Join(v.unread, ", "))
	}
	if v.reasons != nil && l.dry {
		would := "dry-run: would eject: " + strings.Join(v.reasons, ", ")
		fmt.Println(would)
		return kit.Refused(would + " (NOT written — --dry-run writes nothing)")
	}
	if v.reasons != nil {
		return l.eject(f, v.reasons)
	}
	l.ok("area-admit", ": every changed path inside an opted-in area, no tripwire")
	l.ok("score", ": %d (line %d)", len(v.fired), l.ejectLine)
	for _, step := range []func(*facts) error{l.checkApproved, l.checkGreen, l.checkMergeable} {
		if err := step(f); err != nil {
			return err
		}
	}
	if err := change.CheckHolds(f.pr.Body, l.repo, l.forge); err != nil {
		return err
	}
	l.ok("hold-until", ": no unlifted hold in the description")
	if err := l.checkArmed(); err != nil {
		return err
	}
	if err := l.checkEnacted(); err != nil {
		return err
	}
	l.ok(signed, ": %s's Sign-off resolves to the blessing authority", rulingID)

	now, err := l.forge.GetPullRequest(l.repo, l.number)
	if err != nil {
		return unknown("head-stable", err, "the PR could not be re-read")
	}
	if head := strings.TrimSpace(now.HeadSHA); head != f.head {
		return refused("head-stable", "the head moved during the checks (%s -> %s)", short(f.head), short(head))
	}
	if err := change.CheckHolds(now.Body, l.repo, l.forge); err != nil {
		return err
	}
	l.ok("head-stable", ": still %s", short(f.head))
	if l.dry {
		fmt.Printf("dry-run: would merge %s into %s (merge commit)\n", f.head, f.pr.BaseRef)
		return nil
	}
	return refused("merge-write", "every condition held for %s at %s, but this release carries NO merge mutation: the lane's merge operation is a "+
		"separate, later change. Nothing was merged.", l.name(), short(f.head))
}

// eject moves a pull request to the human queue. Its audit line keeps it out of the lane even when a write fails.
func (l *lane) eject(f *facts, reasons []string) error {
	why := strings.Join(reasons, ", ")
	if err := l.checkEnacted(); err != nil {
		return kit.Refusedf("eject: %s (NOT written — the lane is not enacted: %s)", why, firstLine(err.Error()))
	}
	queue := "approval-needed"
	if f.pr.Draft {
		queue = "authorization-needed"
	}
	l.wrote = true
	fail := func(err error, what string) error {
		l.log("autolane:eject", kit.ResultUnverifiable, why)
		return kit.Unverifiable("could-not-check: "+what, err)
	}
	if _, err := l.forge.ApplyLabels(l.repo, l.number, forge.LabelChange{
		Remove: []string{laneLabel}, Add: []forge.LabelSpec{{Name: queue, Color: "0e8a16"}},
	}); err != nil {
		return fail(err, "the ejection label swap on "+l.name()+" failed (the ejection is latched in the audit log regardless)")
	}
	comments, err := l.forge.ListComments(l.repo, l.number)
	if err != nil {
		return fail(err, "the PR's comments could not be read, so the one ejection comment's idempotency cannot be established (the ejection is "+
			"latched regardless)")
	}
	if !hasEjectMark(comments) {
		slices.Sort(reasons)
		body := fmt.Sprintf(ejectMarker+"\n**Auto-approve lane: ejected.** This PR left the auto-approve lane for the human merge queue at `%s`, on: %s.\n\n"+
			"An ejection is one-way: nothing re-admits this PR to the lane. It merges only by a human act.", f.head, strings.Join(reasons, ", "))
		if _, err := l.forge.PostCommentTyped(l.repo, l.number, forge.TargetChange, body); err != nil {
			return fail(err, "the ejection comment could not be posted (the ejection is latched regardless)")
		}
	}
	l.log("autolane:eject", kit.ResultOK, why)
	return kit.Refused("eject: " + why + " — the PR left the lane for the human queue (" + queue + ")")
}

func hasEjectMark(comments []forge.Comment) bool {
	reviewer := strings.TrimSpace(appLogin("reviewer"))
	return reviewer != "" && slices.ContainsFunc(comments, func(c forge.Comment) bool {
		return strings.Contains(c.Body, ejectMarker) && strings.EqualFold(strings.TrimSpace(c.Author.Login), reviewer)
	})
}

// ejected reports an earlier ejection, recorded here or marked on the pull request.
func (l *lane) ejected(f *facts) (bool, error) {
	const condition = "prior-ejection"
	entries, err := kit.LoadEntries()
	if err != nil {
		return false, unknown(condition, err, "the audit log could not be read")
	}
	if hasEjectMark(f.comments) || slices.ContainsFunc(entries, func(e kit.Entry) bool {
		return e.By(tool) && e.Verb == "autolane:eject" && strings.EqualFold(e.Repo, l.slug) && e.PR != nil && *e.PR == l.number
	}) {
		return true, nil
	}
	if f.commentsErr != nil {
		return false, unknown(condition, f.commentsErr, "the PR's comments could not be read, so the forge-side ejection marker cannot be checked")
	}
	return false, nil
}

func (l *lane) checkApproved(f *facts) error {
	const condition = "reviewer-approved"
	if f.reviewsErr != nil {
		return unknown(condition, f.reviewsErr, "the reviews could not be read")
	}
	var last *forge.Review
	for i, r := range f.reviews {
		state := strings.ToUpper(strings.TrimSpace(r.State))
		if strings.EqualFold(r.Author.Login, appLogin("reviewer")) && !forge.SecurityPassed(r.Body) && !forge.SecurityFailed(r.Body) &&
			slices.Contains([]string{"APPROVED", "CHANGES_REQUESTED", "DISMISSED"}, state) {
			last = &f.reviews[i]
		}
	}
	if last == nil {
		return refused(condition, "the reviewer App has posted no correctness verdict")
	}
	if !strings.EqualFold(last.State, "APPROVED") {
		return refused(condition, "the reviewer App's latest verdict is %s", last.State)
	}
	if strings.TrimSpace(last.CommitID) != f.head {
		return refused(condition, "the reviewer App's APPROVED is at %s, not the current head %s: a later commit landed after it",
			short(last.CommitID), short(f.head))
	}
	at, err := l.headTime(f.head)
	if err != nil {
		return unknown(condition, err, "the reviewer App's APPROVED is reported at head %s, but the head commit's committer date could not be read (%v) — "+
			"whether it was submitted AFTER the head commit existed cannot be established, and a forge can re-anchor an older review onto a newer "+
			"head (#3093)", short(f.head), err)
	}
	if change.Predates(*last, at) {
		return refused(condition, "the reviewer App's APPROVED reported at head %s was submitted %s, BEFORE the head commit's committer date %s: the "+
			"forge re-anchored it from an older head and it verifies nothing at this one (#3093)", short(f.head), last.SubmittedAt, stamp(at))
	}
	l.ok(condition, ": the reviewer App APPROVED at %s", short(f.head))
	return nil
}

func (l *lane) headTime(head string) (at time.Time, err error) {
	c, err := l.forge.GetCommit(l.repo, head)
	if err != nil {
		return at, err
	}
	if c == nil {
		return at, errors.New("the forge returned no commit")
	}
	if at = change.CommitTime(c.CommittedDate); at.IsZero() {
		err = fmt.Errorf("the head commit reports no readable committer date (%q)", c.CommittedDate)
	}
	return at, err
}

func (l *lane) checkGreen(f *facts) error {
	const condition = "checks-green"
	checks, err := l.forge.ChecksAtHead(l.repo, f.head)
	if err != nil {
		return unknown(condition, err, "the checks at %s could not be read", short(f.head))
	}
	switch colour, detail := judgeChecks(checks); colour {
	case change.CheckRed:
		return refused(condition, "%s", detail)
	case change.CheckPending:
		return unknown(condition, nil, "%s", detail)
	}
	required, err := l.forge.RequiredStatusChecks(l.repo, f.base)
	if err != nil {
		return unknown(condition, err, "the required-check set on %q could not be read", f.base)
	}
	var have, missing []string
	for _, r := range checks.CheckRuns {
		have = append(have, r.Name)
	}
	for _, s := range checks.Statuses {
		have = append(have, s.Context)
	}
	for _, r := range required {
		if name := strings.TrimSpace(r); name != "" && !hasLabel(have, name) {
			missing = append(missing, r)
		}
	}
	if missing != nil {
		return unknown(condition, nil, "required check(s) never reported at this head: %s", strings.Join(missing, ", "))
	}
	suites, err := l.forge.CheckSuitesAtHead(l.repo, f.head)
	if err != nil {
		return unknown(condition, err, "the check suites at %s could not be read", short(f.head))
	}
	if suites == nil || suites.TotalCount > len(suites.Suites) {
		return unknown(condition, nil, "the check suites at %s were not read in full", short(f.head))
	}
	if held := change.PendingSuites(suites.Suites); held != nil {
		return unknown(condition, nil, "check suite(s) at this head have not concluded: %s", strings.Join(held, "; "))
	}
	l.ok(condition, "")
	return nil
}

func (l *lane) checkMergeable(f *facts) error {
	switch strings.ToUpper(strings.TrimSpace(f.pr.Mergeable)) {
	case "MERGEABLE":
		l.ok("mergeable", "")
		return nil
	case "CONFLICTING":
		return refused("mergeable", "PR #%d is CONFLICTING", l.number)
	}
	return unknown("mergeable", nil, "the forge reports mergeable=%q", f.pr.Mergeable)
}

// checkArmed refuses while a stop flag, the kill signal or the daily cap holds the lane.
func (l *lane) checkArmed() error {
	const condition = "lane-armed"
	if err := kit.Guard(); err != nil {
		return err
	}
	line, armed := killSignal(l.fpyFile, l.floor)
	fmt.Println(line)
	if !armed {
		return refused(condition, "%s", line)
	}
	entries, err := kit.LoadEntries()
	if err != nil {
		return unknown(condition, err, "the audit log could not be read, so the daily cap cannot be counted")
	}
	n := mergesToday(entries, l.slug)
	fmt.Printf("daily-cap: %d/%d lane merge(s) today for %s\n", n, l.dailyCap, l.slug)
	if n >= l.dailyCap {
		return refused("daily-cap", "%d of %d lane merges already made today for %s", n, l.dailyCap, l.slug)
	}
	l.ok(condition, "")
	return nil
}

func (l *lane) log(verb, result, detail string) {
	e := kit.Entry{Tool: tool, Verb: verb, Repo: l.slug, Result: result, Detail: firstLine(detail), Title: l.name()}
	if l.number > 0 {
		e.PR = &l.number
	}
	if l.head != "" {
		e.HeadSHA = &l.head
	}
	if err := kit.Log(e); err != nil {
		fmt.Fprintf(os.Stderr, "%s: WARNING: could not write audit line: %v\n", tool, err)
	}
}

func (l *lane) audit(err error) {
	verb := "autolane:unknown"
	if slices.Contains([]string{"check", "recompute", "merge"}, l.verb) {
		verb = "autolane:" + l.verb
	}
	switch {
	case err == nil && l.dry:
		l.log(verb, kit.ResultDryRun, "dry-run: every condition held")
	case err == nil:
		l.log(verb, kit.ResultOK, "ok")
	case kit.ExitCodeOf(err) == kit.ExitRefused:
		l.log(verb, kit.ResultRefused, err.Error())
	case l.wrote:
		l.log(verb, kit.ResultUnverifiable, err.Error())
	default:
		l.log(verb, kit.ResultUnwritten, err.Error())
	}
}
