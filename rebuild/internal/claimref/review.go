package claimref

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// ReviewFamilies lists the refs that a claim to review a change starts with, by the short and the full repository name.
func ReviewFamilies(repo string, number int) (families []string) {
	if strings.TrimSpace(repo) == "" || number <= 0 {
		return nil
	}
	for _, label := range []string{kit.RepoShortLabel(repo), repo[strings.LastIndex(repo, "/")+1:]} {
		if label = strings.TrimSpace(label); label != "" {
			families = append(families, fmt.Sprintf("%s%s--pr-%d", Prefix, label, number))
		}
	}
	return slices.Compact(families)
}

// InFamily reports the ref itself, or one of its lanes.
func InFamily(family, ref string) bool {
	lane, ok := strings.CutPrefix(strings.TrimSpace(ref), family)
	return ok && (lane == "" || strings.HasPrefix(lane, "--"))
}

// CheckReviewKey refuses a claim that is not for a review of this change.
func CheckReviewKey(key, repo string, number int) error {
	families := ReviewFamilies(repo, number)
	if _, err := forge.RefPath(Prefix + key); err == nil && !strings.Contains(key, "/") && slices.ContainsFunc(families, func(family string) bool {
		return InFamily(family, Prefix+key) && Prefix+key != family+"--"
	}) {
		return nil
	}
	return kit.Refusedf("review claim key %q does not belong to %s#%d; expected one of [%s] with an optional --<lane> suffix. "+
		"Unconfigured historical prefixes require an explicit alias mapping; no claim was acquired or renamed",
		key, repo, number, strings.Join(families, ", "))
}

// SecuritySegment marks the claim of the security lane.
const SecuritySegment = "security"

func IsSecurityKey(key string, number int) bool {
	mark := fmt.Sprintf("--pr-%d", number)
	i := strings.LastIndex(key, mark)
	if i < 0 {
		return false
	}
	lane := key[i+len(mark):]
	return strings.HasPrefix(lane, "--") && slices.ContainsFunc(strings.Split(lane, "--"), func(s string) bool { return strings.EqualFold(s, SecuritySegment) })
}

// ReviewLane is the lane of a review claim that names no other or only that one, "" for any other claim.
func ReviewLane(key, repo string, pr int) string {
	for _, id := range ReviewFamilies(repo, pr) {
		id = strings.TrimPrefix(id, Prefix)
		switch strings.TrimSpace(key) {
		case id, id + "--correctness":
			return "correctness"
		case id + "--security":
			return "security"
		}
	}
	return ""
}
