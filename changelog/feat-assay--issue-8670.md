### Fixed
- `statusgen --lint` now says "and 1 more shape problem, not listed" when exactly one shape problem on a decision rule is over the cap, instead of the plural form. The `supersedes:` cycle test now lints a 20,000-rule ring under a fixed time bound, so a cycle search that walks the ring once per rule fails it.
