### Changed
- Every desk command starts faster. Regular expressions are compiled when first
  used, not at each start, and the search of the checkout for `component.yaml`
  files does the same complete check with less work. `writeguard`, which runs
  before every agent tool call, and `desktoken` with a cached token use half to
  two thirds of the processor time they did inside a checkout, and about a third
  outside one. What they allow, refuse and print is unchanged.
