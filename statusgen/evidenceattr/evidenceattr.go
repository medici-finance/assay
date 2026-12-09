// Package evidenceattr attributes the lines of a brief's Evidence section to the
// identities that committed them. It holds the blame and actor-classification
// helpers that the Evidence-actor check (statusgen's evidenceactor.go) and the
// consumer receipt (statusgen/consumerreceipt) both call, so the section-level
// check and the receipt's per-row check share one implementation
// (graph-execution/45).
//
// The package launches no process. Its callers run the reads: statusgen's
// historyGit performs the one blame launch and the commit-object read, and hands
// the output and a CommitReader in, so every native git launch stays on
// statusgen's recorded inventory (statusgen/git-launches.json).
package evidenceattr

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Roster variable names quoted in the classification reasons. statusgen's
// roster reader owns their parsing; these are the names only.
const (
	EnvTrustedBotSlugs    = "ASSAY_TRUSTED_BOT_SLUGS"
	EnvGitLabDisplayNames = "ASSAY_GITLAB_DISPLAY_NAMES"
)

// noreplyEmailRe matches GitHub's noreply commit address,
// `<numeric-id>+<login>@users.noreply.github.com`. The numeric id is the whole
// point of parsing it — see the trusted-signal note in the file header.
var noreplyEmailRe = regexp.MustCompile(`^(\d+)\+([^@]+)@users\.noreply\.github\.com$`)

// GitHubIdentityFromEmail resolves a commit author email to the GitHub identity it
// pins. ok is false for any address that is not the noreply form: a plain address
// carries no GitHub identity at all, so it can never satisfy the check.
//
// The `[bot]` suffix is stripped from the login so a bot address compares against
// the roster's bare App slug, which is the form ASSAY_TRUSTED_BOT_SLUGS stores.
func GitHubIdentityFromEmail(email string) (login string, id int64, ok bool) {
	m := noreplyEmailRe.FindStringSubmatch(strings.TrimSpace(email))
	if m == nil {
		return "", 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return strings.TrimSuffix(m[2], "[bot]"), n, true
}

// ActorRef is one accepted identity: a login, and the permanent numeric id when
// the roster pinned one. ID == 0 means UNPINNED — see matches.
type ActorRef struct {
	Login string
	ID    int64
}

// matches reports whether a commit identity is this actor.
//
// When the ref is id-pinned, the ID IS THE COMPARISON and the login is ignored:
// that is what makes a login re-registered by somebody else fail to match. Only an
// UNPINNED ref falls back to comparing logins, which is the weaker key the policy
// summary states in its output.
func (a ActorRef) Matches(login string, id int64) bool {
	if a.ID != 0 {
		return id == a.ID
	}
	return a.Login != "" && strings.EqualFold(a.Login, login)
}

// Policy is the accepted-actor set a caller derived from its roster.
//
// Unavailable is the could-not-check state: non-empty means the policy could not
// be established and NO row may be judged against it.
type Policy struct {
	Verifier ActorRef
	// GitLab marks a verifier that lives on GitLab. Its commit address cannot
	// carry the numeric id, so the match is LOGIN-ONLY by address shape.
	GitLab bool
	// VerifierDisplayName is the bound GitLab verifier's declared display name,
	// the offline fallback for GitLab's author_name; empty otherwise.
	VerifierDisplayName string
	Humans              []ActorRef
	Unavailable         string
}

// IDPinned reports whether acceptance of the verifier is keyed on the PERMANENT
// numeric id rather than only on the login: true only for a GitHub verifier
// carrying a numeric id. A GitLab verifier is always LOGIN-ONLY.
func (p Policy) IDPinned() bool {
	return !p.GitLab && p.Verifier.ID != 0
}

// MatchStrengthNote describes how the accepted verifier is matched and why.
func (p Policy) MatchStrengthNote() string {
	switch {
	case p.GitLab:
		return "LOGIN-ONLY by GitLab service-account username + address shape (a GitLab commit " +
			"address carries a per-account suffix, not the roster's numeric user id, so the id " +
			"cannot pin the match — weaker than GitHub's id-pinned form)"
	case p.IDPinned():
		return "id-pinned"
	default:
		return fmt.Sprintf("LOGIN-ONLY (the %s verifier entry carries no numeric id, so acceptance "+
			"rests on a re-registerable login)", EnvTrustedBotSlugs)
	}
}

// GitLabServiceAccountRe matches a GitLab service-account commit noreply address,
// `service_account_group_<group-id>_<per-account-suffix>@noreply.<host>`. It is a
// SHAPE that is matched, never a value that is constructed.
// KEEP IN SYNC with deskkit.gitlabServiceAccountRe.
var GitLabServiceAccountRe = regexp.MustCompile(`^service_account_group_[0-9]+_[0-9a-z]+@noreply\.[a-z0-9.-]+$`)

// GitLabHumanNoreplyRe matches a GitLab HUMAN's private commit noreply address,
// `<user-id>-<username>@users.noreply.<host>`. Disjoint from the service-account
// form by host (`users.noreply.`) and the numeric `<id>-` prefix.
var GitLabHumanNoreplyRe = regexp.MustCompile(`^([0-9]+)-([^@]+)@users\.noreply\.[a-z0-9.-]+$`)

// GitLabHumanIdentityFromEmail resolves a GitLab human private-commit noreply
// address to the (username, user-id) it pins; ok is false for any other form.
func GitLabHumanIdentityFromEmail(email string) (username string, id int64, ok bool) {
	m := GitLabHumanNoreplyRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(email)))
	if m == nil {
		return "", 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return m[2], n, true
}

