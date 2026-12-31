package livecopy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/client"
	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/service"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
)

type answer func(*http.Request) (*http.Response, error)

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) { return a(r) }

// TestReaderChecksWhichCopyAnswered — the reader takes rows only from the copy that says it lists
// open issues. Another stored copy can be complete, current and in scope and still count closed
// issues another way, so its name alone must refuse it.
func TestReaderChecksWhichCopyAnswered(t *testing.T) {
	id := mirror.RepositoryID{Provider: mirror.GitHub, Host: "github.com", Path: "example-org/tracker"}
	scope := service.Scope{Repositories: []mirror.RepositoryID{id}, AdmissionID: "admission", AccessEpoch: "access-1", CallerID: "reader", RepresentedActor: "actor"}
	read := func(name string) (OpenIssues, error) {
		now := time.Now().UTC()
		c, err := client.New(client.Config{Endpoint: "http://127.0.0.1/", Scope: scope, Timeout: time.Minute, Transport: answer(func(r *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			q, err := service.DecodeMirrorPageRequest(body)
			if err != nil {
				return nil, err
			}
			complete := true
			reply, err := service.EncodeMirrorPageResponse(service.MirrorPageResponse{Schema: service.MirrorPageSchema, ID: q.Query.ID, Scope: q.Query.Scope, Repository: id, Kind: mirror.Issues,
				Metadata: service.Metadata{State: service.Confirmed, Complete: &complete, Freshness: "fresh", Source: &service.Provenance{Source: name, Version: "1", Revision: "7", ObservedAt: now}},
				Page: &service.MirrorPage{Snapshot: mirror.Snapshot{Version: "7", Scope: mirror.Scope{Repository: id, Kind: mirror.Issues, AdmissionID: scope.AdmissionID},
					Coverage: mirror.Coverage{State: mirror.Complete, LastAttempted: now, LastComplete: now, LastInventory: now},
					Records:  []mirror.Observation{{ID: mirror.RecordID{Repository: id, Kind: "issue", Number: 3}, State: "open", InInventory: true, UpdatedAt: now.Truncate(time.Second), ObservedAt: now}}}}}, q)
			if err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(reply)), ContentLength: int64(len(reply)), Request: r}, nil
		})})
		if err != nil {
			t.Fatal(err)
		}
		out, restart, err := traverse(context.Background(), c, scope, id, time.Hour.Milliseconds())
		if restart {
			t.Fatal("asked for a restart")
		}
		return out, err
	}
	if out, err := read(deskkit.MirrorOpenIssuesProvenance); err != nil || len(out.Issues) != 1 || out.Issues[0].Number != 3 {
		t.Fatal("the open-issue copy was refused", out, err)
	}
	if out, err := read("postgres-mirror-snapshot-v1"); !errors.Is(err, service.ErrInvalid) || len(out.Issues) != 0 {
		t.Fatal("another copy's rows were taken", out, err)
	}
}

// TestCausesHaveWords — a cause the server can send without a text would reach the reader as nothing.
func TestCausesHaveWords(t *testing.T) {
	for cause, lasts := range map[auth.Cause]bool{auth.CauseSpent: true, auth.CauseAnswer: true, auth.CauseUnreported: true, auth.CauseUnsettled: true, auth.CauseFull: true,
		auth.CauseClock: false, auth.CauseRefusedWalk: false} {
		if text, lasting := cause.Text(); text == "" || lasting != lasts {
			t.Errorf("%s: %q, lasting %v", cause, text, lasting)
		}
	}
	if text, lasting := auth.Cause("<unknown>").Text(); text != "" || lasting {
		t.Error("an unknown cause was given words")
	}
}
