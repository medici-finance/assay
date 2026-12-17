package commsqueue

import (
	"github.com/medici-finance/assay/comms/backend/file"
)

// refusal.go — the gateway's REFUSAL journal line (#1165). The record shape and
// its closed vocabulary now live in the public file backend; these aliases keep
// the names cmd/commsgw (writer) and cmd/commsloop's sweep (reader) use.

// JournalKindRefused is the `kind` a refusal journal line carries.
const JournalKindRefused = file.JournalKindRefused

// RefusalKind is the closed vocabulary of gateway refusal kinds.
type RefusalKind = file.RefusalKind

// The closed refusal vocabulary.
const (
	RefusalPeerUnauthenticated     = file.RefusalPeerUnauthenticated
	RefusalCarrierMalformed        = file.RefusalCarrierMalformed
	RefusalEnvelopeParse           = file.RefusalEnvelopeParse
	RefusalUnknownCell             = file.RefusalUnknownCell
	RefusalBadSignature            = file.RefusalBadSignature
	RefusalExpired                 = file.RefusalExpired
	RefusalNotYetValid             = file.RefusalNotYetValid
	RefusalReplay                  = file.RefusalReplay
	RefusalIdentityMismatch        = file.RefusalIdentityMismatch
	RefusalAssertionInvalid        = file.RefusalAssertionInvalid
	RefusalLaneDenied              = file.RefusalLaneDenied
	RefusalCrossCellPair           = file.RefusalCrossCellPair
	RefusalCrossCellVerb           = file.RefusalCrossCellVerb
	RefusalDuplicate               = file.RefusalDuplicate
	RefusalBudgetExhausted         = file.RefusalBudgetExhausted
	RefusalRateLimiterUnconfigured = file.RefusalRateLimiterUnconfigured
	RefusalKillSwitch              = file.RefusalKillSwitch
	RefusalOther                   = file.RefusalOther
)

// KnownRefusalKinds is the closed set the sweep validates a refusal line's kind
// against.
var KnownRefusalKinds = file.KnownRefusalKinds

// RefusalRecord is ONE refusal journal line; it has no payload field.
type RefusalRecord = file.RefusalRecord

// AppendRefusal appends rec as one line to <root>/journal.log, refusing a record
// outside the closed vocabulary.
var AppendRefusal = file.AppendRefusal
