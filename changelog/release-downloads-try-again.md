### Fixed
- The container images download their tools again, up to five times, when a connection is cut or gives nothing for a minute. One cut connection stopped a whole release before. Every file is still checked against its pinned checksum.
