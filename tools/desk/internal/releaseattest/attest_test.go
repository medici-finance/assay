package releaseattest

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/internal/root"
)

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// TestRealProvenanceBundle runs the verifier, with the EMBEDDED public-good
// trusted root, over a real GitHub artifact attestation (a SLSA provenance
// bundle GitHub serves for a public project's release asset). It proves the
// production path parses and verifies the bundle shape GitHub actually
// publishes, not only the shape this package's own test builder emits.
func TestRealProvenanceBundle(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "gh-cli-provenance.sigstore.json"))
	if err != nil {
		t.Fatal(err)
	}
	tr, err := root.Parse(embeddedTrustedRoot)
	if err != nil {
		t.Fatalf("embedded trusted root does not parse: %v", err)
	}
	// The bundle's first subject: gh_2.102.0_linux_386.deb.
	const digest = "759b31942b78c05434a5d958fdacfc66aaf81446e283b4a8b1444104cf9de850"
	pol := signerPolicy{
		repo:     "cli/cli",
		workflow: ".github/workflows/deployment.yml",
		refs:     []string{"refs/heads/trunk"},
	}
	if _, err := verifyAttestation(raw, digest, pol, tr); err != nil {
		t.Fatalf("real provenance bundle refused: %v", err)
	}
	// Same bundle, this repo's release policy: a different signer — refuse.
	if _, err := verifyAttestation(raw, digest, releasePolicy("v1.0.0"), tr); err == nil {
		t.Fatal("SECURITY: another project's attestation satisfied this repo's release policy")
	}
	// Same bundle, a digest it does not cover — refuse.
	if _, err := verifyAttestation(raw, strings.Repeat("ab", 32), pol, tr); err == nil {
		t.Fatal("SECURITY: a digest the attestation does not cover was accepted")
	}
}

