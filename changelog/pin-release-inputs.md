### Changed
- CI checks Go downloads before building the board tools. Release builds now record the full commit and pin container inputs by digest.
- The desktop launcher and Compose use the release manifest's desk digests. The interactive CLI installer follows a package lock.
- Native runner tables now require a local executable, an exact package version and its SHA-256. Runner IDs identify the verified bytes.
- Windows bootstrap reads the adjacent release manifest. Container verification requires the harness pin paired with the installed binary.
