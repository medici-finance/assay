package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
)

const mainRef = "refs/heads/main"

// releaseHome is an offline release home whose bundles are signed under a throwaway
// root. run drives the production runWith with that root: nothing between the fetcher
// and the exit code is replaced.
type releaseHome struct {
	t      *testing.T
	repo   string
	sig    *attesttest.Sigstore
	served map[string][]byte
	fail   map[string]error
	asked  []string
}

func newReleaseHome(t *testing.T) *releaseHome {
	return &releaseHome{t: t, repo: deskkit.DefaultReleaseHome, sig: attesttest.New(t),
		served: map[string][]byte{}, fail: map[string]error{}}
}

func (h *releaseHome) url(tag, asset string) string {
	return strings.TrimSuffix(deskkit.ChecksumsURL(h.repo, tag), deskkit.ChecksumsAsset) + asset
}

// publish serves tag's checksums.txt and a bundle over exactly those bytes.
func (h *releaseHome) publish(tag, checksums string, o attesttest.Options) {
	o.Subjects = map[string]string{deskkit.ChecksumsAsset: sha256Hex([]byte(checksums))}
	h.served[h.url(tag, deskkit.ChecksumsAsset)] = []byte(checksums)
	h.served[h.url(tag, deskkit.ChecksumsAsset+releaseattest.BundleAssetExt)] = h.sig.Bundle(h.t, tag, o)
}

// publishAtMain serves tag as a dispatched run does: signed at main, with record listed
// in checksums.txt and served beside it.
func (h *releaseHome) publishAtMain(tag, checksums, record string) {
	checksums += sha256Hex([]byte(record)) + "  " + recordAsset + "\n"
	h.publish(tag, checksums, attesttest.Options{SAN: attesttest.SAN(mainRef)})
	h.served[h.url(tag, recordAsset)] = []byte(record)
}

func (h *releaseHome) get(u string) ([]byte, error) {
	h.asked = append(h.asked, u)
	if err := h.fail[u]; err != nil {
		return nil, err
	}
	if b, ok := h.served[u]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("GET %s: %w", u, deskkit.ErrNotFound)
}

func (h *releaseHome) run(args ...string) (int, string) {
	h.t.Helper()
	var out, errb bytes.Buffer
	code := runWith(args, &out, &errb, deps{fetch: h.get, cursorFetch: h.get, root: h.sig.Root(h.t)})
	return code, out.String() + errb.String()
}

func noFetch(t *testing.T) deskkit.Fetcher {
	return func(u string) ([]byte, error) {
		t.Errorf("unexpected fetch of %s", u)
		return nil, errors.New("unexpected fetch")
	}
}

func record(version string) string {
	return fmt.Sprintf(`{"schema":%q,"version":%q,"images":[]}`, recordSchema, version)
}

func pins(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, deskkit.AssayVersionsFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A fetched checksums.txt applies when it is attested and bound to the tag, at either
// ref the release workflow signs at.
//
// regression: #9460
func TestFetchedChecksumsAttested(t *testing.T) {
	const tag = "v0.14.0"
	for _, c := range []struct {
		name    string
		publish func(h *releaseHome)
		ref     string
		record  string
	}{
		{"tag ref", func(h *releaseHome) { h.publish(tag, checksumsFor('3'), attesttest.Options{}) }, "refs/tags/" + tag, ""},
		{"main ref with record", func(h *releaseHome) { h.publishAtMain(tag, checksumsFor('3'), record(tag)) }, mainRef, tag},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := writeDerivedFixture(t)
			h := newReleaseHome(t)
			c.publish(h)
			code, out := h.run("--root", root, "--to", tag, "--fetch")
			if code != exitOK {
				t.Fatalf("exit %d, want 0\n%s", code, out)
			}
			want := "statusgen-linux-amd64 " + tag + " " + strings.Repeat("3", 63) + "6\n"
			if got := pins(t, root); !strings.Contains(got, "assay "+tag+"\n") || !strings.Contains(got, want) {
				t.Errorf("pins do not carry the attested digests:\n%s", got)
			}
			for _, u := range h.asked {
				if !strings.Contains(out, "fetching "+u+"\n") {
					t.Errorf("%s was contacted unannounced:\n%s", u, out)
				}
			}

			// The same fetch, called directly, reports what it accepted the file on.
			var ann bytes.Buffer
			rel, err := attestedFetch{fetch: h.get, root: h.sig.Root(t), announce: &ann}.load(tag)
			if err != nil {
				t.Fatal(err)
			}
			if rel.Composition.Umbrella != tag || rel.Composition.Origin != h.url(tag, deskkit.ChecksumsAsset) {
				t.Errorf("composition %q from %q", rel.Composition.Umbrella, rel.Composition.Origin)
			}
			if rel.Signer.LogIndex != attesttest.LogIndex || rel.Binding.SignerRef != c.ref || rel.Binding.RecordVersion != c.record {
				t.Errorf("signer %+v binding %+v", rel.Signer, rel.Binding)
			}
			if (rel.Binding.RecordSHA256 != "") != (c.record != "") {
				t.Errorf("record digest %q for a %s signature", rel.Binding.RecordSHA256, c.ref)
			}
		})
	}
}

