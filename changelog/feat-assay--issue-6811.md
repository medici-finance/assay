### Fixed

- Row 9 of the `desktools-v2/19` and `desktools-v2/48` Verify tables can now fail after merge. It checks
  the brief's migrated CLI registry rows and runs the consumer check against the named delivering
  range, where the old unpinned form found nothing to check on merged main and passed
  ([#6811](https://github.com/medici-finance/assay/issues/6811)).
