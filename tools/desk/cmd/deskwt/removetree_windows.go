package main

import "io/fs"

// folderCanBeEmptied: Windows has no owner test this cheap. A folder that is in use, the
// usual cause there, stops the rename, and the worktree stays whole.
func folderCanBeEmptied(string, fs.FileInfo) error { return nil }
