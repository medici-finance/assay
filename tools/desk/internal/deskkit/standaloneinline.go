package deskkit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// StandaloneInlineMaxComments bounds one PublishReviewComments call.
const StandaloneInlineMaxComments = 50

// standaloneInlineMaxPages bounds the read of a change's existing inline comments: 30
// pages of 100. A change with more is refused rather than read in part, because a part
// read could miss an earlier copy and post a duplicate.
const standaloneInlineMaxPages = 30

// StandaloneInlineComment is one comment on a head-side line of a change's diff.
type StandaloneInlineComment struct {
	Path string
	// PreviousPath is the file's path before a rename. GitLab positions need it; when it
	// is empty the library takes it from the change's file list.
	PreviousPath string
	Line         int // line number in the file at the reviewed head
	Body         string
	// AlreadyPosted records the caller's receipt for this comment's key at this head
	// (InlineCommentKey). The caller serializes the lookup and records what was posted.
	AlreadyPosted bool
}

// StandaloneInlineReview is the input to PublishReviewComments.
type StandaloneInlineReview struct {
	Number        int
	Head          string
	MaxVisibility string // operator-authorized private, internal or public
	// AuthorID is the forge account id the credential publishes as. Only comments by it
	// count as already present. GitHub needs it, because an installation token cannot
	// read its own account; on GitLab it is optional and, when given, must match GET /user.
	AuthorID            int64
	HumanLogins         []string
	PrivateRepositories []string
	WithheldIdentifiers []string
	Comments            []StandaloneInlineComment
}

// StandaloneInlineOutcome is what happened to one comment, in input order.
type StandaloneInlineOutcome struct {
	Key  string `json:"key"`
	Path string `json:"path"`
	Line int    `json:"line"`
	// Result is AuditPosted, AuditPresent or AuditUnplaceable.
	Result string `json:"result"`
	// ForgeID names what holds the comment on the forge, and its kind depends on the
	// result and the forge. For AuditPresent it is the id of the existing inline comment
	// that carries the marker, and zero when only the caller's receipt matched. For
	// AuditPosted on GitHub it is the id of the review the comment went up in, which every
	// comment of one batch review shares; on GitLab it is the id of the comment's own
	// diff note. It is zero for AuditUnplaceable.
	ForgeID int64 `json:"forgeId,omitempty"`
}

// InlineCommentKey is the receipt key for one comment at a head: a digest of the head,
// both paths, the line and the body. The library writes it into a hidden marker at the
// end of the posted body.
func InlineCommentKey(head string, comment StandaloneInlineComment) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{"assay-inline-v1", head, comment.PreviousPath,
		comment.Path, strconv.Itoa(comment.Line), comment.Body}, "\x00")))
	return hex.EncodeToString(sum[:12])
}

func inlineMarker(head, key string) string {
	return fmt.Sprintf("<!-- assay:inline-comment key=%s head=%s -->", key, head)
}

var inlineMarkerPattern = regexp.MustCompile(`<!-- assay:inline-comment key=[a-f0-9]{24} head=[a-f0-9]{40,64} -->`)

// inlinePending is one comment the run still has to write.
type inlinePending struct {
	index    int
	comment  StandaloneInlineComment
	body     string // caller body plus marker
	position *gitlab.PositionOptions
}

