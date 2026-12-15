package main

import (
	"os"

	"github.com/a2way-com/pkgring/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
