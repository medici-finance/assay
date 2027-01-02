package deskkit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// GitHub names the next page of open issues by a cursor as well as by a number. The walk sends the
// cursor back on its own route, so an issue that closes between the pages hides no other.
// regression: class open-walk
func TestListOpenIssuesFollowsTheCursor(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.Query().Get("page")+"/"+r.URL.Query().Get("after"))
		if r.URL.Query().Get("after") == "" {
			w.Header().Set("Link", `<https://elsewhere.invalid/x?state=open&per_page=100&after=Y3Vyc29yOnYyOg%3D%3D&page=2>; rel="next", <https://elsewhere.invalid/x?after=wrong&page=9>; rel="last"`)
			_, _ = fmt.Fprint(w, "["+issueJSON(3)+","+issueJSON(2)+"]")
			return
		}
		_, _ = fmt.Fprint(w, "["+issueJSON(1)+"]")
	}))
	defer srv.Close()
	got, err := (&GitHubForge{Token: "stub", BaseURL: srv.URL}).ListOpenIssues(ForgeRepo{Owner: "o", Name: "r"})
	if err != nil || len(got) != 3 {
		t.Fatalf("%d issues, %v; want 3", len(got), err)
	}
	want := []string{"/repos/o/r/issues?1/", "/repos/o/r/issues?2/Y3Vyc29yOnYyOg=="}
	if fmt.Sprint(asked) != fmt.Sprint(want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
}
