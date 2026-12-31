### Fixed
- Journal tests can now run under the restricted login on a fresh disposable PostgreSQL server. The fixture sets up and removes the migration roles while keeping runtime access separate.
- The journal test fixture no longer ends other sessions when it drops a database, which a restricted login may not do. A session a test leaves open now fails that test.
