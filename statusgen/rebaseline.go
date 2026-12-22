package main

// A re-baselined delivery (#8881) implements the class ruling on #7869: a
// delivered brief whose Verify table was later edited WITHOUT a version bump
// owes the editing commit's table, never the pre-edit one. The descriptor is
//
//	Verification-Table: delivery=<sha> base=<sha> original=<sha>
//	Re-Baseline: commit=<sha> approval=<url>
//
// It is admitted only with a same-repository human approval that names this
// brief, these coordinates and the class ruling, on an issue marked for the
// brief, and only while the class ruling itself still reads unedited and
// written by the same mapped human. Every other brief fails closed. No list of
// briefs is compiled in: the per-brief approval in the brief's own repository
// is the scope record.
import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
)

// rebaselineRuling is the class ruling every approval must cite.
const rebaselineRuling = "https://github.com/medici-finance/assay/issues/7869#issuecomment-7703899104"

const rebaselinePrefix = "Re-Baseline:"

type rebaselineMark struct {
	commit, approval string
}

// rebaselineLine parses the one literal Re-Baseline line of a run. present is
// false when the run carries none.
func rebaselineLine(run string) (mark rebaselineMark, present bool, why string) {
	markers := protectedMarkersNamed(normalizedProtectedEvidence(run), rebaselinePrefix)
	if len(markers) == 0 {
		return mark, false, ""
	}
	if len(markers) != 1 {
		return rebaselineMark{}, true, "re-baseline: one literal live Re-Baseline line is required"
	}
	mark, why = rebaselineParse(markers[0])
	return mark, true, why
}

// rebaselineParse validates one Re-Baseline marker.
func rebaselineParse(m protectedMarker) (rebaselineMark, string) {
	fail := func(s string) (rebaselineMark, string) { return rebaselineMark{}, "re-baseline: " + s }
	if !m.literal {
		return fail("one literal live Re-Baseline line is required")
	}
	f := strings.Fields(m.text)
	if len(f) != 3 || !strings.HasPrefix(f[1], "commit=") || !strings.HasPrefix(f[2], "approval=") {
		return fail("expected Re-Baseline: commit=<full-sha> approval=<url>")
	}
	mark := rebaselineMark{commit: strings.TrimPrefix(f[1], "commit="), approval: strings.TrimPrefix(f[2], "approval=")}
	if !isObjectID(mark.commit) {
		return fail("the re-baselining commit must be a full object id")
	}
	if link, ok := parseRulingURL(mark.approval); !ok || link.GitLab {
		return fail("a valid approval URL is required")
	}
	return mark, ""
}

// rebaselineEvidenceMark reads the Re-Baseline coordinates of a whole Evidence
// section, as the guard sees it at base. verifyrun writes the line into every
// run it records, so a brief verified more than once carries it once per run:
// repeated lines that all name the same commit and approval are one mark. Lines
// that disagree, or any malformed line, fail closed. The scan strips row
// comments first, as the planner's marker scan does.
func rebaselineEvidenceMark(evidence string) (mark rebaselineMark, present bool, why string) {
	for _, m := range protectedMarkersNamed(normalizeProtectedEvidence(evidence), rebaselinePrefix) {
		got, why := rebaselineParse(m)
		if why != "" {
			return rebaselineMark{}, true, why
		}
		if present && got != mark {
			return rebaselineMark{}, true, "re-baseline: the Evidence carries Re-Baseline lines that name different commits or approvals"
		}
		mark, present = got, true
	}
	return mark, present, ""
}

// rebaselineHistoryStart is the one call a Verify-edit guard makes to start
// its accepted-state walk (#8876). fps is the first-parent history oldest
// first, delivery the index of the delivering commit in it (before any
// archive-move adjustment), and brief the brief file's bytes at the guard's
// base. Without a Re-Baseline line it returns the delivery. With one, it
// returns the re-baselining commit's index, so the pre-re-baseline table is no
// longer an accepted state; the commit must sit on fps after the delivery.
// The caller starts its walk at the later of this index and any anchor it
// moved forward on its own (an archive move). A malformed line, lines that
// disagree, or a commit not found there, fail closed. The guard reads
// coordinates only: crediting the re-baseline still needs the planner's
// corroboration.
func rebaselineHistoryStart(fps []string, delivery int, brief []byte) (int, string) {
	if delivery < 0 || delivery >= len(fps) {
		return -1, "re-baseline: the delivery is not on the first-parent history"
	}
	_, evidence := briefSectionsOf(string(brief))
	mark, present, why := rebaselineEvidenceMark(evidence)
	switch {
	case why != "":
		return -1, why
	case !present:
		return delivery, ""
	}
	for i := delivery + 1; i < len(fps); i++ {
		if fps[i] == mark.commit {
			return i, ""
		}
	}
	return -1, "re-baseline: commit " + shortSHA(mark.commit) + " is not on the first-parent history after the delivery"
}

