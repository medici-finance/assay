package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/fakes"
)

// Which tokens open which route. A new route needs a line here: say who may use it, and why that is enough.
var mayUse = map[string][]string{
	"GET /healthz":                         {"none", "attempt", "model", "operator"}, // says only whether the database answers
	"GET /livez":                           {"none", "attempt", "model", "operator"}, // says only that this process answers
	"/":                                    {"none", "attempt", "model", "operator"}, // the board's page, which asks for the operator's token itself
	"GET /attempt":                         {"attempt"},
	"POST /attempt/heartbeat":              {"attempt"},
	"POST /attempt/checkpoint":             {"attempt"},
	"POST /attempt/result":                 {"attempt"},
	"POST /attempt/usage":                  {"attempt"},
	"/git/repo/":                           {"attempt"},
	"POST /model/v1/messages":              {"attempt", "model"},
	"POST /model/v1/messages/count_tokens": {"attempt", "model"},
	"GET /api/state":                       {"operator"},
	"POST /attempt/login":                  {"attempt"}, // the worker's own login, renewed
	"GET /api/codex":                       {"operator"},
	"POST /api/codex/{name}/{act}":         {"operator"},
	"POST /attempt/show":                   {"attempt"},
	"GET /api/jobs/{id}":                   {"operator"},
	"POST /api/jobs":                       {"operator"},
	"POST /api/stop":                       {"operator"},
	"POST /api/resume":                     {"operator"},
	"POST /api/settings":                   {"operator"},
	"POST /api/jobs/{id}/{act}":            {"operator"},
}

func TestEveryRouteAsksForItsToken(t *testing.T) {
	const op = "operator-token"
	f := setup(t, 1, "build", Config{OperatorToken: op})
	f.c.Pods = &noPods{}
	f.up = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) }
	own, model := f.c.Token(1), f.c.ModelToken(1)
	tokens := map[string][]string{
		"attempt": {own}, "model": {model}, "operator": {op},
		"none": {"", "1", "1.", own[:len(own)-1], own + "0", "2" + own[1:], "m1.", model[:len(model)-1], "m2" + model[2:], op[:len(op)-1], op + "x", strings.ToUpper(op), "Bearer " + op},
	}
	seen := map[string]bool{}
	for _, rt := range f.s.routes() {
		may, listed := mayUse[rt.pattern]
		if !listed || seen[rt.pattern] {
			t.Errorf("route %q has no line of its own in this test", rt.pattern)
			continue
		}
		seen[rt.pattern] = true
		method, path, ok := strings.Cut(rt.pattern, " ")
		if !ok {
			method, path = "POST", rt.pattern
		}
		path = strings.NewReplacer("{id}", "1", "{act}", "none").Replace(path)
		for kind, list := range tokens {
			for _, tok := range list {
				for how, set := range map[string]func(http.Header){
					"Bearer": func(h http.Header) { h.Set("Authorization", "Bearer "+tok) }, "x-api-key": func(h http.Header) { h.Set("x-api-key", tok) },
					"no scheme": func(h http.Header) { h.Set("Authorization", tok) }, "Basic": func(h http.Header) { h.Set("Authorization", "Basic "+tok) }, "Cookie": func(h http.Header) { h.Set("Cookie", "token="+tok) },
				} {
					q := httptest.NewRequest(method, path+"?token="+strings.ReplaceAll(tok, " ", "+"), strings.NewReader("{}"))
					set(q.Header)
					w := httptest.NewRecorder()
					f.s.Handler().ServeHTTP(w, q)
					want := slices.Contains(may, kind) && (how == "Bearer" || how == "x-api-key") || slices.Contains(may, "none")
					if kind == "none" && tok == "Bearer "+op && how == "no scheme" {
						want = slices.Contains(may, "operator") || want // that is the right way
					}
					if got := w.Code != http.StatusUnauthorized; got != want {
						t.Errorf("%s with %.12q (%s) as %s: %d, may be used %v", rt.pattern, tok, kind, how, w.Code, want)
					}
				}
			}
		}
	}
	for p := range mayUse {
		if !seen[p] {
			t.Errorf("no route %q", p)
		}
	}
	for _, tok := range []string{"", own, model, op} {
		if _, need := f.s.admit(nobody, tok); need == "" {
			t.Errorf("a route that names no caller opens with %.12q", tok)
		}
	}
}

// Handler is the only place where a route is added, so none can pass the table above by.
func TestRoutesAreAddedInOnePlace(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var found []string
	for _, name := range files {
		if b, err := os.ReadFile(name); err == nil && !strings.HasSuffix(name, "_test.go") {
			for _, m := range regexp.MustCompile(`\.Handle(?:Func)?\(.*|http\.NewServeMux\(`).FindAllString(string(b), -1) {
				found = append(found, name+": "+m)
			}
		}
	}
	if len(found) != 2 {
		t.Errorf("a route belongs into routes(), but there is %q", found)
	}
}

// An answer that tells what went wrong tells no secret with it.
func TestRefusalsAreRedacted(t *testing.T) {
	s := &Server{}
	for _, secret := range fakes.Secrets() {
		for _, kind := range []error{control.ErrBad, control.ErrNo, errBusy, errTooLarge} {
			w := httptest.NewRecorder()
			s.fail(w, fmt.Errorf("%w: git said %s", kind, secret.Text))
			if left := secret.Left(w.Body.String()); left != "" || !strings.Contains(w.Body.String(), "git said ") {
				t.Errorf("%v: %s in %s", kind, left, w.Body)
			}
		}
	}
	w := httptest.NewRecorder()
	if s.fail(w, errors.Join()); w.Code != 200 || w.Body.Len() != 0 {
		t.Errorf("no error: %d %s", w.Code, w.Body)
	}
}
