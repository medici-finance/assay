package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Whose issue may become work: a rostered author's, or one that the blessing authority has answered since anybody
// else last touched it.

type account struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Type  string `json:"type"`
}

type issueComment struct {
	User      account `json:"user"`
	CreatedAt string  `json:"created_at"`
	Body      string  `json:"body"`
}

// authority is whether an account is the one that may bless, by its pinned ID.
func (c *Config) authority(login string, id int64) bool {
	return c.Configured() && strings.EqualFold(login, c.BlessLogin) && c.BlessID > 0 && id == c.BlessID
}

// trusts is whether an account is on the roster. Only a bot may come without its ID.
func (c *Config) trusts(login string, id int64) bool {
	l := strings.ToLower(login)
	if !c.Configured() || login == "" || !c.Logins[l] {
		return false
	}
	if id == 0 {
		return structuralBot(l)
	}
	pin, known := c.Humans[l]
	if ident, ok := c.BotIdents[l]; !known && ok && ident.Forge == "gitlab" {
		pin, known = ident.ID, true
	}
	if slug, marked := strings.CutSuffix(l, "[bot]"); !known && marked {
		pin = c.Bots[slug]
	} else if slug, marked := strings.CutPrefix(l, "app/"); !known && marked {
		pin = c.Bots[slug]
	}
	return pin > 0 && id == pin
}

func (c *Config) authorized(a account) bool {
	l := lower(a.Login)
	if l == "" || !c.Configured() {
		return false
	}
	if _, asserted := c.Asserted[l]; asserted {
		if in(lower(a.Type), "bot", "gitlabbot") {
			return false
		}
	} else if a.Type == "Bot" || looksLikeBot(l) {
		return c.trusts(a.Login, a.ID)
	}
	return c.declaredHuman(a.Login, a.ID)
}

func (c *Config) declaredHuman(login string, id int64) bool {
	if id == 0 || !c.Configured() {
		return false
	}
	if c.BlessID != 0 && lower(login) == strings.ToLower(c.BlessLogin) {
		return id == c.BlessID
	}
	return slices.ContainsFunc(sortedPaths(c.Authors), func(l string) bool { return strings.ToLower(l) == lower(login) && c.Authors[l] == id })
}

func (c *Config) unconfigured() error {
	if c.Configured() {
		return nil
	}
	detail := strings.Join(c.Problems, "\n  - ")
	if detail == "" {
		detail = fmt.Sprintf("%s and %s are unset", envBless, envTrusted)
	} else if echoMasked() {
		detail = maskQuoted(detail)
	}
	return fmt.Errorf("the trust roster is NOT CONFIGURED, so nothing is trusted and nothing can be blessed (fail closed):\n  - %s\nSource consulted: %s (class %s).\n--scan-issues creates durable desk work items from GitHub issues, including issues on PUBLIC repos that arbitrary external users can author, so it refuses to run without a roster rather than scanning ungated.\nWrite %s / %s / %s to %s, mode 0600. This tool is WRITE CLASS: it does NOT read the environment, so exporting those names has no effect.",
		detail, c.Source, c.Class, envBless, envTrusted, envBots, rosterPath())
}

// blessEvent is one comment as the blessing is judged by.
type blessEvent struct {
	by              account
	created, edited time.Time
}

// blessed is whether the authority's last comment came after the issue's text and every stranger's comment were final.
func (c *Config) blessed(bodyEdited time.Time, events []blessEvent, complete bool) (bool, error) {
	if err := c.unconfigured(); err != nil || !complete {
		return false, err
	}
	overruled := func(e blessEvent) bool { // a bot under the login of a person whose name looks like a bot's
		_, asserted := c.Asserted[lower(e.by.Login)]
		return asserted && in(lower(e.by.Type), "bot", "gitlabbot")
	}
	var at time.Time
	for _, e := range events {
		if !overruled(e) && c.authority(e.by.Login, e.by.ID) && e.created.After(at) {
			at = e.created
		}
	}
	if at.IsZero() || !bodyEdited.Before(at) {
		return false, nil
	}
	return !slices.ContainsFunc(events, func(e blessEvent) bool {
		return (overruled(e) || !c.trusts(e.by.Login, e.by.ID)) && (!e.created.Before(at) || !e.edited.Before(at))
	}), nil
}