// Verdict is what the policy makes of one commit identity.
type Verdict int

const (
	// Rejected — not an accepted identity. The ordinary flagged case.
	Rejected Verdict = iota
	// VerifierActor — the bound verifier App.
	VerifierActor
	// Human — a roster-known human.
	Human
	// Impostor — the author claims the verifier identity but the pinned id
	// disagrees, or the display name claims it while the address pins nobody.
	// Rejected exactly like Rejected; separated because it is a TAMPER
	// SIGNAL rather than a backlog row and is reported on its own line.
	Impostor
)

// Classify judges one commit author (display name + email) against the policy,
// dispatching on the accepted verifier's forge. A GitLab verifier is matched by the
// GitLab service-account address shape plus the git author username; every other case
// (github, and the zero-value default) takes the GitHub path unchanged. An
// unrecognised forge never reaches here — the caller's roster reader returns
// Unavailable for it, so no row is judged against a forge this build cannot match.
func (p Policy) Classify(name, email string) (Verdict, string) {
	if p.GitLab {
		return p.classifyGitLab(name, email)
	}
	return p.classifyGitHub(name, email)
}

// classifyGitLab judges a commit author against a GitLab verifier binding. The match
// is LOGIN-ONLY by construction (see the file header and idPinned): the git author
// EMAIL must be a GitLab service-account noreply address (the shape gate — a random
// person's address, or a GitHub noreply address, does not match it), and the git
// author NAME must be the verifier's roster username. The numeric user id is not in the
// commit metadata, so it cannot pin the match — this is the weaker form the brief and
// identity.md record as such. A DIFFERENT GitLab service account (the implementer/
// worker) fails the name test and is rejected, which is the negative control the pilot
// needed: a worker's own Evidence commit reads unbacked. Roster-known humans
// (ASSAY_TRUSTED_LOGINS, GitHub-shaped) are still honoured via the GitHub address form,
// so a human who verified is not spuriously rejected on a GitLab deployment.
func (p Policy) classifyGitLab(name, email string) (Verdict, string) {
	e := strings.ToLower(strings.TrimSpace(email))
	if GitLabServiceAccountRe.MatchString(e) {
		trimmedName := strings.TrimSpace(name)
		// ACCEPT 1 — the author name is the roster verifier USERNAME. The original exact
		// match, still honoured: it fires on a deployment whose admin set the service
		// account's display name equal to its username (the local workaround #1477 notes).
		if p.Verifier.Login != "" && strings.EqualFold(trimmedName, p.Verifier.Login) {
			return VerifierActor, fmt.Sprintf(
				"committed by the bound GitLab verifier service account (author name %q matches the roster "+
					"verifier username, commit address %q is the GitLab service-account form) — LOGIN-ONLY "+
					"match: the address carries a per-account suffix, not the roster's numeric user id, so "+
					"the id cannot pin it", name, email)
		}
		// ACCEPT 2 (#1477, offline fallback) — the author name is the bound verifier's declared
		// DISPLAY name. GitLab writes the account's DISPLAY name into author_name, never the
		// username the roster binds, so ACCEPT 1 could never fire on an ordinary deployment and
		// `implemented -> verified` was permanently blocked. The roster's
		// ASSAY_GITLAB_DISPLAY_NAMES declares the display name so the OFFLINE gate has a value
		// to compare against instead of one it cannot derive. Still LOGIN-ONLY — the address
		// pins no numeric id — and this is the same class of trust as ACCEPT 1: a declared
		// value the roster owner set, not something inferred from the commit.
		if p.VerifierDisplayName != "" && strings.EqualFold(trimmedName, p.VerifierDisplayName) {
			return VerifierActor, fmt.Sprintf(
				"committed by the bound GitLab verifier service account (author name %q matches the roster's "+
					"declared display name for verifier username %q; commit address %q is the GitLab "+
					"service-account form) — LOGIN-ONLY match by declared display name: the address carries a "+
					"per-account suffix, not the roster's numeric user id, so the id cannot pin it",
				name, p.Verifier.Login, email)
		}
		// A service-account address whose author name matches neither. NAME the
		// display-name-vs-username gap (#1477 suggestion 3): as written this rejection reads
		// like a wrong-account tamper signal, but the everyday cause is exactly that gap —
		// GitLab put the account's DISPLAY name in author_name while the roster binds the
		// USERNAME. State the remedy so a reader is not sent hunting a tamper that is not there.
		return Rejected, fmt.Sprintf(
			"committed by GitLab service account with author name %q, which matches neither the roster "+
				"verifier username %q nor a declared display name for it. If this IS the bound verifier "+
				"account, GitLab is writing its DISPLAY name into the commit while the roster binds its "+
				"USERNAME — declare the display name in %s (`%s=<display name>`) so the offline gate accepts "+
				"it, or let the account be resolved online (deskevidence resolves the commit's GitLab account "+
				"to its username via the typed forge). If it is a DIFFERENT account, the row is genuinely "+
				"unbacked.", name, p.Verifier.Login, EnvGitLabDisplayNames, p.Verifier.Login)
	}
	// A roster-known GitLab HUMAN backs a row via GitLab's PRIVATE commit noreply address
	// (`<id>-<username>@users.noreply.<host>`, #1477). A human who verified on a GitLab
	// deployment commits under that address, not the GitHub noreply form, so without this arm
	// a GitLab human verifier was rejected exactly as the service account was. The numeric id
	// IS carried in this address, so the match id-pins wherever the roster human entry pinned
	// one — the stronger key, unlike the service-account form.
	if user, id, ok := GitLabHumanIdentityFromEmail(email); ok {
		for _, h := range p.Humans {
			if h.Matches(user, id) {
				return Human, fmt.Sprintf("committed by human:%s (GitLab private commit address)", h.Login)
			}
		}
	}
	// A roster-known human on the GitHub noreply form still backs a row (a human whose commits
	// carry the GitHub-shaped address even on a GitLab-verifier deployment).
	if login, id, ok := GitHubIdentityFromEmail(email); ok {
		for _, h := range p.Humans {
			if h.Matches(login, id) {
				return Human, fmt.Sprintf("committed by human:%s", h.Login)
			}
		}
	}
	return Rejected, fmt.Sprintf(
		"address %q is neither the bound verifier's GitLab service-account form nor a roster-known "+
			"human's commit address (GitLab private `<id>-<username>@users.noreply.<host>` or GitHub "+
			"noreply) — it matches no accepted actor", email)
}

