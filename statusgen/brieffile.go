package main

import (
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"

	"crypto/sha256"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"gopkg.in/yaml.v3"
)

// BriefFile is the validated frontmatter of a `schema: brief-v1` brief file.
// Validation is OPT-IN: only files whose frontmatter carries the `schema: brief-v1`
// marker are parsed here. Legacy briefs (no frontmatter, or a different schema)
// are exempt and produce no output — see parseBriefFile.
// floorLintRemedy is the two-stamp remedy the verifier-floor PROBLEMs name
// (#1170): the routine verify drain may run at a local tier and flip a
// human-gated brief `verified`, but ONE floor-tier re-verify stamp lands before
// the human done close — the close workflow refuses without it. Spelled once
// here and once in closeVerifyFloorRemedy (verifyissues.go), the refusal the
// close relays onto the card; the two must keep saying the same thing.
const floorLintRemedy = "remedy (two-stamp model): the routine drain may verify at a local tier, but before the human done close " +
	"a floor-tier runner re-verifies — re-run the Verify table, append its Evidence rows, re-stamp the Verified cell " +
	"\"YYYY-MM-DD <runner>\" with that pass leading the cell — then close the card again"

type BriefFile struct {
	Path     string
	Brief    string // "<stream>/<NN>", e.g. "example-app/01"
	Title    string
	Wave     int
	Depends  []string // typed IDs "<stream>/<NN>"
	Unblocks []string // typed IDs "<stream>/<NN>"
	Effort   string   // S | M | L
	Gate     string   // model | human
	GateWhy  string   // optional prose: WHY this brief is risk-gated (gate-why-rationale)
	Why      string   // optional prose: WHY this work exists at all — human-justifiable motivation
	Value    string   // optional worth signal: low | med | high; "" = absent (== med)
	// Domain is the optional brief-v1 `domain:` field — the Cynefin domain of
	// the work: clear | complicated | complex | chaotic. "" when absent, which
	// defaults to "complicated" (the safe Ordered default) for the ToC↔Cynefin
	// switch (agentic-metrics/10); a wrong TYPE is a parse error, a present-but-
	// unrecognized value is a lint PROBLEM. The --cynefin view surfaces an absent
	// value as Disorder (untagged — the author should classify), so absence is
	// operationally treated as complicated but reported as un-classified.
	Domain        string
	Risk          map[string]string
	Issues        []int
	DecisionIssue int // optional; the GitHub issue # for the open needs-decision issue
	// Ruling is the optional `ruling:` key: the link to the comment on the
	// decision issue that records the human's ruling, in the issue-comment URL
	// grammar of registers-v1 §7.5 (decisionruling.go rulingURLGrammar). "" when
	// absent. Only its TYPE is checked at parse; whether it is well formed, points
	// at decision-issue, and (online) was written by a mapped human who names the
	// brief is the gate:human transition check's business (decisiongatehold.go).
	Ruling   string
	Schema   string
	Authored string
	Sources  []string
	// ExecTier is the optional brief-v1 `exec-tier:` field — "any" or "strong";
	// "" when absent (treated as "any"). Signals a minimum execution-model tier
	// to the dispatcher; a marker in Next-up, never a score input.
	ExecTier string
	// ExecTierWhy is the optional one-line rationale for exec-tier: strong —
	// which derivation question(s) it answered yes and why.
	// NOTICEd when exec-tier: strong but exec-tier-why is absent or empty.
	ExecTierWhy string
	// IndependenceOverride is the optional `independence-override:` key: the
	// recorded, human-authorized override of the committer-identity cross-check's
	// hard PROBLEM for one brief (measured-status/05; attribution.go,
	// independenceOverrideRefusal). "" when absent. Only its TYPE is checked at
	// parse; its grammar, the named human, and who committed it are checked by
	// attributionProblems, and only when the brief actually fails that check.
	IndependenceOverride string
	// BlockedBy is the optional brief-v1 `blocked-by:` field — "env" when the
	// brief is blocked on infrastructure/environment; "" when absent (marks the env-blocked segment in the segmented Awaiting board).
	BlockedBy string
	// HomedIn is the optional brief-v1 `homed-in:` field — "<owner>/<repo>" when
	// the brief's deliverable lives in ANOTHER repo than the board that renders
	// it (a de-housing); "" when absent, the default (a normal in-repo brief). A
	// present value excludes the brief from THIS board's Next-up eligibility and
	// carries the target repo on the tracking row, so a cross-repo dispatcher
	// reads the right target instead of burning a slot to discover the mis-route.
	// A wrong TYPE is a parse error; a present-but-malformed shape is a hard
	// PROBLEM in checkBriefFiles. NEVER a Next-up score input (F-09 scope note).
	HomedIn string
	// DeliverableRepo is the optional brief-v1 `deliverable_repo:` field — an
	// ALIAS (a docs/streams/graph-repos.yaml key) naming the repo this brief's
	// deliverable lands in, when that differs from the repo the brief FILE
	// lives in. "" when absent. A wrong TYPE is a parse error; the sibling-
	// merge detector (siblingmerge.go) resolves the alias through the
	// registry itself.
	DeliverableRepo string
	// TrackedIn is the optional brief-v1 `tracked-in:` list — `<alias>#<N>`
	// refs naming a sibling ISSUE this brief is tracked by (the withheld-
	// identifier shape, key k2 in siblingmerge.go). nil when absent. A wrong
	// TYPE (not a list of strings) is a parse error; the `§3.3` shape is
	// checked semantically.
	TrackedIn []string
	// Delivery is the optional brief-v1 `delivery:` list of structured
	// delivery claims — see model.go's DeliveryClaim. nil when absent. Only
	// the SHAPE (a list of
	// mappings carrying in/covers/note) is parsed here; the full
	// delivery-claim lint is a separate, not-yet-shipped follow-up.
	Delivery []DeliveryClaim
	// Measures is the optional brief-v1 `measures:` field — the name of the
	// process queue this brief instruments. nil when absent (the neutral
	// default: not an instrumentation brief), non-nil when present, including
	// the empty string. Feeds the drain-before-instrument eligibility gate.
	Measures *string
	// SplitFrom is the optional brief-v1 `split-from:` field — the in-repo
	// `<stream>/<NN>` id of the brief THIS brief was split off from. "" when
	// absent, the default (a brief that is not a split child). Splitting is
	// authoring, and a split must not silently DOWNGRADE risk: the split-flag
	// conservation gate (splitflags.go) reads this so a child's gate/risk flags
	// can be checked against the parent it names, even across streams or when the
	// numeric-stem lineage (02a from 02) is not what encodes the parentage. A
	// wrong TYPE is a parse error; the ref grammar and the conservation check live
	// in splitflags.go, not here (same split satisfies:/design: use).
	SplitFrom string
	// Withdrawal is the OPTIONAL withdrawn-status record (withdrawn.go): the
	// `withdrawn-date:`, `withdrawn-reason:` and `superseded-by:` keys, which
	// exist only in schema brief-v3 and are parsed only there (on brief-v1/v2
	// they are tolerated unknown keys). nil when none is present or the file is
	// not brief-v3.
	// A wrong TYPE is a parse error; the pairing with the README `withdrawn`
	// Status cell and the successor-ref resolution are checked in
	// checkBriefFiles, where the README row and the tree are in hand.
	Withdrawal *Withdrawal
	// Satisfies is the optional brief-v1 `satisfies:` list (registers-v1 §6.5):
	// the requirements this brief was written against, as REQ-<slug> /
	// <alias>:REQ-<slug> references. RESERVED, not gating — the refs are parsed
	// and shape-validated and a NOTICE says so, but an absent list is never
	// flagged and no traceability is enforced from it. A wrong TYPE is a parse
	// error; a present-but-malformed ref is a PROBLEM in checkBriefFiles.
	Satisfies []string
	// Design is the optional brief-v1 `design:` key (sdlc/05): a typed reference
	// DR-<slug> to the design-decision record this brief was approved against, kept
	// under docs/streams/decisions/. "" when absent. The design-approval gate
	// (designgate.go) reads it: a risk-gated brief authored after the cutover may
	// not sit at in-progress-or-later without a design record that dereferences. A
	// wrong TYPE is a parse error; the ref grammar and the dereference are checked
	// in designgate.go, not here (the same split satisfies:/Satisfies uses).
	Design string
	// Budget is the optional brief-v1 `budget:` key, beside `effort:`: the spend
	// the brief is sized to, WITH its unit (`400k tokens`, `25 USD`). nil when
	// absent — the neutral default, meaning no budget checkpoint applies. The raw
	// scalar is kept as written (a bare YAML number is stringified) so a unitless
	// `budget: 400` reaches the semantic check and is flagged by value, rather
	// than dying as a type error that would hide every other check on the brief.
	// The grammar lives in costoutcome.go.
	Budget *string
	// Outcome is the optional brief-v1 `outcome:` key: the id of the requirement
	// in the requirement register (registers-v1 §6) whose outcome this brief is
	// meant to move, or the literal `none`. nil when absent. A wrong TYPE is a
	// parse error; the grammar and the register dereference live in
	// costoutcome.go, and the absence NOTICE for post-cutover briefs lives in
	// lifecyclelint.go.
	Outcome *string
	// OutcomeRevision is the optional brief-v1 `outcome-revision:` key: the
	// approved product target revision of Outcome this brief was selected
	// against (statusgen/23). nil when absent — an unbound brief, which a
	// product-binding assessment reports as unknown, never aligned. It binds
	// only a named outcome; outcomeRevisionProblem checks its grammar.
	OutcomeRevision *string
	// Consumers is the optional brief-v1 `consumers:` list (brief-rule 9): the
	// readers of a shared value this brief changes,
	// each routed `<site>: fixed-here | follow-up <stream>/<NN> | out-of-scope
	// (<why>)`. Every entry is an implementer-written CLAIM, corroborated by
	// consumers.go — never treated as true because it is present.
	Consumers []string
	// ConsumersProse holds a `consumers:` written as a paragraph instead of a
	// routed list. Kept rather than rejected so the lint can say what is wrong
	// with it; a scalar here is NOT a parse error (several briefs on main use
	// the prose form and a hard error would red-gate the whole board).
	ConsumersProse string
	// ParallelStreams is the OPTIONAL brief-v1 `parallel-streams:` list
	// (methodology/43): the declared shards of an intra-brief split, each a
	// name plus the file globs that shard owns. nil when absent, which is the
	// default and means one worker per brief — the behaviour every existing
	// brief already has. Presence is the brief's explicit opt-in to a split; it
	// is a REQUEST, never an approval, and `statusgen shardcheck` is what
	// decides whether the split may actually be dispatched (shardcheck.go).
	ParallelStreams []ParallelStream
	Evidence        string // body of the `## Evidence` section (between it and the next `## `)
	Verify          string // body of the `## Verify` section (prefix-matched; decorated headings allowed)
	Body            string // full markdown body after the frontmatter (decision-reflection check)
	bodyLineOffset  int    // number of lines before Body in the original document
	// DeclaredPaths are the repo-relative paths a brief names on the `files:` line
	// of its `## Context` section — the paths it declares it will touch. Parsed by
	// extractContextDeclaredPaths; the mistake-proofing/01 cross-read compares them
	// against the risk-path classifier (riskfilescrossread.go), and briefs 03/05
	// build on the same parse. nil when the line is absent/empty/unparseable, which
	// DeclaredPathsFound distinguishes from a genuinely empty declaration.
	DeclaredPaths []string
	// DeclaredPathsFound is true only when a `files:` line was present AND yielded
	// at least one path. false is a COULD-NOT-CHECK for any consumer — never round
	// it up to "no risky paths" (docs/three-state-instrument-rule.md).
	DeclaredPathsFound bool
	// DeclaredEntriesRaw are every `files:` token the label line names, UNFILTERED
	// by path shape — unlike DeclaredPaths, a dotless entry (a top-level `Makefile`,
	// a bare directory name) is kept. Parsed by extractContextDeclaredEntriesRaw.
	// coverage.go's witnessScope uses this, never DeclaredPaths: a witness scope
	// must know about EVERY entry a brief declares, resolvable or not, so an entry
	// that names nothing real can force the conservative fallback
	// (declaredEntryResolves) instead of silently narrowing the scope by omission
	// (round-3 F6, security pr1682-S6). DeclaredPaths stays the path-shape-filtered
	// view the mistake-proofing/01 cross-read and the obligation-derivation lint
	// rely on, where a bare symbol name in a backticked span must not be mistaken
	// for a declared path.
	DeclaredEntriesRaw []string
	// DeclaredEntriesRawFound mirrors DeclaredPathsFound for DeclaredEntriesRaw:
	// true only when the `files:` label line was present AND yielded at least one
	// entry, raw or not.
	DeclaredEntriesRawFound bool

	// ---- brief-v2 reserved keys (derived-board/03) ----
	// These are populated ONLY for `schema: brief-v2` files. All are OPTIONAL under
	// v2 except `version` (defaults to 1 when absent). They are PARSED, type-checked
	// and lint-validated here; their GATING behaviour is deferred to the graph
	// stream — reserved, not gating (docs/dependency-graph-design.md §3.6).

	// Version is the brief-v2 `version:` field — the brief's own revision, 1 at
	// authoring, bumped by every edit to Task or Verify after first dispatch.
	// 0 for a brief-v1 file (the field does not exist there). A witness recorded
	// against a version that no longer matches the brief's demotes to unknown in
	// the lifecycle fold (lifecycle.go).
	Version int
	// Gates are the brief-v2 `gates:` reserved edges — must-precede edges that are
	// not build-deps. Every entry carries a required type and reason. nil when
	// absent. Reserved: parsed and validated, never gating in this binary.
	Gates []GraphEdge
	// Feathers are the brief-v2 `feathers:` reserved edges — cross-repo / cross-
	// stream edges. A scalar entry defaults to type build-dep with no reason. nil
	// when absent. Reserved: parsed and validated, never gating in this binary.
	Feathers []GraphEdge
	// ID is the brief-v2 `id:` field — a uuid v4 minted once at authoring, the
	// stable key a fact log or executor references across renames and re-homes.
	// "" when absent (OPTIONAL under v2). A duplicate id across the tree is a
	// PROBLEM (checkBriefFiles).
	ID string
	// Supersedes are the brief-v2 `supersedes:` refs — object lineage (split or
	// re-baselined briefs). nil when absent. Each ref is validated against the
	// §3.3 grammar.
	Supersedes []string
	// VerifyRows are the brief-v2 optional per-Verify-row identity records
	// (`verify:` frontmatter list of {id, target}) — the verify substrate a row
	// runs against. nil when absent. Shape-only validation under v2.
	VerifyRows []VerifyRowMeta

	// brief-v4 (milestone-support/04, briefv4.go). TypedID is the authored
	// colon-only definition id <cell>:<repo>:<stream>:b-<NN>; Brief then holds the
	// derived compatibility fullId. RequiresMilestones are the exact versioned
	// milestone start requirements as written (nil when absent, empty when
	// explicitly none). RefSelectors keep each depends:/unblocks: entry as written
	// beside its normalized <stream>/<NN> key in Depends/Unblocks.
	TypedID            string
	RequiresMilestones []string
	RefSelectors       []BriefRefSelector

	// Handoffs are the `handoffs:` entries (graph-execution/45, handoffs.go):
	// brief-v2 and later only; nil when absent.
	Handoffs []BriefHandoff
}

