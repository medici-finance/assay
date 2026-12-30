// Package attesttest is a TEST-ONLY stand-in for the public-good Sigstore
// instance: a Fulcio-shaped CA, a Rekor-shaped log key, a trusted root that
// trusts them, a bundle builder, and a release home that serves releases signed by
// it (release.go). Nothing here touches the network.
//
// It is the one place outside releaseattest that can build a trusted root, so it
// is imported only from _test.go files. Code that ships must never import it.
package attesttest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/internal/root"
)

// The values a real release bundle carries, written out here rather than taken
// from releaseattest: releaseattest's own tests import this package, and a
// builder that read the verifier's constants would agree with a wrong one.
const (
	githubIssuer      = "https://token.actions.githubusercontent.com"
	slsaProvenanceV1  = "https://slsa.dev/provenance/v1"
	inTotoStatementV1 = "https://in-toto.io/Statement/v1"
	inTotoPayloadType = "application/vnd.in-toto+json"

	// LogIndex is the log index every generated bundle records.
	LogIndex = 4242
)

var oidIssuerV2 = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 8}

// Sigstore is one throwaway instance.
type Sigstore struct {
	caKey    *ecdsa.PrivateKey
	caCert   *x509.Certificate
	caDER    []byte
	rekorKey *ecdsa.PrivateKey
	rekorDER []byte
}

