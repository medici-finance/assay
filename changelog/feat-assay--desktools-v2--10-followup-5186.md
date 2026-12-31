### Fixed
- On a target that is not known-private, the outbound check of a push reads the paths and lines that every new commit adds, and not only the net diff. A text that a later commit removes again is refused, and the refusal names the commit; such a branch is replaced by a new one without that commit. Commits merged in from the default branch are not read.
