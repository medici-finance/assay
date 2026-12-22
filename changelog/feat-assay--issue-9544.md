### Fixed

- The managed Go cache's `tmp/` sweep no longer reports a work directory as kept and refused when its build removed it during the pass. The compiler-cache trim treats a directory that vanishes the same way. (#9544)
- The `tmp/` sweep now also removes test temporary directories left by killed `go test` runs, once they are past the build trim age and older than every live consumer record. The report counts them in `tmp_sweep.other`. (#9544)
