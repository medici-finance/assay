package change

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A dispatcher records which model and tier it launched a worker with in an issue of its own before the work starts.
// The worker's pull request names that record in a line of its description.
const (
	WorkerRecordTitle = "[worker-attestation] "
	WorkerRecordLine  = "Worker-Attestation:"
	workerRecordIntro = "Dispatcher-owned pre-work attestation for a worker run. This record contains NO work result and is not a stamp on any change.\n\n"
)

// WorkerRun is the record's content; its fields are the record's JSON, in order.
type WorkerRun struct {
	Version            int
	Run, Repo, Item    string
	Kit                string
	Branch, Base       string
	Brief, BriefSHA256 string
	SourceIssue        int
	SourceIssueSHA256  string
	Model, Tier        string
}

var (
	runDigest  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	baseCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	recordLine = regexp.MustCompile(`^Worker-Attestation:\s+([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)#([1-9][0-9]*)\s+run=([0-9a-f]{64})\s*$`)
)

func (r WorkerRun) check() error {
	hasBrief := r.Brief != "" && runDigest.MatchString(r.BriefSHA256)
	hasIssue := r.SourceIssue > 0 && runDigest.MatchString(r.SourceIssueSHA256)
	labels, _ := Authored.Labels(r.Model, r.Tier)
	stamp, state := Authored.Read(labels)
	switch {
	case r.Version != 1 || !runDigest.MatchString(r.Run) || !kit.ValidRepoSlug(r.Repo) || strings.TrimSpace(r.Item) == "" ||
		strings.TrimSpace(r.Branch) == "" || r.Branch == "HEAD" || !baseCommit.MatchString(r.Base):
		return kit.Refused("invalid worker attestation binding")
	case r.Kit != "worker" && r.Kit != "worker-objective":
		return kit.Refused("worker attestation binds only a worker kit")
	case hasBrief == hasIssue || (r.Brief == "") != (r.BriefSHA256 == "") || (r.SourceIssue == 0) != (r.SourceIssueSHA256 == ""):
		return kit.Refused("worker attestation binds exactly one source: a brief or an issue")
	case filepath.IsAbs(r.Brief) || strings.HasPrefix(r.Brief, "../") || strings.Contains(r.Brief, `\`):
		return kit.Refused("worker attestation brief must be repository-relative")
	case state != Stamped || stamp != Stamp{r.Model, r.Tier}:
		return kit.Refused("worker attestation model/tier is not a normalised authoring selection")
	}
	return nil
}

// isWorkerDispatcher accepts the desk's App, as long as it is not the worker's too.
func isWorkerDispatcher(login string) bool {
	desk, ok := kit.RoleAppLogin("desk")
	worker, bound := kit.RoleAppLogin("worker")
	return ok && bound && !forge.SameActor(desk, worker) && forge.SameActor(login, desk)
}

// WorkerDispatchReady refuses a roster on which the desk and the worker are not two distinct Apps.
func WorkerDispatchReady() error {
	if desk, ok := kit.RoleAppLogin("desk"); !ok || !isWorkerDispatcher(desk) {
		return kit.Refused("worker pre-work attestation requires distinct configured desk and worker actors")
	}
	return nil
}

const noRecord = "cannot read worker attestation target"

// readRecord reads the record again, and refuses one that was ever edited.
func readRecord(f forge.Forge, repo forge.Repo, number int, r WorkerRun) (*forge.Issue, error) {
	issue, err := f.GetIssueTyped(repo, number, kit.TargetIssue)
	if err != nil {
		return nil, kit.Unverifiable(noRecord, err)
	}
	if err := checkRecord(issue, r); err != nil {
		return nil, err
	}
	trust, err := f.IssueTrustEvents(repo, number)
	if err != nil {
		return nil, kit.Unverifiable("cannot establish immutable worker record", err)
	}
	if trust == nil || !trust.BodyHistoryKnown || !trust.Complete || !trust.BodyEdited.IsZero() {
		return nil, kit.Refused("worker record edited or its history is incomplete")
	}
	return issue, nil
}

// File writes the record of a run that is about to start: an issue, stamped with the model and tier, and closed. It
// gives the issue's number and address.
func (r WorkerRun) File(f forge.Forge) (issue int, url string, err error) {
	if err := r.check(); err != nil {
		return 0, "", err
	}
	if err := WorkerDispatchReady(); err != nil {
		return 0, "", err
	}
	repo := forge.RepoOf(r.Repo)
	ref, err := f.FileIssue(repo, forge.IssueInput{Title: WorkerRecordTitle + r.Run, Body: r.body()})
	if err != nil {
		return 0, "", kit.Unverifiable("worker attestation create failed or its outcome is unknown; this run is abandoned, dispatch a new run", err)
	}
	if ref == nil || ref.Number <= 0 {
		return 0, "", kit.Unverifiable("worker attestation create returned no target", nil)
	}
	if _, err := readRecord(f, repo, ref.Number, r); err != nil {
		return 0, "", err
	}
	labels, _ := Authored.Labels(r.Model, r.Tier)
	if err := Authored.Apply(f, repo, ref.Number, kit.TargetIssue, labels, isWorkerDispatcher); err != nil {
		return 0, "", err
	}
	if err := f.CloseIssueTyped(repo, ref.Number, kit.TargetIssue, "completed"); err != nil {
		return 0, "", kit.Unverifiable("cannot close worker attestation record", err)
	}
	got, err := ReadWorkerRun(f, repo, ref.Number)
	if err != nil {
		return 0, "", err
	}
	if got != r {
		return 0, "", kit.Refused("worker attestation readback binds a different run")
	}
	return ref.Number, ref.URL, nil
}

// Line is how a change names this record.
func (r WorkerRun) Line(issue int) string {
	return fmt.Sprintf("%s %s#%d run=%s", WorkerRecordLine, r.Repo, issue, r.Run)
}

// Check refuses a finished set of fields that no worker run can have.
func (r WorkerRun) Check() error { return r.check() }

// ReadWorkerRun reads a record, and refuses one that is not exactly as its dispatcher wrote, stamped and closed it.
func ReadWorkerRun(f forge.Forge, repo forge.Repo, number int) (r WorkerRun, err error) {
	if number <= 0 {
		return r, kit.Refused("worker attestation number must be positive")
	}
	issue, err := f.GetIssueTyped(repo, number, kit.TargetIssue)
	if err != nil {
		return r, kit.Unverifiable(noRecord, err)
	}
	if issue == nil || !strings.HasPrefix(issue.Title, WorkerRecordTitle) {
		return r, kit.Refused("target is not a worker attestation record")
	}
	_, raw, _ := strings.Cut(issue.Body, "\n\n")
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, kit.Refused("worker attestation body is not a binding")
	}
	if err := r.check(); err != nil {
		return r, err
	}
	if r.Repo != repo.Slug() {
		return r, kit.Refused("worker attestation belongs to a different repository")
	}
	if issue, err = readRecord(f, repo, number, r); err != nil {
		return r, err
	}
	if issue.State != "closed" {
		return r, kit.Refused("worker pre-work attestation has not completed (record still open)")
	}
	const provenance = "cannot read model stamp provenance"
	if issue, err = f.GetIssueTyped(repo, number, kit.TargetIssue); err != nil {
		return r, kit.Unverifiable(provenance, err)
	}
	if issue == nil {
		return r, kit.Unverifiable(provenance, fmt.Errorf("missing issue"))
	}
	events, err := f.ListIssueLabelEvents(repo, number)
	if err != nil {
		return r, kit.Unverifiable(provenance, err)
	}
	stamp, state := Authored.Attested(Timeline{issue.Labels, events}, isWorkerDispatcher)
	if state != Stamped || stamp != (Stamp{r.Model, r.Tier}) {
		return r, kit.Refused("missing or mismatched dispatcher authoring stamp on the worker attestation")
	}
	return r, nil
}

func (r WorkerRun) body() string {
	text, _ := json.MarshalIndent(r, "", "  ")
	return workerRecordIntro + string(text) + "\n"
}

func checkRecord(issue *forge.Issue, r WorkerRun) error {
	title, body, why := WorkerRecordTitle+r.Run, r.body(), ""
	switch {
	case issue == nil:
		why = "missing run record"
	case issue.IsPullRequest:
		why = "run record is a pull request"
	case !isWorkerDispatcher(issue.Author.Login):
		why = "run record author is not the dispatcher"
	case issue.Title != title:
		why = fmt.Sprintf("has title %q, not %q", issue.Title, title)
	case issue.Body != body && issue.Body+"\n" != body:
		why = "has a body that is not the exact rendering of its binding"
	default:
		return nil
	}
	return kit.Refused("worker target is not the exact dispatcher-authored run record: " + why)
}

// FindRecordLine reads the line by which a description names its record; without one, issue is 0.
func FindRecordLine(body string) (repo string, issue int, run string, err error) {
	for line := range strings.SplitSeq(body, "\n") {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, WorkerRecordLine) {
			continue
		}
		m := recordLine.FindStringSubmatch(line)
		if m == nil {
			return "", 0, "", kit.Refused("malformed " + WorkerRecordLine + " line in the change description")
		}
		if run != "" {
			return "", 0, "", kit.Refused("more than one " + WorkerRecordLine + " line in the change description")
		}
		issue, _ = strconv.Atoi(m[2])
		repo, run = m[1], m[3]
	}
	return repo, issue, run, nil
}

const authoringStamp = "condition authoring-stamp: "

// CheckAuthored refuses a worker's pull request unless it carries the stamp that its record selected. pr needs its
// number, head branch and description.
func CheckAuthored(repo forge.Repo, pr *forge.PullRequest, tl Timeline, read func(int) (WorkerRun, error)) (string, error) {
	slug := repo.Slug()
	refuse := func(format string, args ...any) (string, error) {
		return "", kit.Refused(authoringStamp + fmt.Sprintf("PR #%d", pr.Number) + fmt.Sprintf(format, args...))
	}
	at, issue, run, err := FindRecordLine(pr.Body)
	if err != nil {
		return refuse(": %s; the attestation binding cannot be established", err)
	}
	if run == "" {
		return "no " + WorkerRecordLine + " line in the change description: not an attested worker change", nil
	}
	if at != slug {
		return refuse(" names a worker attestation in %s, not %s; "+
			"its authoring stamp cannot be landed or checked from this repository", at, slug)
	}
	record := fmt.Sprintf("%s#%d", at, issue)
	r, err := read(issue)
	if err != nil {
		text := fmt.Sprintf("'s worker attestation %s did not validate: %s", record, err)
		if kit.IsRefused(err) {
			return refuse("%s", text)
		}
		return "", kit.Unverifiable(authoringStamp+fmt.Sprintf("PR #%d", pr.Number)+text+" (could-not-check is never a standing stamp)", err)
	}
	if r.Run != run {
		return refuse("'s line names run %s, but attestation %s is run %s", run, record, r.Run)
	}
	land, again := "Land it before the flip: ", "Re-stamp: "
	fix := fmt.Sprintf("deskdispatch --stamp-only --repo %s --pr %d --attestation %d --model %s --tier %s --kit %s",
		r.Repo, pr.Number, issue, r.Model, r.Tier, r.Kit)
	if pr.HeadRef != r.Branch {
		land, again = "No --stamp-only line can land it: ", "No --stamp-only line can re-stamp it: "
		fix = fmt.Sprintf("stamp-only: the change disagrees with its worker attestation %s: change branch %q != attested %q; nothing written",
			record, pr.HeadRef, r.Branch)
	}
	if pr.HeadRef == "" {
		fix = fmt.Sprintf("the source branch of PR #%d was not read, so whether it is attestation "+
			"%s's branch is unknown; no --stamp-only line is offered", pr.Number, record)
	}
	want := fmt.Sprintf("model %s, tier %s", r.Model, r.Tier)
	stamp, state := Authored.Attested(tl, IsStampAuthority)
	switch {
	case state == StampUnknown:
		return refuse(" is UNSTAMPED: it names worker attestation %s (%s) but carries no %s / %s pair. %s%s",
			record, want, Authored.ModelPrefix, Authored.TierPrefix, land, fix)
	case state != Stamped:
		return refuse("'s authoring stamp is %s (incomplete, conflicting, or "+
			"applied by an identity that is not a stamp authority); attestation %s selected %s. %s%s", state, record, want, again, fix)
	case stamp != Stamp{r.Model, r.Tier}:
		return refuse("'s authoring stamp is MISMATCHED: it carries model %s, tier %s, but attestation %s selected %s. %s%s",
			stamp.Model, stamp.Tier, record, want, again, fix)
	}
	return fmt.Sprintf("authoring stamp %s/%s matches worker attestation %s", stamp.Model, stamp.Tier, record), nil
}