// New makes a throwaway instance with fresh keys.
func New(t testing.TB) *Sigstore {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{Organization: []string{"test.invalid"}, CommonName: "test-fulcio"},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	rekorKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rekorDER, err := x509.MarshalPKIXPublicKey(&rekorKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return &Sigstore{caKey: caKey, caCert: caCert, caDER: caDER, rekorKey: rekorKey, rekorDER: rekorDER}
}

// Root returns the trusted root that trusts this instance and nothing else. It
// goes through the same trusted_root.json shape and the same parser as the
// embedded public-good root.
func (s *Sigstore) Root(t testing.TB) root.Root {
	t.Helper()
	start := time.Now().Add(-48 * time.Hour)
	return s.RootAt(t, start, start)
}

// RootAt is Root with the log key's and the CA's validFor start
// set separately, so a test can make either one not yet valid when the entry
// was logged.
func (s *Sigstore) RootAt(t testing.TB, tlogStart, caStart time.Time) root.Root {
	t.Helper()
	logID := sha256.Sum256(s.rekorDER)
	doc := map[string]any{
		"mediaType": "application/vnd.dev.sigstore.trustedroot+json;version=0.1",
		"tlogs": []any{map[string]any{
			"baseUrl":       "https://rekor.test.invalid",
			"hashAlgorithm": "SHA2_256",
			"publicKey": map[string]any{
				"rawBytes":   base64.StdEncoding.EncodeToString(s.rekorDER),
				"keyDetails": "PKIX_ECDSA_P256_SHA_256",
				"validFor":   map[string]any{"start": tlogStart.UTC().Format(time.RFC3339)},
			},
			"logId": map[string]any{"keyId": base64.StdEncoding.EncodeToString(logID[:])},
		}},
		"certificateAuthorities": []any{map[string]any{
			"uri": "https://fulcio.test.invalid",
			"certChain": map[string]any{"certificates": []any{
				map[string]any{"rawBytes": base64.StdEncoding.EncodeToString(s.caDER)},
			}},
			"validFor": map[string]any{"start": caStart.UTC().Format(time.RFC3339)},
		}},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	r, err := root.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// CADER returns the instance's CA certificate, DER-encoded.
func (s *Sigstore) CADER() []byte { return s.caDER }

// Options drives one generated bundle. Zero values give a valid bundle for the
// release workflow at the given tag.
type Options struct {
	SAN           string            // signer SAN; default: the release workflow at refs/tags/<tag>
	Issuer        string            // default: the GitHub Actions OIDC issuer
	PredicateType string            // default: SLSA provenance v1
	LeafFrom      *Sigstore         // instance whose CA signs the leaf; default: this one
	TimeShift     time.Duration     // shifts integratedTime relative to the leaf's validity
	Subjects      map[string]string // name -> sha256 hex
	Mutate        func(b *Doc)      // last-step mutation of the bundle document

	// The fields below change what gets SIGNED, not what is tampered with
	// afterwards, so each one reaches exactly one check of the verifier.
	StatementType string                 // statement _type; default in-toto v1
	PayloadType   string                 // DSSE payloadType, used for the PAE too; default in-toto
	FlipSig       bool                   // envelope sig made invalid; the log body records the same bad sig
	MutateBody    func(b map[string]any) // edits the log body BEFORE the SET is signed over it
	EKUs          []x509.ExtKeyUsage     // leaf extended key usages; default code signing
	ExtraURIs     []string               // URI SANs added after the signer SAN
	Commit        string                 // the certificate's source commit; none when empty
	RunURI        string                 // the certificate's workflow run; none when empty
}

// Doc is the v0.3 bundle shape, built as plain maps so a test can
// corrupt any field.
type Doc = map[string]any

// SAN returns the signer SAN of this repository's release workflow run at ref.
func SAN(ref string) string {
	return "https://github.com/medici-finance/assay/.github/workflows/release.yml@" + ref
}

// Bundle signs a bundle for tag. It has the v0.3 shape
// actions/attest-build-provenance publishes: a DSSE envelope over an in-toto
// statement, the leaf certificate, and one dsse/0.0.1 log entry with a signed
// entry timestamp.
func (s *Sigstore) Bundle(t testing.TB, tag string, o Options) []byte {
	t.Helper()
	if o.SAN == "" {
		o.SAN = SAN("refs/tags/" + tag)
	}
	if o.Issuer == "" {
		o.Issuer = githubIssuer
	}
	if o.PredicateType == "" {
		o.PredicateType = slsaProvenanceV1
	}
	if o.LeafFrom == nil {
		o.LeafFrom = s
	}
	if o.StatementType == "" {
		o.StatementType = inTotoStatementV1
	}
	if o.PayloadType == "" {
		o.PayloadType = inTotoPayloadType
	}
	if o.EKUs == nil {
		o.EKUs = []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuerExt, err := asn1.MarshalWithParams(o.Issuer, "utf8")
	if err != nil {
		t.Fatal(err)
	}
	uris := []*url.URL{}
	for _, raw := range append([]string{o.SAN}, o.ExtraURIs...) {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		uris = append(uris, u)
	}
	notBefore := time.Now().Add(-1 * time.Minute).Truncate(time.Second)
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		NotBefore:    notBefore,
		NotAfter:     notBefore.Add(10 * time.Minute),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  o.EKUs,
		URIs:         uris,
		ExtraExtensions: []pkix.Extension{
			{Id: oidIssuerV2, Value: issuerExt},
		},
	}
	for id, text := range map[int]string{13: o.Commit, 21: o.RunURI} {
		if text == "" {
			continue
		}
		value, err := asn1.MarshalWithParams(text, "utf8")
		if err != nil {
			t.Fatal(err)
		}
		leafTmpl.ExtraExtensions = append(leafTmpl.ExtraExtensions,
			pkix.Extension{Id: asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, id}, Value: value})
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, o.LeafFrom.caCert, &leafKey.PublicKey, o.LeafFrom.caKey)
	if err != nil {
		t.Fatal(err)
	}

	subjects := []any{}
	for name, d := range o.Subjects {
		subjects = append(subjects, map[string]any{"name": name, "digest": map[string]any{"sha256": d}})
	}
	statement := map[string]any{
		"_type":         o.StatementType,
		"subject":       subjects,
		"predicateType": o.PredicateType,
		"predicate":     map[string]any{"buildDefinition": map[string]any{"buildType": "https://actions.github.io/buildtypes/workflow/v1"}},
	}
	payload, err := json.Marshal(statement)
	if err != nil {
		t.Fatal(err)
	}
	pae := fmt.Sprintf("DSSEv1 %d %s %d %s", len(o.PayloadType), o.PayloadType, len(payload), payload)
	h := sha256.Sum256([]byte(pae))
	sig, err := ecdsa.SignASN1(rand.Reader, leafKey, h[:])
	if err != nil {
		t.Fatal(err)
	}
	if o.FlipSig {
		// The last byte of an ASN.1 ECDSA signature is the low byte of s: the
		// result still parses, it just does not verify.
		sig[len(sig)-1] ^= 0x01
	}

	leafPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})
	payloadSum := sha256.Sum256(payload)
	body := map[string]any{
		"apiVersion": "0.0.1",
		"kind":       "dsse",
		"spec": map[string]any{
			"envelopeHash": map[string]any{"algorithm": "sha256", "value": strings.Repeat("0", 64)},
			"payloadHash":  map[string]any{"algorithm": "sha256", "value": hex.EncodeToString(payloadSum[:])},
			"signatures": []any{map[string]any{
				"signature": base64.StdEncoding.EncodeToString(sig),
				"verifier":  base64.StdEncoding.EncodeToString(leafPEM),
			}},
		},
	}
	if o.MutateBody != nil {
		o.MutateBody(body)
	}
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	integrated := notBefore.Add(30*time.Second + o.TimeShift).Unix()
	logID := sha256.Sum256(s.rekorDER)
	// json.Marshal sorts map keys, which is the canonical order the log signs.
	setJSON, err := json.Marshal(map[string]any{
		"body":           base64.StdEncoding.EncodeToString(bodyJSON),
		"integratedTime": integrated,
		"logID":          hex.EncodeToString(logID[:]),
		"logIndex":       LogIndex,
	})
	if err != nil {
		t.Fatal(err)
	}
	setHash := sha256.Sum256(setJSON)
	setSig, err := ecdsa.SignASN1(rand.Reader, s.rekorKey, setHash[:])
	if err != nil {
		t.Fatal(err)
	}

	doc := Doc{
		"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": map[string]any{
			"certificate": map[string]any{"rawBytes": base64.StdEncoding.EncodeToString(leafDER)},
			"tlogEntries": []any{map[string]any{
				"logIndex":          fmt.Sprint(LogIndex),
				"logId":             map[string]any{"keyId": base64.StdEncoding.EncodeToString(logID[:])},
				"kindVersion":       map[string]any{"kind": "dsse", "version": "0.0.1"},
				"integratedTime":    fmt.Sprint(integrated),
				"inclusionPromise":  map[string]any{"signedEntryTimestamp": base64.StdEncoding.EncodeToString(setSig)},
				"canonicalizedBody": base64.StdEncoding.EncodeToString(bodyJSON),
			}},
		},
		"dsseEnvelope": map[string]any{
			"payload":     base64.StdEncoding.EncodeToString(payload),
			"payloadType": o.PayloadType,
			"signatures":  []any{map[string]any{"sig": base64.StdEncoding.EncodeToString(sig)}},
		},
	}
	if o.Mutate != nil {
		o.Mutate(&doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
