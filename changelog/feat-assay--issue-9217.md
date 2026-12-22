### Fixed
- The changelog aggregator's test suite no longer builds its credits fixture inside the checkout, so a verify run of it leaves the tree unchanged. The fixture builder takes an optional out-of-checkout path, refuses a path inside the checkout, and never replaces a directory it did not build (#9217).
