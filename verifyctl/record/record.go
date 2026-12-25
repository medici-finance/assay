// Package record builds, signs, stores and reads verify results: DSSE envelopes
// around in-toto statements, in files named by their own digest.
package record

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/deskcore/verdict"

	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
)

const (
	statementType = "https://in-toto.io/Statement/v1"
	payloadType   = "application/vnd.in-toto+json"
	// PredicateType identifies a verify result.
	PredicateType = "assay.dev/verify-result/v1"
	maxExcerpt    = 2048
)

// Subject is one input the result is about.
type Subject struct {
	Name   string            `json:"name"`
	Digest map[string]string `json:"digest"`
}

// Statement is the signed payload.
type Statement struct {
	Type          string    `json:"_type"`
	Subject       []Subject `json:"subject"`
	PredicateType string    `json:"predicateType"`
	Predicate     Result    `json:"predicate"`
	// Digest names the record that the statement was read from. It is not part of it.
	Digest string `json:"-"`
}

// Object names a cluster object the result came from.
type Object struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
}

// Output identifies the captured output and keeps a short, scrubbed end of it.
type Output struct {
	SHA256  string `json:"sha256"`
	Bytes   int    `json:"bytes"`
	Excerpt string `json:"excerpt"`
}

// Result is the predicate. Every value comes from the run and from what the cluster
// recorded, never from the clock, so rebuilding it gives the same bytes and digest.
type Result struct {
	CheckID       string         `json:"checkID"`
	SpecDigest    string         `json:"specDigest"`
	Lane          string         `json:"lane"`
	Image         string         `json:"image"`
	Purpose       credit.Purpose `json:"purpose"`
	DeliveryBase  string         `json:"deliveryBase,omitempty"`
	DeliveryHead  string         `json:"deliveryHead"`
	SubjectCommit string         `json:"subjectCommit"`
	Discriminates string         `json:"discriminates"`
	GuardReason   string         `json:"guardReason,omitempty"`
	Outcome       credit.Outcome `json:"outcome"`
	Reason        string         `json:"reason,omitempty"`
	ExitCode      *int32         `json:"exitCode,omitempty"`
	Matches       []check.Match  `json:"matches,omitempty"`
	Output        *Output        `json:"output,omitempty"`
	StagedDigest  string         `json:"stagedDigest,omitempty"`
	EgressProbe   []string       `json:"egressProbe,omitempty"`
	Run           Object         `json:"run"`
	Attempt       int32          `json:"attempt"`
	Try           int32          `json:"try"`
	StageJob      *Object        `json:"stageJob,omitempty"`
	WitnessJob    *Object        `json:"witnessJob,omitempty"`
	CompareJob    *Object        `json:"compareJob,omitempty"`
	Pod           *Object        `json:"pod,omitempty"`
	Node          string         `json:"node,omitempty"`
	StartedAt     string         `json:"startedAt,omitempty"`
	FinishedAt    string         `json:"finishedAt,omitempty"`
}

// New wraps a result, naming the check spec and every source commit as subjects.
func New(r Result, commits []Subject) Statement {
	spec := Subject{Name: "check:" + r.CheckID, Digest: map[string]string{"sha256": strings.TrimPrefix(r.SpecDigest, "sha256:")}}
	return Statement{Type: statementType, Subject: append([]Subject{spec}, commits...), PredicateType: PredicateType, Predicate: r}
}

// Credit reduces a verified statement to what the credit rule reads. It refuses a
// base run that did not check out the delivery base.
func (s Statement) Credit() (credit.Record, error) {
	p := s.Predicate
	if p.Outcome.Completed() && p.Purpose.AtBase() && p.SubjectCommit != p.DeliveryBase {
		return credit.Record{}, fmt.Errorf("%s record ran at %s, not at the delivery base", p.Purpose, p.SubjectCommit)
	}
	return credit.Record{CheckID: p.CheckID, SpecDigest: p.SpecDigest, DeliveryBase: p.DeliveryBase,
		DeliveryHead: p.DeliveryHead, Purpose: p.Purpose, Outcome: p.Outcome, Commit: p.SubjectCommit, Attempt: p.Attempt}, nil
}

