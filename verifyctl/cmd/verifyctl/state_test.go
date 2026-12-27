package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
)

// Without main's history nobody knows whether a PASS is at a commit of main.
func TestStateCallsNothingVerified(t *testing.T) {
	const file = "../../e2e/checks/wire-compat.yaml"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	c, err := check.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := check.Digest(c)
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	signer, err := record.NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pub := filepath.Join(t.TempDir(), "pub.pem")
	_ = os.WriteFile(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600)
	base, head := strings.Repeat("b", 40), strings.Repeat("a", 40)
	for _, r := range []record.Result{
		{Purpose: credit.Postmerge, Outcome: credit.Pass, SubjectCommit: strings.Repeat("c", 40)},
		{Purpose: credit.PostmergeBase, Outcome: credit.Fail, SubjectCommit: base},
	} {
		r.CheckID, r.SpecDigest, r.DeliveryBase, r.DeliveryHead = c.ID, digest, base, head
		data, d, err := signer.Seal(record.New(r, nil))
		if err != nil {
			t.Fatal(err)
		}
		if err := record.Dir(dir).Put(context.Background(), d, data); err != nil {
			t.Fatal(err)
		}
	}
	stdout := os.Stdout
	defer func() { os.Stdout = stdout }()
	rd, wr, _ := os.Pipe()
	os.Stdout = wr
	err = state([]string{"-records", dir, "-public-key", pub, "-check", file, "-base", base, "-head", head})
	_ = wr.Close()
	out, _ := io.ReadAll(rd)
	if err != nil || !strings.Contains(string(out), `"state":"not-verified"`) || !strings.Contains(string(out), "main's history was not read") ||
		!strings.Contains(string(out), "records alone would give verified: PASS on main") {
		t.Errorf("%s%v", out, err)
	}
}
