### Fixed

- A fetch no longer loses branches when another git process packs refs in the same repository at that moment. `deskgit fetch` and the other desk tools that fetch, prune or delete a ref now take git's own `packed-refs.lock` and ref locks, remove all refs of one fetch in one rewrite, and keep a ref that changed in the meantime. If a lock stays held, the ref is left in place and the error names the lock file. Deleting a packed annotated tag also no longer leaves its peeled value behind for the tag before it. (#10457)
