### Fixed
- The `cellctl` reference now says that a resident-rules block appended without delimiters is replaced by a delimited one only when its stamp is older than the fragment's or it has no stamp. A current legacy block is left as it is (#8174).
