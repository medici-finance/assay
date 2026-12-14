### Fixed
- The verify-runner image now ships ripgrep (`ripgrep=13.0.0-4+b2`, pinned on amd64 and arm64), so Verify rows that end with an `rg -q` named-PASS guard no longer exit 127 in the offline container lane. The image's capability probe runs `rg -q` before any push, and a PR check fails if a probed Debian row tool loses its exact pin or its probe.
- The verify-runner capability probe now also requires `unshare` from the base image's util-linux, so a release built on a base image that drops it stops before any push.
