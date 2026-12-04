package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HumanLogin maps the human-name portion of a human:<name> token (lowercase) to a
// GitHub login. The check scans the PR's reviews and comments for that login
// acting — a mapping IS a claim that name=login, so it is trust configuration, not
// inventory.
//
// It SHIPS EMPTY. The map used to be a compiled-in
// single-organisation pair; it is now adopter configuration read from
// ASSAY_HUMAN_LOGIN_MAP, on the same outside-every-ref surface as the trust roster
// (see rosterconfig.go). The documented example is:
//
//	ASSAY_HUMAN_LOGIN_MAP=alice:alice-gh,bob:bob-gh
//
// P1 for this surface: an UNCONFIGURED map keeps meaning MISSING-CORROBORATION —
// an unknown name has no GitHub login to check, so nothing corroborates. It must
// never start PASSING corroboration checks when unset.
//
// There are TWO map-gated consumers, both gate-affecting. They differ in what a
// hit buys, not in whether it buys anything:
//
//	authorizedByVerifiedHuman (registers.go) a hit GRANTS the human authorisation.
//	corroborateStamps    (here)           a hit turns MISSING-CORROBORATION into
//	                                      CORROBORATED, which is an exit-status flip
//	                                      on `--corroborate` (runCorroborate returns 1
//	                                      only when anyMissing).
//
// A THIRD consumer, verifierFloorFailure (attribution.go), also resolves through this
// CURRENT map — a hit is the "confirmed NOW" half of its human-token exemption. The
// floor additionally consults FormerHumanLogin (the former-humans map) for the
// "confirmed HISTORICALLY" half: it clears for current ∪ former and rejects a name
// confirmed by neither. So the floor IS map-widened again (a mapped name clears where
// an unmapped, never-confirmed one fails), which is the tightening back toward main
// that #104's shape-based form had dropped. This function supplies only the current
// half; the former half lives in FormerHumanLogin and is NOT consulted by the two
// identity gates below — a departed human cannot approve today.
//
// An earlier draft called the third "not widening on its own", on the ground that the
// mapped login's APPROVED review or approval comment must still be found on the PR.
// That barrier does not hold when the same actor chooses which login the name maps to:
// any account already carrying an approval-shaped comment on the PR will satisfy it,
// including a shared agent account — precisely the identity `human:<name>`
// corroboration exists to distinguish from a human. Measured: with the stamp
// `human:<name>` and one `lgtm` comment authored by a shared-agent account, no map
// gives MISSING-CORROBORATION and a map pointing `<name>` at that account gives
// CORROBORATED.
//
// All three use a hit only to accept and none consults Configured(), so while an empty
// map is the stricter direction, a NON-EMPTY map is strictly wider — including one
// arriving over the CI transport, which `--corroborate` reaches too (it is not
// `--scan-issues`, so scanClassForMode gives it ClassCI under GITHUB_ACTIONS). That
// residual is stated in full at the head of rosterconfig.go and pinned in all three
// gates by TestCIHumanLoginMapResidualBoundary.
func HumanLogin(name string) (string, bool) {
	login, ok := scanEffectiveConfig().HumanLogins[strings.ToLower(strings.TrimSpace(name))]
	return login, ok
}

// FormerHumanLogin maps the human-name portion of a human:<name> token (lowercase) to
// the GitHub login of a DEPARTED human — one who was a confirmed human at some past
// point but is no longer in the current ASSAY_HUMAN_LOGIN_MAP. It reads the dedicated
// ASSAY_FORMER_HUMAN_LOGIN_MAP roster surface, parsed and bot-shape-validated exactly
// like the current map (see rosterconfig.go).
//
// It exists for ONE consumer: the verifier floor's human-token exemption
// (verifierFloorFailure / runnerClearsFloor, attribution.go), as the "confirmed
// HISTORICALLY" half of confirmedHumanEver. A Verified cell records who signed off
// THEN; when a human leaves and is dropped from the current map, their historical
// stamps must still clear the model-capability floor — but a name that was NEVER a
// confirmed human must NOT. So the floor clears for current ∪ former and rejects
// everything else, and this function supplies the former half.
//
// It is DELIBERATELY NOT consulted by the identity gates. --corroborate
// (corroborateStamps) and the register human-authorisation key
// (authorizedByVerifiedHuman) resolve names through HumanLogin — the CURRENT map —
// ONLY, and still require an APPROVED review / approval comment. "Only confirmed
// humans can approve" is those gates, and a departed human cannot approve today; the
// former map widens the capability floor's leaver carve-out, never the approval
// authority. Like the current map, an UNSET former map is the stricter direction (no
// former human is recognised, so only the current map can clear the floor).
func FormerHumanLogin(name string) (string, bool) {
	login, ok := scanEffectiveConfig().FormerHumanLogins[strings.ToLower(strings.TrimSpace(name))]
	return login, ok
}

// ---- gh PR JSON types (the subset --json reviews,comments returns) ----------------

type ghAuthor struct {
	Login string `json:"login"`
}

type ghReview struct {
	Author      ghAuthor `json:"author"`
	Body        string   `json:"body"`
	State       string   `json:"state"`
	SubmittedAt string   `json:"submittedAt"`
	Id          string   `json:"id"`
	// CommitOID is the commit the review reports having been submitted AGAINST.
	// `gh pr view --json reviews` does not return it; the REST reviews endpoint
	// does, as `commit_id`, and that is the source the model-path auto-flip
	// reads (see autoflip.go). It is therefore EMPTY on everything fetchPRData
	// returns, which is why approvedReviewAt below compares it only when the
	// caller asks for a SHA — a human-stamp corroboration must not start
	// failing because this field is unpopulated on its transport.
	//
	// WHAT THIS FIELD IS NOT. It is not an established staleness signal. A
	// review's `commit_id` has been observed once to disagree with the head
	// named in the review's own body, and a follow-up sweep failed to establish
	// any direction or frequency for that disagreement — see rule 40 in
	// docs/brief-rules.md, which states it at that strength and forbids
	// upgrading it to a direction. So a comparison against this field is a
	// best-effort FILTER, not a proof of currency: an equal SHA does not
	// establish that the approval is current, it only fails to contradict it.
	// Every caller must therefore treat this field as load-bearing in the
	// refusing direction only.
	CommitOID string `json:"-"`
}

// approvedReviewAt returns the first APPROVED review authored by login. When
// atSHA is non-empty the review must ALSO have been submitted against that
// exact commit.
//
// This is the toolkit's ONE approval-checker, shared by both consumers on
// purpose: corroborateStamps (human-stamp corroboration, mm/15) calls it with
// an empty atSHA, and the model-path auto-flip (mm/39) calls it with the PR's
// merged head. A second, parallel implementation of an authorization check is
// how the two drift apart — one gets a fix the other does not, and the looser
// one becomes the way in.
//
// atSHA is compared case-insensitively but NOT by prefix: an abbreviated SHA
// must not satisfy a full one. "no review found" is the only false return, so
// every caller has to treat it as a refusal rather than a maybe.
func approvedReviewAt(reviews []ghReview, login, atSHA string) (ghReview, bool) {
	for _, r := range reviews {
		if !strings.EqualFold(r.Author.Login, login) || r.State != "APPROVED" {
			continue
		}
		if atSHA != "" && !strings.EqualFold(r.CommitOID, atSHA) {
			continue
		}
		return r, true
	}
	return ghReview{}, false
}

type ghComment struct {
	Author    ghAuthor `json:"author"`
	Body      string   `json:"body"`
	CreatedAt string   `json:"createdAt"`
	URL       string   `json:"url"`
}

// ---- approval-phrase matching ----------------------------------------------------

// approvalPhraseRe matches a PR comment that reads as an explicit approval of the
// PR's content — the human's own words authenticating the human:<name> stamp. The
// phrase must appear as a whole word (word boundary on each side) to avoid matching
// inside another word.
//
// WHAT THIS CHECK IS AND IS NOT. hasApprovalPhrase is only ever reached for a
// comment ALREADY AUTHORED BY the GitHub login the stamp's name resolves to
// (corroborateStamps filters on author before calling it). The forgery resistance
// therefore lives in the identity check, not here; this pattern only asks "did
// that human say yes". Widening it trades false REJECTS away without buying a
// forger anything, because a forger cannot author as the human in the first place.
//
// WHY IT WAS WIDENED. The pattern was
// `\b(approve[ds]?|sign[- ]?off)\b`, which does not match `lgtm`. Measured against
// the real corpus — every issue/PR comment authored by an adopting team's human reviewer
// across its repos, 301 comments, harvested 2026-08-02 via
// GET /repos/{repo}/issues/comments:
//
//	lgtm                      58 comments (50 of them the bare word "lgtm")
//	approve* / signoff        11 comments   <- all the old pattern could see
//	looks good                 2 comments
//	ship it / bare "+1"        0 comments
//
// So the shipped check missed ~84% of this human's actual approvals (58 of 69) and
// reported MISSING-CORROBORATION on correctly-signed gates. `lgtm` is a common
// sign-off, not an edge case.
//
// WHAT WAS DELIBERATELY *NOT* ADDED, on the evidence of the same corpus:
//
//   - "go ahead" (2 comments) — one of the two is "please go ahead with explicitly
//     pruning", an INSTRUCTION TO DO WORK, not an approval of a diff. Accepting it
//     would accept a non-approval, so it is out.
//
//   - "blessing" / "i am good with it" (1 each) — the single "blessing" instance is
//     "this has my blessing, ONCE your issues are addressed", a conditional. Too
//     few and too conditional to key a gate on.
//
//   - BARE "looks good" (2 comments, both genuine approvals) — NOT accepted, on
//     purpose. TestApprovalPhraseRe has pinned `"this looks good"` as a
//     non-approval since before this change, and that judgement is sound: "the
//     diagram looks good" or "looks good so far, but" is not an approval of a
//     diff. Only the unambiguous full phrase `looks good to me` is accepted. The
//     two corpus instances stay false rejections; that is 2 of 69, against the 58
//     this change recovers, and it is the direction that cannot admit a
//     non-approval.
//
// `ship it` and a bare `+1` are accepted because the widening asks for them
// and neither can match a non-approval in the forms used here (`+1` only as a
// whole body — see hasApprovalPhrase); both are zero-instance in the corpus, so
// they are requested-not-evidenced and buy nothing today either way.
var approvalPhraseRe = regexp.MustCompile(`(?i)\b(approve[ds]?|sign[- ]?off|lgtm|looks\s+good\s+to\s+me|ship\s+it)\b`)

