### Fixed
- Tools that read a file or a diff under a size limit now work in a `git clone --shared` or `--reference` checkout. They reported a borrowed object as missing, so `deskrebaseline` refused a clean brief with "must match its tracked contents".
