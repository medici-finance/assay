package dispatch

import (
	"strings"
	"testing"
	"time"
)

func TestMintRefNeedsEntropy(t *testing.T) {
	if ref, err := MintRef("a/01", time.Now(), nil); ref != "" || err == nil || err.Error() != "no entropy source" {
		t.Errorf("%q, %v", ref, err)
	}
	if ref, err := MintRef("a/01", time.Now(), strings.NewReader("abc")); ref != "" || err == nil {
		t.Errorf("a short read: %q, %v", ref, err)
	}
	if ref, err := MintRef("a/01", time.Now(), strings.NewReader("abcdef")); err != nil || !ValidRef("a/01", ref) {
		t.Errorf("%q, %v", ref, err)
	}
}
