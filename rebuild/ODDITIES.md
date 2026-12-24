# Old behaviour that looks like a mistake, reproduced as is

One line each: tool, input, what it does, where in the old source.

- `statusgen --lint`: outcome logs are not matched to a brief whose number ends in a letter (`22a`). `awaiting_bucket.go`.
- `statusgen --lint`: a renamed stream README never finds its old stamps, since `git diff -M` is asked about the new path alone; every stamp in it reads as gained. `humanstamp.go` `detectRename`.
- `statusgen --lint --diff-base`: every notice keeps the `NOTICE:` lead it was read back with, so it prints `NOTICE: NOTICE:`. `difflint.go` `emitDiffLintResult`.
- `statusgen --lint --json`: a refused configuration prints the plain `LINT: REFUSED` line, not JSON. `main.go`.
