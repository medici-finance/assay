package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestUsage(t *testing.T) {
	for name, c := range map[string]struct {
		args        []string
		core, graph string // what is left, "" when the forge does not say
		left        int64  // -1 when nothing is said
	}{
		"the plain limit is nearer": {[]string{"issue", "--issue", ciRepo + "#101", "--issue", ciRepo + "#999"}, "7", "4000", 7},
		"the query limit is nearer": {[]string{"issue", "--issue", ciRepo + "#101", "--issue", ciRepo + "#999"}, "4000", "7", 7},
		"nothing is left":           {[]string{"issue", "--issue", ciRepo + "#101"}, "0", "4000", 0},
		"nothing is said":           {[]string{"issue", "--issue", ciRepo + "#101"}, "", "", -1},
		"no number":                 {[]string{"issue", "--issue", ciRepo + "#101"}, "many", "", -1},
		"nothing could be read":     {[]string{"issue", "--issue", ciRepo + "#999"}, "12", "", 12},
		"a list":                    {[]string{"issues", "--repo", ciRepo}, "33", "", 33},
	} {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			oddItems(h)
			h.header = func(to http.Header, path string) {
				left, kind := c.core, "core"
				if path == "/graphql" {
					left, kind = c.graph, "graphql"
				}
				if left != "" {
					to.Set("X-RateLimit-Remaining", left)
					to.Set("X-RateLimit-Resource", kind)
				}
			}
			ciSetup(t, &recSrv{Server: h.Server})
			for range 2 { // each run counts for itself
				h.reset()
				stdout, stderr, _ := runCI(t, append([]string{c.args[0], "--ci-workflow-token"}, c.args[1:]...)...)
				var env struct{ Usage UsageJSON }
				if err := json.Unmarshal([]byte(stdout), &env); err != nil {
					t.Fatalf("%v: %s", err, stderr)
				}
				rest, graph := h.sent()
				if env.Usage.Requests != int64(rest+graph) || rest+graph == 0 {
					t.Errorf("%d requests, and the forge got %d", env.Usage.Requests, rest+graph)
				}
				if r := env.Usage.Remaining; (r != nil) != (c.left >= 0) || r != nil && *r != c.left {
					t.Errorf("left: %s, want %d", stdout, c.left)
				}
			}
		})
	}
}
