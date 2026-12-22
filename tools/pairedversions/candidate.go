package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The compatibility desk candidate pins the five role images of one umbrella
// release. Its pin went stale for more than thirty releases because no release step
// moved it and nothing reddened when it fell behind (#8261). Assertions (e) and
// (f) below are that check; `stamp-candidate` is the step that moves it. The
// release roll runs it once a maintainer applies the staged release.yml.patch.
const (
	candidateDir           = "containers/k8s/components/compatibility-cellctl"
	candidatePath          = candidateDir + "/candidate.json"
	candidateRecordPath    = candidateDir + "/candidate-release-images.json"
	candidateWorkloadsPath = candidateDir + "/workloads.yaml"
	candidateExamplePath   = "containers/k8s/compatibility/cellctl-config.example.json"
	// imagesAsset is the release record the candidate copies verbatim. The
	// release lists its sha256 in checksums.txt, which is what binds the copy
	// to the published release rather than to a local build.
	imagesAsset     = "release-images.json"
	candidateSchema = "cell-kube-compat-candidate-v1"
)

// candidateRoles are the desk roles the candidate pins, in the order
// candidate.json lists them.
var candidateRoles = []string{"the-desk", "intake-desk", "worker-desk", "pr-review-desk", "verify-desk"}

// candidateConsumers are the files that carry the role image references
// outside candidate.json. Each must name every role, and only the pinned ref.
var candidateConsumers = []string{candidateWorkloadsPath, candidateExamplePath}

var (
	sourceRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// roleRefRe finds a role image reference in a consumer file, whatever
	// release it names. Its first group is the role.
	roleRefRe = regexp.MustCompile(`ghcr\.io/[a-z0-9._-]+/[a-z0-9._-]+/(` + strings.Join(candidateRoles, "|") + `):v[0-9]+\.[0-9]+\.[0-9]+@sha256:[0-9a-f]{64}`)
)

// imageRecord is a release-images-v1 record. Field set and shape follow
// tools/release/images_contract.py; this reader needs only the desk roles.
type imageRecord struct {
	Schema         string `json:"schema"`
	Version        string `json:"version"`
	SourceRevision string `json:"source_revision"`
	Repository     string `json:"repository"`
	Images         []struct {
		Name     string `json:"name"`
		Platform string `json:"platform"`
		Ref      string `json:"ref"`
	} `json:"images"`
}

// candidateFile is candidate.json.
type candidateFile struct {
	Schema         string            `json:"schema"`
	State          string            `json:"state"`
	SourceRevision string            `json:"source_revision"`
	RecordSHA256   string            `json:"record_sha256"`
	Images         map[string]string `json:"images"`
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// parseImageRecord reads a release record published by home and returns its
// desk role references. A record with a role missing is refused: the
// candidate must never be pinned to fewer roles than it deploys.
func parseImageRecord(raw []byte, home string) (*imageRecord, map[string]string, error) {
	var rec imageRecord
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return nil, nil, fmt.Errorf("not a release-images-v1 record: %v", err)
	}
	if rec.Schema != "release-images-v1" {
		return nil, nil, fmt.Errorf("record schema is %q, not release-images-v1", rec.Schema)
	}
	if _, ok := parseTag(rec.Version); !ok {
		return nil, nil, fmt.Errorf("record version %q is not a plain vX.Y.Z release tag", rec.Version)
	}
	if !sourceRe.MatchString(rec.SourceRevision) {
		return nil, nil, fmt.Errorf("record source_revision %q is not a full commit id", rec.SourceRevision)
	}
	if rec.Repository != home {
		return nil, nil, fmt.Errorf("record names repository %q, not the release home %s", rec.Repository, home)
	}
	refs := map[string]string{}
	for _, img := range rec.Images {
		if !isRole(img.Name) {
			continue
		}
		want := regexp.MustCompile(`^ghcr\.io/` + regexp.QuoteMeta(home+"/"+img.Name+":"+rec.Version) + `@sha256:[0-9a-f]{64}$`)
		if _, dup := refs[img.Name]; dup {
			return nil, nil, fmt.Errorf("record lists role image %s twice", img.Name)
		}
		if img.Platform != "linux/amd64" || !want.MatchString(img.Ref) {
			return nil, nil, fmt.Errorf("record's %s image %q is not a linux/amd64 %s reference pinned by digest", img.Name, img.Ref, rec.Version)
		}
		refs[img.Name] = img.Ref
	}
	for _, role := range candidateRoles {
		if refs[role] == "" {
			return nil, nil, fmt.Errorf("record carries no %s image digest", role)
		}
	}
	return &rec, refs, nil
}

