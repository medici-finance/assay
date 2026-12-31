package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// CommitJSON is deskkit.CommitAccounts. Null means that the forge does not say it: no account is
// linked to the typed address, or nothing is known about the signature. AuthoredAt is typed too.
type CommitJSON struct {
	SHA        string       `json:"sha"`
	AuthoredAt string       `json:"authoredAt,omitempty"`
	Verified   *bool        `json:"verified"`
	Reason     string       `json:"reason,omitempty"`
	Author     *AccountJSON `json:"author"`
	Committer  *AccountJSON `json:"committer"`
}

func commitJSON(c deskkit.CommitAccounts) CommitJSON {
	return CommitJSON{c.SHA, c.AuthoredAt, c.Verified, c.Reason, accountJSON(c.Author), accountJSON(c.Committer)}
}

// CommitResult is one commit that was read whole. Changes is never null: [] is an answer.
type CommitResult struct {
	Repo string `json:"repo"`
	CommitJSON
	Changes []CommitChangeJSON `json:"changes"`
}

// CommitChangeJSON is one deskkit.CommitChange.
type CommitChangeJSON struct {
	Number         int          `json:"number"`
	MergeCommitSHA string       `json:"mergeCommitSha,omitempty"`
	Author         *AccountJSON `json:"author"`
}

// PartialCommit is one commit that was not read, or not whole, and why.
type PartialCommit struct {
	Repo   string `json:"repo"`
	SHA    string `json:"sha"`
	Reason string `json:"reason"`
}

// CommitEnvelope is the contract of the commit kind.
type CommitEnvelope struct {
	Schema   int             `json:"schema"`
	Kind     string          `json:"kind"`
	Commits  []CommitResult  `json:"commits"`
	Partial  []PartialCommit `json:"partial"`
	Identity *IdentityJSON   `json:"identity,omitempty"`
	Usage    UsageJSON       `json:"usage"`
}

func runCommits(o readOpts, stdout, stderr io.Writer) int {
	env := CommitEnvelope{Schema: envelopeSchema, Kind: "commit", Commits: []CommitResult{}, Partial: []PartialCommit{}}
	repo := o.repos[0]
	f, fr, err := forgeForRun(repo, o)
	read := make([]deskkit.CommitRead, len(o.shas))
	if err == nil {
		read = deskkit.ReadCommits(f, fr, o.shas, o.maxParallel)
	}
	for i, r := range read {
		if r.Err == nil {
			r.Err = err
		}
		if r.Err != nil {
			runReasons.note(whyUnread(r.Err))
			env.Partial = append(env.Partial, PartialCommit{repo, o.shas[i], r.Err.Error()})
			continue
		}
		res := CommitResult{Repo: repo, CommitJSON: commitJSON(r.CommitAccounts), Changes: []CommitChangeJSON{}}
		for _, c := range r.Changes {
			res.Changes = append(res.Changes, CommitChangeJSON{c.Number, c.MergeCommitSHA, accountJSON(c.Author)})
		}
		env.Commits = append(env.Commits, res)
	}
	env.Identity, env.Usage = identityFor(o), usage()
	writeIdentityLine(stderr, env.Identity)
	enc, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "deskread: could-not-check: rendering the envelope failed: %v\n", err)
		return deskkit.ExitUnverifiable
	}
	_, _ = fmt.Fprintln(stdout, string(enc))
	if len(env.Commits) == 0 {
		_, _ = fmt.Fprintf(stderr, "deskread: could-not-check: none of the %d commits could be read\n", len(read))
		return deskkit.ExitUnverifiable
	}
	return deskkit.ExitOK
}