type itemAnswer struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Trust  *struct {
		BodyEditedAt string `json:"bodyEditedAt"`
		Complete     bool   `json:"complete"`
		Events       []struct {
			AuthorLogin string `json:"authorLogin"`
			AuthorID    int64  `json:"authorId"`
			AuthorBot   bool   `json:"authorBot"`
			CreatedAt   string `json:"createdAt"`
			EditedAt    string `json:"editedAt"`
		} `json:"events"`
	} `json:"trust"`
	Comments *[]struct {
		AuthorLogin string `json:"authorLogin"`
		AuthorID    int64  `json:"authorId"`
		CreatedAt   string `json:"createdAt"`
		Body        string `json:"body"`
	} `json:"comments"`
	LabelEvents *struct {
		Complete *bool        `json:"complete"`
		Events   []labelEvent `json:"events"`
	} `json:"labelEvents"`
}

func issueItem(kind, repo string, number int, lacks string, empty func(itemAnswer) bool) (itemAnswer, error) {
	target := fmt.Sprintf("%s#%d", repo, number)
	a, err := deskread(repo, number, func(a itemAnswer) bool { return a.Repo == repo && a.Number == number }, kind, "--issue", target)
	if err == nil && empty(a) {
		err = fmt.Errorf("deskread %s --issue %s: could-not-check: the item carries no %s", kind, target, lacks)
	}
	return a, err
}

func (v *View) issueBlessed(repo string, number int) (bool, error) {
	if err := v.cfg.unconfigured(); err != nil {
		return false, err
	}
	a, err := issueItem("trust", repo, number, "trust payload", func(a itemAnswer) bool { return a.Trust == nil })
	if err != nil {
		return false, err
	}
	stamp := func(what, s string) (t time.Time) {
		if s != "" && err == nil {
			if t, err = time.Parse(time.RFC3339Nano, s); err != nil {
				err = fmt.Errorf("bad %s %q in the deskread trust envelope for %s#%d: %w", what, s, repo, number, err)
			}
		}
		return t
	}
	edited := stamp("bodyEditedAt", a.Trust.BodyEditedAt)
	var events []blessEvent
	for _, e := range a.Trust.Events {
		kind := ""
		if e.AuthorBot {
			kind = "Bot"
		}
		events = append(events, blessEvent{account{e.AuthorLogin, e.AuthorID, kind}, stamp("createdAt", e.CreatedAt), stamp("editedAt", e.EditedAt)})
	}
	if err != nil {
		return false, err
	}
	return v.cfg.blessed(edited, events, a.Trust.Complete)
}

func issueComments(repo string, number int) (out []issueComment, err error) {
	a, err := issueItem("comments", repo, number, "comment list", func(a itemAnswer) bool { return a.Comments == nil })
	if err != nil {
		return nil, err
	}
	for _, c := range *a.Comments {
		out = append(out, issueComment{account{c.AuthorLogin, c.AuthorID, ""}, c.CreatedAt, c.Body})
	}
	return out, nil
}

// labelEvent is one application or removal of a label.
type labelEvent struct {
	Label   string `json:"label"`
	Removed bool   `json:"removed"`
	At      string `json:"createdAt"`
	Login   string `json:"actorLogin"`
	ID      int64  `json:"actorId"`
}

func (e labelEvent) who() string {
	if strings.TrimSpace(e.Login) == "" {
		return "an unidentified actor"
	}
	return e.Login
}

// labelHold is a refusal to take up an issue; it holds nothing while clause is "".
type labelHold struct{ clause, detail string }

const holdUnread = "label-removal-hold (could-not-check)"

