package deskkit

// ownedHere is HotfixOwnedBy, which accepts nothing on Windows.
func ownedHere(uid uint32) HotfixOwnerCheck { return HotfixOwnedBy(uid) }
