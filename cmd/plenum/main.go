// Command plenum runs the Plenum server and its administrative commands.
package main

import (
	"os"

	"github.com/rom/plenum/internal/app"
)

// Set by the build (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	os.Exit(app.Main(os.Args[1:], version, os.Stdout, os.Stderr))
}
