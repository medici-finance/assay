package main

import (
	"github.com/medici-finance/assay/statusgen/briefdoc"

	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// verifyRepoSlug is the GitHub owner/repo the rendered issue bodies link into —
// the adopter's HOME repo, read from the roster (ASSAY_HOME_REPO) rather than
// compiled in. It used to be a constant naming ONE organisation; externalising it
// is what lets statusgen ship clean of hard-coded org
// slugs while --verify-issues stays fully offline: the roster is read from the
// config home / CI transport, never from a git-remote or the network. Unset
// yields "" — the rendered brief link degrades to a repo-relative path rather
// than an absolute github.com URL, which is harmless (the body is still emitted).
func verifyRepoSlug() string { return scanEffectiveConfig().HomeRepo }

// verifyReviewer is the human sign-off token stamped into the Reviewed cell by
// --close-verify. The date is appended at run time via time.Now().
const verifyReviewer = "human:reviewer"

// verifyIssue is one emitted element of the --verify-issues JSON array — a
// self-contained GitHub issue payload for a brief awaiting human:<name>'s human
// sign-off (verified → done gate). The workflow feeds title/labels/body
// straight to `gh issue create`; marker is the idempotency key.
type verifyIssue struct {
	Card   gateCard `json:"card"`
	Brief  string   `json:"brief"`
	Title  string   `json:"title"`
	Labels []string `json:"labels"`
	Marker string   `json:"marker"`
	Body   string   `json:"body"`
	// AdjudicationRoute marks an ordinary card whose close would refuse on
	// the full hold scan (closeVerifyHeldRefusal). Such a brief is accepted
	// only through the source-bound adjudication route, so a workflow that
	// carries that route files no ordinary card for it, leaving the gate
	// marker free for the adjudicated card. It is a routing hint: it grants
	// nothing, and the ordinary close keeps its full scan.
	AdjudicationRoute bool `json:"adjudicationRoute,omitempty"`
}

// verifyMarkerRe matches a hidden idempotency marker in an issue body (or a
// bare marker line). Tolerant of raw issue bodies so the workflow can pipe
// `gh issue list --json body` output straight in.
var verifyMarkerRe = regexp.MustCompile(`<!-- verify-gate: [^>]*? -->`)

// normalizeBriefKey collapses either brief-key form to the canonical
// <stream>/<NN> identity used for verify-gate card idempotency and close-back.
//
// A brief-v1 key is already <stream>/<NN>; a brief-v2 key is the fully-qualified
// <cell>:<repo>:<stream>:<NN> (parseBriefV2ID). Both name the SAME brief within a
// single tree — one repo's issue set — so the flag-day v1→v2 migration must not
// re-file a card that already exists in the other form. This reduces the v2 form
// to its trailing <stream>/<NN>; any other shape (a bare <stream>/<NN>, or a
// malformed id) is returned unchanged so it fails downstream on its own terms
// rather than being silently rewritten here. Rendering the marker in this
// canonical form (rather than the colon form) keeps a NEW card matching every
// pre-migration card, and keeps the extracted id inside the brief-name grammar
// (<stream>/<NN>) the close side already speaks.
//
// It DROPS the repo alias unresolved, so it is a read-side identity only (the marker and the
// consumers filter). A path that acts on the ref — the done-close — resolves it through the
// alias registry with resolveLocalBriefRef instead (#1239); topology_guard_test.go pins that.
func normalizeBriefKey(key string) string {
	key = strings.TrimSpace(key)
	if _, _, stream, num, ok := parseBriefV2ID(key); ok {
		return stream + "/" + num
	}
	return key
}

// verifyMarker renders the hidden per-brief marker. It is the first line of the
// issue body (idempotency) and the close-back mapping key. The brief key is
// normalized to the canonical <stream>/<NN> form so a brief-v2 (colon) key and a
// brief-v1 (slash) key produce ONE marker — the render half of the two-forms-
// one-identity contract (loadExistingMarkers is the match half).
func verifyMarker(brief string) string {
	return "<!-- verify-gate: " + normalizeBriefKey(brief) + " -->"
}

// normalizeMarker reduces a full `<!-- verify-gate: KEY -->` marker to its
// canonical form by normalizing KEY. loadExistingMarkers routes every extracted
// marker through it so a legacy <stream>/<NN> card and a brief-v2
// <cell>:<repo>:<stream>:<NN> card land on the SAME set key — the same canonical
// form verifyMarker renders — and thus compare equal.
func normalizeMarker(marker string) string {
	inner := strings.TrimSpace(marker)
	inner = strings.TrimPrefix(inner, "<!-- verify-gate:")
	inner = strings.TrimSuffix(inner, "-->")
	return verifyMarker(strings.TrimSpace(inner))
}

// gateReasons returns the risk keys answered "yes" (why the brief is
// gate: human), in the canonical key order for deterministic output.
func gateReasons(risk map[string]string) []string {
	var out []string
	for _, k := range canonicalRiskKeys {
		if risk[k] == "yes" {
			out = append(out, k)
		}
	}
	return out
}

// anyRiskYes reports whether any risk key in the brief's risk block is "yes".
func anyRiskYes(risk map[string]string) bool {
	for _, v := range risk {
		if v == "yes" {
			return true
		}
	}
	return false
}

// findRow returns the README brief-table row for a given brief number in a
// stream, or nil if absent.
func findRow(s *Stream, num string) *Brief {
	for i := range s.Briefs {
		if s.Briefs[i].Num == num {
			return &s.Briefs[i]
		}
	}
	return nil
}

// loadExistingMarkers reads the --existing-markers file and returns the set of
// verify-gate markers already present in existing issues. A missing/empty path
// or a non-existent file yields an empty set (nothing exists yet). It extracts
// every `<!-- verify-gate: … -->` occurrence, so it accepts either one marker
// per line OR raw issue bodies.
//
// Every extracted marker is routed through normalizeMarker so a card carrying a
// brief-v2 <cell>:<repo>:<stream>:<NN> key and a card carrying the legacy
// <stream>/<NN> key collapse to ONE set entry — the same canonical form
// verifyMarker renders. Without this, the flag-day v1→v2 migration re-filed a
// duplicate card for every already-carded brief (issue #804): the render key
// changed form, the exact-string match missed, and the open side re-emitted.
func loadExistingMarkers(path string) (map[string]bool, error) {
	set := map[string]bool{}
	if path == "" {
		return set, nil
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return set, nil
	}
	if err != nil {
		return nil, err
	}
	for _, m := range verifyMarkerRe.FindAllString(string(raw), -1) {
		set[normalizeMarker(m)] = true
	}
	return set, nil
}

// briefBody re-reads a brief file and returns its body (frontmatter stripped).
// Used to lift the Verify section and PR links for the issue body; parseBriefFile
// only retains the Evidence section, so this reads the file once more rather than
// widening that struct.
func briefBody(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if first, _, _ := strings.Cut(content, "\n"); strings.TrimSpace(first) == "---" {
		if _, b, err := splitFrontmatter(content); err == nil {
			return b
		}
	}
	return content
}

// extractSectionByPrefix returns the lines between the first `## <prefix>…`
// heading and the next `## ` heading (or EOF). Unlike extractEvidence (which
// requires an exact heading), this matches a decorated heading such as
// `## Verify (executable — no prose-only DoD items)` via its prefix.
func extractSectionByPrefix(body, prefix string) string { return briefdoc.Section(body, prefix, true) }

// verifyVerdictBoldRe is the ratified regex for a BOLD VERIFY verdict marker:
// `**VERIFY: PASS**` or `**VERIFY: FAIL**`, with
// arbitrary prose between the verdict token and the closing `**` —
// `**VERIFY: PASS (4/4 offline-runnable rows)**`, `**VERIFY: PASS — all 6
// rows green.**` — but the verdict token itself is anchored to PASS|FAIL:
// `**VERIFY: BLOCKED (human-gate)**` and any other spelling never match,
// whatever prose surrounds it. Card and flip tooling (hasVerifyPass below,
// and autoflip.go's decideModelFlip) both gate on THIS regex, never a looser
// substring test — one wording, quoted, not two that can drift apart. Named
// distinctly from verifyMarkerRe above, which matches a different thing (the
// hidden `<!-- verify-gate: … -->` idempotency marker in an ISSUE body).
var verifyVerdictBoldRe = regexp.MustCompile(`\*\*VERIFY: (PASS|FAIL)\b[^*]*\*\*`)

// hasVerifyPass reports whether evidence contains a bold **VERIFY: PASS...**
// marker indicating a model verifier has run and passed the brief's Verify
// table.
//
// DELIBERATELY STRICT, and deliberately NOT the same test as
// lastVerifyVerdict below. This one is a GATE: it decides whether a gate:human
// brief at `implemented` may advance to a human sign-off and whether a verify
// issue is emitted. A gate must fail CLOSED — an Evidence body whose
// pass is written in some looser form is refused, and the fix is to write the
// canonical marker, not to loosen the gate. The two live side by side so the
// asymmetry is visible rather than discovered.
func hasVerifyPass(evidence string) bool {
	for _, m := range verifyVerdictBoldRe.FindAllStringSubmatch(evidence, -1) {
		if m[1] == "PASS" {
			return true
		}
	}
	return false
}

// verifyVerdictRe matches a VERIFY verdict marker anywhere in a line of an
// Evidence body. The marker is written in many surface forms in practice —
// `**VERIFY: PASS**`, `**Non-implementer verifier run — VERIFY: PASS** · …`,
// `**VERIFY: PASS — all 6 rows green.**`, `### … — VERIFY: FAIL (…)`,
// `VERIFY:FAIL` — so the emphasis and surrounding prose are not part of the
// test; the verdict token is. It is briefdoc's: the one verdict reader the
// board and the verify planner share (docs/verifyloop-evidence-verdict.md).
var verifyVerdictRe = briefdoc.PassFailVerdictRe

// verifyVerdict is the outcome of the LAST verdict recorded in an Evidence
// body: "pass", "fail", or "" when none was recorded.
const (
	verdictNone = string(briefdoc.VerdictNone)
	verdictPass = string(briefdoc.VerdictPass)
	verdictFail = string(briefdoc.VerdictFail)
)

// lastVerifyVerdict returns the LAST verdict recorded in an Evidence body:
// briefdoc.LastVerdict read as PASS/FAIL only.
//
// LAST WRITER WINS, not "any occurrence ever". Evidence sections ACCUMULATE:
// a brief that failed, was reworked and then passed carries both markers, and
// the only honest reading of the record is the most recent verdict. A bare
// `strings.Contains(evidence, "VERIFY: FAIL")` pins such a brief in rework
// forever — live instance at the time of writing: three 2026-07-16/17 FAIL records followed by the 2026-07-20 PASS
// that promoted it.
//
// Three contexts are stripped before the scan because a marker inside them is
// a QUOTATION, not a verdict: fenced code blocks, blockquote lines, and
// struck-through (`~~…~~`) spans.
//
// KNOWN LIMIT, stated rather than papered over: a verdict token embedded in
// ordinary prose ("no VERIFY: FAIL was observed") still reads as a verdict.
// Distinguishing that needs structure the Evidence convention does not carry.
// This function classifies a BOARD SEGMENT — a wrong answer misfiles a row,
// it does not let anything through a gate (that is hasVerifyPass, above, which
// stays strict). `VERIFY: PARTIAL` and `VERIFY: BLOCKED` are deliberately
// neither here: they leave the verdict unchanged rather than inventing another
// segment. The planner reads BLOCKED through the same walker.
func lastVerifyVerdict(evidence string) string {
	return string(briefdoc.LastVerdict(evidence, false))
}

// walkVerdictLines visits every Evidence line lastVerifyVerdict reads, in
// order: fenced code blocks and blockquote lines skipped, struck-through spans
// removed. v is the line's last PASS/FAIL token, or verdictNone. It is
// briefdoc.WalkVerdictLines projected onto PASS/FAIL, so a reader that needs
// WHERE the live verdict sits (the awaiting board's livePassDate) applies the
// same quotation rules as the verdict itself.
func walkVerdictLines(evidence string, visit func(line, v string)) {
	briefdoc.WalkVerdictLines(evidence, func(line string, tokens []briefdoc.Verdict) {
		visit(line, string(briefdoc.LastPassFail(tokens)))
	})
}

// strikethroughRe matches a struck-through span — a retracted or superseded
// record, never a live verdict.
var strikethroughRe = briefdoc.StrikethroughRe

// heldOrCouldNotCheckRe matches a per-row "HELD" or "could-not-check"
// disposition an Evidence row can carry — a verifier saying "this row is not
// actually settled" even while the brief's Evidence also carries an overall
// **VERIFY: PASS** marker.
var heldOrCouldNotCheckRe = regexp.MustCompile(`(?i)\b(HELD|could-not-check)\b`)

// heldOrCouldNotCheckRe is a bare word-boundary match: on its own it cannot
// tell "this row IS held" from "this row is NOT held" or "there are ZERO held
// rows", because all three contain the marker word. Clean, fully-passing
// Evidence routinely says the latter two — "VERIFY: PASS ... no
// could-not-check", "summary: 0 HELD, 7 PASS" — and refusing it is a false
// positive. heldOccurrenceNegated below excuses exactly those shapes.
//
// It is a narrowing of a flip-refusal control, so every rule in it is written
// to FAIL CLOSED: a wrongly excused occurrence is a false NEGATIVE — a PASS
// proceeding over a genuinely held row — which is worse for a refusal gate
// than the false positive it fixes. A cue word or a "0" directly in front of
// the marker is therefore NOT enough on its own; what sits in front of the
// cue, and what follows the marker, must also read as a count or a negation.
// What may precede a cue is an ALLOWLIST, so anything not on it — including
// punctuation or characters nobody thought of — refuses.
//
// "The text before the cue" is read with trailing whitespace (any Unicode
// space, so a non-breaking space cannot hide a "?") and trailing markdown
// emphasis ("*", "_") trimmed, so a bold label reads like a plain one:
// "**row 3 green:** no HELD" is judged as "row 3 green: no HELD".
//
//   - Word cue: "no", "not" or "zero", then only ASCII whitespace, then the
//     marker. It excuses only when the text before the cue is empty (line
//     start) or a bare list marker ("- ", "1. "); ends in a count label and
//     its colon (heldCountLabelRe: "summary: no could-not-check"); ends in a
//     clause break — ",", ";", ".", "(", an em/en dash or "→" ("all rows
//     ran — no could-not-check"); or ends in one of a few linking words
//     (heldCuePrevWordRe: "row 3 is not HELD", "with zero could-not-check").
//     Everything else refuses: a question ("available? no HELD"), a field or
//     table-cell value ("runner=no HELD", "| no HELD |", "row 3 green: no
//     HELD", "row 3: not HELD"), a closing parenthesis ("(runner up) no
//     HELD"), a hyphen ("row 3 green - no HELD", "non-zero could-not-check"),
//     struck text, and any other word — so an exit status spelled out
//     ("rc zero HELD", "row 3 exit zero HELD") is not a negation.
//   - Zero cue: a standalone "0", then only ASCII whitespace, then the marker.
//     It excuses only in a COUNT position: at the start of the line or after
//     a bare list marker, right after a count label and its colon ("summary:
//     0 HELD"), or right after ", " / "; " that closes another count item
//     whose noun is a verdict count (heldCountItemRe: "7 PASS, 0 HELD", "5/5
//     rows, 0 HELD"), or a ratio item that passed every row or check it
//     counts (heldCountRatioRe: "2 of 2 required rows passed; 0
//     could-not-check", never "1 of 2 rows passed;"). An exit code ("exit 0", "exit: 0", "rc: 0", "exit codes:
//     1, 0", "row 3 exit, 0"), a row label ("row 0"), a decimal or version
//     ("2.0", "v1.0") or a parenthesis ("(0 HELD)") is not a count position
//     and never excuses.
//   - Hold reason: an occurrence followed by a hold reason — after any run of
//     whitespace, emphasis, ",", ";", ":", ".", "(", ")", "→" or dash
//     (heldReasonAfterRe: "HELD pending runner", "HELD, pending runner",
//     "HELD (awaiting runner)", "HELD — until …", "HELD. pending runner",
//     "HELD → pending runner", "HELD) pending runner") — or by a colon that
//     opens a value ("0 HELD: human read owed") is refused even behind a
//     valid cue: a negated or zero count that also gives a reason for holding
//     contradicts itself. A reason word that opens the next sentence ("0 HELD.
//     For the record, …") therefore refuses too — the fail-closed side.
//   - Struck text: a struck-through span (`~~…~~`) removed between a cue and
//     its marker, or right before the cue, is replaced by a sentinel for this
//     check, so struck text can never join a cue to a marker ("not ~~yet
//     green, still~~ HELD") or stand in for what precedes a cue ("row 3
//     ~~ok~~ no HELD") — the sentinel is on no allowlist.
//
// Checked per OCCURRENCE (on the text immediately around it, not anywhere on
// the line), so a negated or zero-counted mention never excuses a different,
// genuine occurrence elsewhere on the same line or another line. Each
// physical line is judged on its own: a hard-wrapped line that happens to
// begin "0 HELD" reads as a line-start count. Between cue and marker matching
// is ASCII: a Unicode lookalike, a non-breaking space or markup there ("no
// **HELD**") does not match and so refuses.
//
// Stated residuals: a clause break or linking word before the cue excuses
// whatever precedes it, so "runner available — no HELD" and "row 3 exit, no
// HELD" read as negations, exactly as "all rows ran — no could-not-check"
// must; and a hold reason that uses none of heldReasonAfterRe's words ("0
// HELD — runner offline") is not detected, because a free-text note after a
// clean count ("0 HELD — live cluster access was available") has the same
// shape.
var (
	heldWordCueRe = regexp.MustCompile(`(?i)\b(?:no|not|zero)[ \t]+$`)
	heldZeroCueRe = regexp.MustCompile(`\b0[ \t]+$`)
	// heldCountLabelRe is a count/summary label closed by a colon, as the
	// text before a cue ends. Deliberately a short allowlist: an exit,
	// status or result label is NOT a count label.
	heldCountLabelRe = regexp.MustCompile(`(?i)\b(?:summary|totals?|counts?|tally):$`)
	// heldListMarkerRe is a bare list marker with nothing before it.
	heldListMarkerRe = regexp.MustCompile(`^(?:[-+*]|\d+[.)])$`)
	// heldCountItemRe is a prior count item closed by "," or ";" ("7 PASS,",
	// "5/5 rows,"). The noun is a short allowlist of verdict counts, so a
	// number followed by an arbitrary word ("row 3 exit,") is not a count.
	heldCountItemRe = regexp.MustCompile(`(?i)\b\d+[ \t]+(?:pass(?:ed|es)?|fail(?:ed|s|ures?)?|held|could-not-check|checked-clean|checked-failed|unrun|skip(?:ped|s)?|rows?|checks?)[,;]$`)
	// heldCountRatioRe is a prior count item that passed every row or check
	// it counts, closed by "," or ";" ("2 of 2 required rows passed;",
	// #4294): at most one qualifier word before the noun, and both counts the
	// same and above zero (heldDetailCounts), so "1 of 2 rows passed;" is not
	// a count position.
	heldCountRatioRe = regexp.MustCompile(`(?i)\b(\d+)[ \t]+of[ \t]+(\d+)[ \t]+(?:[a-z]+[ \t]+)?(?:rows?|checks?)[ \t]+(?:pass(?:ed)?|ran|green)[,;]$`)
	// heldCuePrevWordRe is a linking word allowed directly before a word cue.
	heldCuePrevWordRe = regexp.MustCompile(`(?i)\b(?:is|are|was|were|has|have|had|with|and|but|otherwise|means)$`)
	// heldReasonAfterRe is a hold reason after the marker, past any run of
	// whitespace, emphasis, ",", ";", ":", ".", "(", ")", "→" or dash. The
	// word may end at "_" as well as a word boundary, so "_pending_" counts.
	heldReasonAfterRe = regexp.MustCompile(`(?i)^[\s\p{Z}*_,;:.()→–—-]*(?:pending|awaiting|waiting|until|because|blocked|due|for)(?:\b|_)`)
	// heldValueAfterRe is a colon right after the marker: the marker is a
	// label whose value follows ("0 HELD: human read owed").
	heldValueAfterRe = regexp.MustCompile(`^[\s\p{Z}*_]*:`)
)

// struckSentinel stands in for a removed struck span in the negation lookback.
const struckSentinel = "\x00"

// heldCueBreaks are the clause breaks allowed as the last character before a
// word cue. Anything else (":", "?", "=", "|", ")", "-", the struck
// sentinel, …) refuses unless another allowlist rule admits it.
const heldCueBreaks = ",;.(—–→"

// heldTrimBefore trims trailing whitespace (any Unicode space) and markdown
// emphasis from the text before a cue, so "**Label:** " reads as "Label:" and
// a non-breaking space cannot hide what precedes the cue.
func heldTrimBefore(s string) string {
	return strings.TrimRightFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '*' || r == '_'
	})
}

