### Fixed
- The desk tools' MPTCP test renders the fleet's OpenBao component on the fleet base it patches. Kustomize cannot build that component alone, so the test failed wherever `kustomize` is installed.
