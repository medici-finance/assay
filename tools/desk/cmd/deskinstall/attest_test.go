package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
)

// ---------------------------------------------------------------------------
// Install-level fixture: the pinned assets, their attestation bundles, and a
// fetcher serving both — the bundle at <asset-url>.sigstore.json.
// ---------------------------------------------------------------------------

type attestFixture struct {
	tag      string
	ss       *attesttest.Sigstore
	trust    releaseattest.Root
	sg, dt   []byte // statusgen / desk-tools asset bytes
	sgURL    string
	dtURL    string
	served   map[string][]byte
	manifest string
}

func newAttestFixture(t *testing.T) *attestFixture {
	t.Helper()
	const tag = "v0.26.0"
	f := &attestFixture{tag: tag, ss: attesttest.New(t)}
	f.trust = f.ss.Root(t)
	f.sg = []byte("STATUSGEN-WINDOWS-AMD64-EXE-fixture-bytes\x00\x01\x02")
	f.dt = tarGz(t, "deskboard.exe", []byte("deskboard.exe fixture bytes"))
	base := "https://github.com/medici-finance/assay/releases/download/" + tag + "/"
	f.sgURL = base + "statusgen-windows-amd64.exe"
	f.dtURL = base + "desk-tools-windows-amd64.tar.gz"
	f.served = map[string][]byte{
		f.sgURL:                                f.sg,
		f.dtURL:                                f.dt,
		f.sgURL + releaseattest.BundleAssetExt: f.ss.Bundle(t, tag, attesttest.Options{Subjects: map[string]string{"statusgen-windows-amd64.exe": sum(f.sg)}}),
		f.dtURL + releaseattest.BundleAssetExt: f.ss.Bundle(t, tag, attesttest.Options{Subjects: map[string]string{"desk-tools-windows-amd64.tar.gz": sum(f.dt)}}),
	}
	f.writeManifest(t, sum(f.sg), sum(f.dt))
	return f
}

func (f *attestFixture) writeManifest(t *testing.T, sgSum, dtSum string) {
	t.Helper()
	m := fmt.Sprintf(`schema: paired-versions-v1
plugin: "0.5.1"
statusgen:
  release_home: medici-finance/assay
  tag: %[1]s
  platforms:
    windows-amd64: statusgen-windows-amd64.exe %[1]s %[2]s
desk-tools:
  release_home: medici-finance/assay
  tag: %[1]s
  platforms:
    windows-amd64: desk-tools-windows-amd64.tar.gz %[1]s %[3]s
`, f.tag, sgSum, dtSum)
	if f.manifest == "" {
		f.manifest = filepath.Join(t.TempDir(), "paired-versions.yaml")
	}
	if err := os.WriteFile(f.manifest, []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *attestFixture) fetch(url string) ([]byte, error) {
	if b, ok := f.served[url]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("GET %s: status 404 Not Found", url)
}

func (f *attestFixture) install(t *testing.T, dest string) error {
	t.Helper()
	return Install(Options{
		ManifestPath: f.manifest,
		DestDir:      dest,
		Platform:     "windows-amd64",
		Fetch:        f.fetch,
		TrustedRoot:  f.trust,
	})
}

func assertNothingPlaced(t *testing.T, dest string) {
	t.Helper()
	entries, err := os.ReadDir(dest)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("REFUSED install still placed files: %v", names)
	}
}

