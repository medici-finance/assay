package ownfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// allow replaces the access list of path with one entry.
func allow(t *testing.T, path string, sid *windows.SID, access windows.ACCESS_MASK) {
	t.Helper()
	list, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{AccessPermissions: access, AccessMode: windows.SET_ACCESS,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeValue: windows.TrusteeValueFromSID(sid)}}}, nil)
	if err == nil {
		err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestAccessLists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitlab-desk.token")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(path)
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	world, err := windows.StringToSid("S-1-1-0")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		sid             *windows.SID
		access          windows.ACCESS_MASK
		roster, custody string
		state           State
	}{
		{user.User.Sid, windows.GENERIC_ALL, "", "", Verified},
		{world, windows.GENERIC_READ, "", "read-capable Windows access", Refused},
		{world, windows.GENERIC_WRITE, "write-capable Windows access", "write-capable Windows access", Refused},
	} {
		allow(t, path, c.sid, c.access)
		for want, err := range map[string]error{"roster " + c.roster: CheckRoster(path, fi, "x"), "custody " + c.custody: OwnerOnly(path, fi)} {
			_, want, _ = strings.Cut(want, " ")
			if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
				t.Errorf("%s %#x: %v, want %q", c.sid, c.access, err, want)
			}
		}
		if v := Classify(path); v.State != c.state {
			t.Errorf("%s %#x: %v", c.sid, c.access, v)
		}
	}
}
