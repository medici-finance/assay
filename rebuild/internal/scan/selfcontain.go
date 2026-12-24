package scan

import (
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// SelfContainOpts says what is known about the text besides the text.
type SelfContainOpts struct {
	Repo       string
	NumberHint int       // an issue or change number that exists on Repo
	Notices    io.Writer // os.Stderr when nil
	FilePath   string
	FileSource string // the whole file when only its added lines are scanned
	InFile     bool
}

var (
	reMachinePath = regexp.MustCompile(`(?:/Users/|/home/|/private/tmp/|/private/var/folders/|/tmp/tracker-)[^\s"'` + "`" + `)\]>,;]+`)
	reWinUsers    = regexp.MustCompile(`(?i)\b[a-z]:[\\/]+users[\\/]+[\p{L}\p{N}_$][^\s"'` + "`" + `)\]>,;]*`)
	reWinShare    = regexp.MustCompile(`[\\/]{2,}[\p{L}\p{N}][\p{L}\p{N}._$-]+[\\/]+[\p{L}\p{N}_$][^\s"'` + "`" + `)\]>,;]*`)
	reEscapeBody  = regexp.MustCompile(`^(?:x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8})[._$-]*$`)
	reWorktree    = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])(tracker-[A-Za-z0-9][A-Za-z0-9._-]*)`)
	reSessionID   = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reAgentID     = regexp.MustCompile(`\bagent-[0-9a-f]{8,}\b`)

	reQualifiedRef = regexp.MustCompile(`\b([A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*)(?:#([0-9]+))?`)
	reShortRef     = regexp.MustCompile(`\b([A-Za-z0-9][A-Za-z0-9._-]*)#([0-9]+)`)
	reBareRef      = regexp.MustCompile(`(^|[\s(\[,;])#([0-9]+)\b`)
	reBriefID      = regexp.MustCompile(`\b([a-z0-9][a-z0-9-]*)/([0-9]{1,3})\b`)

	reFrontmatterID = regexp.MustCompile(`^["']?id["']?\s*:`)
	reBriefUUID     = regexp.MustCompile(
		`^id: (?:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")$`)
)

// SelfContainApplies reports whether text on repo reaches readers outside the house.
func SelfContainApplies(repo string) bool {
	return kit.EffectiveConfig().Configured() && kit.VisibilityRiskClassed(repo)
}

// SelfContain refuses public text that only an insider could follow, and prints a notice about what it cannot judge.
func SelfContain(surface string, content []byte, o SelfContainOpts) error {
	if !SelfContainApplies(o.Repo) {
		return nil
	}
	if surface == "" {
		surface = "public body"
	}
	w := o.Notices
	if w == nil {
		w = os.Stderr
	}
	findings, notices := strangers(surface, string(content), o)
	for _, n := range notices {
		fmt.Fprintf(w, "NOTICE: %s\n", n)
	}
	if len(findings) == 0 {
		return nil
	}
	f := findings[0]
	return kit.Refusedf("refused: %s is not self-contained — %s %q %s. "+
		"A public body must stand alone for a reader outside this house; reword the span "+
		"(see `deskpr --help`, PUBLIC-REPO SELF-CONTAINMENT, for the categories)", surface, f.category, f.text, f.why)
}

// stranger is one reference that means nothing outside the house.
type stranger struct {
	category, text, why string
	withheld            bool
	at                  int
}

const identifiesSession = "identifies an agent session, not anything a reader can look up"

func strangers(surface, s string, o SelfContainOpts) (found []stranger, notices []string) {
	s = StripWorkpadMarkerLine(s)
	add := func(category, why string, lo, hi int) {
		found = append(found, stranger{category: category, text: s[lo:hi], why: why, at: lo})
	}
	if at := machinePath(s); at != nil {
		add("absolute machine path", "resolves only on the machine that wrote it", at[0], at[1])
	}
	if at := reWorktree.FindStringSubmatchIndex(s); at != nil {
		add("scratch worktree name", "names a throwaway directory nobody else has", at[2], at[3])
	}
	ownID := briefIDLine(o.FilePath, o.FileSource, s)
	for _, at := range reSessionID.FindAllStringIndex(s, -1) {
		if !(ownID > 0 && lineOf(s, at[0]) == ownID) && !(o.InFile && strings.HasPrefix(s[at[0]:], "00000000-")) {
			add("session id", identifiesSession, at[0], at[1])
			break
		}
	}
	if at := reAgentID.FindStringIndex(s); at != nil {
		add("agent id", identifiesSession, at[0], at[1])
	}

	private, short := privateNames(o.Repo)
	for _, at := range reQualifiedRef.FindAllStringSubmatchIndex(s, -1) {
		slug := strings.ToLower(s[at[2]:at[3]])
		switch {
		case !private[slug] && !private[strings.TrimRight(slug, ".")]:
		case at[4] >= 0:
			add("cross-repo reference", "points into a repository the roster marks PRIVATE", at[0], at[1])
		default:
			add("private repository name", "names a repository the roster marks PRIVATE", at[0], at[1])
		}
	}
	for _, at := range reShortRef.FindAllStringSubmatchIndex(s, -1) {
		if short[strings.ToLower(s[at[2]:at[3]])] {
			add("cross-repo reference", "points into a repository the roster marks PRIVATE", at[0], at[1])
		}
	}

	withheld, lower := withheldIdentifiers(), strings.ToLower(s)
	if len(withheld) == 0 {
		notices = append(notices, surface+": withheld register identifiers NOT CHECKED — "+kit.EnvWithheldIdentifiers+
			" is not configured in roster.env or the environment, so this scan cannot know which stream slugs or brief ids "+
			"this deployment withholds. Every other category ran.")
	} else {
		const category = "withheld register identifier"
		for _, at := range reBriefID.FindAllStringSubmatchIndex(s, -1) {
			for _, id := range withheld {
				if strings.ToLower(s[at[2]:at[3]]) == id {
					found = append(found, stranger{category, s[at[0]:at[1]], "names a brief in a register this deployment does not publish", true, at[0]})
				}
			}
		}
		for _, id := range withheld {
			if at := wordIndex(lower, id); at >= 0 {
				found = append(found, stranger{category, id, "names an entry in a register this deployment does not publish", true, at})
			}
		}
	}

	notices = append(notices, bareRefNotices(surface, s, o.NumberHint)...)
	for name := range short {
		if len(name) >= 4 && wordIndex(lower, name) >= 0 {
			notices = append(notices, fmt.Sprintf("%s: the word %q is the configured short name of a PRIVATE repository. It is not "+
				"refused (a short name is indistinguishable from ordinary prose), but check it "+
				"is not a reference a public reader cannot resolve.", surface, name))
		}
	}
	slices.Sort(notices)
	return found, notices
}

func bareRefNotices(surface, s string, hint int) (out []string) {
	refs := reBareRef.FindAllStringSubmatch(s, -1)
	if len(refs) > 0 && hint <= 0 {
		return []string{fmt.Sprintf("%s: %d bare `#N` reference(s) NOT CHECKED — no reference number for this repo was "+
			"available, so the scan cannot tell a local issue from a cross-repo one. A bare "+
			"`#N` on a public body resolves against THIS repo for every reader.", surface, len(refs))}
	}
	seen := map[string]bool{}
	for _, m := range refs {
		n := atoi(m[2])
		if n <= hint || seen[m[2]] {
			continue
		}
		seen[m[2]] = true
		out = append(out, fmt.Sprintf("%s: bare `#%d` is above #%d, a number known to exist on this repo — it probably names "+
			"an issue in ANOTHER repository, where a public reader will silently resolve it "+
			"against this one. Qualify it as `owner/repo#N`, or drop it.", surface, n, hint))
	}
	return out
}

// machinePath finds the first path that only resolves on somebody's own machine.
func machinePath(s string) []int {
	best := reMachinePath.FindStringIndex(s)
	for _, re := range []*regexp.Regexp{reWinUsers, reWinShare} {
		for _, at := range re.FindAllStringIndex(s, -1) {
			if best != nil && at[0] >= best[0] {
				break
			}
			// "scheme://host/path" and an escape such as "\\x41" in a pattern are no share names.
			if re == reWinShare && (at[0] > 0 && (s[at[0]-1] == ':' || isAlnum(s[at[0]-1])) || isEscapes(s[at[0]:at[1]])) {
				continue
			}
			if isWindowsAbs(s[at[0]:at[1]]) {
				best = at
				break
			}
		}
	}
	return best
}

func isWindowsAbs(p string) bool {
	slash := func(c byte) bool { return c == '/' || c == '\\' }
	return len(p) > 2 && (slash(p[0]) && slash(p[1]) || (isLower(p[0]) || isUpper(p[0])) && p[1] == ':' && slash(p[2]))
}

func isEscapes(m string) bool {
	parts := strings.FieldsFunc(m, func(r rune) bool { return r == '\\' })
	return len(parts) > 0 && !slices.ContainsFunc(parts, func(p string) bool { return !reEscapeBody.MatchString(p) })
}

// briefIDLine is the line of a brief's own id in its frontmatter, or 0. That id is a UUID but no session.
func briefIDLine(file, source, scanned string) int {
	src := strings.Split(source, "\n")
	if !isBriefPath(file) || len(src) < 3 || strings.TrimSpace(src[0]) != "---" {
		return 0
	}
	at, keys, closed := 0, 0, false
	for i := 1; i < len(src) && !closed; i++ {
		closed = strings.TrimSpace(src[i]) == "---"
		if !closed && reFrontmatterID.MatchString(src[i]) {
			keys++
			if reBriefUUID.MatchString(src[i]) {
				at = i
			}
		}
	}
	got := strings.Split(scanned, "\n")
	if !closed || keys != 1 || at == 0 || at >= len(got) || got[at] != src[at] {
		return 0
	}
	return at + 1
}

func isBriefPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "docs/streams/")
	segs := strings.Split(rest, "/")
	if !ok || strings.Contains(p, `\`) ||
		slices.ContainsFunc(segs, func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return false
	}
	ok, err := path.Match("brief-*.md", segs[len(segs)-1])
	return ok && err == nil
}

func withheldIdentifiers() []string {
	var out []string
	for _, p := range strings.Split(os.Getenv(kit.EnvWithheldIdentifiers), ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	if len(out) > 0 {
		return out
	}
	return kit.EffectiveConfig().WithheldIdentifiers
}

// privateNames returns the slugs and the short names of the house's other private repositories.
func privateNames(self string) (slugs, short map[string]bool) {
	slugs, short = map[string]bool{}, map[string]bool{}
	_, own := kit.SplitRepo(self)
	for repo, policy := range kit.EffectiveConfig().Repos {
		if policy.Visibility != kit.VisibilityPrivate || strings.EqualFold(repo, self) {
			continue
		}
		slugs[strings.ToLower(repo)] = true
		_, name := kit.SplitRepo(repo)
		if name == "" || strings.EqualFold(name, own) {
			continue
		}
		short[strings.ToLower(name)] = true
		if label := kit.RepoShortLabel(repo); label != "" && !strings.EqualFold(label, own) {
			short[strings.ToLower(label)] = true
		}
	}
	return slugs, short
}

func wordIndex(s, word string) int {
	inWord := func(i int) bool { return i >= 0 && i < len(s) && (isNameByte(s[i]) || s[i] == '-') }
	for i := 0; word != ""; i++ {
		j := strings.Index(s[i:], word)
		if j < 0 {
			break
		}
		i += j
		if !inWord(i-1) && !inWord(i+len(word)) {
			return i
		}
	}
	return -1
}
