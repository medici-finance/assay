- **A list of GitLab merge requests that moved is not taken for the whole.** A merge request that is updated
  while the list is read jumps to a page that was read before, and was missed without a word. The list is now
  called incomplete, and the read of one branch fails and can be repeated.
- **The files of a merged change are read once** when a desk decides whether an issue is still open for work.
- **`cellctl up --help` and the guide say how a role of a `k8s` cell is judged:** by its running desk process,
  not by a cadence lease.
