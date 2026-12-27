package deskkit

import (
	"strings"
	"testing"
)

// The values are put together here, so that nothing in the tree has the form of a secret.
func TestIssuedTokenRefused(t *testing.T) {
	short := strings.Repeat("aB3", 7) // under the length at which a run alone is refused
	for text, want := range map[string]string{
		"gl" + "dt-" + short:                             "gitlab token",
		"xo" + "xb-" + short:                             "slack token",
		"s" + "k-" + short:                               "model or payment key",
		"AS" + "IA" + strings.Repeat("A1", 8):            "aws key id",
		"GOC" + "SPX-" + short:                           "google client secret",
		"the password is in the vault":                   "",
		"password=changeme":                              "",
		"set the Authorization header to Bearer <token>": "",
		"a task-skeleton-for-the-first-release":          "",
	} {
		err := ScanSurface("the text", []byte("first line\n"+text+"\nlast line\n"))
		name, line := issuedToken("first line\n" + text + "\n")
		if (err != nil) != (want != "") || name != want || want != "" && line != 2 {
			t.Errorf("%q: %v, %q in line %d", text, err, name, line)
		}
		if err != nil && strings.Contains(err.Error(), text) {
			t.Errorf("the refusal shows %q", text)
		}
	}
}
