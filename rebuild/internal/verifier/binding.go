package verifier

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
	"github.com/medici-finance/assay/rebuild/internal/strict"
)

const (
	recordTitle = "[verification-attestation] "
	recordIntro = "Dispatcher-owned pre-work attestation. This record contains NO verification result.\n\n"
	evidenceKey = "Verification-Attestation: "
)

// Binding is what a run was dispatched with. Its fields are the record's JSON, in order.
type Binding struct {
	Version                                                                              int
	SourceRepo, TrackingSource, TrackingHomeSHA256, TrackingCheckout                     string `json:",omitempty"`
	Run, Repo, Source, Brief, BriefSHA256, PlanSHA256, HomeSHA256, Model, Tier, Checkout string
	SiblingSources                                                                       string `json:",omitempty"` // owner/name@commit, sorted
	TargetChange                                                                         int    `json:",omitempty"` // set only for a run before the merge
	TargetHead                                                                           string `json:",omitempty"`
}

// Receipt is a binding together with the forge record that attests it.
type Receipt struct {
	Binding    Binding
	Issue      int
	URL        string
	BriefRoot  string           `json:",omitempty"`
	SourceHome string           `json:",omitempty"`
	World      *preflight.World `json:",omitempty"`
	NpmStaging *NpmStaging      `json:",omitempty"`
}

var (
	digest64    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	commit40    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	siblingRepo = regexp.MustCompile(`^[A-Za-z0-9._-]*[A-Za-z0-9_-][A-Za-z0-9._-]*/[A-Za-z0-9._-]*[A-Za-z0-9_-][A-Za-z0-9._-]*$`)
)

func nameOf(repo string) string { _, name, _ := strings.Cut(repo, "/"); return name }

func (b Binding) targeted() bool { return b.TargetChange != 0 || b.TargetHead != "" }

func parseSiblings(s string) (map[string]string, error) {
	out, names := map[string]string{}, map[string]bool{}
	if s == "" {
		return out, nil
	}
	for entry := range strings.SplitSeq(s, ",") {
		repo, commit, ok := strings.Cut(entry, "@")
		if !ok || !siblingRepo.MatchString(repo) || !commit40.MatchString(commit) {
			return nil, fmt.Errorf("sibling source %q is not owner/repo@<40-hex commit>", entry)
		}
		name := strings.ToLower(nameOf(repo))
		if names[name] {
			return nil, fmt.Errorf("sibling repository name %q is bound twice", nameOf(repo))
		}
		names[name], out[repo] = true, commit
	}
	if formatSiblings(out) != s {
		return nil, fmt.Errorf("sibling sources are not in canonical order")
	}
	return out, nil
}

func formatSiblings(m map[string]string) string {
	repos := kit.SortedKeys(m)
	for i, repo := range repos {
		repos[i] = repo + "@" + m[repo]
	}
	return strings.Join(repos, ",")
}

// Siblings gives the commit bound for each further repository.
func (b Binding) Siblings() (map[string]string, error) {
	siblings, err := parseSiblings(b.SiblingSources)
	if err != nil {
		return nil, kit.Refused("invalid verifier attestation binding: " + err.Error())
	}
	for _, repo := range kit.SortedKeys(siblings) {
		if !kit.IsAllowedRepo(repo) {
			return nil, kit.Refused("invalid verifier attestation binding: sibling source " + repo + " is outside the configured repository set")
		}
	}
	return siblings, nil
}

// Problem says why the binding cannot be credited to a run of repo; allowed is whether its source repository is configured.
func (b Binding) Problem(repo string, allowed bool) string {
	switch {
	case b.targeted():
		return "a pre-merge (unmerged head) binding is never admitted for crediting, scheduling or Evidence"
	case b.Version != 1 && b.Version != 2:
		return fmt.Sprintf("binding version %d is not accepted", b.Version)
	case b.Repo != repo:
		return fmt.Sprintf("the binding's repo %s is not the repository read, %s", b.Repo, repo)
	case !commit40.MatchString(b.Source) ||
		slices.ContainsFunc([]string{b.Run, b.HomeSHA256, b.BriefSHA256, b.PlanSHA256}, func(s string) bool { return !digest64.MatchString(s) }):
		return "invalid binding (run, source or a digest is not hex)"
	case b.Version == 1 && b.SourceRepo+b.TrackingSource+b.TrackingHomeSHA256+b.TrackingCheckout+b.SiblingSources != "":
		return "a same-repository binding carries cross-repository fields"
	}
	if b.Version == 2 {
		if why := b.crossRepoProblem(allowed); why != "" {
			return why
		}
	}
	tier := strings.ToLower(strings.TrimSpace(b.Tier))
	_, modelErr := change.Dispatched.Labels(b.Model, "any")
	switch brief := cleanPath(b.Brief); {
	case brief == "" || brief == "." || outsideRepo(brief):
		return fmt.Sprintf("the binding's brief %s is not a repository path", b.Brief)
	case modelErr != nil:
		return fmt.Sprintf("the binding's model %q is not a model slug", b.Model)
	case tier != "any" && tier != "strong":
		return fmt.Sprintf("the binding's tier %q is not an exec-tier value", b.Tier)
	case !conversionText.MatchString(b.Checkout):
		return "invalid binding checkout conversion"
	}
	return ""
}

