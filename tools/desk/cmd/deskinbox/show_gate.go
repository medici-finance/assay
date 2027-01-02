package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The canonical emitter puts these two machine records at the head of its
// packet. Only use them to select the current verifier's output; later quoted
// markers, prose and commands in the thread have no routing authority.
var packetHead = regexp.MustCompile(`^<!-- verify-gate: ([^ <>\r\n]+) -->\n\n<!-- assay-card: (\{[^\r\n]*\}) -->\n`)
var revision = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type acceptancePacket struct {
	Repository string `json:"repository"`
	Purpose    string `json:"purpose"`
	Local      string `json:"local"`
	Source     string `json:"source_revision"`
	Run        string `json:"verification_revision"`
	SourceURL  string `json:"source_url"`
}

func readAcceptance(f deskkit.Forge, fr deskkit.ForgeRepo, iss *deskkit.Issue, a inboxAction) (inboxAction, error) {
	base := "https://github.com/" + fr.Slug()
	// The existing comment admission exception grants no permission to close
	// or trust arbitrary body text. A fixed workflow issuer, the canonical
	// packet and fresh landed evidence are independently required here.
	if iss.Author.Type != "Bot" || iss.Author.Login != "github-actions[bot]" || a.URL != fmt.Sprintf("%s/issues/%d", base, iss.Number) {
		return a.next("prepare", "verifier", "Verifier owes the workflow-issued sign-off card for this issue."), nil
	}
	body := strings.TrimSpace(strings.ReplaceAll(iss.Body, "\r\n", "\n"))
	m := packetHead.FindStringSubmatch(body)
	var packet acceptancePacket
	if len(m) != 3 || json.Unmarshal([]byte(m[2]), &packet) != nil || packet.Purpose != "verification-acceptance" || packet.Repository != fr.Slug() || packet.Local == "" || !revision.MatchString(packet.Source) || packet.Run == "" {
		return a.next("prepare", "verifier", "Verifier owes a sign-off card with the landed verification revision."), nil
	}
	commits, err := f.ListRecentCommits(fr, 1)
	if err != nil || len(commits) != 1 || !revision.MatchString(commits[0].SHA) {
		return a.next("unknown", "verifier", "Could not read the current default-branch revision."), nil
	}
	root := deskkit.RootForRepo(fr.Slug())
	if root == "" || deskkit.RepoSlugForDir(root) != fr.Slug() {
		if cwd, e := os.Getwd(); e == nil && deskkit.RepoSlugForDir(cwd) == fr.Slug() {
			root = cwd
		}
	}
	if root == "" || deskkit.RepoSlugForDir(root) != fr.Slug() {
		return a.next("unknown", "verifier", "Resolve the local checkout for the named repository before verifying this card."), nil
	}
	head := commits[0].SHA
	r, shared := f.(*issueReads) // nil for an issue that is judged alone
	result := inspectGate(a, root, fr.Slug(), head, body, packet, r)
	if result.State == "ready" {
		after, err := f.ListRecentCommits(fr, 1)
		if err != nil || len(after) != 1 || after[0].SHA != head {
			return a.headUnconfirmed(), nil
		}
		if shared { // the look above was at what is kept for all the cards: confirmHeads makes the last one
			result.head = head
		}
	}
	return result, nil
}

func (a inboxAction) headUnconfirmed() inboxAction {
	return a.next("unknown", "verifier", "Refresh the default-branch observation; the verification snapshot changed or could not be confirmed.")
}

// generateCards runs the generator of the sign-off cards over the checkout at root, which is at head.
func generateCards(bin, root string) ([]byte, error) {
	out, _, err := runReaderFn(bin, []string{"--root", root, "--verify-issues"})
	return out, err
}

// inspectGate judges one card by the files of the checkout at root. They can change at any moment, so
// every answer that rests on them is given only when a look at the checkout, made after they were
// read, finds it unmodified at head: a card that is called ready, and no less one that is called
// stale or sent back to be prepared. An unknown card is held as it was, and needs no such look. The
// look cannot tell that a file was edited and put back before it, so a stale or prepare answer says
// what it rests on, and confirmWithdrawals reads that again before a request is taken back.
func inspectGate(a inboxAction, root, repo, head, body string, packet acceptancePacket, reads *issueReads) inboxAction {
	reader, err := gitcore.Open(root)
	if err != nil {
		return a.next("unknown", "reader", "Could not open the local "+repo+" checkout this reader resolved from DESK_ROOTS or the working directory.")
	}
	if why := gateCheckout(reader, repo, head, packet.Source, firstLook(root, head)); why != "" {
		return a.next("unknown", "reader", why)
	}
	result, keeps := judgeCard(a, reader, root, repo, head, body, packet, reads)
	if result.State == "unknown" && !keeps {
		return result
	}
	look := func() string { return gateCheckout(reader, repo, head, packet.Source, readDirty) }
	if why := look(); why != "" {
		reads.forget(root, head)
		return a.next("unknown", "reader", why)
	}
	if result.rests != nil {
		result.rests.look = look
	}
	return result
}

