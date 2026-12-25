package token

import (
	"strings"
	"testing"
)

func TestAnAnswerOverTheLimitIsRefused(t *testing.T) {
	for size, ok := range map[int]bool{7: true, 8: true, 9: false} {
		raw, err := readCapped(strings.NewReader(strings.Repeat("x", size)), 8)
		if (err == nil) != ok || ok && len(raw) != size {
			t.Errorf("%d bytes with a limit of 8: %d read, %v", size, len(raw), err)
		}
	}
}
