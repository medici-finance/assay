// Package topology is the compiled statement of this cell's repositories, Apps and labels. It authorises nothing.
package topology

const (
	SourceFile  = "topology.yaml"
	Cell        = "assay"
	ReleaseRepo = "medici-finance/assay"
)

type Repo struct {
	Slug, Visibility, Relationship string
	CIRequired                     bool
	Root                           string
	RiskPaths                      []string
}

// Repos are sorted by slug.
var Repos = []Repo{
	{Slug: "example-org/example-k8s", Visibility: "public", Relationship: "upstream", CIRequired: true,
		RiskPaths: []string{"base/", "deploy/", "admin/", "hack/", ".github/workflows/"}},
	{Slug: "example-org/tracker", Visibility: "unknown", Relationship: "owned", CIRequired: true, Root: "."},
	{Slug: ReleaseRepo, Visibility: "public", Relationship: "owned", CIRequired: true, Root: "../assay",
		RiskPaths: []string{"tools/desk/internal/deskkit/", "tools/desk/cmd/deskpost/", "tools/desk/cmd/deskboard/",
			"tools/desk/cmd/desktoken/", "tools/desk/cmd/deskpushguard/", "tools/desk/cmd/writeguard/"}},
}

var AppRoles = []string{"desk", "reviewer", "verifier", "worker"}

// Labels that show an item's state in the system, and those that mean a human owes a decision.
var (
	StateLabels    = []string{"verify-gate", "live-verify", "needs-decision", "review-request", "needs-human"}
	DecisionLabels = []string{"needs-decision", "needs-human", "question"}
)