// PublishReviewComments places comments on lines of a change's diff at the reviewed head.
// Every body passes PublishComment's visibility and content checks before the first
// write, and the change must still be open at the reviewed head before each write. A
// comment whose receipt the caller holds, or whose marker this identity already posted
// at this head, is reported already present and not written again. A line the forge
// cannot place is reported unplaceable without costing the other comments. Every
// outcome, and a refusal before any write, is recorded through the audit sink, which
// this operation requires.
//
// On an error the returned outcomes cover the comments settled before it; the rest have
// no outcome.
func (c *StandaloneChanges) PublishReviewComments(in StandaloneInlineReview) ([]StandaloneInlineOutcome, error) {
	keys := make([]string, len(in.Comments))
	bodies := make([]string, len(in.Comments))
	for i, comment := range in.Comments {
		keys[i] = InlineCommentKey(in.Head, comment)
		bodies[i] = comment.Body + "\n\n" + inlineMarker(in.Head, keys[i])
	}
	var outcomes []StandaloneInlineOutcome
	settle := func(i int, result string, forgeID int64, reason string) {
		comment := in.Comments[i]
		outcomes = append(outcomes, StandaloneInlineOutcome{Key: keys[i], Path: comment.Path, Line: comment.Line,
			Result: result, ForgeID: forgeID})
		c.record(StandaloneAuditRecord{Operation: AuditOpInlineComment, Number: in.Number, Head: in.Head,
			Result: result, Path: comment.Path, Line: comment.Line, Key: keys[i], ForgeID: forgeID, Reason: reason})
	}
	// fail records a comment that was not confirmed. forgeID is non-zero when the forge
	// answered a write with an id the library could not confirm, so the record names what
	// may have landed.
	fail := func(i int, forgeID int64, err error) {
		comment := in.Comments[i]
		c.record(StandaloneAuditRecord{Operation: AuditOpInlineComment, Number: in.Number, Head: in.Head,
			Result: AuditFailed, Path: comment.Path, Line: comment.Line, Key: keys[i], ForgeID: forgeID, Reason: auditReason(err)})
	}
	err := c.publishToChange(standaloneChangeWrite{
		number: in.Number, head: in.Head, maxVisibility: in.MaxVisibility,
		validate: func() error { return c.validateInline(in, keys, bodies) },
		scan: func(configured Visibility) error {
			policy := StandalonePublication{HumanLogins: in.HumanLogins, PrivateRepositories: in.PrivateRepositories,
				WithheldIdentifiers: in.WithheldIdentifiers}
			for i, comment := range in.Comments {
				if err := c.checkComment(in.Number, comment.Body, policy, configured); err != nil {
					return fmt.Errorf("inline comment %d: %w", i+1, err)
				}
			}
			return nil
		},
		refused: func(err error) {
			for i, comment := range in.Comments {
				if i >= StandaloneInlineMaxComments {
					break
				}
				c.record(StandaloneAuditRecord{Operation: AuditOpInlineComment, Number: in.Number, Head: in.Head,
					Result: AuditRefused, Path: comment.Path, Line: comment.Line, Key: keys[i], Reason: auditReason(err)})
			}
		},
		write: func() error {
			return c.writeInline(in, keys, bodies, settle, fail)
		},
	})
	return outcomes, err
}

func (c *StandaloneChanges) validateInline(in StandaloneInlineReview, keys, bodies []string) error {
	if c.audit == nil {
		return errors.New("inline comments need an audit sink")
	}
	if len(in.Comments) == 0 || len(in.Comments) > StandaloneInlineMaxComments {
		return fmt.Errorf("between 1 and %d inline comments are required", StandaloneInlineMaxComments)
	}
	if _, github := c.forge.(*GitHubForge); github && in.AuthorID < 1 {
		return errors.New("inline comments on GitHub need the publishing account id")
	}
	if in.AuthorID < 0 {
		return errors.New("publishing account id must be positive")
	}
	seen := make(map[string]bool, len(keys))
	for i, comment := range in.Comments {
		if !inlinePathValid(comment.Path) || (comment.PreviousPath != "" && !inlinePathValid(comment.PreviousPath)) {
			return fmt.Errorf("inline comment %d: path must be a relative file path", i+1)
		}
		if comment.Line < 1 {
			return fmt.Errorf("inline comment %d: line must be positive", i+1)
		}
		if strings.TrimSpace(comment.Body) == "" || len(bodies[i]) > OutboundBodyMaxBytes {
			return fmt.Errorf("inline comment %d: body must contain between 1 and %d bytes of text", i+1,
				OutboundBodyMaxBytes-len(bodies[i])+len(comment.Body))
		}
		if inlineMarkerPattern.MatchString(comment.Body) {
			return fmt.Errorf("inline comment %d: body must not carry an inline-comment marker", i+1)
		}
		if seen[keys[i]] {
			return fmt.Errorf("inline comment %d repeats an earlier comment", i+1)
		}
		seen[keys[i]] = true
	}
	return nil
}