// bareThumbsUpRe matches a comment whose ENTIRE body is a bare "+1" (with optional
// surrounding whitespace, trailing punctuation, or an emoji). It is deliberately
// not part of approvalPhraseRe: an inline "+1" is far more likely to be a diffstat,
// a version bump, or "+1 line" than an approval, whereas a comment that says
// nothing but "+1" can only be one.
var bareThumbsUpRe = regexp.MustCompile(`^\s*\+1[\s.!👍]*$`)

// acceptedApprovalPhrases is the human-readable form of what the two patterns
// above accept. It is printed by --corroborate whenever a stamp comes back
// MISSING-CORROBORATION, so the tool states its own accepted wording at the moment
// it rejects someone — the widening asked for a documented home for the phrase
// list, and the point of rejection is the one place a reader is guaranteed to look.
var acceptedApprovalPhrases = []string{
	"an APPROVED review (strongest signal — no wording needed)",
	`"lgtm"`,
	`"looks good to me" (a bare "looks good" is NOT enough — say lgtm)`,
	`"approve" / "approved" / "approves"`,
	`"sign-off" / "signoff" / "sign off"`,
	`"ship it"`,
	`a comment whose entire body is "+1"`,
}

// negationPhraseRe matches phrases that negate or condition an approval, making
// the body unreliable as corroboration evidence. A match here means the body
// contains a qualification like "do not approve", "not approved", "needs sign-off
// from X", or "pending approval" — the approval word may be present but the
// CONTEXT negates it. T7: fail-closed — negated text must NOT corroborate.
//
// This is a HEURISTIC BLOCKLIST, not a decision procedure. It catches common
// negated and conditional phrasings but will miss novel or indirect negations.
// hasApprovalPhrase has one caller, --corroborate, a gate wherever a pull_request
// job runs `statusgen --corroborate --pr <pr>` (this repo's own workflows do not
// run it yet); there an unmatched refusal that reads as approval would let a
// self-issued human stamp pass.
// The pattern should keep being tightened toward a broader negation grammar as new
// refusal phrasings are observed.
//
// The negation grammar for the vocabulary the widening ADDED (`lgtm`,
// `ship it`) lives in negationPhraseLGTMRe below, not here — see the comment there
// for why it is a separate pattern and how the one measured conditional-approval
// idiom is carved out of it.
var negationPhraseRe = regexp.MustCompile(`(?i)\b(do\s*n['’]?t\s+approve|not\s+(\w+\s+){0,3}approv(ed?|al)|needs?\s+sign[- ]?off\s+from|pending\s+approval|awaiting\s+approval|requires?\s+approval|without\s+approval|cannot?\s+(\w+\s+){0,2}approv\w*|unable\s+to\s+approve|nack,?\s+approve|never\s+approve|decline\s+(to\s+)?approve|refuse\s+(to\s+)?approve|do(es)?\s*n['’]?t\s+(look|ship)|do\s+not\s+(look\s+good|ship)|not\s+look(ing)?\s+good)\b`)

// lgtmConditionalApprovalRe matches the ONE measured idiom in which the sequence
// "not lgtm" is an APPROVAL rather than a refusal:
//
//	"don't we need to change a hostname or something? if not lgtm"
//
// — i.e. "if not, lgtm". That is the only occurrence of the sequence "not lgtm" in
// the 304-comment human-reviewer corpus (re-harvested 2026-08-02), and it is a genuine
// sign-off. It is neutralised in hasNegationPhrase BEFORE the negation scan runs,
// which is what lets `not lgtm` block a real refusal ("this is not lgtm, please
// fix") without converting this real approval into a false rejection. The
// replacement affects the NEGATION scan only — approvalPhraseRe always sees the
// original body, so the approval still matches.
var lgtmConditionalApprovalRe = regexp.MustCompile(`(?i)\bif\s+not[,:;]?\s+(then[,:]?\s+)?lgtm\b`)

// negationPhraseLGTMRe is the negation grammar for the approval vocabulary
// the widening added. It exists because that widening shipped `lgtm` and
// `ship it` into approvalPhraseRe WITHOUT the refusal forms negationPhraseRe had
// long carried for `approve` — so explicit refusals ("i cannot lgtm this",
// "nack, not lgtm", "non-lgtm") read as sign-offs while the identical shapes on
// the older verb ("i cannot approve this") were correctly refused. That asymmetry
// was the blocking finding on an independent review; this pattern closes it.
//
// It is kept SEPARATE from negationPhraseRe for two reasons: the carve-out above
// applies to this half only, and `lgtm` needs a different filler window from
// `approve` (see the `not` clause below).
//
// MEASURED COST, both directions, against the same corpus that motivated the widening
// (every human-reviewer-authored issue/PR comment across the reviewer's repos,
// 304 comments):
//
//   - 58 comments contain `lgtm`. Exactly TWO of them contain any trigger word
//     used below: "lgtm if you are waiting on a human" (the `waiting` clause
//     requires `lgtm` to come AFTER it, so it does not fire) and the "if not lgtm"
//     idiom (carved out above). Every one of the 58 still corroborates.
//   - `nack`, `non-lgtm`, `un-lgtm` and `ship it` are ZERO-instance in the corpus,
//     so blocking them costs nothing measured and closes a refusal that reads as
//     approval.
//
// The `not` clause deliberately uses a NARROW filler set rather than the
// `(\w+\s+){0,3}` window negationPhraseRe uses for `approve`. `approve` is a verb
// that governs an object, so a wide window between "not" and it stays inside one
// clause; `lgtm` is a bare token routinely APPENDED to a caveat ("not sure but
// lgtm"), where a 3-word window would negate a genuine approval. The asymmetry is
// deliberate and is the fail-open direction only for wording nobody has written.
var negationPhraseLGTMRe = regexp.MustCompile(`(?i)(` + strings.Join([]string{
	// Refusal verbs governing the new vocabulary — the direct analogues of the
	// `cannot approve` / `unable to approve` / `never approve` / `decline to
	// approve` clauses negationPhraseRe already carries for the old verb.
	`\b(?:cannot|can\s+not|can['’]t|could\s*n['’]?t|could\s+not|will\s+not|wo\s*n['’]t|do(?:es|id)?\s+not|do(?:es|id)?\s*n['’]t|unable\s+to|refuse[sd]?(?:\s+to)?|declin(?:e[sd]?|ing)(?:\s+to)?|never)\s+(?:\w+\s+){0,2}(?:lgtm|ship\s+it)\b`,
	// Bare "not" + the new vocabulary, narrow filler (see the note above).
	`\bnot\s+(?:yet\s+|really\s+|quite\s+|entirely\s+|an?\s+|the\s+)?(?:lgtm|ship\s+it)\b`,
	// "nack" is a refusal token in its own right, not only in "nack, approve".
	`\bnack\b`,
	// Negating prefixes. `\b` treats the hyphen as a word boundary, so `\blgtm\b`
	// matches inside `non-lgtm` — the prefix has to be blocked explicitly.
	`\b(?:non|un|anti)-?lgtm\b`,
	`\bno\s+lgtm\b`,
	// Asking FOR approval is not giving it.
	`\b(?:is|are)\s+(?:this|it|that|these|those)\s+(?:\w+\s+){0,2}lgtm\b`,
	`\b(?:can|could|would|will)\s+(?:someone|somebody|anyone|any\s?one|you|we|u|i)\s+(?:please\s+)?(?:\w+\s+){0,2}lgtm\b`,
	`\bplease\s+lgtm\b`,
	`\b(?:pending|awaiting|needs?|requires?|waiting\s+(?:for|on))\s+(?:an?\s+|the\s+)?(?:\w+\s+){0,2}lgtm\b`,
	`\bwithout\s+(?:\w+\s+){0,2}lgtm\b`,
	`\blgtm\s*\?`,
	// "ship it" as a NOUN (a button, a label) rather than an imperative.
	`\b(?:the|a|an|this|that)\s+["'“‘]?ship\s+it\b`,
}, "|") + `)`)

// hasNegationPhrase reports whether body contains a negation or conditional
// phrase that would make an approval-phrase match unreliable. If negation is
// present, the body does NOT corroborate regardless of approvalPhraseRe matches.
func hasNegationPhrase(body string) bool {
	if negationPhraseRe.MatchString(body) {
		return true
	}
	// Neutralise the measured "if not, lgtm" idiom before scanning the added
	// vocabulary, so its `not lgtm` clause blocks refusals without rejecting the
	// one real approval that shares the character sequence.
	return negationPhraseLGTMRe.MatchString(lgtmConditionalApprovalRe.ReplaceAllString(body, " "))
}

// hasApprovalPhrase reports whether body contains an explicit approval phrase as a
// whole word AND contains no negation/conditional phrase that would void it. This
// is the comment-side corroboration path — an APPROVED review is checked
// separately (stronger signal).
func hasApprovalPhrase(body string) bool {
	if hasNegationPhrase(body) {
		return false
	}
	if bareThumbsUpRe.MatchString(body) {
		return true
	}
	return approvalPhraseRe.MatchString(body)
}

// ---- stamp extraction from diff --------------------------------------------------

