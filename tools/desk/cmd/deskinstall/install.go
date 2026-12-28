package main

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"gopkg.in/yaml.v3"
)

// Fetcher downloads a release asset by URL. Injected in tests so the
// acquire→verify→place flow runs fully offline; nil in production means
// httpFetch (net/http, no external tool dependency).
type Fetcher func(url string) ([]byte, error)

// Options drives one install run.
type Options struct {
	ManifestPath string  // path to the pin manifest (paired-versions.yaml)
	DestDir      string  // PATH-resolvable directory the verified binaries land in
	Platform     string  // "windows-amd64" etc.; empty => detect from this host
	Fetch        Fetcher // nil => httpFetch
	Out          io.Writer
	// TrustedRoot is the Sigstore root the attestation check trusts; zero => the
	// embedded public-good root. Tests inject a throwaway root.
	TrustedRoot releaseattest.Root

	// pins, when set, replaces ManifestPath and Platform: the caller resolved them already.
	pins []pin
	// noHooks leaves out the tarball's hooks/ files, which belong in a checkout.
	noHooks bool
}

// componentManifest is one component's (statusgen / desk-tools) pin block in the
// manifest: a release home, a single pinned tag, and per-platform pin lines.
type componentManifest struct {
	ReleaseHome string            `yaml:"release_home"`
	Tag         string            `yaml:"tag"`
	Platforms   map[string]string `yaml:"platforms"`
}

// pairedVersions is the parsed manifest. Only the fields this installer needs.
type pairedVersions struct {
	Statusgen componentManifest `yaml:"statusgen"`
	DeskTools componentManifest `yaml:"desk-tools"`
}

// pin is a resolved, validated per-platform pin: the asset name, the pinned tag,
// and the expected sha256 the download is checked against.
type pin struct {
	component string // "statusgen" / "desk-tools"
	asset     string // e.g. statusgen-windows-amd64.exe
	tag       string // e.g. v0.26.0
	sha256    string // 64 lowercase hex
	home      string // release home, e.g. medici-finance/assay
	name      string // the file name a single binary is placed under; empty => asset
}

var (
	reSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reTag    = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
)

// detectPlatform reports this host's "<os>-<arch>" token (e.g. windows-amd64).
func detectPlatform() string { return runtime.GOOS + "-" + runtime.GOARCH }

// resolvePin extracts and VALIDATES the pin for one platform from a component
// block. It REFUSES (never guesses) when the platform line is absent, malformed,
// tag-mismatched, or carries a non-conforming sha256 — the security value the
// verify step compares against must itself be a well-formed, pinned digest.
func resolvePin(component string, m componentManifest, platform string) (pin, error) {
	line, ok := m.Platforms[platform]
	if !ok {
		return pin{}, fmt.Errorf("%s: no pin line for platform %q in the manifest — refusing to guess", component, platform)
	}
	fields := strings.Fields(line)
	if len(fields) != 3 {
		return pin{}, fmt.Errorf("%s/%s: malformed pin %q — want '<asset> <tag> <sha256>'", component, platform, line)
	}
	asset, tag, sum := fields[0], fields[1], fields[2]
	if !reTag.MatchString(tag) {
		return pin{}, fmt.Errorf("%s/%s: pin tag %q is not a pinned semver tag", component, platform, tag)
	}
	if tag != m.Tag {
		return pin{}, fmt.Errorf("%s/%s: pin tag %q disagrees with component tag %q", component, platform, tag, m.Tag)
	}
	if !reSHA256.MatchString(sum) {
		return pin{}, fmt.Errorf("%s/%s: sha256 %q is not 64 lowercase hex", component, platform, sum)
	}
	if m.ReleaseHome == "" {
		return pin{}, fmt.Errorf("%s: manifest has no release_home", component)
	}
	return pin{component: component, asset: asset, tag: tag, sha256: sum, home: m.ReleaseHome}, nil
}

// assetURL builds the release-download URL for a resolved pin.
func assetURL(p pin) string {
	return fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", p.home, p.tag, p.asset)
}

// verifySHA256 is the first of the two controls every downloaded asset passes:
// it computes the sha256 of the downloaded bytes and REFUSES on any mismatch
// with the reviewed pin. The second, the attestation check
// (internal/releaseattest), runs after it and fails for a different reason. It
// never warns-and-continues: a mismatch is a returned error, and the caller
// places nothing.
func verifySHA256(got []byte, wantHex string) error {
	sum := sha256.Sum256(got)
	gotHex := hex.EncodeToString(sum[:])
	if gotHex != wantHex {
		return fmt.Errorf("sha256 mismatch: got %s, pinned %s — refusing to install unverified bytes", gotHex, wantHex)
	}
	return nil
}

