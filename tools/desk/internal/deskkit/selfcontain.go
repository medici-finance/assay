package deskkit

// selfcontain.go — the PUBLIC-REPO SELF-CONTAINMENT scan (#203).
//
// WHAT IT IS FOR, and why the secret scan does not already cover it. bodycheck.go asks one
// question of every outward body: does this text carry a CREDENTIAL. That question is
// answered identically whatever repo the body is going to, and it is the right question for
// a private repo, where the readership is already inside the house.
//
// A PUBLIC repo has a second failure mode the credential question cannot see. A body can be
// entirely free of secrets and still not be SELF-CONTAINED: it can carry a private
// repository's name, a cross-repo issue reference that resolves only inside the house, an
// absolute path off the author's own machine, a dispatch session id, a scratch worktree
// name, or an identifier out of a register that is deliberately not published. None of that
// is a credential; all of it is disclosure, and every category has reached a public surface
// at least once. Until now the only control was a sentence in a skill body that each worker
// had to remember — which is the shape of control that has already failed here repeatedly
// (#685's hand-maintained counts, #592, #627). #203 is the ask to move it into the tool.
//
// THE SPLIT BETWEEN REFUSE AND NOTICE is the three-state instrument rule, not a softness.
// A category REFUSES when the span it matches is unambiguous — a full `owner/name` slug of a
// repo the roster says is private, an absolute path under a machine-local root, a session
// UUID. A category NOTICES when the check could not actually decide: a bare `#N` with no
// reference number to compare against, a bare short name that is also an ordinary English
// word, a withheld-identifier set the deployment never configured. A notice says what was
// NOT checked, in its own words, rather than rounding a could-not-check up to a pass or down
// to a refusal the author cannot act on. The expensive direction here is the false refusal
// (#209, #1255: refusing legitimate `file:line` references starved the desk's write budget),
// so the ambiguous half deliberately warns.
//
// WHAT IS NEVER COMPILED IN. The private repo names, the aliases and the withheld register
// identifiers are all DEPLOYMENT VALUES read at run time from the roster
// (ASSAY_ALLOWED_REPOS, ASSAY_REPO_ALIASES, ASSAY_WITHHELD_IDENTIFIERS). Embedding any
// of them in this file would make the shipped binary the leak the scan exists to prevent —
// the same reasoning sweepconfig.go records for the disclosure sweep's routed-away set. An
// adopter with none of it configured gets a complete, usable configuration: the machine-
// shaped categories (absolute paths, session ids, worktree names) still work, and the
// register category degrades to a NOTICE.

