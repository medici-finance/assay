### Fixed
- `cellctl` scratch: the files of a desk that was killed, ran out of memory, lost power or filled the disk are now reclaimed 24 hours after a later window, sweep or restart check has proved that every process of that desk is gone; before, they stayed for ever. Files outside any repository and files a repository ignores go too, and are counted in the report. A Git repository among them goes only when it is clean, every commit and annotated tag in it is recorded to have come from or gone to a server, and its `.git` directory holds nothing unknown. An operation that was cut short, a worktree below `.git` or a lock of a killed Git keeps it, and the report names it.
- Some clones are kept for good although they may hold nothing unsaved, and are named in the report: bare and mirror clones; clones whose annotated tags were repacked by `git gc` or overwritten in `FETCH_HEAD` by a later `git fetch`; clones fetched with an earlier `deskgit`; almost all clones of a desk that an earlier `cellctl` started; repositories without a server. `cellctl scratch <cell> sweep --ask-servers` clears those that a server still has.
- `cellctl scratch sweep`: one entry that cannot be inspected, such as a directory with mode 0000, no longer stops every other task from being reclaimed. The report lists it (`unread`), because it may hide a repository that uses another task's entries. Inside a task that may be reclaimed the sweep opens the directory and removes it.

- `cellctl scratch sweep` no longer deletes files on a file system that is mounted inside a task, such as a disk image or a bind mount. The entry that holds it stays and is named until it is unmounted. This holds for finished and handed-off tasks and for build output too.
- `cellctl` scratch: a rule in the user's or the desk's Git configuration that sends a server's address to a local repository is now seen wherever Git would read it, `GIT_CONFIG_GLOBAL` included, and no push recorded under that address counts as saved.
- `cellctl scratch sweep`: an entry that a repository which stays still uses, for instance as its object store through `objects/info/alternates` or a link, now stays with it and is named, also across tasks and across the cells of one cells root.

### Changed
- `cellctl scratch sweep`: a task without a receipt now reports which state it is in (inside its wait, desk not proved ended and why, processes not proved gone, or already emptied) instead of `pending evidence handoff` for all of them.
- `deskgit fetch` and `deskgit push` note what the server sent or accepted, and its address without credentials, in `.git/assay-fetched`, so the scratch sweep can tell it from commits made in that clone.
- `cellctl` scratch: a finished task that was not recorded as cleaned up is kept while a live process still carries its id or uses its files.

### Added
- `cellctl scratch <cell> sweep --ask-servers`: a person can have the sweep ask each kept clone's own server, read-only, which branches, tags and pull or merge request heads it has. A dry run unless `--apply` is given. The periodic sweep never uses the network.
