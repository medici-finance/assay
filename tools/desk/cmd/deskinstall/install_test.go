package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sum returns the lowercase-hex sha256 of b, the exact shape a manifest pins.
func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// tarGz builds a minimal gzip-tarball carrying one regular file, as the
// desk-tools release asset does.
func tarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fixture builds a temp manifest + the asset bytes it pins, for platform
// windows-amd64, plus a valid attestation bundle per asset signed under a
// throwaway test trust root (attest_test.go). Returns the manifest path, the two
// asset byte blobs, a Fetcher that serves assets and bundles by URL, and the
// trust root to pass as Options.TrustedRoot. The returned statusgen bytes are
// what the manifest's sha256 was computed over — callers TAMPER them to drive
// the negative path.
func fixture(t *testing.T, tag string) (manifestPath string, statusgen, desktools []byte, fetch Fetcher, trust []byte) {
	t.Helper()
	f := newAttestFixture(t)
	if tag != f.tag {
		t.Fatalf("fixture pins tag %s, test asked for %s", f.tag, tag)
	}
	return f.manifest, f.sg, f.dt, f.fetch, f.trust
}

// TestWindowsInstallVerifiesCorrectHash — POSITIVE PATH (Verify row 4).
// A correctly-hashed download installs: both assets are placed and a success
// line naming the pinned version + verified sha256 is emitted.
// regression: #8678
func TestWindowsInstallVerifiesCorrectHash(t *testing.T) {
	const tag = "v0.26.0"
	manifest, _, _, fetch, trust := fixture(t, tag)
	dest := t.TempDir()
	var out bytes.Buffer

	err := Install(Options{
		ManifestPath: manifest,
		DestDir:      dest,
		Platform:     "windows-amd64",
		Fetch:        fetch,
		Out:          &out,
		TrustedRoot:  trust,
	})
	if err != nil {
		t.Fatalf("expected clean install, got refusal: %v", err)
	}

	installed, err := os.ReadFile(filepath.Join(dest, manifestName))
	if err != nil {
		t.Fatal("missing installed paired-versions.yaml")
	}
	original, err := os.ReadFile(manifest)
	if err != nil || !bytes.Equal(installed, original) {
		t.Fatal("installed pin differs from the selected manifest")
	}
	// statusgen.exe placed.
	if _, err := os.Stat(filepath.Join(dest, "statusgen-windows-amd64.exe")); err != nil {
		t.Errorf("statusgen not placed: %v", err)
	}
	// desk-tools tarball extracted (its inner binary placed).
	if _, err := os.Stat(filepath.Join(dest, "deskboard.exe")); err != nil {
		t.Errorf("desk-tools binary not extracted: %v", err)
	}
	// Success line names version + verified hash (brief 04/05 assert on this).
	got := out.String()
	if !strings.Contains(got, "installed statusgen "+tag+" sha256:") {
		t.Errorf("missing/short success line, got: %q", got)
	}
	// the installer now names the ledger path
	// even though this mode's own effects are all inside the boundary and
	// write no line there themselves.
	if !strings.Contains(got, "ledger: .assay/ledger.jsonl") {
		t.Errorf("success output must name the ledger path, got: %q", got)
	}
}

// TestWindowsInstallRefusesOnHashMismatch — NEGATIVE PATH / SECURITY ROW
// (Verify row 5). A byte-flipped binary whose sha256 does not match the pin is
// REFUSED (non-nil error naming the mismatch) and NOTHING is placed — the
// destination binary does not exist. Because verify is phase 1 (before ANY
// placement), a mismatch on one component leaves the WHOLE install empty.
func TestWindowsInstallRefusesOnHashMismatch(t *testing.T) {
	const tag = "v0.26.0"
	manifest, statusgen, _, fetch, trust := fixture(t, tag)
	dest := t.TempDir()

	// Tamper statusgen bytes AFTER the manifest pinned the original hash.
	tampered := append([]byte(nil), statusgen...)
	tampered[0] ^= 0xff

	sgURL := "https://github.com/medici-finance/assay/releases/download/" + tag + "/statusgen-windows-amd64.exe"
	tamperFetch := func(url string) ([]byte, error) {
		if url == sgURL {
			return tampered, nil
		}
		return fetch(url)
	}

	err := Install(Options{
		ManifestPath: manifest,
		DestDir:      dest,
		Platform:     "windows-amd64",
		Fetch:        tamperFetch,
		TrustedRoot:  trust,
	})
	if err == nil {
		t.Fatal("SECURITY: tampered binary was accepted — install must REFUSE on hash mismatch")
	}
	if !strings.Contains(err.Error(), "mismatch") {
		t.Errorf("refusal did not name the mismatch: %v", err)
	}
	// Nothing placed — the destination binary must not exist.
	if _, statErr := os.Stat(filepath.Join(dest, "statusgen-windows-amd64.exe")); !os.IsNotExist(statErr) {
		t.Errorf("REFUSED install still placed statusgen.exe (stat err=%v)", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dest, "deskboard.exe")); !os.IsNotExist(statErr) {
		t.Errorf("REFUSED install still placed a desk-tools binary (stat err=%v)", statErr)
	}
}

