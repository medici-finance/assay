package deskkit

import "testing"

// regression: #9630
func TestRemoteUserHostChars(t *testing.T) {
	const path = "example-org/one.git"
	at := "@" + "github.com"
	encoded := "%5Bother.example%5D" + at + "/" + path
	user := "git" + "@"
	for raw, want := range map[string]string{
		"git" + at + ":" + path:                   "github.com",
		"org-1_2.x" + at + ":" + path:             "github.com",
		user + "alias.example:" + path:            "alias.example",
		"ssh://" + "git" + at + "/" + path:        "github.com",
		"ssh://" + "git" + at + ":22/" + path:     "github.com",
		"ssh://github.com/" + path:                "github.com",
		"https://one%2Ftwo" + at + "/" + path:     "github.com",
		"[other.example]" + at + ":" + path:       "",
		"ssh://" + encoded:                        "",
		"git+ssh://" + "a%40" + encoded:           "",
		"ssh://" + "a:" + encoded:                 "",
		"HTTPS://one%2Ftwo" + at + "/" + path:     "github.com",
		"SSH://" + "git" + at + "/" + path:        "github.com",
		"SSH://" + encoded:                        "",
		user + "one" + at + ":" + path:            "",
		"ssh://" + user + "one" + at + "/" + path: "",
	} {
		if got, err := HostOfRemote(raw); got != want || (err == nil) != (want != "") {
			t.Errorf("HostOfRemote(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	const pin = "https://github.com/" + path
	for local, want := range map[string]bool{
		"git" + at + ":" + path:             true,
		user + "alias.example:" + path:      true,
		"[other.example]" + at + ":" + path: false,
		"ssh://" + encoded:                  false,
		"ssh://github.com/" + path:          true,
		user + "[alias.example]:" + path:    false,
	} {
		if got := samePinLocation(local, pin); got != want {
			t.Errorf("samePinLocation(%q) = %v, want %v", local, got, want)
		}
	}
}

// regression: #9630
func TestRemotePathChars(t *testing.T) {
	const path = "example-org/one"
	at := "git" + "@" + "github.com"
	for _, prefix := range []string{"ssh://" + at + "/", at + ":"} {
		for _, suffix := range []string{"?x", "#x", "%20x", "@x", "[x", "]x", `\x`, "?@" + "[other.example]/x",
			"#@" + "[other.example]/x", "?%40%5Bother.example%5D/x"} {
			raw := prefix + path + suffix
			if got, err := HostOfRemote(raw); err == nil {
				t.Errorf("HostOfRemote(%q) = %q; want a refusal", raw, got)
			}
			if _, _, _, ok := remoteLocation(raw); ok {
				t.Errorf("remoteLocation(%q) was read; want a refusal", raw)
			}
		}
	}
	for _, raw := range []string{"https://github.com/" + path + "?x", "file:///srv/a%20b/one.git", "/srv/a@b/one.git"} {
		if _, _, _, ok := remoteLocation(raw); !ok {
			t.Errorf("remoteLocation(%q) was refused", raw)
		}
	}
}