// labelHold holds an issue that lost an excluded label by any hand but a declared human's, until the authority speaks.
func (v *View) labelHold(repo string, number int) labelHold {
	return once(v, fmt.Sprintf("label hold %s#%d", repo, number), func() labelHold {
		a, err := issueItem("label-events", repo, number, "label history", func(a itemAnswer) bool { return a.LabelEvents == nil })
		if err == nil && a.LabelEvents.Complete == nil {
			err = fmt.Errorf("deskread label-events --issue %s#%d: could-not-check: the label history carries no completeness field", repo, number)
		}
		if err != nil {
			return labelHold{holdUnread, fmt.Sprintf("the label history could not be read — %v", err)}
		}
		if !*a.LabelEvents.Complete {
			return labelHold{holdUnread, "the label history is incomplete (the forge read stopped at its page bound), so a removal of an excluded label could be hidden in the part that was not read"}
		}
		h := labelHistory{v: v, events: a.LabelEvents.Events, spoken: func() ([]issueComment, error) { return issueComments(repo, number) }}
		return h.judge()
	})
}

type labelHistory struct {
	v      *View
	events []labelEvent
	spoken func() ([]issueComment, error)
	read   bool
	at     []time.Time // when the authority commented
	err    error
}

func eventTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	return t, err == nil
}

// released is whether the authority has commented after a time.
func (h *labelHistory) released(since string) (ok bool, unread *labelHold) {
	from, parses := eventTime(since)
	if !parses {
		return false, nil
	}
	if !h.read {
		var said []issueComment
		said, h.err = h.spoken()
		for _, c := range said {
			if t, ok := eventTime(c.CreatedAt); ok && h.v.cfg.authority(c.User.Login, c.User.ID) {
				h.at = append(h.at, t)
			}
		}
		h.read = true
	}
	if h.err != nil {
		return false, &labelHold{holdUnread, fmt.Sprintf("the issue's comments could not be read, so whether the ratifying identity has commented since could not be established — %v", h.err)}
	}
	return slices.ContainsFunc(h.at, func(t time.Time) bool { return t.After(from) }), nil
}

func (h *labelHistory) judge() labelHold {
	const clause = "label-removal-hold"
	var unnamed []labelEvent
	for _, e := range h.events {
		if strings.TrimSpace(e.Label) == "" {
			unnamed = append(unnamed, e)
		}
	}
	dated := func(e labelEvent) bool { _, ok := eventTime(e.At); return ok }
	if len(unnamed) > 0 {
		e := unnamed[len(unnamed)-1]
		ok, unread := h.released(e.At)
		if slices.ContainsFunc(unnamed, func(e labelEvent) bool { return !dated(e) }) {
			ok, unread = false, nil
		}
		if unread != nil {
			return *unread
		}
		if !ok {
			return labelHold{clause, fmt.Sprintf("the label history holds an event by %s at %s on a label the forge no longer names, which may have been an excluded label; it is released when the ratifying identity comments on the issue after that time", e.who(), e.At)}
		}
	}
	for _, label := range slices.Sorted(slices.Values(systemLabels)) {
		var last, applied *labelEvent
		for i := range h.events {
			if e := &h.events[i]; lower(e.Label) == label {
				last = e
				if !e.Removed {
					applied = e
				}
			}
		}
		if last == nil {
			continue
		}
		if !last.Removed {
			return labelHold{clause, fmt.Sprintf("excluded label %q was last applied by %s at %s and is absent now with no removal in the history; it is released only when a declared human applies and removes it", label, last.who(), last.At)}
		}
		if h.v.cfg.declaredHuman(last.Login, last.ID) {
			continue
		}
		since, what := last.At, "the removal"
		if applied != nil {
			since, what = applied.At, "the latest application"
		}
		ok, unread := h.released(since)
		if !dated(*last) {
			ok, unread = false, nil
		}
		if unread != nil {
			return *unread
		}
		if !ok {
			return labelHold{clause, fmt.Sprintf("excluded label %q was removed by %s at %s, who is not a declared human; it is released when the ratifying identity comments on the issue after %s (%s)", label, last.who(), last.At, since, what)}
		}
	}
	return labelHold{}
}

