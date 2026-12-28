package tree

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
)

// A check gets who is trusted, and nothing else that stands in the file.
func TestForChecks(t *testing.T) {
	people := map[string]string{"ASSAY_TRUSTED_LOGINS": "ann:5\nquill:6", "ASSAY_BLESS_LOGIN": "ann:5", "ASSAY_HUMAN_LOGIN_MAP": " Ann:ann", "ASSAY_AUTHORIZED_AUTHORS": "quill:6",
		"ASSAY_TRUSTED_BOT_SLUGS": "desk=x-app:9", "ASSAY_STRONG_MODELS": "best-1", "ASSAY_RISK_PATH_TRIGGERS_EXTRA": "vault/", "ASSAY_STREAM_CAP": "4", verifierKey: "-----BEGIN PUBLIC KEY-----\nYWJj\n-----END PUBLIC KEY-----\n"}
	vals := map[string]string{"ASSAY_ALLOWED_REPOS": "o/app:ci:private,o/open:public,o/hidden:private,o/unstated,o/*", "ASSAY_HOME_REPO": "o/hidden", "ASSAY_SCAN_REPOS": "o/hidden",
		"ASSAY_USAGE_DIR": "/hidden/usage", "ASSAY_RISK_CALLOUT": "https://hidden.example", "OTHER_TOKEN": "hidden"}
	for k, v := range people {
		vals[k] = v
	}
	c, bad := parseConfig(vals)
	if bad != nil {
		t.Fatal(bad)
	}
	c.file = "/a/file"
	raw, file := c.ForChecks("o/app")
	if s := string(raw); strings.Contains(s, "hidden") || strings.Contains(s, "unstated") || file != "/a/file" {
		t.Errorf("%q from %q", s, file)
	}
	got, bad := parseConfig(trust.ParseDotenv(string(raw)))
	if bad != nil || got.HomeRepo != "o/app" || !reflect.DeepEqual(got.Repos, map[string]string{"o/app": "private", "o/open": "public"}) {
		t.Errorf("%v %+v", bad, got)
	}
	if key, _ := base64.StdEncoding.DecodeString(got.Opts[verifierKey]); string(key)+"\n" != people[verifierKey] {
		t.Errorf("the key is %q", key)
	}
	for _, x := range []*Config{c, got} { // what may differ was looked at above
		x.Repos, x.HomeRepo, x.Opts, x.Notes, x.file = nil, "", nil, nil, ""
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("the copy trusts others:\n%+v\n%+v", got, c)
	}

	empty, _ := parseConfig(nil)
	if raw, _ := empty.ForChecks(""); len(raw) == 0 {
		t.Error("a roster that trusts nobody is taken for none")
	}
	odd := &Config{Opts: map[string]string{"ASSAY_BLESS_LOGIN": `"ann:5"`}}
	for name, c := range map[string]*Config{"no roster": {Unread: true}, "a bad one": {Bad: true}, "nothing": nil, "a value the file cannot hold": odd} {
		if raw, file := c.ForChecks("o/app"); raw != nil || file != "" {
			t.Errorf("%s: %q", name, raw)
		}
	}
}

// Whoever misses the roster says so where a runner asks, and leaves nothing anywhere else.
func TestAskedIn(t *testing.T) {
	home := t.TempDir()
	askedIn(home)
	if es, _ := os.ReadDir(home); len(es) != 0 {
		t.Errorf("it left %v", es)
	}
	at := filepath.Join(home, fact.RosterAsked)
	if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if askedIn(home); !said(at) {
		t.Error("nothing says that somebody looked")
	}
}

func said(at string) bool { b, err := os.ReadFile(at); return err == nil && len(b) > 0 } //nolint:gosec // a file of the test
