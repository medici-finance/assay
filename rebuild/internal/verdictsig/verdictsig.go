// Package verdictsig signs verdict payloads and checks them: a fenced JSON payload in an issue body, followed by
// a signature over its canonical bytes that names the role whose key made it.
package verdictsig

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	fenceTag = "verdict-payload"
	marker   = "deskverdict-signature"

	VerifierVar = "ASSAY_VERIFIER_PUBKEY"
)

// Role is one signer: where its private key is looked for, and which variable holds its public key.
type Role struct{ Name, PEMEnv, PEMFile, PubkeyVar string }

var Roles = []Role{
	{"verifier", "VERIFIER_PEM", "verifier-app.pem", VerifierVar},
	{"issue-loop", "ISSUE_LOOP_PEM", "issue-loop-app.pem", "ASSAY_ISSUE_LOOP_PUBKEY"},
}

// FindRole refuses an unknown name; it never falls back to a default role.
func FindRole(name string) (Role, error) {
	for _, r := range Roles {
		if r.Name == name {
			return r, nil
		}
	}
	return Role{}, fmt.Errorf("role %q (want %q or %q)", name, Roles[0].Name, Roles[1].Name)
}

// Canonical is the payload with sorted keys and no spaces: the bytes that are signed.
func Canonical(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("payload is not valid JSON: %w", err)
	}
	if dec.More() {
		return nil, errors.New("payload has trailing data after the JSON value")
	}
	var b bytes.Buffer
	writeValue(&b, v)
	return b.Bytes(), nil
}

func writeValue(b *bytes.Buffer, v any) {
	switch v := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case json.Number:
		if i, err := v.Int64(); err == nil {
			b.WriteString(strconv.FormatInt(i, 10))
		} else {
			b.WriteString(v.String())
		}
	case string:
		writeString(b, v)
	case []any:
		b.WriteByte('[')
		for i, e := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeValue(b, e)
		}
		b.WriteByte(']')
	case map[string]any:
		b.WriteByte('{')
		for i, k := range slices.Sorted(maps.Keys(v)) {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, k)
			b.WriteByte(':')
			writeValue(b, v[k])
		}
		b.WriteByte('}')
	}
}

// writeString differs from encoding/json, which also escapes U+2028 and U+2029.
func writeString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for _, r := range s {
		if i := strings.IndexRune("\"\\\b\f\n\r\t", r); i >= 0 {
			b.WriteByte('\\')
			b.WriteByte("\"\\bfnrt"[i])
		} else if r < 0x20 {
			fmt.Fprintf(b, `\u%04x`, r)
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

// Body signs canonical bytes and gives the issue body that carries both.
func Body(canonical []byte, key *rsa.PrivateKey, role string) (string, error) {
	sum := sha256.Sum256(canonical)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("cannot sign verdict payload: %w", err)
	}
	return fmt.Sprintf("```%s\n%s\n```\n\n<!-- %s v1 alg=RS256 role=%s sig=%s -->\n",
		fenceTag, canonical, marker, role, base64.StdEncoding.EncodeToString(sig)), nil
}

var (
	sigRE  = regexp.MustCompile(marker + `\b[^>]*\bsig=([A-Za-z0-9+/=]+)`)
	roleRE = regexp.MustCompile(marker + `\b[^>]*\brole=([a-z-]+)`)
)

// Payload is the content of the first payload fence, and the signature after it.
func Payload(body string) (payload []byte, sig string, err error) {
	lines := strings.Split(body, "\n")
	open := -1
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "```") {
			continue
		}
		info := strings.TrimLeft(t, "`")
		if open < 0 && strings.TrimSpace(info) == fenceTag {
			open = i
		} else if open >= 0 && info == "" {
			m := sigRE.FindStringSubmatch(body)
			if m == nil {
				return nil, "", errors.New("no verdict signature trailer found in body")
			}
			return []byte(strings.Join(lines[open+1:i], "\n")), m[1], nil
		}
	}
	if open < 0 {
		return nil, "", errors.New("no ```" + fenceTag + " block found in body")
	}
	return nil, "", errors.New("unterminated ```" + fenceTag + " block in body")
}

type State int

const (
	Verified State = iota
	Refused
	CouldNotCheck
)

// Declared is the role a signed body says signed it.
func Declared(body string) string {
	if m := roleRE.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	return Roles[0].Name
}

// Verify checks a signed body. A block that declares another role is refused before its signature is looked at;
// one that declares none was signed by the verifier.
func Verify(body string, pub *rsa.PublicKey, want string) (State, string) {
	if _, err := FindRole(want); err != nil {
		return CouldNotCheck, "could not check: unrecognized verdict " + err.Error()
	}
	payload, sig64, err := Payload(body)
	if err != nil {
		return CouldNotCheck, "could not check: " + err.Error()
	}
	if declared := Declared(body); declared != want {
		return Refused, fmt.Sprintf("refused: signed block declares role %q, but verify was asked to check role %q", declared, want)
	}
	canonical, err := Canonical(payload)
	if err != nil {
		return CouldNotCheck, "could not check: " + err.Error()
	}
	if pub == nil {
		return Refused, "refused: nil public key"
	}
	sig, err := base64.StdEncoding.DecodeString(sig64)
	if err != nil {
		return Refused, "refused: signature is not valid base64: " + err.Error()
	}
	sum := sha256.Sum256(canonical)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return Refused, "refused: signature does not verify: " + err.Error()
	}
	return Verified, "verified: signature matches the canonical verdict payload"
}

var errNoPEM = errors.New("no PEM block found")

func PrivateKey(raw []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errNoPEM
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("cannot parse RSA private key (tried PKCS#1 and PKCS#8)")
	}
	key, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("PKCS#8 key is %T, not RSA", k)
	}
	return key, nil
}

func PublicKey(raw []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errNoPEM
	}
	k, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		if key, bare := x509.ParsePKCS1PublicKey(block.Bytes); bare == nil {
			return key, nil
		}
		return nil, fmt.Errorf("cannot parse public key: %w", err)
	}
	key, ok := k.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("public key is %T, not RSA", k)
	}
	return key, nil
}

// PublicPEM derives the public half of a private key.
func PublicPEM(private []byte) ([]byte, error) {
	key, err := PrivateKey(private)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("cannot marshal public key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

// DecodeVar reads a public key variable: PEM text, or base64 of it. Its messages name the verifier's variable
// whichever role's it was.
func DecodeVar(val string) ([]byte, error) {
	s := strings.TrimSpace(val)
	if s == "" {
		return nil, errors.New("empty verifier pubkey value")
	}
	if strings.HasPrefix(s, "-----BEGIN") {
		return []byte(val), nil
	}
	out, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "", " ", "", "\t", "").Replace(s))
	if err != nil {
		return nil, fmt.Errorf("%s is neither a PEM string nor valid base64-of-PEM: %w", VerifierVar, err)
	}
	if !bytes.Contains(out, []byte("-----BEGIN")) {
		return nil, fmt.Errorf("%s base64-decoded but is not a PEM (no BEGIN marker)", VerifierVar)
	}
	return out, nil
}