import (
	"fmt"
	"github.com/medici-finance/assay/statusgen/fact"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// SurfaceBodyPublic is the surface name for the public-repo self-containment scan, named
// alongside SurfaceBody (bodycheck.go) so a refusal says which scan produced it. Callers
// that scan a named surface pass their own noun phrase ("PR body", "comment body") and this
// is the default.
const SurfaceBodyPublic = "public body"

// minShortNameNotice is the shortest private-repo SHORT NAME that earns a notice. See the
// noise-floor note at its only use: shorter tokens are ordinary English and a notice keyed
// on one fires on nearly every body. The full `owner/name` slug refuses at any length, so
// this bounds only the advisory half.
const minShortNameNotice = 4

// EnvWithheldIdentifiers names the roster key carrying the register identifiers a PUBLIC
// body must not name — stream slugs and brief ids that live in a register the house does
// not publish, comma-separated:
//
//	ASSAY_WITHHELD_IDENTIFIERS=<slug>,<other-slug>
//
// It is HOUSE configuration and is never compiled in, for the reason recorded at the top of
// this file. UNSET is not an error and not a refusal: an adopter with no withheld register
// gets a NOTICE saying the category was not checked, and every other category still runs.
//
// A configured slug matches both the bare slug and any `<slug>/<NN>` brief id under it.
//
// It resolves like every other ASSAY_ key — roster.env, overridden by the environment; see
// WithheldIdentifiers. It was env-ONLY until #490, which is the failure mode that rule
// exists to prevent: the key was RECOGNISED by the roster parser (so a roster carrying it
// loaded clean) and then never applied, leaving the operator with a control they had
// configured, that reported itself unconfigured, and that never ran.
//
// KEEP IN SYNC with parseConfig's `known` map in rosterconfig.go: an unrecognised key in the
// ASSAY_ namespace draws a NOTICE (it no longer refuses, #1261) and is NOT applied, so a house
// that sets this without the key being recognised would run without the withheld category
// of the scan, with only that NOTICE (which forces the full config echo) to say so.
const EnvWithheldIdentifiers = "ASSAY_WITHHELD_IDENTIFIERS"

// SelfContainOpts is what the scan needs to know about the write it is guarding.
type SelfContainOpts struct {
	// Repo is the owner/name the body will be posted to. The scan never flags the target
	// repo's own name or short label.
	Repo string
	// NumberHint is a number known to exist on Repo — the PR being replied to, the issue a
	// trailer resolves to. It is the only offline evidence available for the bare-`#N`
	// heuristic: a body's own repo cannot own a number far past one that already exists on
	// it. Zero means "no hint", and the bare-`#N` category then reports itself unchecked
	// rather than guessing. It is never a network read: the offline envelope forbids one,
	// and a scan that reaches the network fails open when the network is down.
	NumberHint int
	// Notices is where NOTICE lines are written. nil means os.Stderr. Desks run silent on
	// stdout, so notices go to stderr exactly as PublicRepoGate's bless notice does.
	Notices io.Writer
	// FilePath and FileSource are set ONLY by the outbound check for a kind-`file` field
	// (OutboundWrite.FileSources): the repo-relative path the scanned text was taken from,
	// and that file's FULL new-side content. They feed exactly one decision —
	// briefIDExemptLine — and FileSource is never scanned itself. Both empty (every body,
	// commit message, ref and title) means no exemption: the scan is what it always was.
	FilePath   string
	FileSource string
	// InFile is set ONLY by the outbound check, for a kind-`file` write's content and path
	// fields (whether or not FileSources has an entry for them) and never for its commit
	// message (OutboundFieldCommitMessage): the scanned text is a file's content or path. It
	// feeds exactly one decision — the session-id arm's synthetic-fixture
	// exemption (isSyntheticFixtureUUID) — so false (every body, commit message, ref and
	// title) means that exemption does not apply.
	InFile bool
}

var (
	// reAbsMachinePath matches an absolute path under a machine-local root. These roots are
	// GENERIC (every unix developer machine and every CI runner has them) rather than
	// house-specific, so naming them here discloses nothing. `/tmp/tracker-` and
	// `/private/tmp/tracker-` are the sanctioned worktree prefix deskwt mints under.
	//
	// The trailing `+` — at least ONE character past the root — is load-bearing and is the
	// #380 lesson applied before it can bite. A guard that fires on its own documentation
	// gets routed around rather than fixed, and the ROOT ALONE is what documentation of this
	// check is made of: `deskpr --help`, the worker kit clause, this file's own comments and
	// the PR body that introduces it all have to spell `/Users/` to say which roots are
	// covered. A bare root with nothing after it also discloses nothing — `/Users/` names no
	// user, no machine and no directory — while a real leaked path always carries at least
	// one component. So the one shape the scan must tolerate is exactly the one that carries
	// no information.
	reAbsMachinePath = regexp.MustCompile(`(?:/Users/|/home/|/private/tmp/|/private/var/folders/|/tmp/tracker-)[^\s"'` + "`" + `)\]>,;]+`)
	// reWinUsersPath and reWinUNCPath are the Windows half of the same class
	// (desktools-v2/12): a drive-letter path under the Users root (`C:` + `\Users\` or its
	// forward-slash form, any case — every profile, AppData and temp directory lives there)
	// and a UNC path naming a host and a share. Each candidate is confirmed with
	// IsAbsFor("windows", …) before it refuses, so the class has ONE definition of
	// "absolute" on both sides of the seam.
	//
	// The #380 lesson holds here too, by requiring a component that starts with a letter or
	// digit: the bare root, a `…` placeholder after it, and a `<host>`/`<share>` placeholder
	// carry no information and are what documentation of this check spells. A UNC host needs
	// two characters so a regex escape pair (a backslash pair, a letter, a backslash, a
	// letter) is not read as a host and share.
	//
	// The UNC matcher takes separators the way the drive matcher does: either direction and
	// any run of them, both before the host and between host and share. IsAbsFor accepts any
	// two leading separators, and Windows itself resolves `//host/share` and a mixed
	// `\\host/share` to the same share, so each is the same leak; a body that went through a
	// JSON or Go string escape doubles every backslash, and must not slip past by that alone.
	// findAbsMachinePath drops the two shapes that are not UNC at all: a run after `:` (a URL
	// scheme's `//`) and a run after a letter or digit (a doubled separator inside a path).
	reWinUsersPath = regexp.MustCompile(`(?i)\b[a-z]:[\\/]+users[\\/]+[\p{L}\p{N}_$][^\s"'` + "`" + `)\]>,;]*`)
	reWinUNCPath   = regexp.MustCompile(`[\\/]{2,}[\p{L}\p{N}][\p{L}\p{N}._$-]+[\\/]+[\p{L}\p{N}_$][^\s"'` + "`" + `)\]>,;]*`)
	// reRegexEscapeBody matches one backslash-delimited segment of a UNC-shaped match that is
	// really a regex or string escape body (#7838): `x` and two hex digits, `u` and four, or
	// `U` and eight, optionally trailed by the range or name punctuation a character class
	// puts next to it (`x00-`). A JSON-escaped or Go-quoted character class holding a
	// control-character range is a run of backslashes, one such body as "host" and the next
	// as "share"; it names no machine.
	reRegexEscapeBody = regexp.MustCompile(`^(?:x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8})[._$-]*$`)
	// reWorktreeName matches a scratch worktree directory name written WITHOUT its leading
	// path — `tracker-<item>` — which is how it most often reaches a body (a command line, a
	// "my worktree is …" sentence). deskwt mints exactly this shape (cmd/deskwt).
	//
	// The leading group is the token boundary (#2080): the name starts the text, or follows
	// a byte that is NOT a letter, digit, `_` or `-`. That covers a `/` path segment,
	// whitespace and punctuation, which is everywhere a minted name can appear, and it
	// leaves a hyphenated compound alone. The old `\b` boundary also held after `-`, so the
	// prefix word in the middle of a compound (a finding-block class label) refused a body
	// that named no worktree. RE2 has no lookbehind, so the boundary byte is part of the
	// match; group 1 is the name, and worktreeNameFinder reports only that.
	reWorktreeName = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])(tracker-[A-Za-z0-9][A-Za-z0-9._-]*)`)
	// reSessionUUID matches the session id shape the agent tooling mints (a lowercase hex
	// UUID). Anchored on the full 8-4-4-4-12 grouping so an ordinary hyphenated word or a
	// git SHA cannot match it.
	//
	// Two exemptions, both on this arm only, both decided in selfContainFindings: the brief-v2
	// frontmatter `id:` line of a brief file (#2022, briefIDExemptLine), and — in a FILE's
	// content only (SelfContainOpts.InFile) — a match whose FIRST group is exactly eight
	// zeros (#2217, isSyntheticFixtureUUID). The second is safe by content alone, with no
	// path condition: the agent tooling mints random v4 session ids, and a minted id has an
	// all-zero first group with probability about 2^-32, so that shape is a synthetic
	// fixture marker (test files, testdata, schema examples, spec text), never a leaked
	// session. A first group with any non-zero digit — all zeros but one included — is not
	// exempt, and a body, commit message, ref or title never is.
	reSessionUUID = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	// reAgentID matches the dispatch tooling's agent-directory id (`agent-<hex>`).
	reAgentID = regexp.MustCompile(`\bagent-[0-9a-f]{8,}\b`)
	// reQualifiedRef matches an `owner/name` slug, optionally with a `#N` issue reference.
	// Group 1 is the slug, group 2 the number (empty when absent).
	reQualifiedRef = regexp.MustCompile(`\b([A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*)(?:#([0-9]+))?`)
	// reShortRef matches a bare short-name issue reference — `alias#N`.
	reShortRef = regexp.MustCompile(`\b([A-Za-z0-9][A-Za-z0-9._-]*)#([0-9]+)`)
	// reBareRef matches a bare `#N` that is NOT preceded by a name (reShortRef's case) and
	// not part of a fragment or a markdown heading.
	reBareRef = regexp.MustCompile(`(^|[\s(\[,;])#([0-9]+)\b`)
	// reBriefID matches a `<slug>/<NN>` brief id.
	reBriefID = regexp.MustCompile(`\b([a-z0-9][a-z0-9-]*)/([0-9]{1,3})\b`)
	// reBriefFrontmatterID is the ONE line shape the session-id arm exempts (#2022): a
	// brief-v2 frontmatter `id:` line whose WHOLE value is a lowercase hex UUID, bare or
	// double-quoted (the two spellings the brief files carry). Anchored on both ends of the
	// raw line, so leading indentation (a nested key), a trailing comment or any text after
	// the UUID, a CR, an uppercase or undashed UUID, or any other key all fall outside it.
	reBriefFrontmatterID = regexp.MustCompile(
		`^id: (?:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")$`)
	// reFrontmatterIDKey matches ANY top-level `id` key line, however spelled (quoted key,
	// space before the colon). It counts keys, so a frontmatter carrying a second `id`
	// key — a duplicate YAML key — earns no exemption at all.
	reFrontmatterIDKey = regexp.MustCompile(`^["']?id["']?\s*:`)
)

