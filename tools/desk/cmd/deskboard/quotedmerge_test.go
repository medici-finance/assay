package main

import (
	"strings"
	"testing"
)

// regression: #9665
func TestDriftCommandsQuoted(t *testing.T) {
	for _, dir := range []string{"/w/a b", "/w/a;b"} {
		same := func(i, p string) bool { return i == p }
		behind := driftDetail(driftSides{
			kind: "releaseTag", artifact: "desk-tools", installed: "v1.0.2", worktree: "v1.0.1",
			origin: "v1.0.2", originFound: true, top: dir, pinFile: dir + "/.assay-versions", same: same,
		})
		if want := "`git -C '" + dir + "' merge refs/remotes/origin/main`"; !strings.Contains(behind, want) {
			t.Errorf("merge command lacks %q: %s", want, behind)
		}
		ahead := driftDetail(driftSides{
			kind: "releaseTag", artifact: "desk-tools", installed: "v1.0.2", worktree: "v1.0.1",
			origin: "v1.0.1", originFound: true, top: dir, pinFile: dir + "/.assay-versions", same: same,
		})
		if want := "upgrade-assay --root '" + dir + "' --to v1.0.2"; !strings.Contains(ahead, want) {
			t.Errorf("re-pin command lacks %q: %s", want, ahead)
		}
	}
}