// humanStampRe matches a human:<name> token — the literal prefix "human:", at a
// TOKEN BOUNDARY, followed by one or more ASCII word characters (the name).
//
// The leading `(?:^|[^0-9A-Za-z_-])` is the whole point. The
// previous pattern was a bare `human:(\w+)`, an UNANCHORED substring match, so
// `superhuman:x` matched as a human stamp with name "x" and `non-human:x` matched
// as name "x". That is a forgeable authorization token: authorizedByVerifiedHuman
// in registers.go gates register field-gutting on this regex, so
// `authorized-by: superhuman:alex` authorized the gut. brieffile.go's
// hasHumanReviewer already got this right (strings.Fields + HasPrefix, and its
// doc comment names `superhuman:x` as the case that must NOT count) — the two
// halves of the same toolkit disagreed about what a human stamp is, and
// brief-33's fixtures side with hasHumanReviewer.
//
// Go's RE2 has no lookbehind, so the boundary is expressed as a consumed leading
// character. That is safe for FindAll: the character consumed by a match is the
// one BEFORE its own "human:", never a separator a later stamp needs, so
// "human:a human:b" still yields both. The hyphen is excluded from the boundary
// class deliberately — `non-human:` and `sub-human:` are not human stamps.
//
// The capture group index is unchanged (m[1] is still the name), so every
// existing call site keeps working.
var humanStampRe = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])human:([0-9A-Za-z_]+)`)

// onBehalfOfAnnotationRe matches the on-behalf-of ATTRIBUTION form — the Runner-cell
// annotation `on-behalf-of human:<who>` and the commit/body trailer
// `On-behalf-of: human:<who>` — so both corroboration lanes can strip it BEFORE
// they look for sign-off vocabulary. It is attribution, never an acceptance / ruling /
// sign-off claim: it records which human an App identity acted FOR, not that the
// human approved anything, so there is nothing on the PR to corroborate and matching
// it as a stamp only reddens every App-authored Evidence row the attribution lint
// REQUIRES to carry it.
//
// TWO PRINCIPAL SPELLINGS, ON PURPOSE — do not "fix" one into the other:
//
//   - on-behalf-of names the principal in the form its TARGET's visibility calls for
//     (docs/on-behalf-of.md; principal.go): the GitHub login (a human map VALUE) on a
//     repo the roster states is private, the neutral name (the human map KEY) on every
//     other target. Either is accepted here only as the principal of an on-behalf-of
//     marker, and only when it is a CONFIGURED login or name
//     (isConfiguredOnBehalfOfPrincipal).
//   - a human:<name> STAMP and a prose citation are NAME-keyed (this file;
//     citationcorroborate.go): the token is the configured NAME, the human map KEY,
//     resolved to a login by HumanLogin.
//
// Fed to the stamp regex, an annotation therefore fails one of two ways — a login as
// an unmapped "name" (the login is a map value, not a key), or a neutral name (or a
// login that happens to equal a name) as an uncorroborated stamp on a PR nobody has
// approved. Neither is
// a forgery; both are the checker reading an attribution as a sign-off. Stripping the
// MARKER (never the login — see stripOnBehalfOf) is the ONLY exemption: every
// human:<name> outside it, and every sign-off the login is then read to have made,
// stays fully gated.
var onBehalfOfAnnotationRe = regexp.MustCompile(`(?i)\bon-behalf-of:?\s+human:([^\s)|]+)`)

// gitHubLoginShapeRe is the GitHub login grammar the on-behalf-of principal is written
// in (the same grammar onBehalfOfPrincipalOf reads back, principal.go): alphanumerics
// joined by SINGLE hyphens, no leading or trailing hyphen, no underscore; the 39-char
// cap is checked alongside. It is the whole-token test the strip applies — a token
// that is not a login is not an on-behalf-of principal and is left for the sign-off
// scans to judge as they always did.
var gitHubLoginShapeRe = regexp.MustCompile(`^[0-9A-Za-z]+(?:-[0-9A-Za-z]+)*$`)

// isConfiguredHumanLogin reports whether token is BOTH login-shaped AND a login the
// adopter's human map declares (a value of ASSAY_HUMAN_LOGIN_MAP, the same anchor
// citedHumanLogin and the attribution lint use). Shape alone is not enough: the
// grammar admits `ada-approved` as a login, and a strip keyed on shape would delete
// the `human:` prefix in front of it and hand the sign-off scans a token neither lane
// recognises. Anchoring on the configured map keeps the exemption to a principal the
// house actually declared — an annotation naming any other token is NOT an
// on-behalf-of the checker trusts, so it stays a fully-gated stamp, exactly as before.
// An empty map exempts nothing (the strict-but-inert direction this file already
// takes for names).
func isConfiguredHumanLogin(token string) bool {
	if token == "" || len(token) > 39 || !gitHubLoginShapeRe.MatchString(token) {
		return false
	}
	for _, l := range scanEffectiveConfig().HumanLogins {
		if strings.EqualFold(l, token) {
			return true
		}
	}
	return false
}

// stripOnBehalfOf removes the on-behalf-of MARKER (`on-behalf-of[:] human:`) from
// every annotation / trailer in s whose principal is a configured human login or
// neutral name (isConfiguredOnBehalfOfPrincipal), and keeps the principal token that
// followed it, so the sign-off scans that follow judge
// only what is left — and still see everything the human WROTE. Stripping the login
// too would hide a real sign-off that follows the trailer: "On-behalf-of: human:ada
// approved the prod flip on #12" must still read as "ada approved …" to the citation
// lane (a reviewer-found case, pinned in both lanes' tests). What remains is a bare
// `<login>`, which is not a human:<name> stamp (the stamp regex needs the `human:`
// prefix) and is a citation only when a sign-off verb follows it.
//
// The principal token runs to the same boundary onBehalfOfPrincipalOf stops at — `)`,
// `|`, whitespace or end of line — and the WHOLE token must pass
// isConfiguredOnBehalfOfPrincipal or the annotation is left untouched: `human:ada-approved` (login-shaped but not a
// declared login) and `human:ada_approved` (not login-shaped) both stay in the text,
// so the stamp lane still records their stamp and gates it (second reviewer finding:
// a wider login class swallowed a hyphen-joined verb and both lanes lost it). RE2 has
// no lookahead, so the decision is made in a replacement func. Length-preserving is
// NOT required: callers re-split cells from the stripped text but record the ORIGINAL
// cell, so the pre-existing byte-identity comparison still sees the real cell.
func stripOnBehalfOf(s string) string {
	return onBehalfOfAnnotationRe.ReplaceAllStringFunc(s, func(m string) string {
		principal := onBehalfOfAnnotationRe.FindStringSubmatch(m)[1]
		if !isConfiguredOnBehalfOfPrincipal(principal) {
			return m
		}
		return principal
	})
}

// withoutOnBehalfOfRelays removes every on-behalf-of relay from s: the marker AND the
// principal it names. The offline human-AUTHORITY readers run it before they look for
// a `human:` token. Those readers are `authorized-by:` (authorizedByVerifiedHuman),
// `parked-by:` (parkAuthorizedByVerifiedHuman, parkIsAuthorizedVocab) and a deploy
// record's `authority:` / `rollback-approver:` (hasHumanAuthority).
//
// It is stripOnBehalfOf's counterpart. The online lanes strip the marker, so a relay
// needs no corroboration there. An authority reader that still read the principal as a
// `human:` token would then let a relay pass BOTH lanes: an App writes
// `authorized-by: on-behalf-of human:<name>` and the human never acts. Attribution
// records which human an App acted for. It is never that human's sign-off, so on an
// authority key it grants nothing.
//
// It removes the relay unconditionally. It does not first ask whether the principal is
// configured, as stripOnBehalfOf does. It uses the same regex, so everything the online
// strip exempts, this removes. A principal the online strip would leave in place is
// removed here as well. The online lane then still gates it as a stamp, and this lane
// no longer counts it as authority. Both effects are fail-closed. A `human:<name>`
// written OUTSIDE a relay is untouched, and it authorizes (and is gated online) exactly
// as before.
func withoutOnBehalfOfRelays(s string) string {
	return onBehalfOfAnnotationRe.ReplaceAllString(s, " ")
}

// isConfiguredOnBehalfOfPrincipal reports whether token is a principal an on-behalf-of
// marker may legitimately name: a configured human LOGIN (isConfiguredHumanLogin — the
// form written on a repo the roster states is private) or a configured neutral NAME (an
// ASSAY_HUMAN_LOGIN_MAP key — the form written on every other target, principal.go's
// onBehalfOfSubject and deskkit's resolver alike). The name half holds the login half's
// two anchors: the whole token must be login-shaped, and it must be a key the adopter
// DECLARED — `ada-approved` and `ada_approved` stay un-stripped whichever map half they
// resemble. An empty map exempts nothing.
func isConfiguredOnBehalfOfPrincipal(token string) bool {
	if isConfiguredHumanLogin(token) {
		return true
	}
	if token == "" || len(token) > 39 || !gitHubLoginShapeRe.MatchString(token) {
		return false
	}
	for name := range scanEffectiveConfig().HumanLogins {
		if strings.EqualFold(name, token) {
			return true
		}
	}
	return false
}

// looseHumanStampRe matches the same boundary-anchored "human:" prefix followed by
// any run of non-space characters. It exists only to find the stamps humanStampRe
// deliberately cannot parse — see confusableStampNames.
var looseHumanStampRe = regexp.MustCompile(`(?:^|[^0-9A-Za-z_-])human:(\S+)`)

// confusableStampNames returns the names of `human:<name>` occurrences whose name
// begins with a NON-ASCII LETTER — a homoglyph/confusable name such as
// `human:іan` (Cyrillic U+0456 "і", visually identical to ASCII "i").
//
// This is the second half of the confusable-name fix. `\w` in RE2 is ASCII-only, so a
// confusable name does not match humanStampRe at all, and the failure mode is
// SILENT: --corroborate reports "no human:<name> stamps found in diff — clean" for
// a diff that, to any human reading it, plainly stamps `human:alex`. Silence on an
// unparseable authorization token is the wrong direction; these are surfaced as
// stamps with an unresolvable name so the run says MISSING-CORROBORATION and exits
// non-zero.
//
// The first-rune-is-a-non-ASCII-letter test is deliberately narrow so that prose
// does not trip it: the docs and error strings in this very repo are full of
// literal `human:<name>` placeholders, and `<` is not a letter, so they are
// ignored exactly as they are today.
func confusableStampNames(s string) []string {
	var out []string
	for _, m := range looseHumanStampRe.FindAllStringSubmatch(s, -1) {
		name := m[1]
		r, _ := utf8.DecodeRuneInString(name)
		if r == utf8.RuneError || r < utf8.RuneSelf || !unicode.IsLetter(r) {
			continue // ASCII (handled by humanStampRe) or not name-shaped at all
		}
		out = append(out, name)
	}
	return out
}

// corroborateExcludedFixturePrefix is the ONE path prefix whose human:<name>
// stamps the corroborate scan deliberately skips. It is the education/08 tutorial
// corpus, which teaches the human:<name> notation itself and therefore uses the
// REAL token for FICTIONAL personas (`human:<name>` for names like alex or sam)
// that can never map to a GitHub login. Corroborating a teaching fixture is a
// category error: it does not
// drive any board or brief, so no forged done-flip can hide behind it.
//
// This exclusion is scoped behind a security-review:
// "A, scoped to the exact tutorial-skeleton path, behind a security-review ... The
// exclusion must be tight (exact path prefix, not 'any testdata') and reviewed,
// since a loose exclusion is an evasion surface."
//
// It is a NAMED CONSTANT, not a magic string in a loop, so the whole exclusion set
// is auditable in one place — this is the deliberately-chosen carve-out the review
// inspects. TWO invariants make it an exclusion and not an evasion surface:
//
//   - It is a PATH check, never a NAME check. alex/sam are not special-cased; a
//     forged `human:<name>` on any file OUTSIDE this prefix still requires corroboration.
//   - The TRAILING SLASH is load-bearing. It is the path boundary: a lookalike
//     sibling like ".../assay-tutorial-skeleton-evil/..." does NOT begin with this
//     prefix (its next character after "skeleton" is "-", not "/"), so the carve-out
//     cannot be widened by a confusable path. Do not drop the slash.
//
// This constant stays a SET OF ONE hardcoded prefix. Its own rule was that a
// second exclusion needs "a fresh human ruling, not an edit to this constant."
//
// GENERALIZATION AUTHORIZED — Ian 2026-09-01 desk walk. That fresh human ruling
// is now recorded: rather than adding a second hardcoded prefix here, the desk
// walk authorized a DECLARED, opt-in mechanism — a corpus excludes itself by
// dropping the fixtureCorpusMarkerName marker at its root (fixturecorpus.go),
// consulted by isExcludedFixturePath IN ADDITION TO this prefix. This prefix is
// KEPT unchanged (the education corpus need not carry a marker). The generalized
// path preserves both invariants above: it is a PATH check, and it is
// DECLARED + FAIL-CLOSED — absent a marker on disk, a subtree is corroborated
// exactly as today. No path-name / testdata / examples heuristic is added.
const corroborateExcludedFixturePrefix = "docs/streams/education/assay-tutorial-skeleton/"

// isExcludedFixturePath reports whether path (repo-relative, resolved against
// root) is a fixture-corpus path whose human:<name> stamps the corroborate scan
// deliberately skips. It is excluded when EITHER:
//
//   - it lies UNDER corroborateExcludedFixturePrefix — the original, hardcoded
//     set-of-one. Because the constant carries its trailing slash, this is a
//     proper path-boundary match: a plain HasPrefix here cannot leak to a
//     "...-skeleton-evil" sibling that merely shares the leading substring; OR
//   - it lies at or under a directory that DECLARES the fixtureCorpusMarkerName
//     marker on disk (isFixtureCorpusPath) — the generalized, opt-in mechanism.
//
// GENERALIZATION AUTHORIZED — Ian 2026-09-01 desk walk. The set-of-one below was
// deliberately closed: its own doc demanded that any second exclusion be "a fresh
// human ruling, not an edit to this constant." That ruling is now recorded — the
// desk walk authorized generalizing the exclusion beyond the education corpus to
// ANY corpus that DECLARES itself a fixture corpus with the marker file, while
// KEEPING the education prefix intact. The two invariants of the original
// carve-out are preserved by the generalized path: it is a PATH check (never a
// NAME check), and it is DECLARED + FAIL-CLOSED (no marker on disk => the subtree
// is corroborated exactly as before). See fixturecorpus.go.
func isExcludedFixturePath(root, path string) bool {
	return strings.HasPrefix(path, corroborateExcludedFixturePrefix) ||
		isFixtureCorpusPath(root, path)
}

// stampRow records where in a stream-board status table a human:<name> stamp was
// found, so the pre-existing exemption (see stampIsPreExisting) can compare the
// stamp's own cell against the SAME brief's row at the PR merge-base. It is
// populated only for a stamp on a recognizable brief status-table row; a stamp in
// a brief's frontmatter, an Evidence table, or any non-board line carries none,
// and such a stamp is never treated as pre-existing (it stays fully gated).
type stampRow struct {
	BriefKey  string // the row's stable brief id (the brief-NN number), matched across a re-render
	CellIndex int    // index of the pipe-delimited cell that carried this stamp
	Cell      string // that cell's raw text, compared byte-for-byte (trimmed) against the base row
	// Header is the NAME of the column this stamp's cell sits in on the BRANCH (e.g.
	// "Reviewed"), read from the branch table's own header row. It is the key the
	// pre-existing exemption resolves the BASE cell by: the brief-v2 migration
	// re-shapes the Briefs table (the Gate column is dropped header-and-cells, columns
	// re-ordered after Reviewed), so the stamp's column sits at a DIFFERENT positional
	// index on the base than on the branch. Locating the base cell by header NAME reads
	// the right column where CellIndex would read the wrong one. It is "" when the
	// branch table's header was not seen in the diff, in which case the exemption falls
	// back to the positional CellIndex (correct whenever the two tables share a shape).
	Header string
}

// stamp describes a single human:<name> occurrence found in a PR diff.
type stamp struct {
	Name      string // the <name> portion (e.g. "alex")
	File      string // the file it appeared in
	Line      string // the full added line (first 120 chars, for context)
	Locations []int  // destination lines of the grouped occurrences

	// Rows lists every brief status-table row this (name,file) stamp was found on
	// (accumulated across the dedup below). It is the input to the pre-existing
	// exemption: a stamp is pre-existing only when EVERY row it appears on is
	// byte-identical to that brief's row at the merge-base, so a genuinely NEW
	// (or edited) row anywhere forces the whole (name,file) stamp to stay gated.
	Rows []stampRow
	// Unresolved is set when ANY occurrence of this (name,file) stamp was NOT a
	// board status-table row — prose, an `authorized-by:` line, an Evidence-table
	// cell, frontmatter. Such an occurrence has no brief-id row and so can never be
	// proven byte-identical to the base; it must fail CLOSED. Because dedup folds a
	// non-board occurrence into the same (name,file) stamp as a board row, this flag
	// is what stops a genuinely NEW, uncorroborated non-board stamp from riding a
	// pre-existing board row's exemption (the all-rows check alone cannot see it,
	// since a non-board occurrence contributes no Row).
	Unresolved bool
	// PreExisting is set by markPreExisting once the base rows are read. When true,
	// the stamp's cell matched the merge-base for every row it appears on — it was
	// authored and corroborated on some earlier PR, so this diff's re-render does
	// not re-gate it. It does NOT fail the run.
	PreExisting bool
}

// ---- brief status-table row parsing (pre-existing exemption) ---------------------

// briefLinkRe extracts the stable brief id from a stream-board row's Brief cell —
// the numeric prefix of the `[title](brief-NN-...md)` link. The number is what
// survives a table RE-RENDER (line numbers shift, titles may be reflowed), so it
// is the row key the pre-existing exemption matches on, never the line position.
var briefLinkRe = regexp.MustCompile(`\]\(brief-([0-9]+)`)

// briefNumRe matches a bare brief number in the leading `#` cell — the fallback
// row key for a status table whose Brief cell carries no markdown link.
var briefNumRe = regexp.MustCompile(`^[0-9]+$`)

// splitTableCells splits a markdown table row on `|`, dropping the leading and
// trailing pipe, and returns the inner cells with their surrounding whitespace
// intact (callers trim when they compare). A line that is not a pipe row yields
// nil. Brief titles and Reviewed cells never contain a literal `|`, so a naive
// split is exact for the rows this scan cares about.
func splitTableCells(line string) []string {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") {
		return nil
	}
	t = strings.TrimSuffix(strings.TrimPrefix(t, "|"), "|")
	return strings.Split(t, "|")
}