// heldWordCueAllowed reports whether before — the trimmed text in front of a
// "no"/"not"/"zero" cue — is on the word-cue allowlist.
func heldWordCueAllowed(before string) bool {
	if before == "" || heldListMarkerRe.MatchString(before) ||
		heldCountLabelRe.MatchString(before) || heldCuePrevWordRe.MatchString(before) {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(before)
	return strings.ContainsRune(heldCueBreaks, r)
}

// heldZeroCueAllowed reports whether before — the trimmed text in front of a
// "0" cue — is a count position.
func heldZeroCueAllowed(before string) bool {
	if m := heldCountRatioRe.FindStringSubmatch(before); m != nil && heldDetailCounts(m[1:]) {
		return true
	}
	return before == "" || heldListMarkerRe.MatchString(before) ||
		heldCountLabelRe.MatchString(before) || heldCountItemRe.MatchString(before)
}

// heldOccurrenceNegated reports whether the HELD/could-not-check occurrence at
// clean[h[0]:h[1]] is a negation or zero count rather than a live disposition,
// under the rules on heldOrCouldNotCheckRe above. cuts are the offsets in
// clean where struck spans were removed.
func heldOccurrenceNegated(clean string, cuts []int, h []int) bool {
	after := clean[h[1]:]
	if heldReasonAfterRe.MatchString(after) || heldValueAfterRe.MatchString(after) {
		return false
	}
	var b strings.Builder
	prev := 0
	for _, c := range cuts {
		if c > h[0] {
			break
		}
		b.WriteString(clean[prev:c])
		b.WriteString(struckSentinel)
		prev = c
	}
	b.WriteString(clean[prev:h[0]])
	lookback := b.String()

	if loc := heldWordCueRe.FindStringIndex(lookback); loc != nil {
		return heldWordCueAllowed(heldTrimBefore(lookback[:loc[0]]))
	}
	if loc := heldZeroCueRe.FindStringIndex(lookback); loc != nil {
		return heldZeroCueAllowed(heldTrimBefore(lookback[:loc[0]]))
	}
	return false
}

// stripStruck removes struck-through spans from a line. A span is cut only
// where strikethroughRe finds it, at the same offsets, on BOTH line and masked
// (the line with its inline code masked, inlineCodeScan): a "~~" inside a code
// span never strikes anything, as in CommonMark, where code spans bind tighter
// than strikethrough, and masking a "~" inside code never forms a strike the
// unmasked line did not have. Cutting only what both readings agree on strikes
// less, never more, than either alone. The cuts apply to both strings
// (masking preserves length, so the offsets agree). clean is masked with the
// spans removed: the text the held scan reads. view is line with the same
// spans removed and its inline code intact: the text routing and the refusal
// message read. cuts are the offsets in both where a span was removed.
func stripStruck(line, masked string) (clean, view string, cuts []int) {
	var locs [][]int
	if raw := strikethroughRe.FindAllStringIndex(line, -1); raw != nil {
		onLine := make(map[[2]int]bool, len(raw))
		for _, l := range raw {
			onLine[[2]int{l[0], l[1]}] = true
		}
		for _, l := range strikethroughRe.FindAllStringIndex(masked, -1) {
			if onLine[[2]int{l[0], l[1]}] {
				locs = append(locs, l)
			}
		}
	}
	if locs == nil {
		return masked, line, nil
	}
	var c, v strings.Builder
	cuts = make([]int, 0, len(locs))
	prev := 0
	for _, l := range locs {
		c.WriteString(masked[prev:l[0]])
		v.WriteString(line[prev:l[0]])
		cuts = append(cuts, c.Len())
		prev = l[1]
	}
	c.WriteString(masked[prev:])
	v.WriteString(line[prev:])
	return c.String(), v.String(), cuts
}

// inlineCodeMask overwrites every byte of an inline code span the held scan
// excludes. It is the same byte as struckSentinel and, like it, sits on no
// negation allowlist, so a masked span can never join a cue to a marker ("no
// `see log` HELD") or stand in for what precedes a cue: the negation read is
// unchanged or stricter wherever a span was.
const inlineCodeMask = '\x00'

// heldBareTokenRe is a code span holding nothing but the marker word (and
// punctuation or emphasis around it): `HELD`, `could-not-check`, `**HELD:**`.
// That is the verifier's own status token set in code formatting, not quoted
// tool output, so inlineCodeScan keeps it and the scan still reads it.
var heldBareTokenRe = regexp.MustCompile(`(?i)^[^\pL\pN]*(?:held|could-not-check)[^\pL\pN]*$`)

// inlineCodeScan masks inline code spans out of Evidence lines, one line at a
// time in document order, so the held scan does not read a marker QUOTED in
// one (#2100: quoted tool output is not a disposition, the same reason fenced
// code is stripped). mask returns a string the same length as its line.
//
// Spans follow CommonMark, read FAIL-CLOSED: a span is masked only where it is
// certain to render as inline code, and every uncertainty masks nothing.
//   - A span opens on a backtick run and closes on the next run of EXACTLY the
//     same length; runs of other lengths in between are content.
//   - A backslash-escaped backtick outside a span cannot open one; inside a
//     span a backslash is literal.
//   - A span never crosses an unescaped "|". GFM splits a table row into cells
//     before it reads inline code, so a span cannot swallow a neighbouring
//     cell's disposition ("| `cmd | HELD | `ok` |"). The split is applied on
//     every line, table or not, which is stricter than CommonMark in prose: a
//     quoted pipeline (`grep held | wc -l`) outside a table is still read.
//   - A run with no equal-length closer in its cell is uncertain: in prose it
//     may close in a later cell or on a later line of the paragraph, where
//     CommonMark looks for it. Nothing from that run to the end of the line is
//     masked, and the paragraph is marked open: every later line masks
//     nothing, because a backtick on it might CLOSE a span rather than open
//     one. Only a blank line the caller sees (between "\n" endings) ends the
//     paragraph and clears the mark, and a line is blank only when it holds
//     spaces and tabs alone, as CommonMark defines it (a no-break space or
//     form feed continues the paragraph). Fences, blockquotes and a blank
//     line inside a bare-CR line do not clear it (a stricter reading, never
//     a looser one). A line the caller toggles a fence on that CommonMark does
//     not read as a fence (fenceLine) is paragraph text the masker never
//     sees, so it marks the paragraph open.
//   - An inline link's destination and title, and a full reference's label,
//     are read when CommonMark reaches "](" or "][", before a backtick inside
//     them, so that backtick is literal. A tail that closes on the same line
//     with no backtick, "<", backslash, quote or "(" inside is skipped whole
//     (linkTailEnd): whether or not it forms a link, it ends at that closer
//     and holds nothing that pairs. Any other "](" or "][" is uncertain:
//     nothing is masked from it to the end of the line, and the paragraph is
//     marked open (a title can run onto the next line).
//   - When masking stops early, a backtick or "]" after the stop is never
//     examined, so the paragraph is marked open whenever one remains.
//   - An autolink or raw HTML outranks a code span that starts after it, so a
//     backtick inside one is literal, and an HTML block is not read as inline
//     text at all. The scan does not parse HTML: from a "<" that could open
//     either, nothing is masked to the end of the line. The paragraph is then
//     marked open as above (inline HTML can run onto the next line, and an
//     HTML block runs to the next blank line), except after an HTML comment
//     closed on the same line. A "<" that opens one of the HTML blocks that
//     run ACROSS blank lines (<pre>, <script>, <style>, <textarea>, a comment,
//     a processing instruction, a declaration, CDATA) masks nothing until the
//     line that holds that block's end marker. A "<" inside a masked span is
//     code and does not count.
//   - GitHub recognises a bare URL ("://"), a "www." domain, and a "mailto:"
//     or "xmpp:" URI as an extended autolink when it reaches the trigger, and
//     the link runs to the next whitespace, so a backtick later in that run is
//     literal (extendedLinkBefore). Such a backtick is uncertain, the same as
//     an unpaired run: nothing is masked from it, and the paragraph is marked
//     open. A span that opens before the trigger still wins, as in GFM.
//   - A carriage return not followed by a line feed is a CommonMark line
//     ending, but the caller splits on "\n" alone, so a line holding one
//     before its last byte is several lines to a renderer, and a blank line or
//     a heading among them ends the paragraph (hasBareCR). Such a line masks
//     nothing and marks the paragraph open.
//   - A line that may be a link reference definition ("[" first, then "]:")
//     masks nothing and marks the paragraph open: its title is not rendered as
//     text, and can run onto the next line (linkDefLine).
//   - A span whose content is only the marker word (heldBareTokenRe) is kept.
type inlineCodeScan struct {
	paraOpen bool   // a backtick or "<" earlier in this paragraph may still be open
	htmlEnd  string // inside an HTML block that ends at the line holding this marker
}

// blank records a blank line: the paragraph ends, and a backtick before it
// can no longer pair with one after it. An HTML block of the kinds tracked in
// htmlEnd does not end at a blank line.
func (s *inlineCodeScan) blank() { s.paraOpen = false }

// isBlankLine reports whether line is blank as CommonMark defines it: empty,
// or spaces and tabs alone (a trailing "\r" from a CRLF ending is ignored).
// strings.TrimSpace is wider: it also strips a no-break space, an ideographic
// space or a form feed, which CommonMark reads as paragraph text.
func isBlankLine(line string) bool { return strings.Trim(line, " \t\r") == "" }

// fenceLine records a line the caller treats as a fence toggle. One that
// CommonMark does not read as a fence (fenceLineValid) is paragraph text whose
// backticks the masker never sees, so the paragraph is marked open.
func (s *inlineCodeScan) fenceLine(line string) {
	if !fenceLineValid(line) {
		s.paraOpen = true
	}
}

// fenceLineValid reports whether line opens a fence as CommonMark reads it:
// at most three spaces of indentation, a run of three or more backticks or
// tildes, and, for a backtick fence, no backtick after the run.
func fenceLineValid(line string) bool {
	i := 0
	for i < len(line) && line[i] == ' ' {
		i++
	}
	if i > 3 || i >= len(line) || line[i] != '`' && line[i] != '~' {
		return false
	}
	c, n := line[i], 0
	for i+n < len(line) && line[i+n] == c {
		n++
	}
	return n >= 3 && (c == '~' || strings.IndexByte(line[i+n:], '`') < 0)
}

// mask returns line with each certain inline code span overwritten byte for
// byte by inlineCodeMask, and records what the line leaves uncertain.
func (s *inlineCodeScan) mask(line string) string {
	if s.htmlEnd != "" {
		if at := strings.Index(strings.ToLower(line), s.htmlEnd); at >= 0 {
			from := at + len(s.htmlEnd)
			s.htmlEnd = ""
			s.paraOpen = true
			s.noteAngles(line, from)
		}
		return line
	}
	if hasBareCR(line) || linkDefLine(line) {
		s.paraOpen = true
	}
	if !strings.ContainsAny(line, "`<]") {
		return line
	}
	if s.paraOpen {
		s.noteAngles(line, 0)
		return line
	}
	b := []byte(line)
	start := 0
	for i := 0; i <= len(line); i++ {
		if i < len(line) {
			if line[i] == '\\' {
				i++ // an escaped character never delimits a cell
				continue
			}
			if line[i] != '|' {
				continue
			}
		}
		if stop := maskCodeSpans(b, line, start, i); stop >= 0 {
			// The stop itself is an unpaired run or an uncertain link tail,
			// or a "<" with a backtick or "]" left after it unexamined.
			if line[stop] != '<' || strings.ContainsAny(line[stop:], "`]") {
				s.paraOpen = true
			}
			s.noteAngles(line, stop)
			return string(b)
		}
		start = i + 1
	}
	return string(b)
}

// htmlBlockEnds maps the opening of each HTML block kind that runs across
// blank lines (CommonMark HTML block types 1, 2, 3 and 5; type 4, a
// declaration, is handled in noteAngles) to its end marker, lower case. A
// type-1 opener must be followed by a space, a tab, ">" or the line end.
var htmlBlockEnds = []struct{ open, end string }{
	{"<pre", "</pre>"}, {"<script", "</script>"}, {"<style", "</style>"},
	{"<textarea", "</textarea>"}, {"<!--", "-->"}, {"<?", "?>"},
	{"<![cdata[", "]]>"},
}

// noteAngles records every "<" in line[from:] that could open an autolink,
// raw HTML or an HTML block: each marks the paragraph open, except an HTML
// comment closed later on the same line; one that opens an HTML block running
// across blank lines enters that block unless its end marker follows on the
// same line.
func (s *inlineCodeScan) noteAngles(line string, from int) {
	lower := strings.ToLower(line)
	for i := from; i < len(line); i++ {
		if !angleMayOpen(line, i) {
			continue
		}
		end := ""
		for _, k := range htmlBlockEnds {
			if !strings.HasPrefix(lower[i:], k.open) {
				continue
			}
			if k.end[1] == '/' { // type 1: the tag name must end here
				if n := i + len(k.open); n < len(line) && strings.IndexByte(" \t>", line[n]) < 0 {
					continue
				}
			}
			end = k.end
			break
		}
		if end == "" && i+2 < len(line) && line[i+1] == '!' && isASCIILetter(line[i+2]) {
			end = ">" // a declaration, type 4
		}
		if end == "" {
			s.paraOpen = true
			continue
		}
		at := strings.Index(lower[i+2:], end)
		if at < 0 {
			s.htmlEnd = end
			s.paraOpen = true
			return
		}
		if end != "-->" {
			s.paraOpen = true
		}
		i += 2 + at + len(end) - 1
	}
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// hasBareCR reports whether line holds a carriage return anywhere but its last
// byte. CommonMark reads a CR not followed by a line feed as a line ending, so
// such a line is several lines to a renderer, and a blank line or a heading
// among them ends the paragraph. The caller splits on "\n" alone; a trailing
// "\r" is a CRLF ending.
func hasBareCR(line string) bool {
	return strings.IndexByte(strings.TrimSuffix(line, "\r"), '\r') >= 0
}

// linkDefLine reports whether line may be a link reference definition: a "["
// after leading spaces and tabs, and a "]:" later on. Its title is not
// rendered as text, so a backtick inside it pairs with nothing, and the title
// can run onto the next line.
func linkDefLine(line string) bool {
	t := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(t, "[") && strings.Contains(t, "]:")
}

// extendedLinkBefore reports whether the backtick at line[at] may sit inside
// a GFM extended autolink: the whitespace-delimited run that leads up to it
// holds "://" (a bare URL), "www." (a www domain), or "mailto:" or "xmpp:",
// ignoring case. GitHub recognises such a link when it reaches the trigger,
// before the backtick, and the link runs to the next whitespace, so the
// backtick is literal. The run is not cut at a "|" or a "<": a URL in prose
// runs through both, and reading further back is the stricter choice.
func extendedLinkBefore(line string, at int) bool {
	start := at
	for start > 0 && strings.IndexByte(" \t\v\f\r\n", line[start-1]) < 0 {
		start--
	}
	run := strings.ToLower(line[start:at])
	for _, trigger := range []string{"://", "www.", "mailto:", "xmpp:"} {
		if strings.Contains(run, trigger) {
			return true
		}
	}
	return false
}

// angleMayOpen reports whether line[i] is a "<" that could start an autolink
// (a scheme letter, or an email local-part character) or a raw HTML tag (a
// letter, "/", "!" or "?"). A "<" at line end or before a space, "<", ">" or
// other punctuation outside those sets can open neither.
func angleMayOpen(line string, i int) bool {
	if line[i] != '<' || i+1 >= len(line) {
		return false
	}
	c := line[i+1]
	return isASCIILetter(c) || c >= '0' && c <= '9' ||
		strings.IndexByte("/!?.#$%&'*+=^_`{|}~-", c) >= 0
}

// linkTailEnd returns the offset of the closer of the link tail that opens at
// line[open] — a "(" after "]" (a destination and title) or a "[" after "]"
// (a full reference's label) — when that tail is certain: its closer is the
// first ")" or "]" before hi, and nothing in between could hold a backtick or
// move the closer (a backtick, "<", backslash, quote or "("). It returns -1
// for any other tail.
func linkTailEnd(line string, open, hi int) int {
	closer := byte(')')
	if line[open] == '[' {
		closer = ']'
	}
	for j := open + 1; j < hi; j++ {
		switch line[j] {
		case closer:
			return j
		case '`', '<', '\\', '"', '\'', '(':
			return -1
		}
	}
	return -1
}

// maskCodeSpans masks, in b, the inline code spans of line[lo:hi] — one table
// cell, or the whole of a pipe-free line — under inlineCodeScan's rules. It
// returns -1 when every span in the cell was certain, or the offset of the
// first uncertainty (an unpaired backtick run, a backtick that may sit inside
// an extended autolink, a "<" that may open an autolink or raw HTML, or a
// "](" or "][" whose tail linkTailEnd cannot settle); spans before that
// offset are masked, nothing after.
func maskCodeSpans(b []byte, line string, lo, hi int) int {
	tickRun := func(at int) int {
		n := 0
		for at+n < hi && line[at+n] == '`' {
			n++
		}
		return n
	}
	for i := lo; i < hi; {
		switch line[i] {
		case '\\':
			i += 2 // an escaped backtick is literal and cannot open a span
			continue
		case '<':
			if angleMayOpen(line, i) {
				return i
			}
			i++
			continue
		case ']':
			if i+1 < hi && (line[i+1] == '(' || line[i+1] == '[') {
				end := linkTailEnd(line, i+1, hi)
				if end < 0 {
					return i
				}
				i = end + 1
				continue
			}
			i++
			continue
		case '`':
			if extendedLinkBefore(line, i) {
				return i // may be literal inside a link, or open a span if not
			}
		default:
			i++
			continue
		}
		open, n := i, tickRun(i)
		i += n
		closeAt := -1
		for j := i; j < hi; {
			if line[j] != '`' {
				j++
				continue
			}
			m := tickRun(j)
			if m == n {
				closeAt = j
				break
			}
			j += m
		}
		if closeAt < 0 {
			return open // no closer in this cell: it may close further on
		}
		if !heldBareTokenRe.MatchString(line[i:closeAt]) {
			for k := open; k < closeAt+n; k++ {
				b[k] = inlineCodeMask
			}
		}
		i = closeAt + n
	}
	return -1
}

// verifyPassHeldContradiction reports whether evidence both carries a strict
// hasVerifyPass marker AND, on some line that is not a genuinely routed
// deferral, also says HELD or could-not-check. The first offending line is
// returned for the caller's message.
//
// A **VERIFY: PASS** line is NOT a flip signal
// on its own when the same Evidence entry contradicts it this way — the model
// autoflip (autoflip.go's decideModelFlip) and the verify-gate card/closeVerify
// below both refuse on a true return rather than trusting the whole-brief
// marker. A row the verifier explicitly routed to a follow-up does NOT
// contradict the marker: that row was knowingly excluded from the PASS, not
// silently left unsettled. "Routed" is the SAME shape unrun.go requires (its
// routingKeywordRe + routingRefRe pair) — a routing phrase such as "deferred
// to" PLUS a corroborating reference — never a bare substring "deferred", so
// negated prose ("NOT deferred, still broken") cannot suppress the
// contradiction: the gate fails closed.
//
// The routing check is per OCCURRENCE, not per line: a line can carry a
// genuinely routed disposition and a second, unrelated, un-routed
// HELD/could-not-check mention at once (e.g. "deferred to X; separately, the
// smoke run HELD, no runner online"), and a routing keyword+reference that
// merely appears somewhere on the line does not say WHICH occurrence it
// corroborates. Each HELD/could-not-check occurrence is cleared only by a
// routing keyword AND a corroborating reference that occur AT OR AFTER its
// own position — never by routing tokens stated only before it.
//
// Fenced code, blockquotes and struck-through spans are stripped first — the
// same hygiene lastVerifyVerdict applies — so a marker QUOTED inside one of
// those is not read as a live disposition. Inline code spans are excluded too
// (#2100, inlineCodeScan): a span is quoted tool output, not a verifier's
// disposition. That exclusion is this scan's alone — lastVerifyVerdict and
// verdictFailAfterStrictPass still read verdict tokens inside inline code.
func verifyPassHeldContradiction(evidence string) (bool, string) {
	if !hasVerifyPass(evidence) {
		return false, ""
	}
	return unroutedHeldLine(evidence, false)
}

// verifyPassHeldWitnessed is the model autoflip's held read (#6767). It is
// verifyPassHeldContradiction, except that a hold found only before the
// latest PASS run is dropped when that run is one verifyflip would credit:
// the run verifyflip selects (flipLatestPass) carries a passing execution
// witness for every Verify row of the brief at path (closureRunWitnesses, the
// check verifyflip and the reconcile fold run), and the flip-side read
// (unroutedHeldLine with latestRun true, which adds rule 3c) then finds no
// hold. So a superseded HELD or could-not-check line no longer stops the
// autoflip after a later full PASS: the autoflip drops it on verifyflip's
// held reading and witness check of the same run. It does not run
// verifyflip's other checks of that run (the expected sha and runner, the
// close-verify FAIL read, the git provenance of the run's lines), so its
// drop set is not a subset of verifyflip's by construction; the autoflip
// never ran those checks before this read either, and its candidates are
// already verified. Anything that cannot be read (no path, the brief
// unreadable, no selectable run, a witness refusal or a missing or failed
// row) keeps the plain read's answer.
//
// The plain read here is the one with rule 3d's drop put back
// (scanHeldSignals' superseded list): an entry a later strict PASS entry
// supersedes is dropped by the autoflip only behind the same witness check,
// as 3c's are, so the autoflip never closes on a superseding run that does
// not re-run every Verify row.
//
// The plain read here also leaves out heldScanScope rule 8 (#9117): a quoted
// message on a prose line is still a hold on this read, so the autoflip
// drops it only behind the same witness check, where rule 7 reads it.
func verifyPassHeldWitnessed(evidence, path string) (bool, string) {
	if !hasVerifyPass(evidence) {
		return false, ""
	}
	refusals, superseded := scanHeldSignals(evidence, false, false)
	if len(refusals) == 0 {
		refusals = superseded
	}
	if len(refusals) == 0 {
		return false, ""
	}
	held, why := true, refusals[0].reason
	if path == "" {
		return held, why
	}
	p, err := flipLatestPass(evidence)
	if err != nil {
		return held, why
	}
	verify, _, err := briefSections(path)
	if err != nil {
		return held, why
	}
	findings, refusal := closureRunWitnesses(verify, evidence, p.Run, path)
	if refusal != "" || len(findings) == 0 || checkExitCode(findings) != verifyrunExitPass {
		return held, why
	}
	return unroutedHeldLine(evidence, true)
}

// unroutedHeldLine is verifyPassHeldContradiction's line scan WITHOUT the
// strict-PASS precondition: it reports the first line that says HELD or
// could-not-check on an occurrence not genuinely routed to a follow-up AND
// not negated or zero-counted (heldOccurrenceNegated), under exactly the hygiene and
// routing rules documented on verifyPassHeldContradiction above (which is
// this scan behind hasVerifyPass, unchanged). It exists for a caller whose
// PASS claim is carried by something other than a strict marker —
// closeVerify's `verified` path, where the README row itself already asserts
// the pass — so that caller's read cannot be switched off by how (or
// whether) the marker was written.
//
// What it reads is heldScanScope's decision (#1894): in an entry with a
// results table, only the rows' result cells, plus the prose around the
// table minus exit-code mappings that name no row ("could-not-check → exit
// 6"). Lines outside that scope still pass through the fence and inline-code
// trackers, so the markdown state the read lines are judged in is the
// document's own. Every held line is collected; the earlier-entry ones are
// dropped only when scope.supersedes them all — each a keyed results row the
// last entry, closing on its own live strict PASS, re-ran to a clean outcome,
// or, once that entry re-ran EVERY row key of EVERY earlier entry so, any
// held line of an earlier entry but a table line it cannot key (#3841) — and
// otherwise the first held line in the whole section refuses, as before.
// Those are rules 3a and 3b. Rule 3c (the latest PASS run only, #4294) is read
// only when latestRun is true: flipHeldRefusal passes it for verifyflip and
// the reconcile fold, whose witness check reads the same run; every other
// caller passes false. Rule 3d is read on both: a held line in an entry that a
// later strict PASS entry supersedes, with no verdict that is not a pass
// anywhere after that marker, is not read at all, whatever it is (prose, a
// row, a verdict line); the superseding entry and everything after it are
// read in full (https://github.com/medici-finance/assay/issues/4993#issuecomment-7115589994).
//
// Every read also shares one comment normalisation (heldjoin.go): a marker
// that only stripping HTML comments forms ("HE<!-- -->LD", the page renders
// HELD) is a hold on each read line it spans, with no negation, routing or
// quoting excuse, and Evidence whose comments do not settle is refused.
func unroutedHeldLine(evidence string, latestRun bool) (bool, string) {
	refusals := scanHeldRefusals(evidence, latestRun)
	if len(refusals) == 0 {
		return false, ""
	}
	return true, refusals[0].reason
}

type heldRefusalSignal struct {
	// line is the one-based Evidence line, or zero for a whole-document refusal.
	line   int
	reason string
}

// scanHeldRefusals returns every line-level refusal in source order. The
// ordinary gates project the first reason from this same result. A hold in an
// entry a later strict PASS supersedes (rule 3d) is not among them. Every
// read but the flip read skips heldScanScope rule 8's quoted message.
func scanHeldRefusals(evidence string, latestRun bool) []heldRefusalSignal {
	refusals, _ := scanHeldSignals(evidence, latestRun, !latestRun)
	return refusals
}

// scanHeldSignals is the one hold scan. It returns the refusals
// scanHeldRefusals reports and, apart, the holds only rule 3d drops: those
// before the entry whose strict PASS supersedes them (heldScope.pass) that
// rules 3a to 3c would still read. Only the model autoflip reads the second
// list (verifyPassHeldWitnessed), to take that drop behind the witness check.
//
// quotedMsg skips heldScanScope rule 8's quoted message (heldQuotedMessage).
// scanHeldRefusals passes it on every read but the flip read. Only the model
// autoflip's plain read passes latestRun and quotedMsg both false, so the
// shape is dropped there only behind the witness check.
func scanHeldSignals(evidence string, latestRun, quotedMsg bool) (refusals, superseded []heldRefusalSignal) {
	joinText, joinSrc, settled := heldCommentJoins(evidence)
	if !settled {
		return []heldRefusalSignal{{reason: "HTML comments that still change after repeated stripping"}}, nil
	}
	joined := heldJoinedLines(evidence, joinSrc, heldOrCouldNotCheckRe.FindAllStringIndex(joinText, -1))
	inFence := false
	var codeScan inlineCodeScan
	scope := heldScanScope(evidence, latestRun)
	var hits []int
	var quotes []string
	lines := strings.Split(evidence, "\n")
	quoteNear := heldQuoteNeighbours(lines)
	var witnessLine []bool
	if latestRun {
		witnessLine = heldWitnessLines(evidence)
	}
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			codeScan.fenceLine(line)
			continue
		}
		if inFence {
			continue
		}
		if trimmed == "" {
			if isBlankLine(line) {
				codeScan.blank()
			}
			continue
		}
		// Inline code is masked (same length, so offsets agree) before the
		// struck spans are cut: the marker is matched and the negation read
		// on clean, where a quoted span is gone; routing and the refusal
		// message read view, which keeps the code text — a reference written
		// in code ("deferred to `stream/05`") still routes, as before. A
		// blockquote line is not scanned but still passes through the
		// masker, so a backtick or "<" in it leaves the scan as uncertain as
		// it is in the rendered text.
		masked := codeScan.mask(line)
		read := scope.lines[i]
		if strings.HasPrefix(trimmed, ">") || read.skip {
			continue
		}
		if joined[i] {
			hits, quotes = append(hits, i), append(quotes, trimmed)
			continue
		}
		// A results-table row is read in its result cells only: the
		// Command, Expect, Date and Runner cells are blanked in both
		// readings (same length, so offsets agree). The "|" delimiters stay,
		// so a cue in the result cell is judged against the same "|" before
		// it as when the whole row was read.
		// The refusal message still quotes the whole row.
		_, whole, _ := stripStruck(line, masked)
		line, masked = heldBlankRanges(line, read.blank), heldBlankRanges(masked, read.blank)
		clean, view, cuts := stripStruck(line, masked)
		heldLocs := heldOrCouldNotCheckRe.FindAllStringIndex(clean, -1)
		if heldLocs == nil {
			continue
		}
		// Only a GENUINELY routed occurrence is excluded — the exact shape
		// unrun.go treats as a routed deferral: a routing phrase ("deferred
		// to", a follow-up/tracking keyword) AND a corroborating reference
		// (#N, a stream/NN id, or /issues/N). A bare or negated "deferred"
		// ("NOT deferred", "deferred? no") carries no such reference and so
		// still contradicts the PASS — the gate fails CLOSED, not open.
		//
		// A whole-line "does this line contain routing tokens anywhere"
		// test is not enough: a genuinely routed disposition and a second,
		// unrelated, un-routed HELD/could-not-check mention can share one
		// physical line (an ordinary shape — a verifier's Result cell often
		// reads "deferred to X; separately, the smoke run HELD, no runner
		// online"), and neither routingKeywordRe nor routingRefRe is bound
		// to which occurrence it corroborates. So each occurrence is judged
		// on its own: it is cleared only by a routing keyword AND a
		// corroborating reference that occur AT OR AFTER its own position —
		// never by routing tokens stated only BEFORE it. "row N is HELD ...
		// deferred per X" (the deferral resolves an already-stated hold)
		// still clears; "row N deferred per X ... [and] HELD ..." (a hold
		// stated only after the deferral) does not — that hold is an
		// independent claim the deferral could not have been about, and is
		// refused exactly like an un-routed mention with no deferral at
		// all. This is ordering, not bare same-line proximity.
		keywordLocs := routingKeywordRe.FindAllStringIndex(view, -1)
		refLocs := routingRefRe.FindAllStringIndex(view, -1)
		for _, h := range heldLocs {
			// A sourced derivation may name a product state without observing
			// a verification hold. Classify only this occurrence, never the
			// whole RISK-VALUE line or a neighbouring Result cell (#4536).
			if cuts == nil && read.key == "" && len(read.blank) == 0 && heldRiskDefinition(clean, h) {
				continue
			}
			// A negated or zero-counted occurrence ("no could-not-check",
			// "summary: 0 HELD") is not a live disposition at all — it is
			// excused outright, the same as a routed one, without needing a
			// routing keyword+reference. Judged on this occurrence's own
			// surroundings only (heldOccurrenceNegated), so a negated mention
			// never excuses a different, genuine occurrence elsewhere.
			if heldOccurrenceNegated(clean, cuts, h) {
				continue
			}
			// Free prose naming a state word is not a hold: on a non-table
			// line only a HELD marker, a row result or a RISK-VALUE verdict
			// is read (heldScanScope rule 6, #4721 ruling A).
			if heldProseLine(line, read) && !heldProseSignal(clean, h) {
				continue
			}
			// Prose beside a results table that says what an exit code
			// means ("could-not-check → exit 6") is not a disposition; the
			// row's own result cell is (heldScanScope rule 2, #1894).
			if read.prose && heldExitMapping(clean, h) {
				continue
			}
			// A passing row's Result cell that records the product's own
			// could-not-check output ("a could-not-check mission section")
			// is not the row's disposition (heldScanScope rule 4, #4294).
			if cuts == nil && heldObservedOutput(line, clean, read, h) {
				continue
			}
			// On the flip read only, an occurrence inside a double-quoted
			// span is the row's quoted output, not its disposition: both flip
			// callers then require a passing witness for every Verify row
			// (heldScanScope rule 7, #4721). The card and close-verify, which
			// run no witness check, still read it. A verifyrun witness row is
			// never skipped: the witness check credits it by the first state
			// word anywhere in its Result cell, so a quoted hold there would
			// be credited as that state. Witness membership is read on the
			// comment-stripped text the witness check reads
			// (heldWitnessLines), never on the source line alone.
			if latestRun && cuts == nil && !witnessLine[i] &&
				heldQuotedOutput(clean, h, read.key != "", !quoteNear[i]) {
				continue
			}
			// On the reads that end at a human act, a lower-case state word
			// quoted mid-message on a prose line that names a row is the
			// quoted tool message, not the row's result (heldScanScope rule
			// 8, #9117). Results rows, verdict lines, capitalised markers and
			// a marker that opens or closes its span are still read, and the
			// model autoflip's plain read reads it (quotedMsg false).
			if quotedMsg && !latestRun && cuts == nil && heldProseLine(line, read) &&
				heldQuotedMessage(clean, h, !quoteNear[i]) {
				continue
			}
			keywordAfter := false
			for _, k := range keywordLocs {
				if k[0] >= h[0] {
					keywordAfter = true
					break
				}
			}
			refAfter := false
			for _, r := range refLocs {
				if r[0] >= h[0] {
					refAfter = true
					break
				}
			}
			if keywordAfter && refAfter {
				continue // knowingly routed to a named follow-up — excluded from the PASS, not contradicting it
			}
			hits, quotes = append(hits, i), append(quotes, strings.TrimSpace(whole))
			break
		}
	}
	covered := scope.supersedes(hits)
	for k, i := range hits {
		if covered && i < scope.from {
			continue
		}
		signal := heldRefusalSignal{line: i + 1, reason: quotes[k]}
		if i < scope.pass {
			superseded = append(superseded, signal) // rule 3d: a later strict PASS entry supersedes it
			continue
		}
		refusals = append(refusals, signal)
	}
	return refusals, superseded
}

