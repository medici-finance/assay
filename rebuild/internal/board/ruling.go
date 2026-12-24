package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// A recorded ruling is a link to a comment. It stands when a mapped human wrote that comment, never edited it, named in it
// what they ruled on, and wrote it on the issue that asks for the decision.

const rulingForms = "https://github.com/<owner>/<repo>/issues/<N>#issuecomment-<ID> (or, on a GitLab-hosted repository, " +
	"https://<gitlab-host>/<group>[/<subgroup>...]/<project>/-/issues/<N>#note_<ID>)"

var (
	githubRulingRe = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/issues/([1-9][0-9]*)#issuecomment-([1-9][0-9]*)$`)
	gitlabRulingRe = regexp.MustCompile(`^https://([A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?)/((?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+)` +
		`/-/issues/([1-9][0-9]*)#note_([1-9][0-9]*)$`)
	decisionGateRe = regexp.MustCompile(`<!--\s*decision-gate:\s*(\S+?)\s*-->`)
	issueURLRe     = regexp.MustCompile(`/repos/([^/]+/[^/]+)/issues/([0-9]+)$`)
	gitlabBotRe    = regexp.MustCompile(`^(project|group)_[0-9]+_bot(_[0-9a-f]+)?$`)
)

type rulingLink struct {
	repo    string
	issue   int
	comment int64
	host    string // set on GitLab
}

func parseRuling(raw string) (l rulingLink, ok bool) {
	raw = strings.TrimSpace(raw)
	number, comment := "", ""
	if m := githubRulingRe.FindStringSubmatch(raw); m != nil {
		l.repo, number, comment = m[1], m[2], m[3]
	} else if m := gitlabRulingRe.FindStringSubmatch(raw); m != nil {
		dots := func(seg string) bool { return in(seg, "-", ".", "..") }
		l.host = gitlabHost()
		if l.host == "" || !strings.EqualFold(m[1], l.host) || slices.ContainsFunc(strings.Split(m[2], "/"), dots) {
			return rulingLink{}, false
		}
		l.repo, number, comment = m[2], m[3], m[4]
	} else {
		return l, false
	}
	var err1, err2 error
	l.issue, err1 = strconv.Atoi(number)
	l.comment, err2 = strconv.ParseInt(comment, 10, 64)
	return l, err1 == nil && err2 == nil
}

// The reasons a ruling does not stand.
const (
	rulingUnratified   = "placeholder-unratified"
	rulingUnreadable   = "record-unreadable"
	rulingMalformed    = "malformed-link"
	rulingUnresolvable = "unresolvable-link"
	rulingDeleted      = "deleted-comment"
	rulingBot          = "bot-author"
	rulingWrongAuthor  = "wrong-author"
	rulingElsewhere    = "unrelated-issue"
	rulingEdited       = "edited-comment"
	rulingUnnamed      = "record-not-named"
	rulingSubject      = "work-subject"
	rulingSubjectUnsee = "work-subject-could-not-check"
)

// rulingAsk is a record, or a brief, that claims a ruling.
type rulingAsk struct {
	file, id, link string
	decidedBy      string
	names          []string // the humans it says decided; any mapped human will do when it names none
	unread         string   // why the record could not be read
	what           string
	asks           func(issue string) bool                                   // whether the issue asks for this decision
	says           func(comment string) string                               // why the comment does not say what it must
	onPull         bool                                                      // whether it may stand on a pull request
	about          func(comment, created, issue string) (reason, why string) // whether the comment rules on this very revision
}

// rulingFound is what became of one link; it stands when linked and without a reason.
type rulingFound struct {
	linked             bool
	reason, detail     string
	author, name, body string
	names              []string
}

func (f rulingFound) stands() bool { return f.linked && f.reason == "" }

type rulingComment struct {
	login, kind, body, created, updated, url string
}

type refusedRuling struct{ reason, why string }

func (r refusedRuling) Error() string { return r.why }

