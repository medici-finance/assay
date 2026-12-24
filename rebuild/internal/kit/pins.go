package kit

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// The pin file: one "<artifact> <tag> <sha256>" per line, plus "assay <tag>" for the whole release.
const (
	AssayVersionsFile = ".assay-versions"
	UmbrellaArtifact  = "assay"
	SourcePinSuffix   = "-source"

	goosNames = `(aix|android|darwin|dragonfly|freebsd|illumos|ios|js|linux|netbsd|openbsd|plan9|solaris|wasip1|windows)`
)

var (
	sha256Hex      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	commitHex      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	platformSuffix = regexp.MustCompile(`^([a-z][a-z0-9-]*?)-` + goosNames + `-[a-z0-9]+$`)
)

func readPins(root, what string) (raw []byte, path string, err error) {
	path = filepath.Join(root, AssayVersionsFile)
	if raw, err = os.ReadFile(path); err != nil {
		return nil, path, Unverifiable("cannot read "+path+" (the "+what+" pin)", err)
	}
	return raw, path, nil
}

// ArtifactPinFrom finds one artifact's line in a pin file's bytes; source names the file in errors.
func ArtifactPinFrom(raw []byte, source, artifact string) (tag, sha string, found bool, err error) {
	fields, found, err := pinLine(raw, source, artifact, artifact, 3)
	if !found || err != nil {
		return "", "", found, err
	}
	return fields[1], fields[2], true, nil
}

func pinLine(raw []byte, source, artifact, what string, need int) (fields []string, found bool, err error) {
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, artifact+" ") {
			continue
		}
		if fields = strings.Fields(line); len(fields) < need {
			return nil, true, Unverifiable(fmt.Sprintf("malformed %s pin in %s: %q", what, source, line), nil)
		}
		return fields, true, nil
	}
	return nil, false, nil
}

// UmbrellaPin is the release the repository pins as a whole.
func UmbrellaPin(root string) (tag string, present bool, err error) {
	raw, path, err := readPins(root, "umbrella")
	if err != nil {
		return "", false, err
	}
	fields, found, err := pinLine(raw, path, UmbrellaArtifact, "umbrella", 2)
	if !found || err != nil {
		return "", false, err
	}
	return fields[1], true, nil
}

// HostPlatformAssets are the names this host's build of an artifact may be pinned under.
func HostPlatformAssets(artifact string) []string {
	name := artifact + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		return []string{name + ".exe", name}
	}
	return []string{name}
}

// PlatformPinLookup finds an artifact's own line, else its line for this platform.
func PlatformPinLookup(root, artifact string) (tag, sha string, found bool, err error) {
	raw, path, err := readPins(root, artifact)
	if err != nil {
		return "", "", false, err
	}
	for _, name := range append([]string{artifact}, HostPlatformAssets(artifact)...) {
		if tag, sha, found, err = ArtifactPinFrom(raw, path, name); found || err != nil {
			return tag, sha, found && err == nil, err
		}
	}
	return "", "", false, nil
}

// SourcePinRef is an artifact pinned to source: Tag and Commit are empty when their field is not one.
type SourcePinRef struct{ Artifact, Field2, Field3, Tag, Commit string }

func (r SourcePinRef) Ref() string  { return or(r.Tag, r.Commit) }
func (r SourcePinRef) Usable() bool { return r.Ref() != "" }

func SourcePin(root, artifact string) (ref SourcePinRef, found bool, err error) {
	name := artifact + SourcePinSuffix
	raw, path, err := readPins(root, name)
	if err != nil {
		return ref, false, err
	}
	field2, field3, found, err := ArtifactPinFrom(raw, path, name)
	if !found || err != nil {
		return ref, false, err
	}
	ref = SourcePinRef{Artifact: name, Field2: field2, Field3: field3}
	for _, f := range []string{field3, field2} {
		if ref.Commit == "" && commitHex.MatchString(f) {
			ref.Commit = f
		}
	}
	if releaseTag.MatchString(field2) {
		ref.Tag = field2
	}
	return ref, true, nil
}

// pinPayload is a pin line without its comment.
func pinPayload(line string) string {
	line, _, _ = strings.Cut(line, "#")
	return strings.TrimSpace(line)
}

// ComponentPinTag is the tag of a component pinned by its own line or by platform lines that all agree.
func ComponentPinTag(root, component string) (tag string, present bool, err error) {
	raw, path, err := readPins(root, component)
	if err != nil {
		return "", false, err
	}
	if tag, _, found, err := ArtifactPinFrom(raw, path, component); found || err != nil {
		return tag, err == nil, err
	}
	platform := regexp.MustCompile(`^` + regexp.QuoteMeta(component) + `-` + goosNames + `-[a-z0-9]+(\.exe|\.tar\.gz)?$`)
	names := map[string][]string{}
	var tags []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		payload := pinPayload(line)
		fields := strings.Fields(payload)
		if len(fields) == 0 || !platform.MatchString(fields[0]) {
			continue
		}
		if len(fields) < 3 {
			return "", false, Unverifiable(fmt.Sprintf("malformed %s pin in %s: %q", fields[0], path, payload), nil)
		}
		if !slices.Contains(tags, fields[1]) {
			tags = append(tags, fields[1])
		}
		names[fields[1]] = append(names[fields[1]], fields[0])
	}
	switch len(tags) {
	case 0:
		return "", false, nil
	case 1:
		return tags[0], true, nil
	}
	for i, t := range tags {
		tags[i] = strings.Join(names[t], ",") + " -> " + t
	}
	return "", false, Unverifiable(fmt.Sprintf("%s platform lines in %s disagree on the tag (%s)", component, path, strings.Join(tags, "; ")), nil)
}