func isRole(name string) bool {
	for _, r := range candidateRoles {
		if r == name {
			return true
		}
	}
	return false
}

// checkCandidate runs assertions (e) and (f) over the compatibility candidate.
//
//	(e) candidate.json, its verbatim record copy and every consumer file agree,
//	    and the copy is byte-for-byte the release-images.json the named release
//	    of home published (its sha256 is that release's checksums.txt entry).
//	(f) no newer published release of home has gone un-pinned for longer than
//	    currencyGrace — the same rule (d) applies to the pairing pins.
func (c *checker) checkCandidate(root, home string) {
	raw, err := os.ReadFile(filepath.Join(root, candidatePath))
	if err != nil {
		c.failf("could-not-check: reading %s: %v", candidatePath, err)
		return
	}
	var cand candidateFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cand); err != nil {
		c.failf("could-not-check: parsing %s: %v", candidatePath, err)
		return
	}
	if cand.Schema != candidateSchema || cand.State != "published" {
		c.failf("%s is not a published %s candidate (schema %q, state %q)", candidatePath, candidateSchema, cand.Schema, cand.State)
		return
	}
	record, err := os.ReadFile(filepath.Join(root, candidateRecordPath))
	if err != nil {
		c.failf("could-not-check: reading %s: %v", candidateRecordPath, err)
		return
	}
	recSHA := sha256Hex(record)
	if recSHA != cand.RecordSHA256 {
		c.failf("%s record_sha256 is %s but %s hashes to %s — the copy is not the record the candidate names",
			candidatePath, cand.RecordSHA256, candidateRecordPath, recSHA)
	}
	rec, refs, err := parseImageRecord(record, home)
	if err != nil {
		c.failf("%s: %v", candidateRecordPath, err)
		return
	}
	if rec.SourceRevision != cand.SourceRevision {
		c.failf("%s source_revision %s differs from its record's %s", candidatePath, cand.SourceRevision, rec.SourceRevision)
	}
	if len(cand.Images) != len(candidateRoles) {
		c.failf("%s pins %d images; the candidate deploys exactly %d roles (%s)", candidatePath, len(cand.Images), len(candidateRoles), strings.Join(candidateRoles, ", "))
	}
	for _, role := range candidateRoles {
		if cand.Images[role] != refs[role] {
			c.failf("%s pins %s as %q but its %s record publishes %q", candidatePath, role, cand.Images[role], rec.Version, refs[role])
		}
	}
	for _, consumer := range candidateConsumers {
		c.checkConsumer(root, consumer, refs)
	}

	rel, err := c.release(home, rec.Version)
	if errors.Is(err, errNoRelease) {
		c.failf("%s pins %s, which is NOT a published release of %s", candidatePath, rec.Version, home)
		return
	}
	if err != nil {
		c.failf("could-not-check: %s: could not read release %s of %s: %v — the record copy cannot be corroborated, so this run is not green",
			candidatePath, rec.Version, home, err)
		return
	}
	if rel.Draft {
		c.failf("%s pins %s, which is a DRAFT release of %s", candidatePath, rec.Version, home)
		return
	}
	if want, ok := rel.Checksums[imagesAsset]; !ok {
		c.failf("could-not-check: %s: release %s of %s lists no %s in checksums.txt, so the record copy cannot be corroborated",
			candidatePath, rec.Version, home, imagesAsset)
	} else if want != recSHA {
		c.failf("%s hashes to %s but release %s of %s publishes %s with sha256 %s — copy the published record verbatim, never a local build's",
			candidateRecordPath, recSHA, rec.Version, home, imagesAsset, want)
	}

	l := c.lagBehind(candidatePath, home, rec.Version)
	if l == nil {
		return
	}
	if l.lag <= currencyGrace {
		c.notef("%s pins %s; %s is the latest published release of %s (%d newer). The pin has lagged since %s was published %s, %s ago, inside the %s grace window. Re-pin before %s, when this becomes a failure.",
			candidatePath, rec.Version, l.newest.Tag, home, l.missed, l.firstMissed.Tag, l.firstMissed.PublishedAt.UTC().Format(time.RFC3339), days(l.lag), days(currencyGrace), l.firstMissed.PublishedAt.Add(currencyGrace).UTC().Format(time.RFC3339))
		return
	}
	c.failf("%s pins %s, but %s is the latest published release of %s (%d newer). The pin has lagged since %s was published %s, %s ago, past the %s grace window. Re-pin from the published record: download %s and checksums.txt from release %s, then run `go run . stamp-candidate --root ../.. --record <release-images.json> --checksums <checksums.txt>` from tools/pairedversions.",
		candidatePath, rec.Version, l.newest.Tag, home, l.missed, l.firstMissed.Tag, l.firstMissed.PublishedAt.UTC().Format(time.RFC3339), days(l.lag), days(currencyGrace), imagesAsset, l.newest.Tag)
}

