### Fixed
- `statusgen`: a change that finishes a brief also asks the forge who reviewed a later change of that brief's fields. Until now the gate found that such a review was not read, and held the change.
- `statusgen`: when the review of such a later change can't be judged, the reason says what is missing and how a person can settle it.
