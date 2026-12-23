### Fixed

- A decision answered in the desk console carries the issue's own `Ruling-Subject:` line, on its own line. When a decision-gate issue prints no single usable line, the console refuses the answer (422), says why and posts nothing.
- `deskdecision ensure` prints the two-line reply only when both ruling gates accept the issue's typed card. Before, it could offer a reply that one of them refused.
- The inbox (`assay-inbox.sh`, `deskinbox walk`, `html` and `show`) withdraws the two-line reply and its command when the brief has moved to another version than the issue's line names, or when the brief's version could not be read.
- For an older issue whose brief cannot take a ruling yet, `deskdecision ensure` gives only the reason. It no longer also says to hand a reply to the person answering.
