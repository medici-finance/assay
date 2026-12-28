package wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A release that is not stamped answers "dev", and every check of a consumer's pin passes it by.
func TestTheReleaseIsStamped(t *testing.T) {
	for file, want := range map[string]string{
		".github/workflows/release.yml":   `-X main.statusgenVersion=${RELEASE_TAG}`,
		"ci/staged-workflows/release.yml": `-X main.statusgenVersion=${RELEASE_TAG}`,
		"statusgen/buildstamp.go":         `var statusgenVersion = "dev"`,
		"statusgen/main.go":               `cli.Main(statusgenVersion)`,
	} {
		raw, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s has no %q: a released binary would not know its version", file, want)
		}
	}
}
