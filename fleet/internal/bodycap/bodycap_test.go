package bodycap

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadForgeBodyUpTo(t *testing.T) {
	if b, err := ReadForgeBodyUpTo(strings.NewReader("[1]"), "x", 3); err != nil || string(b) != "[1]" {
		t.Errorf("at the limit: %q, %v", b, err)
	}
	if b, err := ReadForgeBodyUpTo(strings.NewReader("[1] "), "x", 3); err == nil || b != nil {
		t.Errorf("over the limit: %q, %v; want a refusal and no bytes", b, err)
	}
	broken := errors.New("broken")
	if b, err := ReadForgeBodyUpTo(io.MultiReader(strings.NewReader("ab"), iotest.ErrReader(broken)), "x", 3); !errors.Is(err, broken) || string(b) != "ab" {
		t.Errorf("cut off: %q, %v", b, err)
	}
}