// evidenceVerifierInfo returns the date and the Runner cell, verbatim, of the
// run the latest strict **VERIFY: PASS** in Evidence closes: the sign-off
// card's "recorded model verify pass" and the one-step human close's Verified
// stamp. The run is selected exactly as flipLatestPass (verifyflip, the
// reconcile fold) selects it: the span latestPassSpan bounds, narrowed to the
// latest entry heading by latestPassRunFrom when the span does not read as one
// run, so no reader names an earlier run, whatever that run's verdict (#5229).
// A run is read when its rows agree on one date and one `<login> @ <sha>`
// (flipReadRun), or when they agree on one date and one Runner cell that does
// not read `<login> @ <sha>` (flipReadLooseRun: real records exist whose
// Runner cell lacks the sha). It returns empty strings otherwise: no verdict,
// a latest verdict that is not the strict PASS, Date/Runner rows after that
// PASS, an ambiguous entry boundary, or rows that do not read as one run.
//
// Rows are read by flipDateRunnerRows: Date and Runner counted from the RIGHT
// of each data row (a command's unescaped | cannot shift them), past any
// column the header places after Runner (a fail-first table's Base), in
// tables whose header names Date and Runner. On a run flipReadRun reads, the
// runner is the run's agreed reading (flipPass.Cell: `<login> @ <sha>` plus
// the tail runnerCellsAgree returns, the principal kept), never row 0's cell:
// rows may differ in descriptive qualifiers and in whether they carry the
// identity source, so row 0 does not speak for the run, and this stamp never
// claims more than verifyflip's (#6767). Only the date is row 0's, and every
// row of such a run carries the same date. A loose run's Runner cell is taken
// whole, qualifiers included, as flipReadLooseRun reads one cell for every row.
func evidenceVerifierInfo(evidence string) (date, runner string) {
	lines, start, end, err := latestPassSpan(evidence)
	if err != nil {
		return "", ""
	}
	if _, err := latestPassRunFrom(lines, start, end, func(from int) error {
		if p, err := flipReadRun(lines, start, from, end, nil); err == nil {
			rows, _ := flipDateRunnerRows(strings.Split(p.Run, "\n"))
			date, runner = rows[0][0], p.Cell
			return nil
		}
		d, r, err := flipReadLooseRun(lines, from, end)
		if err == nil {
			date, runner = d, r
		}
		return err
	}); err != nil {
		return "", ""
	}
	return date, runner
}