func inlinePathValid(path string) bool {
	if path == "" || len(path) > 4096 || !utf8.ValidString(path) || strings.HasPrefix(path, "/") {
		return false
	}
	for _, r := range path {
		if unicode.IsControl(r) {
			return false
		}
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func (c *StandaloneChanges) writeInline(in StandaloneInlineReview, keys, bodies []string,
	settle func(int, string, int64, string), fail func(int, int64, error)) error {
	failAll := func(from int, err error) error {
		for i := from; i < len(in.Comments); i++ {
			fail(i, 0, err)
		}
		return err
	}
	author := in.AuthorID
	if gl, ok := c.forge.(*GitLabForge); ok {
		self, err := gl.currentUserID()
		if err != nil {
			return failAll(0, standaloneOperationError("read publishing account", err))
		}
		if author != 0 && author != self {
			return failAll(0, errors.New("publishing account id does not match the credential's account"))
		}
		author = self
	}
	present, err := c.existingInlineMarkers(in.Number, author)
	if err != nil {
		return failAll(0, err)
	}
	var positions map[int]*gitlab.PositionOptions
	var unplaceable map[int]string
	if gl, ok := c.forge.(*GitLabForge); ok {
		positions, unplaceable, err = c.gitlabPositions(gl, in)
		if err != nil {
			return failAll(0, err)
		}
	}
	var pending []inlinePending
	for i, comment := range in.Comments {
		switch {
		case comment.AlreadyPosted:
			settle(i, AuditPresent, 0, "receipt held by the caller")
		case present[inlineMarker(in.Head, keys[i])] != 0:
			settle(i, AuditPresent, present[inlineMarker(in.Head, keys[i])], "marker found on the change")
		case unplaceable[i] != "":
			settle(i, AuditUnplaceable, 0, unplaceable[i])
		default:
			pending = append(pending, inlinePending{index: i, comment: comment, body: bodies[i], position: positions[i]})
		}
	}
	if len(pending) == 0 {
		return nil
	}
	switch f := c.forge.(type) {
	case *GitHubForge:
		return c.writeGitHubInline(f, in, author, pending, settle, fail)
	case *GitLabForge:
		return c.writeGitLabInline(f, in, author, pending, settle, fail)
	default:
		return errors.New("forge cannot publish inline comments")
	}
}

// failPending records each pending comment failed. landed is the forge id of a write the
// forge answered but the library could not confirm; it goes on the records of the first
// covered comments, the ones that write carried.
func failPending(pending []inlinePending, fail func(int, int64, error), err error, landed int64, covered int) error {
	for n, p := range pending {
		var id int64
		if n < covered {
			id = landed
		}
		fail(p.index, id, err)
	}
	return err
}

// writeGitHubInline posts the pending comments as one review. GitHub takes or refuses a
// review whole, so when it refuses one as unprocessable each comment is posted again as a
// review of its own, and a comment refused on its own is the one it cannot place.
// GitHub accepts a commit_id the pull request has moved past, so the head check before
// each write is the only head binding.
func (c *StandaloneChanges) writeGitHubInline(f *GitHubForge, in StandaloneInlineReview, author int64,
	pending []inlinePending, settle func(int, string, int64, string), fail func(int, int64, error)) error {
	if err := c.changeAtHead(in.Number, in.Head); err != nil {
		return failPending(pending, fail, err, 0, 0)
	}
	id, err := f.postInlineReview(c.repo, in.Number, in.Head, author, pending)
	if err == nil {
		for _, p := range pending {
			settle(p.index, AuditPosted, id, "")
		}
		return nil
	}
	if !githubUnprocessable(err) {
		return failPending(pending, fail, standaloneOperationError("post inline review", err), id, len(pending))
	}
	for n, p := range pending {
		if err := c.changeAtHead(in.Number, in.Head); err != nil {
			return failPending(pending[n:], fail, err, 0, 0)
		}
		id, err := f.postInlineReview(c.repo, in.Number, in.Head, author, pending[n:n+1])
		switch {
		case err == nil:
			settle(p.index, AuditPosted, id, "")
		case githubUnprocessable(err):
			settle(p.index, AuditUnplaceable, 0, "forge refused the position (HTTP 422)")
		default:
			return failPending(pending[n:], fail, standaloneOperationError("post inline review", err), id, 1)
		}
	}
	return nil
}

func (c *StandaloneChanges) writeGitLabInline(f *GitLabForge, in StandaloneInlineReview, author int64,
	pending []inlinePending, settle func(int, string, int64, string), fail func(int, int64, error)) error {
	for n, p := range pending {
		if err := c.changeAtHead(in.Number, in.Head); err != nil {
			return failPending(pending[n:], fail, err, 0, 0)
		}
		id, err := f.postInlineDiscussion(c.repo, in.Number, author, p)
		switch {
		case err == nil:
			settle(p.index, AuditPosted, id, "")
		case gitlabUnprocessable(err):
			settle(p.index, AuditUnplaceable, 0, "forge refused the position")
		default:
			return failPending(pending[n:], fail, standaloneOperationError("post inline comment", err), id, 1)
		}
	}
	return nil
}

// githubUnprocessable reports GitHub refusing a review it could not process, HTTP 422.
// Any other status, a 400 included, is a request failure and stops the run.
func githubUnprocessable(err error) bool {
	return forgeAPIStatus(err) == http.StatusUnprocessableEntity
}

// gitlabUnprocessable reports GitLab refusing a diff position, HTTP 400 or 422.
func gitlabUnprocessable(err error) bool {
	status := forgeAPIStatus(err)
	return status == http.StatusUnprocessableEntity || status == http.StatusBadRequest
}

func forgeAPIStatus(err error) int {
	var api *ForgeAPIError
	if errors.As(err, &api) {
		return api.Status
	}
	return 0
}

// existingInlineMarkers maps each inline-comment marker found in a comment by author to
// that comment's forge id.
func (c *StandaloneChanges) existingInlineMarkers(number int, author int64) (map[string]int64, error) {
	var notes []inlineNote
	var err error
	switch f := c.forge.(type) {
	case *GitHubForge:
		notes, err = f.listInlineComments(c.repo, number)
	case *GitLabForge:
		notes, err = f.listInlineNotes(c.repo, number)
	default:
		return nil, errors.New("forge cannot list inline comments")
	}
	if err != nil {
		var refused *DeskError
		if errors.As(err, &refused) && refused.Code == ExitRefused {
			return nil, err
		}
		return nil, standaloneOperationError("list inline comments", err)
	}
	out := map[string]int64{}
	for _, note := range notes {
		if note.author != author || note.id < 1 {
			continue
		}
		for _, marker := range inlineMarkerPattern.FindAllString(note.body, -1) {
			if out[marker] == 0 {
				out[marker] = note.id
			}
		}
	}
	return out, nil
}

type inlineNote struct {
	id     int64
	author int64
	body   string
}

// --- GitHub ---

type ghInlineCommentWire struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	User *struct {
		ID int64 `json:"id"`
	} `json:"user"`
}

func (g *GitHubForge) listInlineComments(repo ForgeRepo, number int) ([]inlineNote, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return nil, Refused("inline comments are outside the admitted repository")
	}
	var out []inlineNote
	for page := 1; page <= standaloneInlineMaxPages; page++ {
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/comments?per_page=100&page=%d", repo.Owner, repo.Name, number, page)
		var rows []ghInlineCommentWire
		header, err := g.doJSONHeader(http.MethodGet, path, nil, &rows)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			note := inlineNote{id: row.ID, body: row.Body}
			if row.User != nil {
				note.author = row.User.ID
			}
			out = append(out, note)
		}
		if !goesOn(header, len(rows), 100) {
			return out, nil
		}
	}
	return nil, Refused("change has more inline comments than the library reads")
}

