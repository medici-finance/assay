package deskkit

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// BranchFiles answers only for an ordinary file whose bytes its object id proves.
func TestBranchFilesOnlyWhatIsProven(t *testing.T) {
	blob := func(text string) string {
		sum := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(text), text)))
		return hex.EncodeToString(sum[:])
	}
	entry := func(mode int, oid, text string, more map[string]any) any {
		object := map[string]any{"__typename": "Blob", "isBinary": false, "isTruncated": false, "text": text}
		maps.Copy(object, more)
		return map[string]any{"mode": mode, "oid": oid, "object": object}
	}
	tree := map[string]any{
		"file":      entry(0o100644, blob("text\n"), "text\n", nil),
		"run":       entry(0o100755, blob("run\n"), "run\n", nil),
		"empty":     entry(0o100644, blob(""), "", nil),
		"link":      entry(0o120000, blob("file"), "file", nil),
		"other":     entry(0o100644, blob("text\n"), "other\n", nil),
		"binary":    entry(0o100644, blob("x"), "x", map[string]any{"isBinary": true}),
		"cut":       entry(0o100644, blob("x"), "x", map[string]any{"isTruncated": true}),
		"unsaid":    entry(0o100644, blob("x"), "x", map[string]any{"isBinary": nil}),
		"no text":   entry(0o100644, blob("x"), "x", map[string]any{"text": nil}),
		"directory": map[string]any{"mode": 0o40000, "oid": blob("x"), "object": map[string]any{"__typename": "Tree"}},
		"odd":       "not an entry",
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var in struct{ Variables map[string]any }
		_ = json.NewDecoder(r.Body).Decode(&in)
		commit := map[string]any{"__typename": "Commit"}
		for i := 0; in.Variables[fmt.Sprint("use", i)] == true; i++ {
			commit[fmt.Sprint("a", i)] = tree[in.Variables[fmt.Sprint("p", i)].(string)]
		}
		if in.Variables["rev"] != "refs/heads/main" {
			commit = nil
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{"object": commit}}})
	}))
	t.Cleanup(srv.Close)
	g := &GitHubForge{Token: "fixture", BaseURL: srv.URL}
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	paths := append(slices.Collect(maps.Keys(tree)), "absent", "file")
	for i := range branchFilesBatch {
		paths = append(paths, fmt.Sprint("absent", i))
	}
	got := BranchFiles(OutboundChecked(g, "worker"), repo, "main", paths)
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, []string{"empty", "file", "run"}) || requests != 2 {
		t.Errorf("%v in %d requests", keys, requests)
	}
	if f := got["file"]; f == nil || string(f.Content) != "text\n" || f.Kind != FileKindRegular || !f.Exists || f.SHA != blob("text\n") {
		t.Errorf("%+v", f)
	}
	if got := BranchFiles(g, repo, "gone", []string{"file"}); len(got) != 0 {
		t.Errorf("a branch that is not there: %v", got)
	}
	if got := BranchFiles(&GitLabForge{}, repo, "main", []string{"file"}); got != nil {
		t.Errorf("GitLab: %v", got)
	}
}
