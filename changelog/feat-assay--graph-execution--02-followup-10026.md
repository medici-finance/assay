### Fixed
- The workflow patterns under `spec/workflow-patterns/` name the command that checks them today, `assay-workflow patterns --lint --root .`, and say how to build it. They named a `statusgen` command that no longer exists. Only comments changed, but a pattern's digest covers its comments: an instance that pins one of these files by digest must be pinned again.
