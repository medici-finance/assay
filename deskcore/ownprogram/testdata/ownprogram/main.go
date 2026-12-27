// This program starts another one the way the token tools do. The test builds it, so it runs as a
// release build does, and not as a test binary.
package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/medici-finance/assay/deskcore/ownprogram"
)

func main() {
	p, err := ownprogram.Find("desktoken")
	if err != nil {
		fmt.Println(err)
		os.Exit(5)
	}
	out, err := exec.Command(p).CombinedOutput()
	fmt.Print(string(out), err)
}
