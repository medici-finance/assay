### Fixed

- Three checks of desk-supervision/24 can run again. They named tests and a command, `statusgen outcomes split`, that the rebuilt `statusgen` no longer has. They now ask the same of what took their place: nothing else reads the outcome files, `statusgen migrate records-v1` puts every line of the old log on record, and each line of the old log has its file. The test that lists the readers now sees the name of those files in any kind of quotes (#10497).
