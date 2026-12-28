package control

import (
	"io/fs"
	"os"
	"testing"
)

// The project of SETUP.md for a first run: both of its briefs are taken in and can start.
func TestTrialProjectStarts(t *testing.T) {
	r := newRig(t)
	c, done := r.controller(t)
	defer done()
	set(t, c, "approve", 0, 100000)
	files := map[string]string{}
	root := os.DirFS("../../deploy/test/trial")
	if err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(root, p)
		files[p] = string(b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r.stream(t, files)
	on(t, c, "on")
	r.read(t)
	if got := r.jobs(t); got != "trial/01 queued, trial/02 queued" {
		t.Error(got)
	}
	if n := r.count(t, `SELECT count(*) FROM jobs WHERE brief='' OR jsonb_array_length(checks)<>1`); n != 0 {
		t.Errorf("%d jobs without their text or check", n)
	}
}