// briefRowKey returns the stable brief id of a stream-board status-table row, or
// "" when the line is not such a row. The status table is `| # | Brief | Wave |
// Effort | Status | Verified | Reviewed |` (7 cells); an Evidence table is 4
// cells, so the >=6-cell floor excludes it. The id is the brief-NN number from the
// Brief cell's link when present (immune to renumbering and re-titling), else the
// bare number in the `#` cell.
func briefRowKey(line string) string {
	cells := splitTableCells(line)
	if len(cells) < 6 {
		return ""
	}
	if m := briefLinkRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	if first := strings.TrimSpace(cells[0]); briefNumRe.MatchString(first) {
		return first
	}
	return ""
}

// cellAt returns the cell at index idx of a pipe row (ok=false when the row has
// too few cells — e.g. the base row was re-shaped, in which case the stamp is not
// treated as pre-existing, the fail-closed direction).
func cellAt(line string, idx int) (string, bool) {
	cells := splitTableCells(line)
	if idx < 0 || idx >= len(cells) {
		return "", false
	}
	return cells[idx], true
}

// isDelimiterRow reports whether the cells of a pipe row are a markdown table
// delimiter (`|---|:--:|...`) — every non-empty cell is only dashes, colons and
// spaces. It is how boardHeaderCells tells a real header row from the delimiter
// line that follows it.
func isDelimiterRow(cells []string) bool {
	any := false
	for _, c := range cells {
		t := strings.TrimSpace(c)
		if t == "" {
			continue
		}
		any = true
		if strings.Trim(t, "-: ") != "" {
			return false
		}
	}
	return any
}

// boardHeaderCells returns the raw cells of a stream-board status-table HEADER row
// (`| # | Brief | Wave | Effort | Status | Verified | Reviewed |`), or ok=false
// when the line is not one. The signal is a pipe row that (a) carries at least the
// 6-cell floor a status table has, (b) is NOT itself a brief data row (briefRowKey
// == ""), (c) is NOT the delimiter line, and (d) actually names the `Reviewed`
// column — the column the pre-existing exemption resolves stamps by. Prose,
// Evidence tables (4 cells), and the delimiter row are all excluded, so a false
// positive cannot mis-seed the header used for base-cell resolution.
func boardHeaderCells(line string) ([]string, bool) {
	cells := splitTableCells(line)
	if len(cells) < 6 || briefRowKey(line) != "" || isDelimiterRow(cells) {
		return nil, false
	}
	for _, c := range cells {
		if strings.EqualFold(strings.TrimSpace(c), "Reviewed") {
			return cells, true
		}
	}
	return nil, false
}

// briefHeaderIndex indexes a board file's status-table HEADER row by column name
// (lowercased, trimmed) -> cell index, for the base-side header-name resolution in
// stampIsPreExisting. It returns the FIRST header row found, or nil when the file
// carries none — nil is the signal to fall back to the positional CellIndex.
func briefHeaderIndex(content string) map[string]int {
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if cells, ok := boardHeaderCells(line); ok {
			m := map[string]int{}
			for i, c := range cells {
				m[strings.ToLower(strings.TrimSpace(c))] = i
			}
			return m
		}
	}
	return nil
}

