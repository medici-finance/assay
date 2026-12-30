### Fixed
- `deskevidence` lands the run of a brief whose checks call a script of `verify.d`. It compared the record with the check as the brief's page has it, and the runner records it together with the text of the script, so every such run was refused. It now reads the scripts from the admitted commit; a record of another script text is still refused, and one whose commit cannot be read is not landed.
- `deskrebaseline` no longer offers a larger count as safe when the check counts through a script of `verify.d`: the command doesn't name the files that the script reads.