// checkConsumer asserts that a consumer file names every role and names each
// only by its pinned reference.
func (c *checker) checkConsumer(root, rel string, refs map[string]string) {
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		c.failf("could-not-check: reading %s: %v", rel, err)
		return
	}
	seen := map[string]bool{}
	for _, m := range roleRefRe.FindAllSubmatch(b, -1) {
		role, ref := string(m[1]), string(m[0])
		seen[role] = true
		if ref != refs[role] {
			c.failf("%s names %s as %q, not the candidate pin %q", rel, role, ref, refs[role])
		}
	}
	for _, role := range candidateRoles {
		if !seen[role] {
			c.failf("%s names no %s image — the candidate pin has no consumer for that role", rel, role)
		}
	}
}

// stampCandidate re-pins the candidate to a published release record: it
// copies the record verbatim, rewrites candidate.json and moves every role
// reference in the consumer files. checksums is that release's checksums.txt;
// the record must be the one it lists. A candidate already pinned to a newer
// release is left alone (the same floor rule the release's other post-cut
// stamps follow). custody.json is never touched: re-pinning is not
// qualification. It returns a one-line summary.
func stampCandidate(root, home string, record, checksums []byte) (string, error) {
	sums, err := parseChecksums(checksums)
	if err != nil {
		return "", fmt.Errorf("checksums.txt: %v", err)
	}
	recSHA := sha256Hex(record)
	if want, ok := sums[imagesAsset]; !ok {
		return "", fmt.Errorf("checksums.txt lists no %s", imagesAsset)
	} else if want != recSHA {
		return "", fmt.Errorf("%s hashes to %s but checksums.txt lists %s", imagesAsset, recSHA, want)
	}
	rec, refs, err := parseImageRecord(record, home)
	if err != nil {
		return "", err
	}
	target, _ := parseTag(rec.Version)

	candPath := filepath.Join(root, candidatePath)
	raw, err := os.ReadFile(candPath)
	if err != nil {
		return "", err
	}
	var cur candidateFile
	if err := json.Unmarshal(raw, &cur); err != nil {
		return "", fmt.Errorf("parsing %s: %v", candidatePath, err)
	}
	if m := roleRefRe.FindStringSubmatch(cur.Images[candidateRoles[0]]); m != nil {
		at := m[0][strings.Index(m[0], ":v")+1 : strings.Index(m[0], "@")]
		if pinned, ok := parseTag(at); ok && tagLess(target, pinned) {
			return fmt.Sprintf("candidate already pins %s (above %s); left in place", at, rec.Version), nil
		}
	}

	consumers := map[string][]byte{}
	for _, rel := range candidateConsumers {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			return "", err
		}
		seen := map[string]bool{}
		out := roleRefRe.ReplaceAllFunc(b, func(m []byte) []byte {
			role := string(roleRefRe.FindSubmatch(m)[1])
			seen[role] = true
			return []byte(refs[role])
		})
		for _, role := range candidateRoles {
			if !seen[role] {
				return "", fmt.Errorf("%s names no %s image to re-pin", rel, role)
			}
		}
		consumers[rel] = out
	}

	var body strings.Builder
	fmt.Fprintf(&body, "{\n  \"schema\": %q,\n  \"state\": \"published\",\n  \"source_revision\": %q,\n  \"record_sha256\": %q,\n  \"images\": {\n",
		candidateSchema, rec.SourceRevision, recSHA)
	for i, role := range candidateRoles {
		sep := ","
		if i == len(candidateRoles)-1 {
			sep = ""
		}
		fmt.Fprintf(&body, "    %q: %q%s\n", role, refs[role], sep)
	}
	body.WriteString("  }\n}\n")

	writes := []struct {
		rel string
		b   []byte
	}{{candidateRecordPath, record}, {candidatePath, []byte(body.String())}}
	for _, rel := range candidateConsumers {
		writes = append(writes, struct {
			rel string
			b   []byte
		}{rel, consumers[rel]})
	}
	for _, w := range writes {
		if err := os.WriteFile(filepath.Join(root, w.rel), w.b, 0o644); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("candidate pinned to %s (source %s, record sha256 %s)", rec.Version, rec.SourceRevision, recSHA), nil
}

// candidatePaths are the files stampCandidate may write, for the release step
// to stage.
func candidatePaths() []string {
	return append([]string{candidatePath, candidateRecordPath}, candidateConsumers...)
}
