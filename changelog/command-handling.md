### Changed
- Desk tools check installed helpers and Git before launch. Operators who use lifecycle hooks must review and install them at `/opt/desk-tools/etc/hooks.yaml`.
- Verify rows require a visible command. Rebaseline previews and updates check the brief against the fetched base before running it.
- `statusgen mergecheck --probe go-build` runs the fixed build check in place of the former `--exec` option.
