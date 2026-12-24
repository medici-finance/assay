package forge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// MergeRequirements is what the base branch asks of a change, and what stands.
type MergeRequirements struct {
	HeadSHA, Mergeable, ReviewDecision string
	Required                           []RequiredContext
	Complete                           bool
	Unevaluated                        []string
}

type RequiredContext struct{ Name, State, StartedAt string }

// Unmet is one requirement that does not hold; Cause groups them.
type Unmet struct{ Cause, Line string }

const (
	CauseMergeable  = "mergeable"
	CauseReview     = "review"
	CauseChecks     = "checks"
	CauseRules      = "rules"
	CauseCoverage   = "coverage"
	CauseUnreadable = "unreadable"
)

func (m *MergeRequirements) Unmet() (out []Unmet) {
	if m == nil {
		return []Unmet{{CauseUnreadable, "the merge requirements could not be read"}}
	}
	add := func(cause, format string, args ...any) { out = append(out, Unmet{cause, fmt.Sprintf(format, args...)}) }
	switch strings.ToUpper(m.Mergeable) {
	case "MERGEABLE":
	case "CONFLICTING":
		add(CauseMergeable, "the change has a merge conflict (mergeable is CONFLICTING)")
	default:
		add(CauseMergeable, "the forge has not computed whether the change merges cleanly (mergeable is %q)", m.Mergeable)
	}
	switch d := strings.ToUpper(m.ReviewDecision); d {
	case "", "APPROVED":
	case "REVIEW_REQUIRED", "CHANGES_REQUESTED":
		add(CauseReview, "the review decision is %s", d)
	default:
		add(CauseReview, "the review decision %q is not one this check recognises", m.ReviewDecision)
	}
	for _, c := range m.Required {
		switch st := strings.ToUpper(c.State); st {
		case "SUCCESS", "NEUTRAL", "SKIPPED":
		case "ABSENT":
			add(CauseChecks, "the required check %s has not reported at the head", c.Name)
		default:
			add(CauseChecks, "the required check %s is %s", c.Name, st)
		}
	}
	for _, r := range m.Unevaluated {
		add(CauseRules, "the base branch requires %s, which this check does not evaluate", r)
	}
	if !m.Complete {
		add(CauseCoverage, "the read did not cover the whole check rollup and base-branch rules, so a required check may be missing")
	}
	return out
}

// Unsettled reports that the forge is still working out whether the change merges.
func (m *MergeRequirements) Unsettled() bool {
	return m != nil && strings.EqualFold(strings.TrimSpace(m.Mergeable), "UNKNOWN")
}

const mergeRequirementsQuery = itemHead +
	`pullRequest(number:$number){mergeable reviewDecision headRefOid ` +
	`baseRef{branchProtectionRule{requiredStatusCheckContexts requiresStatusChecks requiresStrictStatusChecks ` +
	`requiresConversationResolution requiresCommitSignatures requiresLinearHistory requiresDeployments ` +
	`requiredDeploymentEnvironments lockBranch} rules(first:100){totalCount nodes{type ` +
	`parameters{__typename ... on RequiredStatusChecksParameters{strictRequiredStatusChecksPolicy requiredStatusChecks{context}} ` +
	`... on PullRequestParameters{requiredReviewThreadResolution}}}}} ` +
	`commits(last:1){nodes{commit{oid statusCheckRollup{contexts(first:100){totalCount nodes{__typename ` +
	`... on CheckRun{name status conclusion startedAt isRequired(pullRequestNumber:$number)} ` +
	`... on StatusContext{context state createdAt isRequired(pullRequestNumber:$number)}}}}}}}}}}`

type checkName struct{ Context string }

func contexts(cs []checkName) (out []string) {
	for _, c := range cs {
		out = append(out, c.Context)
	}
	return out
}

