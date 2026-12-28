### Fixed
- statusgen: a Verify row's plain Command cell that holds chained subscripts, such as `d['a']['b']` or `x[0][1]`, is now read as the command. It was taken for link markup and lifted as an empty command. Link markup is still refused. (#9865) — thanks @justsaline
