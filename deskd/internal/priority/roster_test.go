package priority

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRosterAccountPins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "roster.env")
	if err := os.Chmod(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("ASSAY_BLESS_LOGIN=owner:123\n"+contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("export ASSAY_TRUSTED_LOGINS=\"@Robin:224, taylor\"\n")
	r, err := ReadRoster(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		id   int64
		want bool
	}{
		{"Robin", 224, true}, {"robin", 225, false},
		{"owner", 123, true}, {"owner", 224, false},
		{"taylor", 225, true}, {"taylor", 0, false}, {"unknown", 224, false},
	} {
		if r.Verified(tc.name, tc.id) != tc.want {
			t.Errorf("Verified(%q, %d) want %t", tc.name, tc.id, tc.want)
		}
	}
	for _, invalid := range []string{"robin:", "robin:0", "robin:1,Robin:2", "owner:124"} {
		write("ASSAY_TRUSTED_LOGINS=" + invalid + "\n")
		if _, err := ReadRoster(path); err == nil {
			t.Errorf("accepted invalid pin %q", invalid)
		}
	}
	write("ASSAY_TRUSTED_LOGINS=robin\nASSAY_TRUSTED_LOGINS=\n")
	r, err = ReadRoster(path)
	if err != nil || r.Verified("robin", 224) {
		t.Fatal("cleared trust list retained a login", err)
	}
}
