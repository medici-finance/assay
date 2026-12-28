// Command statusgen reads the stream boards of a repository, checks them and moves work along.
// Everything it does lives in the packages below; see `statusgen help`.
package main

import (
	"os"

	"github.com/medici-finance/assay/statusgen/cli"
)

func main() { os.Exit(cli.Main(statusgenVersion)) }
