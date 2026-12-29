package train

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/repin"
)

const (
	// Notice is the title under which a job of the train leaves a sentence for a person.
	Notice = "Release train"
	// IssueTitle names the one issue that says what the train needs a person for.
	IssueTitle = "The release train needs you"

	trainWorkflow = "release-train.yml"
	smokeWorkflow = "assay-release-smoke.yml"

	// Patience is how long a pin may stay open after its release, and how old a release may be that still
	// waits for its approval, before a person is told.
	Patience = 4 * time.Hour
	// Silence is how long the train may not have run.
	Silence = 6 * time.Hour
)

// Place is a repository that follows the releases, and where a clone of it lies.
type Place struct {
	Repo deskkit.ForgeRepo
	Dir  string
}

// Access is what the train may use for one repository: a token that is good for nothing else, and
// the forge as that token sees it.
type Access struct {
	Forge deskkit.TrainForge
	Token string
}

// Follower carries a published release into every place, and says in one issue what it needs a
// person for.
type Follower struct {
	Access map[deskkit.ForgeRepo]Access
	Git    func(deskkit.ForgeRepo) string // the address that a clone is fetched from and pushed to
	Get    deskkit.Fetcher
	Root   releaseattest.Root
	Home   deskkit.ForgeRepo // publishes the releases
	House  deskkit.ForgeRepo // runs the smoke test and holds the issue
	Places []Place
	// Reviewer is the App whose two reviews take a pull request out of its draft.
	Reviewer deskkit.Account
	Tell     string // the login that the issue mentions
	Now      time.Time
	Log      func(format string, a ...any)
	Sleep    func(time.Duration) // nil: the clock's
}

// Run does one round. An error means that the round itself could not be done.
func (f *Follower) Run() error {
	all := []deskkit.ForgeRepo{f.Home, f.House}
	for _, p := range f.Places {
		all = append(all, p.Repo)
	}
	for _, r := range all {
		if f.Access[r].Token == "" {
			return fmt.Errorf("there is no token for %s", r.Slug())
		}
	}
	rel, err := repin.Latest(f.Get, f.Root)
	if err != nil {
		return err
	}
	var (
		needs  []string
		failed error
	)
	for _, p := range f.Places {
		s, err := f.pin(rel, p)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", p.Repo.Slug(), err))
		}
		if s != "" {
			needs = append(needs, s)
		}
	}
	more, err := f.runs()
	failed = errors.Join(failed, err)
	needs = append(needs, more...)
	if failed != nil {
		// What was not found out may still stand in the issue, so it isn't closed.
		if len(needs) == 0 {
			return failed
		}
		needs = append(needs, "Not everything could be looked at this time, so more may be waiting.")
	}
	return errors.Join(failed, f.tell(needs))
}

// Check proves, for the job that merges, that head is still the last commit of pull request number
// in p, and exactly what the latest release gives on main. It changes nothing on the forge. An
// error that is one of repin's says that it isn't so; any other says that it could not be found out.
func (f *Follower) Check(p Place, number int, head string) (repin.Change, error) {
	repo, err := gitcore.Open(p.Dir)
	if err != nil {
		return repin.Change{}, err
	}
	site, err := f.site(repo, p.Repo)
	if err != nil {
		return repin.Change{}, err
	}
	return site.Check(number, head)
}

func (f *Follower) site(repo *gitcore.Repo, at deskkit.ForgeRepo) (*repin.Site, error) {
	with := f.Access[at]
	main, err := with.Forge.RepoDefaultBranch(at)
	return &repin.Site{Repo: repo, Main: main, Get: f.Get, Root: f.Root,
		Fetch: func(specs ...string) error {
			return repo.Fetch(gitcore.FetchOpts{URL: f.Git(at), RefSpecs: specs, Auth: gitcore.BasicAuth(with.Token)})
		},
		Status: func(commit, context string) (string, string, error) {
			return with.Forge.CommitStatusBy(at, commit, context)
		}}, err
}

