package main

// attested.go — the verified fetch of a release's checksums.txt.
//
// Every digest a re-pin writes comes from checksums.txt, so bytes that arrive over
// the network are not parsed until two things hold:
//
//  1. the release workflow's attestation on them verifies (internal/releaseattest).
//     The signer is compiled in: --release-home moves where the bytes come from,
//     never who must have signed them.
//  2. they are bound to the requested tag. A run on a tag push signs at
//     refs/tags/<tag>, which is the binding. A dispatched run signs at
//     refs/heads/main for whatever tag it cuts, and checksums.txt names no version,
//     so there the release's own release-images.json supplies it: its sha256 must
//     equal its line in the verified checksums.txt, and its version must be the tag.
//
// Nothing skips either step. A file the adopter materialised under releases/ is
// their own explicit act: it never reaches this code.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

const (
	firstAttested  = "v1.0.62"             // the first release that publishes an attestation
	recordAsset    = "release-images.json" // the release's version record
	recordSchema   = "release-images-v1"
	maxRecordBytes = releaseattest.MaxBundleBytes
)

// unattestedError is a refusal of a fetched checksums.txt. It holds the cause as text
// and does not unwrap it: a 404 on the bundle must never read as deskkit.ErrNotFound,
// which would turn "this release is not attested" into "no such release".
type unattestedError struct {
	url   string // the checksums.txt that was refused
	tag   string
	check string // which check failed, and how
	// unfetched: the bundle or the record could not be fetched. False means what was
	// fetched failed a check, so a hand-saved copy of it would only skip that check.
	unfetched bool
}

func (e *unattestedError) Error() string {
	return fmt.Sprintf("%s (release %s) is not accepted: %s", e.url, e.tag, e.check)
}

// tagBinding is what ties a verified checksums.txt to its tag. The record fields are
// empty when SignerRef is the tag's own ref.
type tagBinding struct {
	SignerRef     string
	RecordVersion string
	RecordSHA256  string
}

// attestedRelease is one release's composition with the evidence it was accepted on.
type attestedRelease struct {
	Composition deskkit.Composition
	SHA256      string // of the checksums.txt the composition was parsed from
	Signer      releaseattest.Signer
	Binding     tagBinding
}

// attestedFetch fetches from one release home and verifies under one trusted root.
type attestedFetch struct {
	home     string // "" means deskkit.DefaultReleaseHome
	fetch    deskkit.Fetcher
	root     releaseattest.Root
	announce io.Writer // one `fetching <url>` line before each contact
}

// load fetches, verifies and parses tag's checksums.txt from the release home. It never
// reads a local file, so a caller that must not rest on a materialised one calls it
// directly. An attestation or binding refusal is an *unattestedError.
func (f attestedFetch) load(tag string) (attestedRelease, error) {
	url := deskkit.ChecksumsURL(f.releaseHome(), tag)
	_, _ = fmt.Fprintf(f.announce, "fetching %s\n", url)
	raw, signer, binding, err := f.checksums(url, tag)
	if err != nil {
		return attestedRelease{}, err
	}
	comp, err := deskkit.ParseChecksums(tag, raw)
	if err != nil {
		return attestedRelease{}, err
	}
	comp.Origin = url
	return attestedRelease{Composition: comp, SHA256: sha256Hex(raw), Signer: signer, Binding: binding}, nil
}

// fetchURL is the deskkit.Fetcher a CompositionSource gets under --fetch. The source
// announces the URL it asks for; the bundle and record contacts are announced here.
func (f attestedFetch) fetchURL(url string) ([]byte, error) {
	rest, isChecksums := strings.CutSuffix(url, "/"+deskkit.ChecksumsAsset)
	if !isChecksums {
		return f.fetch(url) // the release home's "latest" answer: a tag name, not a digest
	}
	tag, ok := strings.CutPrefix(rest, strings.TrimSuffix(deskkit.ChecksumsURL(f.releaseHome(), ""), "/"+deskkit.ChecksumsAsset))
	if !ok {
		return nil, &unattestedError{url: url, tag: "unknown", check: "the URL is not a release of " + f.releaseHome()}
	}
	raw, _, _, err := f.checksums(url, tag)
	return raw, err
}

func (f attestedFetch) releaseHome() string {
	if f.home == "" {
		return deskkit.DefaultReleaseHome
	}
	return f.home
}