// briefIDExemptLine returns the 1-based line of scanned that the session-id arm exempts, or
// 0 for none. It is the whole of the #2022 exemption, and every condition FAILS CLOSED —
// any one not established means 0, and the arm refuses exactly as before:
//
//   - filePath is a brief file, `docs/streams/**/brief-*.md` (isBriefPath);
//   - source, the file's FULL new-side content, opens with a `---` fence on its first line
//     and closes it on a later line (the frontmatter statusgen reads);
//   - that frontmatter holds exactly ONE top-level `id` key, and its line is exactly
//     reBriefFrontmatterID;
//   - scanned — the added-lines view the check actually reads, placed at real line
//     numbers — carries that very line, byte-identical, at the same line number.
//
// The last condition is why the full content is needed and is not enough on its own: the
// added-lines view alone cannot show that a line sits between the fences (a modified file's
// fences are unchanged context, so they are blank in it), and the full content alone cannot
// show which line the scan is looking at. A caller whose view is not line-aligned with
// source (a compacted diff) gets no exemption, never a misplaced one.
func briefIDExemptLine(filePath, source, scanned string) int {
	if source == "" || !isBriefPath(filePath) {
		return 0
	}
	src := strings.Split(source, "\n")
	closeAt := fact.FrontEnd(src)
	if len(src) < 3 || closeAt == 0 {
		return 0 // unterminated: there is no frontmatter to be inside
	}
	idx, keys := -1, 0
	for i := 1; i < closeAt; i++ {
		if reFrontmatterIDKey.MatchString(src[i]) {
			keys++
			if reBriefFrontmatterID.MatchString(src[i]) {
				idx = i
			}
		}
	}
	if keys != 1 || idx < 0 {
		return 0
	}
	got := strings.Split(scanned, "\n")
	if idx >= len(got) || got[idx] != src[idx] {
		return 0
	}
	return idx + 1
}