// unrunRowsText returns the UNRUN rows from an Evidence section as a single string
// (one row per line), or "" when no row contains UNRUN. Used for the prominent
// rendering on the implemented-at-gate cards.
func unrunRowsText(evidence string) string {
	if !strings.Contains(strings.ToUpper(evidence), "UNRUN") {
		return ""
	}
	stripped, _ := stripRowComments(evidence)
	lines := strings.Split(stripped, "\n")
	var out []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "|") && strings.Contains(strings.ToUpper(trimmed), "UNRUN") {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, "\n")
}

// prLinks extracts distinct pull-request markdown links from a brief body (any
// link whose URL contains "/pull/"), preserving first-seen order. These are the
// PRs that implemented the brief, recorded in its Evidence.
func prLinks(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range linkRe.FindAllStringSubmatch(body, -1) {
		text, url := m[1], m[2]
		if !strings.Contains(url, "/pull/") || seen[url] {
			continue
		}
		seen[url] = true
		out = append(out, fmt.Sprintf("[%s](%s)", text, url))
	}
	return out
}

// renderVerifyBody builds the self-contained markdown issue body for a brief
// awaiting human sign-off. Fully offline: everything is lifted from the brief
// file plus the static repo slug.
func renderVerifyBody(root string, bf *BriefFile) string {
	return renderVerifyWith(root, bf, makeGateCard(root, bf, cardAcceptance))
}

