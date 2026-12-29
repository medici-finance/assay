### Fixed
- `statusgen`: where the newest pass of a check does not count, the gate now says why, and with which comment it would. It used to report an older run instead, as "blocked" or "last answered fail". A sign-off card still marks the check as failed, and still lists what a person was asked to do.
- `statusgen`: the parts of one brief count together. A last part that brings only the pages of a brief finishes it when the parts before it brought the code; pages alone still do not finish a brief about code.
- `statusgen`: where no merge on record names a brief, the gate says so and names the comment that settles it. It used to say that the forge was not read.
- `statusgen`: where a pull request of a delivery or an issue was not read from the forge, the reason also says what the forge answered.