// syntheticFixtureUUIDHead is the ONE first group the synthetic-fixture exemption admits:
// exactly eight zeros (#2217). It is spelled as a constant so the exemption is an exact
// comparison against it, never a pattern that could widen.
const syntheticFixtureUUIDHead = "00000000-"

// isSyntheticFixtureUUID reports whether m, a reSessionUUID match, is a synthetic fixture id:
// its first group is exactly eight zeros. reSessionUUID's leading `\b` and fixed 8-digit
// group mean the match's first nine bytes are the whole first group and its dash, so a
// prefix comparison is the exact test — `00000001-…` and every other first group fail it.
func isSyntheticFixtureUUID(m string) bool {
	return strings.HasPrefix(m, syntheticFixtureUUIDHead)
}

// isBriefPath reports whether p, a repo-relative slash path, is `docs/streams/**/brief-*.md`.
// Every segment must be a real name (no empty, `.` or `..` segment), so the prefix cannot
// be reached by a path that resolves elsewhere.
func isBriefPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "docs/streams/")
	if !ok || strings.Contains(p, `\`) {
		return false
	}
	segs := strings.Split(rest, "/")
	for _, s := range segs {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	ok, err := path.Match("brief-*.md", segs[len(segs)-1])
	return ok && err == nil
}

// WithheldIdentifiers returns the house-configured withheld register identifiers for
// EnvWithheldIdentifiers, lowercased, split on commas and trimmed, with empties dropped.
// A nil return is the UNSET case and is a complete adopter configuration — see the const.
//
// TWO SOURCES, in the order every other ASSAY_ key uses: the ENVIRONMENT when it carries a
// non-empty value, otherwise the ROSTER (EffectiveConfig, parsed by parseConfig through the
// same splitWithheldIdentifiers below, so the two sources cannot normalise differently).
// Unset in BOTH is the nil case above.
//
// Why the roster arm had to be added (#490): roster.env is the documented home of every
// other ASSAY_ value, so a house that configured the withheld set there got the NOTICE — the
// register category silently not running — on every public write unless each shell that ran
// deskpr/deskpost ALSO exported the variable. A control that is configured and not applied
// is worse than an absent one, because the operator believes the scan runs.
//
// Why the env arm STAYS, and why reading it here is not the env-roster hole ClassWrite's
// readRawConfig closes: the roster ITSELF is still file-only for a write-class tool — this
// reads one deployment VALUE, not the trust roster, and no trust decision consults it. Its
// only effect is on which spans this scan REFUSES, and an operator who can set this
// process's environment can already choose not to run the scan at all.
func WithheldIdentifiers() []string {
	if env := splitWithheldIdentifiers(os.Getenv(EnvWithheldIdentifiers)); len(env) > 0 {
		return env
	}
	return EffectiveConfig().WithheldIdentifiers
}

// splitWithheldIdentifiers is the ONE normalisation for a raw EnvWithheldIdentifiers value,
// shared by the accessor above and by parseConfig's roster arm: lowercased, split on commas,
// trimmed, empties dropped, nil for an empty or blank value.
func splitWithheldIdentifiers(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// SelfContainApplies reports whether the public-repo self-containment scan applies to a
// write targeting repo.
//
// Two conditions, and each is deliberately the conservative reading of a boundary #203 drew:
//
//   - the roster must be CONFIGURED. An adopter with no roster gets no new refusals out of
//     nowhere: every repo would otherwise read as VisibilityUnknown and the scan would run
//     on writes the tool has never gated before.
//   - the repo must not be KNOWN-PRIVATE. This is VisibilityRiskClassed's rule, reused
//     rather than restated: everything except an explicitly-private repo is in scope, so a
//     repo whose entry omits its visibility is scanned (fail closed) rather than skipped.
//     #203's boundary "Private repos: unchanged" is exactly the private arm of that.
//
// It reads the CONFIGURED visibility, never the live API. That is the same split
// repovis.go documents in the opposite direction and for the same reason: a gate that has to
// reach the network fails open when the network is down, and this one runs before any write.
// PublicRepoGate still does the live visibility read for the `:public` / `:internal`
// authorization it owns.
func SelfContainApplies(repo string) bool {
	if !EffectiveConfig().Configured() {
		return false
	}
	return VisibilityRiskClassed(repo)
}

// NamesSession reports whether s holds a session or agent id that the self-containment pass
// refuses, so a tool can leave out an id it would otherwise publish by default.
func NamesSession(s string) bool { return reSessionUUID.MatchString(s) || reAgentID.MatchString(s) }

// SelfContainCheck runs the public-repo self-containment scan over content and returns a
// Refused error (exit 5) naming the first offending span and its category, or nil.
//
// It is a NO-OP when SelfContainApplies(o.Repo) is false, so callers may call it
// unconditionally; the visibility decision lives in one place rather than at each call site.
//
// NOTICE lines are written to o.Notices (default stderr) whether or not the scan refuses —
// a could-not-check is reported as itself, never suppressed by a later verdict.
//
// surface is the caller's own noun phrase ("PR body", "comment body"); empty means
// SurfaceBodyPublic.
func SelfContainCheck(surface string, content []byte, o SelfContainOpts) error {
	if !SelfContainApplies(o.Repo) {
		return nil
	}
	if surface == "" {
		surface = SurfaceBodyPublic
	}
	w := o.Notices
	if w == nil {
		w = os.Stderr
	}
	refusal, notices := selfContainScan(surface, string(content), o)
	for _, n := range notices {
		fmt.Fprintf(w, "NOTICE: %s\n", n)
	}
	if refusal != "" {
		return Refused(refusal)
	}
	return nil
}

// selfContainScan is the pure half: it returns the refusal message (empty when clean) and
// the notice lines, with no I/O and no configuration reads of its own beyond the roster
// accessors. Split out so tests can assert on both halves without capturing streams.
//
// The refusal is the FIRST finding selfContainFindings reports, so the precedence the
// categories have always had (machine-shaped spans first, then private slugs, then the
// withheld register) is unchanged.
func selfContainScan(surface, s string, o SelfContainOpts) (refusal string, notices []string) {
	findings, notices := selfContainFindings(surface, s, o)
	if len(findings) > 0 {
		refusal = selfContainRefusal(surface, findings[0])
	}
	return refusal, notices
}

// scFinding is one refusing self-containment match.
type scFinding struct {
	// category is the category's own noun phrase ("private repository name", …).
	category string
	// span is the offending text as the scan saw it.
	span string
	// why is the category's reason clause.
	why string
	// withheld marks the withheld-register category, whose refusal is not overridable
	// from a verb (scanoverride.go).
	withheld bool
	// line is the 1-based line of the span on the scanned surface.
	line int
}

// selfContainRefusal renders one finding as the refusal message SelfContainCheck returns.
func selfContainRefusal(surface string, f scFinding) string {
	return fmt.Sprintf("refused: %s is not self-contained — %s %q %s. "+
		"A public body must stand alone for a reader outside this house; reword the span "+
		"(see `deskpr --help`, PUBLIC-REPO SELF-CONTAINMENT, for the categories)",
		surface, f.category, f.span, f.why)
}

// findAbsMachinePath returns the earliest absolute machine path in s — a POSIX path under a
// machine-local root, or a Windows drive-letter path under the Users root or UNC path that
// IsAbsFor confirms absolute on windows — or nil.
func findAbsMachinePath(s string) []int {
	var best []int
	if loc := reAbsMachinePath.FindStringIndex(s); loc != nil {
		best = loc
	}
	for _, re := range [...]*regexp.Regexp{reWinUsersPath, reWinUNCPath} {
		for _, loc := range re.FindAllStringIndex(s, -1) {
			if best != nil && loc[0] >= best[0] {
				break
			}
			if re == reWinUNCPath && loc[0] > 0 && notUNCLead(s[loc[0]-1]) {
				continue
			}
			if re == reWinUNCPath && uncIsEscapeRun(s[loc[0]:loc[1]]) {
				continue
			}
			if IsAbsFor("windows", s[loc[0]:loc[1]]) {
				best = loc
				break
			}
		}
	}
	return best
}

// machineShapeFinder is what the machine-shape arm of selfContainFindings loops over: a
// compiled regexp satisfies it as is, and absMachinePathFinder adapts findAbsMachinePath so
// the absolute-path category shares the loop (and its all-matches exemption walk) with the
// other three. worktreeNameFinder adapts reWorktreeName the same way, trimming its boundary
// byte from the span.
type machineShapeFinder interface {
	FindAllStringIndex(s string, n int) [][]int
}

// absMachinePathFinder reports at most the earliest absolute machine path, which is all the
// arm reads (it refuses on the first non-exempt match). Like a regexp, n == 0 matches
// nothing.
type absMachinePathFinder struct{}

func (absMachinePathFinder) FindAllStringIndex(s string, n int) [][]int {
	if n == 0 {
		return nil
	}
	if loc := findAbsMachinePath(s); loc != nil {
		return [][]int{loc}
	}
	return nil
}

// worktreeNameFinder reports reWorktreeName's group 1, the worktree name without the
// boundary byte in front of it, so a refusal names exactly the span the author has to edit.
// The name's trailing run is greedy, so the byte after a match is never a name byte; when
// that byte is the boundary of a following candidate, the previous match has not consumed it.
type worktreeNameFinder struct{}

func (worktreeNameFinder) FindAllStringIndex(s string, n int) [][]int {
	var out [][]int
	for _, m := range reWorktreeName.FindAllStringSubmatchIndex(s, n) {
		out = append(out, m[2:4])
	}
	return out
}

// uncIsEscapeRun reports whether a whole UNC-shaped match is a run of regex or string escapes
// rather than a machine path: EVERY backslash-delimited segment — host, share and the rest of
// the greedy tail — is an escape body (reRegexEscapeBody). A `/` separator stays inside its
// segment and fails the anchored body pattern, so a forward-slash spelling never qualifies
// (an escape is never written with `/`). Deciding on the host alone would exempt a real host
// that happens to be named like one (`x86`, `x64`) and, because the scan resumes after the
// whole match, would hide a real path the greedy tail ran on into; requiring every segment
// leaves no machine name anywhere in a skipped span.
func uncIsEscapeRun(m string) bool {
	seen := false
	for _, seg := range strings.Split(m, `\`) {
		if seg == "" {
			continue
		}
		if !reRegexEscapeBody.MatchString(seg) {
			return false
		}
		seen = true
	}
	return seen
}

// notUNCLead reports whether the byte before a UNC-shaped separator run means the run is not
// a UNC prefix: a `:` ends a URL scheme (`https://host/path`), and a letter or digit means
// the run is a doubled separator inside a path (`dir//sub/file`).
func notUNCLead(c byte) bool {
	return c == ':' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// selfContainFindings is the collector behind selfContainScan: EVERY refusing finding, in
// category order, plus the notice lines. The outbound-write check (outbound.go) reads the
// whole list, because whether a write may be overridden depends on whether ANY finding is
// in a non-overridable category, not only on the first.
func selfContainFindings(surface, s string, o SelfContainOpts) ([]scFinding, []string) {
	priv, privShort := privateRepoNames(o.Repo)
	return scanSelfContainment(surface, s, o, priv, privShort, WithheldIdentifiers())
}

func scanSelfContainment(surface, s string, o SelfContainOpts, priv, privShort map[string]bool, withheld []string) (findings []scFinding, notices []string) {
	// The workpad marker line (workpad.go) is exempt from every
	// category below by EXACT LINE match — see StripWorkpadMarkerLine's own comment. It is
	// a fixed, content-free string with no slash, no `#N`, no path and no session/agent
	// id shape, so nothing here would flag it today; the strip makes that guaranteed
	// rather than incidental, the same way bodycheck.go's scanSurface guarantees it for
	// the credential scan.
	s = StripWorkpadMarkerLine(s)
	refuse := func(category, span, why string, at int, withheld bool) {
		findings = append(findings, scFinding{
			category: category, span: span, why: why, withheld: withheld, line: lineOf(s, at),
		})
	}

	// --- category: machine-local absolute paths, worktree names, session and agent ids ---
	//
	// These are the unambiguous half of the scan: every shape here is minted by tooling and
	// none of them can be a legitimate part of a public body. They are checked FIRST so the
	// refusal a worker sees names the span that is easiest to fix.
	//
	// TWO exemptions, on the session-id arm only. (1) #2022: the brief-v2 frontmatter `id:`
	// line of a brief file, established against the file's full content by
	// briefIDExemptLine. A brief id is a public identifier the board resolves, not a session.
	// (2) #2217: in a file's content only (o.InFile), a UUID whose first group is exactly
	// eight zeros (isSyntheticFixtureUUID) — a synthetic fixture id, decided by content alone
	// (see reSessionUUID's comment for why that is safe). The arm still refuses every other
	// UUID in the same text — the first NON-exempt match is reported — and a body, commit
	// message, ref or title gets neither exemption.
	exemptLine := briefIDExemptLine(o.FilePath, o.FileSource, s)
	for _, m := range [...]struct {
		re       machineShapeFinder
		category string
		why      string
	}{
		{absMachinePathFinder{}, "absolute machine path", "resolves only on the machine that wrote it"},
		{worktreeNameFinder{}, "scratch worktree name", "names a throwaway directory nobody else has"},
		{reSessionUUID, "session id", "identifies an agent session, not anything a reader can look up"},
		{reAgentID, "agent id", "identifies an agent session, not anything a reader can look up"},
	} {
		for _, loc := range m.re.FindAllStringIndex(s, -1) {
			if m.re == reSessionUUID && exemptLine > 0 && lineOf(s, loc[0]) == exemptLine {
				continue
			}
			if m.re == reSessionUUID && o.InFile && isSyntheticFixtureUUID(s[loc[0]:loc[1]]) {
				continue
			}
			refuse(m.category, s[loc[0]:loc[1]], m.why, loc[0], false)
			break
		}
	}

	// --- category: cross-repo references to a private repo ---
	//
	// A QUALIFIED `owner/name` slug is unambiguous, so it refuses whether or not it carries
	// a `#N`. The slug alone is the disclosure — #203's report is about a body naming a
	// house repo, not only about the issue number hanging off it.
	for _, idx := range reQualifiedRef.FindAllStringSubmatchIndex(s, -1) {
		slug := strings.ToLower(s[idx[2]:idx[3]])
		// A sentence-ending period can be absorbed into the repository name.
		if !priv[slug] && !priv[strings.TrimRight(slug, ".")] {
			continue
		}
		whole := s[idx[0]:idx[1]]
		if idx[4] >= 0 && idx[5] > idx[4] {
			refuse("cross-repo reference", whole, "points into a repository the roster marks PRIVATE", idx[0], false)
			continue
		}
		refuse("private repository name", whole, "names a repository the roster marks PRIVATE", idx[0], false)
	}
	// An `alias#N` cross-repo reference resolves through the roster's own alias map, so it
	// refuses on exactly the aliases the deployment configured and on nothing else.
	for _, idx := range reShortRef.FindAllStringSubmatchIndex(s, -1) {
		if privShort[strings.ToLower(s[idx[2]:idx[3]])] {
			refuse("cross-repo reference", s[idx[0]:idx[1]], "points into a repository the roster marks PRIVATE", idx[0], false)
		}
	}

	// --- category: withheld register identifiers (house config only) ---
	//
	// REFUSES when the deployment configured a withheld set and the body names one of its
	// slugs or a brief id under it. NOTICES — never refuses — when the key is absent, so an
	// adopter with no withheld register is not blocked by a check it cannot satisfy.
	//
	// The notice names BOTH sources (#490). "unset" alone sent an operator who HAD
	// configured the key — in roster.env, where every other ASSAY_ value lives — looking for
	// a typo in a file that was correct, rather than at the reader that was not consulting
	// it. A could-not-check has to say where it looked.
	if len(withheld) == 0 {
		notices = append(notices, fmt.Sprintf(
			"%s: withheld register identifiers NOT CHECKED — %s is not configured in roster.env "+
				"or the environment, so this scan cannot know which stream slugs or brief ids "+
				"this deployment withholds. Every other category ran.",
			surface, EnvWithheldIdentifiers))
	} else {
		// Brief ids FIRST, so a `<slug>/<NN>` span is reported whole. The bare-slug arm
		// below would otherwise fire on the slug half and name a shorter span than the one
		// the author has to edit — a refusal that under-reports its own span costs a round
		// trip, which is #328's lesson about surface naming applied one level down.
		lower := strings.ToLower(s)
		for _, idx := range reBriefID.FindAllStringSubmatchIndex(s, -1) {
			for _, id := range withheld {
				if strings.ToLower(s[idx[2]:idx[3]]) == id {
					refuse("withheld register identifier", s[idx[0]:idx[1]],
						"names a brief in a register this deployment does not publish", idx[0], true)
				}
			}
		}
		for _, id := range withheld {
			at := tokenIndex(lower, id)
			if at < 0 {
				continue
			}
			refuse("withheld register identifier", id,
				"names an entry in a register this deployment does not publish", at, true)
		}
	}

	// --- notice-only: bare `#N`, and bare private short names ---
	//
	// Both are HEURISTIC, and #203 asks for a warning rather than a refusal on exactly this
	// ground: a bare `#N` is the correct spelling for this repo's OWN issues (refusing it
	// would refuse the normal case), and a repo's short label is frequently an ordinary
	// word. They are reported so a human can look, never so a write is blocked.
	notices = append(notices, bareRefNotices(surface, s, o.NumberHint)...)
	for short := range privShort {
		// A short name under minShortNameNotice characters is not noticed at all. This is
		// not squeamishness about false positives — it is the console noise floor. A
		// deployment is free to alias a repo `at` or `it`, and a notice keyed on a token
		// that short fires on ordinary English in nearly every body; measured on this
		// change's own PR body, a two-letter alias produced a notice about the word "at".
		// A channel that warns on everything is a channel nobody reads, and the FULL
		// `owner/name` slug still REFUSES at any length, so nothing is lost but noise.
		if len(short) < minShortNameNotice {
			continue
		}
		if containsToken(strings.ToLower(s), short) {
			notices = append(notices, fmt.Sprintf(
				"%s: the word %q is the configured short name of a PRIVATE repository. It is not "+
					"refused (a short name is indistinguishable from ordinary prose), but check it "+
					"is not a reference a public reader cannot resolve.", surface, short))
		}
	}
	sort.Strings(notices)
	return findings, notices
}

// bareRefNotices reports bare `#N` references the body's own repo cannot plausibly own.
//
// The heuristic is deliberately weak and says so. With a hint (the PR being replied to, the
// issue a trailer names), a number ABOVE the hint cannot yet exist on this repo, which is
// the one thing a body's own numbering makes checkable offline. Without a hint nothing is
// checkable at all, and the notice says that rather than passing silently: an instrument
// that did not look has not cleared anything.
func bareRefNotices(surface, s string, hint int) []string {
	m := reBareRef.FindAllStringSubmatch(s, -1)
	if len(m) == 0 {
		return nil
	}
	if hint <= 0 {
		return []string{fmt.Sprintf(
			"%s: %d bare `#N` reference(s) NOT CHECKED — no reference number for this repo was "+
				"available, so the scan cannot tell a local issue from a cross-repo one. A bare "+
				"`#N` on a public body resolves against THIS repo for every reader.", surface, len(m))}
	}
	var out []string
	seen := map[string]bool{}
	for _, g := range m {
		n, err := strconv.Atoi(g[2])
		if err != nil || n <= hint || seen[g[2]] {
			continue
		}
		seen[g[2]] = true
		out = append(out, fmt.Sprintf(
			"%s: bare `#%d` is above #%d, a number known to exist on this repo — it probably names "+
				"an issue in ANOTHER repository, where a public reader will silently resolve it "+
				"against this one. Qualify it as `owner/repo#N`, or drop it.", surface, n, hint))
	}
	return out
}

// privateRepoNames returns the roster's PRIVATE repositories as a lowercased set of
// `owner/name` slugs, and the lowercased set of their short labels (basename, plus any
// configured ASSAY_REPO_ALIASES short name).
//
// self — the repo being written to — is excluded from both: a body on a repo may of course
// name that repo, and a deployment that runs a desk on an internal repo would otherwise
// refuse every body it writes.
//
// A repo whose configured visibility is UNKNOWN is NOT included. That is the one place this
// file does not fail closed, and it is deliberate: unknown is the DEFAULT for any repo the
// roster does not state a visibility for, so treating unknown as private would refuse on
// every repo name in the census the moment a deployment left one field blank. The
// fail-closed direction is already carried by SelfContainApplies, which puts unknown-
// visibility repos IN scope as targets; the cost of missing one as a SUBJECT is a
// disclosure the leak sweep and review still see, while the cost of the other direction is
// the write-budget starvation #209/#1255 record.
func privateRepoNames(self string) (slugs map[string]bool, shorts map[string]bool) {
	slugs, shorts = map[string]bool{}, map[string]bool{}
	_, selfName := splitRepo(self)
	for repo, pol := range EffectiveConfig().Repos {
		if pol.Visibility == VisibilityPrivate && addPrivateRepoNames(slugs, shorts, self, selfName, repo) {
			if label := RepoShortLabel(repo); label != "" && !strings.EqualFold(label, selfName) {
				shorts[strings.ToLower(label)] = true
			}
		}
	}
	return slugs, shorts
}

// addPrivateRepoNames records names shared by the desk and standalone scans.
// The return value allows the desk to add an alias for the same repository.
func addPrivateRepoNames(slugs, shorts map[string]bool, self, selfName, repo string) bool {
	if strings.EqualFold(repo, self) {
		return false
	}
	slugs[strings.ToLower(repo)] = true
	_, name := splitRepo(repo)
	if name == "" || strings.EqualFold(name, selfName) {
		return false
	}
	shorts[strings.ToLower(name)] = true
	return true
}

// containsToken reports whether lowered carries tok as a whole token — bounded on both
// sides by something other than a letter, digit, `-` or `_`. A substring match would fire on
// any word that happens to contain a short name.
func containsToken(lowered, tok string) bool { return tokenIndex(lowered, tok) >= 0 }

// tokenIndex is containsToken returning WHERE: the byte offset of the first whole-token
// occurrence of tok in lowered, or -1.
func tokenIndex(lowered, tok string) int {
	if tok == "" {
		return -1
	}
	for i := 0; ; {
		j := strings.Index(lowered[i:], tok)
		if j < 0 {
			return -1
		}
		start := i + j
		end := start + len(tok)
		if !isTokenByte(lowered, start-1) && !isTokenByte(lowered, end) {
			return start
		}
		i = start + 1
		if i >= len(lowered) {
			return -1
		}
	}
}

func isTokenByte(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	c := s[i]
	return c == '-' || c == '_' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
