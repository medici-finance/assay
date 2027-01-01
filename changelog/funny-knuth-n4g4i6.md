### Fixed
- A desk tool that reads the audit log while another one is appending a row waits for the end of that row. Before, it could refuse with "malformed audit line" although nothing was wrong with the log, and `deskaudit recover` could set half of such a row aside. A row that its writer never finished is still refused.
