package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// ProvenanceInput is what could be read; nil is "not available".
type ProvenanceInput struct {
	AccountCreatedAt    *time.Time `json:"account_created_at"`
	FirstActivityAt     *time.Time `json:"first_activity_at"`
	ForkCreatedAt       *time.Time `json:"fork_created_at"`
	PROpenedAt          *time.Time `json:"pr_opened_at"`
	CrossRepoPRCount24h *int       `json:"cross_repo_pr_count_24h"`
	PriorMergedCount    *int       `json:"prior_merged_count"`
	PriorClosedCount    *int       `json:"prior_closed_count"`
	ThisBody            *string    `json:"this_body"`
	RecentBodies        *[]string  `json:"recent_bodies"`
	CommitsSigned       *bool      `json:"commits_signed"`
	ChangedPaths        *[]string  `json:"changed_paths"`
}

// signals each give what was seen and whether it is notable. read is only asked when known holds.
var signals = []struct {
	name, ordinary, missing string
	known                   func(ProvenanceInput) bool
	read                    func(ProvenanceInput) (notable bool, detail string)
}{
	{"account-age-at-first-activity", "a new account is how everybody starts; every established contributor's account was new once",
		"the account's creation time or its first observed activity time was not available",
		func(in ProvenanceInput) bool { return in.AccountCreatedAt != nil && in.FirstActivityAt != nil },
		func(in ProvenanceInput) (bool, string) {
			gap := in.FirstActivityAt.Sub(*in.AccountCreatedAt)
			return gap >= 0 && gap < 24*time.Hour, fmt.Sprintf("the account's first observed activity came %s after it was created", rounded(gap))
		}},
	{"fork-to-pull-request-elapsed", "a fast fork-to-pull-request gap is what a prepared patch, queued and ready to send, looks like",
		"the fork's creation time or the pull request's open time was not available",
		func(in ProvenanceInput) bool { return in.ForkCreatedAt != nil && in.PROpenedAt != nil },
		func(in ProvenanceInput) (bool, string) {
			gap := in.PROpenedAt.Sub(*in.ForkCreatedAt)
			return gap >= 0 && gap < 5*time.Minute,
				rounded(gap) + " elapsed between the fork being created and this pull request being opened"
		}},
	{"cross-repository-burst", "a batch of pull requests across repositories in a short window is what a dependency-bump or template sweep looks like, " +
		"and most such sweeps are genuine maintenance",
		"the count of pull requests this author opened across repositories in the preceding 24h was not available",
		func(in ProvenanceInput) bool { return in.CrossRepoPRCount24h != nil },
		func(in ProvenanceInput) (bool, string) {
			n := *in.CrossRepoPRCount24h
			return n >= 5, fmt.Sprintf("this author opened %d pull request(s) across repositories in the preceding 24h", n)
		}},
	{"prior-merged-closed-ratio", "a low merged ratio can simply mean the author's earlier proposals did not fit this particular project, " +
		"not that the author acted in bad faith",
		"the author's prior merged and closed submission counts were not available",
		func(in ProvenanceInput) bool { return in.PriorMergedCount != nil && in.PriorClosedCount != nil }, mergedRatio},
	{"body-shape-similarity", "a repeated or templated description is what an author fixing the same class of issue across several places looks like, " +
		"which most maintainers welcome",
		"this submission's description or the author's other recent descriptions were not available",
		func(in ProvenanceInput) bool { return in.ThisBody != nil && in.RecentBodies != nil },
		func(in ProvenanceInput) (bool, string) {
			shape := bodyShape(*in.ThisBody)
			if shape != "" && slices.ContainsFunc(*in.RecentBodies, func(b string) bool { return bodyShape(b) == shape }) {
				return true, "this submission's description is near-identical in shape to another of the author's recent submissions"
			}
			return false, "this submission's description does not match the shape of the author's other recent submissions"
		}},
	{"commit-signature", "most contributors do not sign their commits; this is the ordinary case, not a marker of automation",
		"whether this submission's commits carry a signature was not available",
		func(in ProvenanceInput) bool { return in.CommitsSigned != nil },
		func(in ProvenanceInput) (bool, string) {
			if *in.CommitsSigned {
				return false, "this submission's commits carry a signature"
			}
			return true, "this submission's commits do not carry a signature"
		}},
	{"build-and-dependency-paths-touched", "touching build or dependency configuration is very often exactly the intended, legitimate change",
		"this submission's changed paths were not available",
		func(in ProvenanceInput) bool { return in.ChangedPaths != nil }, buildPaths},
}

func rounded(d time.Duration) string {
	switch d = d.Abs(); {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func mergedRatio(in ProvenanceInput) (bool, string) {
	merged, total := *in.PriorMergedCount, *in.PriorMergedCount+*in.PriorClosedCount
	if total == 0 {
		return false, "this author has no prior submissions on record to compute a merged/closed ratio from"
	}
	ratio := float64(merged) / float64(total)
	return total >= 3 && ratio < 0.2,
		fmt.Sprintf("%d of this author's %d prior submissions on record were merged (%.0f%%)", merged, total, ratio*100)
}

// bodyShape ignores case, white space and which digits a text holds.
func bodyShape(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return '#'
		case strings.ContainsRune(" \n\t\r", r):
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(s)))
}

var buildMarkers = []string{".github/workflows/", "dockerfile", "docker-compose", "package-lock.json", "yarn.lock", "pnpm-lock.yaml",
	"go.sum", "go.mod", "gemfile.lock", "requirements.txt", "poetry.lock", "install.sh", "makefile"}

func buildPaths(in ProvenanceInput) (bool, string) {
	var hits []string
	for _, p := range *in.ChangedPaths {
		if slices.ContainsFunc(buildMarkers, func(m string) bool { return strings.Contains(strings.ToLower(p), m) }) {
			hits = append(hits, p)
		}
	}
	if len(hits) == 0 {
		return false, "this diff does not touch continuous-integration configuration, dependency lockfiles, install scripts or container definitions"
	}
	return true, "this diff touches continuous-integration configuration, a dependency lockfile, an install script or a container definition (" +
		strings.Join(hits, ", ") + ")"
}

// card is the text to print and the exit code its worst signal gives.
func card(in ProvenanceInput) (text string, code int) {
	var rows strings.Builder
	state := "clean"
	for _, s := range signals {
		if !s.known(in) {
			state, code = "could-not-check", kit.ExitUnverifiable
			fmt.Fprintf(&rows, "- **%s** — could-not-check: %s\n", s.name, s.missing)
			continue
		}
		notable, detail := s.read(in)
		if !notable {
			fmt.Fprintf(&rows, "- %s — %s\n", s.name, detail)
			continue
		}
		fmt.Fprintf(&rows, "- **%s** — %s. Ordinary explanation: %s\n", s.name, detail, s.ordinary)
		if code == 0 {
			state, code = "flagged", 1
		}
	}
	return "## Contributor provenance probe\n\nState: " + state + "\n\nFacts observed about this submission's shape and timing — never about the person:\n\n" +
		rows.String() + "\nThis card describes the shape of this submission; it is not a judgement of the change, and the change is reviewed on its merits.\n", code
}