// Every fetched checksums.txt that is not attested, or not bound to the requested tag,
// refuses with exit 11 and leaves the adopter as it was.
//
// regression: #9460
func TestFetchedChecksumsUnattestedRefuses(t *testing.T) {
	const tag = "v0.14.0"
	const bundleAsset = deskkit.ChecksumsAsset + releaseattest.BundleAssetExt
	tagSigned := func(h *releaseHome) { h.publish(tag, checksumsFor('3'), attesttest.Options{}) }
	mainSigned := func(h *releaseHome) { h.publishAtMain(tag, checksumsFor('3'), record(tag)) }

	for _, c := range []struct {
		name  string
		setup func(h *releaseHome)
		check string // the failed check the message must name
	}{
		{"no bundle", func(h *releaseHome) {
			tagSigned(h)
			delete(h.served, h.url(tag, bundleAsset))
		}, "bundle could not be fetched"},
		{"oversized bundle", func(h *releaseHome) {
			tagSigned(h)
			u := h.url(tag, bundleAsset)
			// Still valid JSON for the right bytes: only the cap can refuse it.
			h.served[u] = append(h.served[u], bytes.Repeat([]byte(" "), releaseattest.MaxBundleBytes)...)
		}, "does not verify"},
		{"bundle transport error", func(h *releaseHome) {
			tagSigned(h)
			h.fail[h.url(tag, bundleAsset)] = errors.New("dial tcp: connection refused")
		}, "connection refused"},
		{"bundle for other bytes", func(h *releaseHome) {
			tagSigned(h)
			h.served[h.url(tag, deskkit.ChecksumsAsset)] = []byte(checksumsFor('4'))
		}, "does not verify"},
		{"wrong signer workflow", func(h *releaseHome) {
			san := strings.Replace(attesttest.SAN("refs/tags/"+tag), "release.yml", "ci.yml", 1)
			h.publish(tag, checksumsFor('3'), attesttest.Options{SAN: san})
		}, "does not verify"},
		{"mirror serves altered bytes", func(h *releaseHome) {
			h.repo = "example/mirror"
			tagSigned(h)
			h.served[h.url(tag, deskkit.ChecksumsAsset)] = []byte(checksumsFor('5'))
		}, "does not verify"},
		{"mirror signs for itself", func(h *releaseHome) {
			h.repo = "example/mirror"
			san := strings.Replace(attesttest.SAN("refs/tags/"+tag), deskkit.DefaultReleaseHome, h.repo, 1)
			h.publish(tag, checksumsFor('3'), attesttest.Options{SAN: san})
		}, "does not verify"},
		{"signed at another tag", func(h *releaseHome) {
			h.publish(tag, checksumsFor('3'), attesttest.Options{SAN: attesttest.SAN("refs/tags/v0.13.0")})
		}, "does not verify"},
		{"record names another version", func(h *releaseHome) {
			h.publishAtMain(tag, checksumsFor('3'), record("v0.13.0"))
		}, `names version "v0.13.0"`},
		{"record has another schema", func(h *releaseHome) {
			h.publishAtMain(tag, checksumsFor('3'), strings.Replace(record(tag), recordSchema, "other-v1", 1))
		}, `has schema "other-v1"`},
		{"record missing", func(h *releaseHome) {
			mainSigned(h)
			delete(h.served, h.url(tag, recordAsset))
		}, recordAsset + " could not be fetched"},
		{"record transport error", func(h *releaseHome) {
			mainSigned(h)
			h.fail[h.url(tag, recordAsset)] = errors.New("status 503")
		}, "status 503"},
		{"record not listed", func(h *releaseHome) {
			h.publish(tag, checksumsFor('3'), attesttest.Options{SAN: attesttest.SAN(mainRef)})
		}, "lists no " + recordAsset},
		{"record listed twice", func(h *releaseHome) {
			line := sha256Hex([]byte(record(tag))) + "  " + recordAsset + "\n"
			h.publishAtMain(tag, checksumsFor('3')+line, record(tag))
		}, "twice"},
		{"record sha differs", func(h *releaseHome) {
			mainSigned(h)
			h.served[h.url(tag, recordAsset)] = []byte(record(tag) + "\n")
		}, "but the verified checksums.txt lists"},
		{"oversized record", func(h *releaseHome) {
			h.publishAtMain(tag, checksumsFor('3'), record(tag)+strings.Repeat(" ", maxRecordBytes))
		}, "exceeds"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := writeDerivedFixture(t)
			before := snapshot(t, root)
			h := newReleaseHome(t)
			c.setup(h)
			url := h.url(tag, deskkit.ChecksumsAsset)
			for _, mode := range [][]string{{"--dry-run"}, nil} {
				code, out := h.run(append([]string{"--root", root, "--to", tag, "--fetch", "--release-home", h.repo}, mode...)...)
				if code != exitUnattested {
					t.Fatalf("%v: exit %d, want %d\n%s", mode, code, exitUnattested, out)
				}
				for _, want := range []string{url, tag + " is the target", c.check} {
					if !strings.Contains(out, want) {
						t.Errorf("message lacks %q:\n%s", want, out)
					}
				}
				if snapshot(t, root) != before {
					t.Fatal("a refusal changed the adopter")
				}
			}
		})
	}

	// The latest-stable path meets the same check.
	t.Run("latest", func(t *testing.T) {
		root := writeDerivedFixture(t)
		h := newReleaseHome(t)
		tagSigned(h)
		delete(h.served, h.url(tag, bundleAsset))
		h.served["https://api.github.com/repos/"+h.repo+"/releases/latest"] = []byte(`{"tag_name":"` + tag + `"}`)
		before := snapshot(t, root)
		if code, out := h.run("--root", root, "--fetch"); code != exitUnattested || snapshot(t, root) != before {
			t.Errorf("exit %d, want %d, adopter unchanged\n%s", code, exitUnattested, out)
		}
	})

	// The release pinned now is fetched too when nothing is materialised for it. Its
	// refusal is not the marker's could-not-determine, and its remedy works.
	for _, adopt := range []bool{false, true} {
		name := "pinned release"
		if adopt {
			name = "inferred pinned release"
		}
		t.Run(name, func(t *testing.T) {
			root := writeDerivedFixture(t)
			local := filepath.Join(root, "releases", "v0.12.0.checksums.txt")
			old, err := os.ReadFile(local)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(local); err != nil {
				t.Fatal(err)
			}
			args := []string{"--root", root, "--to", tag, "--fetch"}
			if adopt {
				args = append(args, "--adopt-umbrella-from-pins")
				d := strings.Repeat("1", 63)
				body := "statusgen v0.12.0 " + d + "6\ndesk-tools-linux-amd64 v0.12.0 " + d + "4\n"
				if err := os.WriteFile(filepath.Join(root, deskkit.AssayVersionsFile), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			h := newReleaseHome(t)
			tagSigned(h)
			h.served[h.url("v0.12.0", deskkit.ChecksumsAsset)] = old
			before := snapshot(t, root)

			code, out := h.run(args...)
			if code != exitUnattested {
				t.Fatalf("exit %d, want %d\n%s", code, exitUnattested, out)
			}
			for _, want := range []string{"v0.12.0 is the release pinned now", "releases/v0.12.0.checksums.txt", "is NOT verified", h.url("v0.12.0", deskkit.ChecksumsAsset)} {
				if !strings.Contains(out, want) {
					t.Errorf("message lacks %q:\n%s", want, out)
				}
			}
			if snapshot(t, root) != before {
				t.Fatal("a refusal changed the adopter")
			}

			if err := os.WriteFile(local, old, 0o644); err != nil {
				t.Fatal(err)
			}
			if code, out := h.run(args...); code != exitOK || !strings.Contains(pins(t, root), "assay "+tag+"\n") {
				t.Errorf("with the file materialised: exit %d, want 0 and a re-pin\n%s", code, out)
			}
		})
	}
}

// The hand-save remedy skips the check, so it is offered only when the pinned release's
// evidence could not be fetched, never when what was fetched failed the check, and never
// for a release that publishes an attestation (v1.0.62 and later).
//
// regression: #9460, #9646
func TestFetchedChecksumsRemedy(t *testing.T) {
	const target = "v1.1.0"
	const bundleAsset = deskkit.ChecksumsAsset + releaseattest.BundleAssetExt
	noBundle := func(h *releaseHome, pinned string) { delete(h.served, h.url(pinned, bundleAsset)) }
	for _, c := range []struct {
		name    string
		pinned  string
		setup   func(h *releaseHome, pinned string)
		offered bool
	}{
		{"no bundle", "v0.12.0", noBundle, true},
		{"no bundle, last release without one", "v1.0.61", noBundle, true},
		{"no bundle, first release with one", "v1.0.62", noBundle, false},
		{"no bundle, later release", "v1.0.106", noBundle, false},
		{"no bundle, build of a release with one", "v1.0.62+build.7", noBundle, false},
		{"record missing", "v0.12.0", func(h *releaseHome, pinned string) {
			h.publishAtMain(pinned, checksumsFor('1'), record(pinned))
			delete(h.served, h.url(pinned, recordAsset))
		}, true},
		{"wrong bytes", "v0.12.0", func(h *releaseHome, pinned string) {
			h.served[h.url(pinned, deskkit.ChecksumsAsset)] = []byte(checksumsFor('4'))
		}, false},
		{"wrong signer", "v0.12.0", func(h *releaseHome, pinned string) {
			h.publish(pinned, checksumsFor('1'), attesttest.Options{SAN: attesttest.SAN("refs/tags/v0.13.0")})
		}, false},
		{"record names another version", "v0.12.0", func(h *releaseHome, pinned string) {
			h.publishAtMain(pinned, checksumsFor('1'), record("v0.13.0"))
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			pinned := c.pinned
			root := fixtureAt(t, pinned)
			h := newReleaseHome(t)
			h.publish(pinned, checksumsFor('1'), attesttest.Options{})
			h.publish(target, checksumsFor('3'), attesttest.Options{})
			c.setup(h, pinned)
			code, out := h.run("--root", root, "--to", target, "--fetch")
			if code != exitUnattested || !strings.Contains(out, pinned+" is the release pinned now") {
				t.Fatalf("exit %d, want %d for the pinned release\n%s", code, exitUnattested, out)
			}
			if got := strings.Contains(out, "To go on from one, save its checksums.txt as "); got != c.offered {
				t.Errorf("remedy offered = %v, want %v:\n%s", got, c.offered, out)
			}
			if got := strings.Contains(out, "Do not save this checksums.txt by hand"); got == c.offered {
				t.Errorf("warning printed = %v, want %v:\n%s", got, !c.offered, out)
			}
			if !strings.Contains(out, "is NOT verified") {
				t.Errorf("message does not say a hand-saved file is not verified:\n%s", out)
			}
		})
	}
}

// fixtureAt is the derived fixture pinned at tag, with nothing materialised for it.
func fixtureAt(t *testing.T, tag string) string {
	t.Helper()
	root := writeDerivedFixture(t)
	if err := os.Remove(filepath.Join(root, "releases", "v0.12.0.checksums.txt")); err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(pins(t, root), "v0.12.0", tag)
	if err := os.WriteFile(filepath.Join(root, deskkit.AssayVersionsFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A materialised checksums.txt is the adopter's own act: it applies with no attestation
// and no contact, --fetch or not.
//
// regression: #9460
func TestMaterialisedChecksumsReadOffline(t *testing.T) {
	for _, extra := range [][]string{nil, {"--fetch"}} {
		root := writeDerivedFixture(t)
		var out, errb bytes.Buffer
		args := append([]string{"--root", root, "--to", "v0.13.0"}, extra...)
		code := runWith(args, &out, &errb, deps{fetch: noFetch(t), cursorFetch: noFetch(t), root: attesttest.New(t).Root(t)})
		if code != exitOK || !strings.Contains(pins(t, root), "assay v0.13.0\n") {
			t.Errorf("%v: exit %d, want 0 and a re-pin\n%s%s", extra, code, out.String(), errb.String())
		}
		if strings.Contains(errb.String(), "fetching ") {
			t.Errorf("%v: a contact was announced:\n%s", extra, errb.String())
		}
	}
}
