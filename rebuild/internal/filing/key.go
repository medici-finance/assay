// Package filing says what makes two filed issues the same case, and which questions a desk may settle without a human.
package filing

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const raisedBy = "raised-by:"

var (
	caseID    = regexp.MustCompile(`^(repair|receipt)/[0-9a-f]{16}$`)
	marker    = regexp.MustCompile(`<!--\s*` + forge.FilingKeyPrefix + `:\s*(fk1/[0-9a-f]{16})\s*-->`)
	keyClaim  = regexp.MustCompile(`(?i)filing[\s_-]*key\s*:\s*fk\d+\s*/`)
	noteClaim = regexp.MustCompile(`(?i)<!--\s*desk-r3-decision`)
)

// Key is the identity of a case: the same repository, brief, raising role and case id give the same key.
func Key(repo, brief, role, id string) (string, error) {
	repo, id = strings.TrimSpace(repo), strings.TrimSpace(id)
	if !kit.ValidRepoSlug(repo) {
		return "", kit.Refusedf("refused: filing key repository %q is not an owner/name slug", repo)
	}
	canon := workref.CanonicalBriefID(strings.TrimSpace(brief))
	if canon == "" {
		return "", kit.Refusedf("refused: filing key brief %q is not a <stream>/<NN> or qualified colon brief id", brief)
	}
	role, err := kit.BoundRole(role)
	if err != nil {
		return "", err
	}
	if !caseID.MatchString(id) {
		return "", kit.Refusedf("refused: filing key case %q is not a repair/<16 hex> or receipt/<16 hex> id", id)
	}
	return "fk1/" + kit.Sha256Hex([]byte(strings.Join([]string{strings.ToLower(repo), canon, role, id}, "\x00")))[:16], nil
}

func Marker(key string) string { return "<!-- " + forge.FilingKeyPrefix + ": " + key + " -->" }

// ClaimsKey and ClaimsDecision find the two markers only a tool may write, however they are spelt.
func ClaimsKey(body string) bool { return keyClaim.MatchString(body) }

func ClaimsDecision(body string) bool { return noteClaim.MatchString(body) }

// Filed searches the open issues of one case. Those whose author is not trusted are returned apart.
func Filed(f forge.Forge, repo forge.Repo, key, role string) (found, untrusted []forge.IssueSearchResult, err error) {
	hits, err := f.SearchIssues(repo, forge.SearchIssuesInput{FilingKey: key})
	if err != nil {
		return nil, nil, err
	}
	role, err = kit.BoundRole(role)
	if err != nil || !forge.FilingKey.MatchString(key) {
		return nil, nil, nil
	}
	slices.SortStableFunc(hits, func(a, b forge.IssueSearchResult) int { return cmp.Compare(a.Number, b.Number) })
	for _, h := range hits {
		others := slices.ContainsFunc(h.Labels, func(l string) bool { return strings.HasPrefix(l, raisedBy) && l != raisedBy+role })
		marked := slices.ContainsFunc(marker.FindAllStringSubmatch(h.Body, -1), func(m []string) bool { return m[1] == key })
		switch {
		case !strings.EqualFold(strings.TrimSpace(h.State), "open") || others || !marked:
		case kit.TrustedContentAuthor(h.Author, h.AuthorID):
			found = append(found, h)
		default:
			untrusted = append(untrusted, h)
		}
	}
	return found, untrusted, nil
}

// NoteUntrusted is the line to print about each untrusted issue.
func NoteUntrusted(repo string, number int) string {
	return fmt.Sprintf("NOTICE: %s#%d carries this case's filing-key marker but its author is not trusted — ignored, not treated as the case's filing", repo, number)
}
