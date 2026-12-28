//go:build unix

package installtest

import (
	"runtime"
	_ "unsafe" // for go:linkname

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

//go:linkname ownedByNS github.com/medici-finance/assay/tools/desk/internal/deskkit.hotfixOwnedByNS
func ownedByNS(uid uint32, read func(string) ([]byte, error), goos string) deskkit.HotfixOwnerCheck

// OwnedBy is deskkit.HotfixOwnedBy for folders that the test made: the test vouches for the user
// namespace, and owner, modes and parents are checked by the real rule.
func OwnedBy(uid uint32) deskkit.HotfixOwnerCheck {
	mustTest()
	return ownedByNS(uid, func(string) ([]byte, error) { return []byte("0 0 4294967295\n"), nil }, runtime.GOOS)
}