// TestAttestRefusalCases pins each refusal branch of the verifier against a
// generated bundle, one perturbation at a time. Every case is built so that
// exactly ONE check stands between it and acceptance, and each want string is
// that check's own refusal text, so deleting that check alone turns its case
// red (mutations.json runs those deletions).
//
// The log-body cases edit the body BEFORE the signed entry timestamp (SET) is
// signed over it: the SET verifies, and only checkLogBody's comparison can
// catch the edit. The "log body edited after SET" case is the opposite: it is
// caught by the SET check, not by checkLogBody.
func TestAttestRefusalCases(t *testing.T) {
	ss := attesttest.New(t)
	tr := ss.Root(t)
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-48 * time.Hour)
	logKeyLater := ss.RootAt(t, future, past)
	caLater := ss.RootAt(t, past, future)
	const tag = "v1.2.3"
	art := []byte("artifact")
	subj := map[string]string{"a": digest(art)}
	rogue := attesttest.New(t)
	caPEM := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ss.CADER()}))
	logSig := func(b map[string]any) map[string]any {
		return b["spec"].(map[string]any)["signatures"].([]any)[0].(map[string]any)
	}
	entry := func(b *attesttest.Doc) map[string]any {
		vm := (*b)["verificationMaterial"].(map[string]any)
		return vm["tlogEntries"].([]any)[0].(map[string]any)
	}

	cases := map[string]struct {
		o    attesttest.Options
		tr   *Root // nil: the default trust root
		want string
	}{
		// Signer identity and statement.
		"untrusted CA":             {o: attesttest.Options{LeafFrom: rogue}, want: "does not chain to a trusted CA"},
		"wrong OIDC issuer":        {o: attesttest.Options{Issuer: "https://issuer.test.invalid"}, want: "OIDC issuer"},
		"other repository":         {o: attesttest.Options{SAN: "https://github.com/example/fork/" + attestSignerWorkflow + "@refs/tags/" + tag}, want: "attestation signer"},
		"other tag":                {o: attesttest.Options{SAN: attesttest.SAN("refs/tags/v9.9.9")}, want: "attestation signer"},
		"not SLSA provenance":      {o: attesttest.Options{PredicateType: "https://example.test/predicate/v1"}, want: "predicateType"},
		"logged after cert expiry": {o: attesttest.Options{TimeShift: time.Hour}, want: "outside the signing certificate's validity window"},
		"statement _type v0.1": {o: attesttest.Options{StatementType: "https://in-toto.io/Statement/v0.1"},
			want: "attestation statement _type"},
		"payloadType not in-toto": {o: attesttest.Options{PayloadType: "application/json"},
			want: "attestation payload type"},
		"leaf without code-signing EKU": {o: attesttest.Options{EKUs: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}},
			want: "incompatible key usage"},
		"two URI SANs": {o: attesttest.Options{ExtraURIs: []string{"https://example.test/second"}},
			want: "carries 2 URI SANs, want exactly 1"},
		"unknown bundle media type": {o: attesttest.Options{Mutate: func(b *attesttest.Doc) {
			(*b)["mediaType"] = "application/json"
		}}, want: "media type"},

		// Envelope signature: invalid, and the log body records the same bad
		// signature, so the log binding agrees and only verifySig catches it.
		"envelope signature invalid, log agrees": {o: attesttest.Options{FlipSig: true},
			want: "attestation envelope signature does not verify"},

		// Log body edited BEFORE the SET is signed: one case per comparison.
		"log body payload hash differs": {o: attesttest.Options{MutateBody: func(b map[string]any) {
			b["spec"].(map[string]any)["payloadHash"] = map[string]any{"algorithm": "sha256", "value": strings.Repeat("ab", 32)}
		}}, want: "log entry payload hash does not match the envelope payload"},
		"log body signature differs": {o: attesttest.Options{MutateBody: func(b map[string]any) {
			logSig(b)["signature"] = base64.StdEncoding.EncodeToString([]byte("another signature"))
		}}, want: "log entry signature does not match the envelope signature"},
		"log body verifier is another certificate": {o: attesttest.Options{MutateBody: func(b map[string]any) {
			logSig(b)["verifier"] = caPEM
		}}, want: "log entry verifier is not the bundle's signing certificate"},
		"log body apiVersion disagrees with entry": {o: attesttest.Options{MutateBody: func(b map[string]any) {
			b["apiVersion"] = "0.0.2"
		}}, want: "log entry body kind/version disagrees"},
		// The entry's kindVersion is not covered by the SET, and the body is
		// re-labelled to match it, so only the dsse/0.0.1 kind check catches it.
		"unsupported entry kind": {o: attesttest.Options{
			MutateBody: func(b map[string]any) { b["kind"] = "hashedrekord" },
			Mutate: func(b *attesttest.Doc) {
				entry(b)["kindVersion"] = map[string]any{"kind": "hashedrekord", "version": "0.0.1"}
			},
		}, want: `log entry kind "hashedrekord"/"0.0.1" is not supported`},
		"unsupported entry kind is quoted": {o: attesttest.Options{
			MutateBody: func(b map[string]any) { b["kind"], b["apiVersion"] = `other "kind"`, `0.0.1 "x"` },
			Mutate: func(b *attesttest.Doc) {
				entry(b)["kindVersion"] = map[string]any{"kind": `other "kind"`, "version": `0.0.1 "x"`}
			},
		}, want: `log entry kind "other \"kind\""/"0.0.1 \"x\"" is not supported`},

		// Log body edited AFTER the SET was signed: the SET check catches it.
		"log body edited after SET": {o: attesttest.Options{Mutate: func(b *attesttest.Doc) {
			e := entry(b)
			body, _ := base64.StdEncoding.DecodeString(e["canonicalizedBody"].(string))
			body = bytes.Replace(body, []byte(`"payloadHash":{"algorithm":"sha256","value":"`), []byte(`"payloadHash":{"algorithm":"sha256","value":"f`), 1)
			e["canonicalizedBody"] = base64.StdEncoding.EncodeToString(body)
		}}, want: "signed entry timestamp does not verify"},
		"no signed entry timestamp": {o: attesttest.Options{Mutate: func(b *attesttest.Doc) {
			delete(entry(b), "inclusionPromise")
		}}, want: "entry carries no signed entry timestamp"},

		// Trust-root validity windows, evaluated at the logged time.
		"log key not yet valid": {tr: &logKeyLater, want: "log key not valid at the entry's integrated time"},
		"CA not yet valid":      {tr: &caLater, want: "no trusted CA was valid at the logged time"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			c.o.Subjects = subj
			b := ss.Bundle(t, tag, c.o)
			use := tr
			if c.tr != nil {
				use = *c.tr
			}
			_, err := verifyAttestation(b, digest(art), releasePolicy(tag), use)
			if err == nil {
				t.Fatalf("SECURITY: %s was accepted", name)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("refusal %q does not name %q", err, c.want)
			}
		})
	}

	// An oversized bundle is refused before it is parsed.
	if _, err := verifyAttestation(make([]byte, MaxBundleBytes+1), digest(art), releasePolicy(tag), tr); err == nil ||
		!strings.Contains(err.Error(), "-byte bound") {
		t.Errorf("oversized bundle: got %v, want a refusal naming the byte bound", err)
	}

	// The unperturbed bundle verifies, so each refusal above is caused by its
	// own perturbation and not by a broken baseline.
	if _, err := verifyAttestation(ss.Bundle(t, tag, attesttest.Options{Subjects: subj}), digest(art), releasePolicy(tag), tr); err != nil {
		t.Fatalf("baseline bundle refused: %v", err)
	}
	// A workflow_dispatch run from main is the release workflow's other trigger.
	mainSAN := attesttest.SAN("refs/heads/main")
	if _, err := verifyAttestation(ss.Bundle(t, tag, attesttest.Options{SAN: mainSAN, Subjects: subj}), digest(art), releasePolicy(tag), tr); err != nil {
		t.Fatalf("dispatch-from-main bundle refused: %v", err)
	}
}

