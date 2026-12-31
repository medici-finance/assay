// Package serve composes the read-only live copy server from its existing owners:
// the caller-authority verifier, the PostgreSQL store and refresh gate, the admitted
// GitHub source and the mirror page handler. It adds no policy of its own.
//
// It is UNQUALIFIED for operation. The caller-authority producer it depends on has no
// accepted operational profile, so a passing test here is evidence about the
// composition and not permission to run it against a live forge.
package serve

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/workflow/store"
)

// ConfigSchema names the one accepted configuration shape.
const ConfigSchema = "forge-serve-config-v1"

const maxConfigBytes = 64 << 10

// ErrConfig is every configuration refusal. The text names the field, never a value.
var ErrConfig = errors.New("forgeserve: invalid configuration")

// Config is everything an operator chooses. There are no defaults: a missing field
// refuses to start. Policy limits, epochs and the caller come from the authority
// producer's published verifier record, not from here.
type Config struct {
	Schema     string `json:"schema"`
	Repository string `json:"repository"` // GitHub owner/name
	Socket     string `json:"socket"`     // absolute path in an owner-only directory
	TokenFile  string `json:"tokenFile"`  // owner-only file holding a read-only installation token
	Provenance string `json:"provenance"` // deskkit.MirrorOpenIssuesProvenance

	Authority AuthorityConfig `json:"authority"`
	Database  DatabaseConfig  `json:"database"`
	Limits    LimitsConfig    `json:"limits"`
}

// AuthorityConfig locates the producer's read-only views (forge-local-authority-v1).
type AuthorityConfig struct {
	BootstrapDir  string `json:"bootstrapDir"`
	CurrentSocket string `json:"currentSocket"`
	LaunchID      string `json:"launchId"`
	IOTimeoutMS   int64  `json:"ioTimeoutMs"`
}

// DatabaseConfig selects the restricted runtime login. The operator role is named
// only so the two identities can be checked as different; its password is never read.
type DatabaseConfig struct {
	Host         string `json:"host"`
	Port         uint16 `json:"port"`
	Name         string `json:"name"`
	RuntimeRole  string `json:"runtimeRole"`
	OperatorRole string `json:"operatorRole"`
	PasswordFile string `json:"passwordFile"`
	CAFile       string `json:"caFile"`
	TimeoutMS    int64  `json:"timeoutMs"`
}

// LimitsConfig holds the native budget an operator provisioned with the profile and
// the largest snapshot this process reads. The budget must equal the stored one. MaxRecords
// and MaxBytes count closed and deleted issues too, which the copy never drops.
type LimitsConfig struct {
	CallerPerWindow    int64 `json:"callerPerWindow"`
	AdmissionPerWindow int64 `json:"admissionPerWindow"`
	SourcePerWindow    int64 `json:"sourcePerWindow"`
	PerFill            int64 `json:"perFill"`
	Concurrent         int64 `json:"concurrent"`
	Reservations       int64 `json:"reservations"`
	PollIntervalMS     int64 `json:"pollIntervalMs"`
	MaxRecords         int   `json:"maxRecords"`
	MaxBytes           int   `json:"maxBytes"`
}

// LoadConfig reads one closed JSON document. Unknown fields and trailing data refuse.
func LoadConfig(path string) (Config, error) {
	if !filepath.IsAbs(path) {
		return Config{}, refuse("the --config path must be absolute")
	}
	f, err := os.Open(path)
	if err != nil {
		return Config{}, refuse("the --config file cannot be opened")
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil || len(raw) > maxConfigBytes {
		return Config{}, refuse("the --config file cannot be read or is too large")
	}
	var c Config
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return Config{}, refuse("the --config file is not one " + ConfigSchema + " document")
	}
	return c, c.validate()
}

func refuse(what string) error { return &configError{what} }

type configError struct{ what string }

func (e *configError) Error() string { return ErrConfig.Error() + ": " + e.what }
func (e *configError) Unwrap() error { return ErrConfig }

// validate performs no I/O.
func (c Config) validate() error {
	if c.Schema != ConfigSchema {
		return refuse("schema")
	}
	if !deskkit.ValidRepoSlug(c.Repository) {
		return refuse("repository")
	}
	if c.Provenance != deskkit.MirrorOpenIssuesProvenance {
		return refuse("provenance")
	}
	for _, path := range []struct{ name, value string }{
		{"socket", c.Socket}, {"tokenFile", c.TokenFile},
		{"authority.bootstrapDir", c.Authority.BootstrapDir}, {"authority.currentSocket", c.Authority.CurrentSocket},
		{"database.passwordFile", c.Database.PasswordFile}, {"database.caFile", c.Database.CAFile},
	} {
		if !filepath.IsAbs(path.value) || filepath.Clean(path.value) != path.value {
			return refuse(path.name + " must be a clean absolute path")
		}
	}
	for _, text := range []struct{ name, value string }{
		{"authority.launchId", c.Authority.LaunchID}, {"database.host", c.Database.Host},
		{"database.name", c.Database.Name}, {"database.runtimeRole", c.Database.RuntimeRole},
		{"database.operatorRole", c.Database.OperatorRole},
	} {
		if text.value == "" {
			return refuse(text.name)
		}
	}
	l := c.Limits
	for _, n := range []struct {
		name  string
		value int64
	}{
		{"authority.ioTimeoutMs", c.Authority.IOTimeoutMS}, {"database.port", int64(c.Database.Port)},
		{"database.timeoutMs", c.Database.TimeoutMS}, {"limits.callerPerWindow", l.CallerPerWindow},
		{"limits.admissionPerWindow", l.AdmissionPerWindow}, {"limits.sourcePerWindow", l.SourcePerWindow},
		{"limits.perFill", l.PerFill}, {"limits.concurrent", l.Concurrent}, {"limits.reservations", l.Reservations},
		{"limits.pollIntervalMs", l.PollIntervalMS}, {"limits.maxRecords", int64(l.MaxRecords)}, {"limits.maxBytes", int64(l.MaxBytes)},
	} {
		if n.value <= 0 {
			return refuse(n.name + " must be positive")
		}
	}
	return nil
}

func milliseconds(n int64) time.Duration { return time.Duration(n) * time.Millisecond }

func (l LimitsConfig) native(window time.Duration) store.NativeLimits {
	return store.NativeLimits{
		CallerPerWindow: l.CallerPerWindow, AdmissionPerWindow: l.AdmissionPerWindow, SourcePerWindow: l.SourcePerWindow,
		PerFill: l.PerFill, Concurrent: l.Concurrent, Reservations: l.Reservations, Window: window,
	}
}
