package deskkit

import "os"

// TryAcquireAuditLock is ONE non-blocking attempt at the audit lock, for a writer that wants to
// know whether it has to queue before it starts waiting. ok=false means "someone else holds it" or
// "it could not be opened": it is never permission to proceed, and the caller goes on to
// AcquireAuditLock, which waits and reports either one. It does not look into who holds the lock.
// AcquireAuditLock with no wait does, and on macOS that starts lsof.
func TryAcquireAuditLock(dir string) (*AuditLock, bool) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false
	}
	return tryAcquireAuditLock(dir)
}
