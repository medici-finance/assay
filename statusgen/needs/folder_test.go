package needs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"ASSAY_INPUT_A": true, "ASSAY_INPUT_FIXTURE_DIR": true, "ASSAY_INPUT_" + strings.Repeat("A", 32): true,
		"ASSAY_INPUT_" + strings.Repeat("A", 33): false, "ASSAY_INPUT_": false, "ASSAY_INPUT_a": false, "ASSAY_INPUT_1": false,
		"ASSAY_INPUT_MY_TOKEN": false, "ASSAY_INPUT_SECRETS": false, "ASSAY_INPUT_SIGNING_KEY": false, "ASSAY_INPUT_PASSWORD_DIR": false,
		"ASSAY_INPUT": false, "MY_ASSAY_INPUT_A": false,
	} {
		if got := Refused(name) == ""; got != ok {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A name that some program of this repository read by itself would steer it, and no check may do that.
// The tool names them only to refuse, to list and to pass them on.
func TestNoProgramReadsAFolderName(t *testing.T) {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skip("not in a clone: ", err)
	}
	root := strings.TrimSpace(string(top))
	ls := exec.Command("git", "ls-files", "-z", "*.go", "*.sh")
	ls.Dir = root
	list, err := ls.Output()
	if err != nil {
		t.Fatal(err)
	}
	ours := map[string]bool{"statusgen/needs/needs.go": true, "statusgen/cli/flags.go": true}
	seen := 0
	for _, p := range strings.Split(strings.Trim(string(list), "\x00"), "\x00") {
		// The tool that this one replaces has a test of its own for it.
		if ours[p] || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "/testdata/") || filepath.Dir(p) == "statusgen" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			t.Error(err)
			continue
		}
		if seen++; strings.Contains(string(b), "ASSAY_"+"INPUT") {
			t.Errorf("%s names one", p)
		}
	}
	if seen < 100 {
		t.Errorf("only %d files were read", seen)
	}
}
