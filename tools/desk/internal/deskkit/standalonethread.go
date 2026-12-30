package deskkit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// standaloneThreadMaxPages bounds the GitHub review-thread listing: 10 pages of 100
// threads. A change with more is listed in part and reported incomplete.
const standaloneThreadMaxPages = 10

// standaloneThreadMaxNotes is how many comments one GitHub thread read returns. A thread
// with more is reported incomplete.
const standaloneThreadMaxNotes = 100

// StandaloneThreadNote is one visible comment in a review thread.
type StandaloneThreadNote struct {
	// ID is the comment's numeric forge id: the REST id on GitHub, the note id on GitLab.
	ID       int64  `json:"id"`
	AuthorID int64  `json:"authorId"` // zero for a deleted account
	Body     string `json:"body"`
	// CreatedAt is RFC 3339 as the forge reports it; empty when it reported none.
	CreatedAt string `json:"createdAt"`
}

// StandaloneReviewThread is one review thread on a change's diff. GitLab system notes
// and internal notes are left out, and so are GitHub comments still pending in an
// unsubmitted review.
type StandaloneReviewThread struct {
	// ID is the GitHub review-thread node id or the GitLab discussion id.
	ID       string `json:"id"`
	Resolved bool   `json:"resolved"`
	// Outdated is GitHub's flag for a thread whose line the change has since moved
	// past. GitLab reports no such flag, so it is always false there.
	Outdated bool   `json:"outdated"`
	Path     string `json:"path"`
	Line     int    `json:"line"` // zero when the forge reported no line
	// First is the comment that opened the thread; its author owns the thread.
	First   StandaloneThreadNote   `json:"first"`
	Replies []StandaloneThreadNote `json:"replies"`
	// Complete is false when the thread has more comments than the library reads.
	Complete bool `json:"complete"`
}

// StandaloneReviewThreads is the result of ReviewThreads.
type StandaloneReviewThreads struct {
	// Complete is false when the change has more threads than the library reads or a
	// thread is incomplete. An incomplete listing is never evidence that a thread is
	// absent.
	Complete bool                     `json:"complete"`
	Threads  []StandaloneReviewThread `json:"threads"`
}

// StandaloneThreadReply is the input to ReplyToThread.
type StandaloneThreadReply struct {
	Number   int
	Head     string
	ThreadID string
	// AuthorID is the forge account id the credential publishes as. The thread's first
	// comment must be by it. GitHub needs it; on GitLab it is optional and, when given,
	// must match GET /user.
	AuthorID      int64
	Body          string
	MaxVisibility string // operator-authorized private, internal or public
	// AlreadyPosted records a prior success under
	// ThreadReplyKey(Number, ThreadID, Head, Body). The caller serializes the lookup and
	// records successful writes.
	AlreadyPosted       bool
	HumanLogins         []string
	PrivateRepositories []string
	WithheldIdentifiers []string
}

// StandaloneThreadResolve is the input to ResolveThread.
type StandaloneThreadResolve struct {
	Number   int
	Head     string
	ThreadID string
	// AuthorID is as for StandaloneThreadReply.
	AuthorID      int64
	MaxVisibility string // operator-authorized private, internal or public
	// SeenReplies are the ids of the thread's replies the caller read before deciding to
	// resolve. A visible reply by anyone else that is not in the list refuses the resolve.
	SeenReplies []int64
}

// ResolveThread outcomes. Each one says whether the thread may have changed.
const (
	// ResolveDone: the forge confirmed the thread resolved.
	ResolveDone = "resolved"
	// ResolveAlready: the thread was already resolved; nothing was sent.
	ResolveAlready = "already-resolved"
	// ResolveRefused: the library or the forge refused; the thread is unchanged.
	ResolveRefused = "refused"
	// ResolveNotSent: a read failed before the resolve was sent; the thread is unchanged.
	ResolveNotSent = "failed-before-send"
	// ResolveAmbiguous: the resolve was sent and not confirmed; it may have landed.
	ResolveAmbiguous = "ambiguous"
)

var (
	standaloneThreadIDPattern = regexp.MustCompile(`^[A-Za-z0-9_=-]{1,128}$`)
	threadReplyMarkerPattern  = regexp.MustCompile(`<!-- assay:thread-reply key=[a-f0-9]{24} head=[a-f0-9]{40,64} -->`)
)

