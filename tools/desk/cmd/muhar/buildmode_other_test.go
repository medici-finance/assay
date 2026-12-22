//go:build !unix

package main

import "os"

// peakRSS is not measured off Unix; the benchmark reports 0.
func peakRSS(*os.ProcessState) int64 { return 0 }
