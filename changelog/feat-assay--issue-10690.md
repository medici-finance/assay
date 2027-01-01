### Fixed

- When statusgen in a CI job could not read the forge because the limit for reads is used up, an annotation now says so: that call decided nothing and found no defect, and that is not a pass. Which jobs are red does not change.
- `statusgen --auto-flip-model` prints a `COULD-NOT-CHECK` line when the forge could not be read. The `model-autoflip` job reports it as such instead of "0 COULD-NOT-CHECK" and a possible crash, once the staged `assay-statusgen.yml` is promoted by a maintainer.