// findStampCell returns the index and raw text of the cell that carries the
// human:<name> stamp for name (lowercased), so the pre-existing check compares the
// stamp's OWN cell — the Reviewed cell in practice, but located by content so a
// stamp recorded in another column is still compared against the right cell.
func findStampCell(cells []string, name string) (int, string, bool) {
	needle := "human:" + name
	for i, c := range cells {
		if strings.Contains(strings.ToLower(c), needle) {
			return i, c, true
		}
	}
	return 0, "", false
}

// briefRowsByKey indexes a board file's content by brief-row key -> full row line,
// for the base-side lookup. Only recognizable status-table rows are indexed.
func briefRowsByKey(content string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if k := briefRowKey(line); k != "" {
			out[k] = line
		}
	}
	return out
}

// briefRowsAtRef reads the board file at repo-relative path as it stood at the
// given git ref (the PR merge-base) and indexes its brief rows by key. It is a
// package var so tests substitute base content without a git fixture. A read
// failure (no git, shallow clone, file absent at the base — i.e. added by this
// branch) yields nil, so NO row matches and nothing is exempted: the fail-closed
// direction, the same one consumerEntriesAtBase chose for the same reason.
// It returns the base table's header→index map alongside the rows so the exemption
// can resolve the stamp's base cell by column NAME (see stampIsPreExisting); the map
// is nil when the base file carries no header row, and both are nil on a read failure.
var briefRowsAtRef = func(root, ref, path string) (map[string]string, map[string]int) {
	if ref == "" {
		return nil, nil
	}
	content, err := exec.Command("git", "-C", root, "show", ref+":"+filepath.ToSlash(path)).Output()
	if err != nil {
		return nil, nil
	}
	return briefRowsByKey(string(content)), briefHeaderIndex(string(content))
}

// prMergeBaseSHA resolves the PR's merge-base commit against the local HEAD (the
// PR head in CI), so `git show <merge-base>:<path>` reads the base version of a
// board file. It reads the PR's base branch name from the API, then resolves the
// merge-base locally. "" on any failure — the stamp lane then exempts nothing
// and the register lane falls back to its fail-closed no-merge-base path.
//
// The base is read ONLY from the fully-qualified remote-tracking ref
// refs/remotes/origin/<base>, never a short name: git resolves a short name
// through refs/tags/ and refs/heads/ before refs/remotes/, so a tag named
// `origin/main` (tag creation needs only write access) or a local branch named
// `main` placed on the PR's own commit would make the merge-base the PR itself,
// and every lane keyed on it would compare the PR with itself. There is no
// bare-name fallback for the same reason — the same rule as remoteMainRef.
//
// Spelling the name in full is not enough on its own: when that exact ref is
// ABSENT, git still expands the full name through refs/, refs/tags/, refs/heads/
// and refs/remotes/, so a ref such as refs/tags/refs/remotes/origin/main on an
// earlier commit of the PR would become the base. mergeBaseExact therefore shows
// the exact ref exists and runs merge-base on its object id; an absent ref is
// unresolvable ("").
func prMergeBaseSHA(root, repo string, pr int) string {
	baseRef := ghPRBaseRefFn(repo, pr)
	if baseRef == "" {
		return ""
	}
	return mergeBaseExact(root, "refs/remotes/origin/"+baseRef)
}

// ghPRBaseRefFn is the forge read of the PR's base branch name — a package seam
// so a test drives the real merge-base resolver against a git fixture.
var ghPRBaseRefFn = ghPRBaseRef