var (
	// brief-NN or brief-NNa, optionally followed by a -slug, then .md.
	briefNameRe = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)

	// HTML comment block (the Evidence contract comment); stripped before
	// checking whether the section has any real content. An unterminated
	// comment (`<!--` with no closing `-->`) is stripped to end-of-input — it
	// consumes the rest of the section, so it cannot masquerade as content.
	// That end-of-input reading is right for the CONTENT check only: row
	// parsers use stripRowComments (htmlcomment.go), which never drops text
	// after an unterminated opener (#1939). TestCommentStripSitesAllowList
	// keeps this regexp confined to evidenceHasContent.
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)

	// briefSchemaCurrent is the base brief schema version; recognizedBriefSchemas
	// is the full set THIS binary validates (brief-v1 and, from derived-board/03,
	// brief-v2). briefSchemaFamilyPrefix is the shared prefix of the brief-schema
	// family (`brief-v1`, `brief-v2`, and any future `brief-v3`, …). A value with
	// this prefix that is NOT in recognizedBriefSchemas fails CLOSED in
	// parseBriefFile (#271) — a tree on a schema this statusgen predates is
	// refused, not misread — whereas a value outside the family (contract-v1,
	// placeholder-v1, …) stays exempt.
	briefSchemaCurrent = "brief-v1"
	briefSchemaV2      = "brief-v2"
	// briefSchemaV3 is brief-v2 plus the off-path `withdrawn` status keys
	// (withdrawn-date / withdrawn-reason / superseded-by, withdrawn.go). Every
	// brief-v2 rule applies to it unchanged — see isBriefV2Family.
	briefSchemaV3 = "brief-v3"
	// briefSchemaV4 is brief-v3 plus the negotiated typed-reference surface
	// (milestone-support/04, briefv4.go): the colon-only `b-` definition id, a
	// REQUIRED explicit `version:` and `id:`, the optional `requires-milestones:`
	// start requirements, and optional exact `@<version>` selectors on brief refs.
	// It is statusgen-local syntax, deliberately NOT in briefdoc.SchemaVersions:
	// that list is also desk-tools' advertisement, and desk-tools does not read
	// `b-` ids, so it must keep refusing a brief-v4 record (newbrief negotiates).
	briefSchemaV4           = "brief-v4"
	briefSchemaFamilyPrefix = "brief-v"

	// Required frontmatter keys. `schema` is intentionally absent: its presence
	// (== brief-v1) is the opt-in gate in parseBriefFile, so it is always present
	// by the time these are checked.
	requiredBriefKeys = []string{
		"brief", "title", "wave", "depends", "unblocks", "effort",
		"gate", "risk", "issues", "authored", "sources",
	}
	// The risk questions are owned by briefdoc; these are projections of that one list.
	canonicalRiskKeys = briefdoc.RiskKeys()
	canonicalRiskSet  = riskKeySet(canonicalRiskKeys)
	validEffort       = map[string]bool{"S": true, "M": true, "L": true}
	validGate         = map[string]bool{"model": true, "human": true}
	// validExecTier is the allowed set for the optional brief-v1 `exec-tier:` field.
	// Absence ("") is always allowed (defaults to "any").
	validExecTier = map[string]bool{"any": true, "strong": true}
	// validValue is the allowed set for the optional brief-v1 `value:` field.
	// Absence ("") is always allowed (defaults to med at scoring time); only a
	// PRESENT-but-unrecognized value is a PROBLEM.
	validValue = map[string]bool{"low": true, "med": true, "high": true}
	// validDomain is the allowed set for the optional brief-v1 `domain:` field
	// (Cynefin classification, agentic-metrics/10). Absence ("") is always
	// allowed and defaults to defaultDomain at read time; only a PRESENT-but-
	// unrecognized value is a PROBLEM (echoed in the message).
	validDomain = map[string]bool{"clear": true, "complicated": true, "complex": true, "chaotic": true}
	// validBlockedBy is the allowed set for the optional brief-v1 `blocked-by:`
	// field. Absence ("") is always allowed (defaults to
	// "" = not blocked); only a PRESENT-but-unrecognized value is a PROBLEM.
	validBlockedBy = map[string]bool{"env": true}
	// validMeasuresQueue is the set of process queues statusgen actually knows
	// how to measure, for the optional brief-v1 `measures:` field
	// (drain-before-instrument). Absence is always allowed (nil = not an
	// instrumentation brief); a PRESENT-but-unrecognized name is a hard PROBLEM
	// — typo protection, because the runtime gate treats an unreadable queue as
	// could-not-check and holds the brief back, and a silent no-op there would
	// be the worst of both worlds.
	//
	// ONE queue is wired today. Do not add names here speculatively: a name in
	// this map is a promise that a depth and a threshold exist for it.
	validMeasuresQueue = map[string]bool{"verification-debt": true}

	// recognizedBriefSchemas is the set of brief-schema-family versions this
	// binary parses and validates. Anything with the brief-v* prefix outside this
	// set fails CLOSED (#271). Kept sorted for stable lint messages via
	// recognizedBriefSchemaList.
	recognizedBriefSchemas = func() map[string]bool {
		schemas := map[string]bool{}
		for _, schema := range briefdoc.SchemaVersions() {
			schemas[schema] = true
		}
		schemas[briefSchemaV4] = true // statusgen-local; see briefSchemaV4
		return schemas
	}()
)

// recognizedBriefSchemaList returns the recognized brief-schema-family versions,
// sorted, for a stable "validates only …" lint message.
func recognizedBriefSchemaList() string {
	names := make([]string, 0, len(recognizedBriefSchemas))
	for k := range recognizedBriefSchemas {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// validHomedInShape reports whether v is a well-formed `<owner>/<repo>` value
// for the optional brief-v1 `homed-in:` field: exactly one "/", both sides
// non-empty, and no whitespace anywhere. It deliberately does NOT check the
// value against a repo allowlist — statusgen has no such list and must not
// couple to one; the shape is all that can be validated locally.
func validHomedInShape(v string) bool {
	if strings.ContainsAny(v, " \t\n\r") {
		return false
	}
	owner, repo, found := strings.Cut(v, "/")
	if !found || owner == "" || repo == "" {
		return false
	}
	// A second "/" leaves it in `repo`, e.g. "a/b/c" → owner "a", repo "b/c".
	return !strings.Contains(repo, "/")
}

// measuresQueueNames lists the wired queue names, sorted, for lint messages.
func measuresQueueNames() []string {
	names := make([]string, 0, len(validMeasuresQueue))
	for k := range validMeasuresQueue {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// minWhySubstanceLength is the floor on a present why:'s trimmed length —
// below this it reads as a placeholder ("." or "TODO"), not a
// rationale. Chosen well under a genuine one-line justification (the shortest
// real example on file runs well over 100 characters) so it only catches
// content-free stand-ins, never a terse-but-real answer.
const minWhySubstanceLength = 25

// normalizeForDupCheck lowercases s and collapses every run of non-alphanumeric
// characters to a single space, so punctuation/casing differences don't hide a
// title restated as a why (or vice versa).
func normalizeForDupCheck(s string) string {
	var b strings.Builder
	prevSpace := true // trims leading separators for free
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
			prevSpace = false
		} else if !prevSpace {
			b.WriteRune(' ')
			prevSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// whySubstanceIssue reports why a PRESENT why: fails the substance floor
// or "" if it clears it. Two failure modes, both content-free
// inputs that a presence-only check cannot distinguish from real rationale:
//   - too short to be a rationale (e.g. "." or "TODO").
//   - a substring of, or near-identical to, the brief's own title — a restated
//     title carries the "what" a reader already has, not the "why" the field
//     exists for.
//
// This stays a floor, not a rewrite of the field's semantics: it rejects only
// the cheapest content-free inputs, never a genuine short rationale that
// merely shares wording with the title.
func whySubstanceIssue(why, title string) string {
	trimmed := strings.TrimSpace(why)
	if len(trimmed) < minWhySubstanceLength {
		return fmt.Sprintf("only %d characters (want at least %d) — reads like a placeholder, not a rationale", len(trimmed), minWhySubstanceLength)
	}
	normWhy := normalizeForDupCheck(why)
	normTitle := normalizeForDupCheck(title)
	if normWhy != "" && normTitle != "" && (normWhy == normTitle || strings.Contains(normTitle, normWhy) || strings.Contains(normWhy, normTitle)) {
		return "restates the title instead of giving independent rationale"
	}
	return ""
}

// decisionIssueRefInBody reports whether the brief body text references a
// specific GitHub issue number (e.g., "#42") with a digit-boundary check: the
// reference must not be followed by another digit, so a brief's "#8" won't
// falsely match an unrelated "#88" (substring
// prefix-collision). Matches "#<num>" followed by a non-digit or end-of-text.
func decisionIssueRefInBody(body string, issueNum int) bool {
	// Compile per call: issue numbers are small and this runs at lint time, not
	// in a hot loop.
	re := regexp.MustCompile(fmt.Sprintf("#%d(?:[^0-9]|$)", issueNum))
	return re.MatchString(body)
}

// briefFilePaths returns the sorted brief-*.md paths in a stream directory.
//
// It reads the directory with os.ReadDir rather than filepath.Glob. Glob
// interprets the WHOLE joined path as a pattern, so a stream directory whose
// name contains an unbalanced glob metacharacter (e.g. `foo[bar`) makes
// filepath.Glob(filepath.Join(s.Dir, "brief-*.md")) return ErrBadPattern with
// zero matches — and the discarded error meant that stream's briefs silently
// vanished from every consumer (a could-not-check rendered as "no briefs here",
// docs/three-state-instrument-rule.md, sub-rule 1). os.ReadDir treats the name
// literally, so that blind spot cannot occur. s.Dir was already proven readable
// at load time (loadStreams stat'd and parsed its README.md), so a read error
// here is not expected; return nothing rather than a partial list.
func briefFilePaths(s *Stream) []string {
	entries, err := readDirMemo(s.Dir)
	if err != nil {
		return nil
	}
	var matches []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if name := e.Name(); strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md") {
			matches = append(matches, filepath.Join(s.Dir, name))
		}
	}
	sort.Strings(matches)
	return matches
}

// expectedBriefID derives the canonical brief ID (<dirname>/<NN>) from a file
// path. ok is false when the basename is not a brief-<NN>[-slug].md file.
func expectedBriefID(path string) (id, num string, ok bool) {
	m := briefNameRe.FindStringSubmatch(filepath.Base(path))
	if m == nil {
		return "", "", false
	}
	num = m[1]
	return filepath.Base(filepath.Dir(path)) + "/" + num, num, true
}

// parseBriefFile reads a brief file and returns its validated frontmatter.
//
// Return contract:
//   - (nil, false, nil)  — exempt: no frontmatter, or a frontmatter block that
//     carries no `schema:` key at all (legacy).
//   - (nil, false, err)  — opted-in but malformed, OR a present `schema:` whose
//     value this binary does not recognize (schema evolution fails CLOSED, #271):
//     unreadable, bad YAML, a missing/ill-typed required field, or an unknown
//     schema. err is already prefixed with the path.
//   - (bf,  true,  nil)  — opted-in and structurally valid; semantic checks in
//     checkBriefFiles still apply.
//
// Callers MUST test err before ok.
func parseBriefFile(path string) (*BriefFile, bool, error) {
	defer perfEnter("parse")() // the read + memo lookup, even when the memo answers
	return parseBriefFileUnrecorded(path)
}

// parseBriefFileUnrecorded is parseBriefFile without the perf phase marker. The
// phase stack (perfEnter) belongs to one goroutine, so the concurrent readers in
// parseBriefFilesAhead call this and record one "parse" phase around all of them.
func parseBriefFileUnrecorded(path string) (*BriefFile, bool, error) {
	// Memo on (path, content-hash). Measured before this cache: one --lint made 3,351
	// parseBriefFile calls over 172 distinct paths — up to 23 re-parses of a single file —
	// because the thirty-odd checks that walk the brief tree each walk it independently and
	// none of them shared a result.
	//
	// The key hashes the FILE CONTENT, not an (mtime, size) stamp: a file edited mid-run is
	// re-read, so the memo can never serve content that is no longer on disk. An earlier
	// (path, mtime, size) stamp could not tell two same-size versions of a file apart when a
	// coarse-granularity filesystem recorded both writes under one mtime tick — medici-finance/
	// assay#1407, the length-preserving "example-a/01" -> "example-a/03" gate flip that flaked
	// TestEligibilityDeclarationChangesDispatch on the release runner while passing on
	// nanosecond-mtime APFS. A content hash changes with the bytes on every filesystem, whatever
	// its timestamp resolution. Speed bought with a stale answer is not speed, and this is the
	// one way a cache here could change a lint's verdict.
	//
	// parseBriefFile owns the single read so the key can hash the same bytes it parses;
	// parseBriefFileBytes does the parse without re-reading.
	raw, err := readFileMemo(path)
	if err != nil {
		// Unreadable: NOT memoised (a transient read error must never be cached), and the read
		// error is itself the parse result — the same (nil, false, err) contract the parse
		// returns on an unreadable file.
		return nil, false, err
	}
	key := briefParseKey(path, raw)
	if hit, ok := briefParseMemoGet(key); ok {
		return hit.value(), hit.found, hit.err
	}
	bf, found, perr := parseBriefFileBytes(path, raw)
	briefParseMemoPut(key, bf, found, perr)
	return bf, found, perr
}

// briefParseResult is one parseBriefFile return, kept by path.
type briefParseResult struct {
	bf  *BriefFile
	ok  bool
	err error
}

// parseBriefFilesAhead returns parseBriefFile's result for every path, read and
// parsed concurrently. statusgen/44 measured what is left of hydration once its
// history queries were gone: an open, a read, two stats and a YAML parse per
// brief file, almost all of it syscall time, done one file after another
// (statusgen/bench/hydration-profile.md). That kept hydration at 12x to 32x the
// bare load where the brief's budget is 10x (issue #6900). The files are
// independent, so this does the same work once per path, in parallel.
//
// It changes no result and no order. Each path gets exactly the value a
// parseBriefFile call would return (the read and parse memos are mutex-guarded
// and every path is parsed once, so briefParseCount is unchanged), and the
// caller still walks its paths in their fixed order, so every PROBLEM and notice
// comes out in the order it did before. A path listed twice is parsed once.
func parseBriefFilesAhead(paths []string) map[string]briefParseResult {
	defer perfEnter("parse")()
	unique := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			unique = append(unique, p)
		}
	}
	results := make([]briefParseResult, len(unique))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(unique)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(unique) {
					return
				}
				bf, ok, err := parseBriefFileUnrecorded(unique[i])
				results[i] = briefParseResult{bf: bf, ok: ok, err: err}
			}
		})
	}
	wg.Wait()
	out := make(map[string]briefParseResult, len(unique))
	for i, p := range unique {
		out[p] = results[i]
	}
	return out
}

