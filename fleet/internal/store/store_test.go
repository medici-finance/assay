package store

import (
	"strings"
	"testing"
)

// The database address holds a password, so an error must not repeat it.
func TestBadAddressIsNotRepeated(t *testing.T) {
	for _, dsn := range []string{"postgres://fleet:hunter2@db:notaport/x", "host=db password=hunter2 port=notaport"} {
		if _, err := Connect(t.Context(), dsn); err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "notaport") {
			t.Errorf("got %v", err)
		}
	}
}