// ThreadReplyKey is the receipt key for one reply in one thread at a head. The library
// writes it into a hidden marker at the end of the posted body.
func ThreadReplyKey(number int, threadID, head, body string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{"assay-thread-reply-v1", strconv.Itoa(number), threadID, head, body}, "\x00")))
	return hex.EncodeToString(sum[:12])
}

func threadReplyMarker(head, key string) string {
	return fmt.Sprintf("<!-- assay:thread-reply key=%s head=%s -->", key, head)
}

// ReviewThreads lists the change's review threads. The change must be open at head
// both before and after the read, so the listing belongs to that head.
func (c *StandaloneChanges) ReviewThreads(number int, head string) (StandaloneReviewThreads, error) {
	if !standaloneSHAPattern.MatchString(head) {
		return StandaloneReviewThreads{}, errors.New("a full reviewed head is required to list review threads")
	}
	if err := c.changeAtHead(number, head); err != nil {
		return StandaloneReviewThreads{}, err
	}
	var out StandaloneReviewThreads
	var err error
	switch f := c.forge.(type) {
	case *GitHubForge:
		out, err = f.listReviewThreads(c.repo, number)
	case *GitLabForge:
		out, err = f.listReviewThreads(c.repo, number)
	default:
		return StandaloneReviewThreads{}, errors.New("forge cannot list review threads")
	}
	if err != nil {
		return StandaloneReviewThreads{}, standaloneOperationError("list review threads", err)
	}
	if err := c.changeAtHead(number, head); err != nil {
		return StandaloneReviewThreads{}, err
	}
	return out, nil
}

// ReplyToThread posts a reply in a review thread whose first comment the publishing
// account wrote. Before the write it checks, in order: the input is well formed, the live
// repository visibility is inside MaxVisibility, the body passes the publication scans,
// the change is open at Head, and a fresh read of the thread shows it on this change and
// opened by the publishing account. A receipt the caller holds, or a reply by the same
// account carrying the same hidden marker, is reported already present and not written
// again. The outcome is recorded through the audit sink when one is set.
func (c *StandaloneChanges) ReplyToThread(in StandaloneThreadReply) error {
	key := ThreadReplyKey(in.Number, in.ThreadID, in.Head, in.Body)
	body := in.Body + "\n\n" + threadReplyMarker(in.Head, key)
	audit := StandaloneAuditRecord{Operation: AuditOpThreadReply, Number: in.Number, Head: in.Head, Key: key, Thread: in.ThreadID}
	refuse := c.singleRefusal(audit)
	return c.publishToChange(standaloneChangeWrite{
		number: in.Number, head: in.Head, maxVisibility: in.MaxVisibility,
		validate: func() error {
			if err := c.validateThreadInput(in.ThreadID, in.AuthorID); err != nil {
				return err
			}
			if strings.TrimSpace(in.Body) == "" || len(body) > OutboundBodyMaxBytes {
				return fmt.Errorf("reply body must contain between 1 and %d bytes of text",
					OutboundBodyMaxBytes-len(body)+len(in.Body))
			}
			if threadReplyMarkerPattern.MatchString(in.Body) {
				return errors.New("reply body must not carry a thread-reply marker")
			}
			return nil
		},
		scan: func(configured Visibility) error {
			policy := StandalonePublication{HumanLogins: in.HumanLogins, PrivateRepositories: in.PrivateRepositories,
				WithheldIdentifiers: in.WithheldIdentifiers}
			return c.checkComment(in.Number, in.Body, policy, configured)
		},
		refused: refuse,
		write: func() error {
			fail := func(err error, forgeID int64) error {
				audit.Result, audit.Reason, audit.ForgeID = AuditFailed, auditReason(err), forgeID
				c.record(audit)
				return err
			}
			author, thread, err := c.ownedThread(in.Number, in.ThreadID, in.AuthorID)
			if err != nil {
				if threadRefusal(err) {
					refuse(err)
					return err
				}
				return fail(err, 0)
			}
			marker := threadReplyMarker(in.Head, key)
			if in.AlreadyPosted {
				audit.Result, audit.Reason = AuditPresent, "receipt held by the caller"
				c.record(audit)
				return nil
			}
			for _, reply := range thread.Replies {
				if reply.AuthorID == author && reply.ID > 0 && strings.Contains(reply.Body, marker) {
					audit.Result, audit.ForgeID, audit.Reason = AuditPresent, reply.ID, "marker found in the thread"
					c.record(audit)
					return nil
				}
			}
			if !thread.Complete {
				err := Refused("thread has more comments than the library reads")
				refuse(err)
				return err
			}
			var id int64
			switch f := c.forge.(type) {
			case *GitHubForge:
				id, err = f.replyToReviewComment(c.repo, in.Number, thread.First.ID, author, body)
			case *GitLabForge:
				id, err = f.replyToDiscussion(c.repo, in.Number, in.ThreadID, author, body)
			default:
				err = errors.New("forge cannot reply to review threads")
			}
			if err != nil {
				return fail(standaloneOperationError("post thread reply", err), id)
			}
			audit.Result, audit.ForgeID = AuditPosted, id
			c.record(audit)
			return nil
		},
	})
}

