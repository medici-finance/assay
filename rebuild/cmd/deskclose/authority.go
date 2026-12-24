package main

import (
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

const (
	rulingID = "R-1"
	// widensDuplicate, in the text of the sign-off, hands the duplicate lane to the desk.
	widensDuplicate = "supersedes the two-role duplicate procedure"
)

// grant is the human sign-off that every close on a recorded finding rests on.
type grant struct {
	url           string
	duplicateLane bool
}

func authorize(rulings string) (grant, error) {
	so := ruling.ReadSignOffFile(rulings, rulingID)
	switch so.State {
	case ruling.SignOffGranted:
	case ruling.SignOffMissing:
		return grant{}, kit.Refused("refused: " + so.Detail + " (" + kit.StripControl(rulings) + ") — the delegated close " +
			"lanes are UNSIGNED, so the desk holds no authority to close anything. " +
			"deskclose is inert until a human records an acceptance artifact on that line. " +
			"This is not a bug to route around: it is the gate working.")
	default:
		return grant{}, kit.Unverifiable("could-not-check: "+so.Detail+" — deskclose cannot establish that any close lane was "+
			"granted, so it closes nothing. This is NOT a finding that the ruling is unsigned "+
			"(pass --rulings <path> if your checkout root differs)", nil)
	}
	c, err := readPermalink(so.URL)
	if err == nil {
		err = requireHuman(c, rulingID+"'s sign-off artifact")
	}
	return grant{c.URL, strings.Contains(strings.ToLower(c.Body), widensDuplicate)}, err
}

// readPermalink fetches the comment that a GitHub permalink names. The number of an issue link may be a change's.
func readPermalink(url string) (forge.Comment, error) {
	if !itemref.IsGitHubComment(url) {
		return forge.Comment{}, kit.Refused("refused: " + kit.StripControl(url) + " is not a GitHub comment permalink " +
			"(want https://github.com/<owner>/<repo>/issues|pull/<N>#issuecomment-<id>). " +
			"A link to a thread is not an authorization: a thread is written by whoever shows up.")
	}
	link, err := itemref.ParseComment(url)
	if err != nil {
		return forge.Comment{}, err
	}
	c, err := readComment(link, url, link.Item.Kind)
	if link.Item.Kind == kit.TargetIssue && kit.IsUnverifiable(err) {
		return readComment(link, url, kit.TargetChange)
	}
	return c, err
}

func readComment(link itemref.Comment, url string, kind kit.TargetKind) (forge.Comment, error) {
	none, shownURL := forge.Comment{}, kit.StripControl(url)
	f, repo, err := open(link.Item.Repo)
	if err != nil {
		return none, err
	}
	served, err := forge.KindFor(repo)
	if err != nil {
		return none, kit.Unverifiablef(err, "could-not-check: which forge serves %s could not be resolved, so the comment link %s cannot be "+
			"matched to it — deskclose refuses", repo.Slug(), shownURL)
	}
	if served.Kind != link.Forge {
		return none, kit.Refusedf("refused: %s is a %s comment link, but %s is served by %s — a link to another forge names "+
			"another object, whatever its numbers", shownURL, link.Forge, repo.Slug(), served.Kind)
	}
	if host := f.PushTransportHint(repo).RemoteHost; !strings.EqualFold(link.Host, host) {
		return none, kit.Refusedf("refused: %s names host %s, but %s is served from %s — a link to another host names another "+
			"object, whatever its numbers", shownURL, link.Host, repo.Slug(), host)
	}
	comments, err := f.ListCommentsTyped(repo, link.Item.Number, kind)
	if err != nil {
		return none, kit.Unverifiable("could-not-check: the authorizing comment at "+shownURL+
			" could not be fetched — deskclose refuses. An unreadable authorization is not an "+
			"authorization; zero items were closed", err)
	}
	for _, c := range comments {
		if c.DatabaseID == link.ID {
			if c.URL == "" {
				c.URL = shownURL
			}
			return c, nil
		}
	}
	return none, kit.Refusedf("refused: the authorization permalink names comment %d on %s, but no such comment is on that item — "+
		"the link and the artifact disagree, or the comment was deleted", link.ID, shownLink(link))
}

func shownLink(link itemref.Comment) string {
	if link.Forge == kit.ForgeGitHub {
		link.Item.Kind = ""
	}
	return link.Item.String()
}

func requireHuman(c forge.Comment, what string) error {
	who := kit.StripControl(c.Author.Login)
	login := strings.ToLower(strings.TrimSpace(c.Author.Login))
	if login == "" || strings.HasSuffix(login, "[bot]") || strings.HasPrefix(login, "app/") {
		return kit.Refusedf("refused: %s is authored by %s, a bot/App rendered login — an App or Bot artifact is never a "+
			"human authorization, whatever permissions it holds", what, who)
	}
	if !kit.IsBlessAuthorityIDStrict(c.Author.Login, c.Author.ID) {
		return kit.Refusedf("refused: %s is authored by %s (id %d), which is not the configured blessing authority. "+
			"Reporting type=User is not enough: the desk, the workers and the human share automation "+
			"identities that also report type=User, so login alone cannot gate a batch close. "+
			"The authorizing artifact must be authored by the single roster-pinned human account.", what, who, c.Author.ID)
	}
	return nil
}
