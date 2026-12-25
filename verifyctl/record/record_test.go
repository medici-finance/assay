package record

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/verifyctl/credit"
)

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSealOpenAndTamper(t *testing.T) {
	k := newKey(t)
	s, err := NewSigner(k)
	if err != nil {
		t.Fatal(err)
	}
	st := New(Result{CheckID: "s/01#1", SpecDigest: "sha256:ab", Purpose: credit.Postmerge, Outcome: credit.Fail}, nil)
	data, digest, err := s.Seal(st)
	if err != nil {
		t.Fatal(err)
	}
	if again, d2, _ := s.Seal(st); d2 != digest || !bytes.Equal(again, data) {
		t.Error("sealing twice gives two records")
	}
	got, err := Open(data, digest, &k.PublicKey)
	if err != nil || got.Predicate.Outcome != credit.Fail || got.Digest != digest {
		t.Fatalf("open: %v %+v", err, got)
	}
	if _, err := Open(data, digest, &newKey(t).PublicKey); err == nil {
		t.Error("another key verifies the record")
	}
	if _, err := Open(append(data, ' '), digest, &k.PublicKey); err == nil {
		t.Error("changed bytes keep their digest")
	}
	// A forger who renames the file to match still has no signature for the new payload.
	other, _, _ := s.Seal(New(Result{CheckID: "s/01#1", Outcome: credit.Pass}, nil))
	payload := func(b []byte) string { return strings.Split(string(b), `"`)[7] }
	forged := []byte(strings.Replace(string(data), payload(data), payload(other), 1))
	if _, err := Open(forged, digestOf(forged), &k.PublicKey); err == nil {
		t.Error("a swapped payload verifies")
	}
}

func TestDirIsAppendOnly(t *testing.T) {
	k := newKey(t)
	s, _ := NewSigner(k)
	d := Dir(t.TempDir())
	data, digest, _ := s.Seal(New(Result{CheckID: "a"}, nil))
	for range 2 {
		if err := d.Put(context.Background(), digest, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Put(context.Background(), digest, append(data, ' ')); err == nil {
		t.Error("stored bytes that do not match the digest")
	}
	st, err := d.Load(&k.PublicKey)
	if err != nil || len(st) != 1 {
		t.Fatalf("load: %d records, %v", len(st), err)
	}
	if left, _ := filepath.Glob(filepath.Join(string(d), ".record-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	// The publisher's state and a clone's .git are not records.
	_ = os.Mkdir(filepath.Join(string(d), ".publish"), 0o755)
	_ = os.WriteFile(filepath.Join(string(d), ".publish", "checks.json"), []byte("{}"), 0o644)
	if st, err := d.Load(&k.PublicKey); err != nil || len(st) != 1 {
		t.Errorf("load beside other files: %d records, %v", len(st), err)
	}
	file := d.file(digest)
	_ = os.Remove(file)
	if err := os.WriteFile(file, append(data, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.Put(context.Background(), digest, data); err == nil {
		t.Error("an existing file with other content was accepted")
	}
	if _, err := d.Load(&k.PublicKey); err == nil {
		t.Error("a tampered store loads")
	}
	if _, err := Dir(filepath.Join(string(d), "missing")).Load(&k.PublicKey); err == nil {
		t.Error("a missing store reads as an empty one")
	}
}

func TestCreditRefusesABaseRunMadeElsewhere(t *testing.T) {
	r := Result{Purpose: credit.PostmergeBase, Outcome: credit.Fail, DeliveryBase: "b", SubjectCommit: "h"}
	if _, err := New(r, nil).Credit(); err == nil {
		t.Error("credited a base run that did not run at the base")
	}
	r.Outcome = credit.Spec
	if _, err := New(r, nil).Credit(); err != nil {
		t.Errorf("a refused spec breaks the reader: %v", err)
	}
}

func TestExcerptIsScrubbedAndBounded(t *testing.T) {
	token := "ghs_" + strings.Repeat("A1", 18)
	o := NewOutput([]byte(strings.Repeat("x", 5000) + "\nurl https://u:pw@host/ " + token + " end"))
	if strings.Contains(o.Excerpt, token) || strings.Contains(o.Excerpt, ":pw@") {
		t.Errorf("secret kept: %s", o.Excerpt)
	}
	if len(o.Excerpt) > maxExcerpt || !strings.HasSuffix(o.Excerpt, " end") || o.Bytes < 5000 {
		t.Errorf("excerpt is %d bytes of %d", len(o.Excerpt), o.Bytes)
	}
}

// After a key change the records signed before it must still count, but only under a key
// that is named.
func TestLoadAfterAKeyChange(t *testing.T) {
	d, keys := Dir(t.TempDir()), []*rsa.PrivateKey{}
	for i := range 3 {
		k, _ := rsa.GenerateKey(rand.Reader, 2048)
		keys = append(keys, k)
		if i == 2 {
			break
		}
		s, _ := NewSigner(k)
		data, digest, _ := s.Seal(New(Result{CheckID: fmt.Sprint(i)}, nil))
		if err := d.Put(context.Background(), digest, data); err != nil {
			t.Fatal(err)
		}
	}
	if st, err := d.Load(&keys[1].PublicKey, &keys[0].PublicKey); err != nil || len(st) != 2 {
		t.Errorf("with the earlier key: %d records, %v", len(st), err)
	}
	for _, some := range [][]*rsa.PublicKey{{&keys[1].PublicKey}, {&keys[1].PublicKey, &keys[2].PublicKey}, nil} {
		if _, err := d.Load(some...); err == nil {
			t.Errorf("loads a record that none of %d keys signed", len(some))
		}
	}
}
