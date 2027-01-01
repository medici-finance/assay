### Changed
- `fleet/`: a job that you let go on asks again only about files that are new or hold something else, and says which. It waits for a person once more before it lands. A hold names every other point too, and odd file names stand in quotes.

### Fixed
- `fleet/`: file names that begin with a colon or a space are found like all others, and a build's commit has each header once and in git's order. When the reviewer's account is taken away after a review, the job waits for a person and says so, beside the review's notes.
