### Fixed
- Check 5 of brief desktools-v2/01 looks for something again. It searched today's code for direct launches of the GitHub command line, found none since statusgen was rebuilt, and passed without comparing anything. Now it reads the code of the commit that the inventory names as its source, as check 6 does, and it fails when it finds no launch there.
