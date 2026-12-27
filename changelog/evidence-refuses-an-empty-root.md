### Fixed
- `deskevidence` again stops with could-not-check, and lands nothing, when `statusgen --lint` could not judge the board as a whole: no stream was found, a stream has no readable README, a finding or a brief's frontmatter does not parse, or the configuration was refused.
- `deskevidence` again stops with could-not-check, and names the credential, when the forge refuses it on a read that an approval, a review or a delivery depends on.
- `deskevidence` again reads which brief a problem of `statusgen --lint` belongs to. A problem with another brief's changed checks no longer stops a verified outcome from being recorded, and another brief's unread approval of such a change no longer stops a landing; both are printed as notices (#4823, #6581).
