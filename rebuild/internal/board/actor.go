package board

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The Evidence-actor check: a verified row rests on Evidence that the verifier's own account committed.

type actorKind int

const (
	actorRejected actorKind = iota
	actorImpostor
	actorAccepted
)

// actors are the commit identities whose Evidence counts.
type actors struct {
	login, display string
	id             int64
	gitlab         bool
	humans         map[string]int64
}

var (
	githubNoreplyRe  = regexp.MustCompile(`^(\d+)\+([^@]+)@users\.noreply\.github\.com$`)
	gitlabServiceRe  = regexp.MustCompile(`^service_account_group_[0-9]+_[0-9a-z]+@noreply\.[a-z0-9.-]+$`)
	gitlabNoreplyRe  = regexp.MustCompile(`^([0-9]+)-([^@]+)@users\.noreply\.[a-z0-9.-]+$`)
	blameHeaderRe    = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64}) [0-9]+ [0-9]+( [0-9]+)?$`)
	rawAuthorRe      = regexp.MustCompile(`^author ([^\s<>](?:[^<>]*[^\s<>])?) <([^\s<>]+)> [0-9]+ [+-][0-9]{4}$`)
	repoEnvironment  = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"}
	ambiguousAuthor  = author{"Ambiguous Author Header", "ambiguous.author.header"}
	uncommittedLines = author{"Not Committed Yet", "not.committed.yet"}
)

// actors resolves the accepted identities from the roster; why is set when it binds no usable verifier.
func (c *Config) actors() (a actors, why string) {
	if len(c.Problems) > 0 {
		where, first := rosterPath(), c.Problems[0]
		if echoMasked() {
			where, first = "path "+echoMask, maskQuoted(first)
		}
		return a, fmt.Sprintf("the trust roster (%s) is absent or invalid, so no accepted verifier identity could be resolved (%d configuration problem(s), first: %s)", where, len(c.Problems), first)
	}
	slug := strings.TrimSpace(c.RoleBots["verifier"])
	if slug == "" {
		return a, fmt.Sprintf("no verifier role is bound: %s carries no `verifier=<forge>:<slug>[:<id>]` entry in %s. Without a declared verifier identity there is nothing to compare an Evidence commit against, and reporting every row unbacked would be a verdict about this checker's own ignorance", envBots, c.Source)
	}
	a = actors{login: slug, humans: c.Humans}
	forge := "github"
	if ident, ok := c.BotIdents[lower(slug)]; ok {
		if forge = ident.Forge; !in(forge, "github", "gitlab") {
			return a, fmt.Sprintf("the verifier role is bound to slug %q on forge %q, which this build does not understand (it recognises github and gitlab). An Evidence commit authored on a forge whose commit-address form is unknown cannot be matched to the accepted verifier, so no `verified`/`done` row is reported backed or unbacked by this run — an unrecognised forge is could-not-check, never a pass", slug, ident.ForgeRaw)
		}
	}
	if a.gitlab = forge == "gitlab"; a.gitlab {
		a.display = strings.TrimSpace(c.DisplayNames[lower(slug)])
	} else {
		a.id = c.Bots[slug]
	}
	return a, ""
}

func (a actors) strength() string {
	switch {
	case a.gitlab:
		return "LOGIN-ONLY by GitLab service-account username + address shape (a GitLab commit address carries a per-account suffix, not the roster's numeric user id, so the id cannot pin the match — weaker than GitHub's id-pinned form)"
	case a.id != 0:
		return "id-pinned"
	}
	return fmt.Sprintf("LOGIN-ONLY (the %s verifier entry carries no numeric id, so acceptance rests on a re-registerable login)", envBots)
}

type author struct{ name, email string }

// human is the trusted person an address belongs to, if it does.
func (a actors) human(re *regexp.Regexp, email string) string {
	m := re.FindStringSubmatch(email)
	if m == nil {
		return ""
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	login := m[2]
	if re == githubNoreplyRe {
		login = strings.TrimSuffix(login, "[bot]")
	}
	for _, h := range slices.Sorted(maps.Keys(a.humans)) {
		pinned := a.humans[h]
		if err == nil && id > 0 && (pinned == id || pinned == 0 && strings.EqualFold(h, login)) {
			return h
		}
	}
	return ""
}

// judge says what one commit author is to the check, with the reason a refusal prints. Of the accepted only a person has one.
func (a actors) judge(by author) (actorKind, string) {
	email, name := strings.TrimSpace(by.email), strings.TrimSpace(by.name)
	if a.gitlab {
		if gitlabServiceRe.MatchString(strings.ToLower(email)) {
			if strings.EqualFold(name, a.login) || a.display != "" && strings.EqualFold(name, a.display) {
				return actorAccepted, ""
			}
			return actorRejected, fmt.Sprintf("committed by GitLab service account with author name %q, which matches neither the roster verifier username %q nor a declared display name for it. If this IS the bound verifier account, GitLab is writing its DISPLAY name into the commit while the roster binds its USERNAME — declare the display name in %s (`%s=<display name>`) so the offline gate accepts it, or let the account be resolved online (deskevidence resolves the commit's GitLab account to its username via the typed forge). If it is a DIFFERENT account, the row is genuinely unbacked.", by.name, a.login, envDisplay, a.login)
		}
		if a.human(gitlabNoreplyRe, strings.ToLower(email))+a.human(githubNoreplyRe, email) != "" {
			return actorAccepted, ""
		}
		return actorRejected, fmt.Sprintf("address %q is neither the bound verifier's GitLab service-account form nor a roster-known human's commit address (GitLab private `<id>-<username>@users.noreply.<host>` or GitHub noreply) — it matches no accepted actor", by.email)
	}
	m := githubNoreplyRe.FindStringSubmatch(email)
	var id int64
	if m != nil {
		id, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if id <= 0 {
		if slug := strings.ToLower(a.login); in(strings.ToLower(name), slug, slug+"[bot]", "app/"+slug) {
			return actorImpostor, fmt.Sprintf("author name %q claims the verifier identity but the commit address %q is not a GitHub noreply address, so it pins no account — a display name is free text", by.name, by.email)
		}
		return actorRejected, fmt.Sprintf("address %q pins no GitHub account", by.email)
	}
	login := strings.TrimSuffix(m[2], "[bot]")
	switch isLogin := strings.EqualFold(login, a.login); {
	case a.id != 0 && id == a.id, a.id == 0 && isLogin:
		return actorAccepted, ""
	case a.id != 0 && isLogin:
		return actorImpostor, fmt.Sprintf("address %q carries the verifier login but GitHub id %d, and the roster pins the verifier role to id %d — a login that does not resolve to the pinned account is not that account", by.email, id, a.id)
	case a.human(githubNoreplyRe, email) != "":
		return actorAccepted, "committed by human:" + a.human(githubNoreplyRe, email)
	}
	return actorRejected, fmt.Sprintf("committed by %s (id %d), which the roster does not accept as a verifier", login, id)
}

// history runs git with grafts, replacements and the caller's repository variables out of play.
func (v *View) history(args ...string) (string, error) {
	out, err := historyGit(v.root, args...).Output()
	return string(out), err
}

func historyGit(root string, args ...string) *exec.Cmd {
	if args[0] == "blame" { // blame.ignoreRevsFile would hand lines to an earlier author
		args = append([]string{"blame", "--no-ignore-revs-file"}, args[1:]...)
	}
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-c", "diff.algorithm=myers", "-C", root}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(repoEnvironment, name)
	})
	cmd.Env = append(cmd.Env, "GIT_GRAFT_FILE="+os.DevNull)
	return cmd
}

// evidenceLines is the 1-based line range of the Evidence section's body.
func evidenceLines(raw string) (start, end int, ok bool) {
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	head := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "## Evidence" })
	if head < 0 {
		return 0, 0, false
	}
	end = len(lines)
	if next := slices.IndexFunc(lines[head+1:], func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "## ") }); next >= 0 {
		end = head + 1 + next
	}
	return head + 2, end, end > head+1
}

type blamedLine struct {
	commit, text string
	boundary     bool
}

func blamedLines(out string) (lines []blamedLine) {
	var cur blamedLine
	for l := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(l, "\t"):
			cur.text = strings.TrimSpace(l[1:])
			lines, cur = append(lines, cur), blamedLine{}
		case l == "boundary":
			cur.boundary = true
		case blameHeaderRe.MatchString(l):
			cur.commit, _, _ = strings.Cut(l, " ")
		}
	}
	return lines
}

// bearing says whether a line holds more than white space and comment, given and returning whether a comment is open.
func bearing(line string, open bool) (content, stillOpen bool) {
	for {
		if open {
			_, rest, closed := strings.Cut(line, "-->")
			if !closed {
				return content, true
			}
			line = rest
		}
		before, after, opens := strings.Cut(line, "<!--")
		content = content || strings.TrimSpace(before) != ""
		if !opens {
			return content, false
		}
		line, open = after, true
	}
}

// rawAuthor reads a commit's author from the object itself; one that readers could disagree on is ambiguous.
func (v *View) rawAuthor(commit string) (author, error) {
	by, doubt, err := v.authorOf(commit)
	if doubt != "" {
		by = ambiguousAuthor
	}
	return by, err
}

// authorOf is a commit's author, with the doubt there is about it.
func (v *View) authorOf(commit string) (by author, doubt string, err error) {
	if strings.Trim(commit, "0") == "" {
		return uncommittedLines, "", nil
	}
	type result struct {
		by    author
		doubt string
		err   error
	}
	r := once(v, "author "+commit, func() (r result) {
		_, raw, err := v.strict().object(commit)
		if err != nil {
			return result{err: fmt.Errorf("git cat-file commit %.12s: %v", commit, err)}
		}
		head, _, _ := strings.Cut(string(raw), "\n\n")
		var found []string
		for line := range strings.SplitSeq(head, "\n") {
			if enc, ok := strings.CutPrefix(line, "encoding "); ok && !in(lower(enc), "utf-8", "utf8") {
				return result{doubt: fmt.Sprintf("ambiguous author: the commit declares encoding %q, which other readers re-encode", enc)}
			}
			if strings.HasPrefix(line, "author ") {
				found = append(found, line)
			}
		}
		if len(found) == 0 {
			return result{doubt: "no author header"}
		} else if len(found) > 1 {
			return result{doubt: fmt.Sprintf("ambiguous author: %d author headers", len(found))}
		}
		m := rawAuthorRe.FindStringSubmatch(found[0])
		if m == nil || !utf8.ValidString(m[1]+m[2]) || strings.ContainsFunc(m[1]+m[2], func(c rune) bool { return c < 0x20 || c == 0x7f }) {
			return result{doubt: "ambiguous or unreadable author header"}
		}
		return result{by: author{m[1], m[2]}}
	})
	return r.by, r.doubt, r.err
}

// actorRow is one closed brief whose Evidence is to be traced to its author.
type actorRow struct {
	Card
	id, rel, why string
	start, end   int
	kind         actorKind
	hidden       bool // the author lies behind a shallow clone's boundary
	lines        []blamedLine
	err          error
}

func (row *actorRow) settle(v *View, a actors, shallow bool) {
	if row.err != nil {
		row.err = fmt.Errorf("git blame -L %d,%d %s: %w", row.start, row.end, row.rel, row.err)
		return
	}
	seen, open, boundary := map[author]bool{}, false, false
	for _, l := range row.lines {
		by, err := v.rawAuthor(l.commit)
		if err != nil {
			row.err = fmt.Errorf("git blame -L %d,%d %s: %w", row.start, row.end, row.rel, err)
			return
		}
		var content bool
		if content, open = bearing(l.text, open); !content {
			continue
		}
		boundary = boundary || l.boundary
		if seen[by] {
			continue
		}
		first := len(seen) == 0
		seen[by] = true
		if kind, why := a.judge(by); first || kind > row.kind {
			row.kind, row.why = kind, why
		}
	}
	if len(seen) == 0 {
		row.err = fmt.Errorf("%s", "the Evidence section has no content-bearing lines (blank lines and HTML-comment boilerplate only), so there is no authored evidence to attribute — checkBriefFiles reports that emptiness as a PROBLEM")
	}
	row.hidden = shallow && boundary && row.kind == actorRejected && row.err == nil
}

// actorRows are the closed briefs with an Evidence section, each blamed.
func (v *View) actorRows(a actors) (rows []*actorRow, skipped []string) {
	for c := range v.settledCards(v.checked) {
		raw, err := v.read(c.File.Path)
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("%s (unreadable: %v)", c.id(), err))
			continue
		}
		if start, end, ok := evidenceLines(string(raw)); ok {
			rows = append(rows, &actorRow{Card: c, id: c.id(), rel: v.rel(c.File.Path), start: start, end: end})
		}
	}
	for _, row := range rows {
		row.lines, row.err = v.blame(row.rel, row.start, row.end)
	}
	shallow := v.git.line("rev-parse", "--is-shallow-repository") == "true"
	for _, row := range rows {
		row.settle(v, a, shallow)
	}
	return rows, skipped
}

func evidenceActors(v *View) (r report) {
	if v.hasNoGitDir() {
		return r
	}
	a, why := v.cfg.actors()
	if why != "" {
		r.note("could-not-check: Evidence-actor (desk-apps/07, F-verify-self-attest) did not run — %s. No `verified`/`done` row is reported clean or unbacked by this run.", why)
		return r
	}
	rows, unread := v.actorRows(a)
	before, known := v.closedAt(v.git.mergeBase(remoteMain))
	var unbacked, hidden []string
	backed, judged := 0, 0
	for _, row := range rows {
		fresh := known && !before[row.id]
		if row.err == nil && !row.hidden {
			judged++
		}
		switch {
		case row.hidden:
			hidden = append(hidden, row.id)
		case row.err != nil:
			unread = append(unread, fmt.Sprintf("%s (%v)", row.id, row.err))
		case row.kind == actorAccepted:
			backed++
		case row.kind == actorImpostor && fresh:
			r.prob("%s: Evidence commit carries a TAMPER signal — the committer identity is dressed as the verifier but backs no accepted verifier actor (%s). This is a NEW closure (not present as verified/done at merge-base(HEAD, origin/main)), so it is a PROBLEM, not backlog (verify-integrity/04): a human must read the commit (row is %q, Verified cell %q), and the row clears only by re-verification whose Evidence the verifier App commits", row.id, row.why, row.Row.Status, row.Row.Verified)
		case row.kind == actorImpostor:
			r.note("Evidence-actor UNRESOLVED-IDENTITY: %s. This is a different class from an unbacked row and needs a human to read the commit, because it has two readings and they prescribe opposite actions: a MISCONFIGURED committer (the App's numeric App-id used in the noreply address where the bot's USER id belongs — the same defect that leaves `.author.login` null on GitHub), or an identity deliberately dressed as the verifier. Neither backs the `verified` cell, and the check does not guess which it is (desk-apps/07).", fmt.Sprintf("%s (row is %q, Verified cell %q) — %s", row.id, row.Row.Status, row.Row.Verified, row.why))
		case fresh:
			r.prob("%s: %s Evidence section is not backed by the roster's verifier role — %s. This is a NEW closure (not present as verified/done at merge-base(HEAD, origin/main)), so it is a PROBLEM, not backlog (verify-integrity/04): re-run the table and land the Evidence commit as the verifier App, or route to a named non-implementer runner", row.id, row.Row.Status, row.why)
		default:
			unbacked = append(unbacked, row.id)
		}
	}
	list := func(ids []string, sep string) string {
		slices.Sort(ids)
		return strings.Join(ids, sep)
	}
	if n := len(unbacked); n > 0 {
		r.note("Evidence-actor: %d of %d judged `verified`/`done` rows carry an Evidence section that no accepted verifier actor committed — the `verified` claim rests on text the implementing identity wrote about itself (F-verify-self-attest). %d row(s) are backed. Matching is %s. NOTICE this phase, not a PROBLEM: the backlog predates the verifier-App Evidence cutover (desk-apps/04), and arming a hard gate against it would red every unrelated PR. A row clears by re-verification whose Evidence the verifier App commits. Rows: %s", n, judged, backed, a.strength(), list(unbacked, ", "))
		if !known {
			r.note("%s", "Evidence-actor PROBLEM promotion is running degraded: origin/main could not be resolved, so no rejected row can be shown to be a closure THIS branch made, and every rejected row above is grandfathered to a NOTICE. If this is CI, fetch origin/main before the lint step (verify-integrity/04)")
		}
	}
	if n := len(hidden); n > 0 {
		r.note("could-not-check: Evidence-actor could not establish authorship for %d `verified`/`done` row(s) because this clone is SHALLOW or GRAFTED (`.git/shallow`): `git blame` bottoms out at the graft boundary, so the backing commit is unreachable rather than absent. These rows are counted neither clean nor unbacked — a tamper sensor must not read a truncated history as self-attestation. Restore full history (`git fetch --unshallow`) and re-run to judge them. Rows: %s", n, list(hidden, ", "))
	}
	if n := len(unread); n > 0 {
		r.note("could-not-check: Evidence-actor could not read git blame for %d row(s), which are counted neither clean nor unbacked — %s", n, list(unread, "; "))
	}
	return r.sorted()
}
