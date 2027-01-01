// Package root holds the trusted root a release attestation is verified
// against: its type, its parser and the accessors the verifier reads it with.
//
// It is internal to releaseattest on purpose. Go lets only releaseattest and its
// subpackages import it, so no other package can build a Root from bytes, and
// Root has no exported field and no method that would let one be decoded into.
// Adding either would let shipped code choose whom it trusts.
package root

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Root is a parsed trust root: the transparency logs whose signed entry
// timestamps are accepted (keyed by hex log ID) and the CAs a leaf may chain to.
// The zero value holds neither; releaseattest reads it as "the embedded root".
type Root struct {
	tlogs map[string]LogKey
	cas   []Authority
}

// LogKey is one transparency log's key and the window it is valid in.
type LogKey struct {
	Pub      *ecdsa.PublicKey
	ValidFor Window
}

// Authority is one certificate authority and the window it is valid in.
type Authority struct {
	Roots, Intermediates *x509.CertPool
	ValidFor             Window
}

// Window is a validity window. A zero End is open-ended.
type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Contains reports whether t lies in the window. A window with no start holds
// nothing.
func (v Window) Contains(t time.Time) bool {
	if v.Start.IsZero() || t.Before(v.Start) {
		return false
	}
	return v.End.IsZero() || !t.After(v.End)
}

// IsZero reports whether r is the zero Root.
func IsZero(r Root) bool { return len(r.tlogs) == 0 && len(r.cas) == 0 }

// Log returns the key of the transparency log with the given hex ID.
func Log(r Root, id string) (LogKey, bool) {
	k, ok := r.tlogs[id]
	return k, ok
}

// Authorities returns the certificate authorities a leaf may chain to.
func Authorities(r Root) []Authority { return r.cas }

type trustedRootDoc struct {
	Tlogs []struct {
		PublicKey struct {
			RawBytes   []byte `json:"rawBytes"`
			KeyDetails string `json:"keyDetails"`
			ValidFor   Window `json:"validFor"`
		} `json:"publicKey"`
		LogID struct {
			KeyID []byte `json:"keyId"`
		} `json:"logId"`
	} `json:"tlogs"`
	CertificateAuthorities []struct {
		CertChain struct {
			Certificates []struct {
				RawBytes []byte `json:"rawBytes"`
			} `json:"certificates"`
		} `json:"certChain"`
		ValidFor Window `json:"validFor"`
	} `json:"certificateAuthorities"`
}

// Parse parses a trusted_root.json document. Only ECDSA log keys
// can sign a SET, so other log key types (Rekor v2's Ed25519 shard key) are
// skipped; a root that yields no usable log or no CA is refused.
func Parse(b []byte) (Root, error) {
	var doc trustedRootDoc
	if err := json.Unmarshal(b, &doc); err != nil {
		return Root{}, fmt.Errorf("trusted root: %w", err)
	}
	r := Root{tlogs: map[string]LogKey{}}
	for _, l := range doc.Tlogs {
		if !strings.HasPrefix(l.PublicKey.KeyDetails, "PKIX_ECDSA_") {
			continue
		}
		pub, err := x509.ParsePKIXPublicKey(l.PublicKey.RawBytes)
		if err != nil {
			return Root{}, fmt.Errorf("trusted root: tlog key: %w", err)
		}
		ek, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return Root{}, fmt.Errorf("trusted root: tlog key is %T, keyDetails says ECDSA", pub)
		}
		id := sha256.Sum256(l.PublicKey.RawBytes)
		if !bytes.Equal(id[:], l.LogID.KeyID) {
			return Root{}, errors.New("trusted root: tlog logId is not the sha256 of its key")
		}
		r.tlogs[hex.EncodeToString(id[:])] = LogKey{Pub: ek, ValidFor: l.PublicKey.ValidFor}
	}
	for _, ca := range doc.CertificateAuthorities {
		certs := ca.CertChain.Certificates
		if len(certs) == 0 {
			continue
		}
		c := Authority{Roots: x509.NewCertPool(), Intermediates: x509.NewCertPool(), ValidFor: ca.ValidFor}
		for i, raw := range certs {
			cert, err := x509.ParseCertificate(raw.RawBytes)
			if err != nil {
				return Root{}, fmt.Errorf("trusted root: CA certificate: %w", err)
			}
			if i == len(certs)-1 {
				c.Roots.AddCert(cert)
			} else {
				c.Intermediates.AddCert(cert)
			}
		}
		r.cas = append(r.cas, c)
	}
	if len(r.tlogs) == 0 || len(r.cas) == 0 {
		return Root{}, errors.New("trusted root: no usable transparency log or certificate authority")
	}
	return r, nil
}
