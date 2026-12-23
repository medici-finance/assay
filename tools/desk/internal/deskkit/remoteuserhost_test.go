package deskkit

import "testing"

// regression: #9630
func TestRemoteUserHostChars(t *testing.T) {
	const path = "example-org/one.git"
	for raw, want := range map[string]string{
		"git@github.com:" + path:                               "github.com",
		"org-1_2.x@github.com:" + path:                         "github.com",
		"git@work-alias:" + path:                               "work-alias",
		"ssh://git@github.com/" + path:                         "github.com",
		"ssh://git@github.com:22/" + path:                      "github.com",
		"ssh://github.com/" + path:                             "github.com",
		"https://one:t%2Fwo@github.com/" + path:                "github.com",
		"[other.example]@github.com:" + path:                   "",
		"ssh://%5Bother.example%5D@github.com/" + path:         "",
		"git+ssh://a%40%5Bother.example%5D@github.com/" + path: "",
		"ssh://a:%5Bother.example%5D@github.com/" + path:       "",
	} {
		if got, err := HostOfRemote(raw); got != want || (err == nil) != (want != "") {
			t.Errorf("HostOfRemote(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	const pin = "https://github.com/" + path
	for local, want := range map[string]bool{
		"git@github.com:" + path:                       true,
		"git@work-alias:" + path:                       true,
		"[other.example]@github.com:" + path:           false,
		"ssh://%5Bother.example%5D@github.com/" + path: false,
	} {
		if got := samePinLocation(local, pin); got != want {
			t.Errorf("samePinLocation(%q) = %v, want %v", local, got, want)
		}
	}
}
