### Fixed

- On Windows, `statusgen` says again in its code that it ends only the program it started: a transport that git started can stay behind when a read gets no answer in time. New tests show that on unix such a read names the time limit and leaves nothing running, and that a roster, or its folder, that others may write is refused. Checks 7 and 11 of windows-port/00 look at the code as it is now and no longer wait.
