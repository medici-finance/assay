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
//   - its fetch started after the END of every answer this process held, when it began this read,
//     that it could be read against: the repository's listings and snapshots, the same item's other
//     reads, and for the checks of a commit every change read before them. The forge can have looked at
//     any moment until an answer was all here, so an answer fetched while a snapshot was under way
//     can be older than that snapshot: a file list from before a push would be paired with the head
//     from after it, which reading one after the other can never do. An answer is whatever the
//     forge said, a 404 and a snapshot with an error for one item included. Two issues or changes
//     are not held to each other. Content named by full commit or object ids is held to none of
//     this, because it is the same whenever it is read;
//   - it is no older than maxShareAge, which only a long-lived process can reach.
//
// Everything else goes to the forge, with If-None-Match when an entry has a validator of this very
// token: a 304 is the forge's own word, now, that the stored body is current. It does not cover the
// Link header: GitHub's validator is about the rows of a page, and its 304 carries no Link. The
// stored one can miss a page added since, or name a last page that is not the last any more, so a
// reader goes on after a full page whatever Link says. A process that did not opt in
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
// FAILURES. A rate limit or an outage is recorded for the processes waiting for that very answer,
// so that they get the same failure (status, body and reset time) instead of asking one by one.
// Its attempt must have started after this process did and have ended after this read began, and a
// process that already had this failure and tries again goes to the forge. Nothing else is held to
// it: a read of anything else, or one that begins after it was over, asks the forge, so no command
// fails a read that the forge would have answered because another read was limited. A failure is
// always handed on as that failure, never as an empty answer.
//
// WAITING. A waiter gives up at half the time its caller has left (or waitMax), then reads for
// itself with the other half. The one it waited for may be stuck and hold more, so a process that
// gave up once takes and waits for nothing after that: it reads for itself to its end.
//
// WHAT STAYS ON DISK. Answers with a validator until they were not used for keepValidated,
// everything else for keepPlain. Prune looks through the whole root, so the answers about a
// repository nobody reads any more go too, with the next command that reads anything. It looks at
// most once in pruneEvery, so a file can stay that much longer.
//
// A missing, unreadable, corrupt, half-written or mislabelled file is a miss. No state directory,
// no lock or no host clock means the plain transport.
package forgereads
