### Fixed
- Statusgen no longer takes a failed consumer report on the parent as proof that a delivery fixed a defect, whatever name the tool was built under. The same holds for a check whose Go test selection was empty there, unless the check requires the PASS line of the missing test or a separate file test failed.
