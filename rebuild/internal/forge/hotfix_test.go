package forge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestHotfixForge(t *testing.T) {
	sha, pin := strings.Repeat("a", 40), strings.Repeat("b", 40)
	base := `,"base_commit":{"sha":"` + pin + `"}}`
	lister := func(files ...string) func(string) ([]string, error) {
		return func(at string) ([]string, error) {
			if at != pin {
				t.Errorf("listed from %s", at)
			}
			return files, nil
		}
	}
	onMain := func(f HotfixForge) error { return f.CheckSourceOnMain(sha) }
	eligible := func(l func(string) ([]string, error)) func(HotfixForge) error {
		return func(f HotfixForge) error { return f.CheckEligible("v1", sha, l) }
	}
	for _, c := range []struct {
		status int
		body   string
		ask    func(HotfixForge) error
		code   int
		want   string
	}{
		{200, `{"status":"behind"}`, onMain, 0, ""},
		{200, `{"status":"identical"}`, onMain, 0, ""},
		{200, `{"status":"ahead"}`, onMain, 1, "the forge reports main..." + sha + " as ahead"},
		{200, `{"status":"odd"}`, onMain, 6, `could-not-check: forge status "odd"`},
		{200, `{}`, onMain, 6, "ambiguous compare answer"},
		{200, `[`, onMain, 6, "ambiguous compare answer"},
		{404, `{}`, onMain, 1, "the forge does not know main..." + sha + " (HTTP 404)"},
		{500, `{}`, onMain, 6, "forge answered HTTP 500"},
		{200, "", func(f HotfixForge) error { return f.CheckSourceOnMain("abc") }, 1, "is not a 40-hex commit"},
		{200, `{"status":"ahead"` + base, eligible(lister("README.md")), 0, ""},
		{200, `{"status":"ahead"` + base, eligible(lister("a", "migrations/x")), 1, "touches migrations/x (HotfixIneligiblePaths entry migrations/)"},
		{200, `{"status":"behind"` + base, eligible(lister()), 1, "is not ahead of its pin v1 (forge: behind)"},
		{200, `{"status":"odd"` + base, eligible(lister()), 6, `could-not-check: forge status "odd"`},
		{200, `{"status":"ahead"}`, eligible(lister()), 6, "the forge names no commit for the pin v1"},
		{200, `{"status":"ahead"` + base, eligible(nil), 6, "no changed-file lister"},
		{200, `{"status":"ahead"` + base, eligible(func(string) ([]string, error) { return nil, errors.New("gone") }), 6, "gone"},
		{200, `{"status":"ahead"` + base, eligible(func(string) ([]string, error) { return nil, kit.HotfixFail(1, "x", "short") }), 1, "hotfix-ineligible: short"},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				t.Error("sent a credential")
			}
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		err := c.ask(HotfixForge{s.URL, "o/r", s.Client()})
		s.Close()
		if kit.HotfixCodeOf(err) != c.code || (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%d %s: %v (%d), want %q (%d)", c.status, c.body, err, kit.HotfixCodeOf(err), c.want, c.code)
		}
	}
	gone := HotfixForge{"http://127.0.0.1:1", "o/r", http.DefaultClient}
	if err := gone.CheckSourceOnMain(sha); kit.HotfixCodeOf(err) != 6 || !strings.Contains(err.Error(), "forge unreachable") {
		t.Error(err)
	}
}
