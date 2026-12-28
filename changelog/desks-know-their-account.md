### Fixed
- `deskread self` names the account of a desk's App again. It refused with "this read does not run as an account that can be named", so `statusgen check-change` recorded nothing and a run by `statusgen verifyrun` did not count as an independent verification (#9803).
