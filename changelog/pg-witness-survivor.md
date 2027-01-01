### Fixed
- The PostgreSQL witness checks that the server really stopped. A failed start or stop now blocks every later check in the run, including checks that do not request a database.
