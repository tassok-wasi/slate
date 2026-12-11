// Command slate scans source trees and writes Markdown documentation.
package main

import (
	"os"

	"github.com/tassok-wasi/slate/internal/cli"
)

var version = "dev"

func main() {
	os.Exit(cli.Execute(version, os.Args[1:]))
}