// ghPRBaseRef returns the PR's base branch name (e.g. "main").
func ghPRBaseRef(repo string, pr int) string {
	out, err := forgeCLIRead("graphql", func() *exec.Cmd {
		return ghGuard(exec.Command("gh", "pr", "view", fmt.Sprintf("%d", pr),
			"--repo", repo, "--json", "baseRefName", "-q", ".baseRefName"))
	})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// stampIsPreExisting reports whether a stamp's cell is byte-identical (trimmed) to
// the SAME brief's cell at the merge-base, for EVERY occurrence it was found on. A
// stamp with any Unresolved occurrence (one not on a board status-table row — prose,
// authorized-by:, an Evidence cell, frontmatter), any missing/nil base, no recorded
// board row, a brief absent from the base, or a cell whose text differs (a date or
// name was edited), is NOT pre-existing and stays fully gated.
//
// The Unresolved gate is load-bearing, not belt-and-braces: dedup folds a non-board
// occurrence into the same (name,file) stamp as a board row, and a non-board
// occurrence contributes NO Row, so the all-rows loop below cannot see it. Without
// this fail-closed check a genuinely NEW, uncorroborated non-board stamp would ride
// a pre-existing board row's exemption.
func stampIsPreExisting(s stamp, baseRows map[string]string, baseHeader map[string]int) bool {
	if s.Unresolved || len(s.Rows) == 0 || baseRows == nil {
		return false
	}
	for _, r := range s.Rows {
		if r.BriefKey == "" {
			return false
		}
		baseRow, ok := baseRows[r.BriefKey]
		if !ok {
			return false // brief not present at the base: this branch added the row
		}
		// Locate the base cell. By default this is the branch's positional CellIndex,
		// which is correct whenever base and branch share the table shape. But the
		// brief-v2 migration re-shapes the Briefs table (the Gate column is dropped
		// header-and-cells, columns re-ordered after Reviewed), so the stamp's column
		// sits at a DIFFERENT index on the base — reading the base cell at the branch's
		// index would read the WRONG column and report a byte-identical re-render as
		// MISSING. When the base table carries a header row AND the branch recorded its
		// column's name, resolve the base cell by that NAME instead. Fall back to the
		// positional index ONLY when the base table has no header row (baseHeader nil/
		// empty) or the branch header was not seen — the pre-migration behaviour.
		idx := r.CellIndex
		if len(baseHeader) > 0 && r.Header != "" {
			hi, ok := baseHeader[strings.ToLower(r.Header)]
			if !ok {
				// The branch column is absent from the base header — the base cannot
				// carry this column at all, so a byte-identical re-render cannot be
				// proven. Fail closed.
				return false
			}
			idx = hi
		}
		baseCell, ok := cellAt(baseRow, idx)
		if !ok || strings.TrimSpace(baseCell) != strings.TrimSpace(r.Cell) {
			return false // re-shaped or edited cell — not a byte-identical re-render
		}
	}
	return true
}

// markPreExisting sets PreExisting on each stamp using the pre-read base rows,
// keyed by the stamp's file. Pure (no git/network) so the exemption's semantics
// are table-testable end to end.
func markPreExisting(stamps []stamp, baseRowsByFile map[string]map[string]string, baseHeadersByFile map[string]map[string]int) {
	for i := range stamps {
		stamps[i].PreExisting = stampIsPreExisting(stamps[i], baseRowsByFile[stamps[i].File], baseHeadersByFile[stamps[i].File])
	}
}

// stampsInDiff parses a unified diff and returns every human:<name> stamp found on
// ADDED lines (lines starting with "+" but not "+++"). Each stamp records the name,
// the file it was added to, and the line content for context. Quoted notation is
// not a claim (#1395, corroboratescope.go): the removed side of an embedded patch
// and a line on a surface no stamp reader parses yield no stamp.
//
// root is the checkout root against which a declared fixture-corpus marker is
// resolved (see isExcludedFixturePath / fixturecorpus.go). It is "" when there is
// no checkout to consult, in which case only the hardcoded education prefix
// excludes — the marker mechanism fails closed to "fully scanned".
func stampsInDiff(root, diff string) []stamp {
	return stampsInAddedLines(addedDiffLines(root, diff))
}

func stampsInAddedLines(added []diffAddedLine) []stamp {
	var out []stamp
	// curHeader holds the cells of the most recent board status-table HEADER row seen
	// (as an ADDED line) in the current file — the branch table's own header. A board
	// migration re-emits whole tables, so the re-shaped header lands on an added line
	// right before its data rows; recording it lets each stamp carry its column NAME
	// (stampRow.Header) for base-cell resolution. Reset on every file change.
	var curHeader []string
	curSection := -1
	// The ONE shared walker (corroboratescope.go) yields the added lines: it tracks
	// the file, skips a declared fixture corpus — a stamp there is deliberately NOT
	// corroborated, since the corpus carries human:<name> notation with fictional
	// personas (or captured content) that can never map to a login; this covers the
	// education tutorial-skeleton prefix AND any subtree that DECLARES itself a
	// fixture corpus with the on-disk marker (Ian 2026-09-01 desk walk), a PATH
	// check, so a forged human:<name> OUTSIDE a declared corpus is unaffected — and
	// sets aside the removed side of an embedded patch (#1395).
	for _, al := range added {
		if al.Section != curSection {
			curSection = al.Section
			curHeader = nil
		}
		curFile, content := al.File, al.Content
		// A line on a surface no stamp reader parses (a test source file, a YAML
		// `#` line) quotes the notation; it is not a claim (#1395, stampClaimSurface).
		if ok, _ := stampClaimSurface(curFile, content); !ok {
			continue
		}
		lineCtx := content
		if len(lineCtx) > 120 {
			lineCtx = lineCtx[:120] + "..."
		}
		// Track the branch table's header row so each stamp can carry its column
		// NAME for base-cell resolution (see stampRow.Header). A header line is not a
		// brief data row, so this never shadows the stamp-recording branch below.
		if hcells, ok := boardHeaderCells(content); ok {
			curHeader = hcells
		}
		// When the added line is a recognizable brief status-table row, record
		// where each stamp sits so the pre-existing exemption can compare that
		// exact cell against the same brief's row at the merge-base.
		briefKey := briefRowKey(content)
		var cells []string
		if briefKey != "" {
			cells = splitTableCells(content)
		}
		// Judge only the sign-off half of the line: the on-behalf-of ATTRIBUTION
		// annotation is not a stamp (see onBehalfOfAnnotationRe). Cells are re-split
		// from the stripped text ONLY to locate the stamp's column; the recorded cell
		// is the original, so base-row byte-identity is unaffected.
		scan := stripOnBehalfOf(content)
		var scanCells []string
		if briefKey != "" {
			scanCells = splitTableCells(scan)
		}
		for _, m := range humanStampRe.FindAllStringSubmatch(scan, -1) {
			name := strings.ToLower(m[1])
			s := stamp{
				Name:      name,
				File:      curFile,
				Line:      strings.TrimSpace(lineCtx),
				Locations: []int{al.Number},
			}
			// Resolve this occurrence to a board status-table row. Anything that is
			// NOT a board row (prose, authorized-by:, an Evidence cell, frontmatter)
			// cannot be proven byte-identical to base and marks the whole stamp
			// Unresolved => fail closed, never exempt.
			resolved := false
			if briefKey != "" {
				if idx, cell, ok := findStampCell(scanCells, name); ok {
					if idx < len(cells) {
						cell = cells[idx]
					}
					// Record the branch column's header NAME (e.g. "Reviewed") when the
					// branch table's header was seen, so the base cell can be located by
					// name rather than by an index the migration may have shifted.
					header := ""
					if idx < len(curHeader) {
						header = strings.TrimSpace(curHeader[idx])
					}
					s.Rows = []stampRow{{BriefKey: briefKey, CellIndex: idx, Cell: cell, Header: header}}
					resolved = true
				}
			}
			s.Unresolved = !resolved
			out = append(out, s)
		}
		// A confusable-name stamp is recorded too, under its raw name. It will
		// fail the human-login lookup and report MISSING-CORROBORATION — loud
		// refusal rather than the silent "no stamps — clean" it used to produce.
		for _, name := range confusableStampNames(scan) {
			out = append(out, stamp{
				Name:       strings.ToLower(name),
				File:       curFile,
				Line:       strings.TrimSpace(lineCtx),
				Locations:  []int{al.Number},
				Unresolved: true, // a homoglyph name resolves to no board row — never exempt
			})
		}
	}
	// Deduplicate by (name, file) — multiple human:<name> on the same line or
	// in the same file count as one stamp for that file. Row provenance is
	// ACCUMULATED across the merge (not dropped with the duplicate), so the
	// pre-existing exemption sees every board row this (name,file) appears on and
	// can require them all to be byte-identical to the base.
	seen := map[string]int{}
	var deduped []stamp
	for _, s := range out {
		key := s.Name + "\x00" + s.File
		if idx, ok := seen[key]; ok {
			lines := deduped[idx].Locations
			if n := s.Locations[0]; n != lines[len(lines)-1] {
				deduped[idx].Locations = append(lines, n)
			}
			deduped[idx].Rows = append(deduped[idx].Rows, s.Rows...)
			deduped[idx].Unresolved = deduped[idx].Unresolved || s.Unresolved
			continue
		}
		seen[key] = len(deduped)
		deduped = append(deduped, s)
	}
	return deduped
}

// diffStampClaims prepares the same candidates for offline preview and online corroboration.
// Reading the decision record also catches an unchanged decided-by on an edited record.
func diffStampClaims(added []diffAddedLine, readRecord func(string) decisionRecordStamp) ([]stamp, []decisionRecordStamp) {
	stamps := stampsInAddedLines(added)
	var records []decisionRecordStamp
	for _, file := range decisionRecordsInAddedLines(added) {
		records = append(records, readRecord(file))
	}
	return addDecisionRecordStamps(stamps, records), records
}

func markBaseStampCells(stamps []stamp, readRows func(string) (map[string]string, map[string]int)) {
	rows := map[string]map[string]string{}
	headers := map[string]map[string]int{}
	for _, s := range stamps {
		if s.Unresolved {
			continue
		}
		if _, read := rows[s.File]; !read {
			rows[s.File], headers[s.File] = readRows(s.File)
		}
	}
	markPreExisting(stamps, rows, headers)
}

// ---- verdict types ---------------------------------------------------------------

type verdict int

const (
	verdictCorroborated verdict = iota
	verdictMissing
	verdictNoStamp
	// verdictCitationUncheckable is the three-state middle: the instrument never
	// observed the cited artifact (a transient/auth/rate-limit fetch failure), so
	// it can neither confirm nor deny the citation. It is NOT rounded down to
	// verdictMissing — an absence the check never observed must not be fabricated
	// (clause 4 / clause 8). It does not fail the gate.
	verdictCitationUncheckable
	// verdictPreExisting is a human:<name> stamp whose Reviewed cell is
	// byte-identical to the SAME brief's row at the PR merge-base. The stamp was
	// authored and corroborated on some earlier PR; this diff merely re-renders
	// its row (a board migration re-emits whole tables), so re-gating it against
	// THIS PR's reviews is a category error — its corroboration lives on its own
	// PR, not here. Like a corroborated stamp, it does NOT fail the run.
	verdictPreExisting
)

func (v verdict) String() string {
	switch v {
	case verdictCorroborated:
		return "CORROBORATED"
	case verdictMissing:
		return "MISSING-CORROBORATION"
	case verdictCitationUncheckable:
		return "COULD-NOT-CHECK"
	case verdictPreExisting:
		return "PRE-EXISTING"
	default:
		return ""
	}
}

// ---- PR data retrieval -----------------------------------------------------------

// ghPRFile is one entry of the GitHub "List pull request files" REST API
// (GET /repos/{owner}/{repo}/pulls/{pull_number}/files).
type ghPRFile struct {
	Filename string `json:"filename"`
	Patch    string `json:"patch"`
	// PreviousFilename is set on a rename: the path the file moved FROM. The
	// findings-register transition lane reads both names so a renamed entry is
	// still a touched entry.
	PreviousFilename string `json:"previous_filename,omitempty"`
}

// prFilesToDiff gives each API record an explicit file boundary, even if the
// preceding patch ended inside a hunk. The destination header retains spaces
// in names. Control characters cannot be represented in these literal headers.
func prFilesToDiff(files []ghPRFile) (string, error) {
	var b strings.Builder
	for i, f := range files {
		if f.Filename == "" || strings.IndexFunc(f.Filename, unicode.IsControl) >= 0 {
			return "", fmt.Errorf("PR file %d has an empty filename or a control character in its filename", i+1)
		}
		if strings.IndexFunc(f.PreviousFilename, unicode.IsControl) >= 0 {
			return "", fmt.Errorf("PR file %d has a control character in its previous filename", i+1)
		}
		oldName := f.PreviousFilename
		if oldName == "" {
			oldName = f.Filename
		}
		fmt.Fprintf(&b, "diff --git a/%s b/%s\n+++ b/%s\n", oldName, f.Filename, f.Filename)
		if f.Patch != "" {
			b.WriteString(f.Patch)
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

// fetchPRDiff returns a unified diff of the given repo's PR, reconstructed from
// the paginated "List pull request files" REST API.
func fetchPRDiff(repo string, pr int) (string, error) {
	files, err := fetchPRFiles(repo, pr)
	if err != nil {
		return "", err
	}
	return prFilesToDiff(files)
}

// fetchPRFiles returns the given repo's PR file list from the paginated "List
// pull request files" REST API — the structured form every --corroborate lane
// reads (the diff lanes through prFilesToDiff, the register-transition lane
// through the file names).
func fetchPRFiles(repo string, pr int) ([]ghPRFile, error) {
	// gh pr diff caps at 300 files (HTTP 406 on larger PRs). The paginated
	// "List PR files" API reaches further but still stops at 3000 files with no
	// error, so a caller that decides anything from the ABSENCE of a path must
	// check the listing's completeness (fetchPRChangedFiles) or derive the
	// answer locally — the register-transition lane does both.
	out, err := forgeCLIRead("core", func() *exec.Cmd {
		return ghGuard(exec.Command("gh", "api", "--paginate", "--slurp", fmt.Sprintf("repos/%s/pulls/%d/files", repo, pr)))
	})
	if err != nil {
		return nil, fmt.Errorf("gh api pulls/%d/files: %w", pr, err)
	}
	// --slurp + --paginate yields an array of per-page arrays: [[...],[...]].
	var pages [][]ghPRFile
	if err := json.Unmarshal(out, &pages); err != nil {
		return nil, fmt.Errorf("unmarshal PR %d files: %w", pr, err)
	}
	var files []ghPRFile
	for _, p := range pages {
		files = append(files, p...)
	}
	return files, nil
}

// fetchPRChangedFiles returns the forge's own count of a PR's changed files
// (the REST `pulls/{n}` changed_files field). The "List pull request files"
// listing stops at 3000 entries with no error, so a listing is shown complete
// only when its length equals this count — the same refusal shapeFromListing
// applies to the model-autoflip lane.
func fetchPRChangedFiles(repo string, pr int) (int, error) {
	out, err := forgeCLIRead("core", func() *exec.Cmd {
		return ghGuard(exec.Command("gh", "api", fmt.Sprintf("repos/%s/pulls/%d", repo, pr),
			"--jq", ".changed_files"))
	})
	if err != nil {
		return 0, fmt.Errorf("gh api pulls/%d: %w", pr, err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("PR %d changed_files %q: %w", pr, strings.TrimSpace(string(out)), err)
	}
	return n, nil
}

// ghPRData holds the subset of `gh pr view --json reviews,comments` that this check
// needs.
type ghPRData struct {
	Reviews  []ghReview  `json:"reviews"`
	Comments []ghComment `json:"comments"`
}

// fetchPRData runs `gh pr view <N> --json reviews,comments` for the given repo and
// PR and unmarshals the result.
func fetchPRData(repo string, pr int) (*ghPRData, error) {
	out, err := forgeCLIRead("graphql", func() *exec.Cmd {
		return ghGuard(exec.Command("gh", "pr", "view", fmt.Sprintf("%d", pr), "--repo", repo, "--json", "reviews,comments"))
	})
	if err != nil {
		return nil, fmt.Errorf("gh pr view %d --json reviews,comments: %w", pr, err)
	}
	var data ghPRData
	if err := json.Unmarshal(out, &data); err != nil {
		return nil, fmt.Errorf("unmarshal PR %d data: %w", pr, err)
	}
	return &data, nil
}

// ---- check logic -----------------------------------------------------------------

// corroborateResult is the per-stamp verdict.
type corroborateResult struct {
	Stamp    stamp
	Verdict  verdict
	Evidence string // URL of the corroborating review/comment, or reason for MISSING
	Login    string // resolved GitHub login (empty if unknown name)
}

// corroborateStamps is the testable core: given parsed stamps and pre-fetched PR data,
// it resolves each stamp's name to a GitHub login and checks for corroboration in the
// PR's reviews and comments. Returns one result per stamp.
//
// There are THREE accepted corroboration anchors, checked in order and none
// replacing another:
//
//  1. an APPROVED review by the named human on the PR (strongest signal);
//  2. an explicit approval COMMENT by the named human on the PR;
//  3. a linked, human-CLOSED needs-decision issue carrying this record's per-record
//     decision-gate marker (the sanctioned ratification channel — see
//     decisionGateCorroboration and the house tracker's ruling (Option 1: a linked
//     decision issue closed by the blessed login corroborates)). This third anchor is
//     ADDITIVE: it fires for a stamp on either a brief-<NN>.md brief OR a DR-<slug>.md
//     decision record whose file links such an issue, and it never weakens anchors 1
//     and 2, which are unchanged.
//
// gates carries the pre-fetched decision-issue state for the third anchor, keyed by
// the record file (brief or DR) the stamp was found in; it is empty/nil when only the
// PR anchors are in play (every existing caller and test), so the two PR anchors
// decide exactly as before.
func corroborateStamps(stamps []stamp, data *ghPRData, repo string, pr int, gates decisionGateLinks) []corroborateResult {
	return corroborateStampsRuled(stamps, data, repo, pr, gates, nil)
}

// corroborateStampsRuled is corroborateStamps plus the design-decision RULING-LINK
// lane (decisionruling.go, registers-v1 §7.5). rulings carries one resolved
// outcome per DR record the PR touched, keyed by the record file. For a stamp in
// such a record the ruling lane decides FIRST, whenever it applies
// (rulingOutcome.appliesTo):
//
//   - the placeholder stamp (decisionPlaceholderName) is decided ONLY here — it
//     has no name to resolve, so it is never looked up in the human-login map and
//     never corroborated by a PR anchor; with no resolvable ruling link it is
//     MISSING-CORROBORATION (the unchecked-placeholder hole, closed);
//   - a real-name stamp in a record that carries a ruling link is decided by that
//     link — a present-but-failing link fails closed even if a PR anchor exists,
//     and a passing link corroborates ONLY the name its author resolved to (every
//     other decided-by name is MISSING, wrong-author);
//   - a real-name stamp in a record with NO ruling link falls through to the three
//     anchors below, unchanged.
//
// A nil rulings map (every pre-existing caller) leaves the three anchors deciding
// exactly as before; a placeholder stamp can only originate from the ruling lane's
// own plumbing, and even without an outcome it is refused, never passed.
func corroborateStampsRuled(stamps []stamp, data *ghPRData, repo string, pr int, gates decisionGateLinks, rulings rulingOutcomes) []corroborateResult {
	if len(stamps) == 0 {
		return []corroborateResult{{Verdict: verdictNoStamp}}
	}
	var results []corroborateResult
	for _, s := range stamps {
		if o, ok := rulings[s.File]; (ok && o.appliesTo(s.Name)) || s.Name == decisionPlaceholderName {
			results = append(results, rulingStampResult(s, o))
			continue
		}
		// Pre-existing exemption: a stamp whose cell is byte-identical to the same
		// brief's row at the merge-base was authored and corroborated on an earlier
		// PR. This diff only re-renders its row, so it is reported PRE-EXISTING and
		// does NOT fail the run — never re-gated against THIS PR's reviews. A NEW or
		// EDITED cell never reaches here (markPreExisting left PreExisting false), so
		// it stays fully gated below exactly as before.
		if s.PreExisting {
			results = append(results, corroborateResult{
				Stamp:    s,
				Verdict:  verdictPreExisting,
				Evidence: "Reviewed cell is byte-identical to this brief's row at the PR merge-base — pre-existing stamp, corroborated on its original PR; this diff only re-renders the row",
			})
			continue
		}
		login, known := HumanLogin(s.Name)
		if !known {
			results = append(results, corroborateResult{
				Stamp:    s,
				Verdict:  verdictMissing,
				Login:    "",
				Evidence: fmt.Sprintf("name %q has no mapping in %s — no GitHub login to check", s.Name, scanEnvHumanLoginMap),
			})
			continue
		}

		// Check APPROVED reviews by this login first (stronger signal). No SHA
		// is required here: this path corroborates that the named human ACTED,
		// not that they signed a particular tree.
		if data != nil {
			if r, ok := approvedReviewAt(data.Reviews, login, ""); ok {
				results = append(results, corroborateResult{
					Stamp:    s,
					Verdict:  verdictCorroborated,
					Login:    login,
					Evidence: fmt.Sprintf("APPROVED review by %s: %s", scanShownMapped(login), reviewURL(repo, pr, r)),
				})
				goto nextStamp
			}

			// Check comments by this login containing an explicit approval phrase.
			for _, c := range data.Comments {
				if strings.EqualFold(c.Author.Login, login) && hasApprovalPhrase(c.Body) {
					results = append(results, corroborateResult{
						Stamp:    s,
						Verdict:  verdictCorroborated,
						Login:    login,
						Evidence: fmt.Sprintf("approval comment by %s: %s", scanShownMapped(login), c.URL),
					})
					goto nextStamp
				}
			}
		}

		// Third anchor: a linked, human-closed needs-decision issue carrying this
		// record's per-record decision-gate marker — the sanctioned ratification
		// channel (the house tracker's ruling). A gate:human decision brief OR a
		// DR-<slug>.md decision record whose ruling was recorded by CLOSING its
		// decision-issue (rather than as a PR approval) corroborates through this path.
		// It requires no PR data, so it is checked after — and independently of — the
		// two PR anchors above.
		if ev, ok := decisionGateCorroboration(s, gates); ok {
			results = append(results, corroborateResult{
				Stamp:    s,
				Verdict:  verdictCorroborated,
				Login:    login,
				Evidence: ev,
			})
			goto nextStamp
		}

		// No corroboration found.
		results = append(results, corroborateResult{
			Stamp:    s,
			Verdict:  verdictMissing,
			Login:    login,
			Evidence: fmt.Sprintf("no APPROVED review or explicit approval comment from %s on PR #%d", scanShownMapped(login), pr),
		})
	nextStamp:
	}
	return results
}

// stampResultsFail reports whether any stamp result would fail the run — i.e. it
// is MISSING-CORROBORATION. It is the exit-code condition runCorroborate applies to
// the stamp lane (verdictPreExisting, like verdictCorroborated, does NOT fail).
func stampResultsFail(results []corroborateResult) bool {
	for _, r := range results {
		if r.Verdict == verdictMissing {
			return true
		}
	}
	return false
}

// reviewURL constructs a URL for a review. The gh API does not return a direct
// review URL, so we construct one from the PR and review ID.
func reviewURL(repo string, pr int, r ghReview) string {
	// gh review IDs look like "PRR_kwDOS6FOdM8AAAABFostaA"
	return fmt.Sprintf("https://github.com/%s/pull/%d#pullrequestreview-%s", repo, pr, r.Id)
}

// ---- run entry point -------------------------------------------------------------

// runCorroborate is the entry point for `statusgen --corroborate <pr>`.
// It checks human:<name> stamps in the PR's diff against the PR's reviews and
// comments, printing one verdict line per stamp found. Returns exit code 0
// when all stamps are corroborated, 1 when any stamp is MISSING-CORROBORATION.
//
// Before checking a stamp against this PR, it marks any stamp whose cell is
// byte-identical to the same brief's row at the PR merge-base as PRE-EXISTING
// (markPreExisting): that stamp was authored and corroborated on its own PR, so a
// board migration that re-emits whole tables does not re-gate it here. PRE-EXISTING,
// like CORROBORATED, does not fail the run.
// The forge/git reads runCorroborate makes, as package seams so a test can drive
// the whole command — every lane and the exit code — against a git fixture with no
// network. Production values are the real readers.
var (
	corroborateRepoFn      = repoFromOrigin
	corroborateFilesFn     = fetchPRFiles
	corroborateDataFn      = fetchPRData
	corroborateMergeBaseFn = prMergeBaseSHA
	// corroborateChangedFilesFn reads the forge's own changed-file count, the
	// completeness check for the PR file listing (see fetchPRChangedFiles).
	corroborateChangedFilesFn = fetchPRChangedFiles
)

func runCorroborate(prsArg string) int {
	defer perfPhase("corroborate")()
	if prsArg == "" {
		fmt.Fprintln(os.Stderr, "statusgen: --corroborate requires at least one PR number (comma-separated)")
		return 2
	}

	// Discover the repo from git remote.
	repo := corroborateRepoFn()
	if repo == "" {
		fmt.Fprintln(os.Stderr, "statusgen: cannot determine GitHub repo from git remote origin")
		return 1
	}

	// The stamp scan below honours the same declared fixture-corpus markers the
	// lint does (isExcludedFixturePath -> isFixtureCorpusPath), and no lint runs
	// on this path — so announce them here too. Without this the only visible
	// trace of a skipped subtree would be stamps that never appear in the report.
	emitFixtureCorpusNotices(".", os.Stderr)

	prStrs := strings.Split(prsArg, ",")
	var allResults []corroborateResult
	var allCitationResults []citationResult
	var allQuotedNotices []string
	var allRegisterResults []registerTransitionResult
	var allGateResults []decisionGateResult
	anyMissing := false

	for _, prStr := range prStrs {
		prStr = strings.TrimSpace(prStr)
		if prStr == "" {
			continue
		}
		var pr int
		if _, err := fmt.Sscanf(prStr, "%d", &pr); err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: invalid PR number %q\n", prStr)
			return 2
		}
		// Fetch the PR diff ONCE and reuse it for both the stamp scan and the
		// prose/commit acceptance-citation scan.
		files, err := corroborateFilesFn(repo, pr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: PR #%d: %v\n", pr, err)
			return 1
		}
		diff, err := prFilesToDiff(files)
		if err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: PR #%d: %v\n", pr, err)
			return 1
		}
		// The PR's reviews/comments and its merge-base are read at most once per
		// PR, and only by a lane that needs them.
		var (
			prData    *ghPRData
			prDataErr error
			prDataOK  bool
			mb        string
			mbOK      bool
		)
		getData := func() (*ghPRData, error) {
			if !prDataOK {
				prData, prDataErr = corroborateDataFn(repo, pr)
				prDataOK = true
			}
			return prData, prDataErr
		}
		getMergeBase := func() string {
			if !mbOK {
				mb = corroborateMergeBaseFn(".", repo, pr)
				mbOK = true
			}
			return mb
		}

		// --- human:<name> STAMP corroboration ---
		stamps, recs := diffStampClaims(addedDiffLines(".", diff), func(file string) decisionRecordStamp {
			return loadDecisionRecordStamp(".", file)
		})
		// --- design-decision RULING-LINK lane (registers-v1 §7.5) ---
		// Every DR record this PR adds or edits has its decided-by made visible to
		// the stamp lane (the literal `human:<name>` placeholder included, which
		// humanStampRe cannot see), and its ruling: link — when present — resolved
		// through the forge. Records the PR does not touch are not re-gated.
		var rulings rulingOutcomes
		if len(recs) > 0 {
			rulings = resolveDecisionRulings(rulingForgeClient(), ".", repo, recs, scanEffectiveConfig().HumanLogins)
		}
		if len(stamps) == 0 {
			fmt.Printf("PR #%d: no human:<name> stamps found in diff — clean\n", pr)
		} else {
			data, err := getData()
			if err != nil {
				fmt.Fprintf(os.Stderr, "statusgen: PR #%d: %v\n", pr, err)
				return 1
			}
			// Third corroboration anchor (the house tracker's ruling): pre-fetch the
			// needs-decision issues each brief-file OR DR-<slug>.md-record stamp links,
			// so a gate:human decision brief or a decision record ratified by CLOSING
			// its decision-issue can corroborate even without a PR approval anchor.
			// Empty when no record links such an issue — the two PR anchors then decide
			// exactly as before.
			gates := gatherDecisionGateLinks(".", repo, stamps)
			// Pre-existing exemption: read each touched board file as it stood at
			// the PR merge-base and mark any stamp whose cell is byte-identical to
			// its brief's base row. Such a stamp was corroborated on its ORIGINAL
			// PR; a board migration that re-emits whole tables must not re-gate it
			// here. A merge-base that cannot be resolved (or a base file that cannot
			// be read) exempts nothing — the fail-closed direction.
			markBaseStampCells(stamps, func(file string) (map[string]string, map[string]int) {
				return briefRowsAtRef(".", getMergeBase(), file)
			})
			for _, r := range corroborateStampsRuled(stamps, data, repo, pr, gates, rulings) {
				allResults = append(allResults, r)
				if r.Verdict == verdictMissing {
					anyMissing = true
				}
			}
		}

		// --- findings-register TRANSITION lane (statusgen/06 §B) ---
		// A PR that touches a findings entry has every caution-removing field
		// transition re-derived against its merge-base and corroborated against
		// the humans named in the entry's authorizing keys — including a key that
		// was already on the entry and so adds no diff line for the stamp lane.
		// The lane runs on EVERY PR: whether the PR touches the register is
		// decided from the local tree against the merge-base, not from the
		// forge listing (which truncates silently) — see registerTransitionLane.
		{
			countFn := func() (int, error) { return corroborateChangedFilesFn(repo, pr) }
			rs, err := registerTransitionLane(".", repo, pr, files, getMergeBase(), countFn, getData)
			if err != nil {
				fmt.Fprintf(os.Stderr, "statusgen: PR #%d: %v\n", pr, err)
				return 1
			}
			for i := range rs {
				if rs[i].Rel == "" {
					rs[i].Rel = fmt.Sprintf("PR #%d", pr)
				}
			}
			allRegisterResults = append(allRegisterResults, rs...)
			if registerTransitionsFail(rs) {
				anyMissing = true
			}
		}

		// --- decision-gate hold lane (lifecycle-v1 §4.5) ---
		// Every PR: a gate: human brief this PR moves to implemented/verified/done,
		// relabels, or drops needs its recorded ruling: link to resolve to a mapped
		// human's unedited comment on its decision issue, naming the brief. Judged
		// against the PR merge-base; an unresolvable base fails closed when the PR
		// touches the board (decisionGatePRLane).
		{
			countFn := func() (int, error) { return corroborateChangedFilesFn(repo, pr) }
			gs := decisionGatePRLane(".", repo, files, getMergeBase(), countFn)
			for i := range gs {
				gs[i].Board = fmt.Sprintf("PR #%d: %s", pr, gs[i].Board)
			}
			allGateResults = append(allGateResults, gs...)
			if decisionGateRefused(gs) {
				anyMissing = true
			}
		}

		// --- quoted notation set aside as NOT-A-CLAIM (#1395) — announced, never silent ---
		allQuotedNotices = append(allQuotedNotices, quotedClaimNotices(".", diff)...)

		// --- human-acceptance / human-ruling CITATION corroboration ---
		for _, r := range checkCitationCorroboration(".", repo, diff, pr) {
			allCitationResults = append(allCitationResults, r)
			if r.Verdict == verdictMissing {
				anyMissing = true
			}
		}
	}

	// Honest-scope header (the brief requires this).
	fmt.Println("# human-stamp corroboration")
	fmt.Println("# Scope: verifies the named human ACTED on the PR (APPROVED review")
	fmt.Println("# or explicit approval comment from their own GitHub account).")
	fmt.Println("# Cannot verify they actually executed a deferred live check —")
	fmt.Println("# that remains what the sign-off MEANS.")
	fmt.Println("# A design-decision record (docs/streams/decisions/DR-*.md) this PR adds or")
	fmt.Println("# edits is also gated on its decided-by: a ruling: link must resolve to a")
	fmt.Println("# mapped human's comment on the record's decision issue, and a placeholder")
	fmt.Println("# decided-by with no such link is MISSING (registers-v1 §7.5).")
	fmt.Println()

	for _, r := range allResults {
		label := fmt.Sprintf("%s/brief-%s", r.Stamp.Name, "") // fallback
		if r.Stamp.File != "" {
			label = r.Stamp.File
		}
		switch r.Verdict {
		case verdictCorroborated:
			fmt.Printf("human:%s in %s CORROBORATED — %s\n", r.Stamp.Name, label, r.Evidence)
		case verdictPreExisting:
			fmt.Printf("human:%s in %s PRE-EXISTING — %s\n", r.Stamp.Name, label, r.Evidence)
		case verdictMissing:
			fmt.Printf("human:%s in %s MISSING-CORROBORATION — %s\n", r.Stamp.Name, label, r.Evidence)
		}
	}

	if len(allResults) == 0 {
		fmt.Println("(no stamps found across all PRs)")
	}

	// State the accepted wording at the point of rejection.
	// A MISSING-CORROBORATION line is most often a WORDING miss, not a missing
	// human, and a reader who cannot see the phrase list re-asks the human to
	// re-sign in different words.
	if anyMissing {
		fmt.Println()
		fmt.Println("# A comment from the named human corroborates when it is any of:")
		for _, p := range acceptedApprovalPhrases {
			fmt.Printf("#   - %s\n", p)
		}
		fmt.Println("# (a negation or conditional in the same comment voids it — a refusal")
		fmt.Println("#  such as \"not lgtm\" / \"cannot lgtm\" / \"nack\" / \"non-lgtm\", or a REQUEST")
		fmt.Println("#  for approval such as \"is this lgtm?\" / \"please lgtm\", is not a sign-off)")
	}

	// --- findings-register transition section (statusgen/06 §B) ---
	if len(allRegisterResults) > 0 {
		fmt.Println()
		fmt.Println("# findings-register transitions")
		fmt.Println("# Scope: every caution-removing move of a finding's resolved/affects/ack/")
		fmt.Println("# parked-until since the PR merge-base needs a human named in the entry's")
		fmt.Println("# authorizing key (authorized-by; for a park, parked-by only) to have")
		fmt.Println("# ACTED on this PR — whether or not this PR wrote that key. A park set or")
		fmt.Printf("# extended more than %d days past its commit is MISSING whoever approved it.\n", parkHorizonDays)
		fmt.Println()
		for _, r := range allRegisterResults {
			fmt.Println(registerReportLine(r))
		}
	}

	// --- decision-gate hold section (lifecycle-v1 §4.5) ---
	if len(allGateResults) > 0 {
		fmt.Println()
		printDecisionGateReport(allGateResults)
	}

	// --- acceptance/ruling CITATION section ---
	// A separate lane from the stamp report above: it reads FREE-PROSE and
	// commit-message claims that a named human accepted/ruled on something, and
	// requires an artifact by that human on the CITED issue/PR.
	if len(allCitationResults) > 0 {
		fmt.Println()
		fmt.Println("# human-acceptance / human-ruling citations")
		fmt.Println("# Scope: a claim in tracked prose or a commit message that a configured")
		fmt.Println("# human ACCEPTED or RULED ON something must be backed by a comment or")
		fmt.Println("# review authored by that human on the cited issue/PR (>=1 hit). An")
		fmt.Println("# unlinked claim, or one with no such artifact, is fabricated authority.")
		fmt.Println()
		for _, r := range allCitationResults {
			switch r.Verdict {
			case verdictCorroborated:
				fmt.Printf("citation of %s in %s CORROBORATED — %s\n",
					r.Citation.Name, r.Citation.Source, r.Evidence)
			case verdictMissing:
				fmt.Printf("citation of %s in %s MISSING-CORROBORATION — %s\n",
					r.Citation.Name, r.Citation.Source, r.Evidence)
			case verdictCitationUncheckable:
				// Surfaced, never a gate failure: the cited artifact could not be
				// read, so the check neither corroborates nor condemns the citation.
				fmt.Printf("citation of %s in %s COULD-NOT-CHECK — %s\n",
					r.Citation.Name, r.Citation.Source, r.Evidence)
			}
		}
	}

	// --- quoted-notation section (#1395) ---
	// Lines --corroborate did not read as claims: the removed side of a diff
	// embedded in a committed patch, program source, and YAML comment lines. Each
	// stamp or citation such a line would have produced is listed so the skip is
	// reviewable; none of them affects the exit code.
	if len(allQuotedNotices) > 0 {
		fmt.Println()
		fmt.Println("# quoted notation — NOT read as a claim (no verdict, listed for review)")
		for _, n := range allQuotedNotices {
			fmt.Println(n)
		}
	}

	if anyMissing {
		return 1
	}
	return 0
}

// repoFromOrigin returns the "owner/repo" portion of the git remote origin URL.
func repoFromOrigin() string {
	return repoFromOriginAt("")
}

// repoFromOriginAt is repoFromOrigin for the checkout at root ("" = the current
// directory).
func repoFromOriginAt(root string) string {
	args := []string{"remote", "get-url", "origin"}
	if root != "" {
		args = append([]string{"-C", root}, args...)
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(string(out))
	// SSH: git@<host>:<owner>/<repo>.git
	if strings.Contains(url, "@") && strings.Contains(url, ":") {
		_, after, _ := strings.Cut(url, ":")
		return strings.TrimSuffix(after, ".git")
	}
	// HTTPS: https://<host>/<owner>/<repo>.git
	if strings.HasPrefix(url, "https://") {
		rest := strings.TrimPrefix(url, "https://")
		_, after, _ := strings.Cut(rest, "/")
		return strings.TrimSuffix(after, ".git")
	}
	return ""
}
