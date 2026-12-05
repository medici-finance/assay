package deskkit

import (
	"strings"
	"testing"
)

// Fixtures for the document-kind scope of the decrypted-k8s-secret rule (#7893, class
// #4284). Each non-Secret document below carries a `data:` (or `stringData:`) mapping
// NESTED under its own kind rather than at the top level, which is how the real false
// positive arrived: an object store's `spec.configuration.data` setting an encryption
// algorithm name, beside a placeholder Secret elsewhere in the same branch diff.
const (
	// A custom resource whose nested `data` mapping is a settings block, not Secret data.
	objectStoreDoc = "apiVersion: example.io/v1\nkind: ObjectStore\nmetadata:\n  name: store\nspec:\n" +
		"  configuration:\n    endpointURL: https://s3.example.com\n    data:\n      encryption: AES256\n" +
		"    wal:\n      encryption: AES256\n"
	// The same shape reached through a sequence item, at a different depth.
	seqNestedDoc = "apiVersion: example.io/v1\nkind: Gateway\nmetadata:\n  name: gw\nspec:\n  backends:\n" +
		"  - name: a\n    stringData:\n      mode: fast\n"
	// The JSON form of a nested data mapping.
	nestedJSONDoc = "{\n  \"apiVersion\": \"example.io/v1\",\n  \"kind\": \"ObjectStore\",\n  \"spec\": {\n" +
		"    \"data\": {\n      \"encryption\": \"AES256\"\n    }\n  }\n}\n"
	// A Secret whose values are all placeholders.
	placeholderSecretDoc = "apiVersion: v1\nkind: Secret\nmetadata:\n  name: tmpl\nstringData:\n" +
		"  username: <username>\n  password: ${PASSWORD}\n"
	// A document with no kind at all: its nested data has no owner to prove.
	kindlessNestedDoc = "apiVersion: v1\nspec:\n  configuration:\n    data:\n      password: aHVudGVyMg==\n"
	// A bare List item that declares no kind: the List's own kind is not the item's.
	kindlessListItem = "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  data:\n    password: aHVudGVyMg==\n"
	// A non-Secret document that embeds a decrypted Secret object as a nested item.
	templateWithSecret = "apiVersion: example.io/v1\nkind: Template\nobjects:\n- apiVersion: v1\n" +
		"  kind: Secret\n  stringData:\n    password: hunter2-plaintext\n"
	// A decrypted Secret whose own data sits under a kind-less nested mapping of another
	// object type: still inside the Secret document, so still the Secret's.
	secretNestedOther = "apiVersion: v1\nkind: Secret\nmetadata:\n  name: x\nspec:\n  inner:\n" +
		"    data:\n      password: aHVudGVyMg==\n"
	// A nested kind-less mapping carrying a tagged key the Kubernetes decoder could read
	// as `kind`: the mapping cannot inherit its document's kind, so it is not proven.
	taggedNestedDoc = "apiVersion: example.io/v1\nkind: ObjectStore\nspec:\n  configuration:\n" +
		"    !!binary a2luZA==: Secret\n    data:\n      password: aHVudGVyMg==\n"
)

// docKindSurfaces renders one YAML stream on each surface the scan reads: a plain stream,
// a stripped branch diff (one new-file hunk per document), a diff quoted in a body, and
// a body with one fence per document.
func docKindSurfaces(docs ...string) map[string]string {
	var plain, diff, marked, fenced strings.Builder
	for i, d := range docs {
		if i > 0 {
			plain.WriteString("---\n")
		}
		plain.WriteString(d)
		diff.WriteString(newFileHunk(d))
		marked.WriteString(markedNewFile(d))
		fenced.WriteString("```yaml\n" + d + "```\n\n")
	}
	return map[string]string{
		"stream": plain.String(), "diff": diff.String(),
		"marked diff": marked.String(), "fences": fenced.String(),
	}
}

// regression: #7893
func TestK8sDocKindAdmits(t *testing.T) {
	cases := []struct {
		name string
		docs []string
	}{
		{"placeholder Secret then nested-data document", []string{placeholderSecretDoc, objectStoreDoc}},
		{"nested-data document then placeholder Secret", []string{objectStoreDoc, placeholderSecretDoc}},
		{"encrypted Secret then nested-data document", []string{encryptedSecretFixture, objectStoreDoc}},
		{"nested data in a sequence item", []string{templateSecret, seqNestedDoc}},
		{"three documents, Secret in the middle", []string{configMapFixture, encryptedSecretFixture, objectStoreDoc}},
		{"JSON nested data beside a placeholder Secret", []string{placeholderSecretDoc, nestedJSONDoc}},
	}
	for _, c := range cases {
		for surface, in := range docKindSurfaces(c.docs...) {
			if surface == "stream" && strings.HasPrefix(c.docs[len(c.docs)-1], "{") {
				continue // a JSON document after `---` is one YAML stream too, but kept to the diff forms
			}
			t.Run(c.name+"/"+surface, func(t *testing.T) {
				if decryptedK8sSecret(in) {
					t.Fatalf("refused (k8sLine=%d): a data mapping in a non-Secret document was judged as Secret data\n%s", k8sLine(in), in)
				}
			})
		}
	}
}

