package deskkit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
)

func issuePage(total int, more bool, newest string, nodes ...string) string {
	return fmt.Sprintf(`{"data":{"repository":{"nameWithOwner":"o/r","newest":{"nodes":[{"updatedAt":"%s"}]},"issues":{"totalCount":%d,"pageInfo":{"hasNextPage":%t,"endCursor":"next"},"nodes":[%s]}}}}`,
		newest, total, more, strings.Join(nodes, ","))
}

func issueNode(n int, state, updated string) string {
	return fmt.Sprintf(`{"number":%d,"title":"t","state":"%s","createdAt":"2026-10-0%dT00:00:00Z","updatedAt":"%s","author":{"login":"app","databaseId":%d,"__typename":"Bot"}}`, n, state, n, updated, n-1)
}

// TestOpenIssueListing pins what a full walk asks for, when it counts as complete and which moment
// its watermark names.
func TestOpenIssueListing(t *testing.T) {
	const early, late = "2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z"
	first := issuePage(2, true, early, issueNode(1, "OPEN", early))
	second := issuePage(2, false, late, issueNode(2, "OPEN", late))
	for _, c := range []struct {
		name     string
		replies  []string
		complete bool
		failed   bool
	}{
		{name: "complete", replies: []string{first, second, issuePage(1, false, late, issueNode(2, "OPEN", late))}, complete: true},
		{name: "complete, no change since", replies: []string{first, second, issuePage(0, false, late)}, complete: true},
		{name: "one closed and no other opened", replies: []string{first, second, issuePage(1, false, late, issueNode(1, "CLOSED", late))}},
		{name: "one opened after the walk", replies: []string{first, second, issuePage(1, false, late, issueNode(3, "OPEN", late))}},
		{name: "fewer rows than the total", replies: []string{first, issuePage(2, false, late)}},
		{name: "a repeated issue", replies: []string{first, issuePage(2, false, late, issueNode(1, "OPEN", early))}},
		{name: "a closed issue in an open list", replies: []string{issuePage(1, false, early, issueNode(1, "CLOSED", early))}, failed: true},
		{name: "an error beside data", replies: []string{strings.Replace(first, `{"data"`, `{"errors":[{"type":"FORBIDDEN"}],"data"`, 1)}, failed: true},
		{name: "another repository", replies: []string{strings.Replace(first, "o/r", "o/other", 1)}, failed: true},
		{name: "no page end", replies: []string{strings.Replace(first, `"hasNextPage":true,`, "", 1)}, failed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			served := 0
			f := newNativeFixture(t, ForgeGitHub, mirror.Issues, func(w http.ResponseWriter, r *http.Request) {
				var q mirrorIssueRequest
				if json.NewDecoder(r.Body).Decode(&q) != nil || r.URL.Path != "/graphql" || q.Query != mirrorIssueQuery || strings.Contains(q.Query, "body") {
					t.Error("not the bodyless issue query")
				}
				if served%len(c.replies) == 2 {
					if fmt.Sprint(q.Variables.States) != "[OPEN CLOSED]" || q.Variables.Since == nil || *q.Variables.Since != "2026-11-01T00:00:01Z" || q.Variables.After != nil {
						t.Errorf("the check after a walk asked %+v", q.Variables)
					}
				} else if fmt.Sprint(q.Variables.States) != "[OPEN]" || q.Variables.Since != nil {
					t.Error("a full walk must ask for open issues only, without a bound")
				}
				_, _ = io.WriteString(w, c.replies[served%len(c.replies)])
				served++
			})
			f.authority.capacity = 32
			source, err := NewGitHubOpenIssueMirrorIngestSource(f.source.source, f.admission.ID(), "native-source", f.clock.Now, f.authority)
			if err != nil {
				t.Fatal(err)
			}
			got, err := source.Scan(context.Background(), f.admission, f.scope, f.plan)
			if (err != nil) != c.failed || got.Complete != c.complete || !c.complete && len(got.Records) != 0 {
				t.Fatalf("complete=%t records=%d err=%v", got.Complete, len(got.Records), err)
			}
			if !c.complete {
				if !c.failed && (got.Failure != mirror.Truncated || served != mirrorIssueWalks*len(c.replies)) {
					t.Fatalf("an unsettled list: failure %q after %d requests", got.Failure, served)
				}
				return
			}
			if want, _ := time.Parse(time.RFC3339, early); !got.ObservedUpTo.Equal(want) {
				t.Fatalf("watermark %s is not the start of the walk", got.ObservedUpTo)
			}
			if row := got.Records[slices.IndexFunc(got.Records, func(o mirror.Observation) bool { return o.ID.Number == 1 })]; len(got.Records) != 2 || row.BodyKnown || row.Labels != nil || row.Author.Login != "app[bot]" || row.Author.ID != "" {
				t.Fatalf("unexpected row %+v", row)
			}
		})
	}
}
