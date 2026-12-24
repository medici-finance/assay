package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// signals each add one to a pull request's score, in the order they are shown.
var signals = []string{"review-rework", "ci-nonsuccess", "push-after-request", "size-large", "model-unstamped", unreadable}

const unreadable = "unreadable"

// facts is what the forge says about a pull request, with the error of each read that failed.
type facts struct {
	pr         *forge.PullRequest
	head       string
	files      []string
	filesErr   error
	reviews    []forge.Review
	reviewsErr error
	checks     *forge.ChecksAtHead
	checksErr  error
	events     []forge.LabelEvent
	eventsErr  error
	model      change.StampState

	declared    bool // the default branch has an .assay-surfaces file
	surfaces    []string
	surfacesErr error

	base        string // the default branch
	baseErr     error
	comments    []forge.Comment
	commentsErr error

	notInLane string // why, or ""
}

func appLogin(role string) string {
	login, _ := kit.RoleAppLogin(role)
	return login
}

func (l *lane) gather() (*facts, error) {
	pr, err := l.forge.GetPullRequest(l.repo, l.number)
	if err != nil {
		return nil, unknown("pr-open-ready", err, "PR #%d could not be read", l.number)
	}
	f := &facts{pr: pr, head: strings.TrimSpace(pr.HeadSHA)}
	l.head = f.head

	changed, err := l.forge.ListChangedFiles(l.repo, l.number)
	if err == nil && pr.ChangedFiles > len(changed) {
		err = fmt.Errorf("the forge asserts %d changed file(s) but served %d", pr.ChangedFiles, len(changed))
	}
	if f.filesErr = err; err == nil {
		for _, c := range changed {
			f.files = append(f.files, c.Filename)
			if c.PreviousFilename != "" && c.PreviousFilename != c.Filename {
				f.files = append(f.files, c.PreviousFilename)
			}
		}
	}
	f.reviews, f.reviewsErr = l.forge.ReviewsAtHead(l.repo, l.number)
	f.checksErr = fmt.Errorf("no head")
	if f.head != "" {
		f.checks, f.checksErr = l.forge.ChecksAtHead(l.repo, f.head)
	}
	if f.events, f.eventsErr = l.forge.ListLabelEvents(l.repo, l.number); f.eventsErr == nil {
		_, f.model = change.Dispatched.Attested(change.Timeline{Present: pr.Labels, Events: f.events}, change.IsStampAuthority)
	}
	f.comments, f.commentsErr = l.forge.ListComments(l.repo, l.number)
	if f.base, f.baseErr = l.defaultBranch(l.repo); f.baseErr != nil {
		f.surfacesErr = f.baseErr
	} else {
		var text string
		if text, f.declared, f.surfacesErr = l.readFile(l.repo, ".assay-surfaces", f.base); f.declared {
			f.surfaces = change.ParseSurfaces([]byte(text))
		}
	}

	const label = "the " + laneLabel + " label "
	who := applier(pr.Labels, f.events, laneLabel)
	switch {
	case f.eventsErr != nil:
		f.notInLane = "the label timeline could not be read, so the admission label cannot be attributed"
	case !hasLabel(pr.Labels, laneLabel):
		f.notInLane = "the PR carries no " + laneLabel + " label"
	case who == "":
		f.notInLane = label + "on the PR cannot be attributed to any applier"
	case !strings.EqualFold(who, appLogin("reviewer")):
		f.notInLane = label + "was applied by " + kit.StripControl(who) + ", not the reviewer App — a self-applied admission is no admission"
	}
	return f, nil
}

// readFile gives a file at a ref; one that is not there is not an error.
func (l *lane) readFile(repo forge.Repo, path, ref string) (text string, found bool, err error) {
	c, err := l.forge.ReadFile(repo, forge.ReadFileInput{File: path, Ref: ref})
	if err != nil && forge.NotFound(err) || err == nil && (c == nil || !c.Exists) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(c.Content), true, nil
}

func hasLabel(labels []string, want string) bool {
	return slices.ContainsFunc(labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), want) })
}

// applier is who put a label on that the pull request has now, or "".
func applier(present []string, events []forge.LabelEvent, label string) (who string) {
	if !hasLabel(present, label) {
		return ""
	}
	for _, e := range events {
		if strings.EqualFold(strings.TrimSpace(e.Name), label) {
			if who = e.AppliedBy; e.Removed {
				who = ""
			}
		}
	}
	return who
}

