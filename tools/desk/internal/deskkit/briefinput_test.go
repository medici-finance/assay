package deskkit

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const briefInputRel = "docs/streams/s/brief-01-x.md"

// regression: evidence-verdict held state (an Evidence edit is not a brief: change)
func TestBriefDigestSkipsEvidence(t *testing.T) {
	base := "# B\n\n## Verify\n\n| # | Command |\n|---|---|\n| 1 | `go test` |\n\n## Evidence\n\n"
	a := BriefInputDigest([]byte(base))
	if b := BriefInputDigest([]byte(base + "**VERIFY: FAIL** — run 2\n")); a != b {
		t.Fatalf("an Evidence append changed the brief: digest (%s -> %s)", a, b)
	}
	edited := "# B\n\n## Verify\n\n| # | Command |\n|---|---|\n| 1 | `go vet` |\n\n## Evidence\n\n"
	if c := BriefInputDigest([]byte(edited)); a == c {
		t.Fatalf("a Verify-table edit left the brief: digest unchanged")
	}
}

func TestBriefKeyReplacesFileKey(t *testing.T) {
	in := map[string]string{
		"file:" + briefInputRel:             "x",
		InputKeyBriefPrefix + briefInputRel: "y",
		"file:pkg/a.go":                     "z",
		"tool":                              "v",
	}
	want := []string{InputKeyBriefPrefix + briefInputRel, "file:pkg/a.go", "tool"}
	if got := comparedInputKeys(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// Without the brief: sibling every key is compared.
	delete(in, InputKeyBriefPrefix+briefInputRel)
	if got := comparedInputKeys(in); len(got) != 3 {
		t.Fatalf("got %v, want all three keys", got)
	}
}

func TestBriefKeyNonBriefRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pkg", "a.md"), []byte("## Evidence\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rr := NewRootRevisionReader(root, "v")
	if _, ok := rr.Revision(InputKeyBriefPrefix + "pkg/a.md"); ok {
		t.Fatal("a brief: key naming a non-brief path read ok; want could-not-check")
	}
	in := map[string]string{"file:pkg/a.md": "x", InputKeyBriefPrefix + "pkg/a.md": "y"}
	if got := comparedInputKeys(in); len(got) != 2 {
		t.Fatalf("a non-brief brief: key dropped its file: sibling: %v", got)
	}
}

func TestBriefKeyReadsTree(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, filepath.FromSlash(briefInputRel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte("# B\n\n## Evidence\n\n**VERIFY: PASS**\n")
	if err := os.WriteFile(full, body, 0o644); err != nil {
		t.Fatal(err)
	}
	rr := NewRootRevisionReader(root, "v")
	got, ok := rr.Revision(InputKeyBriefPrefix + briefInputRel)
	if !ok || got != BriefInputDigest(body) {
		t.Fatalf("got %q ok=%v; want the Evidence-free digest", got, ok)
	}
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("elsewhere.md", full); err != nil {
		t.Fatal(err)
	}
	if _, ok := rr.Revision(InputKeyBriefPrefix + briefInputRel); ok {
		t.Fatal("a symlinked brief read ok; want could-not-check")
	}
}
