### Fixed
- The credential-helper chain check no longer prints a `credential.<url>` or `http.<url>` config name, or a helper command, with its userinfo credential intact. Its could-not-check errors and its red detail now pass through the shared userinfo redactor at the resolver's single exit, so the preflight Check that quotes them is masked too.
- The shared userinfo redactor masks the whole userinfo when a Unicode space (a no-break space, a line separator) sits inside it or directly before the at sign, and it treats the fullwidth and small at-sign look-alikes as the end of a userinfo.
