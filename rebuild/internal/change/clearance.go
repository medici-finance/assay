package change

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func markLine(name, value string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)^[ \t]*` + name + `:[ \t]*(` + value + `)[ \t\r]*$`)
}

const (
	anyText  = `\S.*?`
	sha256re = `[0-9a-f]{64}`
)

var (
	blockedOnCheck  = markLine("Blocked-On-Check", anyText)
	clearedCheckRun = markLine("Cleared-Check-Run", `\d+`)
	prereqOnly      = markLine("External-Prereq-Only", anyText)
	blockedOnBody   = markLine("Blocked-On-Body", anyText)
	resolvedFinding = markLine("Resolved-Body-Finding", `\S+`)
	rereadDigest    = markLine("Body-Reread-Digest", sha256re)
	greenAt         = markLine("CI-Green-At", `[0-9a-f]{40}|`+sha256re)

	digestText = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// BlockedOnCheck names the check that a rejection waits for and nothing else, or "".
func BlockedOnCheck(body string) string  { return forge.SoleMark(body, blockedOnCheck, true) }
func ClearedCheckRun(body string) string { return forge.SoleMark(body, clearedCheckRun, true) }
func PrereqOnly(body string) bool        { return forge.SoleMark(body, prereqOnly, true) != "" }

// BlockedOnBody reports a rejection that says only the pull request's description is wrong.
func BlockedOnBody(body string) bool { return forge.HasMark(body, blockedOnBody, true) }

// BodyDigest identifies a description; line ends and trailing blank lines do not count.
func BodyDigest(body string) string {
	return kit.Sha256Hex([]byte(strings.TrimRight(strings.ReplaceAll(body, "\r", ""), "\n")))
}

func short12(sha string) string { return sha[:min(12, len(sha))] }

// Standing reports a finding that blocks at head: one resolved elsewhere still does.
func (f Finding) Standing(head string) bool {
	at := strings.TrimSpace(f.EvidenceHead)
	return f.Severity == "blocking" && (f.State != "resolved" || at != "" && at != strings.TrimSpace(head))
}

// readBodyBlock reads what a rejection says about the description: the finding and the digest it was blocked at.
func readBodyBlock(body, head string) (finding, digest, problem string) {
	v := forge.SoleMark(body, blockedOnBody, true)
	if v == "" {
		return "", "", "the CR carries two `Blocked-On-Body:` lines that disagree — an ambiguous declaration establishes nothing"
	}
	f := strings.Fields(v)
	if len(f) != 2 || !digestText.MatchString(f[1]) {
		return "", "", "the CR's `Blocked-On-Body: " + v + "` is malformed — it must be exactly `<finding-id> <64-hex body digest at the CR>`"
	}
	if BlockedOnCheck(body) != "" || PrereqOnly(body) {
		return "", "", "the CR declares the body-edit class AND another sole-blocker class (Blocked-On-Check / " +
			"External-Prereq-Only) — two contradictory sole-blocker claims qualify for neither"
	}
	findings, _, err := ParseFindings(body)
	if err != nil {
		return "", "", "the CR's typed finding block is unreadable (" + err.Error() +
			") — an unreadable declaration is could-not-check, never a clearance"
	}
	for _, other := range findings {
		if id := strings.TrimSpace(other.ID); other.Standing(head) && (id != f[0] || other.Blocker != "code-content") {
			return "", "", "the CR's finding block carries blocking finding " + id + " (" + other.Blocker + ") beyond the declared body finding " +
				f[0] + " — a mixed rejection is never body-edit-only; a code finding needs a code change"
		}
	}
	return f[0], strings.ToLower(f[1]), ""
}

func readTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, strings.TrimSpace(s)) }

// Description is the pull request's text now, and when the forge says that it was last edited.
type Description struct{ Text, EditedAt string }

// editedAfter says why the description was not edited after a rejection, or "".
func (d Description) editedAfter(at time.Time, raw, rejection string) string {
	edited := strings.TrimSpace(d.EditedAt)
	when, err := readTime(edited)
	switch {
	case edited == "":
		return "the forge reports no edit of the PR body (no last-edited time) — that the body was edited " +
			"after the " + rejection + " cannot be established, and a recorded digest alone never establishes it"
	case err != nil:
		return "the forge's PR-body last-edited time " + edited + " is not readable as RFC3339 — that the " +
			"body was edited after the " + rejection + " cannot be established"
	case !when.After(at):
		return "the forge records the PR body's last edit at " + edited + ", not after the " + rejection + " (" +
			strings.TrimSpace(raw) + ") — the body was not edited after the block, so there is nothing new to verify"
	}
	return ""
}

// BodyBlockStands says why a rejection of the description still stands at an unchanged head, or "" when an approval
// after it verified an edit. approvals are the same reviewer's at that head.
func BodyBlockStands(cr forge.Review, approvals []forge.Review, head string, now Description) string {
	finding, digest, problem := readBodyBlock(cr.Body, head)
	if problem != "" {
		return problem
	}
	at, err := readTime(cr.SubmittedAt)
	if err != nil {
		return "the CR's submission time " + cr.SubmittedAt + " is not readable as RFC3339 — whether the APPROVE came after it cannot be established"
	}
	if why := now.editedAfter(at, cr.SubmittedAt, "CR"); why != "" {
		return why
	}
	why := "the CR declares `Blocked-On-Body: " + finding + " …` but no correctness APPROVE from the " +
		"reviewer at this head was submitted after it"
	for _, a := range approvals {
		if t, err := readTime(a.SubmittedAt); err != nil || !t.After(at) {
			continue
		}
		if why = unverifiedEdit(a.Body, finding, digest, head, BodyDigest(now.Text)); why == "" {
			break
		}
	}
	return why
}

func unverifiedEdit(approval, finding, blocked, head, live string) string {
	mark := func(re *regexp.Regexp) string { return forge.SoleMark(approval, re, true) }
	id, reread, green := mark(resolvedFinding), strings.ToLower(mark(rereadDigest)), mark(greenAt)
	switch {
	case id == "":
		return "the APPROVE does not document which finding it verified resolved — it must carry " +
			"`Resolved-Body-Finding: " + finding + "` (an undocumented re-approve is the no-op the unchanged-head rule refuses)"
	case id != finding:
		return "the APPROVE cites `Resolved-Body-Finding: " + id + "`, not the finding the CR declared (" + finding + ")"
	case reread == "":
		return "the APPROVE does not document a live-API re-read of the PR body — it must carry `Body-Reread-Digest: <64-hex>`"
	case reread != live:
		return "the APPROVE's `Body-Reread-Digest` (" + reread[:12] + ") is not the digest of the live PR body (" +
			live[:12] + ") — the body it re-read is not the body that is there now"
	case reread == blocked:
		return "the APPROVE's re-read digest equals the digest the CR recorded — the body the reviewer blocked on " +
			"is the body there now, so there is nothing new to verify"
	case green == "":
		return "the APPROVE does not document CI green at this head — it must carry `CI-Green-At: <full head sha>`"
	case !strings.EqualFold(green, head):
		return "the APPROVE cites `CI-Green-At: " + short12(green) + "`, not the current head " + short12(head)
	}
	return ""
}

const twoLanes = "`Security-Review: fail` also carries a correctness verdict line — a body that speaks for " +
	"both lanes is not cleared by a security pass, because its correctness half would go unread"

// SecurityBlockStands is BodyBlockStands for a security fail. later are the same reviewer's security verdicts after it,
// at any head.
func SecurityBlockStands(fail forge.Review, later []forge.Review, head string, now Description) string {
	_, digest, problem := readBodyBlock(fail.Body, head)
	if problem != "" {
		return problem
	}
	if forge.HasVerdict(fail.Body) {
		return twoLanes
	}
	failedAt, err := readTime(fail.SubmittedAt)
	if err != nil {
		return "the security fail's submission time " + fail.SubmittedAt + " is not readable as RFC3339 — " +
			"whether the pass came after it cannot be established"
	}
	failed, blocked := strings.TrimSpace(fail.SubmittedAt), map[string]bool{digest: true}
	pass, dismissed := "", ""
	for _, r := range later {
		at, err := readTime(r.SubmittedAt)
		submitted, here := strings.TrimSpace(r.SubmittedAt), strings.TrimSpace(r.CommitID) == head
		if forge.SecurityFailed(r.Body) {
			switch {
			case err != nil:
				return "a later `Security-Review: fail` has an unreadable submission time (" + r.SubmittedAt +
					") — its place in the order cannot be established"
			case !here:
				return "a later `Security-Review: fail` stands at " + short12(r.CommitID) + ", not at head " +
					short12(head) + " — a fail stands across a head move, and this clearance applies only at its own head"
			case !BlockedOnBody(r.Body):
				return "a later `Security-Review: fail` (submitted " + submitted + ") carries no `Blocked-On-Body:` line — a later unmarked security fail blocks"
			}
			if _, digest, problem = readBodyBlock(r.Body, head); problem != "" {
				return "a later `Security-Review: fail`: " + problem
			}
			if forge.HasVerdict(r.Body) {
				return "a later " + twoLanes
			}
			pass, dismissed, failedAt, failed, blocked[digest] = "", "", at, submitted, true
			continue
		}
		if !here || err != nil || !at.After(failedAt) {
			continue
		}
		if forge.HasVerdict(r.Body) {
			return "a `Security-Review: pass` at head " + short12(head) + " (submitted " + submitted + ") also carries a correctness verdict line — a body that " +
				"speaks for both lanes never clears a security fail, because its correctness half would go unread"
		}
		if r.State == "APPROVED" || r.State == "COMMENTED" {
			pass = r.Body
		} else {
			dismissed = " — a pass at head in review state " + strconv.Quote(r.State) + " does not stand; " +
				"only APPROVED or COMMENTED carries a standing pass"
		}
	}
	if pass == "" {
		return "no `Security-Review: pass` from the reviewer at head " + short12(head) + " stands after the last security fail (" + failed + ")" + dismissed
	}
	if why := now.editedAfter(failedAt, failed, "security fail"); why != "" {
		return why
	}
	live, reread := BodyDigest(now.Text), strings.ToLower(forge.SoleMark(pass, rereadDigest, true))
	switch {
	case reread == "":
		return "the standing `Security-Review: pass` does not document a live-API re-read of the PR body — " +
			"it must carry `Body-Reread-Digest: <64-hex>`"
	case reread != live:
		return "the standing pass's `Body-Reread-Digest` (" + reread[:12] + ") is not the digest of the live PR " +
			"body (" + live[:12] + ") — the body it re-read is not the body that is there now"
	case blocked[reread]:
		return "the pass's re-read digest equals the digest a security fail recorded — the body the " +
			"reviewer failed on is the body there now, so there is nothing new to verify"
	}
	return ""
}
