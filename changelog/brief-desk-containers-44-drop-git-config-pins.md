### Changed
- Brief desk-containers/44 (amendment awaiting acceptance): the witness container's pinned env no longer carries `GIT_CONFIG_*` entries, since nothing in the witness reads them; the admission policy refuses any `GIT_CONFIG_*` name on every container, reads empty env values with `has()`, and reports a missing pinned entry with its own message.