var secretRE = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|$)` +
	`|gh[a-z]_[A-Za-z0-9_]{16,}|github_pat_[A-Za-z0-9_]{16,}|glpat-[A-Za-z0-9_-]{16,}|sk-[A-Za-z0-9_-]{16,}` +
	`|AKIA[0-9A-Z]{16}|xox[a-z]-[A-Za-z0-9-]{10,}|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+` +
	`|(?i:bearer|basic) [A-Za-z0-9+/._=-]{16,}|://[^/\s:@]+:[^/\s@]+@`)

// Scrub removes token shapes from text that is about to be stored.
func Scrub(text string) string {
	return secretRE.ReplaceAllString(strings.ToValidUTF8(text, "?"), "[removed]")
}

// NewOutput digests the whole output and keeps the end of it with token shapes removed.
func NewOutput(out []byte) *Output {
	sum := sha256.Sum256(out)
	text := Scrub(string(out))
	if len(text) > maxExcerpt {
		text = strings.ToValidUTF8(text[len(text)-maxExcerpt:], "")
	}
	return &Output{SHA256: hex.EncodeToString(sum[:]), Bytes: len(out), Excerpt: text}
}

type envelope struct {
	PayloadType string      `json:"payloadType"`
	Payload     string      `json:"payload"`
	Signatures  []signature `json:"signatures"`
}

type signature struct {
	KeyID string `json:"keyid"`
	Sig   string `json:"sig"`
}

// pae is DSSE's pre-authentication encoding: what is actually signed.
func pae(payload []byte) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(payload), payload)
}

// Signer signs with the same RSA PKCS#1 v1.5 SHA-256 primitive as desk verdicts, so
// deskcore/verdict verifies both. The signature is deterministic.
type Signer struct {
	key   *rsa.PrivateKey
	keyID string
}

// LoadSigner reads the signing key from a mounted file.
func LoadSigner(file string) (*Signer, error) {
	key, err := LoadKey(file)
	if err != nil {
		return nil, fmt.Errorf("signing key: %w", err)
	}
	return NewSigner(key)
}

// LoadKey reads an RSA private key in PEM form.
func LoadKey(file string) (*rsa.PrivateKey, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return ParseKey(raw)
}

// ParseKey does the same with the file's content.
func ParseKey(raw []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("no PEM block")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		k, err2 := x509.ParsePKCS8PrivateKey(block.Bytes)
		rk, ok := k.(*rsa.PrivateKey)
		if err2 != nil || !ok {
			return nil, errors.New("not an RSA private key")
		}
		key = rk
	}
	return key, nil
}

// NewSigner wraps an RSA key of at least 2048 bits.
func NewSigner(key *rsa.PrivateKey) (*Signer, error) {
	if key.N.BitLen() < 2048 {
		return nil, errors.New("signing key: shorter than 2048 bits")
	}
	id, err := keyID(&key.PublicKey)
	return &Signer{key, id}, err
}

// Public is the key the signer's records verify against.
func (s *Signer) Public() *rsa.PublicKey { return &s.key.PublicKey }

func keyID(pub *rsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:]), nil
}

// Seal signs a statement and returns the record's bytes and digest.
func (s *Signer) Seal(st Statement) (data []byte, digest string, err error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return nil, "", err
	}
	payload, err := verdict.CanonicalizeJSON(raw)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(pae(payload))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		return nil, "", err
	}
	b64 := base64.StdEncoding.EncodeToString
	data, err = json.Marshal(envelope{payloadType, b64(payload), []signature{{s.keyID, b64(sig)}}})
	return data, digestOf(data), err
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Open verifies a record's digest and signature and returns its statement.
func Open(data []byte, digest string, pub *rsa.PublicKey) (Statement, error) {
	var st Statement
	if got := digestOf(data); got != digest {
		return st, fmt.Errorf("content digest is %s, not %s", got, digest)
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return st, err
	}
	if env.PayloadType != payloadType || len(env.Signatures) != 1 {
		return st, errors.New("not a single-signature in-toto envelope")
	}
	payload, err := base64.StdEncoding.DecodeString(env.Payload)
	if err != nil {
		return st, err
	}
	if err := verdict.VerifyCanonical(pae(payload), env.Signatures[0].Sig, pub); err != nil {
		return st, err
	}
	if err := json.Unmarshal(payload, &st); err != nil {
		return st, err
	}
	if st.Type != statementType || st.PredicateType != PredicateType {
		return st, fmt.Errorf("statement is %s, not a verify result", st.PredicateType)
	}
	st.Digest = digest
	return st, nil
}

