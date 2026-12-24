// Package release reads what a release is made of, and moves a tree from one release to the next.
package release

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	ReleasesDir       = "releases"
	DefaultHome       = "medici-finance/assay"
	CursorBundleAsset = "cursor-bundle.tar.gz"

	checksumsLimit = 1 << 20
)

var (
	ErrNotFound = errors.New("not found")

	reSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Fetcher gets one URL; a missing asset is ErrNotFound.
type Fetcher func(url string) ([]byte, error)

func HTTPFetch(url string) ([]byte, error) { return HTTPFetchBounded(url, checksumsLimit) }

func HTTPFetchBounded(url string, limit int64) ([]byte, error) {
	client := http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, fmt.Errorf("GET %s: %w", url, ErrNotFound)
	case http.StatusOK:
	default:
		return nil, fmt.Errorf("GET %s: status %s", url, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(raw)) > limit {
		return nil, fmt.Errorf("GET %s: response exceeds %d-byte limit", url, limit)
	}
	return raw, err
}

type CompositionArtifact struct {
	Artifact string `yaml:"artifact"`
	Tag      string `yaml:"tag"`
}

// Name falls back to the part of the tag before its slash.
func (a CompositionArtifact) Name() string {
	if name, _, namespaced := strings.Cut(a.Tag, "/"); a.Artifact == "" && namespaced {
		return name
	}
	return a.Artifact
}

// Composition is what an umbrella release is made of. Without an authored manifest it is derived from checksums.
type Composition struct {
	Umbrella    string                `yaml:"umbrella"`
	Artifacts   []CompositionArtifact `yaml:"artifacts"`
	Derived     bool                  `yaml:"-"`
	AssetSHA256 map[string]string     `yaml:"-"`
	Origin      string                `yaml:"-"`
}

func (c Composition) TagFor(name string) (string, bool) {
	i := slices.IndexFunc(c.Artifacts, func(a CompositionArtifact) bool { return a.Name() == name })
	if i < 0 {
		return "", false
	}
	return c.Artifacts[i].Tag, true
}

func loadManifest(path, tag string) (c Composition, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, kit.Unverifiable("cannot read composition manifest "+path+" for umbrella "+tag, err)
	}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		err = oldTypes(err)
		return Composition{}, kit.Unverifiable("cannot parse composition manifest "+path+": "+err.Error(), err)
	}
	if c.Umbrella == "" {
		return Composition{}, kit.Unverifiable("composition manifest "+path+" has no umbrella: field", nil)
	}
	return c, nil
}

// ParseChecksums derives a composition from the names in a release's checksums.txt.
func ParseChecksums(tag string, raw []byte) (Composition, error) {
	c := Composition{Umbrella: tag, Derived: true, AssetSHA256: map[string]string{}}
	seen, components := map[string]bool{}, map[string]bool{}
	fail := func(cause error, format string, a ...any) (Composition, error) {
		return Composition{}, kit.Unverifiable("checksums for "+tag+fmt.Sprintf(format, a...), cause)
	}
	lines := bufio.NewScanner(bytes.NewReader(raw))
	for n := 1; lines.Scan(); n++ {
		line := strings.TrimSpace(lines.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return fail(nil, ": line %d is not `<sha256>  <asset>`: %q", n, line)
		}
		digest, asset := fields[0], strings.TrimPrefix(fields[1], "*")
		if !reSHA256.MatchString(digest) {
			return fail(nil, ": line %d digest %q is not a 64-hex sha256", n, digest)
		}
		if seen[asset] {
			return fail(nil, ": asset %q listed twice", asset)
		}
		seen[asset] = true
		if asset == CursorBundleAsset {
			c.AssetSHA256[asset] = digest
			continue
		}
		component := kit.ComponentOf(asset)
		if component == asset {
			continue
		}
		components[component] = true
		pin := strings.TrimSuffix(asset, ".tar.gz")
		if _, dup := c.AssetSHA256[pin]; dup {
			return fail(nil, ": asset %q pins as %q, which another asset already pins as", asset, pin)
		}
		c.AssetSHA256[pin], c.AssetSHA256[asset] = digest, digest
	}
	if err := lines.Err(); err != nil {
		return fail(err, ": unreadable")
	}
	if len(components) == 0 {
		return fail(nil, " name no `<component>-<os>-<arch>` asset — nothing to derive a composition from")
	}
	for _, name := range kit.SortedKeys(components) {
		c.Artifacts = append(c.Artifacts, CompositionArtifact{name, tag})
	}
	return c, nil
}

// Source finds a composition: an authored manifest, then saved checksums, then, with Fetch set, the release home.
type Source struct {
	Dir, Home string
	Fetch     Fetcher
	Announce  io.Writer // told every URL before it is contacted
}

func (s Source) places(tag string) (manifest, checksums, url string) {
	name := filepath.Join(s.Dir, strings.ReplaceAll(tag, "/", "-"))
	home := s.Home
	if home == "" {
		home = DefaultHome
	}
	return name + ".yaml", name + ".checksums.txt", fmt.Sprintf("https://github.com/%s/releases/download/%s/checksums.txt", home, tag)
}

func (s Source) Load(tag string) (c Composition, found bool, err error) {
	manifest, local, url := s.places(tag)
	if _, err := os.Stat(manifest); err == nil {
		c, err := loadManifest(manifest, tag)
		return c, err == nil, err
	} else if !os.IsNotExist(err) {
		return c, false, kit.Unverifiable("cannot stat composition manifest "+manifest, err)
	}
	from, where := "materialised ", local
	raw, err := os.ReadFile(local)
	if err != nil {
		if !os.IsNotExist(err) {
			return c, false, kit.Unverifiable("cannot read materialised checksums "+local, err)
		}
		if s.Fetch == nil {
			return c, false, nil
		}
		fmt.Fprintf(s.Announce, "fetching %s\n", url)
		from, where = "fetched ", url
		if raw, err = s.Fetch(url); errors.Is(err, ErrNotFound) {
			return c, false, nil
		} else if err != nil {
			return c, false, kit.Unverifiable("could not check the release home for "+tag+" ("+url+")", err)
		}
	}
	if c, err = ParseChecksums(tag, raw); err != nil {
		return c, false, kit.Unverifiable(from+where+": "+err.Error(), err)
	}
	c.Origin = where
	return c, true, nil
}

// Describe lists where Load looks.
func (s Source) Describe(tag string) string {
	manifest, local, url := s.places(tag)
	if s.Fetch == nil {
		url = "(release home not consulted: pass --fetch to allow it)"
	}
	return strings.Join([]string{manifest, local, url}, ", ")
}
