package main

//go:generate go run ./tools/enumgen

import (
	"os"
)

func main() {
	// CLI helpers (decrypt / zrok2 access) exit before the bot machinery starts.
	if handled, exitCode := RunCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(exitCode)
	}
}
