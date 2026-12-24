package forge

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	commentsHead = `query($owner:String!, $name:String!, $number:Int!%s) {
  repository(owner: $owner, name: $name) {
    %s(number: $number) {
      comments(first: 100%s) {
%s        nodes {
          id
          databaseId
          body
          isMinimized
          createdAt
%s          url
          author { login __typename ... on User { databaseId } ... on Bot { databaseId } ... on Organization { databaseId } ... on Mannequin { databaseId } }
        }
      }
    }
  }
}`
	editCommentQuery = `mutation($id: ID!, $body: String!) {
  updateIssueComment(input: {id: $id, body: $body}) {
    issueComment { databaseId }
  }
}`
	fileEntryQuery = `query FileEntryMode($owner:String!,$name:String!,$rev:String!,$file:String!){
 repository(owner:$owner,name:$name){
  object(expression:$rev){__typename
   ... on Commit{file(path:$file){mode oid}}
   ... on Tag{target{__typename ... on Commit{file(path:$file){mode oid}}}}
  }
 }
}`
	treeObjectQuery = `query TreeObject($owner:String!,$name:String!,$rev:String!,$expr:String!){
 repository(owner:$owner,name:$name){
  commit:object(expression:$rev){__typename oid}
  dir:object(expression:$expr){__typename oid}
 }
}`
	readyQuery  = `mutation($id:ID!){markPullRequestReadyForReview(input:{pullRequestId:$id}){pullRequest{isDraft}}}`
	draftQuery  = `mutation($id:ID!){convertPullRequestToDraft(input:{pullRequestId:$id}){pullRequest{isDraft}}}`
	commitQuery = `mutation PinnedEvidence($input:CreateCommitOnBranchInput!){createCommitOnBranch(input:$input){commit{oid parents(first:2){nodes{oid}}}}}`
)

func noun(t Target) string {
	switch t {
	case TargetIssue:
		return "issue"
	case TargetChange:
		return "change (pull request / merge request)"
	}
	return "object of an unstated kind"
}

func (g *GitHub) comments(repo Repo, number int, kind Target, query string, after string) (*conn[Comment], error) {
	type wire struct {
		Comments conn[struct {
			Comment
			IsMinimized bool
			Author      actor
		}]
	}
	v := repoVars(repo, "number", number)
	if after != "" {
		v["after"] = after
	}
	r, err := ask[struct{ PullRequest, Issue *wire }](g, "comments", query, v)
	if err != nil {
		return nil, err
	}
	w := r.PullRequest
	if kind == TargetIssue {
		w = r.Issue
	}
	if w == nil {
		return nil, unknown("could-not-check: %s carries no %s at number %d, so its comment thread could not be read", repo.Slug(), noun(kind), number)
	}
	out := &conn[Comment]{PageInfo: w.Comments.PageInfo, Nodes: make([]Comment, 0, len(w.Comments.Nodes))}
	for _, n := range w.Comments.Nodes {
		c := n.Comment
		if c.Minimized = n.IsMinimized; n.Author.Login == "" {
			c.Author = Account{ID: n.Author.DatabaseID, Type: n.Author.Typename}
		} else {
			c.Author = n.Author.account()
		}
		out.Nodes = append(out.Nodes, c)
	}
	return out, nil
}

// ListComments reads the first hundred comments of a change.
func (g *GitHub) ListComments(repo Repo, number int) ([]Comment, error) {
	page, err := g.comments(repo, number, TargetChange, fmt.Sprintf(commentsHead, "", "pullRequest", "", "", ""), "")
	if err != nil {
		return nil, err
	}
	return page.Nodes, nil
}

func (g *GitHub) ListCommentsTyped(repo Repo, number int, kind Target) ([]Comment, error) {
	if err := checkKind(kind, "ListCommentsTyped", repo, number); err != nil {
		return nil, err
	}
	field := "pullRequest"
	if kind == TargetIssue {
		field = "issue"
	}
	query := fmt.Sprintf(commentsHead, ", $after:String", field, ", after: $after", "        pageInfo { hasNextPage endCursor }\n", "          updatedAt\n")
	all, after := []Comment{}, ""
	for range maxEventPages {
		page, err := g.comments(repo, number, kind, query, after)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Nodes...)
		if !page.PageInfo.HasNextPage {
			return all, nil
		}
		if after = page.PageInfo.EndCursor; after == "" {
			return nil, unknown("could-not-check: %s#%d advertises more comments but no cursor to read them with — "+
				"refusing to report a partial %s thread as the whole thread", repo.Slug(), number, noun(kind))
		}
	}
	return nil, unknown("could-not-check: %s#%d still reports more comments after %d pages of 100 — refusing to report a "+
		"partial %s thread as the whole thread (its newest comments are the unread ones)", repo.Slug(), number, maxEventPages, noun(kind))
}

const noCommentID = "refusing to edit a comment with no id — the id comes from ListComments, never from a locally composed value"

func (g *GitHub) EditComment(_ Repo, id, body string) error {
	if strings.TrimSpace(id) == "" {
		return kit.Refused(noCommentID)
	}
	return g.mutate("updateIssueComment", editCommentQuery, vars{"id": id, "body": body})
}