// renderVerifyWith renders the body around a card the caller built once.
func renderVerifyWith(root string, bf *BriefFile, card gateCard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", verifyMarker(bf.Brief))
	b.WriteString(renderCardLinks(card))
	fmt.Fprintf(&b, "## Human sign-off required — %s\n\n", bf.Brief)
	fmt.Fprintf(&b, "**%s**\n\n", bf.Title)
	head := b.String()
	b.Reset() // authored rationale is cuttable; card identity and close prompts are not

	// gate-why (gate-why-rationale): the authored reason THIS brief is gated,
	// surfaced above the mechanical yes-key list so the human reads a real
	// rationale first. Omitted (no error) when absent — pre-backfill briefs
	// simply fall back to the Gate reason line below.
	if gw := strings.TrimSpace(bf.GateWhy); gw != "" {
		fmt.Fprintf(&b, "> **Why you're being asked to sign off:** %s\n\n", gw)
	}

	// why: the brief's VALUE rationale — surfaced above the
	// mechanical gate-reason line so a human reads the real motivation first.
	// Omitted (no error) when absent — pre-backfill briefs simply show no why.
	if w := strings.TrimSpace(bf.Why); w != "" {
		fmt.Fprintf(&b, "> **Why this work exists:** %s\n\n", w)
	}
	reasons := gateReasons(bf.Risk)
	fmt.Fprintf(&b, "**Gate reason** — `gate: human` because these risk answers are `yes`: %s.\n\n",
		strings.Join(reasons, ", "))

	body := briefBody(bf.Path)
	if prs := prLinks(body); len(prs) > 0 {
		fmt.Fprintf(&b, "**Implemented by:** %s\n\n", strings.Join(prs, ", "))
	}
	rel, err := filepath.Rel(root, bf.Path)
	if err != nil {
		rel = bf.Path
	}
	fmt.Fprintf(&b, "**Brief:** [%s](https://github.com/%s/blob/main/%s)\n\n",
		bf.Brief, verifyRepoSlug(), filepath.ToSlash(rel))

	// The lifted sections are unbounded; capIssueBody holds the whole body
	// under the forge limit without touching the header above or the
	// checklist below (#4091).
	sections := append([]string{b.String()}, verifySections(body, bf.Evidence)...)

	var tail strings.Builder
	tail.WriteString("### Before you close\n\n")
	tail.WriteString("- [ ] Verify results reproduce / acceptable\n")
	tail.WriteString("- [ ] no unresolved findings against this brief\n")
	tail.WriteString("- [ ] I accept this brief as done\n\n")
	tail.WriteString("Closing this issue marks the brief `done` (Reviewed: `" + verifyReviewer +
		"`). Only a human closer is honored.\n")
	return capIssueBody(head, sections, tail.String(), briefLinkAtCommit(root, rel))
}

