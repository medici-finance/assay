### Fixed

- The inbox (`assay-inbox.sh`, `deskinbox walk`, `html` and `show`) no longer offers a one-letter reply on a decision-gate issue, where the ruling gate refuses it. It asks for both lines of the issue's "How to reply" block, and the script's `command:` line posts them, `Ruling-Subject:` line included.
- `deskdecision ensure --dry-run` prints the two-line reply for an open decision issue that was filed before issues printed it, derived from the brief as it reads now. When the decision text on the issue differs from the brief, it says so and prints no reply.
- The `ask-decision` and `author-brief` skills describe the two-line reply.
