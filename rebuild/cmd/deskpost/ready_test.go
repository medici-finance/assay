package main

import (
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

func TestColourOf(t *testing.T) {
	run := func(name, status, conclusion string) forge.CheckRun {
		return forge.CheckRun{Name: name, Status: status, Conclusion: conclusion}
	}
	ok := run("build", "completed", "success")
	for name, c := range map[string]struct {
		at   forge.ChecksAtHead
		want colour
	}{
		"nothing ran":               {forge.ChecksAtHead{}, empty},
		"only skipped":              {forge.ChecksAtHead{CheckRunsTotalCount: 1, CheckRuns: []forge.CheckRun{run("a", "completed", "skipped")}}, empty},
		"success":                   {forge.ChecksAtHead{CheckRunsTotalCount: 1, CheckRuns: []forge.CheckRun{ok}}, green},
		"not read in full":          {forge.ChecksAtHead{CheckRunsTotalCount: 2, CheckRuns: []forge.CheckRun{ok}}, pending},
		"still running":             {forge.ChecksAtHead{CheckRunsTotalCount: 1, CheckRuns: []forge.CheckRun{run("a", "in_progress", "")}}, pending},
		"unknown conclusion":        {forge.ChecksAtHead{CheckRunsTotalCount: 1, CheckRuns: []forge.CheckRun{run("a", "completed", "odd")}}, pending},
		"cancelled":                 {forge.ChecksAtHead{CheckRunsTotalCount: 1, CheckRuns: []forge.CheckRun{run("a", "completed", "cancelled")}}, red},
		"cancelled, then run again": {forge.ChecksAtHead{CheckRunsTotalCount: 2, CheckRuns: []forge.CheckRun{run("build", "completed", "cancelled"), ok}}, green},
		"failure beside success":    {forge.ChecksAtHead{CheckRunsTotalCount: 2, CheckRuns: []forge.CheckRun{ok, run("a", "completed", "timed_out")}}, red},
		"failed status":             {forge.ChecksAtHead{StatusTotalCount: 1, Statuses: []forge.StatusContext{{State: "error"}}}, red},
	} {
		if got := colourOf(&c.at); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestCheckInheritedNamesTheOldTypes(t *testing.T) {
	const path = "/repos/o/n/pulls/7"
	err := checkInherited(path, []byte(`{"number":"7"}`))
	const want = "cannot parse GET " + path + " response: json: cannot unmarshal string into Go struct field prInfo.number of type int"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
	if err := checkInherited("/repos/o/n/issues/7/labels", []byte(`"x"`)); err != nil {
		t.Errorf("a read of another kind is not checked here: %v", err)
	}
}