// briefParseKey keys a parse on the path and a strong hash of the file's CONTENT. Keying on
// content rather than an (mtime, size) stamp makes the memo correct on every filesystem: a
// same-size in-place edit changes the hash even where a coarse-granularity filesystem leaves the
// mtime unchanged (medici-finance/assay#1407). The path stays in the key because a parse error is
// rendered with the path — two identical-content files at different paths must not share one
// cached error string.
func briefParseKey(path string, raw []byte) string {
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("%s|%x", path, sum)
}

// briefParseEntry is one memoised parse. The BriefFile is stored by value and handed back as a
// pointer to a fresh COPY, so a caller that assigns to a field of the result cannot reach into
// the cache and change what every later caller sees.
type briefParseEntry struct {
	bf    BriefFile
	has   bool // a BriefFile was produced (nil result otherwise)
	found bool
	err   error
}

func (e briefParseEntry) value() *BriefFile {
	if !e.has {
		return nil
	}
	cp := e.bf
	return &cp
}

var (
	briefParseMemoMu sync.RWMutex
	briefParseMemo   = map[string]briefParseEntry{}
)

func briefParseMemoGet(key string) (briefParseEntry, bool) {
	briefParseMemoMu.RLock()
	defer briefParseMemoMu.RUnlock()
	e, ok := briefParseMemo[key]
	return e, ok
}

func briefParseMemoPut(key string, bf *BriefFile, found bool, err error) {
	e := briefParseEntry{found: found, err: err}
	if bf != nil {
		e.bf, e.has = *bf, true
	}
	briefParseMemoMu.Lock()
	briefParseMemo[key] = e
	briefParseMemoMu.Unlock()
	briefParseCount.Add(1)
}

// briefParseCount counts DISTINCT (path, stamp) parses actually performed — the instrument the
// memo's Verify row asserts against. It is not the call count: that is the number the memo
// exists to decouple from the work.
var briefParseCount atomic.Int64

// resetBriefParseMemo clears the memo and its instrument. Tests use it so one test's parses do
// not satisfy another's assertions.
func resetBriefParseMemo() {
	briefParseMemoMu.Lock()
	briefParseMemo = map[string]briefParseEntry{}
	briefParseMemoMu.Unlock()
	briefParseCount.Store(0)
}

