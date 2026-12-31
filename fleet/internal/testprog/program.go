// Package testprog helps tests that write a program and start it, or need a database.
package testprog

import (
	"os"
	"syscall"
	"testing"
)

// Write writes a program that a test starts. No other goroutine can start a process meanwhile: that one would hold the file open for
// writing until its own program runs, and starting this one would fail with "text file busy".
func Write(path string, text []byte) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(path, text, 0o755)
}

// Database gives the address of the disposable PostgreSQL in FLEET_TEST_DSN. Without one the test is skipped, but in CI it fails: nobody would
// see there that it never ran.
func Database(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv("FLEET_TEST_DSN")
	if dsn == "" && os.Getenv("CI") != "" {
		t.Fatal("FLEET_TEST_DSN is not set")
	} else if dsn == "" {
		t.Skip("FLEET_TEST_DSN is not set: these tests need a disposable PostgreSQL")
	}
	return dsn
}