// ComponentOf strips the platform from an artifact name.
func ComponentOf(name string) string {
	if m := platformSuffix.FindStringSubmatch(strings.TrimSuffix(strings.TrimSuffix(name, ".tar.gz"), ".exe")); m != nil {
		return m[1]
	}
	return name
}

// PinRemedy says how to bring an install and a pin together; reinstall is the advice for an install that is behind.
func PinRemedy(installed, pin, root, reinstall string) string {
	order, ok := CompareReleaseTags(installed, pin)
	switch {
	case !ok:
		return "the two have no release order, so neither is established as the newer one: " +
			"find out which is intended before changing the install or the pin"
	case order < 0:
		return reinstall
	case order == 0:
		return "both name the same release, so there is nothing to reinstall"
	}
	bare := installed[strings.LastIndex(installed, "/")+1:]
	if root != "" {
		root = " --root " + root
	}
	return "the install is ahead of the pin, so the pin is the stale side: re-pin to " + bare +
		" (upgrade-assay" + root + " --to " + bare + " --fetch), never reinstall the older release"
}

// PinCheckState is also the exit code of deskpins.
type PinCheckState int

const (
	PinCheckedClean PinCheckState = iota
	PinCheckedFailed
	PinCouldNotCheck
	PinMalformed
)

type PinCheckResult struct {
	State   PinCheckState
	Summary string
	Reasons []string
}

// CheckPins lints the pin file.
func CheckPins(root string) PinCheckResult {
	path := filepath.Join(root, AssayVersionsFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return PinCheckResult{State: PinCouldNotCheck, Summary: "could-not-check: cannot read " + path + ": " + err.Error()}
	}
	var reasons []string
	seen := map[string]int{}
	malformed, artifacts, comments := 0, 0, 0
	for i, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(pinPayload(line))
		if len(fields) == 0 {
			if strings.TrimSpace(line) != "" {
				comments++
			}
			continue
		}
		say := func(format string, a ...any) {
			reasons = append(reasons, fmt.Sprintf("line %d: "+format, append([]any{i + 1}, a...)...))
		}
		artifacts++
		name := fields[0]
		if first, dup := seen[name]; dup {
			say("duplicate artifact %q (first seen line %d)", name, first)
		} else {
			seen[name] = i + 1
		}
		switch n := len(fields); {
		case name == UmbrellaArtifact && n != 2:
			malformed++
			say("umbrella line must be `assay <tag>` (2 fields), got %d", n)
		case name == UmbrellaArtifact:
			if !releaseTag.MatchString(fields[1]) {
				say("umbrella tag %q is not vX.Y.Z (or <component>/vX.Y.Z)", fields[1])
			}
		case n < 3:
			malformed++
			say("%q has %d field(s), want <artifact> <tag> <sha256> (missing sha256)", name, n)
		case n > 3:
			malformed++
			say("%q has %d fields after the comment is stripped, want exactly 3", name, n)
		default:
			if !releaseTag.MatchString(fields[1]) {
				say("tag %q is not vX.Y.Z or <component>/vX.Y.Z (no leading zeros)", fields[1])
			}
			if source := strings.HasSuffix(name, SourcePinSuffix); source && !commitHex.MatchString(fields[2]) {
				say("%q source pin %q is not a 40-hex commit sha", name, fields[2])
			} else if !source && !sha256Hex.MatchString(fields[2]) {
				say("%q digest %q is not a 64-hex sha256", name, fields[2])
			}
		}
	}
	switch {
	case len(reasons) == 0:
		return PinCheckResult{State: PinCheckedClean, Summary: fmt.Sprintf(
			"checked-clean: %d artifact line(s), %d comment line(s) in %s", artifacts, comments, path)}
	case len(reasons) == malformed:
		return PinCheckResult{State: PinMalformed, Reasons: reasons, Summary: fmt.Sprintf(
			"malformed: %d line(s) do not parse as a pin in %s", malformed, path)}
	}
	return PinCheckResult{State: PinCheckedFailed, Reasons: reasons, Summary: fmt.Sprintf(
		"checked-failed: %d rule violation(s) in %s", len(reasons), path)}
}

const DeskTools = "desk-tools"

var deskToolsAsset = regexp.MustCompile(`^` + DeskTools + `-` + goosNames + `-[a-z0-9]+(\.exe|\.tar\.gz)?$`)

// DeskToolsPlatformArtifacts are the pin lines of one platform's binaries, or none when platform is no <os>-<arch>.
func DeskToolsPlatformArtifacts(platform string) (names []string) {
	base := DeskTools + "-" + platform
	for _, name := range []string{base, base + ".tar.gz"} {
		if deskToolsAsset.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

func IsFullSHA(s string) bool { return commitHex.MatchString(s) }

// NearestPinRoot is the first directory from start upwards that has a pin file, or "".
func NearestPinRoot(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, AssayVersionsFile)); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// DeskToolsReleasePin is the desk-tools release dir pins, by the bare line or by one for platform.
func DeskToolsReleasePin(dir, platform string) (tag, artifact string, found bool) {
	raw, path, err := readPins(dir, DeskTools)
	if dir == "" || err != nil {
		return "", "", false
	}
	for _, name := range append([]string{DeskTools}, DeskToolsPlatformArtifacts(platform)...) {
		if tag, _, _, err := ArtifactPinFrom(raw, path, name); err == nil && tag != "" {
			return tag, name, true
		}
	}
	return "", "", false
}
