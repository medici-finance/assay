// Package forgelabels keeps the label set every fleet project carries, and creates or checks it over a bare HTTP client.
package forgelabels

import (
	"slices"
	"strings"
)

type Label struct{ Name, Color, Description string }

var roleNouns = [][2]string{
	{"desk", "the process desk (the-desk)"},
	{"worker", "a worker (worker-desk)"},
	{"reviewer", "the reviewer desk (review-desk)"},
	{"verifier", "the verify desk (verify-desk)"},
	{"issue-loop", "the intake/issue loop (intake-desk)"},
	{"intake-loop", "the intake loop"},
}

// DocumentedRoles are the roles the handbook names, in its order.
func DocumentedRoles() (roles []string) {
	for _, r := range roleNouns {
		roles = append(roles, r[0])
	}
	return roles
}

func noun(role string) string {
	for _, r := range roleNouns {
		if r[0] == role {
			return r[1]
		}
	}
	return "the " + role + " role (roster-bound)"
}

func Canonical(roles []string) []Label {
	roles = NormalizeRoles(roles)
	out := []Label{{"review-request", "d4c5f9", "dispatch token: a review session picks this up, runs the skill, posts the verdict"}}
	for _, r := range roles {
		by := noun(r)
		if r == "intake-loop" {
			by += " (roster-bound; no skill stamps it yet)"
		}
		out = append(out, Label{"raised-by:" + r, "BFDADC", "filed by " + by})
	}
	for _, r := range roles {
		out = append(out, Label{"to:" + r, "C2E0C6", "addressed to " + noun(r) + ": its inbox sweep picks this up"})
	}
	return append(out,
		Label{"authorization-needed", "FBCA04", "review lane has not approved at head — waiting on a reviewer verdict / open findings"},
		Label{"approval-needed", "5319E7", "review lane fully approved; flipped ready — waiting on the human's merge approval"})
}

func NormalizeRoles(roles []string) (out []string) {
	for _, r := range roles {
		if r = strings.ToLower(strings.TrimSpace(r)); r != "" && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func ParseRoles(raw string) ([]string, error) {
	roles := NormalizeRoles(strings.Split(raw, ","))
	for _, r := range roles {
		if strings.Trim(r, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return nil, &RoleError{r}
		}
	}
	if len(roles) == 0 {
		return nil, &RoleError{}
	}
	return roles, nil
}

type RoleError struct{ Role string }

func (e *RoleError) Error() string {
	if e.Role == "" {
		return "--roles names no role (want a comma-separated list of the roster's role= names, e.g. desk,worker,reviewer)"
	}
	return "--roles: " + e.Role + " is not a role name (letters, digits and '-' only — the roster's role= names)"
}
