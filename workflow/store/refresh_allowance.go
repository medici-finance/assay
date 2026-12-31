package store

import (
	"context"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/refresh"
)

// RefreshStop names a rule that refuses every later refresh of a source. Time and a
// restart change none of them, and there is no repair API.
type RefreshStop string

const (
	// RefreshStopSpent is NativeLimits.Reservations used up.
	RefreshStopSpent RefreshStop = "spent"
	// RefreshStopAnswer is a forge answer that limits requests but gives no usable time to
	// ask again, such as a plain 403.
	RefreshStopAnswer RefreshStop = "retry-unknown"
	// RefreshStopUnreported is a reserved request whose outcome was not recorded in time.
	// Recording it late still ends the stop, and only the process that made the request can.
	RefreshStopUnreported RefreshStop = "unreported"
	// RefreshStopUnsettled is a refresh that ended with its accounting in doubt.
	RefreshStopUnsettled RefreshStop = "unsettled"
)

// RefreshAllowance is a source's lifetime request count (NativeLimits.Reservations), how
// much of it is left, and the rule that stops refreshes, if one does. The count never
// resets, so Left only falls.
type RefreshAllowance struct {
	Left, Limit int64
	Stop        RefreshStop
}

// RefreshAllowance reads the standing of one source and one kind of refresh. It reserves
// nothing, changes nothing and grants nothing: each attempt is still checked when it is
// made. Limits that end by themselves are not a stop.
func (d *DB) RefreshAllowance(ctx context.Context, key refresh.FillKey) (RefreshAllowance, error) {
	if d == nil || d.db == nil || ctx == nil || key.SourceID == "" {
		return RefreshAllowance{}, refresh.ErrPolicy
	}
	index, _, err := fillIndex(key)
	if err != nil {
		return RefreshAllowance{}, err
	}
	var used, limit int64
	var answer, unreported, unsettled bool
	err = d.db.QueryRowContext(ctx, `
		SELECT b.reservation_limit, count(a.reservation_id),
			b.unknown_hold OR coalesce(bool_or(a.unknown_hold),false),
			coalesce(bool_or(NOT a.observed AND a.expires_at<=clock_timestamp()),false),
			EXISTS(SELECT 1 FROM public.refresh_fills f WHERE f.fill_key=$2 AND f.state='held')
		FROM public.refresh_budgets b LEFT JOIN public.refresh_attempts a ON a.source_id=b.source_id
		WHERE b.source_id=$1 GROUP BY b.source_id`, []byte(key.SourceID), index).Scan(&limit, &used, &answer, &unreported, &unsettled)
	if err != nil {
		return RefreshAllowance{}, refresh.ErrHeld
	}
	out := RefreshAllowance{Left: max(limit-used, 0), Limit: limit}
	switch {
	case answer:
		out.Stop = RefreshStopAnswer
	case unreported:
		out.Stop = RefreshStopUnreported
	case unsettled:
		out.Stop = RefreshStopUnsettled
	case out.Left == 0:
		out.Stop = RefreshStopSpent
	}
	return out, nil
}

// AttemptRecord says what the ledger holds about one reservation.
type AttemptRecord string

const (
	AttemptAbsent    AttemptRecord = "absent"
	AttemptOpen      AttemptRecord = "open"
	AttemptQualified AttemptRecord = "qualified"
	AttemptDoubtful  AttemptRecord = "doubtful" // recorded, and it holds the source
)

// AttemptRecord looks up a reservation this process made. Its owner needs it when a
// commit was not acknowledged: the write may have landed. It changes nothing, and a
// second report of a recorded reservation is still refused.
func (g *RefreshGate) AttemptRecord(ctx context.Context, r mirror.AttemptReservation) (AttemptRecord, error) {
	if g == nil || ctx == nil || r.ID == "" {
		return "", refresh.ErrPolicy
	}
	var count int
	var observed, unknown bool
	err := g.store.database.db.QueryRowContext(ctx, `
		SELECT count(*),coalesce(bool_and(observed),false),coalesce(bool_or(unknown_hold),false)
		FROM public.refresh_attempts WHERE reservation_id=$1 AND admission=$2`, []byte(r.ID), []byte(g.config.AdmissionID)).Scan(&count, &observed, &unknown)
	switch {
	case err != nil:
		return "", refresh.ErrHeld
	case count == 0:
		return AttemptAbsent, nil
	case !observed:
		return AttemptOpen, nil
	case unknown:
		return AttemptDoubtful, nil
	}
	return AttemptQualified, nil
}