func notRuled(reason, format string, a ...any) error {
	return refusedRuling{reason, fmt.Sprintf(format, a...)}
}

// rulingForge reads one ruling's comment and its issue, in the words of the forge it is on.
type rulingForge struct {
	noun, at, on     string // comment 5 AT owner/repo; ON is the issue
	created, updated string // the names of the two times
	bodies           string
	untyped          string
	comment          func() (rulingComment, error)
	issue            func(onPull bool) (string, error)
}

// rulings reads links with one credential, and says where each brief or record stands.
type rulings struct {
	v    *View
	repo string
	rest *restClient
}

func (v *View) rulings(repo string) *rulings { return &rulings{v: v, repo: repo} }

// github signs in as gh does, but never with a person's stored login where that is refused.
func (r *rulings) github() *restClient {
	if r.rest != nil {
		return r.rest
	}
	token, why := tokenIn(dotcomTokens), ""
	if token == "" && !runTokenOnly() {
		if why = loginRefusal(); why == "" {
			out, _ := gh("auth", "token").Output()
			token = strings.TrimSpace(string(out))
		}
	}
	r.rest = newRest(token)
	if why != "" {
		r.rest.refused = fmt.Errorf("could-not-check: no forge token variable is set and the stored forge login is not used %s", why)
	}
	return r.rest
}

func (r *rulings) find(ask rulingAsk) rulingFound {
	found := rulingFound{linked: true, names: ask.names}
	if ask.unread == "" && strings.TrimSpace(ask.link) == "" {
		found.linked = false
		return found
	}
	if err := r.judge(ask, &found); err != nil {
		no := err.(refusedRuling)
		found.reason, found.detail = no.reason, no.why
	}
	return found
}

func (r *rulings) judge(ask rulingAsk, found *rulingFound) error {
	if ask.unread != "" {
		return notRuled(rulingUnreadable, "the record could not be read from the checkout (%s) — nothing to corroborate against", ask.unread)
	}
	if ask.id == "" {
		return notRuled(rulingUnnamed, "the record %s carries no valid DR-<slug> frontmatter id, so no ruling comment can name it — fix its id: (statusgen --lint reports it)", ask.file)
	}
	link, ok := parseRuling(ask.link)
	if !ok {
		return notRuled(rulingMalformed, "ruling %q is not an issue-comment URL of the form %s", ask.link, rulingForms)
	}
	if !strings.EqualFold(link.repo, r.repo) {
		return notRuled(rulingElsewhere, "ruling links %s#%d, outside %s where the record lives — a decision issue for this record is in its own repository", link.repo, link.issue, r.repo)
	}
	from := r.onGitHub(link)
	if link.host != "" {
		if forge := r.v.cfg.reviewerForge(); forge != "gitlab" {
			return notRuled(rulingElsewhere, "ruling links a GitLab note on %s, but the roster binds this repository's review identity to %s, not gitlab — a ruling is read on the configured forge only", link.host, forge)
		}
		from = r.onGitLab(link)
	}
	at := fmt.Sprintf("%s %d on %s", from.noun, link.comment, from.at)
	c, err := from.comment()
	found.author = c.login
	if err != nil {
		return err
	}
	created, err1 := time.Parse(time.RFC3339, c.created)
	updated, err2 := time.Parse(time.RFC3339, c.updated)
	switch bot := looksRobotic(c) || from.noun == "note" && r.v.cfg.gitlabRobot(c); {
	case err1 != nil || err2 != nil:
		return notRuled(rulingUnresolvable, "%s: %s %q / %s %q did not parse — whether the %s was edited after it was posted could not be checked",
			at, from.created, c.created, from.updated, c.updated, from.noun)
	case !updated.Equal(created):
		return notRuled(rulingEdited, "%s was edited after it was posted (%s %s, %s %s) — link an unedited ruling %[6]s; to correct a ruling, "+
			"the human posts a new %[6]s", at, from.created, c.created, from.updated, c.updated, from.noun)
	case bot:
		return notRuled(rulingBot, "%s %d is authored by %s (type %q) — a bot account is not a human allowed to decide", from.noun, link.comment, c.login, c.kind)
	case strings.TrimSpace(c.kind) == "":
		return notRuled(rulingUnresolvable, "%s: %s", at, fmt.Sprintf(from.untyped, c.login))
	case !strings.EqualFold(c.kind, "User"):
		return notRuled(rulingBot, "comment %d is authored by %s (type %q) — only a personal account of type User can rule", link.comment, c.login, c.kind)
	}
	why := ""
	if found.name, why = r.v.cfg.ruler(ask.names, c.login); why != "" {
		return notRuled(rulingWrongAuthor, "%s %d is authored by %s, %s", from.noun, link.comment, c.login, why)
	}
	if !namesWhole(c.body, ask.id) {
		return notRuled(rulingUnnamed, "%s does not name the record %s — the ruling %s must name the record it rules on", at, ask.id, from.noun)
	}
	if ask.says != nil {
		if why := ask.says(c.body); why != "" {
			return notRuled(rulingUnnamed, "%s %s", at, why)
		}
	}
	issue, err := from.issue(ask.onPull)
	if err != nil {
		return err
	}
	if !ask.asks(issue) {
		return notRuled(rulingElsewhere, "%s carries no decision-gate marker for %s — the %s is not on this record's decision issue", from.on, ask.what, from.noun)
	}
	if ask.about != nil {
		if reason, why := ask.about(c.body, c.created, issue); reason != "" {
			return notRuled(reason, "%s %d on %s: %s", from.noun, link.comment, from.on, why)
		}
	}
	found.body, found.detail = c.body, c.url
	if c.url == "" {
		found.detail = ask.link
	}
	return nil
}