func (g *GitHub) MarkReadyForReview(id string) error {
	return g.mutate("markPullRequestReadyForReview", readyQuery, vars{"id": id})
}

func (g *GitHub) ConvertToDraft(id string) error {
	return g.mutate("convertPullRequestToDraft", draftQuery, vars{"id": id})
}

// write sends one change to the repository.
func (g *GitHub) write(method string, repo Repo, in, out any, path string, args ...any) error {
	_, err := g.send(method, at(repo, path, args...), in, out)
	return err
}

// labelPlan is the part of a label change both forges share.
func (c LabelChange) plan(current func() ([]string, error)) (add []string, remove []string, err error) {
	for _, l := range c.Add {
		add = append(add, l.Name)
	}
	remove = slices.Clone(c.Remove)
	if len(c.RemoveFamilies) > 0 {
		have, err := current()
		if err != nil {
			return nil, nil, err
		}
		for _, l := range have {
			if slices.ContainsFunc(c.RemoveFamilies, func(f string) bool { return f != "" && strings.HasPrefix(l, f) }) {
				remove = append(remove, l)
			}
		}
	}
	remove = slices.DeleteFunc(remove, func(l string) bool { return slices.Contains(add, l) })
	slices.Sort(remove)
	return add, slices.Compact(remove), nil
}

func (c LabelChange) check() error {
	if err := c.requireTarget(); err != nil {
		return err
	}
	for _, l := range c.Add {
		if strings.TrimSpace(l.Name) == "" {
			return kit.Refused("refusing to apply an unnamed label — the label NAME is the load-bearing part")
		}
	}
	return nil
}

func (g *GitHub) ApplyLabels(repo Repo, number int, change LabelChange) (*LabelOutcome, error) {
	if err := change.check(); err != nil {
		return nil, err
	}
	for _, l := range change.Add {
		err := g.write("POST", repo, vars{"name": l.Name, "color": l.Color, "description": l.Description}, nil, "/labels")
		if err != nil && statusOf(err) != http.StatusUnprocessableEntity {
			return nil, err
		}
	}
	add, remove, err := change.plan(func() ([]string, error) {
		ls, _, err := ghPages[ghLabelWire](g, repo, 40, "/issues/%d/labels", number)
		return names(ls), err
	})
	if err != nil {
		return nil, err
	}
	out := &LabelOutcome{}
	for _, l := range remove {
		err := g.write("DELETE", repo, nil, nil, "/issues/%d/labels/%s", number, url.PathEscape(l))
		if NotFound(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		out.Removed = append(out.Removed, l)
	}
	if len(add) > 0 {
		if err := g.write("POST", repo, vars{"labels": add}, nil, "/issues/%d/labels", number); err != nil {
			return nil, err
		}
		out.Added = add
	}
	return out, nil
}

func (g *GitHub) CreateDraftChange(repo Repo, in DraftChangeInput) (*PullRef, error) {
	var w ghPullWire
	err := g.write("POST", repo, vars{"title": in.Title, "body": in.Body, "head": in.Head, "base": in.Base, "draft": true}, &w, "/pulls")
	if err != nil {
		return nil, err
	}
	return &PullRef{Number: w.Number, NodeID: w.NodeID, URL: w.HTMLURL}, nil
}

func (g *GitHub) PostComment(repo Repo, number int, body string) (*CommentRef, error) {
	type ghCommentWire struct {
		ID     int64
		NodeID string `json:"node_id"`
		URL    string `json:"html_url"`
	}
	var w ghCommentWire
	if err := g.write("POST", repo, vars{"body": body}, &w, "/issues/%d/comments", number); err != nil {
		return nil, err
	}
	return &CommentRef{ID: w.NodeID, DatabaseID: w.ID, URL: w.URL}, nil
}

func (g *GitHub) PostCommentTyped(repo Repo, number int, kind Target, body string) (*CommentRef, error) {
	if err := checkKind(kind, "PostCommentTyped", repo, number); err != nil {
		return nil, err
	}
	return g.PostComment(repo, number, body)
}

func (g *GitHub) PostReview(repo Repo, number int, in ReviewInput) error {
	return g.write("POST", repo, vars{"commit_id": in.HeadSHA, "event": in.Event, "body": in.Body}, nil, "/pulls/%d/reviews", number)
}

func (g *GitHub) FileIssue(repo Repo, in IssueInput) (*IssueRef, error) {
	var w ghIssueWire
	if err := g.write("POST", repo, vars{"title": in.Title, "body": in.Body}, &w, "/issues"); err != nil {
		return nil, err
	}
	return &IssueRef{Number: w.Number, URL: w.HTMLURL}, nil
}

func checkClose(repo Repo, number int, kind Target, reason string) error {
	if kind == TargetChange && strings.TrimSpace(reason) != "" {
		return refuse("refused: CloseIssueTyped was asked to close the change %s!%d with state reason %q, but no "+
			"forge records a state reason on a change — close it with an empty reason and let the "+
			"comment posted before the close carry the lane", repo.Slug(), number, kit.StripControl(reason))
	}
	return checkKind(kind, "CloseIssueTyped", repo, number)
}

func (g *GitHub) CloseIssueTyped(repo Repo, number int, kind Target, reason string) error {
	if err := checkClose(repo, number, kind, reason); err != nil {
		return err
	}
	body := vars{"state": "closed"}
	if reason != "" {
		body["state_reason"] = reason
	}
	return g.write("PATCH", repo, body, nil, "/issues/%d", number)
}

func (g *GitHub) ReopenIssue(repo Repo, number int) error {
	return g.write("PATCH", repo, vars{"state": "open"}, nil, "/issues/%d", number)
}

const nothingToEdit = "could-not-check: EditChange was asked to change neither the title nor the body of %s#%d — nothing to write"

func (g *GitHub) EditChange(repo Repo, number int, in EditChangeInput) error {
	body := vars{}
	if in.Title != "" {
		body["title"] = in.Title
	}
	if in.Body != "" {
		body["body"] = in.Body
	}
	if len(body) == 0 {
		return unknown(nothingToEdit, repo.Slug(), number)
	}
	return g.write("PATCH", repo, body, nil, "/pulls/%d", number)
}

func (g *GitHub) DeleteRef(repo Repo, ref string) error {
	clean, err := RefPath(ref)
	if err != nil {
		return err
	}
	return g.write("DELETE", repo, nil, nil, "/git/refs/%s", clean)
}

// Files.

func isBlob(id string, content []byte) bool {
	h := sha1.New()
	if len(id) == 64 {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00%s", len(content), content)
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), id)
}