// openIssues lists a repository's open issues, or says why they could not be read.
func openIssues(repo string) ([]forgeIssue, error) {
	unread := func(reason string) error {
		return fmt.Errorf("deskread issues --repo %s: could-not-check: %s", repo, reason)
	}
	out, err := runDeskread("issues", "--repo", repo)
	if err != nil {
		return nil, unread(strings.TrimSpace(fmt.Sprintf("deskread issues: %v %s", err, firstLine(stderrOf(err)))))
	}
	type RepoIssues struct {
		Repo   string       `json:"repo"`
		Issues []forgeIssue `json:"issues"`
	}
	type Unavailable struct {
		Repo   string `json:"repo"`
		Reason string `json:"reason"`
	}
	type IssuesEnvelope struct {
		Schema  int           `json:"schema"`
		Kind    string        `json:"kind"`
		Repos   []RepoIssues  `json:"repos"`
		Partial []Unavailable `json:"partial"`
	}
	var a IssuesEnvelope
	if err := json.Unmarshal(out, &a); err != nil {
		return nil, fmt.Errorf("parsing the deskread envelope: forgeread: parsing the issues envelope: %w", oldNames(err))
	}
	if a.Schema != 1 {
		return nil, fmt.Errorf("deskread answered an envelope this build does not understand (forgeread: unsupported envelope schema: "+
			"the envelope declares schema %d, this build understands 1) — upgrade statusgen rather than reading a contract it was not built against", a.Schema)
	}
	if a.Kind != "" && a.Kind != "issues" {
		return nil, fmt.Errorf("parsing the deskread envelope: forgeread: the envelope is kind %q, not \"issues\"", a.Kind)
	}
	var found []int
	for i, r := range a.Repos {
		if r.Repo == repo {
			found = append(found, i)
		}
	}
	if len(found) > 1 {
		return nil, unread("the envelope carries this repository more than once")
	}
	for _, p := range a.Partial {
		if p.Repo == repo {
			return nil, unread(p.Reason)
		}
	}
	if len(found) == 0 {
		return nil, unread("the producer returned no result and no reason for this repository")
	}
	return a.Repos[found[0]].Issues, nil
}

func stderrOf(err error) string {
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return string(exit.Stderr)
	}
	return ""
}

// ghRead runs a gh query; a failure is told as what it was for, the error and what gh said.
func ghRead(what string, args ...string) ([]byte, error) {
	out, err := gh(args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %v %s", what, err, strings.TrimSpace(stderrOf(err)))
	}
	return out, nil
}

const accountFields = "login: .user.login, id: .user.id, type: .user.type"

func ghIssueAuthor(repo string, number int) (a account, err error) {
	out, err := ghRead(fmt.Sprintf("gh api author %s#%d", repo, number), "api", fmt.Sprintf("repos/%s/issues/%d", repo, number),
		"--jq", "{"+accountFields+"}")
	if err != nil {
		return a, err
	}
	var flat struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
		Type  string `json:"type"`
	}
	if err = json.Unmarshal(out, &flat); err != nil {
		return a, fmt.Errorf("parsing author for %s#%d: %w", repo, number, err)
	}
	return account(flat), nil
}

func ghIssueComments(repo string, number int) (out []issueComment, err error) {
	at := fmt.Sprintf("repos/%s/issues/%d/comments?per_page=100", repo, number)
	raw, err := ghRead("gh api "+at, "api", "--paginate", at,
		"--jq", ".[] | {user: {"+accountFields+"}, created_at: .created_at, body: .body}")
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		var c issueComment
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("parsing gh comment for %s#%d: %w", repo, number, oldNames(err))
		}
		out = append(out, c)
	}
	return out, nil
}