// checksums returns the bytes at url only once they are attested and bound to tag. An
// error fetching checksums.txt itself passes through unchanged: whether that release
// exists is the caller's question, not an attestation finding.
func (f attestedFetch) checksums(url, tag string) ([]byte, releaseattest.Signer, tagBinding, error) {
	refuse := func(format string, a ...any) ([]byte, releaseattest.Signer, tagBinding, error) {
		return nil, releaseattest.Signer{}, tagBinding{}, &unattestedError{url: url, tag: tag, check: fmt.Sprintf(format, a...)}
	}
	unfetched := func(format string, a ...any) ([]byte, releaseattest.Signer, tagBinding, error) {
		return nil, releaseattest.Signer{}, tagBinding{}, &unattestedError{url: url, tag: tag, check: fmt.Sprintf(format, a...), unfetched: true}
	}
	raw, err := f.fetch(url)
	if err != nil {
		return nil, releaseattest.Signer{}, tagBinding{}, err
	}
	bundleURL := url + releaseattest.BundleAssetExt
	_, _ = fmt.Fprintf(f.announce, "fetching %s\n", bundleURL)
	bundle, err := f.fetch(bundleURL)
	if err != nil {
		return unfetched("its attestation bundle could not be fetched: %v", err)
	}
	signer, err := releaseattest.Verify(bundle, sha256Hex(raw), tag, f.root)
	if err != nil {
		return refuse("its attestation does not verify: %v", err)
	}
	binding := tagBinding{SignerRef: signer.Ref}
	if signer.Ref == "refs/tags/"+tag {
		return raw, signer, binding, nil
	}
	if signer.Ref != "refs/heads/main" {
		return refuse("tag binding: it was signed at %s, which does not name %s", signer.Ref, tag)
	}

	want, err := recordDigest(raw)
	if err != nil {
		return refuse("tag binding: %v", err)
	}
	recordURL := strings.TrimSuffix(url, deskkit.ChecksumsAsset) + recordAsset
	_, _ = fmt.Fprintf(f.announce, "fetching %s\n", recordURL)
	record, err := f.fetch(recordURL)
	if err != nil {
		return unfetched("tag binding: %s could not be fetched: %v", recordAsset, err)
	}
	if len(record) > maxRecordBytes {
		return refuse("tag binding: %s exceeds %d bytes", recordAsset, maxRecordBytes)
	}
	if got := sha256Hex(record); got != want {
		return refuse("tag binding: %s has sha256 %s, but the verified checksums.txt lists %s", recordAsset, got, want)
	}
	var rec struct {
		Schema  string `json:"schema"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(record, &rec); err != nil {
		return refuse("tag binding: %s does not parse: %v", recordAsset, err)
	}
	if rec.Schema != recordSchema {
		return refuse("tag binding: %s has schema %q, want %q", recordAsset, rec.Schema, recordSchema)
	}
	if rec.Version != tag {
		return refuse("tag binding: %s names version %q, not %s", recordAsset, rec.Version, tag)
	}
	binding.RecordVersion, binding.RecordSHA256 = rec.Version, want
	return raw, signer, binding, nil
}

// recordDigest reads the record's line from a checksums.txt. ParseChecksums drops it:
// the record is not a pinnable artifact.
func recordDigest(checksums []byte) (string, error) {
	digest := ""
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != recordAsset {
			continue
		}
		if digest != "" {
			return "", fmt.Errorf("checksums.txt lists %s twice", recordAsset)
		}
		digest = fields[0]
	}
	if digest == "" {
		return "", fmt.Errorf("it was signed at refs/heads/main and lists no %s to name its release", recordAsset)
	}
	return digest, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// refusedUnattested prints the exit-11 refusal and reports true when err carries an
// unattestedError. pinned says the release was read as the one pinned now; a target that
// is also the recorded umbrella counts as pinned. The hand-save remedy is offered only
// for a pinned release older than the first attested one, and only when its evidence
// could not be fetched.
func refusedUnattested(stderr io.Writer, root, relDir string, pinned bool, err error) bool {
	var u *unattestedError
	if !errors.As(err, &u) {
		return false
	}
	if umbrella, present, perr := deskkit.UmbrellaPin(root); perr == nil && present && umbrella == u.tag {
		pinned = true
	}
	role := "the target"
	if pinned {
		role = "the release pinned now"
	}
	_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — %s is %s, and its fetched checksums.txt is not accepted.\n"+
		"  url: %s\n  failed check: %s\nNothing was written.\n", u.tag, role, u.url, u.check)
	switch {
	case !u.unfetched:
		_, _ = fmt.Fprintln(stderr, "Do not save this checksums.txt by hand to go on: what was fetched failed the check, and a hand-saved file is NOT verified.")
	case pinned && !predatesAttestation(u.tag):
		_, _ = fmt.Fprintf(stderr, "Do not save this checksums.txt by hand to go on: releases from %s on publish an attestation, and a hand-saved file is NOT verified. Run again later; if it still cannot be fetched, report it to the release home.\n", firstAttested)
	case pinned:
		_, _ = fmt.Fprintf(stderr, "Releases before %s publish no attestation. To go on from one, save its checksums.txt as %s and run again. A file you place there is NOT verified: upgrade-assay uses it as it is, so take it from a source you trust.\n",
			firstAttested, filepath.Join(relDir, deskkit.ChecksumsFileName(u.tag)))
	}
	return true
}

// predatesAttestation reports whether tag is a release, or a +build of one, older than
// firstAttested. A tag that is neither is not known to be older.
func predatesAttestation(tag string) bool {
	core, _, _ := strings.Cut(tag, "+")
	order, ok := deskkit.CompareReleaseTags(core, firstAttested)
	return ok && order < 0
}
