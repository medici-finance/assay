### Fixed
- Check 3 of brief desk-containers/12 no longer passes when the unattended overlay does not build. It read a failed `kubectl kustomize` as "no StatefulSet left"; it now needs the build to succeed before it counts. (#9476)