// ResolveThread resolves a review thread whose first comment the publishing account
// wrote. It runs the same checks as ReplyToThread, without a body, and then re-reads the
// thread immediately before resolving: a visible reply by anyone else that is not in
// SeenReplies refuses the resolve. GitLab internal notes are not read, so a late internal
// reply does not refuse it. On GitHub the ownership check compares the opener with the
// caller's AuthorID, which the library cannot confirm is the credential's own account,
// and the resolve's actor is not checked afterwards: the guard is only as good as
// AuthorID. The returned outcome is one of the Resolve* values; the error is
// nil only for ResolveDone and ResolveAlready. The outcome is recorded through the audit
// sink when one is set.
func (c *StandaloneChanges) ResolveThread(in StandaloneThreadResolve) (string, error) {
	audit := StandaloneAuditRecord{Operation: AuditOpThreadResolve, Number: in.Number, Head: in.Head, Thread: in.ThreadID}
	refuse := func(err error) (string, error) {
		audit.Result, audit.Reason = AuditRefused, auditReason(err)
		c.record(audit)
		return ResolveRefused, err
	}
	fail := func(outcome string, err error) (string, error) {
		audit.Result, audit.Reason = AuditFailed, outcome+": "+auditReason(err)
		c.record(audit)
		return outcome, err
	}
	var outcome string
	err := c.guardChange(standaloneChangeWrite{
		number: in.Number, head: in.Head, maxVisibility: in.MaxVisibility,
		validate: func() error { return c.validateThreadInput(in.ThreadID, in.AuthorID) },
	})
	if err != nil {
		if readFailure(err) {
			return fail(ResolveNotSent, err)
		}
		return refuse(err)
	}
	author, thread, err := c.ownedThread(in.Number, in.ThreadID, in.AuthorID)
	if err != nil {
		if threadRefusal(err) {
			return refuse(err)
		}
		return fail(ResolveNotSent, err)
	}
	if thread.Resolved {
		audit.Result, audit.Reason = AuditPresent, "thread already resolved"
		c.record(audit)
		return ResolveAlready, nil
	}
	if !thread.Complete {
		return refuse(Refused("thread has more comments than the library reads"))
	}
	for _, reply := range thread.Replies {
		if reply.AuthorID != author && !slices.Contains(in.SeenReplies, reply.ID) {
			return refuse(Refused("someone else replied to the thread since it was read"))
		}
	}
	switch f := c.forge.(type) {
	case *GitHubForge:
		outcome, err = f.resolveReviewThread(c.repo, in.ThreadID)
	case *GitLabForge:
		outcome, err = f.resolveDiscussion(c.repo, in.Number, in.ThreadID)
	default:
		return refuse(errors.New("forge cannot resolve review threads"))
	}
	switch outcome {
	case ResolveDone:
		audit.Result = AuditPosted
		c.record(audit)
		return ResolveDone, nil
	case ResolveRefused:
		return refuse(err)
	default:
		return fail(outcome, err)
	}
}

func (c *StandaloneChanges) validateThreadInput(threadID string, authorID int64) error {
	if !standaloneThreadIDPattern.MatchString(threadID) {
		return errors.New("thread id is malformed")
	}
	if _, github := c.forge.(*GitHubForge); github && authorID < 1 {
		return errors.New("review threads on GitHub need the publishing account id")
	}
	if authorID < 0 {
		return errors.New("publishing account id must be positive")
	}
	return nil
}

