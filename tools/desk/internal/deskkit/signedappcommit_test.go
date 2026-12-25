package deskkit

import "testing"

// regression: #9738
func TestCarriesSignatureHeader(t *testing.T) {
	const head = "tree 0000\nauthor a <a@example.com> 0 +0000\ncommitter a <a@example.com> 0 +0000\n"
	for _, c := range []struct {
		name, raw string
		want      bool
	}{
		{"unsigned", head + "\nsubject\n", false},
		{"sha1 signature", head + "gpgsig -----BEGIN-----\n x\n\nsubject\n", true},
		{"sha256 signature", head + "gpgsig-sha256 -----BEGIN-----\n x\n\nsubject\n", true},
		{"quoted in the message", head + "\nsubject\n\ngpgsig -----BEGIN-----\n", false},
		{"signed tag merged in", head + "mergetag object 0000\n gpgsig -----BEGIN-----\n\nsubject\n", false},
	} {
		if got := carriesSignature(c.raw); got != c.want {
			t.Errorf("%s: carriesSignature = %v, want %v", c.name, got, c.want)
		}
	}
}
