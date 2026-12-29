// Package standin is planted for gitlabcredsites_test.go: a stand-in for GitLab that shipped code can
// start, because New and Start ask for no testing.TB. It is never compiled.
package standin

import "net/http"

func New() http.Handler { return http.HandlerFunc(serve) }

var Start = func() http.Handler { return New() }

func serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Private-Token") == "" {
		w.WriteHeader(http.StatusUnauthorized)
	}
}
