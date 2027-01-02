package deskkit

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// One attempt: it takes a free lock, says no at once to a held one, and never says yes to a lock
// it could not open.
func TestTryAcquireAuditLock(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state") // created on first use, like AcquireAuditLock's
	l, ok := TryAcquireAuditLock(dir)
	if !ok {
		t.Fatal("a free audit lock was not taken")
	}
	if _, ok := TryAcquireAuditLock(dir); ok {
		t.Fatal("a held audit lock was taken")
	}
	l.Release()
	l, err := AcquireAuditLock(dir, time.Second)
	if err != nil {
		t.Fatalf("the lock was not released: %v", err)
	}
	l.Release()

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := TryAcquireAuditLock(file); ok {
		t.Fatal("a lock that cannot be opened was reported as taken")
	}
}