// distinct joins lists of names in order, without blanks and repeats.
func distinct(lists ...[]string) (out []string) {
	for _, n := range slices.Concat(lists...) {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (g *GitHub) MergeRequirements(repo Repo, number int) (*MergeRequirements, error) {
	var raw json.RawMessage
	if err := g.graphql(mergeRequirementsQuery, repoVars(repo, "number", number), &raw); err != nil {
		return nil, err
	}
	return DecodeMergeRequirements(raw)
}

// DecodeMergeRequirements reads the forge's answer to the merge-requirement query.
func DecodeMergeRequirements(raw []byte) (*MergeRequirements, error) {
	type mergeRequirementsWire struct {
		Data struct {
			Repository struct {
				PullRequest *struct {
					Mergeable, ReviewDecision, HeadRefOid string
					BaseRef                               *struct {
						BranchProtectionRule *struct {
							RequiredStatusCheckContexts, RequiredDeploymentEnvironments []string
							RequiresStatusChecks, RequiresStrictStatusChecks            bool
							RequiresConversationResolution, RequiresCommitSignatures    bool
							RequiresLinearHistory, RequiresDeployments, LockBranch      bool
						}
						Rules struct {
							TotalCount int
							Nodes      []struct {
								Type       string
								Parameters *struct {
									StrictRequiredStatusChecksPolicy bool
									RequiredStatusChecks             []checkName
									RequiredReviewThreadResolution   bool
								}
							}
						}
					}
					Commits conn[struct {
						Commit struct {
							Oid               string
							StatusCheckRollup struct {
								Contexts struct {
									TotalCount int
									Nodes      []struct {
										Typename                                                       string `json:"__typename"`
										Name, Status, Conclusion, StartedAt, Context, State, CreatedAt string
										IsRequired                                                     bool
									}
								}
							}
						}
					}]
				}
			}
		}
		Errors gqlErrors
	}
	var w mergeRequirementsWire
	if err := typeNamed(json.Unmarshal(raw, &w), ""); err != nil {
		return nil, because(err, "cannot decode the merge-requirements read")
	}
	if len(w.Errors) > 0 {
		return nil, unknown("merge-requirements GraphQL error: %s", w.Errors.text())
	}
	pr := w.Data.Repository.PullRequest
	if pr == nil {
		return nil, unknown("the merge-requirements read returned no pull request")
	}
	if len(pr.Commits.Nodes) != 1 || !strings.EqualFold(pr.Commits.Nodes[0].Commit.Oid, pr.HeadRefOid) {
		return nil, unknown("the merge-requirements read did not return the head commit %s", pr.HeadRefOid)
	}
	checks := pr.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts
	out := &MergeRequirements{HeadSHA: pr.HeadRefOid, Mergeable: strings.ToUpper(pr.Mergeable), ReviewDecision: strings.ToUpper(pr.ReviewDecision),
		Complete: pr.BaseRef != nil && checks.TotalCount <= len(checks.Nodes)}
	var wanted []string
	leave := func(on bool, what string) {
		if on {
			out.Unevaluated = append(out.Unevaluated, what)
		}
	}
	if b := pr.BaseRef; b != nil {
		if p := b.BranchProtectionRule; p != nil {
			wanted = append(wanted, p.RequiredStatusCheckContexts...)
			leave(p.RequiresStatusChecks && p.RequiresStrictStatusChecks, "branch protection's up-to-date branch rule")
			leave(p.RequiresConversationResolution, "branch protection's conversation resolution")
			leave(p.RequiresCommitSignatures, "branch protection's signed commits")
			leave(p.RequiresLinearHistory, "branch protection's linear history")
			leave(p.RequiresDeployments || len(p.RequiredDeploymentEnvironments) > 0, "branch protection's required deployments")
			leave(p.LockBranch, "branch protection's branch lock")
		}
		out.Complete = out.Complete && b.Rules.TotalCount <= len(b.Rules.Nodes)
		for _, r := range b.Rules.Nodes {
			t, p := strings.ToUpper(r.Type), r.Parameters
			switch t {
			case "CREATION", "DELETION", "NON_FAST_FORWARD":
			case "PULL_REQUEST", "REQUIRED_STATUS_CHECKS":
				if p == nil {
					leave(true, "a ruleset rule of type "+t+" whose settings were not returned")
				} else if t == "PULL_REQUEST" {
					leave(p.RequiredReviewThreadResolution, "a ruleset's conversation resolution")
				} else {
					wanted = append(wanted, contexts(p.RequiredStatusChecks)...)
					leave(p.StrictRequiredStatusChecksPolicy, "a ruleset's up-to-date branch rule")
				}
			default:
				leave(true, "a ruleset rule of type "+t)
			}
		}
	}
	latest := map[string]RequiredContext{}
	for _, n := range checks.Nodes {
		run := RequiredContext{n.Name, n.Status, n.StartedAt}
		if n.Typename == "StatusContext" {
			run = RequiredContext{n.Context, n.State, n.CreatedAt}
		} else if strings.EqualFold(n.Status, "COMPLETED") {
			run.State = n.Conclusion
		}
		run.State = strings.ToUpper(run.State)
		if have, ok := latest[run.Name]; !ok || run.StartedAt > have.StartedAt {
			latest[run.Name] = run
		}
		if n.IsRequired {
			wanted = append(wanted, run.Name)
		}
	}
	for _, n := range distinct(wanted) {
		r, ok := latest[n]
		if !ok {
			r = RequiredContext{Name: n, State: "ABSENT"}
		}
		out.Required = append(out.Required, r)
	}
	return out, nil
}

type ghRequiredStatusChecksWire struct {
	Contexts []string
	Checks   []checkName
}

func (g *GitHub) RequiredStatusChecks(repo Repo, branch string) ([]string, error) {
	if branch = strings.TrimSpace(branch); branch == "" {
		return nil, unknown("cannot read the required status checks without a branch name — " +
			"which branch's protection applies is undetermined, and undetermined is could-not-check")
	}
	esc := url.PathEscape(branch)
	var w ghRequiredStatusChecksWire
	_, err := g.get(repo, &w, "/branches/%s/protection/required_status_checks", esc)
	switch {
	case NotFound(err):
		return g.withRules(repo, branch, nil, "classic branch protection requires no status checks (the legacy endpoint answered 404)")
	case err == nil:
		classic := distinct(w.Contexts, contexts(w.Checks))
		return g.withRules(repo, branch, classic, fmt.Sprintf("classic branch protection requires %d context(s)", len(classic)))
	case !Forbidden(err):
		return nil, err
	}

	// Without admin rights the branch and its rules say what they can.
	const cannot = "cannot read the required status checks for %s@%s: "
	where := []any{repo.Slug(), branch}
	type ghBranchProtectedWire struct {
		Protected  bool
		Protection *struct {
			Enabled *bool
			Checks  *ghRequiredStatusChecksWire `json:"required_status_checks"`
		}
	}
	var b ghBranchProtectedWire
	_, branchErr := g.get(repo, &b, "/branches/%s", esc)
	if branchErr == nil && !b.Protected {
		return g.withRules(repo, branch, nil, "the branch read says the branch is not protected (classic protection requires nothing)")
	}
	rules, rulesErr := g.ruleContexts(repo, branch)
	if rulesErr != nil && branchErr != nil {
		return nil, unknown(cannot+"the legacy protection endpoint is forbidden (%v) and both admin-free fallbacks failed (branch read: %v; rules read: %v)",
			append(where, err, branchErr, rulesErr)...)
	} else if rulesErr != nil {
		return nil, unknown(cannot+"%s is protected but its effective rules could not be read (%v)", append(where, branch, rulesErr)...)
	}
	var classic []string
	seen := false
	if p := b.Protection; branchErr == nil && p != nil {
		if p.Checks != nil {
			classic, seen = distinct(p.Checks.Contexts, contexts(p.Checks.Checks)), true
		} else {
			seen = p.Enabled != nil && !*p.Enabled
		}
	}
	set := distinct(rules, classic)
	switch {
	case len(set) > 0 && seen:
		return set, nil
	case len(set) > 0:
		return nil, unknown("cannot establish the complete required status-check set for %s@%s: the rulesets name %d "+
			"required context(s) (%s), but whether classic branch protection requires more could not "+
			"be read — the branch read carried no classic-protection summary, and the legacy "+
			"endpoint that would show it is forbidden to this identity (needs the `administration: "+
			"read` repository permission). A partial set is could-not-check, never complete: a required "+
			"check that never reported would pass unseen.", append(where, len(rules), strings.Join(rules, ", "))...)
	case seen:
		return nil, unknown(cannot+"%s is protected, its classic-protection "+
			"summary names no required status checks, and the rulesets name none, so nothing this "+
			"identity can read names a requirement. A protected branch with no visible requirement is "+
			"not proven to require nothing (could-not-check, never read as green). The legacy "+
			"branch-protection endpoint (GET /repos/{owner}/{repo}/branches/{branch}/protection/"+
			"required_status_checks) answers for classic protection directly; it needs the "+
			"`administration: read` repository permission, which the calling App lacks.", append(where, branch)...)
	}
	return nil, unknown(cannot+"%s is protected but the rules API named no "+
		"required status checks — the tell of CLASSIC branch protection, which the rules API cannot "+
		"see, so the required set is undetermined (could-not-check, never read as green). This is a "+
		"PERMISSION gap, not a per-PR judgment call: the calling App token lacks the `administration: "+
		"read` repository permission the legacy branch-protection endpoint (GET "+
		"/repos/{owner}/{repo}/branches/{branch}/protection/required_status_checks) requires to see "+
		"classic protection's required-checks list. Every flip on this branch will stay could-not-check "+
		"until that permission is granted ONCE — escalate it as a permission grant, not as a recurring "+
		"human decision.", append(where, branch)...)
}

func (g *GitHub) withRules(repo Repo, branch string, classic []string, found string) ([]string, error) {
	rules, err := g.ruleContexts(repo, branch)
	if err != nil {
		return nil, unknown("cannot establish the complete required status-check set for %s@%s: %s, but the rulesets "+
			"that may require more could not be read (%v). The classic half alone is could-not-check, "+
			"never complete: a check a ruleset requires that never reported would pass unseen.", repo.Slug(), branch, found, err)
	}
	return distinct(classic, rules), nil
}

func (g *GitHub) ruleContexts(repo Repo, branch string) (out []string, err error) {
	type ghBranchRuleWire struct {
		Type       string
		Parameters struct {
			Checks []checkName `json:"required_status_checks"`
		}
	}
	for page := 1; page <= 25; page++ {
		var rules []ghBranchRuleWire
		h, err := g.get(repo, &rules, "/rules/branches/%s?per_page=100&page=%d", url.PathEscape(branch), page)
		if err != nil {
			return nil, err
		}
		for _, r := range rules {
			out = append(out, contexts(r.Parameters.Checks)...)
		}
		if len(rules) < perPage && !hasNext(h) {
			return distinct(out), nil
		}
	}
	return nil, unknown("the branch rules for %s@%s still advertise a next page after %d pages of %d; the rules "+
		"read so far are a partial list, not the whole one", repo.Slug(), branch, 25, perPage)
}

// hardeningReads lists the settings documents each forge serves, in the order they are named in messages.
var hardeningReads = []struct {
	kind  string
	forge Kind
	path  string
	list  bool
}{
	{"repo", KindGitHub, "", false},
	{"rulesets", KindGitHub, "/rulesets", true},
	{"actions-workflow-permissions", KindGitHub, "/actions/permissions/workflow", false},
	{"actions-fork-pr-approval", KindGitHub, "/actions/permissions/fork-pr-contributor-approval", false},
	{"actions-private-fork-pr", KindGitHub, "/actions/permissions/fork-pr-workflows-private-repos", false},
	{"vulnerability-reporting", KindGitHub, "/private-vulnerability-reporting", false},
	{"project", KindGitLab, "", false},
	{"protected-branches", KindGitLab, "/protected_branches", true},
	{"protected-tags", KindGitLab, "/protected_tags", true},
	{"push-rules", KindGitLab, "/push_rule", false},
	{"approvals", KindGitLab, "/approvals", false},
}

// HardeningKinds names the documents of one forge, or of both when it is empty.
func HardeningKinds(of Kind) (out []string) {
	for _, r := range hardeningReads {
		if of == "" || r.forge == of {
			out = append(out, r.kind)
		}
	}
	return out
}

func hardeningRead(of Kind, kind string) (path string, list bool, err error) {
	for _, r := range hardeningReads {
		if r.kind == kind && r.forge != of {
			return "", false, unknown("could-not-check: %s serves no hardening read of kind %q — it is a %s kind; the %s kinds are: %s",
				of, kind, r.forge, of, strings.Join(HardeningKinds(of), ", "))
		} else if r.kind == kind {
			return r.path, r.list, nil
		}
	}
	if err := CheckHardeningKind(kind); err != nil {
		return "", false, err
	}
	name := map[Kind]string{KindGitHub: "GitHub", KindGitLab: "GitLab"}[of]
	return "", false, unknown("RepoHardeningRead: kind %q passed validation but has no %s path mapping", kind, name)
}

// HardeningRepoKind names the document that shows a repository can be read at all.
func (r Resolution) HardeningRepoKind() (string, error) {
	kind := map[Kind]string{KindGitHub: "repo", KindGitLab: "project"}[r.Kind]
	if kind == "" {
		return "", unknown("could-not-check: no hardening preflight document is defined for forge %q", r.Kind)
	}
	return kind, nil
}

func CheckHardeningKind(kind string) error {
	if slices.Contains(HardeningKinds(""), kind) {
		return nil
	}
	return unknown("could-not-check: %q is not a known hardening-read kind — the enumerated kinds are: %s", kind, strings.Join(HardeningKinds(""), ", "))
}

func (g *GitHub) RepoHardeningRead(repo Repo, kind string) (json.RawMessage, error) {
	path, list, err := hardeningRead(KindGitHub, kind)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if !list {
		_, err := g.get(repo, &raw, "%s", path)
		return raw, err
	}
	var sets []struct {
		ID int64 `json:"id"`
	}
	if _, err := g.get(repo, &sets, "%s", path); err != nil {
		return nil, err
	}
	all := make([]json.RawMessage, len(sets))
	for i, s := range sets {
		if _, err := g.get(repo, &all[i], "%s/%d", path, s.ID); err != nil {
			return nil, err
		}
	}
	return json.Marshal(all)
}
