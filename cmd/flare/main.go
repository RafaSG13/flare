package main

import (
	"os"

	"github.com/RafaSG13/flare/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr)) }
