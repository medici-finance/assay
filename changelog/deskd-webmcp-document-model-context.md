### Fixed
- The deskd diagnostics page tools register in Chrome that offers `document.modelContext`. The script read only `navigator.modelContext`, which Chrome 159 no longer has, so none of the three tools appeared.