// manifestPins resolves both components' pins up front, so an absent or malformed pin refuses
// before any download.
func manifestPins(path, platform string) ([]pin, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest %s: %w", path, err)
	}
	var pv pairedVersions
	if err := yaml.Unmarshal(raw, &pv); err != nil {
		return nil, fmt.Errorf("parsing manifest %s: %w", path, err)
	}
	statusgen, err := resolvePin("statusgen", pv.Statusgen, platform)
	if err != nil {
		return nil, err
	}
	deskTools, err := resolvePin("desk-tools", pv.DeskTools, platform)
	if err != nil {
		return nil, err
	}
	return []pin{statusgen, deskTools}, nil
}

// Install runs the full acquire→verify→place flow. It is two-phase by design:
// EVERY component is fetched, sha256-verified AND attestation-verified FIRST;
// only if all verify does anything get written to DestDir. A failure of either
// check on any component therefore leaves nothing installed — the negative-path
// guarantee the security rows assert. The attestation check
// (internal/releaseattest) is mandatory: no option or flag skips it.
func Install(opts Options) error {
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	platform := opts.Platform
	if platform == "" {
		platform = detectPlatform()
	}
	fetch, fetchBundle := opts.Fetch, opts.Fetch
	if fetch == nil {
		fetch, fetchBundle = httpFetch, httpFetchBundle
	}

	resolved := opts.pins
	if resolved == nil {
		var err error
		if resolved, err = manifestPins(opts.ManifestPath, platform); err != nil {
			return err
		}
	}

	// Phase 1 — fetch + VERIFY (sha256 pin, then attestation) every component.
	// Nothing is written yet.
	type verified struct {
		pin   pin
		bytes []byte
	}
	staged := make([]verified, 0, len(resolved))
	for _, p := range resolved {
		body, err := fetch(assetURL(p))
		if err != nil {
			return fmt.Errorf("%s: downloading %s: %w", p.component, p.asset, err)
		}
		if err := verifySHA256(body, p.sha256); err != nil {
			// Load-bearing refusal: FIRST post-download step, before any placement.
			return fmt.Errorf("%s (%s): %w", p.component, p.asset, err)
		}
		// Second, independent check: the pinned bytes must be the bytes this
		// repo's release workflow attested, run either by the push of the pinned
		// tag or by workflow_dispatch from main. A re-pin to
		// substituted bytes passes the sha256 check and fails here.
		bundle, err := fetchBundle(assetURL(p) + releaseattest.BundleAssetExt)
		if err != nil {
			return fmt.Errorf("%s (%s): attestation: downloading %s%s: %w — refusing to install bytes without a verifiable attestation",
				p.component, p.asset, p.asset, releaseattest.BundleAssetExt, err)
		}
		if _, err := releaseattest.Verify(bundle, p.sha256, p.tag, opts.TrustedRoot); err != nil {
			return fmt.Errorf("%s (%s): attestation: %w — refusing to install", p.component, p.asset, err)
		}
		staged = append(staged, verified{pin: p, bytes: body})
	}

	// Phase 2 — place only verified bytes. Reached only when every hash matched
	// and every attestation verified.
	if err := os.MkdirAll(opts.DestDir, 0o755); err != nil {
		return fmt.Errorf("creating dest dir %s: %w", opts.DestDir, err)
	}
	placed := map[string]string{}
	for _, v := range staged {
		if err := place(opts.DestDir, v.pin, v.bytes, opts.noHooks, placed); err != nil {
			return fmt.Errorf("%s: placing %s: %w", v.pin.component, v.pin.asset, err)
		}
		// Success line — brief 04's CI smoke and brief 05's doc assert on this shape.
		fmt.Fprintf(out, "installed %s %s sha256:%s\n", v.pin.component, v.pin.tag, v.pin.sha256)
	}
	if err := writeDestManifest(opts.DestDir, placed); err != nil {
		return fmt.Errorf("writing %s: %w", destManifestName, err)
	}
	fmt.Fprintf(out, "wrote %s (%d files placed by this install)\n", filepath.Join(opts.DestDir, destManifestName), len(placed))
	// The binaries this mode places are INSIDE the boundary
	// (component-model.md §5 lists "the installed binaries" inside), so this
	// install writes no ledger line of its own — but the ledger path is still
	// worth naming: it is where a LATER outside step (a label, a ruleset
	// entry, an App installation — none of which this binary-only installer
	// performs) would be recorded, and it is what `deskdisable` reads when
	// reversing a component that does.
	fmt.Fprintf(out, "ledger: %s (this install has only inside-boundary effects; nothing to record)\n", deskkit.LedgerRelPath)
	return nil
}

