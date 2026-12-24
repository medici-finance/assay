package change

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var exposure = map[kit.Visibility]int{kit.VisibilityPrivate: 0, kit.VisibilityInternal: 1, kit.VisibilityPublic: 2}

// PublicRepoGate refuses a write to a repository more exposed than the roster authorizes.
func PublicRepoGate(f forge.Forge, repo forge.Repo) error {
	slug := repo.Slug()
	answer, err := f.RepoVisibility(repo)
	if err != nil {
		return kit.Unverifiable("public-repo gate: cannot determine repo visibility for "+slug+" — refusing rather than guessing", err)
	}
	live := norm(answer)
	switch live {
	case "private":
		return nil
	case "public", "internal":
	default:
		return kit.Unverifiable(fmt.Sprintf("public-repo gate: repo %s returned unrecognised visibility %q — refusing rather than treating it as private", slug, answer), nil)
	}
	entry, named := kit.EffectiveConfig().Repos[slug]
	rank, known := exposure[entry.Visibility]
	if known && entry.Visibility != kit.VisibilityPrivate && rank >= exposure[kit.ParseVisibility(live)] {
		return nil
	}
	var why string
	switch {
	case !named && kit.IsAllowedRepo(slug):
		why = "matched only by an owner/* pattern, which carries no visibility policy"
	case !named:
		why = "no allowed-repos entry names it"
	case entry.Visibility == kit.VisibilityPrivate:
		why = "configured visibility: private; a :private entry authorizes no outward write to a non-private repo"
	case !known:
		why = "configured visibility: unknown; the entry carries no visibility token"
	default:
		why = fmt.Sprintf("configured visibility: %s, less exposed than live-%s", entry.Visibility, live)
	}
	return kit.Refusedf("public-repo gate: %s reads live-%s but the allowed-repos set does not authorize outward writes to it "+
		"(%s). Add %s:%s to the allowed-repos configuration (%s) — "+
		"the authorization is repository-scoped and covers the desk commands that run this gate "+
		"(deskpr, deskpost, deskreply, deskevidence, deskrelease); tracker writes such as deskfile"+
		" do not run it; merge remains the human's.", slug, live, why, slug, live, kit.EnvAllowedRepos)
}

// Checkout is the branch and commit a worktree stands on.
type Checkout struct{ Branch, Head string }

func shortCommit(sha string) string {
	if sha = strings.TrimSpace(sha); sha == "" {
		return "(unknown commit)"
	}
	return sha[:min(12, len(sha))]
}

// CheckOwn refuses a change that is not open or that this worktree does not stand on.
func CheckOwn(tool string, at Checkout, pr *forge.PullRequest) error {
	if !strings.EqualFold(strings.TrimSpace(pr.State), "OPEN") {
		return kit.Refusedf("refused: PR #%d is %s, not OPEN — %s only writes to open PRs", pr.Number, pr.State, tool)
	}
	if at.Branch != "" && at.Branch == pr.HeadRef || norm(at.Head) != "" && norm(at.Head) == norm(pr.HeadSHA) {
		return nil
	}
	where := fmt.Sprintf("on %q", at.Branch)
	if at.Branch == "" {
		where = "on a detached HEAD"
	}
	return kit.Refusedf("refused: this worktree is %s at %s but PR #%d's head branch is %q at %s — %s only writes to YOUR OWN PR: "+
		"the worktree's branch must be the PR's head branch, or its HEAD commit must BE the PR's head commit "+
		"(if you have commits on top of the PR head, push them to the PR's head branch first)",
		where, shortCommit(at.Head), pr.Number, pr.HeadRef, shortCommit(pr.HeadSHA), tool)
}

const WorkpadMarker = "<!-- assay:workpad -->"

// WorkpadMarkers counts the lines that are the workpad marker.
func WorkpadMarkers(body string) (n int) {
	for l := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(l) == WorkpadMarker {
			n++
		}
	}
	return n
}

// OfflineHint tells how to rehearse a refused write.
func OfflineHint(tool, flag string) string {
	return " Rehearse this offline first: `" + tool + " … " + flag + "` runs every " +
		"check and stops before the write, so getting the shape right costs no attempt."
}
