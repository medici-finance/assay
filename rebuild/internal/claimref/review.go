package claimref

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// reviewFamilies are the claim ids a review of one change may start with: by the repository's short label and by its name.
func reviewFamilies(repo string, pr int) (families []string) {
	if strings.TrimSpace(repo) == "" || pr <= 0 {
		return nil
	}
	for _, label := range []string{kit.RepoShortLabel(repo), repo[strings.LastIndex(repo, "/")+1:]} {
		id := fmt.Sprintf("%s--pr-%d", strings.TrimSpace(label), pr)
		if strings.TrimSpace(label) != "" && !slices.Contains(families, id) {
			families = append(families, id)
		}
	}
	return families
}

// CheckReviewKey refuses a claim id that is not one for a review of this change, with or without a --<lane> at its end.
func CheckReviewKey(key, repo string, pr int) error {
	families := reviewFamilies(repo, pr)
	if _, err := forge.RefPath(strings.TrimPrefix(Prefix+key, "refs/")); err == nil && !strings.Contains(key, "/") {
		for _, id := range families {
			if rest, ok := strings.CutPrefix(key, id); ok && (rest == "" || strings.HasPrefix(rest, "--") && rest != "--") {
				return nil
			}
		}
	}
	for i, id := range families {
		families[i] = Prefix + id
	}
	return kit.Refusedf("review claim key %q does not belong to %s#%d; expected one of [%s] with an optional --<lane> suffix. "+
		"Unconfigured historical prefixes require an explicit alias mapping; no claim was acquired or renamed",
		key, repo, pr, strings.Join(families, ", "))
}

// ReviewLane is the lane of a review claim that names no other or only that one, "" for any other claim.
func ReviewLane(key, repo string, pr int) string {
	for _, id := range reviewFamilies(repo, pr) {
		switch strings.TrimSpace(key) {
		case id, id + "--correctness":
			return "correctness"
		case id + "--security":
			return "security"
		}
	}
	return ""
}

// IsSecurity is whether a claim key on a change has the security lane among its suffixes, whatever repository it names.
func IsSecurity(key string, pr int) bool {
	marker := fmt.Sprintf("--pr-%d", pr)
	i := strings.LastIndex(key, marker)
	if i < 0 {
		return false
	}
	suffix := strings.Split(key[i+len(marker):], "--")
	return suffix[0] == "" && slices.ContainsFunc(suffix, func(s string) bool { return strings.EqualFold(s, "security") })
}