// pin makes, renews or leaves the pull request of one place. The sentence is for a person, the
// error for the log: it means that the forge did not answer.
func (f *Follower) pin(rel repin.Release, p Place) (string, error) {
	slug, with := p.Repo.Slug(), f.Access[p.Repo]
	repo, err := gitcore.Open(p.Dir)
	if err != nil {
		return "", err
	}
	site, err := f.site(repo, p.Repo)
	if err != nil {
		return "", err
	}
	open, err := with.Forge.OpenChangeForBranch(p.Repo, repin.Branch)
	if err != nil {
		return "", err
	}
	head := ""
	if open != nil {
		head = open.HeadSHA
	}
	late := f.Now.Sub(rel.Time) >= Patience
	c, err := site.Make(rel, head)
	if open != nil && (err == nil || errors.Is(err, repin.ErrDone)) {
		if s, err := others(repo, open, c.Author, site.Main); err != nil || s != "" {
			return s, err
		}
	}
	switch {
	case errors.Is(err, repin.ErrDone):
		f.Log("%s pins %s.", slug, rel.Tag)
		if open != nil {
			return "", with.Forge.CloseIssueTyped(p.Repo, open.Number, deskkit.TargetChange, "")
		}
		return "", nil
	case errors.Is(err, repin.ErrNotYet):
		f.Log("%s waits: %v", slug, err)
		if late {
			return fmt.Sprintf("%s does not get %s: %v.", slug, rel.Tag, err), nil
		}
		return "", nil
	case errors.Is(err, repin.ErrUnread):
		return "", err
	case err != nil:
		return fmt.Sprintf("The pull request for %s in %s could not be made: %v.", rel.Tag, slug, err), nil
	}
	if c.Head != head {
		const branch = ":refs/heads/" + repin.Branch
		var still []string
		if open != nil {
			still = []string{head + branch}
			// The push comes last. Until then the head is the old one, so the next round does again
			// whatever broke off here.
			if !open.Draft {
				if err := with.Forge.ConvertToDraft(open.NodeID); err != nil {
					return "", err
				}
			}
			if err := f.write(p.Repo, open, c); err != nil {
				return "", err
			}
		}
		if err := repo.Push(gitcore.PushOpts{URL: f.Git(p.Repo), RefSpecs: []string{c.Head + branch}, Auth: gitcore.BasicAuth(with.Token), Force: true, RequireRemoteRefs: still}); err != nil {
			return "", err
		}
	}
	if open == nil {
		made, err := deskkit.CreateHeldDraftChange(with.Forge, p.Repo, deskkit.DraftChangeInput{Title: c.Title, Body: c.Body, Head: repin.Branch, Base: site.Main})
		if err != nil {
			return "", err
		}
		f.Log("%s: opened %s.", slug, made.URL)
		return "", nil
	}
	if c.Head != head {
		f.Log("%s: made %s again.", slug, open.URL)
	} else if open.Draft {
		// A renewal may have broken off, and main gone back to what it was: then the text is of the other one.
		if open.Title != c.Title || !strings.Contains(plain(open.Body), plain(c.Body)) {
			if err := f.write(p.Repo, open, c); err != nil {
				return "", err
			}
		}
		if s, err := f.ready(p.Repo, open); err != nil || s != "" {
			return s, err
		}
	}
	if late {
		// The same sentence every time, because a new one sends the person a message.
		return fmt.Sprintf("%s has been out for more than %s, and its pull request in %s is still not merged: %s", rel.Tag, hours(Patience), slug, open.URL), nil
	}
	return "", nil
}

// others says when the open pull request isn't the train's own: opened by somebody else, into another
// branch, or with a commit of somebody else at its head.
func others(repo *gitcore.Repo, open *deskkit.PullRequest, author, main string) (string, error) {
	if !strings.HasPrefix(author, open.Author.Login+" <") || open.BaseRef != main {
		return fmt.Sprintf("Somebody else has opened %s from the train's branch, or changed where it goes. A person has to close it.", open.URL), nil
	}
	raw, err := repo.RawCommit(open.HeadSHA)
	if err != nil {
		return "", err
	}
	if header, _, _ := strings.Cut(string(raw), "\n\n"); !strings.Contains(header, "\nauthor "+author+" ") {
		return fmt.Sprintf("Somebody else has pushed to %s. The train leaves it alone from here, so a person has to finish it.", open.URL), nil
	}
	return "", nil
}

// write gives the pull request the title and the text of c. It reads the text again right before, so
// that a hold that a person has just written isn't lost.
func (f *Follower) write(repo deskkit.ForgeRepo, pull *deskkit.PullRequest, c repin.Change) error {
	forge := f.Access[repo].Forge
	now, err := forge.GetPullRequest(repo, pull.Number)
	if err != nil {
		return err
	}
	pull.Title, pull.Body = c.Title, deskkit.KeepHoldUntil(c.Body, now.Body)
	return forge.EditChange(repo, pull.Number, deskkit.EditChangeInput{Title: pull.Title, Body: pull.Body})
}

