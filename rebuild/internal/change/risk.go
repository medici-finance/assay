package change

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/topology"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const unreadableBrief = " — unverifiable, fail closed (a declared brief that cannot be read is not clean)"

// impliesTrailer reports whether a malformed set of trailers has one of these kinds.
func impliesTrailer(err error, kinds ...workref.TrailerKind) bool {
	var mixed *workref.MixedError
	var twice *workref.DuplicateError
	switch {
	case errors.As(err, &mixed):
		return slices.ContainsFunc(kinds, mixed.Has)
	case errors.As(err, &twice):
		return slices.Contains(kinds, twice.Kind)
	}
	return false
}

func splitLooseBrief(v string) (stream, number string, ok bool) {
	parts := strings.Split(v, "/")
	if strings.Contains(v, ":") {
		parts = strings.Split(v, ":")
		parts = parts[len(parts)-2:]
	}
	if len(parts) != 2 {
		return "", "", false
	}
	stream, number = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	return stream, number, stream != "" && number != "" && strings.Trim(number, "0123456789") == ""
}

// BriefRisk says why the brief that a pull request delivers makes it risky, or "". A brief that cannot be read does.
func BriefRisk(repo, body string) string {
	ts, err := workref.ParseTrailers(body)
	if err != nil {
		var both *workref.BothError
		if errors.As(err, &both) || impliesTrailer(err, workref.TrailerBrief, workref.TrailerCrossRepoBrief) {
			return "the PR body's trailer set is malformed (" + err.Error() +
				") and a Brief: trailer is implicated — the owning brief cannot be identified" + unreadableBrief
		}
		return ""
	}
	if len(ts) == 0 {
		return ""
	}
	value := strconv.Quote(ts[0].Value)
	switch ts[0].Kind {
	case workref.TrailerCrossRepoBrief:
		return "owning brief " + value + " is homed in another repo (Cross-repo-brief:) — its gate/risk declaration is not readable from " +
			repo + "'s stream root" + unreadableBrief
	case workref.TrailerBrief:
		return deliveredRisk(repo, ts[0].Value)
	}
	return ""
}

func deliveredRisk(repo, value string) string {
	stream, number, ok := splitLooseBrief(value)
	if !ok {
		return "owning brief trailer " + strconv.Quote(value) + " does not name a resolvable <stream>/<NN>" + unreadableBrief
	}
	owning := "owning brief " + stream + "/" + number
	root := kit.RootFor(repo)
	if root == "" {
		return owning + " is declared but this process has no configured stream root for " + repo + " — the brief could not be consulted" + unreadableBrief
	}
	files, _ := filepath.Glob(filepath.Join(root, "docs", "streams", stream, "brief-"+number+"-*.md"))
	if len(files) == 0 {
		return owning + " is declared but no brief file resolves under " + repo + "'s configured stream root" + unreadableBrief
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		return owning + " resolved to a file that could not be read (" + err.Error() + ")" + unreadableBrief
	}
	reason, readable := DeclaredRisk(string(raw))
	if !readable {
		return owning + " has no parseable frontmatter fence — its gate/risk declaration cannot be read" + unreadableBrief
	}
	return reason
}

// DeclaredRisk is the risk that a brief's frontmatter declares, or "", and whether the frontmatter was readable.
func DeclaredRisk(content string) (reason string, readable bool) {
	block := briefdoc.Frontmatter(content)
	if block == "" {
		return "", false
	}
	f, err := briefdoc.ParseFields(block)
	if err != nil {
		return "owning brief frontmatter unreadable: " + err.Error(), false
	}
	if strings.EqualFold(f.Values["gate"], "human") {
		return "owning brief is human-gated (gate: human)", true
	}
	for i, yes := range []bool{f.Risk.Regulatory, f.Risk.Customer, f.Risk.Irreversible, f.Risk.SensitiveData} {
		if yes {
			return "owning brief declares risk: " + briefdoc.RiskKeys()[i] + " = yes", true
		}
	}
	return "", true
}

// AuthorsRisk says why the claim of a pull request to only write briefs does not stand, or "".
func AuthorsRisk(body string, files []forge.ChangedFile) string {
	ts, err := workref.ParseTrailers(body)
	if err != nil {
		var twice *workref.DuplicateError
		switch {
		case !impliesTrailer(err, workref.TrailerAuthors):
			return ""
		case errors.As(err, &twice):
			return "the PR body carries a duplicate Authors: trailer — its authoring claim cannot be verified" + unreadableBrief
		}
		return "the PR body's trailer set is malformed (" + err.Error() +
			") and an Authors: trailer is implicated — its authoring claim cannot be verified" + unreadableBrief
	}
	if len(ts) == 0 || ts[0].Kind != workref.TrailerAuthors {
		return ""
	}
	ids, err := workref.SplitAuthors(ts[0].Value)
	if err != nil {
		return "the Authors: trailer " + strconv.Quote(ts[0].Value) + " does not parse (" + err.Error() +
			") — its authoring claim cannot be verified" + unreadableBrief
	}
	for _, id := range ids {
		if !AuthoringOnly(id, files) {
			return "the PR body carries `Authors: " + strings.Join(ids, ", ") + "` but the diff is not provably authoring-only for " + id +
				" — unverifiable, fail closed (an Authors: claim the diff does not back is not clean)"
		}
	}
	return ""
}