type restBlob struct {
	SHA, Content, Encoding string
	Size                   *int
}

func (w restBlob) bytes() ([]byte, error) {
	return base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "", " ", "", "\t", "").Replace(w.Content))
}

func (g *GitHub) ReadFile(repo Repo, in ReadFileInput) (*FileContent, error) {
	type ghContentsWire struct {
		restBlob
		Size       any
		Type, Path string
	}
	var w ghContentsWire
	if _, err := g.get(repo, &w, "/contents/%s?ref=%s", in.File, url.QueryEscape(in.Ref)); err != nil {
		return nil, err
	}
	if w.SHA == "" {
		return nil, unknown("empty sha in contents response for %s@%s", in.File, in.Ref)
	}
	content, err := w.bytes()
	if err != nil {
		return nil, because(err, "cannot decode base64 content for %s", in.File)
	}
	samePath := strings.Trim(w.Path, "/") == strings.Trim(in.File, "/")
	if w.Type == "file" && w.Encoding == "none" && w.Content == "" && samePath && fullID.MatchString(w.SHA) {
		// A file over GitHub's inline size comes as a blob.
		var b restBlob
		if _, err := g.get(repo, &b, "/git/blobs/%s", w.SHA); err == nil && b.Encoding == "base64" && strings.EqualFold(b.SHA, w.SHA) {
			if raw, err := b.bytes(); err == nil && isBlob(w.SHA, raw) {
				content, w.Encoding = raw, "base64"
			}
		}
	}
	kind := w.Type
	switch {
	case w.Type != "file":
	case w.Path == "":
		kind = ""
	case !samePath:
		kind = FileSymlink
	case w.Encoding != "base64" || !isBlob(w.SHA, content):
		kind = FileUnproven
	default:
		kind = g.entryKind(repo, in.Ref, in.File, w.SHA)
	}
	return &FileContent{Content: content, SHA: w.SHA, Exists: true, Kind: kind}, nil
}

// entryKind asks the tree what the file is; the contents answer does not say.
func (g *GitHub) entryKind(repo Repo, ref, file, sha string) string {
	type object struct {
		Typename string `json:"__typename"`
		File     struct {
			Mode int
			OID  string
		}
	}
	var out struct {
		Data struct {
			Repository struct {
				Object struct {
					object
					Target object
				}
			}
		}
		Errors []json.RawMessage
	}
	if ref == "" {
		ref = "HEAD"
	}
	if err := g.graphql(fileEntryQuery, repoVars(repo, "rev", ref, "file", strings.Trim(file, "/")), &out); err != nil || len(out.Errors) > 0 {
		return FileUnproven
	}
	o := out.Data.Repository.Object.object
	if o.Typename == "Tag" {
		o = out.Data.Repository.Object.Target
	}
	kind := map[int]string{0o100644: FileRegular, 0o100755: FileRegular, 0o120000: FileSymlink, 0o160000: FileSubmodule}[o.File.Mode]
	if o.Typename != "Commit" || kind == "" || !strings.EqualFold(o.File.OID, sha) {
		return FileUnproven
	}
	return kind
}

