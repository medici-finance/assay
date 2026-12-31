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

// CauseHeader carries one Cause beside an unavailable answer. Like AllowanceHeader it is
// information for a message only.
const CauseHeader = "Assay-Forge-Cause"

// Cause names why the server could not refresh its copy.
type Cause string

const (
	CauseSpent       Cause = "spent"
	CauseAnswer      Cause = "retry-unknown"
	CauseUnreported  Cause = "unreported"
	CauseUnsettled   Cause = "unsettled"
	CauseFull        Cause = "full"
	CauseClock       Cause = "clock-behind"
	CauseRefusedWalk Cause = "walk-refused"
)

// Text explains a cause in words, and says whether it lasts until an operator acts. An
// unknown cause has no text.
func (c Cause) Text() (text string, lasting bool) {
	switch c {
	case CauseSpent:
		return "it has used its lifetime allowance of forge requests", true
	case CauseAnswer:
		return "one answer from the forge limited requests without a usable time to ask again, as a plain 403 does", true
	case CauseUnreported:
		return "it stopped or lost its database during a forge request and never recorded how the request ended", true
	case CauseUnsettled:
		return "a refresh ended with its request count in doubt, as after a redirect", true
	case CauseFull:
		return "the copy has reached limits.maxRecords or limits.maxBytes, which count closed and deleted issues too", true
	case CauseClock:
		return "an issue's update time is later than the server's clock", false
	case CauseRefusedWalk:
		return "the forge's list contradicts the copy, for example an issue whose update time went back", false
	}
	return "", false
}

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
