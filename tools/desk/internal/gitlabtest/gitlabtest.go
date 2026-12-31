// Package gitlabtest is a small GitLab behind HTTP, for tests only: one project with its accounts,
// issues, merge requests and commits. It answers in the shapes of GitLab's REST documentation, and
// leaves out what GitLab leaves out: a note, an issue and a merge request name their author and do
// not say whether that is a person, which only /users/:id and /user do.
package gitlabtest

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// User is an account. Unread makes the read of its record fail, and Mute is an instance that does not
// say in it whether this is a bot.
type User struct {
	ID           int64
	Username     string
	Email        string
	Bot          bool
	Unread, Mute bool
	Private      bool // Email is shown to the account alone, as GitLab does with a service account's
	Level        int  // its role in the project, 0 when it is no member
}

// Note is a comment, or with System a line that GitLab writes itself. Updated is Created unless the
// note was changed.
type Note struct {
	ID               int64
	Author           int64
	Body             string
	Created, Updated time.Time
	System, Internal bool
	Imported         bool
}

// Event is one close or reopen of an issue ("closed", "reopened"), or a label put on or taken off
// ("add", "remove").
type Event struct {
	User          int64
	What, Label   string
	Created       time.Time
	ByMergeCommit string
}

// Issue is an issue. A merge request has the same fields.
type Issue struct {
	IID              int
	Author           int64
	Title, Body      string
	State            string // opened, closed or merged
	Labels           []string
	Created, Updated time.Time
	Closed           time.Time
	ClosedBy         int64
	Notes            []Note
	States, Marks    []Event
	ClosingChanges   []int
}

// Change is a merge request.
type Change struct {
	Issue
	Source, Target     string // branches
	SHA, Base          string
	Fork, Draft        bool
	Merged             time.Time
	MergedBy           int64
	Merge, Squash      string
	Approved           []Approval
	Commits            []string
	Closes             []int // the issues that it closes; one that is not there stands for one that the account may not see
	Files              []File
	HeadSince          time.Time
	Lag                bool // the list of versions does not have the head yet, as for some seconds after a push
	DetailedMergeState string
}

// Approval is an account that approves, and since when. A server from before approved_at has no At.
type Approval struct {
	By int64
	At time.Time
}

// File is one entry of a merge request's diff. GitLab leaves the text out of one that is TooLarge.
type File struct {
	Old, New, Diff           string
	Added, Removed, TooLarge bool
}

// Commit is what GitLab knows of a commit: the addresses typed in it, and no account.
type Commit struct{ SHA, AuthorEmail, CommitterEmail string }

// Server is the project. Lock it to change it while something may be reading.
type Server struct {
	*httptest.Server
	sync.Mutex
	Project       string // its path, "group/name"
	DefaultBranch string
	Tokens        map[string]int64 // the account that each token belongs to
	Users         []User
	Issues        map[int]*Issue
	Changes       map[int]*Change
	Commits       map[string]Commit
	// ResetOnPush: approvals end with a push. Unset, the project's setting answers 404, as it does
	// without a paid plan.
	ResetOnPush bool
	// Labels are the labels of the project.
	Labels []string
	// Head answers which commit a branch has, for a new merge request; Settings are fields of the
	// project's record that differ from those here.
	Head     func(branch string) string
	Settings map[string]any
	Version  string // what it says of itself; "" and it does not
	// Lookups counts the reads of each account's record.
	Lookups map[int64]int
	// Unknown are the requests that nothing here answers, except a project, issue or merge request
	// that does not exist.
	Unknown []string
}

const projectID = 77