// checkVersion refuses a write whose file is not the one it was judged against.
func (in WriteFileInput) checkVersion(exists bool, sha string) error {
	const changed = "it changed under this write; re-fetch and retry"
	switch {
	case in.ExpectAbsent && in.ExpectedSHA != "":
		return refuse("refusing a write to %s on %s that is both create-only and conditional on content id %s", in.File, in.Branch, in.ExpectedSHA)
	case in.ExpectAbsent && exists:
		return refuse("refusing a create-only write to %s on %s: the file now exists (content id %s) though the read this write was judged "+
			"against showed none — "+changed, in.File, in.Branch, sha)
	case in.ExpectedSHA == "":
	case !exists:
		return refuse("refusing a conditional write to %s on %s: the file no longer exists (expected content id %s) — "+changed,
			in.File, in.Branch, in.ExpectedSHA)
	case sha != in.ExpectedSHA:
		return refuse("refusing a conditional write to %s on %s: its content id is now %s, not the %s this write was judged against — "+changed,
			in.File, in.Branch, sha, in.ExpectedSHA)
	}
	return nil
}

func (in WriteFileInput) checkDelete(exists bool) error {
	if exists && in.ExpectedSHA != "" && in.ExpectedHead != "" && len(in.Content) == 0 && len(in.Companions) == 0 && !in.AppendOnly && !in.ExpectAbsent {
		return nil
	}
	return refuse("refusing to remove %s on %s: a removal must name an existing file, its content id and the branch head it was judged on, "+
		"and carry no content or companions", in.File, in.Branch)
}

func rowCount(b []byte) (n int) {
	for line := range bytes.Lines(b) {
		if len(bytes.TrimSpace(line)) > 0 {
			n++
		}
	}
	return n
}

// weigh compares a write with the file it replaces. done means nothing changes.
func (in WriteFileInput) weigh(prior *FileContent) (res *WriteFileResult, done bool, err error) {
	res = &WriteFileResult{}
	exists := prior != nil && prior.Exists
	var old []byte
	if exists {
		old = prior.Content
	}
	if in.AppendOnly {
		res.PriorRows, res.Rows = rowCount(old), rowCount(in.Content)
	}
	if exists && bytes.Equal(old, in.Content) {
		res.ContentID = prior.SHA
		return res, true, nil
	}
	if in.AppendOnly && !in.AllowShrink && exists && res.Rows < res.PriorRows {
		return nil, false, refuse("refusing an append-only write to %s on %s that would SHRINK it from %d to %d row(s) — "+
			"almost always a stale-base or wrong-file write; pass AllowShrink when the reduction is intended",
			in.File, in.Branch, res.PriorRows, res.Rows)
	}
	return res, false, nil
}

func (in WriteFileInput) checkCompanions() error {
	seen := map[string]bool{in.File: true}
	for _, c := range in.Companions {
		if f := c.File; f == "" || path.IsAbs(f) || path.Clean(f) != f || f == ".." || strings.HasPrefix(f, "../") || seen[f] {
			return refuse("refusing a write to %s on %s: companion path %q is not a distinct, clean repo-relative path", in.File, in.Branch, f)
		}
		seen[c.File] = true
	}
	return nil
}

// missing keeps the companions the branch does not hold yet.
func (in WriteFileInput) missing(f Forge, repo Repo, ref string) (add []CompanionFile, err error) {
	for _, c := range in.Companions {
		cur, err := f.ReadFile(repo, ReadFileInput{File: c.File, Ref: ref})
		switch {
		case NotFound(err) || err == nil && (cur == nil || !cur.Exists):
			add = append(add, c)
		case err != nil:
			return nil, err
		case cur.Kind != FileRegular || !bytes.Equal(cur.Content, c.Content):
			return nil, refuse("refusing a paired write: %s on %s already holds other content than the companion file this commit adds", c.File, in.Branch)
		}
	}
	return add, nil
}

func (g *GitHub) WriteFile(repo Repo, in WriteFileInput) (*WriteFileResult, error) {
	if in.StartBranch != "" {
		if err := g.cutBranch(repo, strings.TrimPrefix(in.Branch, "refs/heads/"), in.StartBranch); err != nil {
			return nil, err
		}
		in.StartBranch = ""
	}
	cur, err := g.ReadFile(repo, ReadFileInput{File: in.File, Ref: in.Branch})
	if err != nil && !NotFound(err) {
		return nil, err
	}
	if cur != nil && cur.Kind != FileRegular {
		held := cur.Kind
		if held == "" {
			held = "an entry the read did not type"
		}
		return nil, unknown("refusing to write %s on %s: the branch holds it as %s, not a plain file whose served bytes are shown to be its own blob, "+
			"so the write cannot be checked against it", in.File, in.Branch, held)
	}
	return g.writeOver(repo, in, cur)
}

func (g *GitHub) cutBranch(repo Repo, name, start string) error {
	exists, err := g.refExists(repo, "heads/"+name)
	if err != nil || exists {
		return err
	}
	head, err := g.branchHead(repo, start)
	if err != nil {
		return err
	}
	return g.write("POST", repo, vars{"ref": "refs/heads/" + name, "sha": head}, nil, "/git/refs")
}

