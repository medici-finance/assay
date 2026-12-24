package forge

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

// A message about an answer of the wrong shape prints Go's name for the type it was read into. Those names are part of
// the messages people search for, so types keep the ones they have always had, with the package they were in.

// answers names what each repository query is read into.
var answers = map[string]string{
	"open-changes": "deskkit.ghOpenChangesEnvelope",
	"review-queue": "deskkit.ghOpenChangesEnvelope",
	"issue-events": "deskkit.ghIssueEventsRespWire",
	"comments":     "deskkit.ghCommentsRespWire",
	"list-changes": inEnvelope("struct", `PullRequests struct { `+pageShape+`; Nodes []deskkit.ghListChangeNode "json:\"nodes\"" } "json:\"pullRequests\""`),
	"list-issues": inEnvelope("*struct", `Issues struct { `+pageShape+`; Nodes []struct { Number int "json:\"number\""; Title string "json:\"title\""; `+
		`State string "json:\"state\""; CreatedAt string "json:\"createdAt\""; ClosedAt string "json:\"closedAt\""; URL string "json:\"url\""; `+
		`Labels struct { Nodes []struct { Name string "json:\"name\"" } "json:\"nodes\""; PageInfo deskkit.gqlPageInfo "json:\"pageInfo\"" } "json:\"labels\""; `+
		`Author *deskkit.gqlActor "json:\"author\"" } "json:\"nodes\"" } "json:\"issues\""`),
	"issue-state-events": inEnvelope("*struct", `Issue *struct { TimelineItems struct { PageInfo deskkit.gqlPageInfo "json:\"pageInfo\""; `+
		`Nodes []struct { Typename string "json:\"__typename\""; CreatedAt string "json:\"createdAt\""; Actor *deskkit.gqlActor "json:\"actor\"" } `+
		`"json:\"nodes\"" } "json:\"timelineItems\""; ClosedBy struct { PageInfo deskkit.gqlPageInfo "json:\"pageInfo\""; `+
		`Nodes []struct { Number int "json:\"number\""; State *string "json:\"state\""; Merged *bool "json:\"merged\""; `+
		`Repository *struct { NameWithOwner string "json:\"nameWithOwner\"" } "json:\"repository\""; Author *deskkit.gqlActor "json:\"author\"" } `+
		`"json:\"nodes\"" } "json:\"closedByPullRequestsReferences\"" } "json:\"issue\""`),
}

const pageShape = `PageInfo struct { HasNextPage bool "json:\"hasNextPage\""; EndCursor string "json:\"endCursor\"" } "json:\"pageInfo\""`

func inEnvelope(kind, fields string) string {
	return `struct { Data struct { Repository ` + kind + ` { ` + fields + ` } "json:\"repository\"" } "json:\"data\""; ` +
		`Errors []struct { Message string "json:\"message\"" } "json:\"errors\"" }`
}

type renamed struct {
	reflect.Type
	name string
}

func (r renamed) String() string { return r.name }

// typeNamed puts the known type name into an error of the JSON decoder; root, when set, replaces the outermost type's.
func typeNamed(err error, root string) error {
	var bad *json.UnmarshalTypeError
	if !errors.As(err, &bad) {
		return err
	}
	out := *bad
	name := strings.ReplaceAll(bad.Type.String(), "forge.", "deskkit.")
	if _, short, _ := strings.Cut(root, "."); root == "" {
	} else if out.Field == "" {
		name = root
	} else if out.Struct = short; root[0] == '[' || strings.HasPrefix(root, "struct") {
		out.Struct = ""
	}
	out.Type = renamed{bad.Type, name}
	*bad = out
	return err
}
