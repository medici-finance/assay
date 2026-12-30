package tree

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// The private address of a forge names an account by its number: GitHub writes a plus after it, GitLab a
// hyphen, also on a host of one's own. Every other address is only what somebody typed.
func TestAPrivateAddressNamesTheAccount(t *testing.T) {
	const at = "@users.noreply."
	for address, want := range map[string]fact.Actor{
		"5+ann-gh" + at + "github.com":         {Login: "ann-gh", UID: 5, Kind: "human"},
		"5-ann-gh" + at + "gitlab.com":         {Login: "ann-gh", UID: 5, Kind: "human"},
		"5-ann-gh" + at + "gitlab.example.com": {Login: "ann-gh", UID: 5, Kind: "human"},
		"6-ann-gh" + at + "gitlab.com":         {Login: "ann-gh", UID: 6, Kind: "human"},
		"ann-gh" + at + "gitlab.com":           {Login: "ann-gh" + at + "gitlab.com", Kind: "unknown"},
		"5-ann-gh@example.org":                 {Login: "5-ann-gh@example.org", Kind: "unknown"},
	} {
		if got := actorOf(address, "Ann"); got != want {
			t.Errorf("%s: %+v, want %+v", address, got, want)
		}
	}
}