// New serves an empty project until the test ends.
func New(t testing.TB, project string) *Server {
	s := &Server{Project: project, DefaultBranch: "main", Tokens: map[string]int64{}, Issues: map[int]*Issue{}, Changes: map[int]*Change{}, Commits: map[string]Commit{}, Lookups: map[int64]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Approve is a review as deskpost leaves it: a note with the verdict and then the approval, of which
// GitLab writes a line of its own.
func (s *Server) Approve(iid int, by int64, verdict string, at time.Time) {
	s.Say(true, iid, by, verdict, at)
	s.Lock()
	defer s.Unlock()
	c := s.Changes[iid]
	at = at.Add(time.Second)
	c.Approved = append(c.Approved, Approval{By: by, At: at})
	c.Notes = append(c.Notes, Note{ID: int64(500_000 + 1000*iid + len(c.Notes) + 1), Author: by, Body: "approved this merge request", System: true, Created: at, Updated: at})
}

// API is the address of the REST interface.
func (s *Server) API() string { return s.URL + "/api/v4" }

// Say puts a comment on an issue, or on a merge request, and returns its number.
func (s *Server) Say(change bool, iid int, by int64, body string, at time.Time) int64 {
	s.Lock()
	defer s.Unlock()
	on := s.Issues[iid]
	if change {
		on = &s.Changes[iid].Issue
	}
	id := int64(1000*iid + len(on.Notes) + 1)
	if change {
		id += 500_000
	}
	on.Notes = append(on.Notes, Note{ID: id, Author: by, Body: body, Created: at, Updated: at})
	return id
}

type obj = map[string]any

func stamp(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func (s *Server) user(id int64) *User {
	if i := slices.IndexFunc(s.Users, func(u User) bool { return u.ID == id }); i >= 0 {
		return &s.Users[i]
	}
	return nil
}

// basic is an account as every other object names it.
func (s *Server) basic(id int64) any {
	u := s.user(id)
	if u == nil {
		return nil
	}
	return obj{"id": u.ID, "username": u.Username, "public_email": "", "name": u.Username, "state": "active", "locked": false,
		"avatar_url": nil, "web_url": s.URL + "/" + u.Username}
}

func (s *Server) note(n Note, kind string, on *Issue) obj {
	return obj{"id": n.ID, "type": nil, "body": n.Body, "author": s.basic(n.Author), "created_at": stamp(n.Created), "updated_at": stamp(n.Updated),
		"system": n.System, "noteable_id": 9000 + on.IID, "noteable_type": kind, "project_id": projectID, "resolvable": false,
		"confidential": n.Internal, "internal": n.Internal, "imported": n.Imported, "imported_from": "none", "noteable_iid": on.IID, "commands_changes": obj{}}
}

func (s *Server) issue(i *Issue) obj {
	return obj{"id": 8000 + i.IID, "iid": i.IID, "project_id": projectID, "title": i.Title, "description": i.Body, "state": i.State,
		"created_at": stamp(i.Created), "updated_at": stamp(i.Updated), "closed_at": stamp(i.Closed), "closed_by": s.basic(i.ClosedBy),
		"labels": append([]string{}, i.Labels...), "author": s.basic(i.Author), "assignees": []any{}, "user_notes_count": len(i.Notes),
		"confidential": false, "issue_type": "issue", "web_url": s.URL + "/" + s.Project + "/-/issues/" + strconv.Itoa(i.IID)}
}

func text(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *Server) change(c *Change, whole bool) obj {
	from := projectID
	if c.Fork {
		from++
	}
	status := c.DetailedMergeState
	if status == "" {
		status = "mergeable"
	}
	out := obj{"id": 9000 + c.IID, "iid": c.IID, "project_id": projectID, "title": c.Title, "description": c.Body, "state": c.State,
		"created_at": stamp(c.Created), "updated_at": stamp(c.Updated), "merged_by": s.basic(c.MergedBy), "merge_user": s.basic(c.MergedBy),
		"merged_at": stamp(c.Merged), "closed_by": s.basic(c.ClosedBy), "closed_at": stamp(c.Closed), "source_branch": c.Source, "target_branch": c.Target,
		"author": s.basic(c.Author), "assignees": []any{}, "reviewers": []any{}, "source_project_id": from, "target_project_id": projectID,
		"labels": append([]string{}, c.Labels...), "draft": c.Draft, "work_in_progress": c.Draft, "imported": false, "imported_from": "none",
		"detailed_merge_status": status, "sha": c.SHA, "merge_commit_sha": text(c.Merge), "squash_commit_sha": text(c.Squash), "squash": c.Squash != "",
		"web_url": s.URL + "/" + s.Project + "/-/merge_requests/" + strconv.Itoa(c.IID)}
	if whole {
		out["changes_count"] = strconv.Itoa(len(c.Files))
		out["diff_refs"] = obj{"base_sha": c.Base, "head_sha": c.SHA, "start_sha": c.Base}
	}
	return out
}

func (s *Server) commit(c Commit) obj {
	return obj{"id": c.SHA, "short_id": c.SHA[:8], "parent_ids": []string{}, "title": "", "message": "", "author_name": "a name", "author_email": c.AuthorEmail,
		"authored_date": "2030-01-01T00:00:00.000Z", "committer_name": "a name", "committer_email": c.CommitterEmail, "committed_date": "2030-01-01T00:00:00.000Z",
		"created_at": "2030-01-01T00:00:00.000Z", "trailers": obj{}, "project_id": projectID}
}

func (s *Server) changes(take func(*Change) bool) (out []any) {
	for _, n := range sorted(s.Changes) {
		if take(s.Changes[n]) {
			out = append(out, s.change(s.Changes[n], false))
		}
	}
	return out
}

func sorted[T any](m map[int]T) (out []int) {
	for n := range m {
		out = append(out, n)
	}
	slices.Sort(out)
	slices.Reverse(out) // the newest comes first
	return out
}

var item = regexp.MustCompile(`^/(issues|merge_requests)(?:/(\d+)(?:/(\w+))?)?$`)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	w.Header().Set("Content-Type", "application/json")
	me, known := s.Tokens[strings.TrimPrefix(r.Header.Get("Private-Token")+r.Header.Get("Authorization"), "Bearer ")]
	if !known {
		fail(w, http.StatusUnauthorized, "401 Unauthorized")
		return
	}
	if r.URL.Path == "/api/graphql" {
		s.graph(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v4")
	if r.Method != http.MethodGet {
		s.write(w, r, me, strings.TrimPrefix(path, "/projects/"+s.Project))
		return
	}
	if rest, ok := strings.CutPrefix(path, "/user"); ok {
		s.account(w, r, me, rest)
		return
	}
	if path == "/version" && s.Version != "" {
		send(w, obj{"version": s.Version, "revision": "0"})
		return
	}
	rest, ok := strings.CutPrefix(path, "/projects/"+s.Project)
	if !ok {
		if rest, ok = strings.CutPrefix(path, "/projects/"+strconv.Itoa(projectID)); !ok {
			fail(w, http.StatusNotFound, "404 Project Not Found")
			return
		}
	}
	s.project(w, r, rest)
}

// write is what the desk tools write on an issue: a new one, a comment, labels, and that it is closed;
// and on a merge request: a new one, its title, and that it is closed.
// GitLab drops the line break at the end of a text.
func (s *Server) write(w http.ResponseWriter, r *http.Request, me int64, path string) {
	var in struct {
		Title, Description, Body, Name string
		StateEvent                     string `json:"state_event"`
		Source                         string `json:"source_branch"`
		Target                         string `json:"target_branch"`
		AddLabels                      string `json:"add_labels"`
		RemoveLabels                   string `json:"remove_labels"`
	}
	if !body(w, r, &in) {
		return
	}
	now := time.Now()
	m := item.FindStringSubmatch(path)
	if r.Method == http.MethodPost && path == "/labels" {
		s.Labels = append(s.Labels, in.Name)
		w.WriteHeader(http.StatusCreated)
		send(w, obj{"id": len(s.Labels), "name": in.Name, "color": "#000000", "description": ""})
		return
	} else if m != nil && m[1] == "merge_requests" && m[3] == "" {
		n, _ := strconv.Atoi(m[2])
		c := s.Changes[n]
		if r.Method == http.MethodPost && m[2] == "" && in.Source != "" {
			n = len(s.Issues) + len(s.Changes) + 1
			c = &Change{Issue: Issue{IID: n, Author: me, Body: in.Description, State: "opened", Created: now}, Source: in.Source, Target: in.Target}
			s.Changes[n] = c
			if s.Head != nil {
				c.SHA = s.Head(in.Source)
			}
			w.WriteHeader(http.StatusCreated)
		} else if r.Method != http.MethodPut || c == nil {
			s.lost(w, r)
			return
		}
		if in.Title != "" { // the title is what makes a draft
			c.Title, c.Draft = in.Title, strings.HasPrefix(in.Title, "Draft: ")
		}
		if in.StateEvent == "close" && c.State == "opened" { // a merged one stays merged
			c.State, c.Closed, c.ClosedBy = "closed", now, me
		}
		c.Updated = now
		send(w, s.change(c, true))
		return
	} else if m == nil || m[1] != "issues" {
		s.lost(w, r)
		return
	}
	n, _ := strconv.Atoi(m[2])
	i := s.Issues[n]
	switch {
	case r.Method == http.MethodPost && m[2] == "":
		for n = 1; s.Issues[n] != nil; n++ {
		}
		i = &Issue{IID: n, Author: me, Title: in.Title, Body: strings.TrimSuffix(in.Description, "\n"), State: "opened", Created: now, Updated: now}
		s.Issues[n] = i
		w.WriteHeader(http.StatusCreated)
		send(w, s.issue(i))
	case i == nil:
		fail(w, http.StatusNotFound, "404 Not found")
	case r.Method == http.MethodPost && m[3] == "notes":
		i.Notes = append(i.Notes, Note{ID: int64(1000*n + len(i.Notes) + 1), Author: me, Body: strings.TrimSuffix(in.Body, "\n"), Created: now, Updated: now})
		w.WriteHeader(http.StatusCreated)
		send(w, s.note(i.Notes[len(i.Notes)-1], "Issue", i))
	case r.Method == http.MethodPut && m[3] == "" && in.Title == "" && in.Description == "":
		for _, l := range strings.FieldsFunc(in.RemoveLabels, func(c rune) bool { return c == ',' }) {
			i.Labels = slices.DeleteFunc(i.Labels, func(have string) bool { return have == l })
			i.Marks = append(i.Marks, Event{User: me, What: "remove", Label: l, Created: now})
		}
		for _, l := range strings.FieldsFunc(in.AddLabels, func(c rune) bool { return c == ',' }) {
			i.Labels = append(i.Labels, l)
			i.Marks = append(i.Marks, Event{User: me, What: "add", Label: l, Created: now})
		}
		if in.StateEvent == "close" {
			i.State, i.Closed, i.ClosedBy = "closed", now, me
			i.States = append(i.States, Event{User: me, What: "closed", Created: now})
			i.Notes = append(i.Notes, Note{ID: int64(1000*n + len(i.Notes) + 1), Author: me, Body: "closed", System: true, Created: now, Updated: now})
		}
		i.Updated = now
		send(w, s.issue(i))
	default:
		s.lost(w, r)
	}
}

func (s *Server) lost(w http.ResponseWriter, r *http.Request) {
	s.Unknown = append(s.Unknown, r.Method+" "+r.URL.Path)
	fail(w, http.StatusNotFound, "404 Not Found")
}

func fail(w http.ResponseWriter, status int, why string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(obj{"message": why})
}

// body reads what was sent; without it the answer is a refusal.
func body(w http.ResponseWriter, r *http.Request, into any) bool {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "400 Bad request")
	}
	return err == nil
}

func send(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

// page sends one page of a list, with the headers that say whether there is another.
func page(w http.ResponseWriter, r *http.Request, list []any) {
	n, size := 1, 20
	if v, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil {
		n = max(v, 1)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil {
		size = min(max(v, 1), 100)
	}
	from := min((n-1)*size, len(list))
	to := min(from+size, len(list))
	h := w.Header()
	h.Set("X-Page", strconv.Itoa(n))
	h.Set("X-Per-Page", strconv.Itoa(size))
	h.Set("X-Total", strconv.Itoa(len(list)))
	if h.Set("X-Next-Page", ""); to < len(list) {
		h.Set("X-Next-Page", strconv.Itoa(n+1))
	}
	send(w, append([]any{}, list[from:to]...))
}

func (s *Server) account(w http.ResponseWriter, r *http.Request, me int64, rest string) {
	id := me
	switch {
	case rest == "s":
		var out []any
		for _, u := range s.Users {
			if q := r.URL.Query().Get("search"); q != "" && u.Email != "" && !u.Private && strings.EqualFold(u.Email, q) {
				b := s.basic(u.ID).(obj)
				b["public_email"] = u.Email
				out = append(out, b)
			}
		}
		page(w, r, out)
		return
	case strings.HasPrefix(rest, "s/"):
		id, _ = strconv.ParseInt(rest[2:], 10, 64)
		s.Lookups[id]++
	case rest != "":
		s.lost(w, r)
		return
	}
	u := s.user(id)
	if u == nil {
		fail(w, http.StatusNotFound, "404 User Not Found")
		return
	} else if u.Unread {
		fail(w, http.StatusInternalServerError, "500 Internal Server Error")
		return
	}
	out := s.basic(id).(obj)
	out["created_at"], out["public_email"] = "2029-01-01T00:00:00.000Z", u.Email
	if rest == "" {
		out["email"] = u.Email
	}
	if u.Private {
		out["public_email"] = ""
	}
	if out["bot"] = u.Bot; u.Mute {
		delete(out, "bot")
	}
	send(w, out)
}

func (s *Server) project(w http.ResponseWriter, r *http.Request, rest string) {
	q := r.URL.Query()
	if m := item.FindStringSubmatch(rest); m != nil {
		n, _ := strconv.Atoi(m[2])
		switch {
		case m[2] != "":
			s.item(w, r, m[1] == "merge_requests", n, m[3])
		case m[1] == "issues":
			var out []any
			for _, k := range sorted(s.Issues) {
				i := s.Issues[k]
				if (q.Get("state") == "" || q.Get("state") == "all" || q.Get("state") == i.State) && (q.Get("labels") == "" || slices.Contains(i.Labels, q.Get("labels"))) {
					out = append(out, s.issue(i))
				}
			}
			page(w, r, out)
		default:
			page(w, r, s.changes(func(c *Change) bool {
				return (q.Get("state") == "" || q.Get("state") == "all" || q.Get("state") == c.State) && (q.Get("source_branch") == "" || q.Get("source_branch") == c.Source)
			}))
		}
		return
	}
	if id, ok := strings.CutPrefix(rest, "/members/all/"); ok {
		at := slices.IndexFunc(s.Users, func(u User) bool { return strconv.FormatInt(u.ID, 10) == id && u.Level > 0 })
		if at < 0 {
			fail(w, http.StatusNotFound, "404 Not found")
			return
		}
		send(w, obj{"id": s.Users[at].ID, "username": s.Users[at].Username, "access_level": s.Users[at].Level})
		return
	}
	sha, more, _ := strings.Cut(strings.TrimPrefix(rest, "/repository/commits/"), "/")
	c, known := s.Commits[sha]
	switch {
	case rest == "":
		out := obj{"id": projectID, "name": "app", "path_with_namespace": s.Project, "default_branch": s.DefaultBranch, "visibility": "private",
			"web_url": s.URL + "/" + s.Project, "merge_method": "merge", "squash_option": "default_off"}
		maps.Copy(out, s.Settings)
		send(w, out)
	case rest == "/labels":
		var out []any
		for i, name := range s.Labels {
			out = append(out, obj{"id": i + 1, "name": name, "color": "#000000", "description": ""})
		}
		page(w, r, out)
	case rest == "/approvals" && s.ResetOnPush:
		send(w, obj{"reset_approvals_on_push": true, "approvals_before_merge": 0})
	case rest == "/approvals":
		fail(w, http.StatusNotFound, "404 Not Found")
	case strings.HasPrefix(rest, "/repository/commits/") && !known:
		fail(w, http.StatusNotFound, "404 Commit Not Found")
	case strings.HasPrefix(rest, "/repository/commits/") && more == "":
		send(w, s.commit(c))
	case strings.HasPrefix(rest, "/repository/commits/") && more == "merge_requests":
		page(w, r, s.changes(func(c *Change) bool { return c.Merge == sha || c.Squash == sha || slices.Contains(c.Commits, sha) }))
	default:
		s.lost(w, r)
	}
}

func (s *Server) item(w http.ResponseWriter, r *http.Request, change bool, n int, more string) {
	i, c, kind := s.Issues[n], s.Changes[n], "Issue"
	if change {
		kind = "MergeRequest"
		if i = nil; c != nil {
			i = &c.Issue
		}
	}
	if i == nil {
		fail(w, http.StatusNotFound, "404 Not found")
		return
	}
	var list []any
	switch {
	case more == "" && change:
		send(w, s.change(c, true))
		return
	case more == "":
		send(w, s.issue(i))
		return
	case more == "notes":
		for _, x := range i.Notes {
			list = append(list, s.note(x, kind, i))
		}
		if r.URL.Query().Get("sort") != "asc" { // GitLab's own order
			slices.Reverse(list)
		}
	case more == "resource_label_events":
		for k, e := range i.Marks {
			var label any // null once the label is deleted
			if e.Label != "" {
				label = obj{"id": 1, "name": e.Label, "color": "#000000", "description": ""}
			}
			list = append(list, obj{"id": k + 1, "user": s.basic(e.User), "created_at": stamp(e.Created), "resource_type": kind, "resource_id": 9000 + n, "label": label, "action": e.What})
		}
	case more == "resource_state_events" && !change:
		for k, e := range i.States {
			list = append(list, obj{"id": k + 1, "user": s.basic(e.User), "created_at": stamp(e.Created), "resource_type": kind, "resource_id": 8000 + n, "source_commit": text(e.ByMergeCommit), "state": e.What})
		}
	case more == "closed_by" && !change:
		list = s.changes(func(c *Change) bool { return slices.Contains(i.ClosingChanges, c.IID) })
	case more == "commits" && change:
		for _, sha := range c.Commits {
			list = append(list, s.commit(s.Commits[sha]))
		}
	case more == "closes_issues" && change:
		for _, iid := range c.Closes { // GitLab says nothing about those that it leaves out
			if s.Issues[iid] != nil {
				list = append(list, s.issue(s.Issues[iid]))
			}
		}
	case more == "versions" && change:
		head := c.SHA
		if c.Lag {
			head = "the head before " + c.SHA
		}
		list = append(list, obj{"id": 1, "head_commit_sha": head, "base_commit_sha": c.Base, "start_commit_sha": c.Base, "created_at": stamp(c.HeadSince), "merge_request_id": 9000 + n, "state": "collected"})
	case more == "diffs" && change:
		for _, f := range c.Files {
			list = append(list, obj{"old_path": f.Old, "new_path": f.New, "a_mode": "100644", "b_mode": "100644", "diff": f.Diff, "collapsed": false, "too_large": f.TooLarge,
				"new_file": f.Added, "renamed_file": f.Old != f.New, "deleted_file": f.Removed, "generated_file": nil})
		}
	case more == "raw_diffs" && change:
		w.Header().Set("Content-Type", "text/plain")
		for _, f := range c.Files {
			_, _ = fmt.Fprintf(w, "diff --git a/%s b/%s\n", f.Old, f.New)
			was, now := "a/"+f.Old, "b/"+f.New
			switch {
			case f.Added:
				was = "/dev/null"
				_, _ = io.WriteString(w, "new file mode 100644\n")
			case f.Removed:
				now = "/dev/null"
				_, _ = io.WriteString(w, "deleted file mode 100644\n")
			case f.Old != f.New:
				_, _ = fmt.Fprintf(w, "similarity index 100%%\nrename from %s\nrename to %s\n", f.Old, f.New)
			}
			if f.Diff == "" && f.Added {
				_, _ = fmt.Fprintf(w, "index %040d..e69de29bb2d1d6434b8b29ae775ad8c2e48c5391\n", 0)
			}
			if f.Diff != "" {
				_, _ = fmt.Fprintf(w, "--- %s\n+++ %s\n%s", was, now, f.Diff)
			}
		}
		return
	case more == "approvals" && change:
		by := []any{}
		for _, a := range c.Approved {
			one := obj{"user": s.basic(a.By)}
			if !a.At.IsZero() {
				one["approved_at"] = stamp(a.At)
			}
			by = append(by, one)
		}
		send(w, obj{"id": 9000 + n, "iid": n, "project_id": projectID, "title": c.Title, "state": c.State, "approved": true, "approvals_required": 0, "approvals_left": 0, "approved_by": by})
		return
	default:
		s.lost(w, r)
		return
	}
	page(w, r, list)
}

var inGraph = regexp.MustCompile(`\{(issue|mergeRequest)\(iid:`)

// graph answers the one GraphQL question that the desk tools ask: when the text and the comments of an
// item were written and changed. Here, and not in REST, an author comes with the bot flag.
func (s *Server) graph(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query     string
		Variables struct{ Path, IID string }
	}
	if !body(w, r, &in) {
		return
	}
	m := inGraph.FindStringSubmatch(in.Query)
	path, err := url.PathUnescape(in.Variables.Path)
	if m == nil || err != nil {
		s.lost(w, r)
		return
	}
	n, _ := strconv.Atoi(in.Variables.IID)
	i := s.Issues[n]
	if m[1] == "mergeRequest" {
		if i = nil; s.Changes[n] != nil {
			i = &s.Changes[n].Issue
		}
	}
	if path != s.Project {
		send(w, obj{"data": obj{"project": nil}})
		return
	} else if i == nil {
		send(w, obj{"data": obj{"project": obj{m[1]: nil}}})
		return
	}
	said, did := []any{}, []any{}
	for _, x := range i.Notes {
		if x.System {
			did = append(did, obj{"body": x.Body, "createdAt": stamp(x.Created)})
			continue
		}
		e := obj{"createdAt": stamp(x.Created), "lastEditedAt": nil, "author": nil}
		if !x.Updated.Equal(x.Created) {
			e["lastEditedAt"] = stamp(x.Updated)
		}
		if u := s.user(x.Author); u != nil {
			e["author"] = obj{"id": "gid://gitlab/User/" + strconv.FormatInt(u.ID, 10), "username": u.Username, "bot": u.Bot}
		}
		said = append(said, e)
	}
	send(w, obj{"data": obj{"project": obj{m[1]: obj{
		"comments": obj{"pageInfo": obj{"hasNextPage": false}, "nodes": said},
		"activity": obj{"pageInfo": obj{"hasPreviousPage": false}, "nodes": did}}}}})
}
