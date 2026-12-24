package main

import "testing"

func TestLockSession(t *testing.T) {
	for reason, want := range map[string]string{
		"held (session=s1)": "s1", "session=s1, by hand": "s1", `x "session=a.b-c"`: "a.b-c",
		"session=../x": "", "session s1": "", "session=": "", "": "", "mysession=s1": "",
	} {
		if got := lockSession(reason); got != want {
			t.Errorf("lockSession(%q) = %q, want %q", reason, got, want)
		}
	}
}

func TestNames(t *testing.T) {
	for name, plain := range map[string]bool{"a": true, "a.b_c-1": true, "": false, "-a": false, "a..b": false, "a/b": false, "a b": false, ".a": false} {
		if plainName(name) != plain {
			t.Errorf("plainName(%q) = %v", name, !plain)
		}
	}
	if !plainRef("feat/x") || plainRef("feat/../x") || plainRef("--upload-pack=x") {
		t.Error("plainRef")
	}
}

func TestHostOf(t *testing.T) {
	for origin, want := range map[string]string{
		"https://github.com/o/r.git": "github.com", "https://github.com:443/o/r": "github.com", "git@github.com:o/r": "github.com",
		"/srv/r.git": "", "file:///srv/r.git": "",
	} {
		if got, err := hostOf(origin); err != nil || got != want {
			t.Errorf("hostOf(%q) = %q, %v", origin, got, err)
		}
	}
	for _, origin := range []string{"https://github.com:8443/o/r", "http://github.com:80/o/r", "https://github.com:/o/r", "https://localhost/o/r"} {
		if got, err := hostOf(origin); err == nil {
			t.Errorf("hostOf(%q) = %q", origin, got)
		}
	}
}
