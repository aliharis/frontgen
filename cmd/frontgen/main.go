package main

import (
	"os"

	"github.com/aliharis/frontgen/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
