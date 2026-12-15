### Changed
- The comms gateway's admission, filtering, holding and mailbox access now live in a public `comms/server` service over a `comms/backend/file` queue backend. The local socket and the A2A listener share one service, and `commsloop` drains through the same module's drain service; queue files on disk are unchanged.

### Fixed
- A standalone comms gateway now refuses to poll or acknowledge another cell's mailbox in every mode (`commsgw: gateway refuses another cell's mailbox`); before, only local-only mode refused. The refusal goes back to the caller and is not journalled. See `docs/cellctl-comms.md`.
