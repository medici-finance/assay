package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// cellIdentityGate runs first in a peer cell's window (desk-containers/41), before the config
// echo and the activation check. The hook runs under the harness's operator HOME, never through
// the cell shim, and both its error path and the activation exit 6 ALLOW the call — so a marker
// refusal reaching either would switch the guard off in every peer window.
//
// With the marker unset it does nothing (refusal ""). With it set, ASSAY_CONFIG_HOME must pass
// the marker check; on a pass the roster is loaded from the cell's config home (the marker's
// directory, never $HOME/.config/assay) and cached for the rest of the run. On a refusal the
// caller denies every call on exit 0 with the returned reason.
func cellIdentityGate() (refusal string) {
	if !deskkit.CellIdentityMarkerSet() {
		return ""
	}
	if err := deskkit.CheckCellIdentityHomeAt(os.Getenv(deskkit.EnvConfigHome)); err != nil {
		return err.Error()
	}
	// The cell's home is the directory above the marker's .config/assay. The roster resolver
	// reads $HOME/.config/assay, so HOME names the cell's home only while the roster loads;
	// everything else in this hook keeps the harness's HOME.
	cellHome := filepath.Dir(filepath.Dir(filepath.Clean(os.Getenv(deskkit.EnvCellIdentityHome))))
	prev, had := os.LookupEnv("HOME")
	_ = os.Setenv("HOME", cellHome)
	deskkit.ReloadConfig()
	cfg := deskkit.EffectiveConfig()
	if had {
		_ = os.Setenv("HOME", prev)
	} else {
		_ = os.Unsetenv("HOME")
	}
	for _, p := range cfg.Problems {
		if strings.HasPrefix(p, "refused: cell identity home") {
			return p
		}
	}
	return ""
}
