### Fixed
- `deskdispatch`: a fresh dispatch of a brief whose only merged PRs are declared `covers: partial` deliveries now moves onto a follow-up branch keyed on the newest of them (`feat/<item>-followup-<N>`), so the worktree is no longer cut under the merged partial delivery's branch name and refused at worktree-create. The prompt says the run continues a partial delivery.
