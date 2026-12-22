### Fixed
- Desk containers now accept Claude Code subscription authentication at startup. They still require the mounted GitHub App key. A desk that sets `CLAUDE_CODE_OAUTH_TOKEN` together with another model credential, endpoint or provider selector now refuses to start.