// writeOver writes over a file already read.
func (g *GitHub) writeOver(repo Repo, in WriteFileInput, prior *FileContent) (*WriteFileResult, error) {
	exists, sha := prior != nil && prior.Exists, ""
	if exists {
		sha = prior.SHA
	}
	if err := in.checkVersion(exists, sha); err != nil {
		return nil, err
	}
	if in.Delete {
		if err := in.checkDelete(exists); err != nil {
			return nil, err
		}
		return g.commitPinned(repo, in, in.ExpectedHead, nil, &WriteFileResult{})
	}
	res, done, err := in.weigh(prior)
	if err != nil || done {
		return res, err
	}
	if len(in.Companions) > 0 {
		return g.commitPaired(repo, in, exists, sha, res)
	}
	if in.ExpectedHead != "" {
		return g.commitPinned(repo, in, in.ExpectedHead, nil, res)
	}
	body := vars{"message": in.Message, "content": base64.StdEncoding.EncodeToString(in.Content), "branch": in.Branch}
	if sha != "" {
		body["sha"] = sha
	}
	type ghContentsCommitWire struct {
		Content struct{ SHA string }
		Commit  struct {
			SHA    string
			Author ghLabelWire
		}
	}
	var w ghContentsCommitWire
	if err := g.write("PUT", repo, body, &w, "/contents/%s", in.File); err != nil {
		return nil, err
	}
	res.Changed, res.ContentID, res.CommitSHA, res.Author = true, w.Content.SHA, w.Commit.SHA, w.Commit.Author.Name
	return res, nil
}

var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (g *GitHub) branchHead(repo Repo, branch string) (string, error) {
	clean, err := RefPath("heads/" + strings.TrimPrefix(branch, "refs/heads/"))
	if err != nil {
		return "", err
	}
	var w struct{ Object struct{ SHA, Type string } }
	if _, err := g.get(repo, &w, "/git/ref/%s", clean); err != nil {
		return "", err
	}
	if w.Object.Type != "commit" || !commitID.MatchString(w.Object.SHA) {
		return "", unknown("cannot resolve the head of %s a paired write is parented on", branch)
	}
	return w.Object.SHA, nil
}

// commitPaired adds the file and its companions in one commit on the head they were read at.
func (g *GitHub) commitPaired(repo Repo, in WriteFileInput, existed bool, sha string, res *WriteFileResult) (*WriteFileResult, error) {
	if err := in.checkCompanions(); err != nil {
		return nil, err
	}
	parent := in.ExpectedHead
	if parent == "" {
		var err error
		if parent, err = g.branchHead(repo, in.Branch); err != nil {
			return nil, err
		}
	}
	cur, err := g.ReadFile(repo, ReadFileInput{File: in.File, Ref: parent})
	if err != nil && !NotFound(err) {
		return nil, err
	}
	if (cur != nil) != existed || cur != nil && (cur.Kind != FileRegular || cur.SHA != sha) {
		return nil, refuse("refusing a paired write to %s on %s: at the branch head %s it is not the version this write was judged against; "+
			"re-fetch and retry", in.File, in.Branch, parent)
	}
	add, err := in.missing(g, repo, parent)
	if err != nil {
		return nil, err
	}
	return g.commitPinned(repo, in, parent, add, res)
}

// commitPinned makes one commit that only lands on the named parent.
func (g *GitHub) commitPinned(repo Repo, in WriteFileInput, parent string, extra []CompanionFile, res *WriteFileResult) (*WriteFileResult, error) {
	if !commitID.MatchString(parent) || in.StartBranch != "" {
		return nil, kit.Refused("pinned evidence requires an existing branch and full parent commit id")
	}
	changes := vars{"deletions": []any{vars{"path": in.File}}}
	if !in.Delete {
		var add []any
		for _, f := range append([]CompanionFile{{in.File, in.Content}}, extra...) {
			add = append(add, vars{"path": f.File, "contents": base64.StdEncoding.EncodeToString(f.Content)})
		}
		changes = vars{"additions": add}
	}
	headline, body, _ := strings.Cut(in.Message, "\n")
	var out struct {
		Data struct {
			CreateCommitOnBranch struct {
				Commit struct {
					OID     string
					Parents conn[struct{ OID string }]
				}
			}
		}
		Errors []json.RawMessage
	}
	err := g.graphql(commitQuery, vars{"input": vars{
		"branch":          vars{"repositoryNameWithOwner": repo.Slug(), "branchName": strings.TrimPrefix(in.Branch, "refs/heads/")},
		"expectedHeadOid": parent, "message": vars{"headline": headline, "body": body}, "fileChanges": changes}}, &out)
	if err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, unknown("conditional evidence write not confirmed; reconcile target branch before retrying")
	}
	c := out.Data.CreateCommitOnBranch.Commit
	if !commitID.MatchString(c.OID) || len(c.Parents.Nodes) != 1 || c.Parents.Nodes[0].OID != parent {
		return nil, unknown("conditional evidence write receipt does not prove its inspected parent; reconcile before retrying")
	}
	res.Changed, res.CommitSHA = true, c.OID
	return res, nil
}

// TreeEntry is one file below a listed directory.
type TreeEntry struct{ Path, Mode, OID string }

