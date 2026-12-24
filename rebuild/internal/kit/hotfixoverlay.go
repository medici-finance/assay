package kit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Statusgen is pinned on a line of its own; every other tool follows the desk-tools pin.
const Statusgen = "statusgen"

// HotfixRepoURL is the only place a hotfix's source is cloned from.
const HotfixRepoURL = "https://github.com/medici-finance/assay.git"

// ErrNoHotfix says that nothing is laid over a tool.
var ErrNoHotfix = errors.New("no hotfix for this tool")

// HotfixError is why a hotfix is not used. Code is 1 when that was found out and 6 when it could not be checked.
type HotfixError struct {
	Reason, Detail string
	Code           int
}

func (e *HotfixError) Error() string {
	if e.Detail == "" {
		return e.Reason
	}
	return e.Reason + ": " + e.Detail
}

func HotfixFail(code int, reason, format string, a ...any) error {
	return &HotfixError{reason, fmt.Sprintf(format, a...), code}
}

func HotfixCodeOf(err error) int {
	var h *HotfixError
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &h) && h.Code != 0:
		return h.Code
	}
	return ExitUnverifiable
}

// OwnerCheck refuses a path that anyone but its proper owner could change.
type OwnerCheck func(path string) error

func RootOwned(path string) error { return OwnedBy(path, 0) }

func HotfixBinaryPath(overlay, tool string) string { return filepath.Join(overlay, "bin", tool) }

// WriteHotfixManifest replaces the manifest in one step.
func WriteHotfixManifest(overlay string, m HotfixManifest) error {
	m.Schema = HotfixManifestSchema
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(overlay, ".manifest-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err = tmp.Write(append(b, '\n')); err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err == nil {
		err = tmp.Close()
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), HotfixManifestPath(overlay))
}

// ValidateHotfix says whether the hotfix laid over tool may run while the tree pins pin. The entry is filled as soon as
// the manifest names one. A nil owner check refuses.
func ValidateHotfix(overlay, tool, pin string, now time.Time, owner OwnerCheck) (e HotfixEntry, err error) {
	bin, manifest := HotfixBinaryPath(overlay, tool), HotfixManifestPath(overlay)
	_, err = os.Lstat(bin)
	present := err == nil
	owned := func(path string) error {
		if owner == nil {
			return HotfixFail(ExitUnverifiable, HotfixNotRootOwned, "no owner check supplied")
		}
		if err := owner(path); err != nil {
			return HotfixFail(ExitUnverifiable, HotfixOwnerReason(err), "%v", err)
		}
		return nil
	}
	fail := func(code int, reason, format string, a ...any) (HotfixEntry, error) {
		return e, HotfixFail(code, reason, format, a...)
	}
	if _, err := os.Stat(overlay); errors.Is(err, fs.ErrNotExist) {
		return e, ErrNoHotfix
	} else if err != nil {
		return fail(6, HotfixNotRootOwned, "overlay %s unreadable: %v", overlay, err)
	}
	if err := owned(overlay); err != nil {
		return e, err
	}
	if _, err := os.Lstat(manifest); err != nil {
		switch {
		case !errors.Is(err, fs.ErrNotExist):
			return fail(6, HotfixTampered, "manifest %s unreadable: %v", manifest, err)
		case present:
			return fail(1, HotfixTampered, "%s present with no manifest", bin)
		}
		return e, ErrNoHotfix
	}
	if err := owned(manifest); err != nil {
		return e, err
	}
	m, err := ReadHotfixManifest(overlay)
	if err != nil {
		return fail(1, HotfixTampered, "%v", err)
	}
	named := false
	e, named = m.Entry(tool)
	switch {
	case !named && !present:
		return e, ErrNoHotfix
	case !named:
		return fail(1, HotfixTampered, "%s has no manifest entry", bin)
	case !present:
		return fail(1, HotfixTampered, "manifest entry for %s but no binary at %s", tool, bin)
	}
	if err := owned(bin); err != nil {
		return e, err
	}
	sum, err := FileSHA256(bin)
	switch {
	case err != nil:
		return fail(6, HotfixTampered, "sha256 of %s unreadable: %v", bin, err)
	case sum != e.SHA256:
		return fail(1, HotfixTampered, "sha256 of %s is %s, manifest says %s", bin, sum, e.SHA256)
	case !IsFullSHA(e.SourceSHA):
		return fail(1, HotfixTampered, "manifest source_sha %q is not a 40-hex commit", e.SourceSHA)
	case strings.TrimSpace(pin) == "":
		artifact := DeskTools
		if tool == Statusgen {
			artifact = Statusgen
		}
		return fail(6, HotfixNoPin, "no %s pin to compare base %s against", artifact, e.BasePin)
	case !SameReleaseTag(e.BasePin, pin):
		return fail(1, HotfixOutlived, "%s is built over %s, the pin is now %s", tool, e.BasePin, pin)
	}
	built, errBuilt := time.Parse(time.RFC3339, e.BuiltAt)
	expires, errExpires := time.Parse(time.RFC3339, e.Expires)
	switch life := expires.Sub(built); {
	case errBuilt != nil || errExpires != nil:
		return fail(1, HotfixTampered, "manifest built_at %q / expires %q not RFC 3339", e.BuiltAt, e.Expires)
	case !now.Before(expires):
		return fail(1, HotfixExpired, "%s expired %s", e.Tag(), expires.UTC().Format(time.RFC3339))
	case life > HotfixMaxTTL:
		return fail(1, HotfixCeiling, "%s lives %s, the ruled ceiling is %s", e.Tag(), life, HotfixMaxTTL)
	case e.SourceRule != HotfixSourceRule:
		return fail(1, HotfixWrongRule, "manifest source_rule %q, the ruled rule is %q", e.SourceRule, HotfixSourceRule)
	}
	return e, nil
}