// postInlineReview posts one COMMENT review carrying the comments, on the head-side line,
// and returns the review id. The review body is a hidden marker, which renders empty.
// When the answer does not confirm the account and head, the error comes back with the
// id the forge gave, if any, because the review may have landed.
func (g *GitHubForge) postInlineReview(repo ForgeRepo, number int, head string, author int64, pending []inlinePending) (int64, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return 0, Refused("inline review is outside the admitted repository")
	}
	comments := make([]map[string]any, 0, len(pending))
	for _, p := range pending {
		comments = append(comments, map[string]any{"path": p.comment.Path, "line": p.comment.Line,
			"side": "RIGHT", "body": p.body})
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", repo.Owner, repo.Name, number)
	payload := map[string]any{"commit_id": head, "event": "COMMENT",
		"body": fmt.Sprintf("<!-- assay:inline-review head=%s -->", head), "comments": comments}
	var out struct {
		ID       int64  `json:"id"`
		CommitID string `json:"commit_id"`
		User     *struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := g.doJSON(http.MethodPost, path, payload, &out); err != nil {
		return 0, err
	}
	if out.ID < 1 || out.User == nil || out.User.ID != author || (out.CommitID != "" && out.CommitID != head) {
		return max(out.ID, 0), Unverifiable("forge did not confirm the review for this account and head", nil)
	}
	return out.ID, nil
}

// --- GitLab ---

func (g *GitLabForge) currentUserID() (int64, error) {
	cl, err := g.client()
	if err != nil {
		return 0, err
	}
	user, _, uerr := cl.Users.CurrentUser()
	if uerr != nil {
		return 0, g.mapErr(http.MethodGet, "/user", uerr)
	}
	if user == nil || user.ID < 1 {
		return 0, Unverifiable("forge did not report the publishing account", nil)
	}
	return user.ID, nil
}

func (g *GitLabForge) listInlineNotes(repo ForgeRepo, number int) ([]inlineNote, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return nil, Refused("inline comments are outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/notes", g.projectPath(repo), number)
	var out []inlineNote
	var read listRead
	for page := 1; page <= standaloneInlineMaxPages; page++ {
		notes, resp, nerr := cl.Notes.ListMergeRequestNotes(repo.Slug(), int64(number),
			&gitlab.ListMergeRequestNotesOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}})
		if nerr != nil {
			return nil, g.mapErr(http.MethodGet, path, nerr)
		}
		for _, note := range notes {
			if note != nil {
				out = append(out, inlineNote{id: note.ID, author: note.Author.ID, body: note.Body})
			}
		}
		if last, err := read.ends(resp, len(notes), gitlabPerPage); last || err != nil {
			return out, err
		}
	}
	return nil, Refused("change has more notes than the library reads")
}

