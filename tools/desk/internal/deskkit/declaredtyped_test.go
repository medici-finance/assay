package deskkit

import (
	"slices"
	"testing"
)

func TestTypedFilesList(t *testing.T) {
	for _, c := range []struct {
		name, front string
		want        []string
		bad         bool
	}{
		{name: "block list", front: "files:\n  - a/b.go\n  - ../sibling/c.go\n", want: []string{"a/b.go", "../sibling/c.go"}},
		{name: "inline list", front: "files: [a/b.go, dir/, ../sibling/dir/]\n", want: []string{"a/b.go", "dir", "../sibling/dir"}},
		{name: "empty", front: "files: []\n", bad: true},
		{name: "leaves the repository", front: "files: [../../etc/x]\n", bad: true},
		{name: "absolute", front: "files: [/etc/x]\n", bad: true},
		{name: "not a list", front: "files: {a: b}\n", bad: true},
	} {
		got, err := BriefDeclaredFiles("---\nbrief: a:b:c:01\n" + c.front + "---\n\n# One\n\nfiles:\n- `other.go`\n")
		if (err != nil) != c.bad || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, %v", c.name, got, err)
		}
	}
}