func (b Binding) crossRepoProblem(allowed bool) string {
	if !allowed || strings.EqualFold(b.SourceRepo, b.Repo) || !commit40.MatchString(b.TrackingSource) ||
		!digest64.MatchString(b.TrackingHomeSHA256) {
		return "invalid cross-repository verifier binding"
	}
	if !conversionText.MatchString(b.TrackingCheckout) {
		return "invalid tracking checkout conversion"
	}
	siblings, err := parseSiblings(b.SiblingSources)
	if err != nil {
		return "invalid sibling sources: " + err.Error()
	}
	for repo := range siblings {
		if strings.EqualFold(nameOf(repo), nameOf(b.Repo)) || strings.EqualFold(nameOf(repo), nameOf(b.SourceRepo)) {
			return "a sibling source repeats a repository the binding already names"
		}
	}
	return ""
}

func cleanPath(p string) string {
	if p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/")); p == "" {
		return ""
	}
	return path.Clean(p)
}

func outsideRepo(p string) bool {
	return p == ".." || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "../")
}

func (b Binding) body() string {
	data, _ := json.MarshalIndent(b, "", "  ")
	return recordIntro + string(data) + "\n"
}

// Record is the title and body of the issue that attests the binding.
func (b Binding) Record() (title, body string) { return recordTitle + b.Run, b.body() }

// ParseRecord reads the binding out of such a body.
func ParseRecord(body string) (b Binding, err error) {
	_, raw, ok := strings.Cut(body, "\n\n")
	if !ok {
		return b, errors.New("body is not a binding")
	}
	if err = strict.Decode([]byte(raw), &b); err != nil && strings.Contains(err.Error(), "is not a field of this object") {
		err = fmt.Errorf("unknown field: %w", err)
	}
	return b, err
}

// EvidenceLine is the line by which Evidence names the run that produced it.
func (r Receipt) EvidenceLine() string {
	b := r.Binding
	source := "source=" + b.Source
	if b.Version == 2 {
		source = fmt.Sprintf("source-repo=%s source=%s tracking-source=%s", b.SourceRepo, b.Source, b.TrackingSource)
	}
	return fmt.Sprintf("%s%s#%d run=%s %s brief=%s model=%s tier=%s", evidenceKey, b.Repo, r.Issue, b.Run, source, b.Brief, b.Model, b.Tier)
}

var fenceLine = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")

func isEvidenceTitle(line string) bool {
	return strings.TrimSpace(strings.TrimPrefix(line, "## ")) == "Evidence"
}

// EvidenceLines finds those lines in the Evidence section of a brief, outside fenced blocks.
func EvidenceLines(content []byte) (lines []string) {
	inEvidence, fence := false, ""
	for line := range strings.SplitSeq(string(content), "\n") {
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			if fence == "" {
				fence = m[1]
			} else if m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(m[2]) == "" {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inEvidence = isEvidenceTitle(line)
		}
		if line = strings.TrimRight(line, " \t\r"); inEvidence && strings.HasPrefix(line, evidenceKey) {
			lines = append(lines, line)
		}
	}
	return lines
}

func withoutEvidence(b []byte) []byte {
	var out []string
	inEvidence := false
	for line := range strings.SplitSeq(string(b), "\n") {
		if strings.HasPrefix(line, "## ") {
			inEvidence = isEvidenceTitle(line)
		}
		if !inEvidence {
			out = append(out, line)
		}
	}
	return []byte(strings.TrimSpace(strings.Join(out, "\n")))
}

// SamePlan refuses a brief whose text outside Evidence is not what the run was dispatched with.
func (b Binding) SamePlan(brief []byte) error {
	if kit.Sha256Hex(withoutEvidence(brief)) != b.PlanSHA256 {
		return kit.Refused("Evidence landing would change attested brief inputs or Verify commands")
	}
	return nil
}