// PathRisk says why the files that a pull request changes make it risky, or "".
func PathRisk(repo string, files []string) string {
	touches := "touches a security path for " + repo
	switch vis := kit.RepoVisibility(repo); {
	case !kit.IsAllowedRepo(repo):
		return "repo is outside the fixed desk set — no policy, fail closed"
	case vis == kit.VisibilityPublic:
		return "PUBLIC repo — every PR on a public repo is risk-classed"
	case vis == kit.VisibilityInternal:
		return "INTERNAL repo — visible instance-wide, so risk-classed exactly like a public repo"
	case vis != kit.VisibilityPrivate:
		return "repo visibility is not stated in the compiled-in policy — fail closed"
	case len(files) == 0:
		return "no changed files could be read for this PR — fail closed"
	case slices.ContainsFunc(files, func(f string) bool { return strings.TrimSpace(f) == "" }):
		return touches
	}
	var reasons []string
	if slices.ContainsFunc(files, func(f string) bool {
		return slices.ContainsFunc(riskPaths(repo), func(pattern string) bool { return matchRiskPath(pattern, f) })
	}) {
		reasons = append(reasons, touches)
	}
	if why := riskCallout(repo, files); why != "" {
		reasons = append(reasons, why)
	}
	return strings.Join(reasons, "; ")
}

func riskPaths(repo string) []string {
	out := []string{"secrets/", ".github/workflows/", "k8s/*/rbac.yaml"}
	for _, r := range topology.Repos {
		if r.Slug == repo {
			out = append(out, r.RiskPaths...)
		}
	}
	return slices.DeleteFunc(append(out, kit.EffectiveConfig().RiskExtra...), func(p string) bool { return strings.TrimSpace(p) == "" })
}

// matchRiskPath takes a pattern whose segments are literal or "*". One that ends in a slash covers what is below it.
func matchRiskPath(pattern, path string) bool {
	pattern = strings.TrimSpace(pattern)
	want, have := strings.Split(strings.Trim(pattern, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(have) < len(want) || !strings.HasSuffix(pattern, "/") && len(have) != len(want) {
		return false
	}
	for i, w := range want {
		if w != "*" && w != have[i] {
			return false
		}
	}
	return true
}

// riskCallout asks the operator's own classifier, when there is one. One that does not answer counts as a yes.
func riskCallout(repo string, files []string) string {
	path := strings.TrimSpace(kit.EffectiveConfig().RiskCallout)
	if path == "" {
		return ""
	}
	name := fmt.Sprintf("ASSAY_RISK_CALLOUT %q", path)
	ask, err := json.Marshal(struct {
		Repo         string   `json:"repo"`
		ChangedFiles []string `json:"changedFiles"`
	}{repo, files})
	if err != nil {
		return fmt.Sprintf("ASSAY_RISK_CALLOUT request could not be encoded: %v — fail closed", err)
	}
	res, err := kit.Callout{Path: path}.Run(string(ask), "classify")
	if err != nil {
		why, failed := strings.CutPrefix(err.Error(), fmt.Sprintf("callout %q failed: ", path))
		if failed && res.Stderr != "" {
			why += "; stderr: " + clip(res.Stderr)
		}
		why = strings.TrimPrefix(why, fmt.Sprintf("callout %q did ", path))
		if strings.HasPrefix(why, "not answer within ") {
			why = "did " + why
		}
		return fmt.Sprintf("%s did not answer: %s — fail closed", name, why)
	}
	type riskCalloutResponse struct { // the name shows in decoding errors
		RiskClassed bool   `json:"riskClassed"`
		Reason      string `json:"reason"`
	}
	var answer riskCalloutResponse
	if err := json.Unmarshal([]byte(res.Stdout), &answer); err != nil {
		got := res.Stdout
		if got == "" {
			got = "(empty)"
		}
		return fmt.Sprintf("%s printed unparseable output %q: %v — fail closed", name, clip(got), err)
	}
	switch why := strings.TrimSpace(answer.Reason); {
	case !answer.RiskClassed:
		return ""
	case why == "":
		return "ASSAY_RISK_CALLOUT flagged this diff (no reason given)"
	case why == "not risk-classed":
		return "risk-classed (no reason given)"
	default:
		return why
	}
}

func clip(s string) string {
	const most = 200
	if s = strings.ReplaceAll(s, "\n", " "); len(s) > most {
		return s[:most] + "…"
	}
	return s
}
