package inboxsetup

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskd/config/schema"
)

type fakeBackend struct{ keyed, ok bool }

func (f *fakeBackend) registered(owner string) (string, error) {
	if f.keyed {
		return "example-reader", nil
	}
	return "", nil
}
func (f *fakeBackend) begin(owner, login string) (*registration, error) {
	f.keyed = true
	return &registration{"http://127.0.0.1:4567/run", func() {}}, nil
}
func (f *fakeBackend) verify(context.Context, string) error {
	if f.ok {
		return nil
	}
	return errRegistrationUnavailable
}

func testProfile(t *testing.T, cell, org, user string) *Profile {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "roster.env")
	if err := os.WriteFile(file, []byte("ASSAY_BLESS_LOGIN=owner-"+cell+":777\nASSAY_TRUSTED_LOGINS="+user+":224\nASSAY_TRUSTED_BOT_SLUGS=desk=bot-"+cell+":333\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &schema.File{Cells: []schema.Cell{{Name: cell, Repos: []string{org + "/book"}}}}
	addr := "127.0.0.1:4713"
	for _, bad := range []string{"0.0.0.0:4713", "127.0.0.1:0", "example.com:4713"} {
		if _, err := New(cfg, cell, bad, dir, file, "codex"); err == nil {
			t.Fatal("admitted", bad)
		}
	}
	if _, err := New(cfg, "different", addr, dir, file, "codex"); err == nil {
		t.Fatal("cell mismatch admitted")
	}
	p, e := New(cfg, cell, addr, dir, file, "codex")
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestSetupFollowsCell(t *testing.T) {
	t.Setenv("ASSAY_TRUSTED_LOGINS", "unrelated")
	a := testProfile(t, "north", "orchard", "robin")
	b := testProfile(t, "south", "forge", "taylor")
	if !a.Roster.Verified("Robin", 224) || a.Roster.Verified("robin", 225) || a.Roster.Verified("bot-north[bot]", 333) || a.Roster.Verified("unrelated", 24) || b.Roster.Verified("robin", 224) || !b.Roster.Verified("taylor", 224) {
		t.Fatal("trust crossed cells or ignored account id")
	}
	f := &fakeBackend{}
	w := a.wizard(Settings{}, f)
	get := func() string {
		r := httptest.NewRecorder()
		w.ServeHTTP(r, httptest.NewRequest("GET", w.Base+"/", nil))
		return r.Body.String()
	}
	post := func(stage int, origin string, extra url.Values) int {
		extra.Set("nonce", w.nonce)
		extra.Set("stage", fmt.Sprint(stage))
		req := httptest.NewRequest("POST", w.Base+"/go", strings.NewReader(extra.Encode()))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r := httptest.NewRecorder()
		w.ServeHTTP(r, req)
		return r.Code
	}
	html := get()
	if !strings.Contains(html, "orchard/book") || !strings.Contains(html, "robin") || strings.Contains(html, "taylor") {
		t.Fatal("wrong setup scope")
	}
	if post(1, b.Base+"0", url.Values{}) != 403 || f.keyed {
		t.Fatal("wrong origin")
	}
	if post(1, a.Base, url.Values{"account": {"robin"}}) != 303 || post(2, a.Base, url.Values{}) != 409 {
		t.Fatal("installation bypass")
	}
	f.ok = true
	if post(2, a.Base, url.Values{}) != 303 || !strings.Contains(get(), url.QueryEscape(a.Base+"/auth/callback")) {
		t.Fatal("callback was not derived")
	}
	if post(3, a.Base, url.Values{"client": {"client-id"}, "secret": {"sample-value"}}) != 303 || strings.Contains(get(), "sample-value") {
		t.Fatal("credential handling")
	}
	if post(4, a.Base, url.Values{}) != 409 || w.finished {
		t.Fatal("no explicit opt-in")
	}
	// Access can lapse between installation and OAuth confirmation.
	f.ok = false
	if post(4, a.Base, url.Values{"enable": {"yes"}}) != http.StatusConflict || w.finished {
		t.Fatal("handed off without refreshing the reader")
	}
	select {
	case <-w.done:
		t.Fatal("failed refresh ended setup")
	default:
	}
	f.ok = true
	if post(4, a.Base, url.Values{"enable": {"yes"}}) != 200 || !w.finished {
		t.Fatal("not started")
	}
}
func TestReadScope(t *testing.T) {
	for _, i := range []struct {
		account, selection string
		repos              []string
		ok                 bool
	}{
		{"team", "selected", []string{"team/a"}, true}, {"team", "all", []string{"team/a"}, false}, {"team", "selected", []string{"team/b"}, false}, {"team", "selected", []string{"team/a", "team/b"}, false}, {"other", "selected", []string{"team/a"}, false},
	} {
		data, _ := json.Marshal(map[string]any{"installations": []any{map[string]any{"account": i.account, "selection": i.selection, "repos": i.repos}}})
		if matches(data, "team", []string{"team/a"}) != i.ok {
			t.Fatal(i)
		}
	}
}
func TestHandOff(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = ln.Close() }()
	srv := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(keepOpen{ln}) }()
	c := http.Client{Timeout: 2 * time.Second}
	check := func() {
		res, e := c.Get("http://" + ln.Addr().String())
		if e != nil {
			t.Fatal(e)
		}
		if err := res.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 204 {
			t.Fatal(res.Status)
		}
	}
	check()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := srv.Shutdown(ctx); e != nil {
		t.Fatal(e)
	}
	if err := <-done; err != http.ErrServerClosed {
		t.Fatalf("Serve returned %v, want http.ErrServerClosed", err)
	}
	if err := ln.(*net.TCPListener).SetDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	next := http.Server{Handler: srv.Handler}
	go func() { done <- next.Serve(ln) }()
	check()
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != http.ErrServerClosed {
		t.Fatalf("Serve returned %v, want http.ErrServerClosed", err)
	}
}

func TestSetupPostGuards(t *testing.T) {
	p := testProfile(t, "north", "orchard", "robin")
	for _, name := range []string{"host", "nonce", "stage"} {
		t.Run(name, func(t *testing.T) {
			f := &fakeBackend{}
			w := p.wizard(Settings{}, f)
			nonce := w.nonce
			form := url.Values{"stage": {"1"}, "nonce": {nonce}, "account": {"robin"}}
			if name == "nonce" {
				form.Set("nonce", "different")
			}
			if name == "stage" {
				form.Set("stage", "2")
			}
			req := httptest.NewRequest(http.MethodPost, w.Base+"/go", strings.NewReader(form.Encode()))
			if name == "host" {
				req.Host = "example.org"
			}
			req.Header.Set("Origin", w.Base)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rr := httptest.NewRecorder()
			w.ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden || f.keyed || w.nonce != nonce {
				t.Fatalf("status %d, registered %t, nonce changed %t", rr.Code, f.keyed, w.nonce != nonce)
			}
		})
	}
}