// commentAt is the comment a https://github.com/…#issuecomment-N address names.
func commentAt(address string) (c issueComment, err error) {
	_, rest, onGitHub := strings.Cut(address, "github.com/")
	page, id, isComment := strings.Cut(rest, "#issuecomment-")
	id = id[:len(id)-len(strings.TrimLeft(id, "0123456789"))]
	parts := strings.Split(page, "/")
	if !onGitHub || !isComment || id == "" || len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return c, fmt.Errorf("cannot parse comment URL %q", address)
	}
	out, err := ghRead("gh api comment "+address, "api", "repos/"+parts[0]+"/"+parts[1]+"/issues/comments/"+id,
		"--jq", "{"+accountFields+", body: .body}")
	if err != nil {
		return c, err
	}
	var flat struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
		Type  string `json:"type"`
		Body  string `json:"body"`
	}
	if err = json.Unmarshal(out, &flat); err != nil {
		return c, fmt.Errorf("parsing comment %s: %w", address, err)
	}
	return issueComment{User: account{flat.Login, flat.ID, flat.Type}, Body: flat.Body}, nil
}

const trustQuery = "query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){issue(number:$number){lastEditedAt comments(first:100){pageInfo{hasNextPage} nodes{createdAt lastEditedAt author{login __typename ...on User{databaseId} ...on Bot{databaseId}}}}}}}"

// ghIssueBlessed is issueBlessed for a run whose only reader is gh.
func (v *View) ghIssueBlessed(repo string, number int) (bool, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return false, fmt.Errorf("bad repo %q", repo)
	}
	raw, err := ghRead(fmt.Sprintf("gh api graphql trust query %s#%d", repo, number), "api", "graphql", "-f", "query="+trustQuery,
		"-f", "owner="+owner, "-f", "name="+name, "-F", "number="+strconv.Itoa(number))
	if err != nil {
		return false, err
	}
	if err := v.cfg.unconfigured(); err != nil {
		return false, err
	}
	var a struct {
		Data struct {
			Repository struct {
				Issue *struct {
					LastEditedAt string `json:"lastEditedAt"`
					Comments     struct {
						PageInfo struct {
							HasNextPage bool `json:"hasNextPage"`
						} `json:"pageInfo"`
						Nodes []struct {
							CreatedAt    string `json:"createdAt"`
							LastEditedAt string `json:"lastEditedAt"`
							Author       *struct {
								Login      string `json:"login"`
								Typename   string `json:"__typename"`
								DatabaseID int64  `json:"databaseId"`
							} `json:"author"`
						} `json:"nodes"`
					} `json:"comments"`
				} `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return false, fmt.Errorf("parsing trust query response: %w", err)
	}
	issue := a.Data.Repository.Issue
	switch {
	case len(a.Errors) > 0:
		return false, fmt.Errorf("trust query GraphQL error: %s", a.Errors[0].Message)
	case issue == nil:
		return false, errors.New("trust query returned no issue")
	case issue.Comments.PageInfo.HasNextPage:
		return false, nil
	}
	stamp := func(what, s string) (t time.Time) {
		if s != "" && err == nil {
			if t, err = time.Parse(time.RFC3339, s); err != nil {
				err = fmt.Errorf("bad %s: %w", what, err)
			}
		}
		return t
	}
	edited := stamp("lastEditedAt", issue.LastEditedAt)
	var events []blessEvent
	for _, n := range issue.Comments.Nodes {
		e := blessEvent{created: stamp("comment createdAt", n.CreatedAt), edited: stamp("comment lastEditedAt", n.LastEditedAt)}
		if n.Author != nil {
			e.by = account{n.Author.Login, n.Author.DatabaseID, n.Author.Typename}
			if n.Author.Typename == "Bot" {
				e.by.Login += "[bot]"
			}
		}
		events = append(events, e)
	}
	if err != nil {
		return false, err
	}
	return v.cfg.blessed(edited, events, true)
}