// judgeCard is the verdict on one card, which inspectGate confirms. keeps says that this card ran the
// generator for the cards after it as well: what it wrote may be kept only if the checkout was
// unmodified, so inspectGate looks whatever the verdict is.
func judgeCard(a inboxAction, reader *gitcore.Repo, root, repo, head, body string, packet acceptancePacket, reads *issueReads) (_ inboxAction, keeps bool) {
	// Compare against the same generator as the opening workflow rather than
	// declaring a PASS from an issue excerpt or duplicating its floor checks.
	bin, err := resolveFlowBin(statusgenBinEnv, "statusgen")
	if err != nil {
		return a.next("unknown", "verifier", "Could not resolve the statusgen verifier."), false
	}
	out, keeps, err := reads.verifyCards(bin, root, head)
	var candidates []struct {
		Body string           `json:"body"`
		Card acceptancePacket `json:"card"`
	}
	if err != nil || json.Unmarshal(out, &candidates) != nil || candidates == nil {
		return a.next("unknown", "verifier", "Could not regenerate the current verification cards."), keeps
	}
	onCards := a // for an answer that takes the card back on what the generator wrote
	onCards.rests = &gateReading{bin: bin, root: root, head: head, cards: out}
	for _, c := range candidates {
		if c.Card.Local == packet.Local && c.Card.Repository != repo {
			return a.next("unknown", "verifier", "The local verifier configuration identifies a different repository."), keeps
		}
		if c.Card.Local != packet.Local || c.Card.Purpose != "verification-acceptance" {
			continue
		}
		// The emitter embeds the source commit in provenance links. Comparing
		// after substituting that full object ID tolerates unrelated commits
		// while detecting changed evidence, brief version, identity or options.
		if c.Card.Source != head || packet.Run != c.Card.Run || strings.ReplaceAll(body, packet.Source, head) != strings.TrimSpace(c.Body) {
			return onCards.next("stale", "verifier", "Re-verify at "+shortRev(head)+" and refresh the card; it records "+shortRev(packet.Source)+"."), keeps
		}
		if ok, e := reader.IsAncestor(packet.Source, head); e != nil || !ok {
			return onCards.next("stale", "verifier", "The card's source revision is outside the current default-branch history."), keeps
		}
		// Older emitters may omit the tracked close workflow or proof link.
		// Neither situation yields a runnable human action.
		if wf, e := reader.FileAt(head, ".github/workflows/verify-gate-close.yml"); e != nil || strings.TrimSpace(wf) == "" || c.Card.SourceURL == "" {
			return a.next("unknown", "verifier", "Could not verify the close workflow and its landed evidence link."), keeps
		}
		if diag, e := closePreflight(bin, root, c.Card.Local); e != nil {
			reason := runeTrunc(cleanText(firstDiagnosticLine(diag)), 350)
			if refused(e) {
				a.rests = &gateReading{bin: bin, root: root, head: head, card: c.Card.Local}
				return a.next("prepare", "verifier", "Resolve the close preflight: "+reason), keeps
			}
			return a.next("unknown", "verifier", "Could not run the close preflight: "+reason), keeps
		}
		a.Evidence = cleanText(packet.SourceURL) + " (verification " + cleanText(packet.Run) + ")"
		a.Verify = "The desk reads the close workflow result and confirms the brief is done with the human review stamp on the default branch."
		return a.next("ready", "human", "Review the evidence and, if accepted, close "+a.URL+" using your authorized human account."), keeps
	}
	return onCards.next("prepare", "verifier", "Verifier owes current eligible evidence and a matching sign-off card."), keeps
}

// gateCheckout names the checkout this reader resolved (DESK_ROOTS, or the
// working directory), because that is the one that must move: syncing any other
// checkout, the verifier's own included, leaves this state unchanged. A card
// recorded at an older revision is reported as stale, with a re-verify act,
// only once this checkout is at the observed head. dirty is called after HEAD is read.
func gateCheckout(repo *gitcore.Repo, slug, head, recorded string, dirty func(*gitcore.Repo) (string, error)) string {
	got, err := repo.HeadID()
	if err != nil {
		return "Could not read HEAD of the local " + slug + " checkout this reader resolved from DESK_ROOTS or the working directory."
	}
	if got != head {
		return "Check out " + shortRev(head) + " (default-branch head) in the local " + slug + " checkout this reader resolved from DESK_ROOTS or the working directory; it is at " + shortRev(got) + ". The card records " + shortRev(recorded) + "."
	}
	if changed, err := dirty(repo); err != nil || changed != "" {
		return "Clean the local " + slug + " checkout this reader resolved from DESK_ROOTS or the working directory; it must be an unmodified " + shortRev(head) + "."
	}
	return ""
}

func shortRev(rev string) string {
	if len(rev) > 12 {
		return rev[:12]
	}
	return rev
}