// approvalAuthority resolves the brief's repository and repository-relative
// path for an approval payload. path must be absolute.
func approvalAuthority(path string) (repo, rel, why string) {
	dir := filepath.Dir(path)
	rootRaw, e := provenanceRepoTop(dir)
	if e != nil {
		return "", "", "cannot resolve repository"
	}
	// Git returns an absolute worktree root, while callers may supply a
	// relative brief path (notably --root .). Compare physical absolute paths
	// on both sides so aliases cannot change the ruling's repository coordinate.
	root, e := filepath.EvalSymlinks(strings.TrimSpace(string(rootRaw)))
	if e != nil {
		return "", "", "cannot resolve canonical repository path"
	}
	canonicalPath, e := filepath.EvalSymlinks(path)
	if e != nil {
		return "", "", "cannot resolve canonical brief path"
	}
	rel, e = filepath.Rel(root, canonicalPath)
	if e != nil || !filepath.IsLocal(rel) {
		return "", "", "cannot resolve brief path"
	}
	rel = filepath.ToSlash(rel)
	// Command-priority config could replace even a snapshot's explicit reset.
	// It is outside the snapshot profile and cannot supply approval authority.
	if gitcore.OriginConfigInjected() {
		return "", "", "could-not-check repository authority: injected Git configuration is unsupported"
	}
	// The owner's error names a fixed unavailability class, never a URL,
	// credential or path, so it is reported verbatim.
	origin, err := gitcore.OriginAuthority(root)
	if err != nil {
		return "", "", "could-not-check repository authority: " + err.Error()
	}
	if remoteHost(origin) != "github.com" {
		return "", "", "could-not-check repository authority: approval requires a github.com origin"
	}
	repo = originOwnerRepo(strings.TrimSpace(origin))
	if repo == "" {
		return "", "", "cannot bind approval to the repository origin"
	}
	return repo, rel, ""
}

// rebaselineAdopt authenticates a re-baseline and returns the owed table (the
// table at the re-baselining commit). Git checks all run before any forge read.
func rebaselineAdopt(path, verify, full, run, delivery, base, original string, mark rebaselineMark, chained bool, audit runSelection, read func(string) (string, error)) (string, string) {
	fail := func(s string) (string, string) { return "", "re-baseline: " + s }
	if !filepath.IsAbs(path) {
		wd, e := os.Getwd()
		if e != nil {
			return fail("cannot resolve brief path")
		}
		path = wd + string(filepath.Separator) + path
	}
	dir, file := filepath.Dir(path), filepath.Base(path)
	r := mark.commit
	if r == delivery {
		return fail("the re-baselining commit must follow the delivery")
	}
	history, e := transitionFirstParents(dir, delivery)
	if e != nil {
		return fail("cannot read re-baseline ancestry")
	}
	version := func(rev string) (int, error) {
		raw, e := transitionBriefBytes(dir, file, rev)
		if e != nil {
			return 0, e
		}
		bf, ok, e := parseBriefFileBytes(path, raw)
		if e != nil || !ok {
			return 0, fmt.Errorf("unreadable brief definition")
		}
		return bf.Version, nil
	}
	want, e := version(delivery)
	if e != nil {
		return fail("cannot read the delivered version")
	}
	// The ruling's class is "edited without a version bump": every first-parent
	// revision from delivery through the re-baselining commit keeps the
	// delivered version. A bumped edit is an acceptance transition instead.
	found := false
	for _, rev := range strings.Fields(string(history)) {
		v, e := version(rev)
		if e != nil {
			return fail("cannot read the version history")
		}
		if v != want {
			return fail("the version changed between delivery and the re-baselining commit; a bumped edit needs an Acceptance-Transition")
		}
		if rev == r {
			found = true
			break
		}
	}
	if !found {
		return fail("the re-baselining commit is not after delivery on the observed first-parent chain")
	}
	pp, e := transitionParents(dir, r)
	if e != nil || (len(pp) != 1 && len(pp) != 2) {
		return fail("the re-baselining commit must have one or two parents")
	}
	before, e := read(pp[0])
	if e != nil {
		return fail("cannot read the table before the re-baselining commit")
	}
	if len(pp) == 2 {
		bases, err := flipMergeBases(dir, pp[0], pp[1])
		if err != nil || len(bases) != 1 {
			return fail("the re-baselining commit has no unique merge base")
		}
		divergence, err := read(bases[0])
		if err != nil || strings.TrimSpace(divergence) != strings.TrimSpace(before) {
			return fail("the re-baselining divergence differs from pre-merge main acceptance")
		}
	}
	owed, e := read(r)
	if e != nil {
		return fail("cannot read the re-baselined table: " + e.Error())
	}
	if strings.TrimSpace(owed) == strings.TrimSpace(before) {
		return fail("the re-baselining commit does not edit the Verify table")
	}
	if len(briefVerifyRows(owed)) == 0 {
		return fail("the re-baselined table has no acceptance rows")
	}
	// A later transition chain accounts for any edit after this commit;
	// without one the current table must be the re-baselined table.
	if !chained && strings.TrimSpace(verify) != strings.TrimSpace(owed) {
		return fail("current Verify section differs from the re-baselined delivery")
	}
	// Without a later transition, no earlier run can carry credit: every owed
	// row needs a fresh witness at or after the re-baselining commit.
	if audit != noRunAudit && !chained {
		p, e := audit.pick(full)
		if e != nil {
			return fail("a fresh completed independent run is required")
		}
		if e = flipProvenance(path, full, p.Marks, p.RunStart); e != nil {
			return fail(e.Error())
		}
		rows := parseEvidenceRows(run)
		for _, row := range briefVerifyRows(owed) {
			var latest string
			for _, er := range rows[row.ID] {
				if isWitnessRow(er.Text) {
					latest = er.Text
				}
			}
			tree := transitionWitnessTree(dir, witnessTreeOf(latest), p.SHA)
			if !isObjectID(tree) {
				return fail("fresh witnesses must name full immutable execution revisions")
			}
			mb, err := flipMergeBases(dir, r, tree)
			if err != nil || len(mb) != 1 || mb[0] != r {
				return fail("every owed row needs a fresh witness at or after the re-baselining commit")
			}
		}
	}
	if why := rebaselineCorroborate(path, delivery, base, original, mark); why != "" {
		return fail(why)
	}
	return owed, ""
}