// verifySections renders the Verify and Evidence sections a verify-gate card
// lifts from the brief, each as its own cuttable unit; an empty one is left out.
func verifySections(body, evidence string) []string {
	var out []string
	if verify := strings.TrimSpace(extractSectionByPrefix(body, "Verify")); verify != "" {
		out = append(out, fmt.Sprintf("### Verify\n\n%s\n\n", verify))
	}
	if ev := strings.TrimSpace(evidence); ev != "" {
		out = append(out, fmt.Sprintf("### Recorded results (Evidence)\n\n%s\n\n", ev))
	}
	return out
}

// briefLinkAtCommit returns the full-text link a cut notice carries: the brief
// file at the commit the card was rendered from, so the reader sees exactly
// the text that was cut even after the brief changes on main. Without a
// readable commit (a tree with no git history) it links main instead.
func briefLinkAtCommit(root, rel string) func() string {
	return func() string {
		ref := gitCurrentSHA(root)
		if ref == "" {
			ref = "main"
		}
		rel = filepath.ToSlash(rel)
		return fmt.Sprintf("[%s](https://github.com/%s/blob/%s/%s)", rel, verifyRepoSlug(), ref, rel)
	}
}

// renderImplementedGateBody builds the self-contained markdown issue body for a
// gate:human brief that is stuck at `implemented` with a recorded model verify
// pass. It is DISTINGUISHED from the ordinary verified→done card: closing advances
// implemented→verified→done in one step; UNRUN/deferred rows are surfaced prominently;
// trade-offs and prior-state remediation are explicitly prompted.
//
// The irreversible flag only changes the heading wording. Both classes reach this
// card by the same route (implemented + recorded **VERIFY: PASS**) and close the
// same way — the Verified cell is stamped from the recorded model run, the Reviewed
// cell from the human closer — so the body is otherwise identical.
func renderImplementedGateBody(root string, bf *BriefFile, irreversible bool, card gateCard, settled ...humanGateRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", verifyMarker(bf.Brief))
	b.WriteString(renderCardLinks(card))
	if irreversible {
		fmt.Fprintf(&b, "## Human sign-off required (irreversible) — %s\n\n", bf.Brief)
	} else {
		fmt.Fprintf(&b, "## Human sign-off required (verified-by-model at implemented) — %s\n\n", bf.Brief)
	}
	fmt.Fprintf(&b, "**%s**\n\n", bf.Title)

	// Explain the one-step advance: closing moves implemented→verified→done.
	date, runner := evidenceVerifierInfo(bf.Evidence)
	fmt.Fprintf(&b, "**Closing this issue advances `implemented → verified → done` in one step.** ")
	if date != "" && runner != "" {
		fmt.Fprintf(&b, "The recorded model verify pass (Evidence: `%s %s`) becomes the Verified stamp; the human closer becomes the Reviewed stamp.\n\n", date, runner)
	} else {
		fmt.Fprintf(&b, "The recorded model verify pass becomes the Verified stamp; the human closer becomes the Reviewed stamp.\n\n")
	}

	// Preserve the generated identity/transition header. Authored rationale
	// can be as large as the brief itself and must share the section budget,
	// otherwise adding card links can evict the mandatory close prompts.
	head := b.String()
	b.Reset()

	// gate-why
	if gw := strings.TrimSpace(bf.GateWhy); gw != "" {
		fmt.Fprintf(&b, "> **Why you're being asked to sign off:** %s\n\n", gw)
	}

	// why
	if w := strings.TrimSpace(bf.Why); w != "" {
		fmt.Fprintf(&b, "> **Why this work exists:** %s\n\n", w)
	}

	reasons := gateReasons(bf.Risk)
	fmt.Fprintf(&b, "**Gate reason** — `gate: human` because these risk answers are `yes`: %s.\n\n",
		strings.Join(reasons, ", "))

	body := briefBody(bf.Path)
	if prs := prLinks(body); len(prs) > 0 {
		fmt.Fprintf(&b, "**Implemented by:** %s\n\n", strings.Join(prs, ", "))
	}
	rel, err := filepath.Rel(root, bf.Path)
	if err != nil {
		rel = bf.Path
	}
	fmt.Fprintf(&b, "**Brief:** [%s](https://github.com/%s/blob/main/%s)\n\n",
		bf.Brief, verifyRepoSlug(), filepath.ToSlash(rel))
	intro := b.String()

	// Every section below is lifted from the brief and unbounded; each is a
	// cuttable unit for capIssueBody, which keeps the header above and the
	// generated prompts and checklist below whole (#4091).
	sections := []string{intro}
	if len(settled) > 0 {
		sections = append(sections, humanGateWitnessSummary(settled))
	}
	sections = append(sections, verifySections(body, bf.Evidence)...)

	// UNRUN/deferred rows — surfaced prominently.
	if ur := unrunRowsText(bf.Evidence); ur != "" {
		sections = append(sections, "### Deferred / UNRUN rows\n\n"+
			"> Closing accepts these as deferred, or run them first:\n\n"+ur+"\n\n")
	}

	// Trade-offs section
	tradeoffs := strings.TrimSpace(extractSectionByPrefix(body, "Trade-offs"))
	// The prompts statusgen itself generates (nothing lifted from the brief)
	// are warnings the human must see, so they go in the tail, which a cut
	// never touches; only the lifted Trade-offs text is a cuttable section.
	var generated strings.Builder
	if tradeoffs != "" {
		sections = append(sections, "### Trade-offs\n\n"+tradeoffs+"\n\n")
	} else {
		generated.WriteString("### Trade-offs\n\n" +
			"> **TRADE-OFFS: not provided** — the brief has no `## Trade-offs` section. A gate:human card should carry a \"Why we want it / What it limits\" analysis.\n\n")
	}

	// Prior-state remediation prompt for risk-classed (money-path) briefs.
	if bf.Gate == "human" || anyRiskYes(bf.Risk) {
		prior := "### Prior-state remediation\n\n" +
			"**Does this fix leave prior corrupted state that needs remediation?**\n\n"
		// Check if trade-offs section addresses prior state.
		if strings.Contains(strings.ToLower(tradeoffs), "prior") ||
			strings.Contains(strings.ToLower(tradeoffs), "remediation") ||
			strings.Contains(strings.ToLower(tradeoffs), "corrupt") {
			prior += "(See Trade-offs section above for the prior-state assessment.)\n\n"
		} else {
			prior += "> **PRIOR-STATE: unassessed** — the `## Trade-offs` section does not address whether this fix leaves prior corrupted state. Every money-path gate card must answer this question (yes+what / no+why).\n\n"
		}
		generated.WriteString(prior)
	}

	b.Reset()
	b.WriteString(generated.String())
	b.WriteString("### Before you close\n\n")
	b.WriteString("- [ ] Model verify pass is acceptable (Evidence reviewed above)\n")
	if unrunRowsText(bf.Evidence) != "" {
		b.WriteString("- [ ] UNRUN/deferred rows accepted as-is, or run first\n")
	}
	b.WriteString("- [ ] Trade-offs understood and accepted\n")
	if bf.Gate == "human" || anyRiskYes(bf.Risk) {
		b.WriteString("- [ ] Prior-state remediation assessed\n")
	}
	b.WriteString("- [ ] I accept this brief as done (implemented → verified → done)\n\n")
	b.WriteString("Closing this issue marks the brief `done` (Verified: model verifier; Reviewed: `" +
		verifyReviewer + "`). Only a human closer is honored.\n")
	return capIssueBody(head, sections, b.String(), briefLinkAtCommit(root, rel))
}

