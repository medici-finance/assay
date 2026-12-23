package evaluation

// BaseObservation is a checker result before rendering the CLI exit status.
// Construct it at the checker boundary, never from text printed by a row.
// Mismatch means the declared assertion was reached and rejected the subject.
// RequiredAbsent is reserved for a successful lookup of a required subject.
type BaseObservation uint8

const (
	BaseUnavailable BaseObservation = iota
	BaseMatch
	BaseMismatch
	BaseRequiredAbsent
	BaseSkipped
	// BaseParentRefusal records git's negative ancestry answer on the
	// exact first parent. It remains unproven, even with a clean delivery.
	BaseParentRefusal
)

// BaseProofState preserves what happened on the original tree. It neither
// decides whether the head passed nor admits a replacement comparison.
func BaseProofState(o BaseObservation) string {
	switch o {
	case BaseMatch:
		return "green"
	case BaseMismatch:
		return "red"
	case BaseRequiredAbsent:
		return "absent"
	case BaseSkipped:
		return "not-selected"
	default:
		return "unproven"
	}
}

// HoldLegacyFailure is a veto on an otherwise red legacy shell result.
// Legacy records lack a trusted assertion result. A wrapper can turn a
// consumer refusal into exit 1, and a genuine assertion can exit 2. Only
// a typed checker can distinguish either case. Preserve the old treatment
// of ordinary exit-1 failures and failed output expectations at exit 0
// while readers migrate. The coordinator's
// exact control has independent output and tree checks at adoption.
func HoldLegacyFailure(exit int, consumer, coordinatorControl bool) bool {
	if coordinatorControl {
		return exit != 42
	}
	return consumer || (exit != 0 && exit != 1)
}