// rebaselineCorroborate reads the per-brief approval and the class ruling.
func rebaselineCorroborate(path, delivery, base, original string, mark rebaselineMark) string {
	repo, rel, why := approvalAuthority(path)
	if why != "" {
		return why
	}
	if !transitionForge {
		return "could-not-check human authority: --acceptance-forge is required"
	}
	payload := fmt.Sprintf("Approve acceptance-rebaseline v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nrebaseline=%s\nruling=%s",
		repo, rel, delivery, base, original, mark.commit, rebaselineRuling)
	fmt.Fprintln(os.Stderr, "re-baseline: reading approval", mark.approval)
	client := transitionClient
	if client == nil {
		client = rulingForgeClient
	}
	humans := scanEffectiveConfig().HumanLogins
	rec := decisionRecordStamp{ID: "acceptance-rebaseline", Ruling: mark.approval}
	out := resolveRulingOn(client(), repo, rec, humans, rulingIssueBinding{what: "acceptance re-baseline for " + rel, rules: func(iss rulingIssue, _ rulingLink) bool {
		return strings.Contains(iss.Body, "<!-- acceptance-rebaseline: "+rel+" -->")
	}})
	if !out.Present || out.Reason != rulingOK {
		if out.Reason == rulingUnresolvable {
			return "could-not-check human authority: " + out.Detail
		}
		return "human approval could not be corroborated: " + out.Detail
	}
	if strings.TrimSpace(strings.ReplaceAll(out.Body, "\r\n", "\n")) != payload {
		return "human approval does not name this brief's exact re-baseline payload"
	}
	return rebaselineClassRuling(client(), humans, out.Name)
}

// rebaselineClassRuling re-reads the class ruling: it must still sit on its
// issue, unedited, written by a personal account that maps to the same human
// who approved this brief. A missing, edited or other-authored ruling refuses.
func rebaselineClassRuling(c *ghClient, humans map[string]string, approver string) string {
	link, ok := parseRulingURL(rebaselineRuling)
	if !ok {
		return "the class ruling link does not parse"
	}
	body, status, err := c.GetIssueComment(link.Repo, link.CommentID)
	switch {
	case err != nil:
		return fmt.Sprintf("could-not-check the class ruling: %v", err)
	case status == 404 || status == 410:
		return "the class ruling comment is deleted or never existed"
	case status != 200:
		return fmt.Sprintf("could-not-check the class ruling: HTTP %d", status)
	}
	var cm struct {
		User struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"user"`
		IssueURL  string `json:"issue_url"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	if json.Unmarshal(body, &cm) != nil || cm.User.Login == "" {
		return "could-not-check the class ruling: the payload did not parse"
	}
	im := issueAPIURLRe.FindStringSubmatch(cm.IssueURL)
	if im == nil || !strings.EqualFold(im[1]+"/"+im[2], link.Repo) || im[3] != fmt.Sprint(link.Issue) {
		return "the class ruling comment does not sit on its ruling issue"
	}
	created, cerr := time.Parse(time.RFC3339, cm.CreatedAt)
	updated, uerr := time.Parse(time.RFC3339, cm.UpdatedAt)
	if cerr != nil || uerr != nil {
		return "could-not-check the class ruling: its timestamps did not parse"
	}
	if !updated.Equal(created) {
		return "the class ruling comment was edited after it was posted"
	}
	if !strings.EqualFold(cm.User.Type, "User") || strings.HasSuffix(strings.ToLower(cm.User.Login), "[bot]") {
		return "the class ruling is not written by a personal account"
	}
	name := humanNameForLogin(humans, cm.User.Login)
	if name == "" || name != approver {
		return "the class ruling is not written by the mapped human who approved this re-baseline"
	}
	return ""
}