// classifyGitHub judges a commit author against a GitHub verifier binding — the
// original policy, unchanged. reason is a short human-readable clause naming what was
// decided and why.
func (p Policy) classifyGitHub(name, email string) (Verdict, string) {
	login, id, pinned := GitHubIdentityFromEmail(email)

	if !pinned {
		// No GitHub identity in the address. If the DISPLAY NAME nonetheless
		// claims the verifier, that is the local-spoof shape and is named.
		if p.claimsVerifierByName(name) {
			return Impostor, fmt.Sprintf(
				"author name %q claims the verifier identity but the commit address %q is not a GitHub "+
					"noreply address, so it pins no account — a display name is free text",
				name, email)
		}
		return Rejected, fmt.Sprintf("address %q pins no GitHub account", email)
	}

	if p.Verifier.Matches(login, id) {
		if p.IDPinned() {
			return VerifierActor, fmt.Sprintf("committed by the bound verifier App (id %d)", id)
		}
		return VerifierActor, fmt.Sprintf(
			"committed by login %q, which matches the bound verifier slug — LOGIN-ONLY match, because "+
				"the %s entry for the verifier role carries no numeric id", login, EnvTrustedBotSlugs)
	}

	// Right login, wrong id: the pinned identity is what refuses this.
	if p.IDPinned() && strings.EqualFold(login, p.Verifier.Login) {
		return Impostor, fmt.Sprintf(
			"address %q carries the verifier login but GitHub id %d, and the roster pins the verifier "+
				"role to id %d — a login that does not resolve to the pinned account is not that account",
			email, id, p.Verifier.ID)
	}

	for _, h := range p.Humans {
		if h.Matches(login, id) {
			return Human, fmt.Sprintf("committed by human:%s", h.Login)
		}
	}

	return Rejected, fmt.Sprintf("committed by %s (id %d), which the roster does not accept as a verifier", login, id)
}