// tripwires lists every rule of category that the pull request breaks. One is enough to keep it out of the lane.
func (l *lane) tripwires(f *facts) (fired []string) {
	trip := func(name string, on bool) {
		if on && !slices.Contains(fired, name) {
			fired = append(fired, name)
		}
	}
	worker := appLogin("worker")
	trip(unreadable, worker == "")
	trip("author-not-worker-app", worker != "" && !strings.EqualFold(strings.TrimSpace(f.pr.Author.Login), strings.TrimSpace(worker)))
	trailers, err := workref.ParseTrailers(f.pr.Body)
	trip("no-trailer", err != nil || len(trailers) == 0)
	trip(unreadable, f.filesErr != nil || len(f.files) == 0)
	areas := l.areasIn(l.slug)
	for _, file := range f.files {
		if strings.TrimSpace(file) == "" {
			trip(unreadable, true)
			continue
		}
		trip("stream-brief-file", anyGlob(briefGlobs, file))
		trip("never-admit-path", anyGlob(neverGlobs, file))
		trip("path-outside-area", !slices.ContainsFunc(areas, func(a area) bool { return change.MatchGlob(a.glob, file) }))
	}
	trip("risk-classed", len(f.files) > 0 && change.PathRisk(l.slug, f.files) != "")
	trip(unreadable, f.surfacesErr != nil)
	trip("surface-absent", f.surfacesErr == nil && !f.declared)
	trip("surface-core", len(change.CoreSurfaces(f.surfaces, f.files)) > 0 || hasLabel(f.pr.Labels, "surface:core"))
	trip(unreadable, f.reviewsErr != nil)
	trip("security-review-fail", f.reviewsErr == nil && slices.ContainsFunc(f.reviews, func(r forge.Review) bool { return forge.SecurityFailed(r.Body) }))
	return fired
}

type score struct{ fired, unread []string }

func (f *facts) score() (s score) {
	fired := map[string]bool{}
	unread := func(what string, on bool) {
		if on {
			s.unread = append(s.unread, what)
			fired[unreadable] = true
		}
	}
	unread("reviews", f.reviewsErr != nil)
	for _, r := range f.reviews {
		if f.reviewsErr == nil && strings.EqualFold(strings.TrimSpace(r.State), "CHANGES_REQUESTED") {
			fired["review-rework"] = true
			if f.head == "" || strings.TrimSpace(r.CommitID) != f.head {
				fired["push-after-request"] = true
			}
		}
	}
	if f.checksErr != nil || f.checks == nil {
		unread("checks", true)
	} else {
		state, _ := judgeChecks(f.checks)
		fired["ci-nonsuccess"] = state == change.CheckRed
		unread("checks", state == change.CheckPending)
	}
	var sizes []string
	for _, label := range f.pr.Labels {
		if label = strings.TrimSpace(label); strings.HasPrefix(strings.ToLower(label), "size:") {
			sizes = append(sizes, label)
		}
	}
	if hasLabel(sizes, "size:L") {
		fired["size-large"] = true
	} else {
		reviewer := strings.TrimSpace(appLogin("reviewer"))
		unread("size-label", len(sizes) != 1 || f.eventsErr != nil || reviewer == "" ||
			!strings.EqualFold(strings.TrimSpace(applier(f.pr.Labels, f.events, sizes[0])), reviewer))
	}
	unread("model-stamp", f.eventsErr != nil)
	fired["model-unstamped"] = f.eventsErr == nil && f.model != change.Stamped
	unread("head", f.head == "")
	for _, name := range signals {
		if fired[name] {
			s.fired = append(s.fired, name)
		}
	}
	return s
}

