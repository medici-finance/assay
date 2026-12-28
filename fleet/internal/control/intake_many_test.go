package control

import (
	"fmt"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// One pass takes in every brief that can start, but none that an open pull request names, however many it names.
func TestOnePassTakesAllButWhatIsInAPullRequest(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	defer done()
	set(t, c, "auto", 0, 100000)
	m := map[string]testBrief{}
	for i := 1; i <= 60; i++ {
		m[fmt.Sprintf("%02d", i)] = testBrief{status: "todo"}
	}
	r.board(t, "active", m)
	r.forge.open = []forge.PR{{Number: 12, Body: "Work.\n\nBrief: s/01\nBrief: s/02"}, {Number: 13, Body: "Brief: s/03"}}
	on(t, c, "on")
	r.read(t)
	if n := r.count(t, `SELECT count(*) FROM jobs`); n != 57 {
		t.Errorf("%d jobs", n)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE key IN ('s/01','s/02','s/03')`); n != 0 {
		t.Errorf("%d of the briefs in pull requests became jobs", n)
	}
}
