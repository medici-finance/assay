### Changed
- Every desk command starts faster. Regular expressions are compiled when first
  used, not at each start, and the search of the checkout for `component.yaml`
  files does the same complete check with fewer system calls and several
  directories at a time. Inside a checkout, `writeguard`, which runs before
  every agent tool call, and `desktoken` with a cached token finish in about a
  third of the time on Linux and use about half to two thirds of the processor
  time. On macOS, `writeguard` finishes in about a fifth to a third of the time,
  but it uses more processor time than before: 12% more for one run in a
  checkout of about 11,000 directories, and up to 90% more in other trees. What
  the commands allow, refuse and print is unchanged.
