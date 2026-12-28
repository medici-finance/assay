package installtest

import "github.com/medici-finance/assay/tools/desk/internal/deskkit"

// OwnedBy is deskkit.HotfixOwnedBy, which accepts nothing on Windows.
func OwnedBy(uid uint32) deskkit.HotfixOwnerCheck { return deskkit.HotfixOwnedBy(uid) }