// SameBrief refuses anything but the exact brief the run was dispatched with.
func (b Binding) SameBrief(brief []byte) error {
	if kit.Sha256Hex(brief) != b.BriefSHA256 || kit.Sha256Hex(withoutEvidence(brief)) != b.PlanSHA256 {
		return kit.Refused("attested source brief digest mismatch")
	}
	return nil
}

// Authority accepts the desk's App as the author of these records, as long as it is not the verifier's too.
func Authority(login string) bool {
	desk, ok := kit.RoleAppLogin("desk")
	verifier, bound := kit.RoleAppLogin("verifier")
	return ok && bound && !forge.SameActor(desk, verifier) && forge.SameActor(login, desk)
}

func checkRecord(issue *forge.Issue, b Binding) error {
	title, why := recordTitle+b.Run, ""
	switch {
	case issue == nil:
		why = "missing run record"
	case issue.IsPullRequest:
		why = "run record is a pull request"
	case !Authority(issue.Author.Login):
		why = "run record author is not the dispatcher"
	case issue.Title != title:
		why = fmt.Sprintf("has title %q, not %q", issue.Title, title)
	case issue.Body != b.body() && issue.Body+"\n" != b.body():
		why = "has a body that is not the exact rendering of its binding"
	default:
		return nil
	}
	return kit.Refused("verifier target is not the exact dispatcher-authored run record: " + why)
}

// checkHistory is checkRecord, and that the record was never edited.
func checkHistory(f forge.RecordReader, repo forge.Repo, n int, issue *forge.Issue, b Binding) error {
	if err := checkRecord(issue, b); err != nil {
		return err
	}
	trust, err := f.IssueTrustEvents(repo, n)
	if err != nil {
		return kit.Unverifiable("cannot establish immutable verifier record", err)
	}
	if trust == nil || !trust.BodyHistoryKnown || !trust.Complete || !trust.BodyEdited.IsZero() {
		return kit.Refused("verifier record edited or its history is incomplete")
	}
	return nil
}

// Read reads an attestation, and refuses one that is not exactly as its dispatcher wrote, stamped and closed it.
func Read(f forge.RecordReader, repo forge.Repo, n int) (r Receipt, err error) {
	r.Issue = n
	if n <= 0 {
		return r, kit.Refused("verifier attestation number must be positive")
	}
	issue, err := f.GetIssueTyped(repo, n, kit.TargetIssue)
	if err != nil {
		return r, kit.Unverifiable("cannot read verifier attestation", err)
	}
	if issue == nil {
		return r, kit.Refused("missing verifier attestation")
	}
	_, raw, _ := strings.Cut(issue.Body, "\n\n")
	if strict.Decode([]byte(raw), &r.Binding) != nil {
		return r, kit.Refused("verifier attestation body is not a binding")
	}
	b := r.Binding
	if why := b.Problem(repo.Slug(), kit.IsAllowedRepo(b.SourceRepo)); why != "" {
		return r, kit.Refused("invalid verifier attestation binding: " + why)
	}
	if _, err := b.Siblings(); err != nil {
		return r, err
	}
	if err := checkHistory(f, repo, n, issue, b); err != nil {
		return r, err
	}
	const open = "verifier pre-work attestation has not completed"
	if issue.State != "closed" {
		return r, kit.Refused(open)
	}
	if issue, err = f.GetIssueTyped(repo, n, kit.TargetIssue); err != nil {
		return r, kit.Unverifiable("cannot reconcile verifier attestation", err)
	}
	if err := checkRecord(issue, b); err != nil {
		return r, err
	}
	if issue.State != "closed" {
		return r, kit.Refused(open)
	}
	events, err := f.ListIssueLabelEvents(repo, n)
	if err != nil {
		return r, kit.Unverifiable("cannot read model stamp provenance", err)
	}
	if !b.stamped(issue.Labels, events) {
		return r, kit.Refused("missing or mismatched dispatcher verifier stamp")
	}
	r.URL = issue.URL
	return r, nil
}

func (b Binding) stamped(labels []string, events []forge.LabelEvent) bool {
	stamp, state := change.Dispatched.Attested(change.Timeline{Present: labels, Events: events}, Authority)
	return state == change.Stamped && stamp == change.Stamp{Model: b.Model, Tier: b.Tier}
}

// Landing is what an outcome record of this run is completed from.
func (b Binding) Landing(brief []byte, toolVersion string) (in outcome.Landing, err error) {
	in = outcome.Landing{Repo: b.Repo, BriefPath: b.Brief, Brief: brief, ToolVersion: toolVersion}
	if b.Version == 2 {
		in.SourceRepo, in.Source = b.SourceRepo, b.Source
		in.Siblings, err = b.Siblings()
	}
	return in, err
}
