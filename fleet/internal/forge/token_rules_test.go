package forge_test

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// Who starts the fleet reads what is wrong with its keys.
func TestWordsAboutAMissingKey(t *testing.T) {
	if s, err := forge.StaticToken("").Token(t.Context()); s != "" || err == nil || err.Error() != "forge token is empty" {
		t.Errorf("%q, %v", s, err)
	}
	for _, repo := range []string{"", "o", "o/", "/r", "o/r/x"} {
		if _, err := forge.NewAppToken("http://x", "7", "42", keyFile(t), repo); err == nil || !strings.HasPrefix(err.Error(), `"`+repo+`" is not owner/name`) {
			t.Errorf("%q: %v", repo, err)
		}
	}
}
