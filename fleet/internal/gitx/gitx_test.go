package gitx

import (
	"path/filepath"
	"testing"
	"time"
)

// The object must be the one that gitcore.MintClaimTag makes, which deskclaim-ref writes. The id was taken from that function.
func TestMakeTagMatchesTheOldTool(t *testing.T) {
	r, err := Init(t.Context(), filepath.Join(t.TempDir(), "r.git"))
	if err != nil {
		t.Fatal(err)
	}
	const text = "dispatch-claim assay--s--01 owner=fleet-0123456789abcdef0123456789abcdef state=dispatched branch=fleet/0123456789ab-s-01 note=Assay_fleet_job_7"
	id, err := r.MakeTag(t.Context(), "dispatch/assay--s--01", "assay dispatch-claim <dispatch-claim@assay.invalid>", text, time.Unix(1700000000, 0))
	if id != "4d2bc699a45347ca09db415315818a89be39e55f" || err != nil {
		t.Error(id, err)
	}
	if got, at, err := r.Tag(t.Context(), id); got != text || at != 1700000000 || err != nil {
		t.Error(got, at, err)
	}
}
