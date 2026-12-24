package deskkit

// signedappcommit.go — the READ behind deskpr's signed-commit notice (#9738).
//
// THE CLASS. A role session inherits a setting from the host's git config. Inline
// `-c user.name` / `-c user.email` change who a commit says wrote it and nothing about what
// signs it, so on a host that sets commit.gpgsign=true a commit authored by a role App is
// signed with whatever key that config names, usually the operator's own.
//
// This is a read for a NOTICE, never a gate: an adopter may give its Apps their own signing
// keys, and a signature alone does not say whose key made it.

import (
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// SignedRoleAppCommits returns the commits of the range a push would publish (the range the
// publish-identity gate judges: source, minus the base, minus remoteTip when that tip is
// usable) that a role App authored and that carry a signature header. It reads the raw commit
// object, so nothing is verified and no signer or trust store is consulted. A commit the
// forge itself committed is left out: its signature is the forge's.
func SignedRoleAppCommits(dir, base, remoteTip, source string) ([]PublishCommit, error) {
	if !isFullHexObjectName(source) {
		return nil, Unverifiable("signed-commit: source must be a full commit object name", nil)
	}
	cfg := EffectiveConfig()
	var apps []CommitEmailSpec
	for role := range cfg.RoleBots {
		if ident, ok := cfg.RoleBotIdentity(role); ok {
			apps = append(apps, ident.CommitEmailSpec())
		}
	}
	commits, err := defaultPublishCommits(dir, resolvePublishRange(dir, base, remoteTip, source))
	if err != nil {
		return nil, err
	}
	repo, err := gitcore.Open(orDot(dir))
	if err != nil {
		return nil, Unverifiable("signed-commit: cannot open the repository", err)
	}
	var signed []PublishCommit
	for _, c := range commits {
		if IsForgeMergeIdentity(c.CommitterEmail) || !anySpecAccepts(apps, c.AuthorEmail) {
			continue
		}
		raw, err := repo.RawCommit(c.SHA)
		if err != nil {
			return nil, Unverifiable("signed-commit: cannot read commit "+c.SHA, err)
		}
		if carriesSignature(string(raw)) {
			signed = append(signed, c)
		}
	}
	return signed, nil
}

func anySpecAccepts(specs []CommitEmailSpec, email string) bool {
	for _, s := range specs {
		if s.Accepts(email) {
			return true
		}
	}
	return false
}

// carriesSignature reports whether a raw commit object has a signature header. Only the
// header block (up to the first empty line) is read, so a message that quotes one is not a
// signature; `mergetag` carries its tag's signature on continuation lines, which start with
// a space and so do not match.
func carriesSignature(raw string) bool {
	header, _, _ := strings.Cut(raw, "\n\n")
	for _, line := range strings.Split(header, "\n") {
		if strings.HasPrefix(line, "gpgsig ") || strings.HasPrefix(line, "gpgsig-sha256 ") {
			return true
		}
	}
	return false
}