// threadOwnership marks a refusal ownedThread decides from a successful read.
type threadOwnership struct{ text string }

func (e *threadOwnership) Error() string { return e.text }

func threadRefusal(err error) bool {
	var own *threadOwnership
	var desk *DeskError
	return errors.As(err, &own) || (errors.As(err, &desk) && desk.Code == ExitRefused)
}

func readFailure(err error) bool {
	var read *standaloneReadFailure
	return errors.As(err, &read)
}

// ownedThread resolves the publishing account and reads the thread fresh. It refuses a
// thread that is not on this change or was opened by another account.
func (c *StandaloneChanges) ownedThread(number int, threadID string, authorID int64) (int64, StandaloneReviewThread, error) {
	author := authorID
	var thread *StandaloneReviewThread
	var err error
	switch f := c.forge.(type) {
	case *GitHubForge:
		thread, err = f.reviewThread(c.repo, number, threadID)
	case *GitLabForge:
		self, uerr := f.currentUserID()
		if uerr != nil {
			return 0, StandaloneReviewThread{}, standaloneOperationError("read publishing account", uerr)
		}
		if author != 0 && author != self {
			return 0, StandaloneReviewThread{}, &threadOwnership{"publishing account id does not match the credential's account"}
		}
		author = self
		thread, err = f.reviewDiscussion(c.repo, number, threadID)
	default:
		return 0, StandaloneReviewThread{}, errors.New("forge cannot read review threads")
	}
	if err != nil {
		if threadRefusal(err) {
			return 0, StandaloneReviewThread{}, err
		}
		if forgeAPIStatus(err) == http.StatusNotFound {
			return 0, StandaloneReviewThread{}, &threadOwnership{"thread is not a review thread on this change"}
		}
		return 0, StandaloneReviewThread{}, standaloneOperationError("read review thread", err)
	}
	if thread == nil {
		return 0, StandaloneReviewThread{}, &threadOwnership{"thread is not a review thread on this change"}
	}
	if thread.First.ID < 1 {
		return 0, StandaloneReviewThread{}, &threadOwnership{"forge returned a thread without its first comment's id"}
	}
	if thread.First.AuthorID != author {
		return 0, StandaloneReviewThread{}, &threadOwnership{"thread was opened by another account"}
	}
	return author, *thread, nil
}

// resolveOutcome classifies a resolve request that was sent. A forge answer with a
// client-error status is a refusal that changed nothing; anything else may have landed.
func resolveOutcome(err error) string {
	if status := forgeAPIStatus(err); status >= 400 && status < 500 {
		return ResolveRefused
	}
	return ResolveAmbiguous
}

// --- GitHub ---

const ghThreadFields = `id isResolved isOutdated path line originalLine ` +
	`pullRequest{number repository{nameWithOwner}} ` +
	`comments(first:100){pageInfo{hasNextPage} nodes{databaseId body createdAt state author{__typename ...on User{databaseId} ...on Bot{databaseId}}}}`

const ghThreadListQuery = `query($owner:String!,$name:String!,$number:Int!,$after:String){repository(owner:$owner,name:$name){` +
	`pullRequest(number:$number){number reviewThreads(first:100,after:$after){pageInfo{hasNextPage endCursor} nodes{` +
	ghThreadFields + `}}}}}`

const ghThreadNodeQuery = `query($id:ID!){node(id:$id){__typename ...on PullRequestReviewThread{` + ghThreadFields + `}}}`

const ghResolveThreadMutation = `mutation($id:ID!){resolveReviewThread(input:{threadId:$id}){thread{id isResolved}}}`