// HotfixNeverTarget names the tools that install and check hotfixes, and so never are one.
func HotfixNeverTarget(tool string) bool { return in(tool, "cellctl", "deskboot") }

// HotfixShimChoice is the program a shim runs: the hotfix, or the pinned one. Notice says why a hotfix was passed over.
type HotfixShimChoice struct {
	Hotfix      bool
	Entry       HotfixEntry
	Bin, Pinned string
	Notice      string
}

func ChooseHotfixShim(overlay, pinnedDir, tool, pin string, now time.Time, owner OwnerCheck) HotfixShimChoice {
	pinned := filepath.Join(pinnedDir, tool)
	c := HotfixShimChoice{Bin: pinned, Pinned: pinned}
	e, err := ValidateHotfix(overlay, tool, pin, now, owner)
	if err == ErrNoHotfix {
		return c
	}
	if err == nil && HotfixNeverTarget(tool) {
		err = HotfixFail(1, HotfixTampered, "%s is never a hotfix target", tool)
	}
	if err != nil {
		name := tool
		if e.SourceSHA != "" {
			name += " " + e.Tag()
		}
		c.Notice = "hotfix " + name + " retired (" + err.Error() + "); the shim runs pinned " + pinned
		return c
	}
	c.Hotfix, c.Entry, c.Bin = true, e, HotfixBinaryPath(overlay, tool)
	return c
}

// HotfixToolPin is the release that dir pins for one tool on platform.
func HotfixToolPin(dir, tool, platform string) (tag string, found bool) {
	if tool != Statusgen {
		tag, _, found = DeskToolsReleasePin(dir, platform)
		return tag, found
	}
	raw, path, err := readPins(dir, Statusgen)
	if dir == "" || err != nil {
		return "", false
	}
	names := []string{Statusgen}
	if platform = strings.TrimSpace(platform); platform != "" {
		if strings.HasPrefix(platform, "windows-") {
			names = append(names, Statusgen+"-"+platform+".exe")
		}
		names = append(names, Statusgen+"-"+platform)
	}
	for _, name := range names {
		if tag, _, found, err := ArtifactPinFrom(raw, path, name); found || err != nil {
			return tag, tag != ""
		}
	}
	return "", false
}

// hotfixIneligible are the files whose change must ship as a release: those that decide what may run, or who may act.
var hotfixIneligible = []string{
	"migrations/",
	"schemas/",
	"tools/desk/cmd/deskmigrate/",
	"tools/desk/internal/deskkit/migrate.go",
	"tools/desk/internal/deskkit/custodyacl.go",
	"tools/desk/internal/deskkit/rosteracl.go",
	"tools/desk/internal/deskkit/rosterconfig.go",
	"tools/desk/internal/deskkit/roletoken.go",
	"tools/desk/internal/deskkit/appconfig.go",
	"tools/desk/internal/deskkit/decisionrecord.go",
	"tools/desk/internal/deskkit/dispatchrecord.go",
	"tools/desk/internal/deskkit/pins.go",
	"tools/desk/internal/deskkit/version.go",
	"tools/desk/internal/deskkit/hotfix.go",
	"tools/desk/internal/deskkit/hotfixself.go",
	"tools/desk/internal/deskkit/hotfixseam.go",
	"tools/desk/internal/deskkit/hotfixseam_off.go",
	"tools/desk/internal/deskkit/hotfixseam_on.go",
	"tools/desk/internal/deskkit/hotfixowner_unix.go",
	"tools/desk/internal/deskkit/hotfixowner_windows.go",
	"tools/desk/internal/deskkit/hotfixexec_unix.go",
	"tools/desk/internal/deskkit/hotfixexec_windows.go",
	"statusgen/migrate.go",
	"statusgen/versiongate.go",
	"statusgen/hotfixself.go",
	"statusgen/hotfixseam_off.go",
	"statusgen/hotfixseam_on.go",
	"statusgen/hotfixowner_unix.go",
	"statusgen/hotfixowner_windows.go",
	"statusgen/hotfixexec_unix.go",
	"statusgen/hotfixexec_windows.go",
	"statusgen/buildstamp.go",
	"statusgen/netns.go",
	"statusgen/perfrecord.go",

	// The same code in this tree.
	"rebuild/cmd/deskmigrate/",
	"rebuild/internal/release/",
	"rebuild/internal/ownfile/",
	"rebuild/internal/cred/",
	"rebuild/internal/ruling/",
	"rebuild/internal/dispatch/",
	"rebuild/internal/kit/roster.go",
	"rebuild/internal/kit/rosterparse.go",
	"rebuild/internal/kit/trust.go",
	"rebuild/internal/kit/pins.go",
	"rebuild/internal/kit/version.go",
	"rebuild/internal/kit/hotfix.go",
	"rebuild/internal/kit/hotfixoverlay.go",
	"rebuild/internal/kit/os_unix.go",
	"rebuild/internal/kit/os_windows.go",
	"rebuild/internal/forge/hotfix.go",
	"rebuild/internal/board/migrate.go",
	"rebuild/cmd/statusgen/",
}

// HotfixIneligibleMatch is the entry that keeps a changed file out of a hotfix, or "".
func HotfixIneligibleMatch(path string) string {
	i := slices.IndexFunc(hotfixIneligible, func(e string) bool {
		return path == e || strings.HasSuffix(e, "/") && strings.HasPrefix(path, e)
	})
	if i < 0 {
		return ""
	}
	return hotfixIneligible[i]
}
