### Changed
- The outbound check of a push covers every path that the push adds, renames or gives another mode, and the
  added lines of every file that is text now, whatever its name is. A file that was binary and is text now is read
  whole. The content of a file that is binary now is not read. The check takes the paths from git's data.
- `deskpushguard` escapes every character of a name that cannot be printed.
- An order that cannot be read no longer hides the others, whoever merged it. Work that one of them holds is reported
  as held, with the driver's reason; all other work still counts as "could not check" and does not start. A job beside
  an unreadable order is shown as `NOT NOW`. That the driver did not merge an order, or that somebody took one away, is
  said only when that could be read.
- The message about a file name that git tools refuse gives the whole path.
- The lists of changed files that `deskmerge`, `deskpr`, `deskscanbody`, `deskpushguard` and `deskdispatch` read
  name every added file.
