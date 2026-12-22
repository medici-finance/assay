### Added
- `cellctl comms <cell> init --repin-reader` pins a cell's message reader to the Codex now installed, after showing the old and new version and hash. The signing key, trust store, role bindings and queue stay as they are, and nothing re-pins without the option.

### Fixed
- After a Codex update, the message reader says whether its pinned executable is missing or changed, and `cellctl comms <cell> init` reports the same instead of calling the configuration valid.