// claimsVerifierByName reports whether a display name reads as the verifier App.
// Used ONLY to name an impostor, never to accept one.
func (p Policy) claimsVerifierByName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	slug := strings.ToLower(p.Verifier.Login)
	return slug != "" && (n == slug || n == slug+"[bot]" || n == "app/"+slug)
}

// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------

// EvidenceLineRange locates the `## Evidence` section in a RAW brief file and
// returns its body's 1-based inclusive line range.
//
// The heading test is `strings.TrimSpace(line) == "## Evidence"`, character for
// character what extractEvidence uses, so the range this returns is the range of
// the text the rest of statusgen calls Evidence. A decorated heading
// (`## Evidence (notes)`) is not the section, here as there.
//
// ok is false when there is no heading or the section body is empty.
func EvidenceLineRange(raw string) (start, end int, ok bool) {
	return SectionLineRange(raw, IsEvidenceHeading)
}

// IsEvidenceHeading is the `## Evidence` heading test — exact after trimming,
// so a decorated `## Evidence (notes)` or a `### Evidence` subsection is not
// the section.
func IsEvidenceHeading(trimmed string) bool {
	return trimmed == "## Evidence"
}

// SectionLineRange is the line-range parser behind EvidenceLineRange, with the
// heading test passed in: the FIRST line whose trimmed text satisfies isHeading
// opens the section, and the next `## ` heading (or EOF) closes it. It returns
// the body's 1-based inclusive line range, heading excluded; ok is false when no
// line matches or the body is empty. The record-section exemption in the
// backticked-path check (recordsection.go) reuses this parser rather than
// carrying a second section detector.
func SectionLineRange(raw string, isHeading func(trimmed string) bool) (start, end int, ok bool) {
	// A terminal newline ends the last physical line; Split's extra empty
	// element is not a line Git can blame. Remove exactly that delimiter,
	// retaining real trailing blank lines and unterminated final content.
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	head := -1
	for i, l := range lines {
		if isHeading(strings.TrimSpace(l)) {
			head = i
			break
		}
	}
	if head < 0 {
		return 0, 0, false
	}
	last := len(lines) - 1
	for i := head + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "## ") {
			last = i - 1
			break
		}
	}
	if last <= head {
		return 0, 0, false
	}
	return head + 2, last + 1, true // 1-based, body only (heading excluded)
}

// Author is one distinct (name, email) pair owning at least one blamed line.
type Author struct {
	Name  string
	Email string
}

