package ownfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCustodyACL(t *testing.T) {
	with := func(e ...ace) acl { return acl{owner: "me", user: "me", trusted: []string{"system"}, entries: e} }
	for name, c := range map[string]struct {
		l     acl
		want  string
		state State
	}{
		"mine alone":        {with(ace{sid: "me", read: true, write: true}), "", Verified},
		"system":            {with(ace{sid: "system", read: true, write: true}), "", Verified},
		"no owner":          {acl{user: "me"}, "cannot determine the Windows owner", Inconclusive},
		"no user":           {acl{owner: "me"}, "cannot determine the invoking Windows user", Inconclusive},
		"somebody else's":   {acl{owner: "x", user: "me"}, "is owned by Windows SID x", Refused},
		"others read":       {with(ace{sid: "x", read: true}), "read-capable Windows access to SID x", Refused},
		"others write":      {with(ace{sid: "x", write: true, inherited: true}), "SID x (inherited from a parent folder)", Refused},
		"denied":            {with(ace{sid: "x", read: true, kind: aceDeny}), "", Verified},
		"for children":      {with(ace{sid: "x", read: true, inheritOnly: true}), "", Verified},
		"unknown entry":     {with(ace{kind: aceUnsupported}), "entry (#0)", Inconclusive},
		"unknown and a bad": {with(ace{kind: aceUnsupported}, ace{sid: "x", read: true}), "read-capable", Refused},
	} {
		v := c.l.classify("f")
		if v.State != c.state || (v.Err == nil) != (c.want == "") || v.Err != nil && !strings.Contains(v.Err.Error(), c.want) {
			t.Errorf("%s: %v, %v", name, v.State, v.Err)
		}
	}
	if s := State(9).String(); s != "CustodyState(9)" {
		t.Error(s)
	}
}

func TestClassify(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix modes")
	}
	dir := t.TempDir()
	file := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good, open, link := file("good", 0o600), file("open", 0o644), filepath.Join(dir, "link")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]State{good: Verified, open: Refused, link: Refused, dir: Refused, filepath.Join(dir, "none"): Inconclusive} {
		if v := Classify(path); v.State != want || (v.Err == nil) != (want == Verified) {
			t.Errorf("%s: %v, %v", path, v.State, v.Err)
		}
	}
}

func TestCheckRoster(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix modes")
	}
	path := filepath.Join(t.TempDir(), "roster")
	for mode, want := range map[os.FileMode]string{0o600: "", 0o644: "", 0o620: "group- or world-writable (mode 0620)", 0o602: "chmod 0600"} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(path, mode)
		fi, _ := os.Stat(path)
		if err := CheckRoster(path, fi, "x"); (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%o: %v", mode, err)
		}
	}
	if os.Getuid() == 0 {
		_ = os.Chmod(path, 0o600)
		if err := os.Chown(path, 12345, -1); err != nil {
			t.Skip(err)
		}
		fi, _ := os.Stat(path)
		if err := CheckRoster(path, fi, "x"); err == nil || !strings.Contains(err.Error(), "is owned by uid 12345, not by the invoking user") {
			t.Error(err)
		}
	}
}