func looksRobotic(c rulingComment) bool {
	return strings.EqualFold(c.kind, "Bot") || strings.HasSuffix(strings.ToLower(c.login), "[bot]")
}

// gitlabRobot also knows access tokens, which GitLab shows as people, and the bots the roster names.
func (c *Config) gitlabRobot(by rulingComment) bool {
	kind := strings.TrimSpace(by.kind)
	if gitlabBotRe.MatchString(strings.ToLower(by.login)) || kind != "" && !strings.EqualFold(kind, "User") {
		return true
	}
	for _, bot := range c.BotIdents {
		if slices.ContainsFunc(bot.acceptedLogins(), func(l string) bool { return strings.EqualFold(l, by.login) }) {
			return true
		}
	}
	return false
}

// reviewerForge is where the roster says the reviewer role reviews, or "unknown".
func (c *Config) reviewerForge() string {
	slug := lower(c.RoleBots["reviewer"])
	if slug == "" {
		return "unknown"
	}
	if ident, ok := c.BotIdents[slug]; ok {
		if ident.Forge != "github" && ident.Forge != "gitlab" {
			return "unknown"
		}
		return ident.Forge
	}
	return "github"
}

func decodeRulingComment(body []byte) (c rulingComment, issue string, err error) {
	var got struct {
		User      struct{ Login, Type string }
		IssueURL  string `json:"issue_url"`
		HTMLURL   string `json:"html_url"`
		Body      string
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	if err = json.Unmarshal(body, &got); err != nil || got.User.Login == "" {
		return rulingComment{}, "", errors.New("no comment with an author")
	}
	return rulingComment{got.User.Login, got.User.Type, got.Body, got.CreatedAt, got.UpdatedAt, got.HTMLURL}, got.IssueURL, nil
}

func (r *rulings) onGitHub(l rulingLink) rulingForge {
	f := rulingForge{noun: "comment", at: l.repo, on: fmt.Sprintf("%s#%d", l.repo, l.issue), created: "created_at", updated: "updated_at",
		untyped: "the payload names no account type for %s — whether a personal account wrote it could not be checked"}
	at := fmt.Sprintf("comment %d on %s", l.comment, l.repo)
	f.comment = func() (c rulingComment, err error) {
		body, status, err := r.github().get(fmt.Sprintf("/repos/%s/issues/comments/%d", l.repo, l.comment))
		switch {
		case err != nil:
			return c, notRuled(rulingUnresolvable, "fetching %s: %v", at, err)
		case status == http.StatusNotFound || status == http.StatusGone:
			return c, notRuled(rulingDeleted, "%s: %s — the ruling comment is deleted or never existed", at, httpReason(status, body))
		case status != http.StatusOK:
			return c, notRuled(rulingUnresolvable, "%s: %s", at, httpReason(status, body))
		}
		c, issue, err := decodeRulingComment(body)
		if err != nil {
			return c, notRuled(rulingUnresolvable, "%s: HTTP 200 but the payload did not parse as an issue comment with an author", at)
		}
		m := issueURLRe.FindStringSubmatch(issue)
		if m == nil {
			return c, notRuled(rulingUnresolvable, "%s: the payload names no parent issue (issue_url %q)", at, issue)
		}
		if !strings.EqualFold(m[1], l.repo) || m[2] != strconv.Itoa(l.issue) {
			return c, notRuled(rulingElsewhere, "comment %d sits on %s#%s, not on %s#%d as the ruling link claims", l.comment, m[1], m[2], l.repo, l.issue)
		}
		return c, nil
	}
	f.issue = func(onPull bool) (string, error) {
		body, status, err := r.github().get(fmt.Sprintf("/repos/%s/issues/%d", l.repo, l.issue))
		var got struct {
			Body        string
			PullRequest json.RawMessage `json:"pull_request"`
		}
		switch {
		case err != nil:
			return "", notRuled(rulingUnresolvable, "fetching issue %s: %v", f.on, err)
		case status != http.StatusOK:
			return "", notRuled(rulingUnresolvable, "issue %s: %s", f.on, httpReason(status, body))
		case json.Unmarshal(body, &got) != nil:
			return "", notRuled(rulingUnresolvable, "issue %s: HTTP 200 but the payload did not parse", f.on)
		case !onPull && len(got.PullRequest) > 0 && string(got.PullRequest) != "null":
			return "", notRuled(rulingElsewhere, "%s is a pull request, not a decision issue", f.on)
		}
		return got.Body, nil
	}
	return f
}

type rulingItem struct {
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	Comments *[]struct {
		ID          int64  `json:"databaseId"`
		AuthorLogin string `json:"authorLogin"`
		AuthorType  string `json:"authorType"`
		CreatedAt   string `json:"createdAt"`
		UpdatedAt   string `json:"updatedAt"`
		Body        string `json:"body"`
		URL         string `json:"url"`
	} `json:"comments"`
	Issue *struct {
		Body string `json:"body"`
	} `json:"issue"`
}

func (r *rulings) onGitLab(l rulingLink) rulingForge {
	where := fmt.Sprintf("%s#%d", l.repo, l.issue)
	read := func(kind string) (rulingItem, error) {
		return deskread(l.repo, l.issue, func(i rulingItem) bool { return i.Repo == l.repo && i.Number == l.issue }, kind, "--issue", where)
	}
	f := rulingForge{noun: "note", at: where, on: where, created: "createdAt", updated: "updatedAt",
		untyped: "the read names no account type for %s — whether a personal account wrote it could not be checked " +
			"(the GitLab note read does not report an author account type yet)"}
	at := fmt.Sprintf("note %d on %s", l.comment, where)
	f.comment = func() (c rulingComment, err error) {
		item, err := read("comments")
		if err != nil {
			return c, notRuled(rulingUnresolvable, "reading %s: %v", at, err)
		}
		if item.Comments == nil {
			return c, notRuled(rulingUnresolvable, "reading %s: the item carries no comment list", at)
		}
		for _, n := range *item.Comments {
			if n.ID != l.comment {
				continue
			}
			if n.AuthorLogin == "" {
				return c, notRuled(rulingUnresolvable, "%s names no author", at)
			}
			return rulingComment{n.AuthorLogin, n.AuthorType, n.Body, n.CreatedAt, n.UpdatedAt, n.URL}, nil
		}
		return c, notRuled(rulingDeleted, "note %d is not on %s — the ruling note is deleted, never existed, or sits on another issue", l.comment, where)
	}
	f.issue = func(bool) (string, error) {
		item, err := read("issue")
		if err != nil {
			return "", notRuled(rulingUnresolvable, "reading issue %s: %v", where, err)
		}
		if item.Issue == nil {
			return "", notRuled(rulingUnresolvable, "reading issue %s: the item carries no issue", where)
		}
		return item.Issue.Body, nil
	}
	return f
}

// ruler is the neutral name of the human who wrote the comment, when that is one of those named, or why it is not.
func (c *Config) ruler(names []string, login string) (name, why string) {
	if len(names) == 0 {
		for _, n := range slices.Sorted(maps.Keys(c.HumanLogins)) {
			if strings.EqualFold(c.HumanLogins[n], login) {
				return n, ""
			}
		}
		return "", fmt.Sprintf("which maps to no human in %s — not a human allowed to decide", envHumans)
	}
	var want []string
	for _, n := range names {
		l, known := c.HumanLogins[n]
		if !known {
			want = append(want, fmt.Sprintf("human:%s (no mapping in %s)", n, envHumans))
			continue
		}
		want = append(want, fmt.Sprintf("human:%s → %s", n, shownLogin(l)))
		if strings.EqualFold(l, login) {
			return n, ""
		}
	}
	return "", "but decided-by names " + strings.Join(want, ", ")
}

// shownLogin keeps what the roster maps out of a CI log.
func shownLogin(login string) string {
	if echoMasked() && login != "" {
		return "(" + echoMask + ")"
	}
	return login
}

// namesWhole is whether a text names an id, and not just a longer one that contains it.
func namesWhole(text, id string) bool {
	idChar := func(b byte) bool { return alphanumeric(b) || b == '-' || b == '_' }
	for from := 0; id != ""; {
		i := strings.Index(text[from:], id)
		if i < 0 {
			break
		}
		start, end := from+i, from+i+len(id)
		if (start == 0 || !idChar(text[start-1])) && (end == len(text) || !idChar(text[end])) {
			return true
		}
		from = start + 1
	}
	return false
}

// streamNumber takes the stream and number off any spelling of a brief's id.
func streamNumber(id string) (stream, num string, ok bool) {
	if parts := strings.Split(id, ":"); len(parts) > 1 {
		stream, num = parts[len(parts)-2], parts[len(parts)-1]
	} else {
		stream, num, _ = strings.Cut(id, "/")
	}
	return stream, num, stream != "" && num != "" && strings.Trim(num, "0123456789") == ""
}

// marksBrief is whether a marker in an issue names one of these briefs, of this repository or of none in particular.
func marksBrief(marker, repo string, aliases, briefs []string) bool {
	stream, num, ok := streamNumber(marker)
	if !ok {
		return false
	}
	if parts := strings.Split(marker, ":"); len(parts) >= 3 {
		same := func(name string) bool { return name != "" && strings.EqualFold(name, parts[len(parts)-3]) }
		if !strings.EqualFold(repo[strings.LastIndex(repo, "/")+1:], parts[len(parts)-3]) && !slices.ContainsFunc(aliases, same) {
			return false
		}
	}
	return slices.ContainsFunc(briefs, func(b string) bool {
		s, n, ok := streamNumber(b)
		return ok && s == stream && unpadded(n) == unpadded(num)
	})
}

func gateMarks(issue string) (ids []string) {
	for _, m := range decisionGateRe.FindAllStringSubmatch(issue, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

// asksForRecord is whether an issue asks for this decision record, or for a brief whose design cites it.
func asksForRecord(issue, id, repo string, aliases, citing []string) bool {
	return slices.ContainsFunc(gateMarks(issue), func(m string) bool { return m == id || marksBrief(m, repo, aliases, citing) })
}

// asksForBrief is whether an issue asks for a decision on this brief. A card in it must agree.
func asksForBrief(issue, repo string, names, ids, aliases []string) bool {
	asked := func(marker string) bool {
		return in(marker, names...) || in(marker, ids...) || marksBrief(marker, repo, aliases, names)
	}
	card, _, err := cardIn(issue)
	if err != nil || card != nil && (card.Purpose != cardDecision || card.Repository != repo || !asked(card.Brief)) {
		return false
	}
	return slices.ContainsFunc(gateMarks(issue), asked)
}

// cardIn is the one card an issue carries, outside code, and its exact text; nil when it carries none.
func cardIn(issue string) (*gateCard, string, error) {
	issue = strings.ReplaceAll(issue, "\r\n", "\n")
	prose := withoutCode(issue)
	var lines []string
	for line := range strings.SplitSeq(prose, "\n") {
		if strings.HasPrefix(line, cardMark) {
			lines = append(lines, line)
		}
	}
	switch {
	case len(lines) == 0:
		return nil, "", nil
	case len(lines) > 1 || strings.Count(prose, cardMark) != 1:
		return nil, "", errors.New("ambiguous card links")
	case !strings.HasSuffix(lines[0], " -->"):
		return nil, "", errors.New("malformed card links")
	}
	var c gateCard
	dec := json.NewDecoder(strings.NewReader(strings.TrimSuffix(strings.TrimPrefix(lines[0], cardMark), " -->")))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, "", oldNames(err)
	}
	if c.Purpose == cardDecision && gateMarkerRe.MatchString(issue) ||
		c.Purpose == cardAcceptance && (decisionGateRe.MatchString(issue) || decisionMarkerRe.MatchString(issue)) {
		return nil, "", errors.New("combined cards are unsupported")
	}
	if c.Schema != "gate-card/v1" || !in(c.Purpose, cardDecision, cardAcceptance) || c.Brief == "" || !refInRepoBrief.MatchString(c.Local) || c.Version < 1 {
		return nil, "", errors.New("invalid card links")
	}
	if c.Brief != c.Local {
		if _, _, stream, num, ok := splitGlobalID(c.Brief); !ok || stream+"/"+num != c.Local {
			return nil, "", errors.New("mixed card identities")
		}
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, "", errors.New("trailing card data")
	}
	return &c, lines[0], nil
}

// names are the short names under which this registry knows a repository.
func (reg *aliasRegistry) names(repo string) (out []string) {
	if reg == nil {
		return nil
	}
	for alias, e := range reg.Repos {
		named := e.Repo != "" && strings.EqualFold(e.Repo, repo)
		if named && (alias == reg.Self || !e.Unpublished) || alias == reg.Self && e.Unpublished {
			out = append(out, alias)
		}
	}
	slices.Sort(out)
	return out
}

// workRoots gives the registry in the form references are resolved with, and the name of this repository in it.
func (reg *aliasRegistry) workRoots() (roots []workref.Root, self string, err error) {
	if reg == nil {
		return nil, "", errors.New("no docs/streams/graph-repos.yaml alias registry")
	}
	var published []string
	for _, alias := range slices.Sorted(maps.Keys(reg.Repos)) {
		e := reg.Repos[alias]
		if !e.Unpublished {
			published = append(published, alias)
		}
		cell := e.Cell
		if cell == "" {
			cell = reg.Cell
		}
		roots = append(roots, workref.Root{Cell: cell, Repo: alias})
	}
	if _, err := workref.NewRegistry(roots, nil); err != nil {
		return nil, "", fmt.Errorf("alias registry: %w", err)
	}
	if self = reg.Self; self == "" {
		if len(published) != 1 {
			return nil, "", errors.New("alias registry names no self alias and not exactly one published alias")
		}
		self = published[0]
	}
	if _, ok := reg.Repos[self]; !ok {
		return nil, "", fmt.Errorf("self alias %q is not in the alias registry", self)
	}
	return roots, self, nil
}

// ruledSubject checks that a ruling which says what it rules on means this brief, at the revision judged, as the human saw it.
func (g *gateRecord) ruledSubject(registry func() (*aliasRegistry, error)) func(comment, created, issue string) (reason, why string) {
	declared, id := g.brief, ""
	if declared == "" {
		declared = g.board
	}
	if len(g.ids) > 0 {
		id = g.ids[0]
	}
	return func(comment, created, issue string) (reason, why string) {
		ev := workref.RulingEvidence{Comment: comment, CreatedAt: created}
		line, err := workref.ParseRulingSubject(comment)
		if err != nil || line == nil {
			return bindingReason(workref.BindRulingSubject(ev, workref.Subject{}, nil, workref.Registry{}))
		}
		unsure := func(format string, a ...any) (string, string) { return rulingSubjectUnsee, fmt.Sprintf(format, a...) }
		reg, err := registry()
		if err != nil || reg == nil {
			return unsure("the alias registry at the judged base could not be read (%v), so the ruling's subject could not be resolved", err)
		}
		roots, self, err := reg.workRoots()
		if err != nil {
			return unsure("the ruling's subject could not be resolved: %v", err)
		}
		here := &workref.Context{Cell: reg.Cell, Repo: self}
		known, _ := workref.NewRegistry(roots, nil)
		if id != "" {
			r, err := workref.Resolve(declared, here, known, workref.Brief)
			if err != nil {
				return unsure("the ruling's subject could not be resolved: the brief's identity %q does not resolve: %v", declared, err)
			}
			if known, err = workref.NewRegistry(roots, []workref.Binding{{Identity: r.Identity, Key: id}}); err != nil {
				return unsure("the ruling's subject could not be resolved: %v", err)
			}
		}
		presented, err := workref.BriefSubject(declared, g.version, here, known)
		if err != nil {
			return unsure("the judged brief's identity %q does not resolve: %v", declared, err)
		}
		marked := func(m string) bool {
			r, err := workref.Resolve(m, here, known, workref.Brief)
			return err == nil && r.LogicalKey == presented.LogicalKey
		}
		if !slices.ContainsFunc(gateMarks(strings.ReplaceAll(issue, "\r\n", "\n")), marked) {
			return rulingSubject, "the decision issue carries no decision-gate marker that resolves to " + presented.LogicalKey
		}
		card, block, err := cardIn(issue)
		ev.Card = workref.Card{Present: card != nil, Block: block, Err: err}
		if card != nil {
			ev.Card.Brief, ev.Card.Version = card.Brief, uint64(card.Version)
		}
		return bindingReason(workref.BindRulingSubject(ev, presented, here, known))
	}
}

func bindingReason(b workref.RulingBinding) (reason, why string) {
	switch b.State {
	case workref.Bound:
		return "", ""
	case workref.CouldNotCheck:
		return rulingSubjectUnsee, b.Reason + ": " + b.Detail
	}
	return rulingSubject, b.Reason + ": " + b.Detail
}

// findBrief reads a ruling on a brief, which may name it by any spelling of its number.
func (r *rulings) findBrief(g *gateRecord, link string, names, ids, aliases []string, registry func() (*aliasRegistry, error)) (found rulingFound) {
	ask := rulingAsk{file: g.path, link: link, what: "brief " + strings.Join(names, " / "), about: g.ruledSubject(registry),
		asks: func(issue string) bool { return asksForBrief(issue, r.repo, names, ids, aliases) }}
	for _, ask.id = range names {
		fmt.Fprintf(os.Stderr, "statusgen: decision-gate: resolving ruling link %s for %s\n", link, ask.id)
		if found = r.find(ask); found.reason != rulingUnnamed {
			break
		}
	}
	return found
}
