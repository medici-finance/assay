package verifier

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// BindWorker completes the record of a worker's run from its new worktree and its source, the brief at a path or an issue.
// The given record names the rest.
func BindWorker(f forge.Forge, home, brief string, r change.WorkerRun) (change.WorkerRun, error) {
	if err := change.WorkerDispatchReady(); err != nil {
		return r, err
	}
	if !kit.IsAllowedRepo(r.Repo) {
		return r, kit.Refused("worker attestation repo outside configured repo set")
	}
	labels, err := change.Authored.Labels(r.Model, r.Tier)
	if err != nil {
		return r, kit.Refused(err.Error())
	}
	stamp, _ := change.Authored.Read(labels)
	r.Version, r.Model, r.Tier = 1, stamp.Model, stamp.Tier
	if r.Base, err = git(home, "rev-parse", "HEAD"); err != nil {
		return r, err
	}
	branch, err := git(home, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return r, err
	}
	if branch != r.Branch {
		return r, kit.Refused(fmt.Sprintf("worker worktree is on %q, not the dispatched branch %q", branch, r.Branch))
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return r, kit.Unverifiable("cannot mint worker attestation run identifier", err)
	}
	r.Run = kit.Sha256Hex(nonce)
	switch {
	case brief != "" && r.SourceIssue == 0:
		raw, err := os.ReadFile(brief)
		if err != nil {
			return r, kit.Unverifiable("cannot read the worker brief", err)
		}
		dir, base := filepath.Split(brief)
		prefix, err := git(dir, "rev-parse", "--show-prefix")
		if err != nil {
			return r, err
		}
		r.Brief, r.BriefSHA256 = filepath.ToSlash(filepath.Join(prefix, base)), kit.Sha256Hex(raw)
		if r.Brief == "" || strings.HasPrefix(r.Brief, "../") || filepath.IsAbs(r.Brief) {
			return r, kit.Refused("worker brief is not inside a repository")
		}
	case brief == "" && r.SourceIssue > 0:
		issue, err := f.GetIssueTyped(forge.RepoOf(r.Repo), r.SourceIssue, forge.TargetIssue)
		if err != nil || issue == nil {
			return r, kit.Unverifiable("cannot read the worker's source issue", err)
		}
		if issue.IsPullRequest {
			return r, kit.Refused("worker source issue is a change, not an issue")
		}
		r.SourceIssueSHA256 = kit.Sha256Hex([]byte(issue.Body))
	default:
		return r, kit.Refused("worker attestation binds exactly one source: --brief or an issue-<N> item")
	}
	return r, r.Check()
}
