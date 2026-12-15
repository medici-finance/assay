### Fixed
- `deskpr` can publish a new Kubernetes manifest alongside an edit that mentions a Secret. It checks which object owns the settings in the complete new file and keeps checking Secret values and partial edits.
