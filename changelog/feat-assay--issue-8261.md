### Fixed
- The compatibility desk candidate now pins the v1.0.97 role images. The digests come from that release's published `release-images.json`, and each matches the registry. It had pinned v1.0.65 since that release. `custody.json` is unchanged.

### Added
- The `pairedversions` check covers the compatibility candidate. It fails when the record copy is not the `release-images.json` the named release published, when `candidate.json`, `workloads.yaml` or the example profile names another image, or when a newer release has gone un-pinned for more than seven days.
- `pairedversions stamp-candidate` re-pins the candidate from a release's published record and `checksums.txt`. It refuses a record that is missing a role image. A staged release workflow patch (`tools/pairedversions/release.yml.patch`) runs it in the post-cut roll. A maintainer must apply the patch.
