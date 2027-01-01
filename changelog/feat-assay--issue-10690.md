### Fixed

- A CI job that could not read the forge because the hourly limit for reads is used up now says so in an annotation: nothing was decided and no defect was found. The job stays red, since a read that was not made is not a pass.
- `statusgen --auto-flip-model` prints a `COULD-NOT-CHECK` line when the forge could not be read. The `model-autoflip` job reports it as such instead of "0 COULD-NOT-CHECK" and a possible crash, once the staged `assay-statusgen.yml` is promoted by a maintainer.