// regression: #7893
func TestK8sDocKindRefusesAnyPos(t *testing.T) {
	others := []string{objectStoreDoc, configMapFixture}
	secrets := map[string]string{
		"decrypted data":       decryptedSecretFixture,
		"decrypted stringData": stringDataSecretFixture,
		"kubectl-sorted":       sortedDecryptedSecret,
		"partially encrypted":  partialSecretFixture,
	}
	for sname, secret := range secrets {
		positions := map[string][]string{
			"first":  {secret, others[0], others[1]},
			"middle": {others[0], secret, others[1]},
			"last":   {others[0], others[1], secret},
		}
		for pos, docs := range positions {
			for surface, in := range docKindSurfaces(docs...) {
				t.Run(sname+"/"+pos+"/"+surface, func(t *testing.T) {
					if !decryptedK8sSecret(in) {
						t.Fatalf("admitted a decrypted Secret in the %s document\n%s", pos, in)
					}
					err := ScanSurfaceSecrets("branch diff", []byte(in))
					if err == nil || !strings.Contains(err.Error(), "DECRYPTED Kubernetes Secret") {
						t.Fatalf("ScanSurfaceSecrets = %v, want the decrypted-k8s-secret refusal", err)
					}
				})
			}
		}
	}
}

// regression: #7893
func TestK8sDocKindNoBorrow(t *testing.T) {
	// A data mapping is judged against the kind of its OWN document, never another's:
	// whatever kind the neighbour declares, the verdict on a document is the verdict that
	// document gets beside a neutral ConfigMap.
	docs := map[string]bool{ // document -> refused when judged against its own kind
		objectStoreDoc:         false,
		seqNestedDoc:           false,
		configMapFixture:       false,
		decryptedSecretFixture: true,
		kindlessNestedDoc:      true, // no kind: nothing proves its owner, the pre-fix reading holds
		kindlessListItem:       true,
		templateWithSecret:     true,
		secretNestedOther:      true,
		taggedNestedDoc:        true,
	}
	neighbours := []string{placeholderSecretDoc, encryptedSecretFixture, templateSecret}
	for doc, want := range docs {
		for _, nb := range neighbours {
			for _, order := range [][]string{{nb, doc}, {doc, nb}} {
				for surface, in := range docKindSurfaces(order...) {
					if got := decryptedK8sSecret(in); got != want {
						t.Errorf("%s: decryptedK8sSecret = %v, want %v (k8sLine=%d)\n%s", surface, got, want, k8sLine(in), in)
					}
				}
			}
		}
	}
}

// regression: #7893
func TestK8sDocKindOtherArms(t *testing.T) {
	// The admission is the decrypted-k8s-secret rule's alone. A credential placed in the
	// nested data of a non-Secret document beside a placeholder Secret is no longer read
	// as Secret data, and every other arm still refuses it: the crafted set below is the
	// refused-before / still-refused-after repro set for this change.
	long := "wJalrXUtnFEMI" + "K7MDENGbPxRfiCY" + "zq9vT3kLm8Hs" // split: the literal is itself scanned
	crafted := map[string]string{
		"github token":      scanGHToken,
		"aws key id":        scanAWSKeyID,
		"jwt":               scanJWT,
		"high-entropy run":  long,
		"quoted github tok": `"` + scanGHToken + `"`,
	}
	for name, val := range crafted {
		doc := strings.Replace(objectStoreDoc, "encryption: AES256\n    wal", "encryption: "+val+"\n    wal", 1)
		for surface, in := range docKindSurfaces(placeholderSecretDoc, doc) {
			t.Run(name+"/"+surface, func(t *testing.T) {
				if decryptedK8sSecret(in) {
					t.Fatalf("decrypted-k8s-secret fired on a non-Secret document's nested data")
				}
				err := ScanSurfaceSecrets("branch diff", []byte(in))
				if err == nil {
					t.Fatalf("crafted %s in nested data admitted by every arm\n%s", name, in)
				}
			})
		}
	}
}