// TestVerifyReturnsSigner: Verify applies the release policy for the tag and
// returns who signed, so a caller can bind the bytes to a release. The ref is
// the certificate's own, not the tag the caller asked about. A zero Root is the
// embedded root, never "trust nothing" or "trust anything".
func TestVerifyReturnsSigner(t *testing.T) {
	ss := attesttest.New(t)
	const tag = "v1.2.3"
	art := []byte("artifact")
	for _, ref := range []string{"refs/tags/" + tag, "refs/heads/main"} {
		b := ss.Bundle(t, tag, attesttest.Options{SAN: attesttest.SAN(ref), Subjects: map[string]string{"a": digest(art)}, Commit: "c0ffee", RunURI: "https://example.test/run/7"})
		got, err := Verify(b, digest(art), tag, ss.Root(t))
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		if since := time.Now().Unix() - got.Time; since < 0 || since > 3600 {
			t.Errorf("%s: the log recorded the signature %d seconds ago", ref, since)
		}
		want := Signer{Repository: "medici-finance/assay", Workflow: ".github/workflows/release.yml", Ref: ref, LogIndex: attesttest.LogIndex,
			Commit: "c0ffee", RunURI: "https://example.test/run/7", Time: got.Time}
		if got != want {
			t.Errorf("signer = %+v, want %+v", got, want)
		}
		for name, r := range map[string]Root{"zero": {}, "embedded": Embedded()} {
			if s, err := Verify(b, digest(art), tag, r); err == nil || s != (Signer{}) {
				t.Errorf("SECURITY: %s root accepted a test-root bundle: %+v, %v", name, s, err)
			}
		}
	}
	if root.IsZero(Embedded()) {
		t.Error("the embedded trusted root does not parse")
	}
}
