package auth

import (
	"encoding/base64"

	"github.com/medici-finance/assay/tools/desk/internal/celllaunch"
)

// GrantHeader carries the signed grant beside a query. The query body never holds it.
const GrantHeader = "Assay-Forge-Grant"

// AllowanceHeader carries "left/limit" of the source's lifetime request count beside an
// unavailable answer. It is information for a message, never permission to retry.
const AllowanceHeader = "Assay-Forge-Requests-Left"

// EncodeGrantHeader renders a grant for GrantHeader. The value authenticates its
// bearer: never log it or put it in an error.
func EncodeGrantHeader(g SignedGrant) (string, error) {
	b, err := EncodeGrant(g, celllaunch.MaxRecordBytes)
	if err != nil {
		return "", ErrHeld
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// DecodeGrantHeader bounds and decodes a GrantHeader value. It checks no signature
// and establishes no authority; Verifier.Authorize does.
func DecodeGrantHeader(value string) (SignedGrant, error) {
	if value == "" || len(value) > base64.StdEncoding.EncodedLen(celllaunch.MaxRecordBytes) {
		return SignedGrant{}, ErrHeld
	}
	b, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil {
		return SignedGrant{}, ErrHeld
	}
	g, err := DecodeGrant(b, celllaunch.MaxRecordBytes)
	if err != nil {
		return SignedGrant{}, ErrHeld
	}
	return g, nil
}

// ClaimedScope reads the scope a caller's own grant names, so the caller can phrase
// its request in the same terms. It verifies nothing: the serving side compares every
// field with its trusted policy and the producer's current state.
func ClaimedScope(g SignedGrant) (GrantScope, error) {
	claims, err := decodeClaims(g, celllaunch.MaxRecordBytes)
	if err != nil || !claims.Scope.valid() {
		return GrantScope{}, ErrHeld
	}
	return claims.Scope, nil
}
