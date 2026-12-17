package deskkit

// cellidentity.go — the fail-closed marker a peer cell's window carries (#5877).
//
// A peer cell runs the house code path under its OWN roster, apps.env, App keys and token
// cache, all in the cell's own config home (.config/assay inside the cell's home directory).
// Its window still runs as the operator's OS user, under the operator's HOME (the harness
// login lives there), so a desk verb that misses the cell shim — run by absolute path, or by a hook the harness starts — would otherwise resolve
// the OPERATOR's config home and mint as the operator's Apps.
//
// The launcher therefore exports ASSAY_CELL_IDENTITY_HOME set to that config home. While it
// is set, every resolver of the roster, apps.env, App keys and the token cache first proves the
// config home it is about to read IS that directory, and refuses otherwise — it never falls
// back to another one. Unset, nothing changes.
//
// The boundary is accidental use only: a process that bypasses the window's environment is
// not stopped here (that is per-role OS identity, a separate brief).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EnvCellIdentityHome names the marker. Its value is the cell's config home,
// .config/assay inside the cell's home directory; the directory above that home directory is
// the cell directory.
const EnvCellIdentityHome = "ASSAY_CELL_IDENTITY_HOME"

// cellIdentitySuffix is what the marker's value must end in.
var cellIdentitySuffix = filepath.Join("home", ".config", "assay")

// ErrCellIdentityHome is what every marker refusal matches through errors.Is.
var ErrCellIdentityHome = errors.New("refused: cell identity home")

// CellIdentityError is one marker refusal. It names the two paths it compared and the reason,
// never a value read from a config home (nothing is read before the check).
type CellIdentityError struct {
	Marker     string // the marker's value as set
	ConfigHome string // the config home the caller was about to read
	Why        string
}

func (e *CellIdentityError) Error() string {
	return fmt.Sprintf("refused: cell identity home: %s (config home %q, %s=%q); the cell's own config home is the only one this window may read — run the verb through the cell's shim, never by absolute path",
		e.Why, e.ConfigHome, EnvCellIdentityHome, e.Marker)
}

// Is makes every CellIdentityError match ErrCellIdentityHome.
func (e *CellIdentityError) Is(target error) bool { return target == ErrCellIdentityHome }

// CellIdentityMarkerSet reports whether the marker is present in the environment at all. A
// marker set to the empty string counts as set: it then refuses, rather than reading as unset.
func CellIdentityMarkerSet() bool {
	_, ok := os.LookupEnv(EnvCellIdentityHome)
	return ok
}

// CheckCellIdentityHomeAt is the only code that compares a resolved config home with the
// marker. With the marker unset it returns nil. With it set, it refuses unless configHome,
// the marker and the cell directory all resolve (filepath.EvalSymlinks), the resolved
// configHome equals the resolved marker, and the resolved marker lies inside the resolved
// cell directory. A marker that is itself a link to the cell's config home therefore passes;
// one that links anywhere else refuses. It returns an error and never exits.
func CheckCellIdentityHomeAt(configHome string) error {
	marker, ok := os.LookupEnv(EnvCellIdentityHome)
	if !ok {
		return nil
	}
	refuse := func(why string) error {
		return &CellIdentityError{Marker: marker, ConfigHome: configHome, Why: why}
	}
	if marker == "" || !filepath.IsAbs(marker) {
		return refuse("the marker is not an absolute path")
	}
	clean := filepath.Clean(marker)
	if !strings.HasSuffix(clean, string(filepath.Separator)+cellIdentitySuffix) {
		return refuse("the marker does not end in " + cellIdentitySuffix)
	}
	cellDir := filepath.Dir(filepath.Dir(filepath.Dir(clean)))
	if strings.TrimSpace(configHome) == "" {
		return refuse("no config home to compare")
	}
	rm, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return refuse("the marker does not resolve")
	}
	rc, err := filepath.EvalSymlinks(cellDir)
	if err != nil {
		return refuse("the cell directory does not resolve")
	}
	rh, err := filepath.EvalSymlinks(expandHome(configHome))
	if err != nil {
		return refuse("the config home does not resolve")
	}
	if !pathInside(rm, rc) {
		return refuse("the marker resolves outside the cell directory")
	}
	if rh != rm {
		return refuse("the config home does not resolve to the marker")
	}
	return nil
}

// CheckCellIdentityHome is the verb form: the core applied to $HOME/.config/assay (the roster
// plane) and to the head of the App-credential search path (apps.env, keys, the token cache).
// Either refusing refuses. With the marker unset it returns nil.
func CheckCellIdentityHome() error {
	if !CellIdentityMarkerSet() {
		return nil
	}
	if err := CheckCellIdentityHomeAt(filepath.Dir(ConfigHomePath())); err != nil {
		return err
	}
	return CheckCellIdentityHomeAt(configHomeHead())
}

// LoadCellIdentityConfig is for a process that runs under the harness's operator HOME (a hook
// the harness starts, never through the cell shim). With the marker unset it does nothing. With
// it set, it loads and caches the roster from the cell's home (the directory above the marker's
// .config/assay): HOME names the cell's home only while the roster loads, and is restored before
// it returns. It returns the marker refusal the load recorded, or nil.
func LoadCellIdentityConfig() error {
	marker, ok := os.LookupEnv(EnvCellIdentityHome)
	if !ok {
		return nil
	}
	cellHome := filepath.Dir(filepath.Dir(filepath.Clean(marker)))
	prev, had := os.LookupEnv("HOME")
	_ = os.Setenv("HOME", cellHome)
	ReloadConfig()
	cfg := EffectiveConfig()
	if had {
		_ = os.Setenv("HOME", prev)
	} else {
		_ = os.Unsetenv("HOME")
	}
	for _, p := range cfg.Problems {
		if strings.HasPrefix(p, ErrCellIdentityHome.Error()) {
			return errors.New(p)
		}
	}
	return nil
}

// cellIdentityRefusal is CheckCellIdentityHome as a desk-tools refusal (exit 5), or nil.
func cellIdentityRefusal() error {
	if err := CheckCellIdentityHome(); err != nil {
		return RefusedWithCause(err.Error(), err)
	}
	return nil
}

// pathInside reports whether p is base or lies under it. Both are already resolved.
func pathInside(p, base string) bool {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}
