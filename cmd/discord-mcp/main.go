package main

import (
	"fmt"
	"os"
)

var AppVersion = "dev"

const usage = `Usage:
  discord-mcp setup [--no-register]    save and check the bot token, print the invite link, and register with Claude Code
`

func main() {
	initLogger(os.Getenv("LOG_LEVEL"))

	switch {
	case len(os.Args) > 1 && os.Args[1] == "setup":
		runSetup(os.Args[2:])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}