// gitlabPositions builds each comment's text position from the merge request's diff refs
// and the changed files. GitLab wants new_line alone on an added line and new_line with
// old_line on an unchanged one, and old_path set to the path before a rename. A comment on
// a path the complete file list does not hold, or on a deleted file, cannot be placed.
func (c *StandaloneChanges) gitlabPositions(g *GitLabForge, in StandaloneInlineReview) (map[int]*gitlab.PositionOptions, map[int]string, error) {
	refs, err := g.mergeRequestDiffRefs(c.repo, in.Number)
	if err != nil {
		return nil, nil, standaloneOperationError("read merge request diff refs", err)
	}
	if refs.HeadSha != in.Head || !standaloneSHAPattern.MatchString(refs.BaseSha) || !standaloneSHAPattern.MatchString(refs.StartSha) {
		return nil, nil, errors.New("merge request diff refs do not match the reviewed head")
	}
	files, err := c.ChangedFiles(in.Number)
	if err != nil {
		return nil, nil, err
	}
	if files.HeadSHA != in.Head {
		return nil, nil, fmt.Errorf("reviewed head %s differs from current head %s", in.Head, files.HeadSHA)
	}
	byPath := make(map[string]StandaloneChangeFile, len(files.Files))
	for _, file := range files.Files {
		byPath[file.Filename] = file
	}
	positions := map[int]*gitlab.PositionOptions{}
	unplaceable := map[int]string{}
	for i, comment := range in.Comments {
		file, found := byPath[comment.Path]
		if !found && files.Complete {
			unplaceable[i] = "path is not in the change"
			continue
		}
		if found && file.Status == "removed" {
			unplaceable[i] = "file is deleted at the reviewed head"
			continue
		}
		oldPath := comment.PreviousPath
		if found && file.PreviousFilename != "" {
			oldPath = file.PreviousFilename
		}
		if oldPath == "" {
			oldPath = comment.Path
		}
		pos := &gitlab.PositionOptions{
			BaseSHA: gitlab.Ptr(refs.BaseSha), StartSHA: gitlab.Ptr(refs.StartSha), HeadSHA: gitlab.Ptr(refs.HeadSha),
			PositionType: gitlab.Ptr("text"), NewPath: gitlab.Ptr(comment.Path), OldPath: gitlab.Ptr(oldPath),
			NewLine: gitlab.Ptr(int64(comment.Line)),
		}
		if found && !file.PatchAbsent && file.Status != "added" {
			if old, added := gitlabOldLine(file.Patch, comment.Line); !added {
				pos.OldLine = gitlab.Ptr(int64(old))
			}
		}
		positions[i] = pos
	}
	return positions, unplaceable, nil
}

var gitlabHunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// gitlabOldLine maps a head-side line to the base-side line of the same text. added is
// true when the line was added by the change, which has no base-side line. A line outside
// every hunk is shifted by the lines the hunks before it added or removed.
func gitlabOldLine(patch string, line int) (old int, added bool) {
	delta := 0 // new line number minus old line number, outside hunks
	oldCur, newCur, inHunk := 0, 0, false
	for _, text := range strings.Split(patch, "\n") {
		if m := gitlabHunkHeader.FindStringSubmatch(text); m != nil {
			oldStart, _ := strconv.Atoi(m[1])
			newStart, _ := strconv.Atoi(m[2])
			if line < newStart {
				return line - delta, false
			}
			oldCur, newCur, inHunk = oldStart, newStart, true
			if oldStart == 0 {
				oldCur = 1
			}
			continue
		}
		if !inHunk || text == "" {
			continue
		}
		switch {
		case strings.HasPrefix(text, "+"):
			if newCur == line {
				return 0, true
			}
			newCur++
		case strings.HasPrefix(text, "-"):
			oldCur++
		case strings.HasPrefix(text, `\`):
		default:
			if newCur == line {
				return oldCur, false
			}
			oldCur++
			newCur++
		}
		delta = newCur - oldCur
	}
	return line - delta, false
}

func (g *GitLabForge) mergeRequestDiffRefs(repo ForgeRepo, number int) (gitlab.MergeRequestDiffRefs, error) {
	cl, err := g.client()
	if err != nil {
		return gitlab.MergeRequestDiffRefs{}, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)
	mr, _, merr := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
	if merr != nil {
		return gitlab.MergeRequestDiffRefs{}, g.mapErr(http.MethodGet, path, merr)
	}
	if mr == nil || mr.IID != int64(number) {
		return gitlab.MergeRequestDiffRefs{}, Unverifiable("forge returned a mismatched merge request", nil)
	}
	return mr.DiffRefs, nil
}

// postInlineDiscussion opens one diff thread and returns its note id. The answer must
// show a diff note by the publishing account at the requested position, so a thread
// the forge created without a position is never reported as placed. When the answer does
// not confirm it, the error comes back with the note id the forge gave, if any.
func (g *GitLabForge) postInlineDiscussion(repo ForgeRepo, number int, author int64, p inlinePending) (int64, error) {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return 0, Refused("inline comment is outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return 0, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions", g.projectPath(repo), number)
	discussion, _, derr := cl.Discussions.CreateMergeRequestDiscussion(repo.Slug(), int64(number),
		&gitlab.CreateMergeRequestDiscussionOptions{Body: gitlab.Ptr(GitLabText(p.body)), Position: p.position})
	if derr != nil {
		return 0, g.mapErr(http.MethodPost, path, derr)
	}
	if discussion == nil || len(discussion.Notes) == 0 || discussion.Notes[0] == nil {
		return 0, Unverifiable("forge did not confirm the inline comment", nil)
	}
	note := discussion.Notes[0]
	if note.ID < 1 || note.Author.ID != author || note.Position == nil || note.Position.HeadSHA != *p.position.HeadSHA ||
		note.Position.NewPath != p.comment.Path || note.Position.NewLine != int64(p.comment.Line) {
		return max(note.ID, 0), Unverifiable("forge did not confirm the inline comment's account and position", nil)
	}
	return note.ID, nil
}
