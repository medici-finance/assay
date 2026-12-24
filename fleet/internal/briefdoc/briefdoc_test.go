package briefdoc

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"testing"
)

// declared.go is a copy of the repository's one reader of a brief's files list: fleet builds alone, so it cannot import it. Never edit
// the copy. When this fails, copy statusgen/briefdoc/declared.go here again.
func TestCopyIsCurrent(t *testing.T) {
	theirs, err := os.ReadFile("../../../statusgen/briefdoc/declared.go")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("not in a checkout of the whole repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	if ours, err := os.ReadFile("declared.go"); err != nil || !bytes.Equal(ours, theirs) {
		t.Errorf("declared.go differs from statusgen/briefdoc/declared.go (%v)", err)
	}
}
