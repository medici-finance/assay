### Fixed
- The desk toolkit tests pass again on a machine that has `kustomize`. The check that every rendered deployment turns multipath TCP off now knows that `verifyctl/deploy/admin` holds no pods. The build server has no `kustomize`, so it skipped this check and stayed green.
