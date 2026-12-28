### Fixed
- The offline `cellctl` consent test now catches a missing terminal guard on `cycle` and checks lifecycle flags such as `drain --now`, `restart --now` and `resume --foreign` individually.
