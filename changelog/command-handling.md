### Changed
- Desk tools check installed helpers and Git before launch. Operators who use lifecycle hooks must review and install them at `/opt/desk-tools/etc/hooks.yaml`. A legacy-only configuration now reports a migration error.
- Verify rows with multiple command-like spans need a visible `cmd:` marker. Move formatting and secondary spans into Expect if lint reports that the row cannot run. Rebaseline previews and updates check the brief against the fetched base before running it.
- `statusgen mergecheck --probe go-build` replaces `--exec` and checks each project module, including nested modules. An empty project reports could-not-check.
