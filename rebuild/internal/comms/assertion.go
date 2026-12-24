package comms

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	assertionTTL = 2 * time.Minute
	clockSkew    = time.Minute
)

var (
	ErrUnknownCell      = errors.New("comms: asserting cell is not in the trust store")
	ErrBadSignature     = errors.New("comms: assertion signature does not verify")
	ErrExpired          = errors.New("comms: assertion has expired")
	ErrNotYetValid      = errors.New("comms: assertion is not yet valid (issued beyond the allowed clock skew)")
	ErrReplay           = errors.New("comms: assertion nonce has already been used (replay refused)")
	ErrIdentityMismatch = errors.New("comms: assertion does not match the envelope's declared sender")
	errMintInput        = errors.New("comms: invalid assertion mint input")
)

// Assertion is a cell's signed statement that one of its roles sent one message.
type Assertion struct {
	Cell      string    `json:"cell"`
	Role      string    `json:"role"`
	MsgID     string    `json:"msgId"`
	Nonce     string    `json:"nonce"`
	IssuedAt  time.Time `json:"issuedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Sig       []byte    `json:"sig"`
}

func Mint(cell, role, msgID, nonce string, now time.Time, key ed25519.PrivateKey) (Assertion, error) {
	for _, f := range [][2]string{{"cell", cell}, {"role", role}, {"msgId", msgID}, {"nonce", nonce}} {
		if strings.TrimSpace(f[1]) == "" {
			return Assertion{}, fmt.Errorf("%w: %s is empty", errMintInput, f[0])
		}
	}
	if len(key) != ed25519.PrivateKeySize {
		return Assertion{}, fmt.Errorf("%w: ed25519 private key is %d bytes, want %d", errMintInput, len(key), ed25519.PrivateKeySize)
	}
	now = now.UTC().Truncate(time.Second)
	a := Assertion{Cell: cell, Role: role, MsgID: msgID, Nonce: nonce, IssuedAt: now, ExpiresAt: now.Add(assertionTTL)}
	a.Sig = ed25519.Sign(key, a.signed())
	return a, nil
}

// signed is what the signature covers: every string after its length, then the two times.
func (a Assertion) signed() []byte {
	b := []byte("comms/assertion/cellmsg-v1\n")
	for _, s := range []string{a.Cell, a.Role, a.MsgID, a.Nonce} {
		b = append(binary.BigEndian.AppendUint64(b, uint64(len(s))), s...)
	}
	b = binary.BigEndian.AppendUint64(b, uint64(a.IssuedAt.Unix()))
	return binary.BigEndian.AppendUint64(b, uint64(a.ExpiresAt.Unix()))
}

// Trust holds each cell's public key.
type Trust map[string]ed25519.PublicKey

// VerifyIdentity checks the signature alone, for a record that has long expired.
func (t Trust) VerifyIdentity(a Assertion) error {
	key, ok := t[a.Cell]
	if !ok || len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: %q", ErrUnknownCell, a.Cell)
	}
	if !ed25519.Verify(key, a.signed(), a.Sig) {
		return ErrBadSignature
	}
	return nil
}

// Verify checks that e's assertion names its sender, is signed, is current and is used for the first time.
func (t Trust) Verify(e *Envelope, now time.Time, seen *Replays) error {
	a := e.Sig
	if a.Cell != e.From.Cell || a.Role != e.From.Role || a.MsgID != e.ID {
		return fmt.Errorf("%w: assertion binds {cell=%q role=%q msg=%q}, envelope declares {cell=%q role=%q id=%q}",
			ErrIdentityMismatch, a.Cell, a.Role, a.MsgID, e.From.Cell, e.From.Role, e.ID)
	}
	if err := t.VerifyIdentity(a); err != nil {
		return err
	}
	rfc := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	if now.After(a.ExpiresAt) {
		return fmt.Errorf("%w: expired at %s, now %s", ErrExpired, rfc(a.ExpiresAt), rfc(now))
	}
	if now.Add(clockSkew).Before(a.IssuedAt) {
		return fmt.Errorf("%w: issued at %s, now %s, skew %s", ErrNotYetValid, rfc(a.IssuedAt), rfc(now), clockSkew)
	}
	if !seen.use(a.Nonce, a.ExpiresAt) {
		return fmt.Errorf("%w: nonce %q", ErrReplay, a.Nonce)
	}
	return nil
}

// Replays remembers every nonce until its assertion expires. The zero value is ready.
type Replays struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (r *Replays) use(nonce string, expires time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	for k, e := range r.seen {
		if now.After(e) {
			delete(r.seen, k)
		}
	}
	if _, used := r.seen[nonce]; used {
		return false
	}
	if r.seen == nil {
		r.seen = map[string]time.Time{}
	}
	r.seen[nonce] = expires
	return true
}

// LoadTrust reads a JSON object of cell names and base64 public keys. Errors start with tool.
func LoadTrust(tool, path string) (Trust, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, kit.Unverifiable(fmt.Sprintf("%s: cannot read trust store %s", tool, path), err)
	}
	refused := func(format string, a ...any) error {
		return kit.Refusedf("%s: trust store %s%s", tool, path, fmt.Sprintf(format, a...))
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, refused(" does not parse as JSON: %v", err)
	}
	t := Trust{}
	for _, cell := range kit.SortedKeys(m) {
		key, err := base64.StdEncoding.DecodeString(m[cell])
		switch {
		case cell == "":
			return nil, refused(": empty cell key")
		case err != nil:
			return nil, refused(": cell %q key is not valid base64: %v", cell, err)
		case len(key) != ed25519.PublicKeySize:
			return nil, refused(": cell %q key is %d bytes, want %d", cell, len(key), ed25519.PublicKeySize)
		}
		t[cell] = key
	}
	return t, nil
}