type ghGraphQLError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type ghThreadWire struct {
	Typename     string `json:"__typename"`
	ID           string `json:"id"`
	IsResolved   bool   `json:"isResolved"`
	IsOutdated   bool   `json:"isOutdated"`
	Path         string `json:"path"`
	Line         *int   `json:"line"`
	OriginalLine *int   `json:"originalLine"`
	PullRequest  *struct {
		Number     int `json:"number"`
		Repository struct {
			NameWithOwner string `json:"nameWithOwner"`
		} `json:"repository"`
	} `json:"pullRequest"`
	Comments *struct {
		PageInfo struct {
			HasNextPage bool `json:"hasNextPage"`
		} `json:"pageInfo"`
		Nodes []struct {
			DatabaseID int64     `json:"databaseId"`
			Body       string    `json:"body"`
			CreatedAt  string    `json:"createdAt"`
			State      string    `json:"state"`
			Author     *gqlActor `json:"author"`
		} `json:"nodes"`
	} `json:"comments"`
}

// thread maps the wire thread, or returns nil when it holds no visible comment or does
// not belong to the change.
func (w *ghThreadWire) thread(repo ForgeRepo, number int) *StandaloneReviewThread {
	if w == nil || w.ID == "" || w.Comments == nil || w.PullRequest == nil || w.PullRequest.Number != number ||
		!strings.EqualFold(w.PullRequest.Repository.NameWithOwner, repo.Slug()) {
		return nil
	}
	t := StandaloneReviewThread{ID: w.ID, Resolved: w.IsResolved, Outdated: w.IsOutdated, Path: w.Path,
		Complete: !w.Comments.PageInfo.HasNextPage && len(w.Comments.Nodes) <= standaloneThreadMaxNotes}
	switch {
	case w.Line != nil:
		t.Line = *w.Line
	case w.OriginalLine != nil:
		t.Line = *w.OriginalLine
	}
	var notes []StandaloneThreadNote
	for _, n := range w.Comments.Nodes {
		if n.State == "PENDING" {
			continue
		}
		note := StandaloneThreadNote{ID: n.DatabaseID, Body: n.Body, CreatedAt: n.CreatedAt}
		if n.Author != nil {
			note.AuthorID = n.Author.DatabaseID
		}
		notes = append(notes, note)
	}
	if len(notes) == 0 {
		return nil
	}
	t.First, t.Replies = notes[0], append([]StandaloneThreadNote{}, notes[1:]...)
	return &t
}

func ghGraphQLFailure(errs []ghGraphQLError) error {
	if len(errs) == 0 {
		return nil
	}
	status := http.StatusBadGateway
	for _, e := range errs {
		switch e.Type {
		case "FORBIDDEN", "INSUFFICIENT_SCOPES":
			status = http.StatusForbidden
		case "NOT_FOUND":
			status = http.StatusNotFound
		case "UNPROCESSABLE":
			status = http.StatusUnprocessableEntity
		}
	}
	return Unverifiable("forge answered the GraphQL request with errors",
		&ForgeAPIError{Status: status, Method: http.MethodPost, Path: "/graphql"})
}

func (g *GitHubForge) listReviewThreads(repo ForgeRepo, number int) (StandaloneReviewThreads, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return StandaloneReviewThreads{}, Refused("review threads are outside the admitted repository")
	}
	out := StandaloneReviewThreads{Complete: true, Threads: []StandaloneReviewThread{}}
	var after any
	for page := 1; ; page++ {
		var wire struct {
			Data struct {
				Repository *struct {
					PullRequest *struct {
						Number        int `json:"number"`
						ReviewThreads *struct {
							PageInfo struct {
								HasNextPage bool   `json:"hasNextPage"`
								EndCursor   string `json:"endCursor"`
							} `json:"pageInfo"`
							Nodes []*ghThreadWire `json:"nodes"`
						} `json:"reviewThreads"`
					} `json:"pullRequest"`
				} `json:"repository"`
			} `json:"data"`
			Errors []ghGraphQLError `json:"errors"`
		}
		vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number, "after": after}
		if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghThreadListQuery, "variables": vars}, &wire); err != nil {
			return StandaloneReviewThreads{}, err
		}
		if err := ghGraphQLFailure(wire.Errors); err != nil {
			return StandaloneReviewThreads{}, err
		}
		r := wire.Data.Repository
		if r == nil || r.PullRequest == nil || r.PullRequest.Number != number || r.PullRequest.ReviewThreads == nil {
			return StandaloneReviewThreads{}, Unverifiable("forge returned a mismatched review-thread listing", nil)
		}
		threads := r.PullRequest.ReviewThreads
		for _, node := range threads.Nodes {
			t := node.thread(repo, number)
			if t == nil {
				continue
			}
			if !t.Complete {
				out.Complete = false
			}
			out.Threads = append(out.Threads, *t)
		}
		if !threads.PageInfo.HasNextPage {
			return out, nil
		}
		if page == standaloneThreadMaxPages || threads.PageInfo.EndCursor == "" {
			out.Complete = false
			return out, nil
		}
		after = threads.PageInfo.EndCursor
	}
}