// verifyIssues computes the newly-eligible verify-gate issues: briefs that are
// gate: human, whose README-row status is exactly `verified`, and whose marker
// is not already in the supplied existing-markers set. Also emits for ANY gate:human
// brief at `implemented` whose Evidence records the strict model verify pass marker
// — so the guarantee "a recorded PASS ⇒ a verify-gate issue exists" holds without
// waiting on a manual implemented→verified README flip. (This generalizes the
// original irreversible-only chicken-and-egg path: irreversible briefs cannot reach
// `verified` without a human sign-off, but the same one-step surfacing is correct for
// every human-gated brief carrying a recorded pass.) Output is sorted by brief id for
// deterministic emission.
func verifyIssues(root string, streams []*Stream, existing map[string]bool) []verifyIssue {
	out := []verifyIssue{}
	for _, s := range streams {
		for _, path := range briefFilePaths(s) {
			bf, ok, err := parseBriefFile(path)
			if err != nil || !ok {
				continue // malformed (reported elsewhere) or legacy/opted-out
			}
			if bf.Gate != "human" {
				continue
			}
			_, num, okName := expectedBriefID(path)
			if !okName {
				continue
			}
			row := findRow(s, num)
			if row == nil {
				continue
			}
			// Path A: standard verified → done gate (existing behavior).
			if row.Status == "verified" {
				// Two-touch model (human:<name>'s decision): the
				// done-close is a DISTINCT acceptance sign-off, separate from the
				// verified-stage human review. It therefore fires for EVERY
				// gate:human + verified brief — including those already carrying a
				// human:<name> at the verified stage. We do NOT filter on
				// hasHumanReviewer; closeVerify appends the acceptance touch without
				// clobbering the prior sign-off.
				marker := verifyMarker(bf.Brief)
				if existing[marker] {
					continue
				}
				card := makeGateCard(root, bf, cardAcceptance)
				held, _ := unroutedHeldLine(bf.Evidence, false)
				out = append(out, verifyIssue{
					Card:              card,
					Brief:             bf.Brief,
					Title:             issueTitle("verify-gate: ", bf.Brief, bf.Title),
					Labels:            []string{"verify-gate"},
					Marker:            marker,
					Body:              renderVerifyWith(root, bf, card),
					AdjudicationRoute: held,
				})
				continue
			}
			// Path B: any gate:human brief stuck at implemented with a recorded model
			// verify pass. The implemented→verified README flip is a manual verify-desk
			// action that does not happen reliably, so a human-gated brief with a
			// recorded pass would otherwise never surface. Emit it here so the human
			// sign-off can advance implemented→verified→done in one step. The strict
			// hasVerifyPass marker is the fail-closed gate — WHICH briefs are eligible
			// is loosened here; WHAT evidence is required is not.
			if row.Status == "implemented" && hasVerifyPass(bf.Evidence) {
				if _, _, _, serr := latestPassSpan(bf.Evidence); serr != nil {
					// The one-step close refuses a record whose latest
					// verdict run latestPassSpan cannot select (#5229), so
					// no card offers that close. The Date/Runner read stays
					// a close-time gate, not an emission gate.
					continue
				}
				settled, clear := humanGateHoldDecision(root, bf)
				if !clear {
					continue
				}
				marker := verifyMarker(bf.Brief)
				if existing[marker] {
					continue
				}
				card := makeGateCard(root, bf, cardAcceptance)
				out = append(out, verifyIssue{
					Card:   card,
					Brief:  bf.Brief,
					Title:  issueTitle("verify-gate: ", bf.Brief, bf.Title),
					Labels: []string{"verify-gate"},
					Marker: marker,
					Body:   renderImplementedGateBody(root, bf, bf.Risk["irreversible"] == "yes", card, settled...),
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Brief < out[j].Brief })
	return out
}

// runVerifyIssues is the --verify-issues entrypoint: emit the eligible-brief
// JSON array to stdout. Returns a process exit code.
func runVerifyIssues(root, markersPath string) int {
	streams, _, err := loadStreams(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	existing, err := loadExistingMarkers(markersPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: reading markers:", err)
		return 1
	}
	issues := verifyIssues(root, streams, existing)
	enc, err := json.MarshalIndent(issues, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	fmt.Println(string(enc))
	return 0
}

// setCell replaces a table cell's trimmed content with newVal while preserving
// its surrounding whitespace, so only the changed token differs in the diff.
func setCell(cell, newVal string) string {
	lead := cell[:len(cell)-len(strings.TrimLeft(cell, " "))]
	trail := cell[len(strings.TrimRight(cell, " ")):]
	return lead + newVal + trail
}

// flipRowToDone rewrites the briefs-table row for brief number num: status →
// done and the Reviewed cell → reviewedStamp. When verifiedStamp is non-empty,
// it also sets the Verified cell (used by the implemented one-step advance
// that stamps both cells in a single write). Every other cell's exact text is
// preserved. Returns an error if the table or row is not found.
func flipRowToDone(raw, num, reviewedStamp, verifiedStamp string) (string, error) {
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		cols := splitRow(line)
		idx := map[string]int{}
		for j, c := range cols {
			idx[strings.ToLower(strings.TrimSpace(c))] = j
		}
		if _, ok := idx["#"]; !ok {
			continue
		}
		if _, ok := idx["brief"]; !ok {
			continue
		}
		if _, ok := idx["status"]; !ok {
			continue
		}
		for k := i + 2; k < len(lines); k++ { // i+1 is the |---| separator
			if !strings.HasPrefix(strings.TrimSpace(lines[k]), "|") {
				break
			}
			cells := splitRow(lines[k])
			if len(cells) < len(cols) {
				continue
			}
			if strings.TrimSpace(cells[idx["#"]]) != num {
				continue
			}
			cells[idx["status"]] = setCell(cells[idx["status"]], "done")
			// Set the Verified cell when provided (implemented one-step path).
			if verifiedStamp != "" {
				if vi, ok := idx["verified"]; ok {
					cells[vi] = setCell(cells[vi], verifiedStamp)
				}
			}
			if ri, ok := idx["reviewed"]; ok {
				// Strictly ADDITIVE (two-touch model): never overwrite existing
				// Reviewed content. If a prior sign-off is recorded (e.g. the
				// verified-stage human review), preserve it byte-for-byte and
				// append a distinguishable acceptance touch; if the cell is empty
				// / em-dash, set the acceptance sign-off directly.
				//
				// The composed cell must ALSO satisfy methodology/19's done-shape
				// lint (brieffile.go: status done needs verifiedCellRe to match,
				// i.e. the cell must START with "YYYY-MM-DD "). When the prior
				// sign-off is itself already dated (e.g. "2026-07-08 human:alex"),
				// appending after it keeps that leading date intact, so existing
				// stays at the front and the acceptance touch trails it. But a
				// prior sign-off can legitimately be UNDATED — a bare "human:alex"
				// is a sanctioned Reviewed-cell value at the verified stage
				// (hasHumanReviewer does not require a date) —
				// and appending after that leaves the cell starting with "human:"
				// instead of a date, which is exactly what the undated-Reviewed-cell case broke
				// (close-verify wrote a value its own --lint then rejected).
				// In that case the new dated stamp must lead instead, with the
				// undated prior preserved as a trailing note.
				existing := strings.TrimSpace(cells[ri])
				switch {
				case normalizeMark(existing) == "":
					cells[ri] = setCell(cells[ri], reviewedStamp)
				case verifiedCellRe.MatchString(existing):
					cells[ri] = setCell(cells[ri], existing+"; accepted "+reviewedStamp)
				default:
					cells[ri] = setCell(cells[ri], reviewedStamp+"; prior "+existing)
				}
			}
			lines[k] = "|" + strings.Join(cells, "|") + "|"
			return strings.Join(lines, "\n"), nil
		}
		return "", fmt.Errorf("no row for #%s in briefs table", num)
	}
	return "", fmt.Errorf("no briefs table found")
}

// closeVerify flips a brief's README row verified → done and stamps the Reviewed
// cell with a dated human sign-off.
//
// Two-stamp model (#1170): before it writes, it reads the Verified cell the done
// row would carry — the README cell on the `verified` path, or the cell it would
// stamp from the brief file's Evidence on the `implemented` path — and the
// brief's Evidence rows, and REFUSES (no write) when either is below the
// methodology/19 verifier floor. The routine drain may verify a human-gated
// brief at a local tier and flip it `verified`; the human done close needs ONE
// floor-tier re-verify stamp landed first. Without this read the flip lands on
// main and its own --lint reddens it after the human has already signed. For ANY gate:human brief at `implemented`
// whose Evidence records a model verify pass, it accepts `implemented` and advances
// in one step: Verified cell stamped from the recorded model verifier + its date,
// Reviewed cell stamped `human:<closer>` + the close date — the recorded independent
// run, not the close time, is what the Verified cell attests. It refuses (error, NO
// write) for any other state, and for an implemented brief lacking either the strict
// **VERIFY: PASS** marker or a Date/Runner Evidence row (fail-closed). On BOTH
// paths it also refuses a PASS contradicted by an un-routed HELD/could-not-check
// row (closeVerifyHeldRefusal); on the verified path it further refuses when the
// most recent recorded verdict is a FAIL (closeVerifyFailRefusal). It never
// touches STATUS.md (single-writer rule) — status-regen regenerates it on the
// resulting push.
func closeVerify(root, briefID string, now time.Time) error {
	readme, updated, _, err := closeVerifyPlan(root, briefID, now)
	if err != nil {
		return err
	}
	return os.WriteFile(readme, updated, 0o644)
}

// closeVerifyPlan is closeVerify without the write: it resolves the ref, runs
// every refusal, and returns the README path, its flipped content and the local
// <stream>/<NN> it resolved to. `statusgen verify-gate-close --dry-run` stops
// here; closeVerify writes the result.
//
// The decision-gate hold (lifecycle-v1 §4.5) runs last, over the README the close
// would write: a gate: human brief reaches done only with a human ruling on its
// decision issue. The close lands on the default branch with no pull request, so
// this is the only network check that sees it.
func closeVerifyPlan(root, briefID string, now time.Time) (readme string, updated []byte, local string, err error) {
	return closeVerifyPlanFor(root, briefID, now, nil)
}

func closeVerifyPlanFor(root, briefID string, now time.Time, adjudication *verifiedAcceptanceAdjudication) (readme string, updated []byte, local string, err error) {
	readme, updated, local, err = closeVerifyFlipPlanFor(root, briefID, now, adjudication)
	if err != nil {
		return "", nil, "", err
	}
	if gerr := closeVerifyDecisionGateFn(root, readme, updated); gerr != nil {
		return "", nil, "", gerr
	}
	return readme, updated, local, nil
}

// closeVerifyFlipPlan is closeVerifyPlan before the decision-gate hold.
func closeVerifyFlipPlan(root, briefID string, now time.Time) (readme string, updated []byte, local string, err error) {
	return closeVerifyFlipPlanFor(root, briefID, now, nil)
}

func closeVerifyFlipPlanFor(root, briefID string, now time.Time, adjudication *verifiedAcceptanceAdjudication) (readme string, updated []byte, local string, err error) {
	// Accept either brief-key form: a brief-v1 <stream>/<NN> id or a brief-v2
	// <cell>:<repo>:<stream>:<NN> id (issue #804), plus the reference grammar's
	// <alias>:<stream>/<NN> and <cell>:<alias>:<stream>/<NN> forms. Any repo
	// alias resolves through docs/streams/graph-repos.yaml and must be THIS
	// tree's own (topology.go) — it is never dropped unread, which flipped a
	// same-numbered local brief for another repo's item.
	briefID, err = resolveLocalBriefRef(root, briefID)
	if err != nil {
		return "", nil, "", err
	}
	streams, _, err := loadStreams(root)
	if err != nil {
		return "", nil, "", err
	}
	streamName, num, ok := strings.Cut(briefID, "/")
	if !ok || streamName == "" || num == "" {
		return "", nil, "", fmt.Errorf("brief id %q is not a <stream>/<NN>, <alias>:<stream>/<NN> or <cell>:<repo>:<stream>:<NN> id", briefID)
	}
	var s *Stream
	for _, st := range streams {
		if st.Name == streamName {
			s = st
			break
		}
	}
	if s == nil {
		return "", nil, "", fmt.Errorf("unknown stream %q", streamName)
	}

	var bf *BriefFile
	for _, path := range briefFilePaths(s) {
		p, ok, err := parseBriefFile(path)
		if err != nil || !ok {
			continue
		}
		if _, n, okName := expectedBriefID(path); okName && n == num {
			bf = p
			break
		}
	}
	if bf == nil {
		return "", nil, "", fmt.Errorf("no brief-v1 file found for %s", briefID)
	}
	if bf.Gate != "human" {
		return "", nil, "", fmt.Errorf("refusing: brief %s gate is %q, not human — not a human sign-off gate", briefID, bf.Gate)
	}
	row := findRow(s, num)
	if row == nil {
		return "", nil, "", fmt.Errorf("no README row for %s", briefID)
	}

	readme = filepath.Join(s.Dir, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		return "", nil, "", err
	}
	// Date-first, matching the repo/CLAUDE.md Reviewed-cell convention
	// ("YYYY-MM-DD human:alex") and every existing row.
	reviewedStamp := now.Format("2006-01-02") + " " + verifyReviewer

	switch row.Status {
	case "verified":
		// Standard path: verified → done. A `verified` row is no licence to
		// skip the Evidence read the implemented path makes: a brief flipped
		// to `verified` over an unresolved hold, or whose record shows a FAIL
		// no later strict PASS answers, must not be closed to `done` with that
		// record standing. So the SAME HELD/could-not-check scan the
		// implemented path runs runs here — keyed on the row's own `verified`
		// claim, NOT on how (or whether) a PASS marker was written — plus the
		// FAIL read, both BEFORE the floor read on the cell the done row will
		// carry (two-stamp model).
		if err := closeVerifyAdjudicatedHold(root, briefID, row.Status, bf, adjudication); err != nil {
			return "", nil, "", err
		}
		if err := closeVerifyFailRefusal(briefID, row.Status, bf.Evidence); err != nil {
			return "", nil, "", err
		}
		if err := closeVerifyFloorRefusal(briefID, bf, row.Verified); err != nil {
			return "", nil, "", err
		}
		out, err := flipRowToDone(string(raw), num, reviewedStamp, "")
		if err != nil {
			return "", nil, "", fmt.Errorf("%s: %w", readme, err)
		}
		return readme, []byte(out), briefID, nil

	case "implemented":
		// One-step path: the implemented→verified README flip is a manual action
		// that does not happen reliably, so verifyIssues surfaces any gate:human
		// brief at `implemented` with a recorded model verify pass. Accept
		// `implemented` here on the same condition — a recorded pass in Evidence —
		// and advance in one write. The strict marker plus the Date/Runner row are
		// the fail-closed gate; loosening WHICH briefs qualify never loosens WHAT
		// evidence is required.
		if !hasVerifyPass(bf.Evidence) {
			return "", nil, "", fmt.Errorf("refusing: brief %s status is %q (not verified) and Evidence has no **VERIFY: PASS** marker — a human-gated brief needs a recorded model verify pass before the human sign-off can advance it", briefID, row.Status)
		}
		if err := closeVerifyAdjudicatedHold(root, briefID, row.Status, bf, adjudication); err != nil {
			return "", nil, "", err
		}
		// The stamp is the latest strict PASS run's (latestPassSpan, the
		// selection verifyflip reads), never an earlier run's: a later FAIL,
		// a loose-form latest verdict or rows after the PASS refuse (#5229).
		if _, _, _, serr := latestPassSpan(bf.Evidence); serr != nil {
			return "", nil, "", fmt.Errorf("refusing: brief %s status is %q and its latest recorded verify run cannot stamp the Verified cell: %v — the stamp is taken from the latest strict **VERIFY: PASS** run only; re-run the Verify table to a recorded **VERIFY: PASS** before the human sign-off", briefID, row.Status, serr)
		}
		date, runner := evidenceVerifierInfo(bf.Evidence)
		if date == "" || runner == "" {
			return "", nil, "", fmt.Errorf("refusing: brief %s has **VERIFY: PASS** but no verifier date/runner found in Evidence table — the latest PASS run needs Date/Runner rows that agree on one date and one runner to stamp the Verified cell", briefID)
		}
		verifiedStamp := date + " " + runner
		// The cell this path is about to WRITE comes from the brief file's
		// Evidence, so the floor read is on that computed stamp (two-stamp model).
		if err := closeVerifyFloorRefusal(briefID, bf, verifiedStamp); err != nil {
			return "", nil, "", err
		}
		out, err := flipRowToDone(string(raw), num, reviewedStamp, verifiedStamp)
		if err != nil {
			return "", nil, "", fmt.Errorf("%s: %w", readme, err)
		}
		return readme, []byte(out), briefID, nil

	default:
		return "", nil, "", fmt.Errorf("refusing: brief %s status is %q, not verified (or implemented with a recorded **VERIFY: PASS**) — nothing to sign off", briefID, row.Status)
	}
}

// closeVerifyHeldRefusal is the HELD/could-not-check read a human done close
// makes BEFORE it writes, on BOTH starting states (verified and implemented):
// a pass claim is not a flip signal while a row not genuinely routed to a
// follow-up still reads HELD/could-not-check.
//
// The scan is unroutedHeldLine — verifyPassHeldContradiction's own line scan,
// same hygiene, same routing rule — run WITHOUT the strict-marker
// precondition. On the implemented path that changes nothing: closeVerify has
// already refused any Evidence lacking the strict **VERIFY: PASS** marker, so
// the two reads coincide. On the verified path it is the point: the README row
// already claims a pass, so a loose-form marker (`**Non-implementer verifier
// run — VERIFY: PASS**`) or no marker at all must not switch the read off.
//
// Where the strict marker is present the refusal text is ONE sentence for both
// paths, so the two can never drift into refusing differently; the
// no-strict-marker variant is reachable from the verified path only.
//
// Supersession by entry (heldScanScope rule 3d,
// https://github.com/medici-finance/assay/issues/4993#issuecomment-7115589994):
// an entry before the last entry that carries a live strict **VERIFY: PASS**
// (entries split at live column-0 `### ` headings, text before the first
// heading the first entry) is not read at all, when that marker's bold is
// exactly **VERIFY: PASS**, no verify verdict whose value is not PASS (any
// value, in any form) follows it anywhere, its heading surely renders, and
// no row of the run the latest PASS credits lies above that heading
// (heldPassRunBelow). That entry and everything after it
// are read in full; the rules below decide every Evidence 3d does not admit.
//
// Otherwise supersession is inferred at ONE granularity only (#1894,
// heldScanScope rule 3): a held row in an earlier `### ` entry is not read
// when the last entry, closing on its own live strict **VERIFY: PASS**,
// re-ran that row — the same
// row key under the same key-column name, in a results table of its own, and
// every row of that key in the entry reads, cell by whole cell, as a
// recognised clean outcome (heldCovered, heldOutcome) — and every other
// earlier hold is such a row too. A later entry that re-ran nothing, re-ran
// other rows, or wrote anything but a clean outcome for the held row (a
// placeholder, a carry-forward, a note after the outcome, a zero count, an
// expectation in place of a result) replaces nothing. An earlier hold in
// prose, an entry-level verdict or a note that names no row is dropped only
// when the last entry re-ran EVERY row key of EVERY earlier entry clean and
// every earlier results row is aligned and keyed: the earlier entries are then
// superseded as wholes (#3841). Partial coverage keeps every entry read.
// Inside one entry it is NOT inferred: a
// HELD/could-not-check row under the same heading stays live after a later
// table runs that row green, because nothing ties the later row to the earlier
// one. There the verifier who resolves a hold strikes the earlier line through
// (`~~…~~`, which the scan strips) or routes it to a named follow-up; an
// unstruck, unrouted hold refuses by design.
//
// Rule 3c (the latest PASS run only, #4294) is NOT read here: close-verify
// runs no witness check on the run 3c would stop at, so it keeps rules 3a,
// 3b and 3d. verifyflip and the reconcile fold read 3c through flipHeldRefusal.
func closeVerifyHeldRefusal(briefID, status, evidence string) error {
	return heldRefusal(briefID, status, evidence, false)
}

// flipHeldRefusal is the verified flip's held read (statusgen/49): the Result
// cells of the credited run only (flipRunHeld, flipreader.go), never a scan of
// the whole Evidence entry as text. run is the run flipLatestPass selected.
// Only verifyflip (flipEvidenceDecision) and the reconcile fold call it; both
// also refuse unless that run carries a passing witness for every Verify row.
// close-verify keeps the whole-entry scan (closeVerifyHeldRefusal).
func flipHeldRefusal(briefID, verify, run string) error {
	return flipRunHeldRefusal(briefID, verify, run)
}

// heldRefusal is close-verify's whole-entry held refusal.
func heldRefusal(briefID, status, evidence string, latestRun bool) error {
	held, why := unroutedHeldLine(evidence, latestRun)
	if !held {
		return nil
	}
	if hasVerifyPass(evidence) {
		return fmt.Errorf("refusing: brief %s carries **VERIFY: PASS** but Evidence also reads %q on a row not marked deferred — a PASS marker is not a flip signal while a non-deferred row still says HELD/could-not-check", briefID, why)
	}
	return fmt.Errorf("refusing: brief %s status is %q, which claims a pass, but Evidence reads %q on a row not marked deferred and carries no strict **VERIFY: PASS** marker — a %q row is not a flip signal while a non-deferred row still says HELD/could-not-check", briefID, status, why, status)
}

// closeVerifyFailRefusal refuses a human done close whose Evidence records a
// FAIL that no later strict **VERIFY: PASS** marker answers. It refuses when
// EITHER read says so:
//
//   - lastVerifyVerdict is FAIL (the most recent verdict token of any form);
//   - verdictFailAfterStrictPass: some FAIL token of any form occurs after the
//     last strict **VERIFY: PASS** marker (or anywhere, when there is none).
//
// A brief that failed, was reworked and then recorded a strict PASS closes;
// one whose latest recorded run failed does not, whatever its README row says.
//
// It runs on the verified path. The implemented path needs no separate read
// for the FAIL-only case — it already refuses any Evidence without a strict
// **VERIFY: PASS** marker — and is deliberately left unchanged here.
//
// Why two reads. lastVerifyVerdict's stated limit — a verdict token inside
// ordinary prose still reads as a verdict — cuts BOTH ways: a prose FAIL
// mention after a real PASS reads as a fail (refuses: the closed direction),
// but a prose PASS mention after a real FAIL ("will record VERIFY: PASS once
// green") reads as a pass, which alone would let the close through.
// verdictFailAfterStrictPass closes that open direction: only the strict bold
// marker can answer a FAIL, and a prose PASS never can. Either read refusing
// refuses; the remedy is a recorded strict **VERIFY: PASS** after the FAIL, or
// striking the superseded FAIL through.
func closeVerifyFailRefusal(briefID, status, evidence string) error {
	if lastVerifyVerdict(evidence) == verdictFail || verdictFailAfterStrictPass(evidence) {
		return fmt.Errorf("refusing: brief %s status is %q but its Evidence records a VERIFY: FAIL that no later strict **VERIFY: PASS** marker answers — a failed run is not a flip signal; re-run the Verify table to a recorded **VERIFY: PASS** before the human sign-off", briefID, status)
	}
	return nil
}

// verdictFailAfterStrictPass reports whether a FAIL verdict token of ANY form
// (verifyVerdictRe) occurs after the last strict bold **VERIFY: PASS** marker
// (verifyVerdictBoldRe), or anywhere when the Evidence has no strict PASS.
// Positions are compared in document order, within a line by offset. Fenced
// code, blockquotes and struck-through spans are stripped first — the same
// hygiene lastVerifyVerdict applies — so a quoted or retracted FAIL is not
// read as a live one. A PASS token that is not in the strict bold form never
// answers a FAIL: that asymmetry is what keeps prose from opening the gate.
func verdictFailAfterStrictPass(evidence string) bool {
	failOpen := false
	inFence := false
	for _, line := range strings.Split(evidence, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(trimmed, ">") {
			continue
		}
		line = strikethroughRe.ReplaceAllString(line, "")
		type ev struct {
			pos      int
			strictOK bool // a strict bold PASS marker starts here
		}
		var evs []ev
		for _, m := range verifyVerdictBoldRe.FindAllStringSubmatchIndex(line, -1) {
			if line[m[2]:m[3]] == "PASS" {
				evs = append(evs, ev{m[0], true})
			}
		}
		for _, m := range verifyVerdictRe.FindAllStringSubmatchIndex(line, -1) {
			if line[m[2]:m[3]] == "FAIL" {
				evs = append(evs, ev{m[0], false})
			}
		}
		sort.Slice(evs, func(i, j int) bool { return evs[i].pos < evs[j].pos })
		for _, e := range evs {
			failOpen = !e.strictOK
		}
	}
	return failOpen
}

// closeVerifyFloorRemedy is the two-stamp remedy every floor refusal names, so
// the card comment the close workflow relays tells the human exactly what lands
// before the card is closed again. It is spelled once here and once in the
// --lint PROBLEM text (brieffile.go); the two must keep saying the same thing.
const closeVerifyFloorRemedy = "a human done close needs a floor-tier re-verify stamp first (two-stamp model, methodology/19): " +
	"re-run the Verify table at a floor-tier runner (a strong-tier model or a confirmed human), append its " +
	"Evidence rows, re-stamp the Verified cell \"YYYY-MM-DD <runner>\" with that pass leading the cell, then " +
	"close the card again"

// closeVerifyFloorRefusal is the verifier-floor read a human done close makes
// BEFORE it writes (two-stamp model, #1170). verifiedCell is the Verified cell
// the done row would carry; bf.Evidence is the brief file's own record of who
// ran each row. It applies the SAME two predicates --lint applies at done
// (verifierFloorFailure on the cell, evidenceFloorFailure on the rows), so a
// flip this accepts is one the lint on main accepts too. The error text names
// the runner, the floor, and the remedy, and always carries the phrase
// "verifier floor" — the close workflow keys its reopen-and-comment branch on
// that phrase, so it must not be reworded away.
//
// Scope is every gate:human brief closeVerify handles, the ruling's literal
// scope: one floor-tier stamp before the human close. That is deliberately ONE
// step wider than the lint, which exempts an irreversible brief from the floor
// because the human-at-verified rule already governs it — a wider refusal here
// can only send a brief back for a re-verify, never land a red flip.
func closeVerifyFloorRefusal(briefID string, bf *BriefFile, verifiedCell string) error {
	if reason, failed := verifierFloorFailure(verifiedCell); failed {
		runner := ""
		if m := verifiedTokenRe.FindStringSubmatch(verifiedCell); m != nil {
			runner = m[1]
		}
		return fmt.Errorf("refusing: brief %s is gate: human but its Verified cell %q names runner %q, which does not clear the verifier floor (%s) — %s",
			briefID, verifiedCell, runner, reason, closeVerifyFloorRemedy)
	}
	if reason, failed := evidenceFloorFailure(bf.Evidence); failed {
		return fmt.Errorf("refusing: brief %s is gate: human but its ## Evidence records rows run only below the verifier floor with no floor-tier re-run curing them (%s) — the Verified cell %q does not speak for those rows — %s",
			briefID, reason, verifiedCell, closeVerifyFloorRemedy)
	}
	return nil
}

// runCloseVerify is the --close-verify entrypoint. Returns a process exit code;
// a refusal (bad state) exits non-zero with NO file write.
func runCloseVerify(root, briefID string) int {
	if err := closeVerify(root, briefID, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	fmt.Printf("marked %s done (Reviewed: %s)\n", briefID, verifyReviewer)
	return 0
}
