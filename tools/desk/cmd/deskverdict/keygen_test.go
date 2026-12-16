package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #8684
func TestKeygenExclusive(t *testing.T) {
	for _, name := range []string{"private", "public", "same"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			priv, pub := filepath.Join(dir, "private"), filepath.Join(dir, "public")
			if name == "same" {
				pub = priv
			} else if err := os.WriteFile(filepath.Join(dir, name), []byte("preserve"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _, code := capture(func() int { return cmdKeygen([]string{"--priv", priv, "--pub", pub}) })
			for _, path := range []string{priv, pub} {
				data, err := os.ReadFile(path)
				if filepath.Base(path) == name {
					if err != nil || string(data) != "preserve" {
						t.Error("existing file changed")
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					t.Error("failed pair left a new file")
				}
			}
			if code != deskkit.ExitRefused || out != "" {
				t.Fatalf("output conflict returned %d or printed a public key", code)
			}
		})
	}
}

// regression: #8684
func TestKeygenPair(t *testing.T) {
	dir := t.TempDir()
	priv, pub := filepath.Join(dir, "private"), filepath.Join(dir, "public")
	out, diagnostic, code := capture(func() int { return cmdKeygen([]string{"--priv", priv, "--pub", pub}) })
	if runtime.GOOS == "windows" {
		checkWindowsRefusal(t, code, out, diagnostic, priv, pub)
		return
	}
	if code != deskkit.ExitOK {
		t.Fatalf("keygen returned %d", code)
	}
	secret, err := os.ReadFile(priv)
	if err != nil {
		t.Fatal(err)
	}
	want, err := deskkit.DeriveRSAPublicKeyPEM(secret)
	if err != nil {
		t.Fatal("invalid generated private key")
	}
	got, err := os.ReadFile(pub)
	if err != nil || !bytes.Equal(got, want) || out != string(want) {
		t.Fatal("paired public output and stdout must match the generated key")
	}
}

func checkWindowsRefusal(t *testing.T, code int, out, diagnostic string, paths ...string) {
	t.Helper()
	if code != deskkit.ExitRefused || out != "" || !strings.Contains(diagnostic, "Windows cannot verify private-key mode 0600") {
		t.Fatalf("expected a Windows permission refusal, got exit %d", code)
	}
	for _, path := range paths {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("refusal must leave %s absent: %v", path, err)
		}
	}
}