// Store keeps records. Put must be append-only and must succeed when the same
// record is already there.
type Store interface {
	Put(ctx context.Context, digest string, data []byte) error
}

// Dir is a store in a directory. New records go flat into it; Load also reads the
// records repository's layout, so a clone of that is a Dir too. It never replaces a file.
type Dir string

// digestRE is the only form of digest that may become a file name.
var digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// RepoPath is a record's path in the records repository. Directories by digest prefix
// keep each commit's trees small when there are many thousands of records.
func RepoPath(digest string) string {
	name := strings.TrimPrefix(digest, "sha256:")
	return "records/" + name[:2] + "/" + name + ".json"
}

// FromPath is the inverse of RepoPath. ok is false for any path a record cannot have.
func FromPath(p string) (digest string, ok bool) {
	name, _ := strings.CutSuffix(filepath.Base(p), ".json")
	digest = "sha256:" + name
	return digest, digestRE.MatchString(digest) && RepoPath(digest) == p
}

func (d Dir) file(digest string) string {
	return filepath.Join(string(d), strings.TrimPrefix(digest, "sha256:")+".json")
}

// Put writes the record so that a crash, of the process or of the node, leaves either
// the whole file or none. When it returns the record is on disk.
func (d Dir) Put(_ context.Context, digest string, data []byte) error {
	if digestOf(data) != digest {
		return errors.New("record does not match its digest")
	}
	tmp, err := os.CreateTemp(string(d), ".record-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(0o444), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), d.file(digest)); errors.Is(err, fs.ErrExist) {
		have, rerr := os.ReadFile(d.file(digest))
		if rerr != nil || !bytes.Equal(have, data) {
			return fmt.Errorf("record %s exists with other content", digest)
		}
	} else if err != nil {
		return err
	}
	return SyncDir(string(d))
}

// SyncDir makes a new directory entry survive a node crash.
func SyncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// Digests lists the records Put has stored, without reading them.
func (d Dir) Digests() ([]string, error) {
	files, err := os.ReadDir(string(d))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".json"); ok {
			out = append(out, "sha256:"+name)
		}
	}
	return out, nil
}

// Read returns one stored record's bytes, unverified.
func (d Dir) Read(digest string) ([]byte, error) {
	if !digestRE.MatchString(digest) {
		return nil, fmt.Errorf("%q is not a record digest", digest)
	}
	return os.ReadFile(d.file(digest))
}

// Load verifies and returns every record in the directory and below it. One bad record
// fails the whole read: a store that was tampered with proves nothing. It cannot see that a
// record is gone; a caller that decides credit compares with what the runs name and, where
// there is one, with the records repository. Each record must verify against one of the
// keys: the current one, or one that was in use before it.
func (d Dir) Load(keys ...*rsa.PublicKey) ([]Statement, error) {
	var out []Statement
	err := filepath.WalkDir(string(d), func(p string, f fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if f.IsDir() && p != string(d) && strings.HasPrefix(f.Name(), ".") {
			return fs.SkipDir // .git, and the publisher's own state
		}
		name, isRecord := strings.CutSuffix(f.Name(), ".json")
		if f.IsDir() || !isRecord {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		st, err := Statement{}, errors.New("no key to verify against")
		for _, k := range keys {
			if st, err = Open(data, "sha256:"+name, k); err == nil {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		out = append(out, st)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
