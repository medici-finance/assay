### Fixed
- `statusgen` no longer reads a comment as a refusal of a brief because it holds a word such as "not" and the full id of a commit, as the notice does that `deskflip` posts when it cannot check the merge verdict. A line that names the brief, or a digest that is no known commit, still refuses.
