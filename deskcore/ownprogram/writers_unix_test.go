//go:build !windows

package ownprogram

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInRefusesWhatOthersCanChange(t *testing.T) {
	for name, tc := range map[string]struct {
		folder, file os.FileMode
		gid          int
		link         string // where the helper really is
		ok           bool
	}{
		"only the owner writes":              {folder: 0o755, file: 0o755, ok: true},
		"nobody writes":                      {folder: 0o555, file: 0o555, ok: true},
		"everybody writes the folder":        {folder: 0o757, file: 0o755},
		"everybody adds, only owners delete": {folder: 0o777 | os.ModeSticky, file: 0o755},
		"everybody writes the file":          {folder: 0o755, file: 0o757},
		"a group writes the folder":          {folder: 0o775, file: 0o755, gid: 54321},
		"a group writes the file":            {folder: 0o755, file: 0o775, gid: 54321},
		"root's group writes both":           {folder: 0o775, file: 0o775, ok: true},
		"a link within the folder":           {folder: 0o755, file: 0o755, link: "in", ok: true},
		"a link out of the folder":           {folder: 0o755, file: 0o755, link: "out"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			home := map[string]string{"in": dir, "out": t.TempDir()}[tc.link]
			p := filepath.Join(dir, "helper")
			file := p
			if home != "" {
				file = filepath.Join(home, "helper-1.2")
				if err := os.Symlink(file, p); err != nil {
					t.Fatal(err)
				}
			}
			ownFile(t, filepath.Dir(file), filepath.Base(file), "x", 0o755)
			for path, mode := range map[string]os.FileMode{file: tc.file, dir: tc.folder} {
				if err := os.Chown(path, -1, tc.gid); err != nil {
					t.Skip("only root can give a file to another group: ", err)
				}
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
			}
			got, err := In(dir, "helper", "linux")
			if (err == nil) != tc.ok || tc.ok && got != p {
				t.Errorf("%q, %v", got, err)
			}
		})
	}
}

func TestOwnGroup(t *testing.T) {
	const passwd = "root:x:0:0:root:/root:/bin/sh\nann:x:1000:1000::/srv/ann:/bin/sh\nbob:x:1001:1002::/srv/bob:/bin/sh\n" +
		"cat:x:1003:1002::/srv/cat:/bin/sh\ndan:x:1004:1004::/srv/dan:/bin/sh\n"
	const group = "root:x:0:\nadmin:*:80:root\nann:x:1000:\nteam:x:1002:\ndan:x:1004:dan,bob\nstaff:x:50:ann\n"
	for _, tc := range []struct {
		uid, gid uint32
		os       string
		want     bool
	}{
		{1000, 0, "linux", true}, {1000, 80, "darwin", true}, {1000, 80, "linux", false},
		{1000, 1000, "linux", true}, {1001, 1000, "linux", false}, {1001, 1002, "linux", false},
		{1004, 1004, "linux", false}, {1000, 50, "linux", false}, {1000, 4000, "linux", false},
	} {
		if got := ownGroup(tc.uid, tc.gid, tc.os, passwd, group); got != tc.want {
			t.Errorf("user %d, group %d on %s: %v", tc.uid, tc.gid, tc.os, got)
		}
	}
}

// A helper in the first folder that must not be used is refused, not replaced by an older one.
func TestAnUnsafeHelperIsNotPassedOver(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	ownFile(t, second, "helper", "x", 0o755)
	if err := os.Chmod(ownFile(t, first, "helper", "x", 0o755), 0o757); err != nil {
		t.Fatal(err)
	}
	for _, search := range []bool{false, true} {
		if p, err := find("helper", []string{first, second}, search); err == nil {
			t.Errorf("took %s", p)
		}
	}
}
