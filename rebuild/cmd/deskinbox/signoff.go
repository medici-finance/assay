package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

var cardHead = regexp.MustCompile(`^<!-- verify-gate: ([^ <>\r\n]+) -->\n\n<!-- assay-card: (\{[^\r\n]*\}) -->\n`)

// signOffCard is what the verify workflow writes into a card for the human to accept.
type signOffCard struct {
	Repository string `json:"repository"`
	Purpose    string `json:"purpose"`
	Local      string `json:"local"`
	Source     string `json:"source_revision"`
	Run        string `json:"verification_revision"`
	SourceURL  string `json:"source_url"`
}

const accepting = "verification-acceptance"

func (a action) verifier(state, act string) action { return a.next(state, "verifier", act) }

// headOf is the newest commit of the default branch, or "".
func headOf(f forge.Forge, repo forge.Repo) string {
	commits, err := f.ListRecentCommits(repo, 1)
	if err != nil || len(commits) != 1 {
		return ""
	}
	return commits[0].SHA
}

// readSignOff checks that a verification card still says what the landed evidence says.
func readSignOff(f forge.Forge, repo forge.Repo, is *forge.Issue, a action) action {
	slug := repo.Slug()
	if is.Author.Type != "Bot" || is.Author.Login != "github-actions[bot]" || a.url != fmt.Sprintf("https://github.com/%s/issues/%d", slug, is.Number) {
		return a.verifier("prepare", "Verifier owes the workflow-issued sign-off card for this issue.")
	}
	body := strings.TrimSpace(strings.ReplaceAll(is.Body, "\r\n", "\n"))
	m := cardHead.FindStringSubmatch(body)
	var card signOffCard
	if m == nil || json.Unmarshal([]byte(m[2]), &card) != nil || card.Purpose != accepting || card.Repository != slug || card.Local == "" ||
		!fullCommit.MatchString(card.Source) || card.Run == "" {
		return a.verifier("prepare", "Verifier owes a sign-off card with the landed verification revision.")
	}
	head := headOf(f, repo)
	if !fullCommit.MatchString(head) {
		return a.verifier("unknown", "Could not read the current default-branch revision.")
	}
	root := checkoutOf(slug)
	if root == "" {
		return a.verifier("unknown", "Resolve the local checkout for the named repository before verifying this card.")
	}
	a = checkCard(a, root, slug, head, body, card)
	if a.state == "ready" && headOf(f, repo) != head {
		return action{title: a.title, url: a.url}.verifier("unknown",
			"Refresh the default-branch observation; the verification snapshot changed or could not be confirmed.")
	}
	return a
}

// checkoutOf is the configured root of a repository, or the working directory, when that is a checkout of it.
func checkoutOf(slug string) string {
	roots, _ := kit.Roots()
	if i := slices.IndexFunc(roots, func(r kit.Root) bool { return r.Repo == slug }); i >= 0 && slugAt(roots[i].Path) == slug {
		return roots[i].Path
	}
	if cwd, err := os.Getwd(); err == nil && slugAt(cwd) == slug {
		return cwd
	}
	return ""
}

func short(rev string) string { return rev[:min(len(rev), 12)] }

func checkCard(a action, root, slug, head, body string, card signOffCard) action {
	place := "the local " + slug + " checkout this reader resolved from DESK_ROOTS or the working directory"
	repo, err := git.Open(root)
	if err != nil {
		return a.next("unknown", "reader", "Could not open "+place+".")
	}
	// The evidence is read from the checkout, so it must be the default branch and nothing else.
	misplaced := func() string {
		changes, unread := repo.Dirty(true)
		at, err := repo.HeadID()
		switch {
		case err != nil:
			return "Could not read HEAD of " + place + "."
		case at != head:
			return "Check out " + short(head) + " (default-branch head) in " + place + "; it is at " + short(at) + ". The card records " + short(card.Source) + "."
		case unread != nil || changes != "":
			return "Clean " + place + "; it must be an unmodified " + short(head) + "."
		}
		return ""
	}
	if why := misplaced(); why != "" {
		return a.next("unknown", "reader", why)
	}
	bin, err := findReader("ASSAY_STATUSGEN", "statusgen")
	if err != nil {
		return a.verifier("unknown", "Could not resolve the statusgen verifier.")
	}
	out, _, err := runReader(bin, "--root", root, "--verify-issues")
	var fresh []struct {
		Body string      `json:"body"`
		Card signOffCard `json:"card"`
	}
	if err != nil || json.Unmarshal(out, &fresh) != nil || fresh == nil {
		return a.verifier("unknown", "Could not regenerate the current verification cards.")
	}
	for _, c := range fresh {
		now := c.Card
		if now.Local != card.Local {
			continue
		}
		if now.Repository != slug {
			return a.verifier("unknown", "The local verifier configuration identifies a different repository.")
		}
		if now.Purpose != accepting {
			continue
		}
		if now.Source != head || card.Run != now.Run || strings.ReplaceAll(body, card.Source, head) != strings.TrimSpace(c.Body) {
			return a.verifier("stale", "Re-verify at "+short(head)+" and refresh the card; it records "+short(card.Source)+".")
		}
		if ok, err := repo.IsAncestor(card.Source, head); err != nil || !ok {
			return a.verifier("stale", "The card's source revision is outside the current default-branch history.")
		}
		if flow, err := repo.FileAt(head, ".github/workflows/verify-gate-close.yml"); err != nil || strings.TrimSpace(flow) == "" || now.SourceURL == "" {
			return a.verifier("unknown", "Could not verify the close workflow and its landed evidence link.")
		}
		if _, said, err := runReader(bin, "verify-gate-close", "--root", root, "--ref", now.Local, "--dry-run"); err != nil {
			reason := firstRunes(ruling.Clean(diagnostic(said)), 350)
			var exit interface{ ExitCode() int }
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				return a.verifier("prepare", "Resolve the close preflight: "+reason)
			}
			return a.verifier("unknown", "Could not run the close preflight: "+reason)
		}
		if why := misplaced(); why != "" {
			return a.next("unknown", "reader", why)
		}
		a.evidence = ruling.Clean(card.SourceURL) + " (verification " + ruling.Clean(card.Run) + ")"
		a.verify = "The desk reads the close workflow result and confirms the brief is done with the human review stamp on the default branch."
		return a.next("ready", "human", "Review the evidence and, if accepted, close "+a.url+" using your authorized human account.")
	}
	return a.verifier("prepare", "Verifier owes current eligible evidence and a matching sign-off card.")
}
