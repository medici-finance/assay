package main

import "os"

func checkPrivate(string, os.FileInfo) error { return nil } // modes say nothing about access on Windows