// parseBriefFileBytes parses already-read brief bytes. parseBriefFile owns the single read (so
// the memo can key on a content hash of the same bytes) and hands them here; nothing else calls
// it. It is the non-memoised half of parseBriefFile.
func parseBriefFileBytes(path string, raw []byte) (*BriefFile, bool, error) {
	// Normalize CRLF so a Windows-authored brief is not silently exempted.
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")

	// A brief opts in only via YAML frontmatter. No leading `---` → legacy, exempt.
	first, _, _ := strings.Cut(content, "\n")
	if strings.TrimSpace(first) != "---" {
		return nil, false, nil // legacy (no frontmatter) → exempt
	}
	// splitFrontmatter rewrites CRLF itself: hand it the raw text so the
	// rewrite runs once. Run twice, it erases a carriage return the page
	// reads as a line ending, which the held scan must still see (heldRender).
	fmRaw, body, err := splitFrontmatter(string(raw))
	if err != nil {
		// A leading `---` means the file intends frontmatter; a split failure
		// (unterminated fence) is a real error, not an exemption.
		return nil, false, fmt.Errorf("%s: %v", path, err)
	}

	var data map[string]any
	if err := yaml.Unmarshal([]byte(fmRaw), &data); err != nil {
		return nil, false, fmt.Errorf("%s: frontmatter: %w", path, err)
	}
	// Opt-in by the PARSED schema value — robust to quoting, trailing comments,
	// and CRLF that a raw-text marker match would miss.
	//
	// Fail CLOSED on BRIEF-schema evolution (#271 / adversarial SY-4, RD-7): a
	// file that declares a brief-schema-family value this binary does not
	// recognize (a future `brief-v2`, `brief-v3`, …) is REFUSED, not silently
	// exempted. Consumers run pinned release binaries bumped explicitly via
	// `.assay-versions`; without this refusal, the day `schema: brief-v2` ships,
	// every not-yet-bumped consumer would lint v2 briefs green-by-exemption —
	// typed deps, gate derivation, attribution and demotion checks all silently
	// off, indistinguishable from a validated pass. The safe path is a hard
	// error telling the operator to upgrade statusgen.
	//
	// Scope note: only the BRIEF schema family (`brief-v*`) fails closed here.
	// Two other kinds of `schema:` value stay EXEMPT, exactly as before, because
	// this is the brief parser and they are out of its jurisdiction:
	//   - no `schema:` key at all  → a legacy (pre-schema) brief.
	//   - a different document kind → e.g. `contract-v1`, `placeholder-v1`,
	//     `publication-manifest-v1`: a `brief-*.md` file that is deliberately a
	//     non-brief document. statusgen has no brief-validation opinion on it.
	schemaVal, hasSchema := data["schema"]
	if !hasSchema {
		return nil, false, nil // frontmatter without a schema marker → legacy, exempt
	}
	s, isStr := schemaVal.(string)
	if !isStr {
		// A non-string schema is not a recognized brief marker; treat it as a
		// non-brief document (exempt) rather than guessing intent.
		return nil, false, nil
	}
	switch {
	case recognizedBriefSchemas[s]:
		// Recognized brief schema (brief-v1 … brief-v4) → validate below.
	case strings.HasPrefix(s, briefSchemaFamilyPrefix):
		// A brief-schema-family version this binary does not understand → the
		// #271 flag-day trap. Refuse it: the tree is on a brief schema this
		// statusgen predates, and misreading it green-by-exemption would disable
		// every typed-dep / gate / attribution / demotion check silently.
		return nil, false, fmt.Errorf("%s", unknownBriefSchemaMessage(path, s))
	default:
		// A different document kind (contract-v1, placeholder-v1, …) → not a
		// brief this parser validates. Exempt, as before.
		return nil, false, nil
	}

	var missing []string
	for _, k := range requiredBriefKeys {
		if _, ok := data[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, false, fmt.Errorf("%s: missing required field(s): %s", path, strings.Join(missing, ", "))
	}

	bf := &BriefFile{Path: path}
	var bad []string
	addBad := func(format string, a ...any) { bad = append(bad, fmt.Sprintf(format, a...)) }

	if v, ok := data["brief"].(string); ok {
		bf.Brief = v
	} else {
		addBad("brief must be a string")
	}
	if v, ok := data["title"].(string); ok {
		bf.Title = v
	} else {
		addBad("title must be a string")
	}
	switch w := data["wave"].(type) {
	case int:
		bf.Wave = w
	case int64:
		bf.Wave = int(w)
	default:
		addBad("wave must be an integer")
	}
	if v, err := stringList(data["depends"]); err == nil {
		bf.Depends = v
	} else {
		addBad("depends: %v", err)
	}
	if v, err := stringList(data["unblocks"]); err == nil {
		bf.Unblocks = v
	} else {
		addBad("unblocks: %v", err)
	}
	if v, ok := data["effort"].(string); ok {
		bf.Effort = v
	} else {
		addBad("effort must be a string")
	}
	if v, ok := data["gate"].(string); ok {
		bf.Gate = v
	} else {
		addBad("gate must be a string")
	}
	if v, err := riskMap(data["risk"]); err == nil {
		bf.Risk = v
	} else {
		addBad("risk: %v", err)
	}
	if v, err := intList(data["issues"]); err == nil {
		bf.Issues = v
	} else {
		addBad("issues: %v", err)
	}
	if v, ok := data["schema"].(string); ok {
		bf.Schema = v
	} else {
		addBad("schema must be a string")
	}
	if v, ok := data["authored"].(string); ok {
		bf.Authored = v // a bare-date authored decodes to time.Time; presence alone is required
	}
	if v, err := stringList(data["sources"]); err == nil {
		bf.Sources = v
	} else {
		addBad("sources: %v", err)
	}
	// gate-why is an OPTIONAL but KNOWN key: it records WHY a risk-gated brief
	// trips the human gate. Parsing it here means a brief carrying it is a
	// recognized field, not schema drift, which is what makes the later
	// per-brief backfill safe. Absence is a hard PROBLEM on risk-flagged
	// briefs (checkBriefFiles enforces it); only a wrong TYPE is a parse error.
	if v, ok := data["gate-why"]; ok {
		if s, ok := v.(string); ok {
			bf.GateWhy = s
		} else {
			addBad("gate-why must be a string")
		}
	}
	// exec-tier is an OPTIONAL but KNOWN key: the brief's
	// minimum execution-model tier — "any" or "strong". Absence defaults to
	// "any"; a wrong TYPE is a parse error, while a present-but-unrecognized
	// string is flagged semantically in checkBriefFiles.
	if v, ok := data["exec-tier"]; ok {
		if s, ok := v.(string); ok {
			bf.ExecTier = s
		} else {
			addBad("exec-tier must be a string")
		}
	}
	// exec-tier-why is an OPTIONAL but KNOWN key: a one-line
	// rationale for exec-tier: strong. NOTICEd when exec-tier: strong but
	// exec-tier-why is absent or empty.
	if v, ok := data["exec-tier-why"]; ok {
		if s, ok := v.(string); ok {
			bf.ExecTierWhy = s
		} else {
			addBad("exec-tier-why must be a string")
		}
	}
	// blocked-by is an OPTIONAL but KNOWN key: "env"
	// when the brief is blocked on infrastructure/environment. Absence defaults
	// to "" (not blocked). A present-but-unrecognized value is flagged
	// semantically in checkBriefFiles.
	//
	// PARSED INDEPENDENTLY of exec-tier-why on purpose. Nesting it inside the
	// exec-tier-why block made the whole feature inert for ordinary briefs:
	// exec-tier-why is only written on `exec-tier: strong` briefs, so a brief
	// carrying `blocked-by: env` alone parsed to "" and fell open into the
	// desk-actionable queue, and the invalid-value PROBLEM below was unreachable
	// on the same condition. Pinned by TestBlockedByParsedWithoutExecTierWhy.
	if v, ok := data["blocked-by"]; ok {
		if s, ok := v.(string); ok {
			bf.BlockedBy = s
		} else {
			addBad("blocked-by must be a string")
		}
	}

	// measures is an OPTIONAL but KNOWN key (drain-before-instrument): the
	// process queue this brief instruments. Stored as a POINTER so absent and
	// present-but-empty stay distinguishable — absent is the neutral default
	// that leaves the brief untouched, while an empty value is a written-but-
	// meaningless queue name and must be caught, not defaulted away. A wrong
	// TYPE is a parse error; an unrecognized name is flagged semantically in
	// checkBriefFiles so the bad name is echoed back.
	if v, ok := data["measures"]; ok {
		if s, ok := v.(string); ok {
			bf.Measures = &s
		} else {
			addBad("measures must be a string")
		}
	}
	// homed-in is an OPTIONAL but KNOWN key (statusgen/12): the "<owner>/<repo>"
	// the brief's deliverable was re-homed to. Absence defaults to "" (a normal
	// in-repo brief) and is never flagged. A wrong TYPE is a parse error; a
	// present-but-malformed shape is flagged semantically in checkBriefFiles so
	// the bad value is echoed back. Parsed independently of every other optional
	// key.
	if v, ok := data["homed-in"]; ok {
		if s, ok := v.(string); ok {
			bf.HomedIn = s
		} else {
			addBad("homed-in must be a string")
		}
	}
	// deliverable_repo is an OPTIONAL but KNOWN key: the registry ALIAS the
	// brief's deliverable lands under. Absence defaults to "" and is never
	// flagged. A wrong TYPE is a parse error; alias resolution against
	// docs/streams/graph-repos.yaml happens in siblingmerge.go, where the
	// registry is in hand.
	if v, ok := data["deliverable_repo"]; ok {
		if s, ok := v.(string); ok {
			bf.DeliverableRepo = s
		} else {
			addBad("deliverable_repo must be a string")
		}
	}
	// tracked-in is an OPTIONAL but KNOWN key (key k2 in siblingmerge.go): a
	// list of `<alias>#<N>` refs naming a sibling issue this brief is tracked
	// by. Absence is the default (nil) and is never flagged. A wrong TYPE (not
	// a list of strings) is a parse error; the §3.3 shape is left to the
	// sibling-merge detector, which only ever reads a well-formed entry.
	if v, ok := data["tracked-in"]; ok {
		if list, err := stringList(v); err == nil {
			bf.TrackedIn = list
		} else {
			addBad("tracked-in: %v", err)
		}
	}
	// delivery is an OPTIONAL but KNOWN key: a list of structured delivery
	// claims — {in, covers, note} — each naming a merged sibling PR and how
	// much of the brief it covers. Absence is the default (nil) and is never
	// flagged. Only SHAPE is parsed here (a list of mappings whose
	// in/covers/note are strings, when present); the full delivery-claim
	// lint (a legal `covers`, a required `note` on `partial`,
	// registry-resolvable `in`) is a separate, not-yet-shipped follow-up —
	// this parser never rejects an entry it can read. A wrong TYPE (not a
	// list of mappings) is a parse error.
	if v, ok := data["delivery"]; ok {
		list, ok := v.([]any)
		if !ok {
			addBad("delivery must be a list")
		} else {
			var claims []DeliveryClaim
			for _, item := range list {
				m, ok := item.(map[string]any)
				if !ok {
					addBad("delivery: each entry must be a mapping")
					continue
				}
				var c DeliveryClaim
				if in, ok := m["in"]; ok {
					if s, ok := in.(string); ok {
						c.In = s
					} else {
						addBad("delivery: in must be a string")
					}
				}
				if cov, ok := m["covers"]; ok {
					if s, ok := cov.(string); ok {
						c.Covers = s
					} else {
						addBad("delivery: covers must be a string")
					}
				}
				if note, ok := m["note"]; ok {
					if s, ok := note.(string); ok {
						c.Note = s
					} else {
						addBad("delivery: note must be a string")
					}
				}
				claims = append(claims, c)
			}
			bf.Delivery = claims
		}
	}
	// split-from is an OPTIONAL but KNOWN key (split-flag conservation): the
	// `<stream>/<NN>` id of the brief this brief was split off from. Absence is
	// the default (not a split child) and is never flagged. A wrong TYPE is a
	// parse error; the ref grammar and the flag-conservation check are in
	// splitflags.go, where the whole tree is in hand to resolve the parent.
	if v, ok := data["split-from"]; ok {
		if s, ok := v.(string); ok {
			bf.SplitFrom = s
		} else {
			addBad("split-from must be a string")
		}
	}
	// withdrawn-date / withdrawn-reason / superseded-by are brief-v3 keys (the
	// off-path `withdrawn` status, withdrawn.go). They are parsed ONLY on a
	// brief-v3 file: under brief-v1/brief-v2 they are unknown keys and are
	// tolerated as written — existing boards already use `superseded-by:` as
	// free prose, and a statusgen upgrade must not redden them. On brief-v3
	// only TYPES are checked here; presence rules need the README row and live
	// in checkBriefFiles.
	if bf.Schema == briefSchemaV3 || bf.Schema == briefSchemaV4 {
		parseWithdrawalKeys(data, bf, addBad)
	}
	// parallel-streams is an OPTIONAL but KNOWN key (methodology/43): the shards
	// of an intra-brief split. Absence is the default and is never flagged —
	// every brief on file today omits it and dispatches to one worker, which is
	// the point of making the field optional rather than adding it to
	// requiredBriefKeys.
	//
	// Only the SHAPE is validated here (names, globs, types). Whether the split
	// is safe to dispatch depends on the file tree, not the frontmatter, and is
	// decided by `statusgen shardcheck` — a declaration that parses is a
	// request, not a permission.
	if v, ok := data["parallel-streams"]; ok {
		ps, err := parallelStreamList(v)
		if err != nil {
			addBad("parallel-streams: %v", err)
		} else {
			bf.ParallelStreams = ps
		}
	}
	// value is an OPTIONAL but KNOWN key: the brief's
	// explicit worth, a Next-up score input. Absence is fine (defaults to med at
	// scoring time); a wrong TYPE here is a hard parse error, while a present-but-
	// unrecognized string is flagged semantically in checkBriefFiles so the value
	// is echoed in the message.
	if v, ok := data["value"]; ok {
		if s, ok := v.(string); ok {
			bf.Value = s
		} else {
			addBad("value must be a string")
		}
	}
	// domain is an OPTIONAL but KNOWN key (agentic-metrics/10): the brief's
	// Cynefin domain — clear|complicated|complex|chaotic. Absence defaults to
	// "complicated" (the safe Ordered default) at read time; a wrong TYPE is a
	// hard parse error, while a present-but-unrecognized string is flagged
	// semantically in checkBriefFiles so the bad token is echoed in the message.
	if v, ok := data["domain"]; ok {
		if s, ok := v.(string); ok {
			bf.Domain = s
		} else {
			addBad("domain must be a string")
		}
	}
	// why is an OPTIONAL but KNOWN key: the brief's VALUE
	// rationale — one to three lines a non-engineer could read and justify
	// the work from. Absence is a NOTICE in checkBriefFiles (non-fatal this
	// phase, same pattern as gate-why); only a wrong TYPE is a parse error.
	// PHASE 3 flips the NOTICE to a hard error once backfill lands — see
	// the notice comment in checkBriefFiles for the plan.
	if v, ok := data["why"]; ok {
		if s, ok := v.(string); ok {
			bf.Why = s
		} else {
			addBad("why must be a string")
		}
	}
	// consumers is an OPTIONAL but KNOWN key (brief-rule 9): the routed reader
	// list of a shared-value brief.
	// A scalar (prose paragraph) is accepted into ConsumersProse and flagged
	// semantically; only a list containing a non-string is a parse error.
	if v, ok := data["consumers"]; ok {
		if s, isStr := v.(string); isStr {
			bf.ConsumersProse = s
		} else if list, lerr := stringList(v); lerr == nil {
			bf.Consumers = list
		} else {
			addBad("consumers: %v", lerr)
		}
	}
	// satisfies is an OPTIONAL but KNOWN key (registers-v1 §6.5): the
	// requirement citations this brief carries. Parsed under the EXISTING
	// brief-v1 schema rather than behind a schema bump — brief-schema evolution
	// fails closed (#271, above), so minting a new schema value to add one
	// optional key would refuse the whole tree on every not-yet-upgraded pinned
	// consumer. An unknown key is silently tolerated under v1, which is exactly
	// what makes adding it here free; a wrong TYPE is a parse error, and the ref
	// grammar is checked semantically in checkBriefFiles.
	if v, ok := data["satisfies"]; ok {
		if list, lerr := stringList(v); lerr == nil {
			bf.Satisfies = list
		} else {
			addBad("satisfies: %v", lerr)
		}
	}
	// design is an OPTIONAL but KNOWN key (sdlc/05): the DR-<slug> design-decision
	// record this brief was approved against. Absence is the neutral default and is
	// NEVER flagged on its own — only the design-approval gate (designgate.go),
	// scoped to risk-gated post-cutover briefs at in-progress-or-later, turns an
	// absent record into a PROBLEM. A wrong TYPE is a parse error here; the ref
	// grammar and the dereference are checked in designgate.go.
	if v, ok := data["design"]; ok {
		if s, ok := v.(string); ok {
			bf.Design = s
		} else {
			addBad("design must be a string")
		}
	}
	// budget is an OPTIONAL but KNOWN key: the spend the brief is sized to, with
	// its unit. Any scalar is accepted here and stringified — `budget: 400` parses
	// as a YAML int, and it must reach checkBriefFiles to be flagged by value as
	// missing its unit. Only a non-scalar (a list or mapping) is a parse error.
	if v, ok := data["budget"]; ok {
		switch b := v.(type) {
		case string:
			bf.Budget = &b
		case int, int64, float64:
			s := fmt.Sprint(b)
			bf.Budget = &s
		default:
			addBad("budget must be a scalar like \"400k tokens\" or \"25 USD\"")
		}
	}
	// outcome is an OPTIONAL but KNOWN key: the requirement id this brief should
	// move, or `none`. A wrong TYPE (including an empty `outcome:`) is a parse
	// error; the grammar and the register dereference are checked semantically
	// in checkBriefFiles so the bad value is echoed back.
	if v, ok := data["outcome"]; ok {
		if s, ok := v.(string); ok {
			bf.Outcome = &s
		} else {
			addBad("outcome must be a string (a requirement id REQ-<slug>, or none)")
		}
	}
	// outcome-revision is an OPTIONAL but KNOWN key: the approved product
	// target revision the brief was selected against. A wrong TYPE is a parse
	// error; its grammar and its pairing with outcome are checked semantically.
	if v, ok := data["outcome-revision"]; ok {
		if s, ok := v.(string); ok {
			bf.OutcomeRevision = &s
		} else {
			addBad("outcome-revision must be a string (the approved product target revision the brief was selected against)")
		}
	}
	// decision-issue is an OPTIONAL but KNOWN key: the GitHub
	// issue # for the open needs-decision issue tracking this brief. Absence is
	// fine (most briefs do not need a human decision); a wrong TYPE is an error.
	if v, ok := data["decision-issue"]; ok {
		switch n := v.(type) {
		case int:
			bf.DecisionIssue = n
		case int64:
			bf.DecisionIssue = int(n)
		default:
			addBad("decision-issue must be an integer")
		}
	}
	// ruling is an OPTIONAL but KNOWN key (lifecycle-v1 §4.5): the link to the
	// comment that records the human ruling on decision-issue. A wrong TYPE is a
	// parse error; the link's shape and what it must resolve to are checked only
	// where the gate:human transition check needs a ruling (decisiongatehold.go).
	if v, ok := data["ruling"]; ok {
		if s, isStr := v.(string); isStr {
			bf.Ruling = strings.TrimSpace(s)
		} else {
			addBad("ruling must be a string (an issue-comment URL)")
		}
	}
	// independence-override is an OPTIONAL but KNOWN key (measured-status/05): a
	// single-line "human:<name> YYYY-MM-DD <reason>" value. A wrong TYPE is a parse
	// error; everything else is judged where the override would apply
	// (attribution.go), so a malformed value is echoed back there, never here.
	if v, ok := data["independence-override"]; ok {
		if s, isStr := v.(string); isStr {
			bf.IndependenceOverride = strings.TrimSpace(s)
		} else {
			addBad("independence-override must be a string (\"human:<name> YYYY-MM-DD <reason>\")")
		}
	}
	// brief-v2 reserved keys (derived-board/03). Parsed only for a v2 file; a v1
	// file that carries one of these keys is untouched here (an unknown key is not
	// schema drift under v1 — the same tolerance every other optional key gets).
	if isBriefV2Family(bf.Schema) {
		parseBriefV2Keys(data, bf, addBad)
	}
	// brief-v4 (milestone-support/04): the typed-reference surface on top of the
	// v2-family keys. It normalizes the prefixed definition id and the brief refs
	// to the compatibility forms every existing v2 reader keys on.
	if bf.Schema == briefSchemaV4 {
		parseBriefV4Keys(data, bf, addBad)
	} else {
		// A legacy reader TOLERATES unknown keys, so a start requirement written
		// into a brief-v1..v3 file would be silently dropped. Refuse the mismatched
		// schema instead (spec/brief-v1.md §3.7), and refuse the prefixed id, which
		// only brief-v4 defines.
		if _, ok := data["requires-milestones"]; ok {
			addBad("requires-milestones needs schema brief-v4 — a %s reader tolerates the unknown key and would silently drop the start requirement", bf.Schema)
		}
		if isBriefV2Family(bf.Schema) && strings.HasPrefix(lastColonSegment(bf.Brief), "b-") { // briefid:raw shape of the authored id
			addBad("brief %q uses the prefixed b- definition form, which only schema brief-v4 defines", bf.Brief)
		}
	}
	// handoffs: (graph-execution/45) — brief-v2 and later; refused under brief-v1.
	parseHandoffs(data, bf, addBad)
	if len(bad) > 0 {
		return nil, false, fmt.Errorf("%s: %s", path, strings.Join(bad, "; "))
	}
	bf.Evidence = extractEvidence(body)
	// The `## Verify` heading is DECORATED in practice ("## Verify (executable
	// — …)"), so match it by prefix — the same way verifyissues.go lifts it —
	// rather than the exact-match extractEvidence uses.
	bf.Verify = extractSectionByPrefix(body, "Verify")
	bf.Body = body
	bf.bodyLineOffset = strings.Count(fmRaw, "\n") + 3
	bf.DeclaredPaths, bf.DeclaredPathsFound = extractContextDeclaredPaths(body)
	bf.DeclaredEntriesRaw, bf.DeclaredEntriesRawFound = extractContextDeclaredEntriesRaw(body)
	return bf, true, nil
}

var (
	// contextFilesLabelRe matches the `files:` declared-paths label line inside a
	// brief's `## Context` section. Leading whitespace is tolerated; the capture is
	// the optional inline value that follows the colon on the same line.
	contextFilesLabelRe = regexp.MustCompile(`^\s*files:\s*(.*)$`)
	// backtickSpanRe captures the content of a backtick-delimited span.
	backtickSpanRe = regexp.MustCompile("`([^`]+)`")
	// mdLinkRe matches a markdown [text](url) link so the text can be recovered.
	mdLinkTextRe = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// PROFILE (tool-refactoring/03): this is the permissive DIAGNOSTIC reader of the
// `files:` declaration, kept for the cross-read and lint, which must still
// report on a malformed line. It is not the declared-input grammar: the strict
// reader, which refuses what it cannot read, is briefdoc.DeclaredFiles. A
// change to what a declaration may name belongs there, not here.
//
// extractContextDeclaredPaths reads the `files:` declared-paths line from a
// brief's `## Context` section and returns the paths it names. This is the first
// half of mistake-proofing/01: the declared-paths line is parsed by nothing else
// in the lint, and making it readable is what the cross-read (and briefs 03/05)
// build on.
//
// Two authored forms are accepted, matching the corpus:
//   - INLINE — `files: a/b, c/d` on the label line itself, comma/space separated.
//   - BULLETED — a bare `files:` label followed by markdown bullets on the next
//     lines, each naming one or more backticked paths, with optional trailing
//     prose after an em dash and indented continuation lines.
//
// Markdown decoration is stripped (backticks, `[text](url)` link syntax, and
// trailing prose after an em dash — which sits outside the backticks and so is
// dropped for free) so a path is compared as a path. A candidate is kept only if
// it is path-shaped — it contains a '/' or a '.' — so a backticked identifier in a
// bullet (a function or symbol name) is not mistaken for a declared path.
//
// found is false when the line is absent, empty, or yields no path. That is a
// COULD-NOT-CHECK for the cross-read, never a pass: the caller must not treat "no
// declared paths" as "no risky paths" (docs/three-state-instrument-rule.md).
func extractContextDeclaredPaths(body string) (paths []string, found bool) {
	ctx := extractSectionByPrefix(body, "Context")
	if strings.TrimSpace(ctx) == "" {
		return nil, false
	}
	lines := strings.Split(ctx, "\n")
	labelIdx := -1
	var inline string
	for i, l := range lines {
		if m := contextFilesLabelRe.FindStringSubmatch(l); m != nil {
			labelIdx = i
			inline = strings.TrimSpace(m[1])
			break
		}
	}
	if labelIdx < 0 {
		return nil, false
	}

	seen := map[string]bool{}
	add := func(tok string) {
		tok = cleanDeclaredPath(tok)
		// Keep only path-shaped tokens: a bare word (no '/' and no '.') is a
		// symbol or prose fragment, not a declared path, and matches no trigger.
		if tok == "" || seen[tok] || !strings.ContainsAny(tok, "/.") {
			return
		}
		seen[tok] = true
		paths = append(paths, tok)
	}

	if inline != "" {
		// An explicit `files: none — <why>` declares no path; its prose is not
		// one (a trailing "implemented." is not a file).
		if f := strings.Fields(strings.ToLower(inline)); len(f) > 0 && strings.Trim(f[0], "—–-:;,.") == "none" {
			return nil, false
		}
		// INLINE form: recover link text, then split on comma/space/backtick.
		inline = mdLinkTextRe.ReplaceAllString(inline, "$1")
		for _, tok := range strings.FieldsFunc(inline, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '`'
		}) {
			add(tok)
		}
		return paths, len(paths) > 0
	}

	// BULLETED form: collect the block of bullet + indented-continuation lines that
	// follow the label (stopping at a blank line or a new flush-left label such as
	// `facts:`), then pull every backticked span out of it.
	var block []string
	for _, l := range lines[labelIdx+1:] {
		t := strings.TrimSpace(l)
		if t == "" {
			break
		}
		isBullet := strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ")
		isIndentedCont := l != t // a leading-whitespace continuation of a bullet
		if !isBullet && !isIndentedCont {
			break // a new flush-left label ends the files: block
		}
		block = append(block, l)
	}
	blob := strings.Join(block, "\n")
	if spans := backtickSpanRe.FindAllStringSubmatch(blob, -1); len(spans) > 0 {
		for _, m := range spans {
			add(m[1])
		}
	} else {
		// No backticks: take the leading token of each bullet.
		for _, l := range block {
			t := mdLinkTextRe.ReplaceAllString(strings.TrimSpace(l), "$1")
			t = strings.TrimPrefix(strings.TrimPrefix(t, "- "), "* ")
			if f := strings.Fields(t); len(f) > 0 {
				add(f[0])
			}
		}
	}
	return paths, len(paths) > 0
}

// extractContextDeclaredEntriesRaw reads the same `files:` label as
// extractContextDeclaredPaths, but keeps EVERY cleaned token, including a
// dotless one (no '/' and no '.') the path-shape filter would drop, such as a
// real top-level `Makefile` or a bare directory name. coverage.go's
// witnessScope is the only consumer. It needs every entry a brief declares,
// resolvable or not, because a witness scope narrows by OMISSION whenever a
// real entry never reaches it (round-3 F6 / security pr1682-S6).
//
// THE DEFECT CLASS this parser guards (round-5 F6 / security S10): a token
// the author wrote under `files:` is silently dropped, so it can neither
// widen the scope (a real path left out) nor force the conservative fallback
// (prose that names nothing). Every form therefore follows one rule,
// declaredValueTokens: each backtick span is an entry AND each word outside
// the spans is an entry. Prose such as `and` or `(new)` names no real path,
// so declaredEntryResolves rejects it and the scope falls back to
// conservative. Prose can only ever widen what a witness speaks for.
//
//   - Inline form (`files: a, b`): the label line plus any indented
//     continuation lines it wraps onto (probe W2).
//   - Bulleted form: every bullet and indented continuation line, one line at
//     a time.
//   - An unclosed backtick anywhere in the value (probe W1, a span wrapped
//     mid-entry) makes the value unparseable: found is false, which the
//     caller reads as "no trustworthy declaration" and so takes the
//     conservative scope.
func extractContextDeclaredEntriesRaw(body string) (entries []string, found bool) {
	ctx := extractSectionByPrefix(body, "Context")
	if strings.TrimSpace(ctx) == "" {
		return nil, false
	}
	lines := strings.Split(ctx, "\n")
	labelIdx := -1
	var inline string
	for i, l := range lines {
		if m := contextFilesLabelRe.FindStringSubmatch(l); m != nil {
			labelIdx = i
			inline = strings.TrimSpace(m[1])
			break
		}
	}
	if labelIdx < 0 {
		return nil, false
	}

	seen := map[string]bool{}
	add := func(tok string) {
		tok = cleanDeclaredPath(tok)
		if tok == "" || seen[tok] {
			return
		}
		seen[tok] = true
		entries = append(entries, tok)
	}

	var values []string
	if inline != "" {
		value := inline
		for _, l := range lines[labelIdx+1:] {
			t := strings.TrimSpace(l)
			if t == "" || l == t {
				break // a blank line or a flush-left line ends the value
			}
			value += " " + t
		}
		values = append(values, value)
	} else {
		for _, l := range lines[labelIdx+1:] {
			t := strings.TrimSpace(l)
			if t == "" {
				break
			}
			isBullet := strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ")
			isIndentedCont := l != t // a leading-whitespace continuation of a bullet
			if !isBullet && !isIndentedCont {
				break // a new flush-left label ends the files: block
			}
			values = append(values, strings.TrimPrefix(strings.TrimPrefix(t, "- "), "* "))
		}
	}
	for _, v := range values {
		toks, ok := declaredValueTokens(v)
		if !ok {
			return nil, false
		}
		for _, tok := range toks {
			add(tok)
		}
	}
	return entries, len(entries) > 0
}

// declaredValueTokens splits one `files:` value (an inline value, or one
// bullet's text) into its entries: every backtick span, plus every word
// outside the spans. A markdown link reads as its text. ok is false when the
// value has an unclosed backtick, because then no split of it is faithful.
func declaredValueTokens(v string) (toks []string, ok bool) {
	v = mdLinkTextRe.ReplaceAllString(v, "$1")
	if strings.Count(v, "`")%2 != 0 {
		return nil, false
	}
	for _, m := range backtickSpanRe.FindAllStringSubmatch(v, -1) {
		toks = append(toks, m[1])
	}
	outside := backtickSpanRe.ReplaceAllString(v, " ")
	toks = append(toks, strings.FieldsFunc(outside, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})...)
	return toks, true
}

