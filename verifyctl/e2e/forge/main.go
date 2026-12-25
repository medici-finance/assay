// Command forge serves bare git repositories under a directory over HTTP, for the
// end-to-end test only. A real deployment fetches from its forge over HTTPS.
package main

import (
	"log"
	"net/http"
	"net/http/cgi"
	"os"
)

func main() {
	root := os.Args[1]
	log.Fatal(http.ListenAndServe(":8080", &cgi.Handler{
		Path: "/usr/lib/git-core/git-http-backend",
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0=*"},
	}))
}
