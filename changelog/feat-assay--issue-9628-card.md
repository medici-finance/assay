### Fixed

- An option chosen in the desk console on a decision-gate issue is posted with the issue's own `Ruling-Subject:` line, on its own line. The console has options to choose only when the issue carries the `assay:options v2` marker. The issues `deskdecision ensure` files do not carry it, so on those the console posts nothing (422), and the page says to comment on the GitHub issue with both lines of its "How to reply" block. It also posts nothing when the issue prints no single usable line.
- An answer from the desk console to a decision-gate issue is tied to that issue's own last-update time. The console posts nothing (409) and keeps the draft when that time is later than the one the page or client sends, or when either is unknown; reopen the issue and answer again. Rows served by the API carry the time as `issue_updated_at`.
- The console page shows the server's reason when it refuses such an answer. Before, it showed only a general failure message.
- `deskdecision ensure` no longer prints the two-line reply when one of the two ruling gates does not accept the form of the issue's typed card. Before, it could offer a reply that one of them refused.
- The inbox (`assay-inbox.sh`, `deskinbox walk`, `html` and `show`) withdraws the two-line reply and its command when the brief has moved to another version than the issue's line names, or when the brief's version could not be read.
- For an older issue whose brief cannot take a ruling yet, `deskdecision ensure` gives only the reason. It no longer also says to hand a reply to the person answering.