// PorcelainAuthors parses `git blame --line-porcelain` output into the set of
// distinct authors owning the CONTENT-BEARING lines of the blamed range.
//
// CONTENT-BEARING IS THE WHOLE POINT, and it is a fail-open this check had before
// the positive control caught it: a blank line inside an Evidence section is
// structure, not evidence, and it survives an edit that replaces every real row.
// Attributing it made a section whose entire table had been rewritten by the
// implementer still read as verifier-backed, on the strength of one unchanged
// empty line. Boilerplate inside HTML comments is excluded for the same reason —
// the brief template ships the Evidence contract comment, so whoever created the
// file owns it, and owning a template line is not having verified anything.
//
// This is why the parse is --line-porcelain rather than --porcelain: the cheaper
// form emits author fields once per distinct commit with no way to tell which
// LINES they cover, so it cannot answer "who owns the non-blank ones".
//
// sawBoundary reports whether any CONTENT-BEARING line is owned by a git-blame
// BOUNDARY commit — the marker git emits for a commit whose parents blame could not
// walk to. In a shallow/grafted clone that is the graft point, and a content line
// pinned to it means the real backing commit is unreachable behind the graft, not
// absent. The caller pairs this with `--is-shallow-repository` so it fires only on
// graft-induced unreachability, never on a genuine root commit in a full clone.
// --line-porcelain repeats the `boundary` header for every line of the boundary
// commit (verified against a real shallow clone), so it is read per line-group.
//
// It takes records that already went through RawLines: the author fields
// blame prints are not the commit's own (see RawLines).
func PorcelainAuthors(lines []Line) (authors []Author, sawBoundary bool) {
	seen := map[string]bool{}
	inComment := false
	for _, bl := range lines {
		var bearing bool
		bearing, inComment = LineBearsContent(bl.Content, inComment)
		if !bearing {
			continue
		}
		if bl.Boundary {
			sawBoundary = true
		}
		key := bl.Author.Name + "\x00" + bl.Author.Email
		if !seen[key] {
			seen[key] = true
			authors = append(authors, bl.Author)
		}
	}
	return authors, sawBoundary
}

// Line is one blamed line of `git blame --line-porcelain` output: its
// author, its content (the text after the leading TAB, trimmed), whether the
// owning commit carried the `boundary` header, and that commit's id (empty when
// the record's header line did not name one).
type Line struct {
	Author   Author
	Content  string
	Boundary bool
	Commit   string
}

