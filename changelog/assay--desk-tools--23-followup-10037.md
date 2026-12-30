### Fixed
- The documents for the local performance log now say which setting records what. By default
  nothing is recorded, and `ASSAY_TELEMETRY=1` alone records no repository, issue, session or
  agent. Adding `ASSAY_PERF_PROFILE=workflow` can record the repository, brief or issue number,
  forge host name, and session and agent ids. The files stay on the local machine.
