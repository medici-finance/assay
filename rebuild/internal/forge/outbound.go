package forge

import (
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// checked runs the outbound check before each write that carries text, and
// keeps the check results it reads.
type checked struct {
	Forge
	role string
}

func Checked(f Forge, role string) Forge {
	if _, ok := f.(*checked); ok {
		return f
	}
	return &checked{Forge: f, role: role}
}

// backendOf is the GitHub or GitLab client under the wrappers.
func backendOf(f Forge) Forge {
	if c, ok := f.(*checked); ok {
		f = c.Forge
	}
	if l, ok := f.(*landing); ok {
		return l.Forge
	}
	return f
}

type field = kit.OutboundField

func text(name, s string) field { return field{Name: name, Text: s} }

func (c *checked) check(repo Repo, number int, kind string, fields ...field) error {
	return kit.OutboundCheck(kit.OutboundWrite{Role: c.role, Repo: repo.Slug(), Kind: kind, Fields: fields, NumberHint: number})
}

func (c *checked) FileIssue(repo Repo, in IssueInput) (*IssueRef, error) {
	if err := c.check(repo, 0, "issue", text("title", in.Title), text("body", in.Body)); err != nil {
		return nil, err
	}
	return c.Forge.FileIssue(repo, in)
}

func (c *checked) PostComment(repo Repo, number int, body string) (*CommentRef, error) {
	if err := c.check(repo, number, "comment", text("body", body)); err != nil {
		return nil, err
	}
	return c.Forge.PostComment(repo, number, body)
}

func (c *checked) PostCommentTyped(repo Repo, number int, kind Target, body string) (*CommentRef, error) {
	if err := c.check(repo, number, "comment", text("body", body)); err != nil {
		return nil, err
	}
	return c.Forge.PostCommentTyped(repo, number, kind, body)
}

func (c *checked) EditComment(repo Repo, id, body string) error {
	if err := c.check(repo, 0, "comment", text("body", body)); err != nil {
		return err
	}
	return c.Forge.EditComment(repo, id, body)
}

func (c *checked) CreateDraftChange(repo Repo, in DraftChangeInput) (*PullRef, error) {
	if err := c.check(repo, 0, "change", text("title", in.Title), text("body", in.Body), text("head", in.Head)); err != nil {
		return nil, err
	}
	return c.Forge.CreateDraftChange(repo, in)
}

func (c *checked) EditChange(repo Repo, number int, in EditChangeInput) error {
	if err := c.check(repo, number, "change", text("title", in.Title), text("body", in.Body)); err != nil {
		return err
	}
	return c.Forge.EditChange(repo, number, in)
}

func (c *checked) PostReview(repo Repo, number int, in ReviewInput) error {
	if err := c.check(repo, number, "review", text("body", in.Body)); err != nil {
		return err
	}
	return c.Forge.PostReview(repo, number, in)
}

func (c *checked) ApplyLabels(repo Repo, number int, change LabelChange) (*LabelOutcome, error) {
	var fields []field
	for _, l := range change.Add {
		fields = append(fields, text("name", l.Name))
		if l.Description != "" {
			fields = append(fields, text("description", l.Description))
		}
	}
	if err := c.check(repo, number, "label", fields...); err != nil {
		return nil, err
	}
	return c.Forge.ApplyLabels(repo, number, change)
}

// WriteFile checks only the lines the write adds, when the old file can be read.
func (c *checked) WriteFile(repo Repo, in WriteFileInput) (*WriteFileResult, error) {
	if in.Branch != "" {
		if err := c.check(repo, 0, "ref", text("branch", in.Branch)); err != nil {
			return nil, err
		}
	}
	added := string(in.Content)
	if prior, ok := c.priorContent(repo, in); ok {
		added = addedLines(prior, added)
	}
	fields := []field{text("path", in.File), text(in.File, added), text("commit", in.Message)}
	sources := map[string]string{in.File: string(in.Content)}
	for _, x := range in.Companions {
		fields = append(fields, text("path", x.File), text(x.File, string(x.Content)))
		sources[x.File] = string(x.Content)
	}
	if err := kit.OutboundCheck(kit.OutboundWrite{Role: c.role, Repo: repo.Slug(), Kind: "file", Fields: fields, FileSources: sources}); err != nil {
		return nil, err
	}
	return c.Forge.WriteFile(repo, in)
}

func (c *checked) priorContent(repo Repo, in WriteFileInput) (string, bool) {
	for _, ref := range []string{in.Branch, in.StartBranch} {
		if ref == "" {
			continue
		}
		f, err := c.Forge.ReadFile(repo, ReadFileInput{File: in.File, Ref: ref})
		if NotFound(err) || err == nil && f != nil && !f.Exists {
			continue
		}
		if err != nil || f == nil {
			return "", false
		}
		return string(f.Content), true
	}
	return "", true
}

func addedLines(prior, next string) string {
	have := map[string]bool{}
	for l := range strings.SplitSeq(prior, "\n") {
		have[l] = true
	}
	lines := strings.Split(next, "\n")
	for i, l := range lines {
		if have[l] {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

func (c *checked) ChecksAtHead(repo Repo, sha string) (*ChecksAtHead, error) {
	out, err := c.Forge.ChecksAtHead(repo, sha)
	if err == nil {
		keepChecks(func(now time.Time) []CheckRecord { return recordsOfChecks(repo, sha, out, now) })
	}
	return out, err
}

func (c *checked) ListOpenChanges(repo Repo) (*OpenChanges, error) {
	out, err := c.Forge.ListOpenChanges(repo)
	if err == nil && out != nil {
		keepRollups(repo, out.Changes, func(ch OpenChange) OpenChange { return ch })
	}
	return out, err
}

func (c *checked) ReviewQueueSnapshot(repo Repo) (*ReviewQueue, error) {
	out, err := c.Forge.ReviewQueueSnapshot(repo)
	if err == nil && out != nil {
		keepRollups(repo, out.Changes, func(ch QueuedChange) OpenChange { return ch.OpenChange })
	}
	return out, err
}

func keepRollups[T any](repo Repo, changes []T, open func(T) OpenChange) {
	keepChecks(func(now time.Time) (recs []CheckRecord) {
		for _, ch := range changes {
			recs = append(recs, recordsOfRollup(repo, open(ch), now)...)
		}
		return recs
	})
}