// destManifestName is the checksum manifest this installer writes into the
// destination (#6604), in the shape `make desk-manifest` writes into its install
// dir and release tarballs carry at their root once a release is cut with the
// workflow's manifest step (none published before it does): `<sha256>  <name>` lines that
// `sha256sum -c` / `shasum -a 256 -c` read from inside the directory.
const destManifestName = "MANIFEST.sha256"

// place writes the verified bytes into destDir: a single-binary .exe is written
// directly (0755); a .tar.gz is unpacked, each regular file placed executable.
// Every file placed is recorded in placed (name -> sha256 of the bytes written).
func place(destDir string, p pin, body []byte, noHooks bool, placed map[string]string) error {
	if strings.HasSuffix(p.asset, ".tar.gz") {
		return extractTarGz(destDir, body, noHooks, placed)
	}
	name := cmp.Or(p.name, p.asset)
	dst := filepath.Join(destDir, name)
	if err := os.WriteFile(dst, body, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(dst, 0o755); err != nil { // whatever the caller's umask
		return err
	}
	placed[name] = sha256Hex(body)
	return nil
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// writeDestManifest writes destDir/MANIFEST.sha256 from the bytes this install
// placed, so the manifest beside them never describes an earlier install's
// bytes (#6604: a manifest left by a from-source install failed every entry
// once release binaries replaced the ones it hashed). Written via a temp file.
func writeDestManifest(destDir string, placed map[string]string) error {
	names := make([]string, 0, len(placed))
	for name := range placed {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "%s  %s\n", placed[name], name)
	}
	tmp := filepath.Join(destDir, destManifestName+".tmp")
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(destDir, destManifestName))
}

// extractTarGz unpacks a desk-tools tarball into destDir. It places regular
// files only, flattened to their base name, and rejects any entry whose path
// would escape destDir (zip-slip guard). The tarball's own MANIFEST.sha256 is
// not placed: it names members by their tarball path (hooks/pre-push), which
// the flattened layout does not keep, so writeDestManifest writes the one that
// matches what landed. The tarball's bytes are already bound by the sha256 pin.
func extractTarGz(destDir string, body []byte, noHooks bool, placed map[string]string) error {
	gz, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tar: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := path.Base(hdr.Name)
		if base == "." || base == ".." || base == "" || strings.Contains(base, "..") {
			return fmt.Errorf("tar: refusing suspicious entry %q", hdr.Name)
		}
		if base == destManifestName || noHooks && path.Base(path.Dir(hdr.Name)) == "hooks" {
			continue
		}
		dst := filepath.Join(destDir, base)
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		h := sha256.New()
		if _, err := io.Copy(io.MultiWriter(f, h), tr); err != nil { //nolint:gosec // bounded by tar entry
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		if err := os.Chmod(dst, 0o755); err != nil {
			return err
		}
		placed[base] = hex.EncodeToString(h.Sum(nil))
	}
}

// httpFetch is the production downloader for release assets: net/http, no
// external tool dependency, so the Go path carries no `gh`/shell requirement.
// The bound only stops a download without an end; the sha256 pin decides the bytes.
func httpFetch(url string) ([]byte, error) { return httpGet(url, maxAssetBytes) }

// maxAssetBytes is several times the largest asset a release has had, and downloadTime is for a
// stalled server: the desk-tools tarball is hundreds of megabytes. Tests use smaller ones.
var (
	maxAssetBytes int64 = 4 << 30
	downloadTime        = 30 * time.Minute
)

// httpFetchBundle is the production downloader for attestation bundles. It
// refuses a response over releaseattest.MaxBundleBytes without buffering it.
func httpFetchBundle(url string) ([]byte, error) { return httpGet(url, releaseattest.MaxBundleBytes) }

// httpGet GETs url and returns the body. limit > 0 bounds the body: it is read
// through readBounded, never io.ReadAll on the raw response.
func httpGet(url string, limit int64) ([]byte, error) {
	client := &http.Client{Timeout: downloadTime}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %s", url, resp.Status)
	}
	if limit <= 0 {
		return io.ReadAll(resp.Body)
	}
	b, err := readBounded(resp.Body, limit)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return b, nil
}

// readBounded reads r to EOF and refuses a stream longer than limit bytes. It
// reads through io.LimitReader(r, limit+1), so at most limit+1 bytes are ever
// pulled from r: an oversized response is refused, not buffered first and
// measured afterwards.
func readBounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response is over the %d-byte bound — refusing it", limit)
	}
	return b, nil
}
