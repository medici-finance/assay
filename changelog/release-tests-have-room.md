### Changed
- The tests of `cellctl` and `deskread` take less time: programs are built once, cache tests do not wait for a clock, and long tests that only wait run side by side. Every test is kept. Tests of `cellcadence` and `cellrunner` give another program more than 2 s to answer.