// reviewThread reads one thread by node id. It returns nil when the id names no review
// thread on this change.
func (g *GitHubForge) reviewThread(repo ForgeRepo, number int, id string) (*StandaloneReviewThread, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return nil, Refused("review thread is outside the admitted repository")
	}
	var wire struct {
		Data struct {
			Node *ghThreadWire `json:"node"`
		} `json:"data"`
		Errors []ghGraphQLError `json:"errors"`
	}
	in := map[string]any{"query": ghThreadNodeQuery, "variables": map[string]any{"id": id}}
	if err := g.doJSON(http.MethodPost, "/graphql", in, &wire); err != nil {
		return nil, err
	}
	if err := ghGraphQLFailure(wire.Errors); err != nil {
		return nil, err
	}
	if wire.Data.Node == nil || wire.Data.Node.Typename != "PullRequestReviewThread" || wire.Data.Node.ID != id {
		return nil, nil
	}
	return wire.Data.Node.thread(repo, number), nil
}

// replyToReviewComment posts a reply to the thread's first comment and returns its id.
// The answer must show the publishing account replying to that comment.
func (g *GitHubForge) replyToReviewComment(repo ForgeRepo, number int, first, author int64, body string) (int64, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return 0, Refused("thread reply is outside the admitted repository")
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/comments/%d/replies", repo.Owner, repo.Name, number, first)
	var out struct {
		ID          int64 `json:"id"`
		InReplyToID int64 `json:"in_reply_to_id"`
		User        *struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := g.doJSON(http.MethodPost, path, map[string]any{"body": body}, &out); err != nil {
		return 0, err
	}
	if out.ID < 1 || out.User == nil || out.User.ID != author || out.InReplyToID != first {
		return max(out.ID, 0), Unverifiable("forge did not confirm the reply for this account and thread", nil)
	}
	return out.ID, nil
}

func (g *GitHubForge) resolveReviewThread(repo ForgeRepo, id string) (string, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return ResolveRefused, Refused("thread resolve is outside the admitted repository")
	}
	var wire struct {
		Data struct {
			ResolveReviewThread *struct {
				Thread *struct {
					ID         string `json:"id"`
					IsResolved bool   `json:"isResolved"`
				} `json:"thread"`
			} `json:"resolveReviewThread"`
		} `json:"data"`
		Errors []ghGraphQLError `json:"errors"`
	}
	in := map[string]any{"query": ghResolveThreadMutation, "variables": map[string]any{"id": id}}
	if err := g.doJSON(http.MethodPost, "/graphql", in, &wire); err != nil {
		return resolveOutcome(err), standaloneOperationError("resolve review thread", err)
	}
	if err := ghGraphQLFailure(wire.Errors); err != nil {
		return resolveOutcome(err), standaloneOperationError("resolve review thread", err)
	}
	r := wire.Data.ResolveReviewThread
	if r == nil || r.Thread == nil || r.Thread.ID != id || !r.Thread.IsResolved {
		return ResolveAmbiguous, errors.New("forge did not confirm the thread resolved")
	}
	return ResolveDone, nil
}

// --- GitLab ---

// gitlabReviewThread maps a discussion, or returns nil when it is not a resolvable diff
// thread whose first note is visible. System and internal notes are left out.
func gitlabReviewThread(d *gitlab.Discussion) *StandaloneReviewThread {
	if d == nil || d.IndividualNote || len(d.Notes) == 0 {
		return nil
	}
	first := d.Notes[0]
	if first == nil || first.System || first.Internal || !first.Resolvable || first.Position == nil {
		return nil
	}
	t := StandaloneReviewThread{ID: d.ID, Resolved: first.Resolved, Path: first.Position.NewPath,
		Line: int(first.Position.NewLine), First: gitlabThreadNote(first), Replies: []StandaloneThreadNote{}, Complete: true}
	if t.Path == "" {
		t.Path = first.Position.OldPath
	}
	if t.Line == 0 {
		t.Line = int(first.Position.OldLine)
	}
	for _, n := range d.Notes[1:] {
		if n == nil || n.System || n.Internal {
			continue
		}
		t.Replies = append(t.Replies, gitlabThreadNote(n))
	}
	return &t
}

