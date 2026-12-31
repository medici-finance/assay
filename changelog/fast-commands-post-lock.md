### Changed
- `deskpost` and `deskrelease` no longer hold the host-wide audit lock while they read from the forge. They hold it for the ledger read, the budget and duplicate checks, the last reads, the write and the audit row. Twenty `deskpost ready` started together on one host now all finish; before, about half gave up on the lock with exit 6.
- `deskpost` asks the forge for its checks side by side and logs in once per attempt. At 350 ms a request a rehearsed `ready` takes about 1.5 s instead of 5.7 s.
- A `deskpost` run that had to wait for the lock reads everything again before it writes, and `review` looks for the same verdict once more right before it posts.
- The size and surface labels of a review are applied after its audit row is written, so other commands do not wait for them.