// cleanDeclaredPath strips residual decoration from a candidate path token.
func cleanDeclaredPath(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "`")
	s = strings.TrimRight(s, ",;")
	return strings.TrimSpace(s)
}

// extractEvidence returns the body of the `## Evidence` section — the lines
// between that heading and the next `## ` heading (or EOF). Empty if absent.
// The heading must match `## Evidence` exactly (the fixed brief-v1 contract);
// a decorated heading like `## Evidence (notes)` yields no section.
func extractEvidence(body string) string {
	lines := strings.Split(body, "\n")
	start, end, ok := evidenceSectionSpan(lines)
	if !ok {
		return ""
	}
	return strings.Join(lines[start:end], "\n")
}

// evidenceSectionSpan locates the `## Evidence` section in a brief BODY's
// lines (frontmatter already split off): its content is lines[start:end], end
// being the next section heading or len(lines). It is the one place the
// section's boundaries are decided; extractEvidence and the auto-flip's
// Evidence-only classifier (evidenceshape.go) both read them from here, so a
// line the parser does not read as Evidence is never classified as Evidence.
func evidenceSectionSpan(lines []string) (int, int, bool) {
	return briefdoc.SectionBounds(lines, "Evidence", false)
}

// isSectionHeading reports whether a brief line is a `## ` section heading as
// the parser reads one: leading and trailing whitespace ignored.
func isSectionHeading(l string) bool { return briefdoc.IsSection(l) }

// evidenceHasContent reports whether an Evidence section has at least one
// content row: a non-empty line outside HTML comments (the contract comment
// alone does not count).
func evidenceHasContent(section string) bool { return briefdoc.HasContent(section) }

// hasHumanReviewer reports whether a Reviewed-column value names a human — a
// whitespace-separated token with the "human:" prefix and a name after it that
// starts with ASCII [0-9A-Za-z_] (e.g. "human:alex"). A tag that merely contains the
// substring (e.g. "superhuman:x") does NOT count, and neither does the prefix with
// no name ("human:") or a name the stamp parser cannot read ("human::").
func hasHumanReviewer(reviewed string) bool { return evaluation.HasHumanReviewer(reviewed) }

// verifyTableHasRow reports whether a `## Verify` section body contains at least
// one table data row whose Command and Expect cells are both non-empty. It
// locates the header row naming the "Command" and "Expect" columns, then scans
// the data rows below it. This is a PRESENCE/STRUCTURE check only — it asserts
// the Verify table exists and has a runnable row, never that the row is any
// good (quality is the review gate's job, not this lint's).
func verifyTableHasRow(section string) bool {
	cmdIdx, expIdx := -1, -1
	for _, raw := range strings.Split(section, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			cmdIdx, expIdx = -1, -1 // left the table; the next one names its own columns
			continue
		}
		if separatorRowRe.MatchString(strings.Trim(line, "|")) {
			continue
		}
		cells := splitRow(line)
		if cmdIdx < 0 || expIdx < 0 {
			// Still looking for a header row that names Command and Expect.
			for j, c := range cells {
				switch strings.ToLower(strings.TrimSpace(c)) {
				case "command":
					cmdIdx = j
				case "expect":
					expIdx = j
				}
			}
			continue // the header row itself is not a data row
		}
		if cmdIdx < len(cells) && expIdx < len(cells) {
			cmd := normalizeMark(strings.TrimSpace(cells[cmdIdx]))
			exp := normalizeMark(strings.TrimSpace(cells[expIdx]))
			if cmd != "" && exp != "" {
				return true
			}
		}
	}
	return false
}

// verifySectionProblems is the methodology/19 Verify-table structure lint: every
// opted-in brief-v1 file must carry a `## Verify` section with at least one
// table row whose Command and Expect cells are non-empty. Scope is brief-v1
// files only (the same schema opt-in as checkBriefFiles); legacy no-frontmatter
// briefs are exempt. It is a SEPARATE check (like attributionProblems) so the
// file-structural rule runs on every brief regardless of its README-row status.
//
// Presence/structure ONLY: the error text names the missing structure,
// never quality — a Verify table that exists but is weak is the review gate's
// concern, not this lint's.
func verifySectionProblems(streams []*Stream) []string {
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	for _, s := range streams {
		for _, path := range briefFilePaths(s) {
			bf, ok, err := parseBriefFile(path)
			if err != nil || !ok {
				// Malformed files are reported by checkBriefFiles; legacy/
				// opted-out files are exempt here as everywhere else.
				continue
			}
			if !verifyTableHasRow(bf.Verify) {
				add("%s: brief-v1 file needs a `## Verify` section with at least one table row (Command + Expect non-empty); this is a structure/presence check, not a judgement of the table's content — methodology/19", path)
			}
		}
	}
	sort.Strings(problems)
	return problems
}

// stringList coerces a YAML value into []string. A null (absent list content)
// is an empty list; anything that is not a list of strings is an error.
func stringList(v any) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list")
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		s, ok := it.(string)
		if !ok {
			return nil, fmt.Errorf("must be a list of strings")
		}
		out = append(out, s)
	}
	return out, nil
}

