package deskkit

import "testing"

// regression: #9630
func TestRemoteUserHostChars(t *testing.T) {
	const path = "example-org/one.git"
	at := "@" + "github.com"
	encoded := "%5Bother.example%5D" + at + "/" + path
	user := "git" + "@"
	for raw, want := range map[string]string{
		"git" + at + ":" + path:               "github.com",
		"org-1_2.x" + at + ":" + path:         "github.com",
		user + "alias.example:" + path:        "alias.example",
		"ssh://" + "git" + at + "/" + path:    "github.com",
		"ssh://" + "git" + at + ":22/" + path: "github.com",
		"ssh://github.com/" + path:            "github.com",
		"https://one%2Ftwo" + at + "/" + path: "github.com",
		"[other.example]" + at + ":" + path:   "",
		"ssh://" + encoded:                    "",
		"git+ssh://" + "a%40" + encoded:       "",
		"ssh://" + "a:" + encoded:             "",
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
	} {
		if got := samePinLocation(local, pin); got != want {
			t.Errorf("samePinLocation(%q) = %v, want %v", local, got, want)
		}
	}
}
