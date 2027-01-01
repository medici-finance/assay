package evaluation

import (
	"crypto/sha256"
	"encoding/hex"

	pathpkg "path"
)

// ReadSetDir is the directory under a stream (`docs/streams/<stream>/`) that
// holds its read-set files, each named by the sha256 of its content.
const ReadSetDir = "reads"

// ReadSetStateDir is where the recorder writes a run's read-set files: a
// directory under the running worktree's own git dir, named by `git rev-parse
// --git-path`, never the worktree itself. A dispatched verifier's home refuses
// any untracked worktree file in its attested source closure, so a file the
// run wrote beside the brief would deadlock its own Evidence. The landing
// copies each file the Evidence names into the brief's ReadSetDir in the same
// commit as its row; the digest, and so the binding, is unchanged.
const ReadSetStateDir = "assay-read-sets"

// ReadSetDigest is the file name of a read set's content.
func ReadSetDigest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// ReadSetPath is the repository path of a stream's read-set file.
func ReadSetPath(streamDir, digest string) string {
	return pathpkg.Join(streamDir, ReadSetDir, digest)
}
