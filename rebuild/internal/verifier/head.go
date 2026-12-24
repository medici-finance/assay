package verifier

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// HeadTarget is an open change that is to be verified before its merge, at one commit.
type HeadTarget struct {
	Change int
	Head   string
}

func (t HeadTarget) given() bool { return t.Change != 0 || t.Head != "" }

func (t HeadTarget) Problem() string {
	if t.Change <= 0 {
		return "a pre-merge target needs a positive change number (--target-change)"
	}
	if !commit40.MatchString(t.Head) {
		return "a pre-merge target needs the full 40-hex head commit (--target-head)"
	}
	return ""
}

// PremergeAllowed refuses a repository whose roster did not opt in to running unmerged code.
func PremergeAllowed(repo string) error {
	c := kit.EffectiveConfig()
	if !c.Configured() {
		return kit.Unverifiable("pre-merge verifier admission could not read a configured roster", nil)
	}
	if !c.PremergeRepos[strings.ToLower(repo)] || !kit.IsAllowedRepo(repo) {
		return kit.Refusedf("pre-merge verifier runs are off for %s: the repository is not opted in on %s (default off)",
			repo, kit.EnvVerifierPremergeRepos)
	}
	return nil
}

// PremergeRunner refuses every run until there is a runner that keeps credentials away from unmerged code.
func PremergeRunner() error {
	return kit.Refused("pre-merge verifier runs are inert: no credential-less, contained runner exists, and a host-lane " +
		"row runs as the desk's OS user with every same-user credential in reach (stored forge logins, App key files, " +
		"the credential helper, the ssh home), so unmerged code is never run there")
}

func shortHead(s string) string { return or(s[:min(len(s), 12)], "(none)") }

func (t HeadTarget) read(f forge.Forge, repo forge.Repo) (*forge.PullRequest, error) {
	pr, err := f.GetPullRequest(repo, t.Change)
	switch {
	case err != nil || pr == nil:
		return nil, kit.Unverifiablef(err, "pre-merge verifier admission could not read change %d", t.Change)
	case pr.Number != 0 && pr.Number != t.Change:
		return nil, kit.Unverifiablef(nil, "the forge answered change %d for change %d", pr.Number, t.Change)
	case pr.State != "open":
		return nil, kit.Refusedf("change %d is %q, not open: a pre-merge run is admitted only at an open change's head", t.Change, pr.State)
	case pr.HeadSHA != t.Head:
		return nil, kit.Refusedf("change %d's head moved: it is %s, not the admitted %s; the admission is void",
			t.Change, shortHead(pr.HeadSHA), shortHead(t.Head))
	}
	return pr, nil
}

// admit refuses a change that is not fully reviewed at the commit, or was written by a party to its own approval.
func (t HeadTarget) admit(f forge.Forge, slug string) error {
	if why := t.Problem(); why != "" {
		return kit.Refused(why)
	}
	if err := PremergeAllowed(slug); err != nil {
		return err
	}
	logins := map[string]string{}
	for _, role := range []string{"reviewer", "verifier", "desk"} {
		login, ok := kit.RoleAppLogin(role)
		if !ok {
			return kit.Unverifiable("pre-merge verifier admission needs the "+role+" role bound on the roster", nil)
		}
		logins[role] = login
	}
	if f == nil {
		return kit.Unverifiable("pre-merge verifier admission has no forge to read", nil)
	}
	repo := forge.RepoOf(slug)
	pr, err := t.read(f, repo)
	if err != nil {
		return err
	}
	author := pr.Author.Login
	if strings.TrimSpace(author) == "" {
		return kit.Unverifiablef(nil, "change %d's author could not be read", t.Change)
	}
	for _, login := range logins {
		if forge.SameActor(author, login) {
			return kit.Refusedf("change %d was authored by %s: the implementer is never the verifier's witness or approver", t.Change, author)
		}
	}
	switch pr.CrossRepo {
	case forge.CrossRepoSame:
	case forge.CrossRepoFork:
		return kit.Refusedf("change %d's head is in a fork: a pre-merge run is admitted only for a branch in the base repository", t.Change)
	default:
		return kit.Unverifiablef(nil, "change %d's head repository could not be read", t.Change)
	}
	if !kit.TrustedPublicAuthor(author) || !kit.TrustedAuthorID(author, pr.Author.ID) {
		return kit.Refusedf("change %d's author %s is not a trusted role App or accountable human on the roster", t.Change, author)
	}
	reviews, err := f.ReviewsAtHead(repo, t.Change)
	if err != nil {
		return kit.Unverifiablef(err, "pre-merge verifier admission could not read change %d's reviews", t.Change)
	}
	reviews = slices.DeleteFunc(slices.Clone(reviews), func(r forge.Review) bool { return !forge.SameActor(r.Author.Login, logins["reviewer"]) })
	for _, problem := range []func([]forge.Review) string{t.approvalProblem, t.securityProblem} {
		if why := problem(reviews); why != "" {
			return kit.Refused(fmt.Sprintf("change %d at %s: %s", t.Change, shortHead(t.Head), why))
		}
	}
	if _, err := t.read(f, repo); err != nil {
		return err
	}
	return PremergeRunner()
}

func speaksForSecurity(r forge.Review) bool {
	return forge.SecurityPassed(r.Body) || forge.SecurityFailed(r.Body)
}

func (t HeadTarget) approvalProblem(reviews []forge.Review) string {
	last := forge.Review{}
	for _, r := range reviews {
		if r.State == "CHANGES_REQUESTED" && r.CommitID == t.Head {
			return "the reviewer App requested changes at this head"
		}
		if r.State == "CHANGES_REQUESTED" || r.State == "APPROVED" && !speaksForSecurity(r) {
			last = r
		}
	}
	if last.State == "" {
		return "the reviewer App has not approved this head"
	}
	if last.CommitID != t.Head {
		return "the reviewer App's latest verdict is not at this head"
	}
	return ""
}

func (t HeadTarget) securityProblem(reviews []forge.Review) string {
	pass := false
	for _, r := range reviews {
		switch {
		case forge.SecurityFailed(r.Body):
			if r.CommitID == t.Head {
				return "the reviewer App's security lane failed this head"
			}
			pass = false
		case forge.SecurityPassed(r.Body) && r.CommitID == t.Head && r.State == "COMMENTED" && !forge.HasVerdict(r.Body):
			pass = true
		}
	}
	if !pass {
		return "the reviewer App's security lane has not passed this head (`Security-Review: pass` at exactly this head)"
	}
	return ""
}
