package bao_test

import (
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/fakes"
)

func start(t *testing.T) (*fakes.Bao, *bao.Client) {
	t.Helper()
	b, err := fakes.NewBao(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	cfg := b.Config()
	cfg.Timeout = time.Second
	c, err := bao.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return b, c
}

// With the policy that SETUP.md gives, everything the pool does works, and nothing beside it does.
func TestEverythingThePoolDoes(t *testing.T) {
	b, c := start(t)
	t.Log("the real OpenBao:", b.Real)
	err := c.With(t.Context(), func(s bao.Session) error {
		if names, err := s.List(t.Context()); err != nil || len(names) != 0 {
			t.Errorf("an empty store: %q %v", names, err)
		}
		if e, err := s.Read(t.Context(), "a"); !errors.Is(err, bao.ErrNone) || e.Version != 0 {
			t.Error(e, err)
		}
		v, err := s.Write(t.Context(), "a", bao.Entry{Auth: "one"})
		if err != nil || v != 1 {
			t.Fatal(v, err)
		}
		if _, err := s.Write(t.Context(), "a", bao.Entry{Auth: "two"}); !errors.Is(err, bao.ErrMoved) {
			t.Error("a second one in the same place:", err)
		}
		if v, err := s.Write(t.Context(), "a", bao.Entry{Auth: "two", Reserved: "me", Version: 1}); err != nil || v != 2 {
			t.Error(v, err)
		}
		if e, err := s.Read(t.Context(), "a"); err != nil || e != (bao.Entry{Auth: "two", Reserved: "me", Version: 2}) {
			t.Error(e, err)
		}
		if names, err := s.List(t.Context()); err != nil || !slices.Equal(names, []string{"a"}) {
			t.Error(names, err)
		}
		if err := s.Remove(t.Context(), "a"); err != nil {
			t.Error(err)
		}
		if _, err := s.Read(t.Context(), "a"); !errors.Is(err, bao.ErrNone) {
			t.Error("after its removal:", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if asked := b.Asked(); asked[len(asked)-1] != "POST auth/token/revoke-self" {
		t.Errorf("the token was not given back: %q", asked)
	}
	cfg := b.Config()
	cfg.Path = "other"
	other, _ := bao.New(cfg)
	if err := other.With(t.Context(), func(s bao.Session) error { _, err := s.List(t.Context()); return err }); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Error("another path:", err)
	}
}

// What goes wrong is said in words, at once or after the time limit, and never with a login or a token in it.
func TestWhatGoesWrongIsSaid(t *testing.T) {
	b, c := start(t)
	for how, want := range map[string]string{"sealed": "sealed", "hang": "cannot be reached", "cut": "cannot be reached"} {
		b.SetFault(func(string, string) string { return how })
		from := time.Now()
		err := c.With(t.Context(), func(bao.Session) error { return nil })
		if err == nil || !strings.Contains(err.Error(), want) || time.Since(from) > 3*time.Second {
			t.Errorf("%s: %v after %s", how, err, time.Since(from))
		}
	}
	b.SetFault(nil)
	cfg := b.Config()
	cfg.Role = "nobody"
	no, _ := bao.New(cfg)
	if err := no.With(t.Context(), func(bao.Session) error { return nil }); err == nil {
		t.Error("a role that does not exist")
	}
	_ = os.WriteFile(cfg.TokenFile, []byte("another-token-of-nobody"), 0o600)
	if err := c.With(t.Context(), func(bao.Session) error { return nil }); err == nil || strings.Contains(err.Error(), "another-token") {
		t.Error("a token that is not ours, which is read anew each time:", err)
	}
}

func TestSettingsOfThePool(t *testing.T) {
	good := bao.Config{Addr: "https://bao.example.invalid:8200", Auth: "kubernetes", Role: "r", Mount: "m", Path: "a/b", TokenFile: "f"}
	if _, err := bao.New(good); err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func(*bao.Config){
		"no address": func(c *bao.Config) { c.Addr = "" }, "plain http": func(c *bao.Config) { c.Addr = "http://bao.example.invalid:8200" },
		"a password": func(c *bao.Config) { c.Addr = "https://u:p@bao.example.invalid" }, "a path": func(c *bao.Config) { c.Addr += "/v1" },
		"no role": func(c *bao.Config) { c.Role = "" }, "no mount": func(c *bao.Config) { c.Mount = "" }, "no path": func(c *bao.Config) { c.Path = "" },
		"a way out": func(c *bao.Config) { c.Path = "a/../b" }, "a query": func(c *bao.Config) { c.Mount = "a?b" }, "a slash at the end": func(c *bao.Config) { c.Path = "a/" },
		"no token file": func(c *bao.Config) { c.TokenFile = "" }, "no CA": func(c *bao.Config) { c.CAFile = "/does/not/exist" },
	} {
		c := good
		spoil(&c)
		if _, err := bao.New(c); err == nil {
			t.Error(name, "was taken")
		}
	}
}

// With a CA file only that one counts, and a redirect is not followed.
func TestOnlyTheGivenCertificateCounts(t *testing.T) {
	tok := filepath.Join(t.TempDir(), "jwt")
	_ = os.WriteFile(tok, []byte("some-token"), 0o600)
	cfg := bao.Config{Auth: "kubernetes", Role: "r", Mount: "m", Path: "p", TokenFile: tok}
	reached := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer elsewhere.Close()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	cfg.Addr = s.URL
	c, err := bao.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.With(context.Background(), func(bao.Session) error { return nil }); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Error("an unknown certificate:", err)
	}
	cfg.CAFile = filepath.Join(t.TempDir(), "ca")
	_ = os.WriteFile(cfg.CAFile, certificate(s), 0o600)
	if c, err = bao.New(cfg); err != nil {
		t.Fatal(err)
	}
	if err := c.With(context.Background(), func(bao.Session) error { return nil }); err == nil || !strings.Contains(err.Error(), "307") || reached {
		t.Error("a redirect:", err, reached)
	}
}

func certificate(s *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
}