// parallelStreamList coerces a YAML value into []ParallelStream. The shape is
// a list of mappings, each carrying a `name` and a `files` list of globs:
//
//	parallel-streams:
//	  - {name: engine, files: ["statusgen/**"]}
//	  - {name: docs,   files: ["docs/streams/example/**"]}
//
// A key other than name/files is REJECTED rather than ignored. A silently
// dropped key here would be a shard scoped by a field nobody reads — the shard
// would run wider than its author declared, which is the one failure mode a
// scoping declaration exists to prevent.
func parallelStreamList(v any) ([]ParallelStream, error) {
	if v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list of {name, files} mappings")
	}
	out := make([]ParallelStream, 0, len(items))
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("entry %d must be a mapping with name: and files:", i+1)
		}
		var ps ParallelStream
		for k := range m {
			if k != "name" && k != "files" {
				return nil, fmt.Errorf("entry %d has unknown key %q (only name and files are defined)", i+1, k)
			}
		}
		if n, ok := m["name"].(string); ok {
			ps.Name = n
		} else {
			return nil, fmt.Errorf("entry %d: name must be a string", i+1)
		}
		files, err := stringList(m["files"])
		if err != nil {
			return nil, fmt.Errorf("entry %d files: %v", i+1, err)
		}
		ps.Files = files
		out = append(out, ps)
	}
	return out, nil
}

// intList coerces a YAML value into []int (yaml.v3 decodes bare integers as int,
// or int64 when they overflow int).
func intList(v any) ([]int, error) {
	if v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list")
	}
	out := make([]int, 0, len(items))
	for _, it := range items {
		switch n := it.(type) {
		case int:
			out = append(out, n)
		case int64:
			out = append(out, int(n))
		default:
			return nil, fmt.Errorf("must be a list of integers")
		}
	}
	return out, nil
}

// riskMap validates the risk block. yaml.v3 (YAML 1.2 Core Schema) decodes bare
// `yes`/`no` as the strings "yes"/"no", so we require exactly those strings; a
// bare boolean (true/false) or any other value is a hard error, keeping the
// on-file convention identical to the author-brief template.
func riskMap(v any) (map[string]string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("must be a mapping")
	}
	// The four canonical questions MUST all be answered — a missing question can
	// never fire the human gate (amendment item b).
	for _, k := range canonicalRiskKeys {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("missing canonical risk key %q (all four required: %s)", k, strings.Join(canonicalRiskKeys, ", "))
		}
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		if !canonicalRiskSet[k] {
			return nil, fmt.Errorf("unknown risk key %q (exactly the four canonical keys are allowed)", k)
		}
		s, ok := val.(string)
		if !ok || (s != "yes" && s != "no") {
			return nil, fmt.Errorf("%s must be yes or no", k)
		}
		out[k] = s
	}
	return out, nil
}

// checkBriefFiles validates every opted-in brief file in `streams` (the
// per-brief validation set — the product-scoped subset under --changed/--scope,
// or the whole house otherwise) and returns hard PROBLEM messages (exit 1) —
// path-prefixed. It performs its own file discovery and is wired into run()
// alongside linkProblems, keeping check() I/O-free.
//
// `allStreams` is the FULL house stream set and is used ONLY to resolve
// cross-stream `depends:`/`unblocks:` references. This mirrors
// checkScoped(scoped, all, findings): a single-product PR narrows WHICH briefs
// are validated, but a valid depends: may legitimately point at a stream that
// scoping dropped (another product's stream, a paused stream). Resolving refs
// against the scoped subset alone made such a valid dependency falsely report
// "unknown stream". Resolving against allStreams fixes that while
// still catching a genuinely-unknown/typo'd stream — it is absent from the full
// set too. Whole-house callers pass the same slice for both.
func checkBriefFiles(streams, allStreams []*Stream) (problems, notices []string) {
	return checkBriefFilesMode(streams, allStreams, true)
}

// briefHistoryNoticesInHydration is a TEST HOOK, false in production. The
// hydrating loader discards every notice, so it does not ask git for the
// history-backed ones; TestHydrateBudgetPlant sets this to put the removed cost
// back and prove the hydration budget reports it. Nothing else may set it.
var briefHistoryNoticesInHydration bool

// staleFailHistoryQueries counts newestFailFix runs, the one history query
// checkBriefFiles makes per waiting brief. It is the countable unit the
// hydration budget (hydrate_budget_test.go) guards: it does not vary with the host.
var staleFailHistoryQueries atomic.Int64

