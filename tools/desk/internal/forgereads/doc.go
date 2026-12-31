// Package forgereads is the desk tools' one shared read layer: an http.RoundTripper that sits
// under the GitHub client every desk command resolves (deskkit.ResolveForge), revalidates
// answers with their validators, joins identical reads of processes on one host, and keeps the
// answers on disk.
//
// It is a cache of SINGLE ANSWERS. It holds no rows, joins no pages and answers nothing the
// forge was not asked; a caller sees the response it would have had from the forge.
//
// WHEN AN ANSWER IS USED WITHOUT ASKING THE FORGE. Only in a process that opted in (Process.
// SetShared: read-only commands), and only when all of these hold:
//
//   - its fetch STARTED after this process started, by a clock all processes of the host share;
//   - this process has not had an answer to the same question yet: a second read is a decision
//     to look again, and goes to the forge;
//   - its fetch started after the last write this host sent to that repository finished;
//   - its fetch started after every answer this process already took that it could be read
//     against (the repository's listings and snapshots, and the same item's other reads). Without
//     this, a file list from before a push could be paired with a head sha from after it, which
//     reading one after the other can never do;
//   - it is no older than maxShareAge, which only a long-lived process can reach.
//
// Everything else goes to the forge, with If-None-Match when an entry has a validator of this very
// token: a 304 is
// the forge's own word, now, that the stored body is current. A process that did not opt in
// (every command that writes) always does that, so its checks before a write stay live.
//
// WHO SHARES. An entry is keyed by the ADMISSION it was read under (the App, the installation
// and the granted permissions, from the Identity the caller supplies), never by the token, so it
// survives a re-mint. A token whose admission is not known is its own admission.
//
// A VALIDATOR belongs to the token it was given to. GitHub answers 304 to that token only; to any
// other, of the same App too, it answers 200 and charges for it. So each is stored with a digest of
// its token and sent with no other. After a re-mint every first revalidation is therefore a full
// read. Joining does not depend on validators and goes on across a re-mint.
//
// FAILURES. A rate limit or an outage is recorded for a moment, so that processes waiting for the
// same answer get the same failure (status, body and reset time) instead of asking one by one.
// The same rule applies as for an answer: its attempt must have started after this process did,
// and a process that already had this failure and tries again goes to the forge. A failure is
// always handed on as that failure, never as an empty answer.
//
// WAITING. A waiter gives up at half the time its caller has left (or waitMax), then reads for
// itself with the other half.
//
// A missing, unreadable, corrupt, half-written or mislabelled file is a miss. No state directory,
// no lock or no host clock means the plain transport.
package forgereads
