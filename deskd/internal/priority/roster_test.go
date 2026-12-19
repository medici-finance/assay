package priority

import (
	"os"
	"path/filepath"
	"slices"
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

func TestRosterAssignments(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "roster.env")
	read := func(value string) (Roster, error) {
		t.Helper()
		data := "ASSAY_BLESS_LOGIN='owner:123' # primary account\r\n" +
			"export ASSAY_TRUSTED_LOGINS=" + value + "\n" +
			"ASSAY_TRUSTED_BOT_SLUGS=github:reader:456\t# automation only\n"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return ReadRoster(path)
	}
	for _, value := range []string{
		`"Robin:224 taylor" # team members`,
		`'Robin:224,taylor'  # team's accounts`,
		"Robin:224;taylor\t# team members",
	} {
		r, err := read(value)
		if err != nil {
			t.Fatalf("read %q: %v", value, err)
		}
		if !r.Verified("owner", 123) || !r.Verified("robin", 224) || r.Verified("robin", 225) || !r.Verified("taylor", 91) {
			t.Errorf("incorrect membership for %q", value)
		}
		if r.Human("team") || r.Verified("members", 91) || r.Human("accounts") || len(r.Apps) != 1 || r.Apps[0] != "reader" {
			t.Errorf("unexpected roster for %q: %v, %v", value, r.Trusted, r.Apps)
		}
	}
	r, err := read(" # no additional people")
	if err != nil || !slices.Equal(r.Trusted, []string{"owner", "reader[bot]", "app/reader"}) {
		t.Fatalf("empty list: %v, %v", r.Trusted, err)
	}
	for _, value := range []string{`"robin taylor`, `'robin' taylor`, `"robin # taylor"`, "robin#taylor", "robin' taylor"} {
		if _, err := read(value); err == nil {
			t.Errorf("accepted ambiguous assignment %q", value)
		}
	}
}