// judgeChecks weighs all checks at a head. CheckPending also stands for a list that is empty or was cut short.
func judgeChecks(at *forge.ChecksAtHead) (change.CheckColour, string) {
	if at == nil {
		return change.CheckPending, "no rollup"
	}
	if at.CheckRunsTotalCount > len(at.CheckRuns) || at.StatusTotalCount > len(at.Statuses) {
		return change.CheckPending, fmt.Sprintf("the rollup advertises %d run(s)/%d status(es) but served %d/%d",
			at.CheckRunsTotalCount, at.StatusTotalCount, len(at.CheckRuns), len(at.Statuses))
	}
	var all []change.Check
	for _, r := range at.CheckRuns {
		all = append(all, change.Check{CheckRun: r})
	}
	for _, s := range at.Statuses {
		all = append(all, change.Check{CheckRun: forge.CheckRun{Name: s.Context}, State: s.State, CreatedAt: s.CreatedAt, IsStatus: true})
	}
	if all == nil {
		return change.CheckPending, "no check run or status reported at this head — nothing is positively green"
	}
	var red, pending []string
	for _, c := range change.Latest(all, func(a, b change.Check) bool { return a.IsStatus == b.IsStatus }) {
		done, green, shown := strings.EqualFold(strings.TrimSpace(c.Status), "completed"), change.GreenConclusion(c.Conclusion), c.Conclusion
		if state := strings.ToLower(strings.TrimSpace(c.State)); c.IsStatus {
			done, green, shown = state != "pending" && state != "expected", state == "success", c.State
		}
		if !done {
			pending = append(pending, c.Name)
		} else if !green {
			red = append(red, c.Name+"="+strings.ToLower(shown))
		}
	}
	switch {
	case red != nil:
		return change.CheckRed, "not green: " + strings.Join(red, ", ")
	case pending != nil:
		return change.CheckPending, "still pending: " + strings.Join(pending, ", ")
	}
	return change.CheckGreen, ""
}

// verdict is what a pull request's category and score come to.
type verdict struct {
	score
	tripped []string
	reasons []string // why it must leave the lane
}

func (l *lane) decide(f *facts) verdict {
	v := verdict{tripped: l.tripwires(f), score: f.score()}
	v.reasons = slices.Clone(v.tripped)
	if len(v.fired) > l.ejectLine {
		for _, s := range v.fired {
			if !slices.Contains(v.reasons, s) {
				v.reasons = append(v.reasons, s)
			}
		}
	}
	return v
}

func (v verdict) print(line int) {
	admit, fired := "ok", "none"
	if v.tripped != nil {
		admit = "tripped (" + strings.Join(v.tripped, ", ") + ")"
	}
	if v.fired != nil {
		fired = strings.Join(v.fired, ", ")
	}
	fmt.Printf("admit: %s\nscore: %d (line %d; fired: %s)\n", admit, len(v.fired), line, fired)
}

// onlyUnread reports a verdict that rests on nothing but failed reads. It may not eject.
func (v verdict) onlyUnread() bool { return len(v.reasons) == 1 && v.reasons[0] == unreadable }

func (v verdict) unreadCondition() string {
	if slices.Contains(v.unread, "checks") {
		return "checks"
	}
	return "score"
}

// killSignal judges the lane's harvested first-pass yield. It must be there and good enough for the lane to be armed.
func killSignal(path string, floor float64) (line string, armed bool) {
	const hold = "lane: hold (could-not-check"
	data, err := os.ReadFile(path)
	var classes map[string]json.RawMessage
	var lane struct {
		N   *int            `json:"n"`
		FPY json.RawMessage `json:"firstPassYield"`
	}
	if strings.TrimSpace(path) == "" || err != nil || json.Unmarshal(data, &classes) != nil ||
		json.Unmarshal(classes["auto-lane"], &lane) != nil || lane.N == nil || *lane.N < 0 {
		return hold + ")", false
	}
	n := *lane.N
	if n < 10 {
		return fmt.Sprintf("lane: early (n=%d < 10; fpy could-not-check — the per-PR ejector and the daily cap bound the lane)", n), true
	}
	var yield float64
	if json.Unmarshal(lane.FPY, &yield) != nil || yield < 0 || yield > 1 {
		return fmt.Sprintf(hold+", n=%d)", n), false
	}
	if yield < floor {
		return fmt.Sprintf("lane: hold (fpy %.2f < floor %.2f, n=%d)", yield, floor, n), false
	}
	return fmt.Sprintf("lane: healthy (fpy %.2f >= floor %.2f, n=%d)", yield, floor, n), true
}

// mergesToday counts the lane's merges on this UTC day, and every one whose time cannot be read.
func mergesToday(entries []kit.Entry, repo string) (n int) {
	today := time.Now().UTC().Format(time.DateOnly)
	for _, e := range entries {
		if e.By(tool) && e.Verb == "autolane:merge" && strings.EqualFold(e.Repo, repo) && e.Result == kit.ResultOK {
			at, err := time.Parse(time.RFC3339, e.TS)
			if err != nil || at.UTC().Format(time.DateOnly) == today {
				n++
			}
		}
	}
	return n
}