// TestWindowsInstallRefusesAbsentPin — the pin for a detected platform is absent:
// the installer REFUSES (never guesses), placing nothing.
func TestWindowsInstallRefusesAbsentPin(t *testing.T) {
	manifest, _, _, fetch, trust := fixture(t, "v0.26.0")
	dest := t.TempDir()
	err := Install(Options{
		ManifestPath: manifest,
		DestDir:      dest,
		Platform:     "windows-arm64", // fixture only pins windows-amd64
		Fetch:        fetch,
		TrustedRoot:  trust,
	})
	if err == nil {
		t.Fatal("expected refusal for an unpinned platform, got clean install")
	}
	if !strings.Contains(err.Error(), "no pin line") {
		t.Errorf("refusal did not name the absent pin: %v", err)
	}
}

// regression: #6604
// TestInstallWritesDestManifest — the install writes dest/MANIFEST.sha256 from
// the bytes it placed, so the manifest beside the binaries verifies them (an
// earlier install's manifest is replaced, never left describing other bytes).
func TestInstallWritesDestManifest(t *testing.T) {
	manifest, _, _, fetch, trust := fixture(t, "v0.26.0")
	dest := t.TempDir()
	stale := "0000000000000000000000000000000000000000000000000000000000000000  deskboard.exe\n"
	if err := os.WriteFile(filepath.Join(dest, destManifestName), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(Options{ManifestPath: manifest, DestDir: dest, Platform: "windows-amd64",
		Fetch: fetch, TrustedRoot: trust}); err != nil {
		t.Fatalf("install refused: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dest, destManifestName))
	if err != nil {
		t.Fatalf("no %s written beside the placed binaries: %v", destManifestName, err)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		digest, name, ok := strings.Cut(line, "  ")
		if !ok {
			t.Fatalf("malformed manifest line %q", line)
		}
		body, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil {
			t.Fatalf("manifest names %s, not placed: %v", name, err)
		}
		if sum(body) != digest {
			t.Errorf("%s: manifest sha256 %s, placed bytes %s", name, digest, sum(body))
		}
		names = append(names, name)
	}
	if got := strings.Join(names, ","); got != "deskboard.exe,paired-versions.yaml,statusgen-windows-amd64.exe" {
		t.Errorf("manifest covers %q, want every placed file", got)
	}
}

// regression: #6604
// TestExtractSkipsTarManifest — a tarball's own MANIFEST.sha256 names members by
// their tarball path (hooks/pre-push), which flattening does not keep, so it is
// not placed; every other regular member is placed and recorded.
func TestExtractSkipsTarManifest(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"./deskboard":       "board",
		"./hooks/pre-push":  "#!/bin/sh\n",
		"./MANIFEST.sha256": "tarball manifest\n",
	} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	placed := map[string]string{}
	if err := extractTarGz(dest, buf.Bytes(), placed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, destManifestName)); !os.IsNotExist(err) {
		t.Errorf("the tarball's own manifest was placed (stat err=%v)", err)
	}
	if placed["deskboard"] != sum([]byte("board")) || placed["pre-push"] != sum([]byte("#!/bin/sh\n")) || len(placed) != 2 {
		t.Errorf("placed = %v, want deskboard and pre-push with their sha256", placed)
	}
}
