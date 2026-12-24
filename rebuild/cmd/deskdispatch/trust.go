package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A window that holds a role's secret starts work only on items that the forge shows to come from someone trusted.

func holdsSecret() bool {
	mounts, _ := filepath.Glob("/run/secrets/role-*")
	return len(mounts) > 0 || slices.ContainsFunc(os.Environ(), isRoleSecret)
}

const secretTail = " — this window holds a role secret (an ASSAY_ROLE_SECRET_* variable or a /run/secrets/role-* " +
	"mount), so only work shown to be trusted from forge data is dispatched from it; nothing was claimed."

func untrusted(format string, a ...any) error {
	return kit.Refused("refused: " + fmt.Sprintf(format, a...) + secretTail)
}

func blindTrust(err error, format string, a ...any) error {
	return kit.Unverifiable(fmt.Sprintf(format, a...)+secretTail, err)
}

// secretItem refuses the items that have no author to trust.
func secretItem(o *options) error {
	switch {
	case !holdsSecret():
		return nil
	case o.review():
		return untrusted("a review-kit dispatch from a window holding a role secret")
	case o.pr > 0 || issueOf(o.item) > 0:
		return nil
	}
	return untrusted("%q is not an issue or --pr item, so the item-trust check has no author or blessing to read for it", o.item)
}

// secretTrust reads the item's trust. For a change it gives the head that was found trusted.
func secretTrust(o *options, slug string) (head string, err error) {
	if !holdsSecret() {
		return "", nil
	}
	if err := secretItem(o); err != nil {
		return "", err
	}
	repo, err := splitSlug(slug)
	if err != nil {
		return "", blindTrust(err, "cannot name the target repository for the role-secret trust check")
	}
	f, _, err := forge.Open(repo, dispatcherRole)
	if err != nil {
		return "", blindTrust(err, "cannot reach the forge for the role-secret trust check")
	}
	if o.pr > 0 {
		return trustedChange(f, repo, o.pr)
	}
	n := issueOf(o.item)
	if s := strings.TrimSpace(o.item); strings.Contains(s, ":") {
		if q := s[:strings.LastIndex(s, ":")]; !strings.EqualFold(q, slug) {
			return "", untrusted("item %q names repository %s, not the dispatch target %s", o.item, q, slug)
		}
	}
	i, err := f.GetIssueTyped(repo, n, forge.TargetIssue)
	if err != nil || i == nil {
		return "", blindTrust(err, "cannot read issue #%d for the role-secret trust check", n)
	}
	if i.IsPullRequest {
		return "", untrusted("issue item #%d is a pull request; dispatch it with --pr", n)
	}
	said, err := f.IssueTrustEvents(repo, n)
	if err != nil {
		return "", blindTrust(err, "cannot read issue #%d's trust events", n)
	}
	if !trusted(i.Author, said) {
		return "", untrusted("issue #%d's author %q is not trusted and it carries no current blessing", n, i.Author.Login)
	}
	return "", nil
}

func trusted(author forge.Account, said *forge.TrustPayload) bool {
	if said == nil || !said.Complete || !kit.ItemTrustedEvents(author.Login, said.BodyEdited, said.Events) {
		return false
	}
	return !kit.TrustedAuthor(author.Login) || kit.TrustedAuthorID(author.Login, author.ID) || kit.Blessed(said.BodyEdited, said.Events)
}

// trustedChange also wants everyone who wrote or committed something on the branch to be on the roster.
func trustedChange(f forge.Forge, repo forge.Repo, n int) (string, error) {
	pr, err := f.GetPullRequest(repo, n)
	if err != nil || pr == nil {
		return "", blindTrust(err, "cannot read #%d for the role-secret trust check", n)
	}
	said, err := f.PRTrustEvents(repo, n)
	switch {
	case err != nil:
		return "", blindTrust(err, "cannot read #%d's trust events", n)
	case !trusted(pr.Author, said):
		return "", untrusted("#%d's author %q is not trusted and it carries no current blessing", n, pr.Author.Login)
	case pr.CrossRepo != forge.CrossRepoSame:
		return "", untrusted("#%d's head repository is not confirmed to be the base repository", n)
	case !fullID.MatchString(pr.HeadSHA) || pr.BaseRef == "":
		return "", blindTrust(nil, "#%d's head or base branch is missing", n)
	}
	tip, err := f.GetCommit(repo, pr.BaseRef)
	if err != nil || tip == nil || !fullID.MatchString(tip.SHA) {
		return "", blindTrust(err, "cannot read the tip of #%d's base branch", n)
	}
	added, err := f.CompareRefs(repo, tip.SHA, pr.HeadSHA)
	if err != nil || added == nil || !added.CommitsComplete || len(added.Commits) != added.AheadBy {
		return "", blindTrust(err, "cannot read every commit #%d's head adds over its base branch", n)
	}
	for _, c := range added.Commits {
		id := c.SHA[:min(12, len(c.SHA))]
		for _, who := range [][2]string{{"author", c.AuthorLogin}, {"committer", c.CommitterLogin}} {
			if who[1] == "" {
				return "", untrusted("#%d's head commit %s has no linked %s account", n, id, who[0])
			}
			if !kit.TrustedAuthor(who[1]) {
				return "", untrusted("#%d's head commit %s has %s %q, which is not a roster login", n, id, who[0], who[1])
			}
		}
	}
	return pr.HeadSHA, nil
}
