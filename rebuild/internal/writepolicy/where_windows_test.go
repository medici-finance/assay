package writepolicy

import "testing"

func TestUnder(t *testing.T) {
	for _, c := range []struct {
		dir, name string
		want      bool
	}{
		{`C:\Shared`, `c:\SHARED\log`, true},
		{`C:\Shared`, `\\?\C:\Shared\log`, true},
		{`\\?\C:\Shared`, `C:\shared`, true},
		{`C:\Shared`, `C:\SharedCopy\log`, false},
		{`\\server\share\folder`, `\\?\UNC\SERVER\Share\Folder\log`, true},
		{`\\server\share`, `\\server\other\file`, false},
		{`C:\`, `C:\Shared\file`, true},
	} {
		if got := under(c.name, c.dir); got != c.want {
			t.Errorf("%s under %s: %v", c.name, c.dir, got)
		}
	}
}
