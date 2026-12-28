package gitx

import (
	"path/filepath"
	"slices"
	"strings"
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

// A brief or board that is a link, a program or a folder is not read: what it points at was chosen by whoever made the link.
func TestFileIsNeverReadThroughALink(t *testing.T) {
	ctx := t.Context()
	r, err := Init(ctx, filepath.Join(t.TempDir(), "r.git"))
	if err != nil {
		t.Fatal(err)
	}
	blob, err := r.feed(ctx, nil, "text", "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := r.feed(ctx, nil, "100644 blob "+blob+"\tplain\n120000 blob "+blob+"\tlink\n100755 blob "+blob+"\tprogram\n", "mktree")
	if err != nil {
		t.Fatal(err)
	}
	sha, err := r.commitTree(ctx, tree, nil, "t", "t@localhost", "m", time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"plain": "text", "link": "", "program": "", "absent": ""} {
		if got, ok, err := r.File(ctx, sha, path); got != want || ok != (want != "") || err != nil {
			t.Errorf("%s: %q %v %v", path, got, ok, err)
		}
	}
}

// A renamed file is shown under both names, however alike the two are, and a name outside ASCII as it is: what a change removes or
// touches is judged by these paths.
func TestChangedShowsEveryPathAsItIs(t *testing.T) {
	ctx := t.Context()
	r, err := Init(ctx, filepath.Join(t.TempDir(), "r.git"))
	if err != nil {
		t.Fatal(err)
	}
	commit := func(files ...string) string {
		var list strings.Builder
		for i := 0; i < len(files); i += 2 {
			blob, err := r.feed(ctx, nil, strings.Repeat(files[i+1]+"\n", 30), "hash-object", "-w", "--stdin")
			if err != nil {
				t.Fatal(err)
			}
			list.WriteString("100644 blob " + blob + "\t" + files[i] + "\x00")
		}
		tree, err := r.feed(ctx, nil, list.String(), "mktree", "-z")
		if err != nil {
			t.Fatal(err)
		}
		sha, err := r.commitTree(ctx, tree, nil, "t", "t@localhost", "m", time.Unix(1700000000, 0))
		if err != nil {
			t.Fatal(err)
		}
		return sha
	}
	from := commit("guard.yml", "guard", "prüfung", "a")
	to := commit("notes.md", "guard", "prüfung", "b")
	if got, err := r.Changed(ctx, from, to); err != nil || !slices.Equal(got, []string{"guard.yml", "notes.md", "prüfung"}) {
		t.Errorf("changed: %q %v", got, err)
	}
	if got, err := r.Existing(ctx, from, []string{"guard.yml", "notes.md", "prüfung"}); err != nil || !slices.Equal(got, []string{"guard.yml", "prüfung"}) {
		t.Errorf("there before: %q %v", got, err)
	}
}