func gitlabThreadNote(n *gitlab.Note) StandaloneThreadNote {
	note := StandaloneThreadNote{ID: n.ID, AuthorID: n.Author.ID, Body: n.Body}
	if n.CreatedAt != nil {
		note.CreatedAt = n.CreatedAt.UTC().Format(time.RFC3339)
	}
	return note
}

func (g *GitLabForge) listReviewThreads(repo ForgeRepo, number int) (StandaloneReviewThreads, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return StandaloneReviewThreads{}, Refused("review threads are outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return StandaloneReviewThreads{}, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions", g.projectPath(repo), number)
	out := StandaloneReviewThreads{Complete: true, Threads: []StandaloneReviewThread{}}
	var read listRead
	for page := 1; page <= gitlabMaxNotePage; page++ {
		discs, resp, derr := cl.Discussions.ListMergeRequestDiscussions(repo.Slug(), int64(number),
			&gitlab.ListMergeRequestDiscussionsOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}})
		if derr != nil {
			return StandaloneReviewThreads{}, g.mapErr(http.MethodGet, path, derr)
		}
		for _, d := range discs {
			if t := gitlabReviewThread(d); t != nil {
				out.Threads = append(out.Threads, *t)
			}
		}
		if last, err := read.ends(resp, len(discs), gitlabPerPage); last || err != nil {
			out.Complete = last
			return out, nil
		}
	}
	out.Complete = false
	return out, nil
}

// reviewDiscussion reads one discussion of the merge request. It returns nil when the
// discussion is not a review thread.
func (g *GitLabForge) reviewDiscussion(repo ForgeRepo, number int, id string) (*StandaloneReviewThread, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return nil, Refused("review thread is outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions/%s", g.projectPath(repo), number, id)
	d, _, derr := cl.Discussions.GetMergeRequestDiscussion(repo.Slug(), int64(number), id)
	if derr != nil {
		return nil, g.mapErr(http.MethodGet, path, derr)
	}
	if d == nil || d.ID != id {
		return nil, nil
	}
	return gitlabReviewThread(d), nil
}

func (g *GitLabForge) replyToDiscussion(repo ForgeRepo, number int, id string, author int64, body string) (int64, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return 0, Refused("thread reply is outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return 0, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions/%s/notes", g.projectPath(repo), number, id)
	note, _, nerr := cl.Discussions.AddMergeRequestDiscussionNote(repo.Slug(), int64(number), id,
		&gitlab.AddMergeRequestDiscussionNoteOptions{Body: gitlab.Ptr(GitLabText(body))})
	if nerr != nil {
		return 0, g.mapErr(http.MethodPost, path, nerr)
	}
	if note == nil || note.ID < 1 || note.Author.ID != author {
		var id int64
		if note != nil {
			id = max(note.ID, 0)
		}
		return id, Unverifiable("forge did not confirm the reply for this account", nil)
	}
	return note.ID, nil
}

func (g *GitLabForge) resolveDiscussion(repo ForgeRepo, number int, id string) (string, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return ResolveRefused, Refused("thread resolve is outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return ResolveNotSent, standaloneOperationError("resolve review thread", err)
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions/%s", g.projectPath(repo), number, id)
	d, _, rerr := cl.Discussions.ResolveMergeRequestDiscussion(repo.Slug(), int64(number), id,
		&gitlab.ResolveMergeRequestDiscussionOptions{Resolved: gitlab.Ptr(true)})
	if rerr != nil {
		mapped := g.mapErr(http.MethodPut, path, rerr)
		return resolveOutcome(mapped), standaloneOperationError("resolve review thread", mapped)
	}
	if d == nil || d.ID != id || len(d.Notes) == 0 || d.Notes[0] == nil || !d.Notes[0].Resolved {
		return ResolveAmbiguous, errors.New("forge did not confirm the thread resolved")
	}
	return ResolveDone, nil
}
