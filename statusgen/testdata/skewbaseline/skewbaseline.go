// Package skewbaseline holds no code. It imports the witness skew baseline's
// proxy modules so this module root, like every other tracked module root,
// has a package for CI's build and vet and for the Go analysis scan, and so
// its go.mod requirements are ones a package actually uses. See go.mod.
package skewbaseline

import (
	_ "golang.org/x/sys/cpu"
	_ "gopkg.in/yaml.v3"
)