// headerRe is the first line of a --line-porcelain record:
// `<commit> <orig-line> <final-line>[ <group-size>]`.
var headerRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64}) [0-9]+ [0-9]+( [0-9]+)?$`)

// PorcelainLines parses `git blame --line-porcelain` output into ONE
// record per blamed line, in output order, with no filtering. A line whose
// group carried no author header comes back with an empty Author — never with
// the previous line's. It is the unfiltered layer under PorcelainAuthors:
// a caller that must account for EVERY line it asked about (the verify flip's
// provenance check) counts these records against the lines it requested,
// rather than inferring coverage from a content-filtered author set.
func PorcelainLines(out string) []Line {
	var lines []Line
	var cur Line
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "author "):
			cur.Author.Name = strings.TrimSpace(strings.TrimPrefix(line, "author "))
		case strings.HasPrefix(line, "author-mail "):
			cur.Author.Email = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "author-mail ")), "<>")
		case line == "boundary":
			cur.Boundary = true
		case headerRe.MatchString(line):
			cur.Commit = line[:strings.IndexByte(line, ' ')]
		case strings.HasPrefix(line, "\t"):
			// The blamed line's own content, verbatim after the leading TAB.
			cur.Content = strings.TrimSpace(line[1:])
			lines = append(lines, cur)
			cur = Line{}
		}
	}
	return lines
}

// LineBearsContent reports whether a line carries any non-space text
// OUTSIDE HTML comments, given whether a comment is already open when the
// line starts, and returns whether one is still open when it ends. A line
// that only opens, continues or closes a comment carries no evidence; text
// before an opening marker or after a closing one does.
//
// The answer ACCUMULATES across the whole line: once any portion outside a
// comment is content, a later comment on the same line never takes it back.
// (The earlier inline form reset the verdict at each `<!--` preceded by
// blanks, so `text <!-- a --> <!-- b -->` read as non-bearing and its author
// dropped out of the set — the flip-verdict-provenance gap on assay#2095.)
func LineBearsContent(content string, inComment bool) (bearing, stillInComment bool) {
	for rest := content; ; {
		if inComment {
			_, after, found := strings.Cut(rest, "-->")
			if !found {
				return bearing, true
			}
			inComment = false
			rest = after
			continue
		}
		before, after, found := strings.Cut(rest, "<!--")
		if strings.TrimSpace(before) != "" {
			bearing = true
		}
		if !found {
			return bearing, false
		}
		inComment = true
		rest = after
	}
}

// RawLines parses `git blame --line-porcelain` output (PorcelainLines)
// and replaces every record's author with the author recorded in that line's
// COMMIT OBJECT. It is the only way blame output may become an identity.
//
// Why: the author fields blame prints are not the commit's. Blame rewrites them
// through the repository's identity-mapping configuration, which any commit to
// the repository can change, and it has no switch to turn that off. Judged
// as printed, a line committed by one identity can read as another's while
// every commit object stays truthful. The commit object's own author header is
// what the commit says, and only that is judged.
//
// A record whose commit is the all-zero id (not committed yet) gets git's fixed
// not-committed-yet identity whatever blame printed, so it can never read as an
// accepted actor. A record naming no commit keeps an empty author, which every
// caller treats as could-not-check. A commit that cannot be read is an error.
//
// A commit whose author header is ambiguous is an error too (the verb's
// could-not-check, exit 2), unless ambiguousAsUnbacked is set: then its lines
// read as AmbiguousAuthor, an identity no roster entry matches, so the
// Evidence-actor lint can only reject them, never skip the row.
func RawLines(dir, out string, ambiguousAsUnbacked bool, read CommitReader) ([]Line, error) {
	if read == nil {
		return nil, errors.New("no commit-author reader")
	}
	lines := PorcelainLines(out)
	for i := range lines {
		c := lines[i].Commit
		switch {
		case c == "":
			lines[i].Author = Author{}
		case strings.Trim(c, "0") == "":
			lines[i].Author = Author{Name: "Not Committed Yet", Email: "not.committed.yet"}
		default:
			a, err := read(dir, c)
			var amb *AmbiguousAuthorError
			switch {
			case err == nil:
			case ambiguousAsUnbacked && errors.As(err, &amb):
				a = AmbiguousAuthor
			default:
				return nil, err
			}
			lines[i].Author = a
		}
	}
	return lines, nil
}

// AmbiguousAuthor is the identity a line reads as when its commit's author
// header is ambiguous and the caller asked for a verdict, not a refusal. It
// pins no account, so classify can never accept it.
var AmbiguousAuthor = Author{Name: "Ambiguous Author Header", Email: "ambiguous.author.header"}

// AmbiguousAuthorError is a commit author header another reader could see
// differently (or that cannot be read as an author at all).
type AmbiguousAuthorError struct{ msg string }

func (e *AmbiguousAuthorError) Error() string { return e.msg }

func ambiguousAuthorf(format string, args ...any) error {
	return &AmbiguousAuthorError{msg: fmt.Sprintf(format, args...)}
}

// CommitReader returns the author written in commit c's object header in the
// repository at dir.
type CommitReader func(dir, c string) (Author, error)

// rawAuthorLineRe is the one author header shape ParseRawAuthor accepts: a
// name and an address with no surrounding whitespace, separated by exactly
// one space, then the timestamp and zone.
var rawAuthorLineRe = regexp.MustCompile(`^author ([^\s<>](?:[^<>]*[^\s<>])?) <([^\s<>]+)> [0-9]+ [+-][0-9]{4}$`)

// ParseRawAuthor reads the author from a raw commit object. It refuses an
// ambiguous header: an `encoding` other than UTF-8; more than one `author`
// header; a header that is not exactly `author <name> <<email>> <digits>
// <+|-><4 digits>`; or a name or address holding surrounding whitespace, a `<`,
// a `>`, a control character or invalid UTF-8.
func ParseRawAuthor(obj string) (Author, error) {
	head, _, _ := strings.Cut(obj, "\n\n")
	var authors []string
	for _, line := range strings.Split(head, "\n") {
		if rest, ok := strings.CutPrefix(line, "encoding "); ok {
			if e := strings.ToLower(strings.TrimSpace(rest)); e != "utf-8" && e != "utf8" {
				return Author{}, ambiguousAuthorf("ambiguous author: the commit declares encoding %q, which other readers re-encode", rest)
			}
		}
		if strings.HasPrefix(line, "author ") {
			authors = append(authors, line)
		}
	}
	switch len(authors) {
	case 0:
		return Author{}, ambiguousAuthorf("no author header")
	case 1:
	default:
		return Author{}, ambiguousAuthorf("ambiguous author: %d author headers", len(authors))
	}
	m := rawAuthorLineRe.FindStringSubmatch(authors[0])
	if m == nil || !utf8.ValidString(m[1]+m[2]) || strings.IndexFunc(m[1]+m[2], isRawAuthorControl) >= 0 {
		return Author{}, ambiguousAuthorf("ambiguous or unreadable author header")
	}
	return Author{Name: m[1], Email: m[2]}, nil
}

// isRawAuthorControl reports a control character, which no identity holds.
func isRawAuthorControl(r rune) bool { return r < 0x20 || r == 0x7f }
