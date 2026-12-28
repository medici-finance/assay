package forge_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// A server whose certificate no public authority signed is trusted by its file, for the calls and for git, and by nothing else.
func TestOwnCertificate(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "info/refs") {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			line := commitA + " refs/heads/x\x00agent=git/1\n"
			_, _ = fmt.Fprintf(w, "001e# service=git-upload-pack\n0000%04x%s0000", len(line)+4, line)
			return
		}
		_, _ = io.WriteString(w, "[]")
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0) // most of these connections are to fail
	srv.StartTLS()
	defer srv.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	theirs := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true, NotAfter: time.Now().Add(time.Hour)}
	theirCert, err := x509.CreateCertificate(rand.Reader, theirs, theirs, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	good, other, none := filepath.Join(dir, "good.pem"), filepath.Join(dir, "other.pem"), filepath.Join(dir, "none.pem")
	for file, data := range map[string][]byte{good: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}),
		other: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: theirCert}), none: []byte("nothing")} {
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{forge.GitHub, forge.GitLab} {
		for _, ca := range []string{good, other, ""} {
			f, err := forge.New(forge.Site{Kind: kind, API: srv.URL, Git: srv.URL, Repo: "o/r", CA: ca}, forge.StaticToken(secret))
			if err != nil {
				t.Fatal(err)
			}
			_, api := f.OpenPRs(t.Context(), "o/r")
			names, git := f.Branches(t.Context(), "o/r")
			if (api == nil) != (ca == good) || (git == nil) != (ca == good) || git == nil && (len(names) != 1 || names[0] != "x") {
				t.Errorf("%s with %q: %v, %v %q", kind, ca, api, git, names)
			}
		}
	}
	old := httptest.NewUnstartedServer(srv.Config.Handler)
	old.Config.ErrorLog = srv.Config.ErrorLog
	old.TLS = &tls.Config{MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}
	old.StartTLS()
	defer old.Close()
	if f, err := forge.New(forge.Site{Kind: forge.GitLab, API: old.URL, Git: old.URL, Repo: "o/r", CA: good}, forge.StaticToken(secret)); err != nil {
		t.Fatal(err)
	} else if _, err := f.OpenPRs(t.Context(), "o/r"); err == nil {
		t.Error("the token went over a connection that is no longer safe")
	}
	for file, want := range map[string]string{none: "the file with the certificate of the forge has none", dir + "/x": "open " + dir + "/x: no such file or directory"} {
		if _, err := forge.New(forge.Site{Kind: forge.GitLab, API: srv.URL, Git: srv.URL, Repo: "o/r", CA: file}, forge.StaticToken(secret)); err == nil || err.Error() != want {
			t.Errorf("%s: %v", file, err)
		}
	}
	if _, err := forge.New(forge.Site{Kind: forge.GitHub, API: srv.URL, Git: srv.URL, Repo: "g/s/r"}, forge.StaticToken(secret)); err == nil || err.Error() != `"g/s/r" is not the name of a repository on github, as in owner/name` {
		t.Error(err)
	}
}

// GitLab's hook declines a push too when it got no answer from GitLab. That is no refusal: the push is tried again.
func TestAHookWithoutAnAnswerIsNoRefusal(t *testing.T) {
	const token = "glpat-" + "abcdefghij0123456789"
	bin := t.TempDir()
	if err := testprog.Write(filepath.Join(bin, "git"), []byte("#!/bin/sh\nprintf '%s\\n' \"$SAY_OUT\"\nprintf '%s\\n' \"$SAY_ERR\" >&2\nexit 1\n")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	f, err := forge.New(forge.Site{Kind: forge.GitLab, API: "http://x", Git: "http://x", Repo: "o/r"}, forge.StaticToken(token))
	if err != nil {
		t.Fatal(err)
	}
	const declined = "!\ta:refs/heads/a\t[remote rejected] (pre-receive hook declined)"
	t.Setenv("SAY_OUT", declined)
	for said, want := range map[string]string{
		"remote: GitLab: You are not allowed to push code to protected branches on this project.": "refused",
		"remote: Internal API unreachable":                     "unknown",
		"remote: GitLab: Internal API error (502)":             "unknown",
		"remote: GitLab: 500 Internal Server Error":            "unknown",
		"remote: GitLab: Failed to authorize your Git request": "unknown",
		"remote: GitLab: failed to connect to internal":        "unknown",
		"remote: GitLab: the request timed out":                "unknown",
		"remote: GitLab: time out":                             "unknown",
		"remote: GitLab: timeout":                              "unknown",
		"remote: GitLab: service unavailable":                  "unknown",
	} {
		t.Setenv("SAY_ERR", said)
		err := f.Push(t.Context(), t.TempDir(), "o/r", "a", commitA, nil)
		if kind(err) != want || !strings.Contains(err.Error(), declined+"\n"+said) {
			t.Errorf("%s: %s, want %s: %v", said, kind(err), want, err)
		}
	}
	t.Setenv("SAY_ERR", "sent "+base64.StdEncoding.EncodeToString([]byte("oauth2:"+token))+" and "+token)
	if err := f.Push(t.Context(), t.TempDir(), "o/r", "a", commitA, nil); !strings.HasSuffix(err.Error(), "sent [redacted] and [redacted]") {
		t.Error(err)
	}
	for _, branch := range []string{"a..b", "a b", "-a", "a\n"} { // git would take some of them for something else
		for what, err := range map[string]error{"push": f.Push(t.Context(), t.TempDir(), "o/r", branch, commitA, nil), "swap": f.SwapRef(t.Context(), t.TempDir(), "o/r", "refs/"+branch, commitA, "")} {
			if want := map[string]string{"push": "bad branch name ", "swap": "refused by forge: bad ref name "}[what]; err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("%s %q: %v", what, branch, err)
			}
		}
	}
}
