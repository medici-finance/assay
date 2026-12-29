// Package repin moves a repository's pins to a new assay release, and proves that a pull
// request did exactly that.
//
// Every value comes from the signed release. Which files change, and how, is said by a rules
// file in the repository itself (rules.go), read from the commit that the change starts from.
// The commits come out the same every time, so the check (Check) is: build them again, and
// compare one commit id. That covers contents, file modes, messages and authors together.
//
// Nothing of a pull request is executed, and nothing it says about itself is believed.
package repin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

// recordAsset is the release's own list of its images, its version and its commit.
const recordAsset = "release-images.json"

// Release is a release whose evidence was checked. Only LoadRelease makes one.
type Release struct {
	Tag     string
	Commit  string // what it was built from, as the signing certificate says
	Run     string // the number of the workflow run that built it, likewise
	Time    time.Time
	SumsSHA string            // sha256 of checksums.txt
	Sums    map[string]string // asset -> sha256
	order   []string          // the assets in the order of checksums.txt
	Images  map[string]string // name -> reference with tag and digest
	record  string            // the bytes of release-images.json
}

var (
	tagShape    = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
	commitShape = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sumLine     = regexp.MustCompile(`^([0-9a-f]{64}) [ *](\S+)$`)
	runShape    = regexp.MustCompile(`^https://github\.com/medici-finance/assay/actions/runs/([1-9]\d*)/attempts/[1-9]\d*$`)
	imageShape  = regexp.MustCompile(`^ghcr\.io/medici-finance/[a-z0-9/-]+:(v[0-9.]+)@(sha256:[0-9a-f]{64})$`)
)

// LoadRelease reads tag's checksums.txt, its attestation and release-images.json through get,
// and returns them only when the release workflow signed checksums.txt, checksums.txt names
// release-images.json, and that names this tag and the commit in the signing certificate.
func LoadRelease(tag string, get func(asset string) ([]byte, error), root releaseattest.Root) (Release, error) {
	fail := func(format string, a ...any) (Release, error) {
		return Release{}, fmt.Errorf("release %s: %s", tag, fmt.Sprintf(format, a...))
	}
	if !tagShape.MatchString(tag) {
		return fail("not a release tag")
	}
	raw, err := get(deskkit.ChecksumsAsset)
	if err != nil {
		return fail("%s could not be read: %v", deskkit.ChecksumsAsset, err)
	}
	bundle, err := get(deskkit.ChecksumsAsset + releaseattest.BundleAssetExt)
	if err != nil {
		return fail("its attestation could not be read: %v", err)
	}
	rel := Release{Tag: tag, SumsSHA: sha(raw), Sums: map[string]string{}, Images: map[string]string{}}
	signer, err := releaseattest.Verify(bundle, rel.SumsSHA, tag, root)
	if err != nil {
		return fail("its attestation does not verify: %v", err)
	}
	run := runShape.FindStringSubmatch(signer.RunURI)
	if !commitShape.MatchString(signer.Commit) || run == nil {
		return fail("its attestation does not say which commit and run it comes from")
	}
	rel.Commit, rel.Run, rel.Time = signer.Commit, run[1], time.Unix(signer.Time, 0).UTC()
	for _, l := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		m := sumLine.FindStringSubmatch(l)
		if m == nil || rel.Sums[m[2]] != "" {
			return fail("%s has a line that is not `<sha256>  <asset>`, or an asset twice", deskkit.ChecksumsAsset)
		}
		rel.Sums[m[2]] = m[1]
		rel.order = append(rel.order, m[2])
	}
	record, err := get(recordAsset)
	if err != nil {
		return fail("%s could not be read: %v", recordAsset, err)
	}
	if sha(record) != rel.Sums[recordAsset] {
		return fail("%s is not the file that %s names", recordAsset, deskkit.ChecksumsAsset)
	}
	var r struct {
		Schema   string
		Version  string
		Revision string `json:"source_revision"`
		Images   []struct{ Name, Ref string }
	}
	if err := json.Unmarshal(record, &r); err != nil {
		return fail("%s: %v", recordAsset, err)
	}
	if r.Schema != "release-images-v1" || r.Version != tag || r.Revision != rel.Commit {
		return fail("%s names version %q and commit %q, not this tag and the signed commit %s", recordAsset, r.Version, r.Revision, rel.Commit)
	}
	for _, i := range r.Images {
		m := imageShape.FindStringSubmatch(i.Ref)
		if m == nil || m[1] != tag || i.Name == "" || rel.Images[i.Name] != "" {
			return fail("%s: the image %q is named twice or not by tag and digest", recordAsset, i.Name)
		}
		rel.Images[i.Name] = i.Ref
	}
	rel.record = string(record)
	return rel, nil
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