// plain is a text without what GitHub may change in it.
func plain(text string) string { return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")) }

// ready takes the pull request out of its draft when it is approved and green at its head, under the
// rules of the desks' own flip. The job that merges looks at the reviews itself. All commits of the train
// for one release carry the release's time, so that time doesn't show whether a review is about this one or
// about an earlier one of the same release. That the content is right is shown by making it again.
func (f *Follower) ready(repo deskkit.ForgeRepo, pull *deskkit.PullRequest) (string, error) {
	forge := f.Access[repo].Forge
	checks, err := forge.ChecksAtHead(repo, pull.HeadSHA)
	if err != nil {
		return "", err
	}
	if is, why := deskkit.EvalChecksAtHead(checks); is != deskkit.ChecksGreen {
		f.Log("%s waits for its checks: %s.", pull.URL, why)
		return "", nil
	}
	made := sync.OnceValues(func() (time.Time, error) { // the last look at the reviews needs no read after it
		c, err := forge.GetCommit(repo, pull.HeadSHA)
		if err != nil {
			return time.Time{}, err
		}
		return time.Parse(time.RFC3339, c.CommittedDate)
	})
	if ok, err := f.granted(repo, pull, made); !ok {
		return "", err
	}
	said, err := forge.ListCommentsTyped(repo, pull.Number, deskkit.TargetChange)
	if err != nil {
		return "", err
	}
	own := func(login string) bool { return login == pull.Author.Login }
	reread := func() (*deskkit.MergeRequirements, error) { return forge.MergeRequirements(repo, pull.Number) }
	why, held := deskkit.NotRevertedHoldFrom(own, said, pull.Number, pull.HeadSHA, pull.HeadSHA, reread)
	if why != "" {
		f.Log("%s", why)
	}
	if held {
		return fmt.Sprintf("GitHub does not let %s merge, though it is approved and green. Its last comment says why.", pull.URL), nil
	}
	now, err := forge.GetPullRequest(repo, pull.Number)
	if err != nil {
		return "", err
	}
	if now.HeadSHA != pull.HeadSHA {
		f.Log("%s stays a draft: somebody has pushed to it meanwhile.", pull.URL)
		return "", nil
	}
	if err := deskkit.HoldUntilGate(now.Body, repo, forge); err != nil {
		f.Log("%s stays a draft: %v", pull.URL, err)
		return "", nil
	}
	// The reviews once more, as the last read: one may have come or gone since.
	if ok, err := f.granted(repo, pull, made); !ok {
		return "", err
	}
	if err := forge.MarkReadyForReview(pull.NodeID); err != nil {
		return "", err
	}
	f.Log("%s is approved and green, and no draft any more.", pull.URL)
	return f.readyBackstop(repo, pull), nil
}

// granted reads the reviews and says whether they let the pull request leave its draft at its head, which
// was made at the time made.
func (f *Follower) granted(repo deskkit.ForgeRepo, pull *deskkit.PullRequest, made func() (time.Time, error)) (bool, error) {
	reviews, err := f.Access[repo].Forge.ReviewsAtHead(repo, pull.Number)
	if err != nil {
		return false, err
	}
	missing, err := deskkit.ReviewerGrants(reviews, f.Reviewer, pull.HeadSHA, made)
	if err != nil {
		return false, err
	}
	if missing != "" {
		f.Log("%s waits for %s.", pull.URL, missing)
	}
	return missing == "", nil
}

// readyBackstop makes it a draft again when GitHub says that it cannot be merged.
func (f *Follower) readyBackstop(repo deskkit.ForgeRepo, pull *deskkit.PullRequest) string {
	forge := f.Access[repo].Forge
	out := deskkit.ReadyBackstop{
		Repo: repo.Slug(), Number: pull.Number, HeadSHA: pull.HeadSHA,
		ReadState: func() (string, bool, error) {
			p, err := forge.GetPullRequest(repo, pull.Number)
			if err != nil {
				return "", false, err
			}
			return p.MergeStateStatus, p.Draft, nil
		},
		ConvertToDraft: func() error { return forge.ConvertToDraft(pull.NodeID) },
		Comment: func(body string) error {
			_, err := forge.PostCommentTyped(repo, pull.Number, deskkit.TargetChange, body)
			return err
		},
		Requirements: func() (*deskkit.MergeRequirements, error) { return forge.MergeRequirements(repo, pull.Number) },
		Deadline:     deskkit.ReadyBackstopDeadline, Interval: deskkit.ReadyBackstopInterval, Sleep: f.Sleep,
	}.Run()
	if out.Notice != "" {
		f.Log("%s", out.Notice)
	}
	if out.Err != nil {
		return fmt.Sprintf("GitHub does not let %s merge, though it is approved and green: %v.", pull.URL, out.Err)
	}
	return ""
}

// runs says what stopped in the workflows before the pull requests.
func (f *Follower) runs() ([]string, error) {
	var needs []string
	other := func(r deskkit.WorkflowRun) bool { return !r.Main }
	starts, err := f.Access[f.Home].Forge.WorkflowRuns(f.Home, trainWorkflow)
	if err != nil {
		return nil, err
	}
	starts = slices.DeleteFunc(starts, other)
	switch i := slices.IndexFunc(starts, func(r deskkit.WorkflowRun) bool { return r.Status == "completed" }); {
	case len(starts) == 0 || f.Now.Sub(starts[0].Created) > Silence:
		needs = append(needs, fmt.Sprintf("The release train in %s has not looked for new changes for %s.", f.Home.Slug(), hours(Silence)))
	case i >= 0:
		s, err := f.stopped(f.Home, starts[i], "The look for changes that are ready for a release")
		if err != nil {
			return nil, err
		}
		needs = append(needs, s...)
	}
	releases, err := f.Access[f.Home].Forge.WorkflowRuns(f.Home, ReleaseWorkflow)
	if err != nil || len(releases) == 0 {
		return needs, err
	}
	// No other release starts before it, from whatever branch it is.
	for _, r := range releases {
		if r.Status == "waiting" && f.Now.Sub(r.Created) >= Patience {
			needs = append(needs, "A release waits for its approval, and no other starts before it is approved or refused: "+r.URL)
		}
	}
	last := releases[0]
	if last.Status == "completed" {
		s, err := f.stopped(f.Home, last, "The release")
		if err != nil {
			return nil, err
		}
		needs = append(needs, s...)
	}
	if last.Status == "completed" && last.Conclusion == "success" {
		return needs, nil
	}
	smokes, err := f.Access[f.House].Forge.WorkflowRuns(f.House, smokeWorkflow)
	if err != nil {
		return nil, err
	}
	for _, r := range slices.DeleteFunc(smokes, other) {
		if r.Status == "completed" && r.Created.After(last.Created) && !fine(r) {
			s, err := f.stopped(f.House, r, "The smoke test")
			if err != nil {
				return nil, err
			}
			needs = append(needs, s...)
			break
		}
	}
	return needs, nil
}

func fine(r deskkit.WorkflowRun) bool {
	return slices.Contains([]string{"success", "skipped", "neutral"}, r.Conclusion)
}

// stopped returns the sentences that a run left for a person, or one of its own when it failed
// without any.
func (f *Follower) stopped(repo deskkit.ForgeRepo, r deskkit.WorkflowRun, what string) ([]string, error) {
	var said []string
	if r.Main { // the text of another branch's workflow is not the train's
		var err error
		if said, err = f.Access[repo].Forge.RunNotices(repo, r.ID, Notice); err != nil {
			return nil, err
		}
	}
	for i := range said {
		said[i] += " " + r.URL
	}
	if len(said) == 0 && !fine(r) {
		return []string{fmt.Sprintf("%s ended with %q: %s", what, r.Conclusion, r.URL)}, nil
	}
	return said, nil
}

// tell keeps the one issue: open with every sentence while there is one, closed when not.
func (f *Follower) tell(needs []string) error {
	for _, n := range needs {
		f.Log("needs a person: %s", n)
	}
	house := f.Access[f.House].Forge
	all, err := house.ListOpenIssues(f.House)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(s deskkit.IssueSummary) bool { return s.Title == IssueTitle })
	if len(needs) == 0 {
		if i < 0 {
			return nil
		}
		return house.CloseIssue(f.House, all[i].Number, "completed")
	}
	body := "- " + strings.Join(needs, "\n- ") + "\n\nThis issue closes by itself when nothing of it is left."
	if f.Tell != "" {
		body += " @" + f.Tell
	}
	if i < 0 {
		_, err := house.FileIssue(f.House, deskkit.IssueInput{Title: IssueTitle, Body: body})
		return err
	}
	was, err := house.GetIssueTyped(f.House, all[i].Number, deskkit.TargetIssue)
	if err != nil || was.Body == body {
		return err
	}
	if err := house.SetIssueBody(f.House, was.Number, body); err != nil {
		return err
	}
	// A comment sends a message, a changed text doesn't.
	var fresh []string
	for _, n := range needs {
		if !strings.Contains(was.Body, "- "+n+"\n") {
			fresh = append(fresh, n)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	_, err = house.PostCommentTyped(f.House, was.Number, deskkit.TargetIssue, "New: "+strings.Join(fresh, "\n"))
	return err
}
