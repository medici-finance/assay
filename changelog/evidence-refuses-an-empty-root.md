### Fixed
- `deskevidence` again stops with could-not-check, and lands nothing, when `statusgen --lint` could not judge the board as a whole: no stream was found, a stream has no readable README, a finding or a brief's frontmatter does not parse, or the configuration was refused.
- `deskevidence` again stops with could-not-check, and names the credential, when the forge refuses it on a read that an approval, a review or a delivery depends on.
