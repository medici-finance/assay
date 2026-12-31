### Added
- `forgeserve`: a read-only server that answers for one GitHub repository's issues from the
  PostgreSQL copy, so many readers cost one read of GitHub. It is off by default and not yet
  approved for real use: it starts only with an explicit `--config` file and a running
  caller-authority producer, and nothing starts it for you.
- `deskmonitor inbound --live-copy PATH` reads the repositories named in PATH from that server.
  Without the flag nothing changes. With it, an outage or a partial copy is reported as a failed
  read; the command never falls back to reading GitHub itself.
