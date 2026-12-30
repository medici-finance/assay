### Changed
- A merge commit inside a delivery counts as nobody's work only when git makes the same files from its sides, in open and in landed changes alike. Each side also has to be on the default branch before, or be judged with the delivery. Every other merge inside a delivery is work of its author, on the files it wrote itself: one that settled a conflict, one with a change of its own, and one that cannot be made again. The merge commit that lands a delivery is taken to have written nothing, as before. A merge whose files cannot be read counts as one that touched every file.
- To see that, statusgen needs git 2.38 or newer and the whole history. With an older git or in a shallow clone every merge counts as work of its author.
### Fixed
- One merge of the default branch that wrote nothing and names no account no longer makes every yes to a changed check, every run and every review of its brief count for nothing.
- With `--forge`, statusgen fetches the commits of squashed pull requests that name no account from the origin, once. If the origin lacks one of them, it still fetches the others. No branch or tag moves.
