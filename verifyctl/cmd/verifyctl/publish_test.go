package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/record"
)

func TestHalfAConfigurationIsRefused(t *testing.T) {
	dir := t.TempDir()
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	key := filepath.Join(dir, "key.pem")
	_ = os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}), 0o600)
	signer, err := record.LoadSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	app := "-app-id=1 -installation-id=2 -app-key=" + key
	for args, want := range map[string]string{
		"":                         "nothing",
		app:                        "nothing",
		app + " -records-repo=o/r": "records",
		app + " -records-repo=o/r -check-run-repos=o/a,o/b": "checks",
		"-records-repo=o/r":            "refused",
		"-app-id=1 -installation-id=2": "refused",
		"-app-key=" + key:              "refused",
		app + " -check-run-repos=o/a":  "refused",
		app + " -records-repo=r":       "refused",
		app + " -records-repo=o/r -records-base-url=http://forge.test": "refused",
		app + " -github-api=http://api.test":                           "refused",
		app + " -records-repo=o/r -writes-per-hour=101":                "refused",
		app + " -records-repo=o/r -old-record-keys=" + key:             "refused",
		"-app-id=1 -installation-id=2 -app-key=/absent":                "refused",
	} {
		var o outside
		fl := flag.NewFlagSet("", flag.ContinueOnError)
		o.register(fl)
		if err := fl.Parse(strings.Fields(args)); err != nil {
			t.Fatal(err)
		}
		got := "nothing"
		a, err := o.app()
		if err == nil {
			p, perr := o.publisher(a, dir, "checks", signer, nil)
			if err = perr; p != nil && p.Checks != nil {
				got = "checks"
			} else if p != nil {
				got = "records"
			}
		}
		if err != nil {
			got = "refused"
		}
		if got != want {
			t.Errorf("%q: %s, want %s (%v)", args, got, want, err)
		}
	}
}

// Earlier keys reach the poller too, or a key change would stop it at the first old record.
func TestEarlierRecordKeysReachThePoller(t *testing.T) {
	dir := t.TempDir()
	old, _ := rsa.GenerateKey(rand.Reader, 2048)
	now, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKIXPublicKey(&old.PublicKey)
	file := filepath.Join(dir, "old.pem")
	_ = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600)
	records := record.Dir(filepath.Join(dir, "records"))
	_ = os.Mkdir(string(records), 0o755)
	s, _ := record.NewSigner(old)
	data, digest, _ := s.Seal(record.New(record.Result{CheckID: "a"}, nil))
	if err := records.Put(t.Context(), digest, data); err != nil {
		t.Fatal(err)
	}
	fl := flag.NewFlagSet("", flag.ContinueOnError)
	var out outside
	out.register(fl)
	work := pollFlags(fl)
	args := []string{"-poll-repos=o/r", "-mirror=" + dir, "-images=go=r/go@sha256:" + strings.Repeat("a", 64), "-old-record-keys=" + file}
	if err := fl.Parse(args); err != nil {
		t.Fatal(err)
	}
	keys, err := out.recordKeys(&now.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	p, err := work("https://forge.test", string(records), keys...)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := p.Records(); err != nil || len(st) != 1 {
		t.Errorf("%d records, %v", len(st), err)
	}
}

func TestProvenChecksAreRepeatedOnlyWhenAsked(t *testing.T) {
	for arg, want := range map[string]time.Duration{"": 0, "-repeat=24h": 24 * time.Hour, "-repeat=-1h": -1} {
		fl := flag.NewFlagSet("", flag.ContinueOnError)
		work := pollFlags(fl)
		args := []string{"-poll-repos=o/r", "-mirror=" + t.TempDir(), "-images=go=r/go@sha256:" + strings.Repeat("a", 64)}
		if arg != "" {
			args = append(args, arg)
		}
		if err := fl.Parse(args); err != nil {
			t.Fatal(err)
		}
		switch p, err := work("https://forge.test", ""); {
		case want < 0:
			if err == nil {
				t.Errorf("%s was accepted", arg)
			}
		case err != nil || p.Repeat != want:
			t.Errorf("%q: %+v, %v", arg, p, err)
		}
	}
}
