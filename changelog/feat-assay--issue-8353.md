### Fixed
- The outbound body and diff secret scan no longer refuses the kubectl wait argument for the CloudNativePG `ContinuousArchiving` condition as a high-entropy run. It admits only that exact argument behind `--` and between argument delimiters; any other condition name, or a run glued to either end, is still refused (#4284).
