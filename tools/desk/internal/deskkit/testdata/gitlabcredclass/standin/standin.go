// Package standin is planted for gitlabcredsites_test.go: a stand-in for GitLab that shipped code can
// start, because New asks for no testing.TB. It is never compiled.
package standin

import "net/http"

func New() http.Handler { return http.HandlerFunc(serve) }

func serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Private-Token") == "" {
		w.WriteHeader(http.StatusUnauthorized)
	}
}
