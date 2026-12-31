### Fixed

- `deskpost ready`: a later rejection at the same head that declares no external
  prerequisite now cancels an earlier `External-Prereq-Only` declaration, so the ready gate
  and the board read the declaration from the same rejection. (#3715)