// checkBriefFilesMode is checkBriefFiles with one choice: whether to compute the
// notices that need the strict input scan or a git history query (waitingBriefNotice: the stale-FAIL
// route, which reads the shallow state, refs, config and first-parent history of
// main once per waiting brief). Every PROBLEM, every hydrated Brief field and
// every other notice is produced identically in both modes. A caller that
// discards the notices (loadHydratedStreams) passes false and no longer pays one
// history query per waiting brief; the lint and STATUS.md paths pass true.
func checkBriefFilesMode(streams, allStreams []*Stream, includeCostlyNotices bool) (problems, notices []string) {
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	notice := func(format string, a ...any) { notices = append(notices, fmt.Sprintf(format, a...)) }

	byName := map[string]*Stream{}
	for _, s := range allStreams {
		byName[s.Name] = s
	}

	// Typed dependency-edge index for the reciprocity gate (phase 3), accumulated as
	// the brief files are parsed and validated by the reciprocity pass after the loop.
	recip := newDepEdgeIndex()

	// brief-v2 (derived-board/03): the alias registry is loaded once per root and
	// cached; a v2 brief's id and reserved refs resolve against it. loadGraphRepos
	// error surfaces as a PROBLEM the first time it is hit. graphReposByID collects
	// every v2 brief's `id:` across the whole scan so a duplicate uuid is caught.
	graphRegCache := map[string]*graphRepos{}
	graphRegLoaded := map[string]bool{}
	graphReposFor := func(root string) *graphRepos {
		if graphRegLoaded[root] {
			return graphRegCache[root]
		}
		graphRegLoaded[root] = true
		reg, _, err := loadGraphRepos(root)
		if err != nil {
			add("%s", err.Error()) // already path-prefixed
		}
		graphRegCache[root] = reg
		return reg
	}
	v2IDOwner := map[string]string{} // uuid -> first brief path that used it
	// briefIDOwner is the duplicate-brief-ID gate (issue #8622): stream directory
	// plus normalised brief number -> the first opted-in brief file carrying it,
	// in walk order (sorted, not merge order).
	// The key is the identity the `brief:` id names, read from the path, because
	// the id checks below hold every schema's id to its path: a v1 id must equal
	// <stream>/<NN>, a v2/v3/v4 id must name this stream and number. Keying on the
	// path, not the raw id string, makes `07` and `7`, and a v1 and a v2 spelling
	// of one id, the same ID. Only a file that carries a `brief:` id is counted: a
	// legacy file or a sidecar such as brief-06-contract-*.md with no frontmatter
	// is exempt above, so a sidecar sharing a number is not a duplicate
	// (numberspace.go). CI lints the pull request merged with main, so this sees a
	// collision between the branch and main; a collision between two open pull
	// requests is newbrief's authoring-time read (newbriefopenprs.go).
	briefIDOwner := map[string]string{}
	// brief-v4 revision selectors bind against the whole scanned snapshot of
	// their root, so pinned selectors are collected and bound after the loop.
	v4Snaps := map[string]briefSnapshot{}
	var v4Pending []briefV4PendingBinding
	var msPending []milestoneStartPending
	var handoffsPending []handoffPending
	// withdrawn status (withdrawn.go): successor refs and depends-on-withdrawn
	// resolve against every stream of the run, partitioned by root.
	withdrawRes := newWithdrawalResolver(allStreams)
	// outcome: dereferences against the requirement register of the brief's OWN
	// root, read once per root (costoutcome.go).
	outcomeRegCache := map[string]outcomeRegister{}
	outcomeRegisterFor := func(root string) outcomeRegister {
		if r, ok := outcomeRegCache[root]; ok {
			return r
		}
		r := loadOutcomeRegister(root)
		outcomeRegCache[root] = r
		return r
	}

	// Every brief file is read and parsed once, up front and concurrently, before
	// the sequential pass below consumes the results in its fixed order
	// (statusgen/44, issue #6900). See parseBriefFilesAhead.
	streamPaths := make([][]string, len(streams))
	var allPaths []string
	for i, s := range streams {
		streamPaths[i] = briefFilePaths(s)
		allPaths = append(allPaths, streamPaths[i]...)
	}
	parsedAhead := parseBriefFilesAhead(allPaths)

	for si, s := range streams {
		for _, path := range streamPaths[si] {
			ahead := parsedAhead[path]
			bf, ok, err := ahead.bf, ahead.ok, ahead.err
			if err != nil {
				add("%s", err.Error()) // already path-prefixed
				continue
			}
			if !ok {
				continue // legacy / opted-out → exempt
			}

			// Hydration discards notices. Only lint needs the strict declaration diagnostics.
			if includeCostlyNotices {
				var reg *graphRepos
				tags := briefdoc.BriefFilesTags(bf.Body)
				if len(tags) > 0 {
					reg = graphReposFor(s.Root)
				}
				notices = append(notices, declaredFilesNotices(s.Root, path, bf, reg, tags)...)
			}
			id, num, okName := expectedBriefID(path)
			if !okName {
				add("%s: filename must match brief-<NN>[-slug].md", path)
				continue
			}
			if prev, dup := briefIDOwner[s.Dir+"\x00"+briefNumKey(num)]; dup {
				// Sorted walk order is not merge order, so neither path is
				// called "the later one": the author renumbers the brief their
				// branch adds, never the one main already carries. When main
				// already carries both, no branch added either, so the advice
				// names the on-main case too: renumber the one merged second.
				add("[brief-id-duplicate] brief ID %s is carried by both %s and %s, so a reference to it cannot tell them apart. Renumber the one this branch adds (`statusgen newbrief` allots a free number) and update anything that cites it; never renumber the brief main already carries. If main already carries both, renumber the one that merged second (`git log --first-parent --diff-filter=A -- <path>` on main names the merge that added each)", id, prev, path)
			} else {
				briefIDOwner[s.Dir+"\x00"+briefNumKey(num)] = path
			}
			if isBriefV2Family(bf.Schema) {
				// brief-v2 / brief-v3: the id is the hierarchical <cell>:<repo>:<stream>:<NN>
				// form, validated against the registry and the path by the v2
				// semantic pass — not the v1 exact filename-match.
				reg := graphReposFor(s.Root)
				checkBriefV2Semantics(add, notice, path, bf, reg, s.Name, num)
				if bf.Schema == briefSchemaV4 {
					checkBriefV4Semantics(add, notice, path, bf, reg)
				}
				if bf.ID != "" {
					if prev, dup := v2IDOwner[bf.ID]; dup {
						add("%s: id %q is already used by %s — a brief id (uuid) is minted once and never reused", path, bf.ID, prev)
					} else {
						v2IDOwner[bf.ID] = path
					}
				}
			} else if bf.Brief != id { // briefid:raw brief-v1 branch: the id IS <stream>/<NN> and must equal the filename id
				add("%s: brief %q does not match filename-derived id %q", path, bf.Brief, id)
			}
			if !validEffort[bf.Effort] {
				add("%s: invalid effort %q (want S, M or L)", path, bf.Effort)
			}
			if !validGate[bf.Gate] {
				add("%s: invalid gate %q (want model or human)", path, bf.Gate)
			}
			// value is optional; only a present-but-unrecognized value is a
			// PROBLEM — absence defaults to med at scoring time and never
			// requires the field.
			if bf.Value != "" && !validValue[bf.Value] {
				add("%s: invalid value %q (want low, med or high)", path, bf.Value)
			}
			// domain is optional; only a present-but-unrecognized value is a
			// PROBLEM — absence defaults to complicated at read time and never
			// requires the field (additive schema change, agentic-metrics/10).
			if bf.Domain != "" && !validDomain[bf.Domain] {
				add("%s: invalid domain %q (want clear, complicated, complex or chaotic)", path, bf.Domain)
			}
			// exec-tier is optional; only a present-but-
			// unrecognized value is a PROBLEM — absence defaults to "any".
			if bf.ExecTier != "" && !validExecTier[bf.ExecTier] {
				add("%s: invalid exec-tier %q (want any or strong)", path, bf.ExecTier)
			}
			if bf.ExecTier == "strong" && strings.TrimSpace(bf.ExecTierWhy) == "" {
				notice("%s: brief %s has exec-tier: strong but no exec-tier-why — add a one-line rationale naming which derivation question(s) it answered yes", path, bf.Brief)
			}
			// blocked-by is optional; only a present-but-
			// unrecognized value is a PROBLEM — absence defaults to "" (not blocked).
			if bf.BlockedBy != "" && !validBlockedBy[bf.BlockedBy] {
				add("%s: invalid blocked-by %q (want env)", path, bf.BlockedBy)
			}
			// parallel-streams is optional; absence is the one-worker default
			// and is never flagged. What IS flagged is a declaration that
			// cannot describe a split: fewer than two shards, a nameless or
			// duplicated shard, or a shard with no globs. This is SHAPE only —
			// the collision classes (path overlap, shared surfaces, symbol
			// coupling) need the file tree and are decided by
			// `statusgen shardcheck`, which the dispatcher runs. The lint must
			// not imply a shape-valid split is a safe one.
			for _, f := range checkParallelStreamShape(bf.ParallelStreams) {
				add("%s: %s", path, f)
			}
			if len(bf.ParallelStreams) > 0 && bf.Effort == "S" {
				notice("%s: brief %s declares a %d-shard split on an Effort: S brief — the split is gated to work big enough to pay for the coordination, and an S brief is not it", path, bf.Brief, len(bf.ParallelStreams))
			}
			// measures is optional; only a PRESENT-but-unrecognized queue name is
			// a PROBLEM. Absence is the neutral default and is never flagged. A
			// typo must be loud here: at board-build time an unreadable queue is
			// could-not-check and the brief is held back, so a silently accepted
			// bad name would take a brief off the board with nothing to fix.
			if bf.Measures != nil && !validMeasuresQueue[strings.TrimSpace(*bf.Measures)] {
				add("%s: unknown measures queue %q (want one of: %s) — the drain-before-instrument gate can only read a wired queue",
					path, *bf.Measures, strings.Join(measuresQueueNames(), ", "))
			}
			// homed-in is optional; only a PRESENT-but-malformed shape is a hard
			// PROBLEM echoing the bad value. Absence defaults to "" (in-repo) and
			// is never flagged. A malformed value is left OFF the row below (like
			// value/exec-tier) so a typo cannot silently exclude a brief from
			// Next-up — it reddens lint instead.
			if bf.HomedIn != "" && !validHomedInShape(bf.HomedIn) {
				add("%s: invalid homed-in %q (want <owner>/<repo>)", path, bf.HomedIn)
			}
			// satisfies: the RESERVED requirement citation (registers-v1 §6.5).
			// An absent list is never flagged — no brief is required to cite a
			// requirement at this version. A PRESENT ref is shape-validated
			// against the grammar (and its alias, for the cross-repo form,
			// against the same graph-repos registry the dependency-graph refs
			// use), and the NOTICE below is what keeps "parsed and reserved"
			// distinguishable from "silently ignored". Nothing here checks that
			// the cited requirement EXISTS: that is traceability, and it is
			// deliberately deferred.
			if len(bf.Satisfies) > 0 {
				reqReg := graphReposFor(s.Root)
				for _, ref := range bf.Satisfies {
					if ok, reason := validRequirementRef(ref, reqReg); !ok {
						add("%s: satisfies ref %s", path, reason)
					}
				}
				notice("%s: satisfies: %s (reserved, not gating)", path, requirementCountPhrase(len(bf.Satisfies)))
			}
			// budget: / outcome: — the cost and outcome lines. Absence of either
			// is never a PROBLEM here (the post-cutover outcome NOTICE lives in
			// lifecyclelint.go). A present budget must carry its unit; a present
			// outcome must be `none` or a requirement id the register defines.
			if bf.Budget != nil {
				if reason := budgetProblem(*bf.Budget); reason != "" {
					add("%s: budget %s", path, reason)
				}
			}
			if p := outcomeRevisionProblem(bf); p != "" {
				add("%s: outcome-revision %s", path, p)
			}
			if bf.Outcome != nil {
				probs, notes := outcomeChecks(*bf.Outcome, graphReposFor(s.Root), outcomeRegisterFor(s.Root))
				for _, p := range probs {
					add("%s: outcome %s", path, p)
				}
				for _, n := range notes {
					notice("%s: outcome %s", path, n)
				}
			}
			anyYes := false
			for _, v := range bf.Risk {
				if v == "yes" {
					anyYes = true
					break
				}
			}
			if anyYes && bf.Gate != "human" {
				add("%s: a risk answer is yes but gate is %q (must be human)", path, bf.Gate)
			}
			// gate-why (gate-why-rationale, PHASE 3): a risk-gated brief
			// (gate: human OR any risk answer yes) MUST record WHY it is gated.
			// This is now a hard PROBLEM (exit 1) — the backfill landed,
			// so every risk-gated brief on main carries a
			// gate-why, and a new one added without it fails --lint.
			if (bf.Gate == "human" || anyYes) && strings.TrimSpace(bf.GateWhy) == "" {
				add("%s: brief %s is risk-gated but has no gate-why — add a gate-why explaining what makes this brief risky", path, bf.Brief)
			}
			// why NOTICE (PHASE 1): every brief-v1 brief SHOULD
			// carry a why: — one to three lines a non-engineer could read and
			// justify the work from (not just the what). This is a NON-FATAL
			// NOTICE this phase so the ~94 un-backfilled briefs do not red-CI
			// on --lint. PHASE 3 flips this to a hard add(...) error once the
			// per-brief backfill lands — same pattern as gate-why.
			// Backfill strategy: active-stream briefs first; done/archived briefs
			// exempt. Follow-up brief(s) mirror the same sequence.
			//
			// Substance floor (landed BEFORE the backfill on purpose):
			// presence alone made a title-paste, ".", or "TODO" score as fully
			// compliant — zero information, and a hard-error flip on top of that
			// would lock the emptiness in permanently. A present why: must also
			// clear a minimum length and not be a substring/near-duplicate of the
			// title. Still a NOTICE, same severity as the presence check — the
			// hard-error flip is a separate future step.
			if trimmed := strings.TrimSpace(bf.Why); trimmed == "" {
				notice("%s: brief %s has no why: — add a why: explaining what makes this work worth doing (one to three lines a non-engineer could justify the work from)", path, bf.Brief)
			} else if reason := whySubstanceIssue(bf.Why, bf.Title); reason != "" {
				notice("%s: brief %s has a why: that fails the substance floor (%s) — write independent rationale, not a restated title or placeholder", path, bf.Brief, reason)
			}
			if len(bf.Sources) == 0 {
				add("%s: sources must be non-empty", path)
			}

			// Cross-check the stream README table: the row for this brief exists
			// and its Wave matches the frontmatter.
			var row *Brief
			for i := range s.Briefs {
				if s.Briefs[i].Num == num {
					row = &s.Briefs[i]
					break
				}
			}
			if row == nil {
				add("%s: no row %q in the %s README brief table", path, num, s.Name)
			} else {
				// Wire BriefFile data into the Brief row for eligibility
				// gating: brief-v1 briefs are
				// gated on their own typed depends list, not the whole-wave
				// rule; legacy briefs keep Schema="" and Depends nil.
				row.Schema = bf.Schema
				row.Depends = bf.Depends
				// unblocks: rides along for the critical tier's reciprocated
				// dependency graph only (buildReciprocatedRevDeps) — never a
				// score input; the score keeps reading Depends alone.
				row.Unblocks = bf.Unblocks
				// gates:/feathers: worm into the Brief row for the eligibility
				// evaluator (graph-execution/01) — brief-v2 only; nil for
				// brief-v1/legacy briefs, exactly like Depends above.
				row.Gates = bf.Gates
				// requires-milestones start gates resolve over the combined
				// milestone graph once the whole scan is in hand (milestonegraph.go).
				if len(bf.RequiresMilestones) > 0 {
					msPending = append(msPending, milestoneStartPending{path: path, stream: s, row: row, requires: bf.RequiresMilestones})
				}
				for _, sel := range bf.RefSelectors {
					if sel.Ref.Revision != 0 {
						v4Pending = append(v4Pending, briefV4PendingBinding{path: path, root: s.Root, row: row, sel: sel})
					}
				}
				row.Feathers = bf.Feathers
				// handoffs: reach the evaluator on the PRODUCER's row
				// (graph-execution/45); nil without the key.
				row.Handoffs = bf.Handoffs
				// value flows into the Next-up score;
				// an invalid value is caught above and left off the row so the
				// score falls back to med rather than trusting a bad token.
				if validValue[bf.Value] {
					row.Value = bf.Value
				}
				// exec-tier flows into the Brief row as a marker:
				// "strong" renders [exec:strong] in Next-up and Awaiting; absent
				// or "any" renders nothing. NEVER a score input.
				// Invalid values are caught above and left off the row.
				if validExecTier[bf.ExecTier] {
					row.ExecTier = bf.ExecTier
				}
				// Gate worms from BriefFile into the Brief row for render-time
				// Awaiting-board segmentation. Always
				// wired — brief-v1 always carries a validated gate.
				row.Gate = bf.Gate
				// blocked-by worms into the Brief row for the env-blocked
				// segment. Only wired when valid;
				// invalid values are caught above and left off the row.
				if validBlockedBy[bf.BlockedBy] {
					row.BlockedBy = bf.BlockedBy
				}
				// homed-in worms into the Brief row for the Next-up eligibility
				// exclusion, the [homed→<owner/repo>] marker and the board-honesty
				// integration. Only wired when the shape is VALID; a malformed
				// value is caught above and left off the row (like value/exec-tier)
				// so a typo reddens lint rather than silently taking the brief off
				// the board. NEVER a Next-up score input (F-09 scope note).
				if validHomedInShape(bf.HomedIn) {
					row.HomedIn = bf.HomedIn
				}
				// deliverable_repo/tracked-in/delivery worm into the Brief row
				// UNCONDITIONALLY — the sibling-merge
				// detector resolves deliverable_repo's alias and validates
				// tracked-in's §3.3 shape itself, the same split HomedIn's own
				// shape check keeps (validHomedInShape lives here because the
				// board rendering reads it directly; alias/ref resolution needs
				// the registry, which only siblingmerge.go has in hand).
				row.DeliverableRepo = bf.DeliverableRepo
				row.TrackedIn = bf.TrackedIn
				row.Delivery = bf.Delivery
				// issues: rides along as FULL refs for the critical tier's main-red
				// arm only (drivecritical.go). A bare number resolves against the
				// stream's own repo:; with none declared it cannot resolve, so it
				// is left off (the arm never guesses a repo). Never a score input.
				row.IssueRefs = nil
				if s.Repo != "" {
					for _, n := range bf.Issues {
						row.IssueRefs = append(row.IssueRefs, fmt.Sprintf("%s#%d", s.Repo, n))
					}
				}
				// measures worms into the Brief row for the drain-before-
				// instrument eligibility gate. Wired UNCONDITIONALLY — unlike
				// value/exec-tier/blocked-by, an invalid name is NOT dropped
				// back to the neutral default. Dropping it would convert a typo
				// into "no gate at all", which is precisely the fail-open the
				// gate exists to prevent; carried through, an unreadable queue
				// name becomes a named could-not-check on the board that points
				// straight at the brief to fix.
				row.Measures = bf.Measures
				// Evidence worms into the Brief row for render-time
				// VERIFY:PASS / VERIFY:FAIL classification.
				row.Evidence = bf.Evidence
				// withdrawn-date/-reason/superseded-by worm into the row for the
				// STATUS.md Withdrawn section and the depends-on-withdrawn NOTICE.
				if w := bf.Withdrawal; w != nil {
					row.WithdrawnDate = w.Date
					row.WithdrawnReason = w.Reason
					row.SupersededBy = w.SupersededBy
				}

				if row.Wave != bf.Wave {
					add("%s: frontmatter wave %d != README table wave %d", path, bf.Wave, row.Wave)
				}
				checkWithdrawalFile(add, notice, path, id, bf, row, s, withdrawRes)
				// A verified/done brief must carry real Evidence — a content row
				// beyond the contract comment.
				if (row.Status == "verified" || row.Status == "done") && !evidenceHasContent(bf.Evidence) {
					add("%s: status %q requires a filled ## Evidence section (a content row beyond the contract comment)", path, row.Status)
				}
				// A human-gated brief at done must name a human reviewer — a
				// "human:<name>" token in the Reviewed column; a
				// bare model sign-off does not close a risk-flagged brief.
				if bf.Gate == "human" && row.Status == "done" && !hasHumanReviewer(row.Reviewed) {
					add("%s: gate is human but the done Reviewed entry %q names no human — it needs a \"human:<name>\" token (e.g. 2026-07-15 human:alex)", path, row.Reviewed)
				}
				// An IRREVERSIBLE change — anything an author has flagged as unfixable
				// once shipped (on-ledger money AND publication-class work like a
				// released article or a committed-to name) — pulls the human gate one
				// step earlier: it may not even be marked `verified` on a model-only
				// sign-off. A model verifier can run the Verify table, but calling an
				// irreversible brief verified/done requires a human in the Reviewed
				// column; a model cannot pre-close a change that cannot be walked back.
				// If you flag irreversible:yes, a human signs off before verified.
				// (irreversible:yes implies gate:human via the anyYes check above, so
				// this only tightens the `verified` state.)
				if bf.Risk["irreversible"] == "yes" &&
					(row.Status == "verified" || row.Status == "done") && !hasHumanReviewer(row.Reviewed) {
					add("%s: risk.irreversible=yes but the %s Reviewed entry %q names no human — an irreversible brief needs a \"human:<name>\" review before it can be marked verified or done (a model verifier alone cannot close it)", path, row.Status, row.Reviewed)
				}

				// Risk-keyed verifier floor (methodology/19): a RISK-FLAGGED brief
				// (gate:human OR any risk answer yes) marked verified/done must be
				// verified by a human or by a runner ABOVE the floor — a model from
				// the belowFloorModels family list may verify a fully risk-clear
				// brief, but not a flagged one. The floor keys on CAPABILITY, not
				// price: see belowFloorModels in attribution.go for why a cheap-to-
				// run but strong model does not belong on the list. Irreversible
				// briefs are governed by the stricter human-at-verified rule just
				// above (via the Reviewed cell); that rule wins, so they
				// are EXEMPT here to avoid double-gating the same band.
				if (bf.Gate == "human" || anyYes) && bf.Risk["irreversible"] != "yes" &&
					(row.Status == "verified" || row.Status == "done") {
					if reason, failed := verifierFloorFailure(row.Verified); failed {
						add("%s: risk-flagged brief marked %s but the Verified cell %q does not clear the verifier floor — %s — risk-flagged briefs verify at a strong-tier runner or a human; %s — methodology/19", path, row.Status, row.Verified, reason, floorLintRemedy)
					} else if reason, failed := evidenceFloorFailure(bf.Evidence); failed {
						// The cell clears, but Evidence — the record of who actually
						// ran each row — shows the floor is not truly met. The floor
						// reads the complete signal, not just the one-line cell.
						add("%s: risk-flagged brief marked %s but its ## Evidence records rows run below the verifier floor with no strong-tier re-run curing them (%s) — the Verified cell %q names a clearing runner but does not speak for those rows — risk-flagged briefs verify at a strong-tier runner or a human; %s — methodology/19", path, row.Status, reason, row.Verified, floorLintRemedy)
					}
				}

				// Reviewed-cell attribution shape (methodology/19): at `done`, the
				// Reviewed cell must be a dated runner ("YYYY-MM-DD <runner>") — the
				// same shape attribution.go already requires of the Verified cell.
				// This makes the README's "runner-attribution on the Reviewed cell"
				// claim true. The gate:human human:<name> rule above is unchanged
				// (and remains stricter for risk-flagged briefs).
				if row.Status == "done" && !verifiedCellRe.MatchString(row.Reviewed) {
					add("%s: status done needs a dated Reviewed entry (\"YYYY-MM-DD <runner>\"); got %q — methodology/19", path, row.Reviewed)
				}

				// Decision-issue linkage, part (a): a gate:human
				// brief whose gate someone is actually WAITING on SHOULD carry a
				// decision-issue that tracks the human sign-off — the NOTICE fires
				// when the field is absent (invisible wait). "Waiting on" means
				// dispatched (in-progress) or awaiting sign-off (implemented/
				// verified). Backlog `todo` briefs are deliberately EXCLUDED here
				// — noticing every gated todo floods the register with items
				// nobody is waiting on; the brief's "top-of-Next-up"
				// case is covered by the Next-up-pick check in run() instead.
				if includeCostlyNotices {
					if message := waitingBriefNotice(s.Root, path, bf, row.Status); message != "" {
						notice("%s", message)
					}
				}
				// Decision-issue linkage, part (b): a done brief still carrying a
				// decision-issue whose outcome is NOT recorded in the brief body
				// — a decision was (presumably) made and closed without amending
				// the brief. A body reference to "#<NN>" counts as recorded; the
				// frontmatter linkage itself is the audit record and must STAY
				// (never advise deleting it). NOTICE only (not
				// PROBLEM); the true check (issue closed on GitHub, decision text
				// reflected) requires network access.
				if bf.DecisionIssue != 0 && row.Status == "done" &&
					!decisionIssueRefInBody(bf.Body, bf.DecisionIssue) {
					notice("%s: brief %s is done but its body never records the outcome of decision-issue #%d — append the chosen option (referencing #%d) to the brief; keep the frontmatter linkage as the audit record (part (b))", path, bf.Brief, bf.DecisionIssue, bf.DecisionIssue)
				}
				// Security-review recorded at done: a
				// risk-classed brief (gate:human OR any risk answer yes) at
				// `done` must carry the literal substring "security-review" in
				// its Reviewed cell (e.g. "2026-07-12 model:opus
				// +security-review(pass)"), matching the convention. NOTICE this
				// phase — the current tree has
				// risk-classed done rows with no such token; a follow-on brief
				// flips this to a hard PROBLEM after backfill (mirroring the
				// earlier backfill pattern).
				//
				// This is a FRONTMATTER-ONLY check: statusgen sees no diffs,
				// so the path-trigger class (a mislabeled brief touching a
				// risk-classified path, e.g. auth/) is covered by the desk-side
				// path triggers, not here. Only the brief's own risk classification
				// and its Reviewed cell are inspected.
				if (bf.Gate == "human" || anyYes) && row.Status == "done" && !strings.Contains(row.Reviewed, "security-review") {
					notice("%s: risk-classed brief %s is done but its Reviewed cell %q records no security-review — risk-classed briefs record a security review at done", path, bf.Brief, row.Reviewed)
				}
			}

			// edgeID is this brief's id in the form its depends:/unblocks: refs are
			// written in — <stream>/<NN>. A brief-v2 file's `brief:` is the
			// hierarchical <cell>:<repo>:<stream>:<NN> id, so keying the self-ref
			// check and the reciprocity index on bf.Brief directly never matched a
			// v2 ref: a v2 self-loop passed --lint and a one-sided v2 edge raised no
			// NOTICE (#1960). The filename-derived id (expectedBriefID, above) is
			// that <stream>/<NN> for both schemas — the v1 branch requires bf.Brief
			// to equal it and the v2 checks require the id to agree with the path —
			// and it drops no repo alias, so normalizeBriefKey's allow-list
			// (TestAliasDropGuard) stays as it is.
			edgeID := id
			if v4Snaps[s.Root] == nil {
				v4Snaps[s.Root] = briefSnapshot{}
			}
			v4Snaps[s.Root][edgeID] = briefSnapshotEntry{Version: bf.Version, ID: bf.ID}
			for _, ref := range bf.Depends {
				checkRef(add, path, "depends", ref, edgeID, byName)
			}
			// Accumulate the typed edge index for the reciprocity gate (below): the
			// declared depends/unblocks lists per <stream>/<NN> id. Built here — where
			// every brief file is already parsed — so the reciprocity pass needs no
			// second walk.
			recip.dependsOf[edgeID] = bf.Depends
			// handoffs: (graph-execution/45). The contract row must be in this
			// brief's own Verify table; the consumer's depends: is checked once
			// the whole scan's edge index is built (below).
			problems = append(problems, handoffContractRowProblem(path, bf)...)
			for _, h := range bf.Handoffs {
				checkRef(add, path, "handoffs", h.Consumer, edgeID, byName)
				handoffsPending = append(handoffsPending, handoffPending{path: path, producer: edgeID, consumer: h.Consumer})
			}
			recip.unblocksOf[edgeID] = bf.Unblocks
			recip.knownV1[edgeID] = true
			// Same-wave-dep lint: a brief's depends: must point
			// only to briefs in strictly-earlier waves. A same-wave dep breaks strict
			// wave-layering and miscomputes the critical path.
			// Safety: bf.Wave == 0 here always means wave was legitimately 0.
			// An unparseable wave causes parseBriefFile to return an error, and
			// checkBriefFiles skips the brief entirely via continue before reaching
			// this check. The dep wave is from the README table (authoritative);
			// frontmatter/README wave consistency for the dep is enforced at its
			// own lint pass where frontmatter.Wave is compared to README.Wave.
			for _, ref := range bf.Depends {
				parts := strings.SplitN(ref, "/", 2)
				if len(parts) != 2 {
					continue // malformed refs are caught by checkRef above
				}
				depStream, ok := byName[parts[0]]
				if !ok {
					continue // unknown stream caught by checkRef
				}
				// Find the dep's brief row to get its wave.
				depWave := -1
				for i := range depStream.Briefs {
					if depStream.Briefs[i].Num == parts[1] {
						depWave = depStream.Briefs[i].Wave
						break
					}
				}
				if depWave < 0 {
					continue // unknown brief caught by checkRef
				}
				if depWave >= bf.Wave {
					notice("%s: depends on %s (wave %d) but this brief is wave %d — deps must point to strictly-earlier waves (depWave < briefWave)",
						path, ref, depWave, bf.Wave)
				}
			}
			for _, ref := range bf.Unblocks {
				checkRef(add, path, "unblocks", ref, edgeID, byName)
			}
		}
	}
	// Dependency-edge reciprocity lint (phase 3, anti-gaming): every depends edge
	// feeding blockedCount should be reciprocated by the target's unblocks, so a brief
	// cannot inflate its blockedCount into the critical tier by manufacturing spurious
	// one-sided inbound edges. Runs once over the accumulated index.
	//
	// NOTICE tier (Ian's ruling): this is a data-quality lint, not a
	// security control. statusgen HEAD tightened it from a phase-1 blockedCount
	// heuristic into a hard reciprocity requirement, and ~104 legitimate older
	// one-sided edges across the source repo's streams predate the two-sided
	// convention — so shipping it at PROBLEM would redden statusgen-lint
	// board-wide on the next release + repin. It ships at NOTICE (non-fatal, exit
	// 0) until those edges are reconciled two-sided, then returns to PROBLEM.
	// Follow-up reconciliation is tracked as a separate backlog item (below).
	bindBriefV4Selectors(notice, v4Pending, v4Snaps)
	// The graph spans every stream of the run; a root this scan did not lint
	// reports its registry problem elsewhere, so its registry is read quietly
	// here (an unreadable one leaves its briefs' requirements unknown).
	applyMilestoneStartGates(add, notice, allStreams, msPending, v4Snaps, func(root string) *graphRepos {
		if graphRegLoaded[root] {
			return graphRegCache[root]
		}
		reg, _, _ := loadGraphRepos(root)
		return reg
	})
	problems = append(problems, handoffDependsProblems(handoffsPending, recip.dependsOf)...)
	notices = append(notices, recip.reciprocityNotices()...)
	problems = append(problems, withdrawnRowProblems(streams)...)
	sort.Strings(problems)
	sort.Strings(notices)
	return problems, notices
}

