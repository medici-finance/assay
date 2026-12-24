package kit

import (
	"cmp"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// Set by the release build with -ldflags.
var (
	SourceSHA     = ""
	BuiltAt       = ""
	ReleaseTag    = ""
	HotfixExpires = ""
)

const unpinned = "unpinned"

// Version falls back to what the Go toolchain recorded when the build was not stamped.
func Version() (sourceSHA, builtAt string) {
	return or(perfrec.Revision(SourceSHA), unpinned), or(perfrec.BuildTime(BuiltAt), unpinned)
}

func ReleaseTagOrDev() string { return or(ReleaseTag, "dev") }

// EffectiveToolVersion is mainVersion unless it is blank.
func EffectiveToolVersion(mainVersion string) string {
	if strings.TrimSpace(mainVersion) != "" {
		return mainVersion
	}
	return ReleaseTagOrDev()
}

func IsPinned() bool { return SourceSHA != "" && BuiltAt != "" }

func WarnIfUnpinned(w io.Writer) {
	if !IsPinned() {
		fmt.Fprintln(w, "desk-tools WARNING: running UNPINNED (go run / unstamped build) — "+
			"sourceSHA/builtAt not embedded, drift is invisible. Install via `sudo make desk-install`.")
	}
}

// VersionLine is what `<tool> --version` prints.
func VersionLine(tool string) string {
	sha, built := Version()
	return fmt.Sprintf("%s sourceSHA=%s builtAt=%s releaseTag=%s", tool, sha, built, ReleaseTagOrDev())
}

// A hotfix is a build of merged main installed ahead of its release, for a limited time.
const (
	HotfixSourceRule = "merged-main"
	HotfixMaxTTL     = 7 * 24 * time.Hour
	HotfixDefaultTTL = 3 * 24 * time.Hour
)

var hotfixTag = regexp.MustCompile(`^(v[0-9]+\.[0-9]+\.[0-9]+)\+hotfix-([0-9a-f]{12})$`)

// HotfixBase is the release a hotfix tag was cut from.
func HotfixBase(tag string) (base string, ok bool) {
	m := hotfixTag.FindStringSubmatch(tag)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func IsHotfix(tag string) bool { return hotfixTag.MatchString(tag) }

func HotfixTag(base, sourceSHA string) string {
	return base + "+hotfix-" + sourceSHA[:min(len(sourceSHA), 12)]
}

var releaseTag = regexp.MustCompile(`^([a-z][a-z0-9-]*/)?v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// CompareReleaseTags orders two release tags; ok is false when either is not one.
func CompareReleaseTags(a, b string) (order int, ok bool) {
	av, bv := releaseTag.FindStringSubmatch(a), releaseTag.FindStringSubmatch(b)
	if av == nil || bv == nil {
		return 0, false
	}
	for i := 2; i <= 4; i++ {
		// Without leading zeros a longer number is the larger one.
		if c := cmp.Or(cmp.Compare(len(av[i]), len(bv[i])), strings.Compare(av[i], bv[i])); c != 0 {
			return c, true
		}
	}
	return 0, true
}

// ParseVersion reads vX.Y.Z, with or without a component before a slash.
func ParseVersion(tag string) (v [3]int, err error) {
	bare := tag
	if _, after, ok := strings.Cut(tag, "/"); ok {
		bare = after
	}
	digits, ok := strings.CutPrefix(bare, "v")
	if !ok {
		return v, fmt.Errorf("version %q must start with v", tag)
	}
	parts := strings.Split(digits, ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("version %q is not vX.Y.Z", tag)
	}
	for i, p := range parts {
		if len(p) > 1 && p[0] == '0' {
			return v, fmt.Errorf("version %q has a leading zero in %q", tag, p)
		}
		if v[i], err = strconv.Atoi(p); err != nil || v[i] < 0 {
			return v, fmt.Errorf("version %q has a non-numeric field %q", tag, p)
		}
	}
	return v, nil
}

// BelowV1 reports a release before v1. A build without a version is not one.
func BelowV1(version string) bool {
	v, err := ParseVersion(version)
	return err == nil && v[0] < 1
}

// RootsFromArgs is every --root in args, or the current directory.
func RootsFromArgs(args []string) (roots []string) {
	for i := 0; i < len(args); i++ {
		if args[i] == "--root" && i+1 < len(args) {
			i++
			roots = append(roots, args[i])
		} else if root, ok := strings.CutPrefix(args[i], "--root="); ok {
			roots = append(roots, root)
		}
	}
	if len(roots) == 0 {
		return []string{"."}
	}
	return roots
}
