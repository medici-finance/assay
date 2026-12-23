### Changed
- cell-api/09 Verify rows 4 and 5 no longer pin the number of release images:
  they assert that deskd and every pre-deskd image are still carried, so adding
  an image to the release does not turn them stale. Needs a human
  acceptance-transition approval after merge.
