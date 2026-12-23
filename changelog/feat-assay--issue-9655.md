### Fixed
- The commands `deskboot` prints for you to paste now shell-quote the repo path when it holds a
  space or a shell character: the prune, shared-checkout, behind-main and pin-drift remedies and
  the `upgrade-assay` re-pin line. The quoting is for a POSIX shell. A path made only of letters,
  digits and `_ . / @ % + = : , -` prints as before.