// ListTree lists every file below a directory at a commit, with its mode and id. Only GitHub serves it.
func ListTree(f Forge, repo Repo, commit, dir string) ([]TreeEntry, error) {
	g, ok := backendOf(f).(*GitHub)
	if !ok {
		return nil, unknown("could-not-check: ReadTreeListing is served only by the GitHub backend for %s", repo.Slug())
	}
	return g.listTree(repo, commit, dir)
}

func (g *GitHub) listTree(repo Repo, commit, dir string) ([]TreeEntry, error) {
	where := fmt.Sprintf("%s at %s on %s", dir, commit, repo.Slug())
	if !commitID.MatchString(commit) {
		return nil, unknown("could-not-check: the tree listing on %s needs a full commit id, got %q", repo.Slug(), commit)
	}
	if dir == "" || dir == "." || dir == ".." || path.Clean(dir) != dir || strings.HasPrefix(dir, "/") || strings.HasPrefix(dir, "../") {
		return nil, unknown("could-not-check: the tree listing on %s needs a clean relative directory, got %q", repo.Slug(), dir)
	}
	type object struct {
		Typename string `json:"__typename"`
		OID      string
	}
	var out struct {
		Data   struct{ Repository struct{ Commit, Dir *object } }
		Errors []map[string]any
	}
	if err := g.graphql(treeObjectQuery, repoVars(repo, "rev", commit, "expr", commit+":"+dir), &out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, unknown("could-not-check: the forge answered the tree read of %s with errors", where)
	}
	c, d := out.Data.Repository.Commit, out.Data.Repository.Dir
	if c == nil || c.Typename != "Commit" || !strings.EqualFold(c.OID, commit) {
		return nil, unknown("could-not-check: %s does not resolve to that commit on %s", commit, repo.Slug())
	}
	if d == nil {
		return []TreeEntry{}, nil
	}
	if d.Typename != "Tree" || d.OID == "" {
		return nil, unknown("could-not-check: %s is a %s, not a directory", where, d.Typename)
	}
	type ghTreeWire struct {
		SHA       string
		Truncated *bool
		Tree      []struct{ Path, Mode, Type, SHA string }
	}
	var w ghTreeWire
	if _, err := g.get(repo, &w, "/git/trees/%s?recursive=1", d.OID); err != nil {
		return nil, err
	}
	if !strings.EqualFold(w.SHA, d.OID) {
		return nil, unknown("could-not-check: the forge served tree %q for %s, not %s", w.SHA, where, d.OID)
	}
	if w.Truncated == nil || *w.Truncated || w.Tree == nil {
		return nil, unknown("could-not-check: the forge's listing of %s is truncated or incomplete", where)
	}
	files, seen := make([]TreeEntry, 0, len(w.Tree)), map[string]bool{}
	for _, e := range w.Tree {
		if e.Path == "" || e.Mode == "" || e.SHA == "" || seen[e.Path] {
			return nil, unknown("could-not-check: the forge's listing of %s serves an entry with no path, mode or object id, or a path twice", where)
		}
		seen[e.Path] = true
		if e.Type != "tree" {
			files = append(files, TreeEntry{Path: dir + "/" + e.Path, Mode: e.Mode, OID: strings.ToLower(e.SHA)})
		}
	}
	return files, nil
}

// Workflow runs.

var workflowFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.ya?ml$`)

func (g *GitHub) RunWorkflow(repo Repo, in RunWorkflowInput) (RunRef, error) {
	wf := strings.TrimSpace(in.Workflow)
	n, err := strconv.ParseInt(wf, 10, 64)
	if !(workflowFile.MatchString(wf) && !strings.Contains(wf, "..")) && (err != nil || n <= 0 || strconv.FormatInt(n, 10) != wf) {
		return RunRef{}, unknown("could-not-check: workflow %q is neither a workflow file name (one segment ending .yml/.yaml) "+
			"nor a numeric workflow id — refusing before any request", kit.StripControl(wf))
	}
	ref, err := in.ref()
	if err != nil {
		return RunRef{}, err
	}
	if err := in.checkInputs(); err != nil {
		return RunRef{}, err
	}
	if _, err := g.client(); err != nil {
		return RunRef{}, err
	}
	since := time.Now().UTC().Truncate(time.Second)
	body := vars{"ref": ref}
	if len(in.Inputs) > 0 {
		body["inputs"] = in.Inputs
	}
	if err := g.write("POST", repo, body, nil, "/actions/workflows/%s/dispatches", url.PathEscape(wf)); err != nil {
		return RunRef{}, err
	}
	accepted := fmt.Sprintf("could-not-check: the dispatch of %s on %s", wf, repo.Slug())
	stamp, actor := since.Format(time.RFC3339), strings.TrimSpace(in.Actor)
	q := url.Values{"event": {"workflow_dispatch"}, "branch": {ref}, "created": {">=" + stamp}, "per_page": {"100"}}
	if actor != "" {
		q.Set("actor", actor)
	}
	const attempts = 5
	for try := range attempts {
		if try > 0 {
			time.Sleep(3 * time.Second)
		}
		var page struct {
			TotalCount   int         `json:"total_count"`
			WorkflowRuns []ghRunWire `json:"workflow_runs"`
		}
		if _, err := g.get(repo, &page, "/actions/workflows/%s/runs?%s", url.PathEscape(wf), q.Encode()); err != nil {
			return RunRef{}, because(err, "%s WAS accepted, but the follow-up read that resolves "+
				"the created run failed — do not re-dispatch blindly; find the run in the repo's Actions tab", accepted)
		}
		var hits []RunRef
		var ids []string
		for _, r := range page.WorkflowRuns {
			if r.Event == "workflow_dispatch" && r.HeadBranch == ref && !r.CreatedAt.Before(since) &&
				(actor == "" || strings.EqualFold(r.Actor.Login, actor)) {
				ids = append(ids, strconv.FormatInt(r.ID, 10))
				hits = append(hits, RunRef{ID: ids[len(ids)-1], URL: r.URL})
			}
		}
		if len(hits) > 1 || page.TotalCount > len(page.WorkflowRuns) && len(hits) > 0 {
			return RunRef{}, unknown("could-not-check: ambiguous run correlation — the dispatch of %s on %s@%s WAS accepted, but %d runs "+
				"(ids %s; the forge reports %d in the window) match the correlation key (workflow, "+
				"event=workflow_dispatch, ref, actor %q, created at or after %s). Refusing to guess which one this "+
				"dispatch created — a newest-first pick could hand back a run another caller started",
				wf, repo.Slug(), ref, len(hits), strings.Join(ids, ", "), page.TotalCount, actor, stamp)
		}
		if len(hits) == 1 {
			return hits[0], nil
		}
	}
	return RunRef{}, unknown("%s@%s WAS accepted, but no run matching the correlation key "+
		"(event=workflow_dispatch, ref, actor %q, created at or after %s) appeared after %d reads — do not "+
		"re-dispatch blindly; find the run in the repo's Actions tab", accepted, ref, actor, stamp, attempts)
}

func (g *GitHub) ApproveGate(repo Repo, run RunRef, in ApproveGateInput) error {
	id, err := RunID(run)
	if err != nil {
		return err
	}
	gate, err := in.name()
	if err != nil {
		return err
	}
	if in.Shape != "" && in.Shape != GateEnvironment {
		return unknown("could-not-check: GitHub has no %q gate shape — a GitHub deployment gate is "+
			"a %q (pending deployment) approval; refusing rather than approving something else", in.Shape, GateEnvironment)
	}
	type ghPendingDeploymentWire struct {
		Environment struct {
			ID   int64
			Name string
		}
		CanApprove bool `json:"current_user_can_approve"`
	}
	var pending []ghPendingDeploymentWire
	if _, err := g.get(repo, &pending, "/actions/runs/%d/pending_deployments", id); err != nil {
		return err
	}
	var all []string
	match, found := 0, 0
	for i, p := range pending {
		if all = append(all, p.Environment.Name); p.Environment.Name == gate {
			match, found = i, found+1
		}
	}
	if found != 1 {
		return unknown("could-not-check: run %d on %s is not waiting on a gate named %q (it is waiting on: %s) — "+
			"refusing to approve a different pending environment", id, repo.Slug(), gate, quoted(all))
	}
	if !pending[match].CanApprove {
		return unknown("could-not-check: run %d on %s is waiting on %q, but the forge reports this credential may not approve it — "+
			"nothing was written. GitHub lets only an environment's required reviewers approve, and required reviewers "+
			"are users or teams, so an App credential cannot pass this gate", id, repo.Slug(), gate)
	}
	return g.write("POST", repo, vars{"environment_ids": []int64{pending[match].Environment.ID}, "state": "approved",
		"comment": "Approved by deskrun under the roster-bound run credential."}, nil, "/actions/runs/%d/pending_deployments", id)
}

type ghRunWire struct {
	ID                        int64
	HeadBranch                string    `json:"head_branch"`
	CreatedAt                 time.Time `json:"created_at"`
	Actor                     restUser
	Event, Status, Conclusion string
	URL                       string `json:"html_url"`
}

// runSubject says what a run was started for.
func (g *GitHub) runSubject(repo Repo, run RunRef) (*WorkflowRunSubject, error) {
	id, err := RunID(run)
	if err != nil {
		return nil, err
	}
	var w struct {
		Event        string `json:"event"`
		Path         string `json:"path"`
		DisplayTitle string `json:"display_title"`
		HeadSHA      string `json:"head_sha"`
	}
	if _, err := g.get(repo, &w, "/actions/runs/%d", id); err != nil {
		return nil, err
	}
	file, _, _ := strings.Cut(w.Path, "@")
	return &WorkflowRunSubject{Event: w.Event, Path: file, DisplayTitle: w.DisplayTitle, HeadSHA: w.HeadSHA}, nil
}

func (g *GitHub) RunStatus(repo Repo, run RunRef) (*RunState, error) {
	id, err := RunID(run)
	if err != nil {
		return nil, err
	}
	var w ghRunWire
	if _, err := g.get(repo, &w, "/actions/runs/%d", id); err != nil {
		return nil, err
	}
	st := &RunState{URL: w.URL, Status: map[string]string{"queued": RunQueued, "requested": RunQueued, "pending": RunQueued,
		"in_progress": RunInProgress, "waiting": RunWaiting, "action_required": RunWaiting, "completed": RunCompleted}[w.Status]}
	if st.Status == "" {
		return nil, unknown("could-not-check: run %d on %s reports status %q, which this mapping "+
			"does not know — not rounded to a known state", id, repo.Slug(), kit.StripControl(w.Status))
	}
	if st.Status == RunCompleted {
		st.Conclusion = w.Conclusion
	}
	return st, nil
}

func (g *GitHub) RetryRun(repo Repo, run RunRef) error {
	id, err := RunID(run)
	if err != nil {
		return err
	}
	return g.write("POST", repo, nil, nil, "/actions/runs/%d/rerun-failed-jobs", id)
}

func hideQuery(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return err
	}
	shown := "(an unparseable URL, withheld)"
	if u, err := url.Parse(ue.URL); err == nil {
		shown = (&url.URL{Scheme: u.Scheme, Opaque: u.Opaque, Host: u.Host, Path: u.Path, RawPath: u.RawPath}).String()
	}
	return &url.Error{Op: ue.Op, URL: shown, Err: ue.Err}
}

func (g *GitHub) RunLog(repo Repo, run RunRef) ([]RunLogPart, error) {
	id, err := RunID(run)
	if err != nil {
		return nil, err
	}
	resp, err := g.open(context.WithValue(context.Background(), bodyLimit{}, int64(logMaxBytes+1)), "GET", at(repo, "/actions/runs/%d/logs", id), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	arc := &logTail{}
	if _, err := io.Copy(arc, resp.Body); errors.Is(err, errLogTooLong) {
		return nil, unknown("could-not-check: the log archive for run %d on %s exceeds %d bytes — refusing to read it whole", id, repo.Slug(), logMaxBytes)
	} else if err != nil {
		return nil, because(err, "GET %s response body cut off mid-transfer (%d bytes arrived) — refusing to treat a partial log as a complete one",
			at(repo, "/actions/runs/%d/logs", id), arc.n)
	}
	zr, err := zip.NewReader(bytes.NewReader(arc.buf), int64(len(arc.buf)))
	if err != nil {
		return nil, because(err, "could-not-check: the log for run %d on %s is not a readable archive", id, repo.Slug())
	}
	jobs := logJobs(zr.File)
	if len(jobs) == 0 {
		return nil, unknown("could-not-check: the log archive for run %d on %s holds no log file, so there is no log to read", id, repo.Slug())
	}
	if len(jobs) > logMaxParts {
		return nil, unknown("could-not-check: run %d on %s has more than %d jobs — refusing to return a silently shortened log", id, repo.Slug(), logMaxParts)
	}
	parts, kept := make([]RunLogPart, 0, len(jobs)), 0
	for _, j := range jobs {
		sink := &logTail{keep: logPartKeep}
		for _, f := range j.files {
			rd, err := f.Open()
			if err != nil {
				return nil, because(err, "could-not-check: cannot open log file %q of run %d", kit.StripControl(f.Name), id)
			}
			_, err = io.Copy(sink, rd)
			rd.Close()
			if errors.Is(err, errLogTooLong) {
				return nil, unknown("could-not-check: the log of job %q in run %d on %s exceeds %d bytes — "+
					"refusing to present a slice of it as its tail", kit.StripControl(j.name), id, repo.Slug(), logMaxBytes)
			} else if err != nil {
				return nil, because(err, "could-not-check: cannot read log file %q of run %d", kit.StripControl(f.Name), id)
			}
		}
		text, cut := sink.tail()
		if kept += len(text); kept > logMaxBytes {
			return nil, unknown("could-not-check: run %d on %s keeps more than %d bytes of log across its jobs — "+
				"refusing to return a silently shortened run", id, repo.Slug(), logMaxBytes)
		}
		parts = append(parts, RunLogPart{Name: j.name, Text: text, Truncated: cut})
	}
	return parts, nil
}

type logJob struct {
	name  string
	files []*zip.File
}

var wholeLogName = regexp.MustCompile(`^(?:[0-9]+_)?(.+)\.txt$`)

// logJobs groups an archive by job: one whole file per job, or its step files
// when the archive holds no whole one.
func logJobs(files []*zip.File) []*logJob {
	var whole, steps []*logJob
	dirs, covered := map[string]*logJob{}, map[string]bool{}
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		dir, _, nested := strings.Cut(f.Name, "/")
		if !nested {
			whole = append(whole, &logJob{f.Name, []*zip.File{f}})
			covered[wholeLogName.ReplaceAllString(f.Name, "$1")] = true
			continue
		}
		if dirs[dir] == nil {
			dirs[dir] = &logJob{name: dir}
			steps = append(steps, dirs[dir])
		}
		dirs[dir].files = append(dirs[dir].files, f)
	}
	for _, j := range steps {
		if !covered[j.name] {
			whole = append(whole, j)
		}
	}
	return whole
}
