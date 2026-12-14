### Fixed
- The two statusgen `--scan-issues` tests whose failing fake `gh` is launched through `ghGuard` now clear an admitted Verify row's pins, so their "the stub is effective" check observes the stub rather than the row's refusal; a planted-pins test pins this.
