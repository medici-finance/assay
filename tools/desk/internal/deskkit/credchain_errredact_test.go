package deskkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The credential-chain resolver names config keys and subsections in its could-not-check
// errors, and checkAmbientTransport carries that error into the preflight Check detail. A
// credential.<url> or http.<url> subsection is a URL, so it can carry a userinfo credential.
// These pin that every such name is rendered through the shared userinfo redactor
// (RedactRemoteUserinfo) before it reaches an error or a Check.
//
// The wanted strings are the shared redactor's exact rendering, "<redacted>@" splice
// included, so a stand-in that hides the credential some other way (a "***" prefix, a
// truncation) fails here even though the name-and-literal guard in redactguard_test.go
// cannot see it.

const errRedactSecret = "example-secret-value"

// chainErrCases are config shapes the resolver cannot judge, each carrying a userinfo
// credential in the subsection name, with the redacted rendering the error must show.
var chainErrCases = []struct {
	name   string
	config string // appended verbatim to the repository's .git/config
	want   string
}{
	{
		"valueless credential helper",
		"[credential \"https://u:" + errRedactSecret + "@example.invalid\"]\n\thelper\n",
		"credential.https://<redacted>@example.invalid.helper is set with no value",
	},
	{
		"encoded newline in userinfo",
		"[credential \"u:" + errRedactSecret + "%0A@example.invalid\"]\n\thelper = store\n",
		"<redacted>@example.invalid cannot be parsed as a partial URL",
	},
	{
		"valueless http extraheader",
		"[http \"https://u:" + errRedactSecret + "@example.invalid\"]\n\textraheader\n",
		"http.https://<redacted>@example.invalid.extraheader is set with no value",
	},
}

// regression: class credchain-error-redaction
func TestChainErrRedactsConfigName(t *testing.T) {
	for _, c := range chainErrCases {
		t.Run(c.name, func(t *testing.T) {
			r := newChainRepo(t)
			cfg := filepath.Join(r.dir, ".git", "config")
			f, err := os.OpenFile(cfg, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString(c.config); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}

			_, _, cerr := credTransportMatchesApp(r.dir, chainURL, r.token)
			if cerr == nil {
				t.Fatalf("credTransportMatchesApp = nil error; want could-not-check")
			}
			if msg := cerr.Error(); strings.Contains(msg, errRedactSecret) || !strings.Contains(msg, c.want) {
				t.Fatalf("could-not-check error = %q\nwant it to contain %q and not the credential", msg, c.want)
			}

			p := PreflightProbes{CredHelperMatchesApp: credHelperMatchesAppProbe}
			chk := checkAmbientTransport(p, Landing{Dir: r.dir, Remote: "origin"}, r.token, "the worker App", "")
			if chk.State != CouldNotCheck {
				t.Fatalf("ambient transport check = %v (%q); want could-not-check", chk.State, chk.Detail)
			}
			if strings.Contains(chk.Detail+chk.Remediation, errRedactSecret) || !strings.Contains(chk.Detail, c.want) {
				t.Fatalf("preflight Check detail = %q\nwant it to contain %q and not the credential", chk.Detail, c.want)
			}
		})
	}
}

// regression: class credchain-error-redaction
// The red verdict's detail quotes the helper command git would run; a helper that carries a
// userinfo URL must reach the detail masked, through the same exit.
func TestChainDetailRedactsHelper(t *testing.T) {
	r := newChainRepo(t)
	r.local("credential.helper", "!f(){ echo password=$(cat https://u:"+errRedactSecret+"@example.invalid/t); }; f")
	ok, detail, err := credTransportMatchesApp(r.dir, chainURL, r.token)
	if err != nil || ok {
		t.Fatalf("credTransportMatchesApp = %v, %q, %v; want a red verdict", ok, detail, err)
	}
	if want := "https://<redacted>@example.invalid/t"; strings.Contains(detail, errRedactSecret) || !strings.Contains(detail, want) {
		t.Fatalf("red detail = %q\nwant it to contain %q and not the credential", detail, want)
	}
}

// regression: class redactor-unicode-edges
func TestRedactorEdgeChars(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		// Unicode whitespace directly before '@' emptied the masked span: the whole userinfo
		// stayed visible.
		"line separator before at": {"https://u:secret\u2028@example.invalid/o/r", "https://<redacted>@example.invalid/o/r"},
		// A no-break space inside the password ended the span at itself: the prefix leaked.
		"nbsp in password": {"https://u:sec\u00a0ret@example.invalid/o/r", "https://<redacted>@example.invalid/o/r"},
		// Look-alike at signs: git does not split on them, but the text before one reads as a
		// userinfo, so it is masked too (over-redaction is the accepted direction).
		"fullwidth at":        {"https://u:secret\uff20example.invalid/o/r", "https://<redacted>\uff20example.invalid/o/r"},
		"small commercial at": {"https://u:secret\ufe6bexample.invalid/o/r", "https://<redacted>\ufe6bexample.invalid/o/r"},
		// Control: ASCII whitespace still delimits a token, so prose before a remote stays.
		"ascii space control": {"origin is u:secret@example.invalid:o/r", "origin is <redacted>@example.invalid:o/r"},
	} {
		if got := RedactRemoteUserinfo(c.in); got != c.want {
			t.Errorf("%s: RedactRemoteUserinfo(%q) = %q, want %q", name, c.in, got, c.want)
		}
	}
}
