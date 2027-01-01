### Fixed
- A desk tool that reads the audit log while another one is writing a row to it waits for the end of that row. Before, it could refuse with "malformed audit line" although nothing was wrong with the log. A row that never gets its end is still refused.
