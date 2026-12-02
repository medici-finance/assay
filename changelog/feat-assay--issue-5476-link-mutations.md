### Fixed
- The delivery snapshot used by `statusgen --consumers --delivery` is now pinned against link escapes. Tests and mutation entries cover a link target that leaves the snapshot root and then re-enters a tracked path, and an absolute target that names a tracked path, so removing either escape check turns the suite red. In-tree relative links still read as links and are never followed.
