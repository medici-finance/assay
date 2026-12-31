package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// TestExternalPrereqBoardRow — `deskboard actions` carries the standing rejection's own
// declaration from the review body to the row: EXTERNAL-PREREQ-REVIEW while the last rejection
// at the head declares a prerequisite, SUSPECT-APPROVAL once a later one declares none.
//
// regression: #3715
func TestExternalPrereqBoardRow(t *testing.T) {
	const repo, head = "example-org/tracker", "deadbeefcafe"
	at := func(state, body, when string) review {
		var r review
		r.User.Login = reviewerBotDisplay()
		r.State, r.CommitID, r.Body, r.SubmittedAt = state, head, body, when
		return r
	}
	declared := at("CHANGES_REQUESTED", "External-Prereq-Only: waiting on example-org/tracker#42", "2026-07-14T18:00:00Z")
	undeclared := at("CHANGES_REQUESTED", "The retry loop never exits.", "2026-07-14T18:10:00Z")
	approve := at("APPROVED", "The prerequisite landed.", "2026-07-14T18:20:00Z")

	for _, tc := range []struct {
		name    string
		reviews []review
		want    string
	}{
		{"declared rejection", []review{declared, approve}, actExternalPrereqReview},
		{"later rejection declares none", []review{declared, undeclared, approve}, actSuspectApproval},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.reviews)
			if err != nil {
				t.Fatal(err)
			}
			installFakeGH(t)
			t.Setenv("DESKBOARD_GH_PR_REPO", repo)
			t.Setenv("DESKBOARD_GH_PRLIST_JSON",
				`[{"number":17,"title":"grant deck","isDraft":true,"author":{"login":"app/assay-worker-app"},`+
					`"headRefOid":"`+head+`","mergeStateStatus":"CLEAN","statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS","name":"ci"}]}]`)
			t.Setenv("DESKBOARD_GH_REVIEWS_JSON", string(raw))

			var out, errb bytes.Buffer
			if code := run([]string{"actions"}, &out, &errb); code != deskkit.ExitOK {
				t.Fatalf("run(actions) = exit %d, stderr=%s", code, errb.String())
			}
			var rep actionsReport
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatalf("parsing actions JSON: %v\n%s", err, out.String())
			}
			for _, r := range rep.Rows {
				if r.Number == 17 {
					if r.Action != tc.want {
						t.Errorf("action = %s, want %s", r.Action, tc.want)
					}
					return
				}
			}
			t.Fatal("no row for the pull request")
		})
	}
}
