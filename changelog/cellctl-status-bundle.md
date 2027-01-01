### Added
- `cellctl status` on a house or a peer cell prints a `[bundle]` line for each role whose harness runs. The line compares the version of the Assay plugin that the harness started with to the version that is pinned now. A role that started on an earlier version gets the `cellctl cycle` command that moves it onto the pin.
