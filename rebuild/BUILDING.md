# Rules for builders

**Job.** Write a new, much smaller implementation of the assigned code. The old source at `1f11c00aa`
(`/home/user/base/src`) is the specification. Output, exit codes, files and forge requests must be byte-identical
except for what `ALLOWED.md` lists.

**Rewrite, do not transplant.** Understand what a file decides, then write that decision once, plainly.
Most of the old bulk is: the same step written per caller, one-line wrappers, options with one value, layers that
only forward, test hooks in production code, defensive branches that cannot be reached, and history told in comments.
Tables beat repeated branches when the branches differ only in data. Generics and small helpers beat copies.

**What may not go.**
- No safety check, refusal, limit, permission test, timeout or bound disappears. If you believe one is unreachable, say why in your report.
- No message text changes, not a comma.
- An old mistake is reproduced and gets one line in `ODDITIES.md`. Never quietly fixed.
- Order matters: which refusal wins when two apply, which request is sent first, what is written before a failure.

**What does not count as smaller.** Moving code into data files or generated code, packing statements onto one line,
unreadably long lines (keep under about 160 columns except a message string), new outside libraries. Only modules in the old `go.mod` files
may be used, and old in-repo packages may not be imported: the new module stands alone. An embedded text file the old
build also embeds may be embedded, byte for byte.

**Comments.** Only where a reader would otherwise be surprised: the reason for an odd rule, in a line or two.

**Checking.** Compare with `/home/user/assay-lab/tape compare -new YOURBIN /home/user/assay-lab/cases/<tool>`, and
also run old and new directly on inputs you make up from reading the source, especially refusals. Made-up inputs are for
finding bugs; report them separately from recorded runs. Never edit a recording, a mask or the lab to make a case pass.
Table tests go in `_test.go` files at the outside of a package; keep them few and fast.

**Off limits.** `/home/user/sealed` and anything in it. Do not open, list, decrypt or ask about it.

**Isolation.** Work only in your own worktree. Commit there with path-specific `git add`. Never push. Plain commit
messages, no attribution lines. The machine has 4 cores shared by several builders: build only the packages you need, and
never run `go build ./...` in the old tree (its binaries are already at `/home/user/base/bin`, and `/home/user/base/clock`
holds the same source with a settable clock for the comparer).

**Report.** Old production lines covered, new lines (`find ... ! -name '*_test.go' | xargs cat | wc -l`), what matches with counts, what does not,
what you could not check, every check you judged unreachable. State failures plainly; a wrong claim costs more than a gap.