// depEdgeIndex is the typed dependency-edge index the reciprocity gate validates.
type depEdgeIndex struct {
	dependsOf  map[string][]string // <stream>/<NN> id → declared depends ids
	unblocksOf map[string][]string // <stream>/<NN> id → declared unblocks ids
	knownV1    map[string]bool     // typed-schema (brief-v1 or brief-v2) ids present, as <stream>/<NN>
}

func newDepEdgeIndex() *depEdgeIndex {
	return &depEdgeIndex{
		dependsOf:  map[string][]string{},
		unblocksOf: map[string][]string{},
		knownV1:    map[string]bool{},
	}
}

// reciprocityNotices is the anti-gaming reciprocity lint (phase 3). blockedCount is
// the reverse typed-`depends:` walk (buildRevDeps), so a brief could climb into the
// high-unblocks arm of the critical tier by manufacturing spurious INBOUND depends
// edges. This flags any depends edge A→B that B does not reciprocate with an
// `unblocks: A` — a genuine dependency is two-sided (the author-brief methodology
// requires both Depends-on and Unblocks), so an unreciprocated inbound edge is
// spurious. The critical tier's high-unblocks arm counts reciprocated edges only
// (buildReciprocatedRevDeps), so a one-sided edge cannot lift a brief there. That
// is a bar on one endpoint writing an edge alone, not proof an edge is genuine:
// one change that writes both endpoints still produces a reciprocated edge.
//
// TIER — NOTICE, not PROBLEM (Ian's ruling). This is a data-quality
// lint. The rule is stricter than the pinned release's, and ~104 legitimate
// older one-sided edges across the source repo's streams predate the two-sided
// convention; emitting PROBLEM would red statusgen-lint board-wide on the next
// release + repin. It emits NOTICE (non-fatal) until those edges are reconciled,
// then flips back to PROBLEM — tracked as a separate backlog item. The
// caller (checkBriefFiles) routes this into the `notices` channel accordingly.
//
// SCOPE (fail-safe against false positives): the check fires only when BOTH endpoints
// are typed-schema briefs, brief-v1 or brief-v2 (in knownV1, keyed <stream>/<NN>).
// A dangling edge (target absent) is left to checkRef; a self-loop is left to
// checkRef; a legacy (no schema) target — which declares no unblocks — is exempt
// so mixed corpora are not reddened for the pre-typed-edge convention.
func (idx *depEdgeIndex) reciprocityNotices() []string {
	var notices []string
	var ids []string
	for id := range idx.dependsOf {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, a := range ids {
		for _, b := range idx.dependsOf[a] {
			if b == a || !idx.knownV1[b] {
				continue // self-loop (checkRef) / dangling (checkRef) / legacy target (exempt)
			}
			reciprocated := false
			for _, u := range idx.unblocksOf[b] {
				if u == a {
					reciprocated = true
					break
				}
			}
			if !reciprocated {
				notices = append(notices, fmt.Sprintf(
					"%s: depends edge to %s is one-sided — %s declares `depends: %s` but %s does not list %s in its `unblocks:`. A genuine dependency is reciprocal (the target unblocks the dependent); reconcile the edge two-sided so blockedCount cannot be inflated into the critical tier (anti-gaming). Data-quality NOTICE; flips back to PROBLEM once the backlog is reconciled.",
					a, b, a, b, b, a))
			}
		}
	}
	return notices
}

// checkRef validates that a typed ID "<stream>/<NN>" resolves to a real brief
// row in a known stream. Brief numbers compare as strings to preserve leading
// zeros and alphanumeric suffixes ("12a"). selfID is the id of the brief that
// DECLARED the ref: a ref equal to it is self-referential (`a depends on a`) and a
// hard PROBLEM — part of the dependency-edge reciprocity gate (phase 3) that keeps
// a self-loop out of blockedCount. Pass "" to skip the self-ref check.
func checkRef(add func(string, ...any), path, kind, ref, selfID string, byName map[string]*Stream) {
	if selfID != "" && ref == selfID {
		add("%s: %s %q is self-referential (a brief may not %s itself) — a self-loop is a spurious dependency edge that would inflate blockedCount", path, kind, ref, kind)
		return
	}
	parts := strings.SplitN(ref, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		add("%s: %s %q is not a <stream>/<NN> id", path, kind, ref)
		return
	}
	s, ok := byName[parts[0]]
	if !ok {
		add("%s: %s %q references unknown stream %q", path, kind, ref, parts[0])
		return
	}
	for i := range s.Briefs {
		if s.Briefs[i].Num == parts[1] {
			return
		}
	}
	add("%s: %s %q references unknown brief %q in stream %s", path, kind, ref, parts[1], parts[0])
}

// riskKeySet returns keys as a membership set.
func riskKeySet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	return set
}

// outcomeRevisionRe is the revision-name grammar context-handoff-v3 records a
// product target revision in.
var outcomeRevisionRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// outcomeRevisionProblem checks a present outcome-revision: a revision name,
// binding an outcome the brief names (never `none`, never an absent outcome).
func outcomeRevisionProblem(bf *BriefFile) string {
	if bf.OutcomeRevision == nil {
		return ""
	}
	rev := *bf.OutcomeRevision
	if bf.Outcome == nil || strings.TrimSpace(*bf.Outcome) == outcomeNone {
		return fmt.Sprintf("%q binds no outcome — it is the product target revision of the outcome: key, which is absent or none", rev)
	}
	if !outcomeRevisionRe.MatchString(rev) {
		return fmt.Sprintf("%q is not a revision name (lowercase letters and digits, then '.', '_' or '-')", rev)
	}
	return ""
}