// TestRefusesBadAttestation: a tampered bundle is refused before placement; a valid one places; perturbing one byte of the
// binary after attestation is refused even when the sha256 pin is re-pinned to
// the perturbed bytes (the attestation layer catches what a bad re-pin lets
// through, so the two checks fail for different reasons).
func TestRefusesBadAttestation(t *testing.T) {
	t.Run("valid bundle places", func(t *testing.T) {
		f := newAttestFixture(t)
		dest := t.TempDir()
		if err := f.install(t, dest); err != nil {
			t.Fatalf("valid attestation refused: %v", err)
		}
		for _, n := range []string{"statusgen-windows-amd64.exe", "deskboard.exe"} {
			if _, err := os.Stat(filepath.Join(dest, n)); err != nil {
				t.Errorf("%s not placed: %v", n, err)
			}
		}
	})

	t.Run("tampered bundle refuses before placement", func(t *testing.T) {
		tampers := map[string]func(b *attesttest.Doc){
			"dsse signature byte flipped": func(b *attesttest.Doc) {
				env := (*b)["dsseEnvelope"].(map[string]any)
				sigs := env["signatures"].([]any)
				s0 := sigs[0].(map[string]any)
				raw, _ := base64.StdEncoding.DecodeString(s0["sig"].(string))
				raw[len(raw)-1] ^= 0x01
				s0["sig"] = base64.StdEncoding.EncodeToString(raw)
			},
			"statement payload rewritten": func(b *attesttest.Doc) {
				env := (*b)["dsseEnvelope"].(map[string]any)
				raw, _ := base64.StdEncoding.DecodeString(env["payload"].(string))
				raw = bytes.Replace(raw, []byte("buildtypes"), []byte("buildtypeZ"), 1)
				env["payload"] = base64.StdEncoding.EncodeToString(raw)
			},
			"signed entry timestamp flipped": func(b *attesttest.Doc) {
				vm := (*b)["verificationMaterial"].(map[string]any)
				e := vm["tlogEntries"].([]any)[0].(map[string]any)
				ip := e["inclusionPromise"].(map[string]any)
				raw, _ := base64.StdEncoding.DecodeString(ip["signedEntryTimestamp"].(string))
				raw[len(raw)-1] ^= 0x01
				ip["signedEntryTimestamp"] = base64.StdEncoding.EncodeToString(raw)
			},
			"tlog entries removed": func(b *attesttest.Doc) {
				vm := (*b)["verificationMaterial"].(map[string]any)
				vm["tlogEntries"] = []any{}
			},
		}
		for name, tamper := range tampers {
			t.Run(name, func(t *testing.T) {
				f := newAttestFixture(t)
				f.served[f.sgURL+releaseattest.BundleAssetExt] = f.ss.Bundle(t, f.tag, attesttest.Options{
					Subjects: map[string]string{"statusgen-windows-amd64.exe": sum(f.sg)},
					Mutate:   tamper,
				})
				dest := filepath.Join(t.TempDir(), "bin")
				err := f.install(t, dest)
				if err == nil {
					t.Fatal("SECURITY: tampered attestation bundle was accepted — install must REFUSE")
				}
				if !strings.Contains(err.Error(), "attestation") {
					t.Errorf("refusal did not name the attestation check: %v", err)
				}
				assertNothingPlaced(t, dest)
			})
		}
	})

	t.Run("binary perturbed after attestation refuses", func(t *testing.T) {
		f := newAttestFixture(t)
		perturbed := append([]byte(nil), f.sg...)
		perturbed[3] ^= 0x01
		f.served[f.sgURL] = perturbed
		// Re-pin the sha256 to the perturbed bytes: the sha256 layer now passes,
		// so ONLY the attestation layer stands between these bytes and placement.
		f.writeManifest(t, sum(perturbed), sum(f.dt))
		dest := filepath.Join(t.TempDir(), "bin")
		err := f.install(t, dest)
		if err == nil {
			t.Fatal("SECURITY: bytes the attestation does not cover were placed — install must REFUSE")
		}
		if strings.Contains(err.Error(), "sha256 mismatch") {
			t.Fatalf("refused by the sha256 layer, not the attestation layer: %v", err)
		}
		if !strings.Contains(err.Error(), "no subject") {
			t.Errorf("refusal did not name the uncovered digest: %v", err)
		}
		assertNothingPlaced(t, dest)
	})

	t.Run("missing bundle refuses", func(t *testing.T) {
		f := newAttestFixture(t)
		delete(f.served, f.dtURL+releaseattest.BundleAssetExt)
		dest := filepath.Join(t.TempDir(), "bin")
		if err := f.install(t, dest); err == nil {
			t.Fatal("SECURITY: an asset with no attestation bundle was placed — install must REFUSE")
		}
		assertNothingPlaced(t, dest)
	})

	t.Run("other signer workflow refuses", func(t *testing.T) {
		f := newAttestFixture(t)
		f.served[f.sgURL+releaseattest.BundleAssetExt] = f.ss.Bundle(t, f.tag, attesttest.Options{
			SAN:      "https://github.com/medici-finance/assay/.github/workflows/other.yml@refs/tags/" + f.tag,
			Subjects: map[string]string{"statusgen-windows-amd64.exe": sum(f.sg)},
		})
		dest := filepath.Join(t.TempDir(), "bin")
		err := f.install(t, dest)
		if err == nil {
			t.Fatal("SECURITY: an attestation from a non-release workflow was accepted")
		}
		if !strings.Contains(err.Error(), "signer") {
			t.Errorf("refusal did not name the signer identity: %v", err)
		}
		assertNothingPlaced(t, dest)
	})
}

// TestNoAttestFlagAbsent: there is no opt-out:
// --no-attest (and its obvious respellings) is an unknown argument, refused
// before anything is fetched, and the usage text states the check is
// mandatory.
func TestNoAttestFlagAbsent(t *testing.T) {
	manifest := filepath.Join(t.TempDir(), "paired-versions.yaml")
	if err := os.WriteFile(manifest, []byte("schema: paired-versions-v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--no-attest", "--no-attest=true", "--skip-attestation", "--insecure-skip-attest"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{"--manifest", manifest, "--dest", t.TempDir(), flag}, &stdout, &stderr)
		if code != 5 {
			t.Errorf("%s: exit %d, want 5 (refused)", flag, code)
		}
		if !strings.Contains(stderr.String(), fmt.Sprintf("unknown argument %q", flag)) {
			t.Errorf("%s: not refused as an unknown argument; stderr=%q", flag, stderr.String())
		}
	}
	if !strings.Contains(usage, "attestation") || !strings.Contains(usage, "no flag skips it") {
		t.Errorf("usage must state the attestation check is mandatory with no opt-out; got:\n%s", usage)
	}
}
