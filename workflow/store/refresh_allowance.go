package store

import (
	"context"

	"github.com/medici-finance/assay/forgeread/refresh"
)

// RefreshAllowance is a source's lifetime request count (NativeLimits.Reservations)
// and how much of it is left. The count never resets, so Left only falls.
type RefreshAllowance struct{ Left, Limit int64 }

// RefreshAllowance reads the count for one source. It reserves nothing, changes nothing
// and grants nothing: each attempt is still checked when it is made.
func (d *DB) RefreshAllowance(ctx context.Context, sourceID string) (RefreshAllowance, error) {
	if d == nil || d.db == nil || ctx == nil || sourceID == "" {
		return RefreshAllowance{}, refresh.ErrPolicy
	}
	var used, limit int64
	err := d.db.QueryRowContext(ctx, `
		SELECT reservation_limit, (SELECT count(*) FROM public.refresh_attempts a WHERE a.source_id=b.source_id)
		FROM public.refresh_budgets b WHERE b.source_id=$1`, []byte(sourceID)).Scan(&limit, &used)
	if err != nil {
		return RefreshAllowance{}, refresh.ErrHeld
	}
	return RefreshAllowance{Left: max(limit-used, 0), Limit: limit}, nil
}
