package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A page with room left is not the last one while the forge names another.
func TestListsFollowTheNextPage(t *testing.T) {
	const entry = `{"id":1,"state":"APPROVED","name":"x","filename":"f","event":"labeled","label":{"name":"x"},"context":"c"}`
	entries := func(n int) string { return "[" + strings.TrimSuffix(strings.Repeat(entry+",", n), ",") + "]" }
	for name, c := range map[string]struct {
		read    func(c *ghClient) (int, error)
		counted bool // the caller compares what it got with a count the forge gives
	}{
		"reviews":  {read: func(c *ghClient) (int, error) { l, err := c.listReviews(1); return len(l), err }},
		"timeline": {read: func(c *ghClient) (int, error) { l, err := c.listLabelEvents(1); return len(l), err }},
		"labels":   {read: func(c *ghClient) (int, error) { l, err := c.listLabels(1); return len(l), err }},
		"comments": {read: func(c *ghClient) (int, error) { l, err := c.listChangeComments(1); return len(l), err }},
		"files":    {read: func(c *ghClient) (int, error) { l, err := c.listFiles(1); return len(l), err }, counted: true},
		"statuses": {read: func(c *ghClient) (int, error) { l, err := c.combinedStatusAt("a"); return len(l.Statuses), err }, counted: true},
		"runs":     {read: func(c *ghClient) (int, error) { l, err := c.checkRunsAt("a"); return len(l.CheckRuns), err }, counted: true},
		"suites":   {read: func(c *ghClient) (int, error) { l, err := c.checkSuitesAt("a"); return len(l.Suites), err }, counted: true},
	} {
		for _, endless := range []bool{false, true} {
			client := bodyCapClient(t, func(w http.ResponseWriter, r *http.Request) {
				page := entries(1)
				if endless || r.URL.Query().Get("page") == "1" {
					w.Header().Set("Link", `<https://example.invalid/?page=2>; rel="next"`)
				}
				if strings.Contains(r.URL.Path, "/commits/") {
					page = `{"statuses":` + page + `,"check_runs":` + page + `,"check_suites":` + page + `}`
				}
				_, _ = io.WriteString(w, page)
			})
			n, err := c.read(client)
			switch {
			case !endless && (err != nil || n != 2):
				t.Errorf("%s: %d entries of two pages, %v", name, n, err)
			case endless && (err != nil) == c.counted:
				t.Errorf("%s without an end: %d entries, %v", name, n, err)
			case endless && !c.counted && name != "comments" && deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable:
				t.Errorf("%s without an end: %v", name, err)
			}
		}
	}
}
