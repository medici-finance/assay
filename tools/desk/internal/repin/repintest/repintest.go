// Package repintest publishes throwaway releases of assay for tests: signed by a throwaway
// Sigstore instance, and served from a map.
package repintest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
)

// Source is the commit that every release is built from.
const Source = "1234567890abcdef1234567890abcdef12345678"

// Web is a release home that a test can spoil.
type Web struct {
	Pages map[string]string
	Root  releaseattest.Root
}

// Get is a deskkit.Fetcher.
func (w *Web) Get(url string) ([]byte, error) {
	if p, ok := w.Pages[url]; ok {
		return []byte(p), nil
	}
	return nil, fmt.Errorf("GET %s: %w", url, deskkit.ErrNotFound)
}

// Release says what to publish. Only Tag must be given.
type Release struct {
	Tag    string
	Commit string // what the signing certificate says
	Run    string // likewise, as an address
	Assets []string
	Images map[string]string   // name -> reference
	Sums   func(string) string // changes checksums.txt before it is signed
	After  func(*Web, string)  // changes a page after everything was signed
}

// URL is where an asset of a release lies.
func URL(tag, asset string) string {
	return "https://github.com/" + deskkit.DefaultReleaseHome + "/releases/download/" + tag + "/" + asset
}

// Hex is the sha256 of s. The content of an asset is its name and the tag.
func Hex(s string) string {
	b := sha256.Sum256([]byte(s))
	return hex.EncodeToString(b[:])
}

// Publish signs and publishes a release, and makes it the latest one.
func Publish(t testing.TB, r Release) *Web {
	t.Helper()
	if r.Commit == "" {
		r.Commit = Source
	}
	if r.Run == "" {
		r.Run = "https://github.com/medici-finance/assay/actions/runs/4711/attempts/1"
	}
	if r.Assets == nil {
		r.Assets = []string{"tool-linux", "tool-darwin"}
	}
	if r.Images == nil {
		r.Images = map[string]string{"runner": "ghcr.io/medici-finance/runner:" + r.Tag + "@sha256:" + Hex("runner"+r.Tag)}
	}
	var images []map[string]string
	for _, n := range slices.Sorted(maps.Keys(r.Images)) {
		images = append(images, map[string]string{"name": n, "ref": r.Images[n]})
	}
	record, err := json.MarshalIndent(map[string]any{"schema": "release-images-v1", "version": r.Tag, "source_revision": Source, "images": images}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	sums := ""
	for _, a := range r.Assets {
		sums += Hex(a+r.Tag) + "  " + a + "\n"
	}
	sums += Hex(string(record)) + "  " + "release-images.json" + "\n"
	if r.Sums != nil {
		sums = r.Sums(sums)
	}
	ss := attesttest.New(t)
	bundle := ss.Bundle(t, r.Tag, attesttest.Options{Subjects: map[string]string{deskkit.ChecksumsAsset: Hex(sums)}, Commit: r.Commit, RunURI: r.Run})
	w := &Web{Root: ss.Root(t), Pages: map[string]string{
		"https://api.github.com/repos/" + deskkit.DefaultReleaseHome + "/releases/latest":             `{"tag_name": "` + r.Tag + `"}`,
		URL(r.Tag, deskkit.ChecksumsAsset):                                                            sums,
		URL(r.Tag, deskkit.ChecksumsAsset+releaseattest.BundleAssetExt):                               string(bundle),
		URL(r.Tag, "release-images.json"):                                                             string(record),
		"https://raw.githubusercontent.com/" + deskkit.DefaultReleaseHome + "/" + Source + "/copy.sh": "echo " + r.Tag + "\n",
	}}
	if r.After != nil {
		r.After(w, r.Tag)
	}
	return w
}
