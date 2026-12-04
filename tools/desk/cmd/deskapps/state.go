// state.go — the per-App state record `apps.state.json` (design.md §4, schema
// deskapps-state-v1). It is the ONLY thing `deskapps resume`/`status` (briefs 03/04) read;
// this brief owns writing it.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const stateSchema = "deskapps-state-v1"

// AppRowState is one App's state in the design.md §4 machine:
// pending → posted → keyed → avatar_ok → installed → verified, with posted → paused (the
// throttle) and paused → pending on resume.
type AppRowState string

const (
	StatePending   AppRowState = "pending"
	StatePosted    AppRowState = "posted"
	StatePaused    AppRowState = "paused"
	StateKeyed     AppRowState = "keyed"
	StateAvatarOK  AppRowState = "avatar_ok"
	StateInstalled AppRowState = "installed"
	StateVerified  AppRowState = "verified"
)

// AppRow is one App's row in apps.state.json.
type AppRow struct {
	App             string      `json:"app"`
	Tier            string      `json:"tier"`
	Owner           string      `json:"owner"`
	OwnerKind       string      `json:"owner_kind"` // "org" or "me"
	Roles           []string    `json:"roles"`
	ReadOnly        bool        `json:"read_only"`
	State           AppRowState `json:"state"`
	StateNonce      string      `json:"state_nonce"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	AppID           string      `json:"app_id,omitempty"`
	ClientID        string      `json:"client_id,omitempty"`
	AvatarConfirmed bool        `json:"avatar_confirmed"`
	Detail          string      `json:"detail,omitempty"`
}

// StateFile is the whole apps.state.json document.
type StateFile struct {
	Schema string   `json:"schema"`
	Apps   []AppRow `json:"apps"`
}

func statePath() (string, error) {
	return deskkit.ConfigHomeWritePathChecked("apps.state.json")
}

// loadState reads apps.state.json, or returns a fresh empty document if it does not exist
// yet — a first run is not an error.
func loadState() (*StateFile, error) {
	sp, err := statePath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(sp)
	if os.IsNotExist(err) {
		return &StateFile{Schema: stateSchema}, nil
	}
	if err != nil {
		return nil, err
	}
	var sf StateFile
	if err := json.Unmarshal(b, &sf); err != nil {
		return nil, err
	}
	return &sf, nil
}

// saveState writes apps.state.json 0600 (it is machine state, not a secret, but it carries
// per-App identifiers so it follows the same custody mode as the rest of the credential
// plane).
func saveState(sf *StateFile) error {
	sf.Schema = stateSchema
	b, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return err
	}
	p, err := statePath()
	if err != nil {
		return err
	}
	if err := mkdirSecure(filepath.Dir(p)); err != nil {
		return err
	}
	// writeFileSecure enforces 0600 even on a pre-existing state file (S-4).
	return writeFileSecure(p, b)
}

// rowByApp returns the row named app, or nil.
func (sf *StateFile) rowByApp(app string) *AppRow {
	for i := range sf.Apps {
		if sf.Apps[i].App == app {
			return &sf.Apps[i]
		}
	}
	return nil
}

// rowByNonce returns the row whose state_nonce equals nonce, or nil. This is the ONE lookup
// a callback is trusted through: an unknown nonce means "no pending row issued this state".
// This match IS the state check — the single-point-of-failure line in the brief — not a
// separate layer behind it. The independent second layer is the owner check on the
// conversion result (server.go's /callback); the loopback bind is a precondition, not a
// layer (GET /run serves each pending row's live nonce to any local process).
func (sf *StateFile) rowByNonce(nonce string) *AppRow {
	if nonce == "" {
		return nil
	}
	for i := range sf.Apps {
		if sf.Apps[i].StateNonce == nonce {
			return &sf.Apps[i]
		}
	}
	return nil
}

// specFor returns the AppSpec named app, or the zero value if absent.
func specFor(specs []AppSpec, app string) AppSpec {
	for _, s := range specs {
		if s.Name == app {
			return s
		}
	}
	return AppSpec{}
}
