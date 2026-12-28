package identity

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

//go:embed signin.html
var signInHTML string
var signInPage = template.Must(template.New("signin").Parse(signInHTML))

// Hash only the static navigation script in the embedded template, never
// rendered content that might include request data.
var signInScriptHash = func() string {
	_, rest, found := strings.Cut(signInHTML, "<script>")
	script, _, closed := strings.Cut(rest, "</script>")
	if !found || !closed || script == "" || strings.Contains(script, "{{") {
		panic("signin.html must contain a static navigation script")
	}
	digest := sha256.Sum256([]byte(script))
	return base64.StdEncoding.EncodeToString(digest[:])
}()

func browserPage(r *http.Request) bool {
	return r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html")
}

func renderSignIn(w http.ResponseWriter, signedIn bool, path string) {
	next := sanitizeReturn(path)
	if next == "" || next == "/" {
		next = "/inbox"
	}
	status := http.StatusOK
	if !signedIn {
		status = http.StatusUnauthorized
		next = "/auth/login?return_to=" + url.QueryEscape(next)
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'unsafe-inline'; script-src 'sha256-"+signInScriptHash+"'")
	h.Add("Vary", "Accept")
	w.WriteHeader(status)
	_ = signInPage.Execute(w, struct {
		SignedIn bool
		Next     string
	}{signedIn, next})
}
